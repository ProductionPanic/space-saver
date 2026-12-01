package core

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// recorder logs every Match call and skips directories named "skip".
type recorder struct {
	calls []string
}

func (r *recorder) ID() string   { return "rec" }
func (r *recorder) Name() string { return "rec" }
func (r *recorder) Info() string { return "" }
func (r *recorder) Match(p string, d fs.DirEntry) (*Item, bool) {
	size := int64(-1)
	if !d.IsDir() {
		if info, err := d.Info(); err == nil {
			size = info.Size()
		}
	}
	r.calls = append(r.calls, fmt.Sprintf("%s dir=%v size=%d", p, d.IsDir(), size))
	if !d.IsDir() && strings.HasSuffix(p, ".item") {
		return &Item{Path: p, Size: size}, false
	}
	return nil, d.IsDir() && d.Name() == "skip"
}
func (r *recorder) Options() []Option                          { return nil }
func (r *recorder) Estimate(*Item) int64                       { return 0 }
func (r *recorder) ConfirmLines([]*Item) []string              { return nil }
func (r *recorder) CanPreview() bool                           { return false }
func (r *recorder) Lane(*Item) string                          { return "" }
func (r *recorder) LaneWorkers(string) int                     { return 1 }
func (r *recorder) Process(context.Context, *Item, Job) Result { return Result{} }

// reference is what Walk did before it read ahead in parallel: plain
// filepath.WalkDir, one Match call per entry, in that order.
func reference(root string) (calls []string, unreadable int) {
	r := &recorder{}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			unreadable++
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if _, skip := r.Match(p, d); skip && d.IsDir() && p != root {
			return fs.SkipDir
		}
		return nil
	})
	return r.calls, unreadable
}

func TestWalkMatchesWalkDirOrder(t *testing.T) {
	root := t.TempDir()
	mk := func(rel string, n int) {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, make([]byte, n), 0o644)
	}
	for i := range 40 {
		mk(fmt.Sprintf("d%02d/sub/f%d.item", i%7, i), i)
		mk(fmt.Sprintf("d%02d/z%d.txt", i%5, i), 2*i)
	}
	mk("skip/hidden.item", 1)
	mk("a/skip/deeper/x.item", 1)
	mk("B/Upper.item", 3)
	mk("b/lower.item", 4)
	os.MkdirAll(filepath.Join(root, "empty"), 0o755)
	os.Symlink(filepath.Join(root, "d00"), filepath.Join(root, "link-to-dir"))
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		mk("locked/inside.item", 1)
		os.Chmod(filepath.Join(root, "locked"), 0o000)
		t.Cleanup(func() { os.Chmod(filepath.Join(root, "locked"), 0o755) })
	}

	want, wantUnreadable := reference(root)
	for range 5 { // read-ahead timing varies between runs
		r := &recorder{}
		res := Walk(root, []Module{r}, nil, nil)
		if res.Err != nil {
			t.Fatal(res.Err)
		}
		if !slices.Equal(r.calls, want) {
			t.Fatalf("Match calls differ from WalkDir:\n got %d calls\nwant %d calls\nfirst diff: %s", len(r.calls), len(want), firstDiff(r.calls, want))
		}
		if res.Unreadable != wantUnreadable {
			t.Errorf("unreadable %d, want %d", res.Unreadable, wantUnreadable)
		}
		var items []string
		for _, it := range res.Items {
			items = append(items, it.Rel)
		}
		if len(items) != 42 {
			t.Errorf("%d items", len(items))
		}
	}
}

func TestWalkMissingRoot(t *testing.T) {
	res := Walk(filepath.Join(t.TempDir(), "nope"), []Module{&recorder{}}, nil, nil)
	if res.Err == nil {
		t.Fatal("no error for a missing root")
	}
}

func firstDiff(a, b []string) string {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return fmt.Sprintf("#%d got %q want %q", i, a[i], b[i])
		}
	}
	return "one is a prefix of the other"
}
