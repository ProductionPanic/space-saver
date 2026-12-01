package dupes

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ProductionPanic/space-saver/internal/history"
)

// hashCache remembers file hashes between runs, so an unchanged file is not
// read again. An entry only counts while the file has the same size,
// modification time (ns) and, where the OS has one, change time: unlike the
// modification time, a program can't set that back, so a file edited with its
// date restored is hashed again.
type hashCache struct {
	mu    sync.Mutex
	path  string // "" = don't persist
	m     map[string]hashEntry
	dirty bool
}

type hashEntry struct {
	Size int64  `json:"s"`
	Mod  int64  `json:"m"`
	Chg  int64  `json:"c,omitempty"`
	Head string `json:"h,omitempty"`
	Full string `json:"f,omitempty"`
}

type hashKind int

const (
	kindHead hashKind = iota
	kindFull
)

const cacheFile = "hashes.json"

func loadHashCache() *hashCache {
	c := &hashCache{m: map[string]hashEntry{}}
	dir, err := history.AppDir()
	if err != nil {
		return c
	}
	c.path = filepath.Join(dir, cacheFile)
	if b, err := os.ReadFile(c.path); err == nil {
		if json.Unmarshal(b, &c.m) != nil {
			c.m = map[string]hashEntry{} // unreadable: start over
		}
	}
	return c
}

func (c *hashCache) matches(e hashEntry, cd candidate) bool {
	return e.Size == cd.size && e.Mod == cd.mod.UnixNano() && e.Chg == cd.chg
}

func (c *hashCache) get(cd candidate, k hashKind) (digest, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[cd.path]
	if !ok || !c.matches(e, cd) {
		return digest{}, false
	}
	s := e.Head
	if k == kindFull {
		s = e.Full
	}
	var d digest
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != len(d) {
		return digest{}, false
	}
	copy(d[:], b)
	return d, true
}

func (c *hashCache) put(cd candidate, k hashKind, d digest) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[cd.path]
	if !ok || !c.matches(e, cd) {
		e = hashEntry{Size: cd.size, Mod: cd.mod.UnixNano(), Chg: cd.chg}
	}
	if k == kindFull {
		e.Full = hex.EncodeToString(d[:])
	} else {
		e.Head = hex.EncodeToString(d[:])
	}
	c.m[cd.path] = e
	c.dirty = true
}

// cached wraps a hash function with the cache.
func (c *hashCache) cached(k hashKind, fn func(string) (digest, error)) func(candidate) (digest, error) {
	return func(cd candidate) (digest, error) {
		if d, ok := c.get(cd, k); ok {
			return d, nil
		}
		d, err := fn(cd.path)
		if err == nil {
			c.put(cd, k, d)
		}
		return d, err
	}
}

// prune drops entries under root for files that were not seen in this scan
// (deleted, moved, or now too small). Entries for other folders stay.
func (c *hashCache) prune(root string, seen map[string]bool) {
	if root == "" {
		return
	}
	prefix := filepath.Clean(root) + string(filepath.Separator)
	c.mu.Lock()
	defer c.mu.Unlock()
	for p := range c.m {
		if strings.HasPrefix(p, prefix) && !seen[p] {
			delete(c.m, p)
			c.dirty = true
		}
	}
}

// save writes the cache atomically. Failing to save only costs speed.
func (c *hashCache) save() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path == "" || !c.dirty {
		return
	}
	b, err := json.Marshal(c.m)
	if err != nil {
		return
	}
	tmp := c.path + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil && os.Rename(tmp, c.path) == nil {
		c.dirty = false
	} else {
		os.Remove(tmp)
	}
}
