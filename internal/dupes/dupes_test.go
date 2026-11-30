package dupes

import (
	"bytes"
	"context"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/ProductionPanic/space-saver/internal/core"
)

func content(seed uint64, n int) []byte {
	r := rand.New(rand.NewPCG(seed, seed))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.IntN(256))
	}
	return b
}

// write puts data at root/rel with the given age.
func write(t *testing.T, root, rel string, data []byte, age time.Duration) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	ts := time.Now().Add(-age).Truncate(time.Second)
	os.Chtimes(p, ts, ts)
	return p
}

func scan(t *testing.T, root string, m *Module) []*core.Item {
	t.Helper()
	var statuses int
	res := core.Walk(root, []core.Module{m}, nil, func(core.WalkProgress) { statuses++ })
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	sort.Slice(res.Items, func(i, j int) bool { return res.Items[i].Rel < res.Items[j].Rel })
	return res.Items
}

func byRel(items []*core.Item) map[string]*core.Item {
	m := map[string]*core.Item{}
	for _, it := range items {
		m[filepath.ToSlash(it.Rel)] = it
	}
	return m
}

func TestFindsOnlyRealDuplicates(t *testing.T) {
	root := t.TempDir()
	photo := content(1, 300<<10)
	day := 24 * time.Hour
	write(t, root, "Photos/IMG_1.jpg", photo, 300*day) // oldest: kept
	write(t, root, "Backup/2023/IMG_1.jpg", photo, 100*day)
	write(t, root, "Phone/DCIM/copy of IMG_1.jpg", photo, 10*day)

	// same size and same first 64 KB, different end: not a duplicate
	a := content(2, 200<<10)
	b := bytes.Clone(a)
	b[len(b)-1] ^= 0xFF
	write(t, root, "Docs/a.pdf", a, day)
	write(t, root, "Docs/b.pdf", b, day)

	// identical but tiny: ignored
	write(t, root, "Small/x.txt", content(3, 1000), day)
	write(t, root, "Small/y.txt", content(3, 1000), day)

	// inside .git: ignored
	write(t, root, ".git/objects/pack.bin", photo, day)

	m := New()
	items := byRel(scan(t, root, m))
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3: %v", len(items), items)
	}
	kept := items["Photos/IMG_1.jpg"]
	if kept == nil || kept.Actionable || kept.Selected {
		t.Fatalf("oldest copy should be kept and not selectable: %+v", kept)
	}
	for _, rel := range []string{"Backup/2023/IMG_1.jpg", "Phone/DCIM/copy of IMG_1.jpg"} {
		if it := items[rel]; it == nil || !it.Actionable || !it.Selected {
			t.Errorf("%s should be a selected copy: %+v", rel, it)
		}
	}

	// keep "newest": the phone copy becomes the kept one
	keep := m.Options()[0]
	keep.Cycle()
	if it := items["Phone/DCIM/copy of IMG_1.jpg"]; it.Actionable {
		t.Error("newest copy should now be kept")
	}
	if it := items["Photos/IMG_1.jpg"]; !it.Actionable || !it.Selected {
		t.Error("old original should now be a selected copy")
	}
	// keep "shortest path"
	keep.Cycle()
	if it := items["Photos/IMG_1.jpg"]; it.Actionable {
		t.Error("shortest path should be kept")
	}
}

func TestHardLinksAreNotDuplicates(t *testing.T) {
	root := t.TempDir()
	p := write(t, root, "a/file.bin", content(4, 200<<10), 0)
	if err := os.Link(p, filepath.Join(root, "b", "file.bin")); err != nil {
		os.MkdirAll(filepath.Join(root, "b"), 0o755)
		if err := os.Link(p, filepath.Join(root, "b", "file.bin")); err != nil {
			t.Skip("hard links not supported here:", err)
		}
	}
	if items := scan(t, root, New()); len(items) != 0 {
		t.Fatalf("hard links listed as duplicates: %d items", len(items))
	}
}

func TestRemoveCopyKeepsOriginal(t *testing.T) {
	root := t.TempDir()
	data := content(5, 150<<10)
	day := 24 * time.Hour
	orig := write(t, root, "keep/file.mov", data, 10*day)
	copyPath := write(t, root, "dup/file.mov", data, day)
	m := New()
	m.permanent = true
	items := byRel(scan(t, root, m))
	c := items["dup/file.mov"]

	r := m.Process(context.Background(), c, core.Job{})
	if r.Status != core.StatusOK {
		t.Fatalf("status %v: %s", r.Status, r.Reason)
	}
	if _, err := os.Stat(copyPath); !os.IsNotExist(err) {
		t.Error("copy still there")
	}
	if got, _ := os.ReadFile(orig); !bytes.Equal(got, data) {
		t.Error("original damaged")
	}
	// the kept copy itself can never be removed
	if r := m.Process(context.Background(), items["keep/file.mov"], core.Job{}); r.Status == core.StatusOK {
		t.Fatal("kept copy was removed")
	}
}

func TestCopyStaysWhenOriginalChanged(t *testing.T) {
	root := t.TempDir()
	data := content(6, 150<<10)
	day := 24 * time.Hour
	orig := write(t, root, "keep/doc.pdf", data, 10*day)
	copyPath := write(t, root, "dup/doc.pdf", data, day)
	m := New()
	m.permanent = true
	items := byRel(scan(t, root, m))

	os.WriteFile(orig, []byte("edited after the scan"), 0o644) // original changes
	r := m.Process(context.Background(), items["dup/doc.pdf"], core.Job{})
	if r.Status != core.StatusFailed {
		t.Fatalf("status %v, want failed", r.Status)
	}
	if _, err := os.Stat(copyPath); err != nil {
		t.Fatal("copy removed although the original changed")
	}

	os.Remove(orig) // original gone entirely
	if r := m.Process(context.Background(), items["dup/doc.pdf"], core.Job{}); r.Status != core.StatusFailed {
		t.Fatalf("status %v, want failed", r.Status)
	}
	if _, err := os.Stat(copyPath); err != nil {
		t.Fatal("last copy removed")
	}
}
