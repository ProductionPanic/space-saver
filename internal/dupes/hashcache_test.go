package dupes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Keep the hash cache of every test out of the real app folder.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "space-saver-dupes")
	if err != nil {
		panic(err)
	}
	os.Setenv("SPACE_SAVER_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func freshHome(t *testing.T) string {
	dir := t.TempDir()
	t.Setenv("SPACE_SAVER_HOME", dir)
	return dir
}

func TestCacheHitAndMiss(t *testing.T) {
	freshHome(t)
	c := loadHashCache()
	cd := candidate{path: "/x/a.bin", size: 10, mod: time.Unix(100, 5), chg: 7}
	var reads int
	fn := c.cached(kindFull, func(string) (digest, error) { reads++; return digest{1, 2, 3}, nil })

	d1, _ := fn(cd)
	d2, _ := fn(cd)
	if reads != 1 || d1 != d2 {
		t.Fatalf("reads %d, want 1 (second call from cache)", reads)
	}
	for name, changed := range map[string]candidate{
		"size":        {path: cd.path, size: 11, mod: cd.mod, chg: cd.chg},
		"mod time":    {path: cd.path, size: cd.size, mod: cd.mod.Add(time.Nanosecond), chg: cd.chg},
		"change time": {path: cd.path, size: cd.size, mod: cd.mod, chg: 8},
	} {
		before := reads
		fn(changed)
		if reads != before+1 {
			t.Errorf("%s changed but the cached hash was used", name)
		}
	}
	// a head hash is cached apart from the full hash
	if _, ok := c.get(candidate{path: "/x/a.bin", size: 10, mod: time.Unix(100, 5), chg: 8}, kindHead); ok {
		t.Error("head hash found that was never stored")
	}
}

func TestCacheSavedAndPruned(t *testing.T) {
	home := freshHome(t)
	root := t.TempDir()
	data := content(7, 150<<10)
	day := 24 * time.Hour
	write(t, root, "a/x.bin", data, 3*day)
	write(t, root, "b/x.bin", data, 2*day)
	gone := write(t, root, "c/x.bin", data, day)

	if n := len(scan(t, root, New())); n != 3 {
		t.Fatalf("first scan: %d items, want 3", n)
	}
	saved := readCache(t, home)
	if len(saved) != 3 {
		t.Fatalf("cache has %d entries, want 3", len(saved))
	}
	for p, e := range saved {
		if e.Head == "" {
			t.Errorf("%s: no head hash cached", p)
		}
	}

	os.Remove(gone)
	if n := len(scan(t, root, New())); n != 2 {
		t.Fatalf("second scan: %d items, want 2", n)
	}
	if _, ok := readCache(t, home)[filepath.Clean(gone)]; ok {
		t.Error("deleted file still in the cache")
	}
}

// A file edited with its size and modification date restored must not be
// matched on its old hash: that would delete a file that is no duplicate.
func TestEditWithRestoredDateIsRehashed(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("no change time on " + runtime.GOOS)
	}
	freshHome(t)
	root := t.TempDir()
	data := content(8, 150<<10)
	write(t, root, "a/x.bin", data, 48*time.Hour)
	p := write(t, root, "b/x.bin", data, 24*time.Hour)
	if n := len(scan(t, root, New())); n != 2 {
		t.Fatalf("first scan: %d items, want 2", n)
	}

	st, _ := os.Stat(p)
	edited := append([]byte(nil), data...)
	edited[len(edited)-1] ^= 0xFF // same size, other content
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(p, edited, 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(p, st.ModTime(), st.ModTime())

	if items := scan(t, root, New()); len(items) != 0 {
		t.Fatalf("edited file still reported as duplicate (%d items)", len(items))
	}
}

func readCache(t *testing.T, home string) map[string]hashEntry {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(home, cacheFile))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]hashEntry
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}
