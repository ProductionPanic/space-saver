// Package history remembers which items were already handled, so a re-run
// skips them, and writes a per-run log. Everything lives in AppDir.
package history

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// AppDir is where history, logs and previews go: $SPACE_SAVER_HOME, or
// space-saver in the user config dir (%APPDATA% on Windows).
func AppDir() (string, error) {
	dir := os.Getenv("SPACE_SAVER_HOME")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(base, "space-saver")
	}
	return dir, os.MkdirAll(dir, 0o755)
}

type Entry struct {
	Module string `json:"mod"`
	Path   string `json:"p"`
	Size   int64  `json:"s"`
	Mod    int64  `json:"m"`
	Result string `json:"r"`
}

type History struct {
	mu sync.Mutex
	f  *os.File
	m  map[string]Entry
}

func key(module, p string) string { return module + "|" + strings.ToLower(filepath.Clean(p)) }

func Load() (*History, error) {
	dir, err := AppDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "history.jsonl")
	h := &History{m: map[string]Entry{}}
	if rf, err := os.Open(path); err == nil {
		sc := bufio.NewScanner(rf)
		sc.Buffer(make([]byte, 64*1024), 1<<20)
		for sc.Scan() {
			var e Entry
			if json.Unmarshal(sc.Bytes(), &e) == nil && e.Path != "" {
				h.m[key(e.Module, e.Path)] = e
			}
		}
		rf.Close()
	}
	h.f, err = os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open history: %w", err)
	}
	return h, nil
}

// Lookup returns the entry for path if the file still has the recorded size
// and modification time (i.e. it wasn't changed since).
func (h *History) Lookup(module, p string, size int64, mod time.Time) (Entry, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	e, ok := h.m[key(module, p)]
	if !ok || e.Size != size || e.Mod != mod.Unix() {
		return Entry{}, false
	}
	return e, true
}

func (h *History) Record(module, p string, size int64, mod time.Time, result string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := Entry{Module: module, Path: p, Size: size, Mod: mod.Unix(), Result: result}
	h.m[key(module, p)] = e
	if b, err := json.Marshal(e); err == nil {
		h.f.Write(append(b, '\n'))
	}
}

func (h *History) Close() { h.f.Close() }

// Logger is a plain-text, line-per-item log of one run.
type Logger struct {
	mu   sync.Mutex
	f    *os.File
	Path string
}

func NewLogger(prefix string) (*Logger, error) {
	dir, err := AppDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, time.Now().Format("2006-01-02_150405")+"_"+prefix+".log")
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	return &Logger{f: f, Path: path}, nil
}

func (l *Logger) Printf(format string, a ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(l.f, time.Now().Format("15:04:05")+"\t"+format+"\n", a...)
}

func (l *Logger) Close() { l.f.Close() }
