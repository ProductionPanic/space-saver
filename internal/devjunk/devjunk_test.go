package devjunk

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/ProductionPanic/space-saver/internal/core"
	"github.com/ProductionPanic/space-saver/internal/media"
)

var now = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

// tree writes files (path -> size) under root and dates everything at age.
func tree(t *testing.T, root string, age time.Duration, files map[string]int) {
	t.Helper()
	ts := now.Add(-age)
	for p, n := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(full, ts, ts)
	}
}

func walk(t *testing.T, root string, mods ...core.Module) []*core.Item {
	t.Helper()
	res := core.Walk(root, mods, nil, nil)
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	sort.Slice(res.Items, func(i, j int) bool { return res.Items[i].Rel < res.Items[j].Rel })
	return res.Items
}

func rels(items []*core.Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, filepath.ToSlash(it.Rel))
	}
	return out
}

func TestMatchesOnlyRealProjects(t *testing.T) {
	root := t.TempDir()
	day := 24 * time.Hour
	tree(t, root, 200*day, map[string]int{
		"web/package.json":                  10,
		"web/src/index.ts":                  10,
		"web/node_modules/a/index.js":       1000,
		"web/node_modules/b/node_modules/c": 500, // nested: claimed with the outer one
		"web/.next/cache/x":                 300,
		"rusty/Cargo.toml":                  10,
		"rusty/target/debug/app":            4000,
		"py/.venv/pyvenv.cfg":               10,
		"py/.venv/lib/site.py":              700,
		"py/pkg/__pycache__/m.pyc":          50,
		"dotnet/App.csproj":                 10,
		"dotnet/bin/Debug/App.dll":          900,
		"dotnet/obj/project.assets.json":    100,
		"php/composer.json":                 10,
		"php/vendor/autoload.php":           100,
		// look-alikes that must NOT match:
		"notes/node_modules/readme.txt": 100, // no package.json
		"photos/build/IMG_1.jpg":        100, // no build file
		"tools/bin/script.sh":           100, // no .csproj
		"go/vendor/x.go":                100, // Go vendor (no composer.json)
		"py2/venv/lib/x.py":             100, // no pyvenv.cfg
	})
	m := New()
	m.now = func() time.Time { return now }
	got := rels(walk(t, root, m))
	want := []string{
		"dotnet/bin", "dotnet/obj", "php/vendor", "py/.venv", "py/pkg/__pycache__",
		"rusty/target", "web/.next", "web/node_modules",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v\nwant %v", got, want)
		}
	}
}

func TestSizeIdleAndSelection(t *testing.T) {
	root := t.TempDir()
	day := 24 * time.Hour
	tree(t, root, 200*day, map[string]int{"old/package.json": 1, "old/node_modules/x": 1500, "old/node_modules/y/z": 500})
	tree(t, root, 5*day, map[string]int{"new/package.json": 1, "new/node_modules/x": 100})
	m := New()
	m.now = func() time.Time { return now }
	items := walk(t, root, m)
	if len(items) != 2 {
		t.Fatalf("items: %v", rels(items))
	}
	newItem, oldItem := items[0], items[1]
	if oldItem.Size != 2000 {
		t.Errorf("size %d, want 2000", oldItem.Size)
	}
	if d := oldItem.Data.(itemData).idle; d < 199*day || d > 201*day {
		t.Errorf("idle %v, want ~200 days", d)
	}
	if !oldItem.Selected || newItem.Selected {
		t.Errorf("default (90d): old selected %v, new selected %v", oldItem.Selected, newItem.Selected)
	}
	// cycle "idle" to "any" (index 0): everything selected
	opt := m.Options()[0]
	for m.idleIdx != 0 {
		opt.Cycle()
	}
	if !newItem.Selected {
		t.Error("idle=any should select the recent project too")
	}
}

func TestMediaIgnoresFilesInsideClaimedFolders(t *testing.T) {
	root := t.TempDir()
	tree(t, root, 0, map[string]int{
		"site/package.json":                  1,
		"site/node_modules/pkg/logo.jpg":     300 << 10,
		"site/node_modules/pkg/demo.mp4":     300 << 10,
		"site/public/hero.jpg":               300 << 10,
		"app/Cargo.toml":                     1,
		"app/target/debug/build/thing/a.jpg": 300 << 10,
	})
	dj := New()
	dj.now = func() time.Time { return now }
	items := walk(t, root, media.New(), dj)
	got := rels(items)
	want := []string{"app/target", "site/node_modules", "site/public/hero.jpg"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestPermanentDelete(t *testing.T) {
	root := t.TempDir()
	tree(t, root, 0, map[string]int{"p/package.json": 1, "p/node_modules/a/b.js": 10, "p/src/keep.js": 5})
	ro := filepath.Join(root, "p", "node_modules", "a", "b.js")
	os.Chmod(ro, 0o444) // read-only files must not block removal
	m := New()
	m.permanent = true
	items := walk(t, root, m)
	r := m.Process(context.Background(), items[0], core.Job{})
	if r.Status != core.StatusOK {
		t.Fatalf("status %v: %s", r.Status, r.Reason)
	}
	if _, err := os.Stat(filepath.Join(root, "p", "node_modules")); !os.IsNotExist(err) {
		t.Error("node_modules still exists")
	}
	if _, err := os.Stat(filepath.Join(root, "p", "src", "keep.js")); err != nil {
		t.Error("project source was touched")
	}
	// second time: already gone -> skipped, not an error
	if r := m.Process(context.Background(), items[0], core.Job{}); r.Status != core.StatusSkipped {
		t.Errorf("second run %v, want skipped", r.Status)
	}
}

// Moves a tiny folder to the real Recycle Bin / Trash. Opt-in, because it
// leaves an item there: SPACE_SAVER_TEST_TRASH=1 go test ./internal/devjunk
func TestMoveToTrash(t *testing.T) {
	if os.Getenv("SPACE_SAVER_TEST_TRASH") == "" {
		t.Skip("set SPACE_SAVER_TEST_TRASH=1 to test the real Recycle Bin / Trash")
	}
	root := t.TempDir()
	tree(t, root, 0, map[string]int{"space-saver-trash-test/package.json": 1, "space-saver-trash-test/node_modules/x.js": 10})
	m := New()
	items := walk(t, root, m)
	if r := m.Process(context.Background(), items[0], core.Job{}); r.Status != core.StatusOK {
		t.Fatalf("status %v: %s", r.Status, r.Reason)
	}
	if _, err := os.Stat(items[0].Path); !os.IsNotExist(err) {
		t.Error("folder still there after moving to trash")
	}
}
