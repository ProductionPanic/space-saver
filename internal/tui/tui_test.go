package tui

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ProductionPanic/space-saver/internal/core"
	"github.com/ProductionPanic/space-saver/internal/devjunk"
	"github.com/ProductionPanic/space-saver/internal/dupes"
	"github.com/ProductionPanic/space-saver/internal/media"
)

// fakeModule claims ".bin" files and "halves" them, to exercise the UI
// without the media module.
type fakeModule struct{}

func (fakeModule) ID() string   { return "fake" }
func (fakeModule) Name() string { return "Fake" }
func (fakeModule) Info() string { return "fake info" }
func (fakeModule) Match(p string, d fs.DirEntry) (*core.Item, bool) {
	if d.IsDir() || filepath.Ext(p) != ".bin" {
		return nil, false
	}
	info, _ := d.Info()
	return &core.Item{Path: p, Kind: "BIN", Size: info.Size(), ModTime: info.ModTime(), Actionable: true, Selected: true}, false
}
func (fakeModule) Options() []core.Option                   { return nil }
func (fakeModule) Estimate(it *core.Item) int64             { return it.Size / 2 }
func (fakeModule) ConfirmLines(items []*core.Item) []string { return []string{"fake confirm"} }
func (fakeModule) CanPreview() bool                         { return false }
func (fakeModule) Lane(*core.Item) string                   { return "x" }
func (fakeModule) LaneWorkers(string) int                   { return 2 }
func (fakeModule) Process(ctx context.Context, it *core.Item, job core.Job) core.Result {
	return core.Result{Status: core.StatusOK, OldSize: it.Size, NewSize: it.Size / 2}
}

func key(s string) tea.KeyMsg {
	switch s {
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// pump feeds events from the model's channel back into Update until cond.
func pump(t *testing.T, m *Model, cond func() bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !cond() {
		select {
		case ev := <-m.events:
			m.Update(ev)
		case <-deadline:
			t.Fatal("timeout")
		}
	}
}

func TestFlow(t *testing.T) {
	t.Setenv("SPACE_SAVER_HOME", t.TempDir())
	root := t.TempDir()
	for _, p := range []string{"a/one.bin", "a/two.bin", "b/three.bin", "four.bin", "ignored.txt"} {
		full := filepath.Join(root, p)
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, make([]byte, 1000*(len(p))), 0o644)
	}
	m := New(root, []core.Module{fakeModule{}}, nil, t.TempDir())
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.Init()
	pump(t, m, func() bool { return m.st == stBrowse })
	if len(m.items) != 4 {
		t.Fatalf("items %d, want 4", len(m.items))
	}
	v := m.View()
	t.Log("\n" + v)
	for _, want := range []string{"BIN", "4", "one.bin", "fake info"} {
		if !strings.Contains(v, want) {
			t.Errorf("browse view missing %q", want)
		}
	}
	// Folders tab, deselect folder "a"
	m.Update(key("tab"))
	m.Update(key("tab"))
	if !m.tabs[m.tabIdx].folders {
		t.Fatalf("expected folders tab, got %+v", m.tabs[m.tabIdx])
	}
	for i, f := range m.folders {
		if f.name == "a" {
			m.cursor = i
		}
	}
	m.Update(key(" "))
	if got := len(m.selected()); got != 2 {
		t.Fatalf("selected %d after deselecting folder a, want 2", got)
	}
	// open folder b
	for i, f := range m.folders {
		if f.name == "b" {
			m.cursor = i
		}
	}
	m.Update(key("enter"))
	if m.folderFilter != "b" || len(m.rows) != 1 {
		t.Fatalf("folder filter %q rows %d", m.folderFilter, len(m.rows))
	}
	m.Update(key("c"))
	if m.st != stConfirm || !strings.Contains(m.View(), "fake confirm") {
		t.Fatal("confirm screen not shown")
	}
	m.Update(key("y"))
	pump(t, m, func() bool { return m.st == stDone })
	if m.okCount != 2 || m.saved <= 0 {
		t.Fatalf("ok %d saved %d", m.okCount, m.saved)
	}
	if !strings.Contains(m.View(), "Saved") {
		t.Error("done view missing summary")
	}
	m.Update(key("b"))
	if m.st != stBrowse || len(m.selected()) != 0 {
		t.Errorf("after run: state %v, selected %d", m.st, len(m.selected()))
	}
}

// The browse screen must fit the terminal exactly, whatever modules are on.
func TestScreenFitsWithAllModules(t *testing.T) {
	t.Setenv("SPACE_SAVER_HOME", t.TempDir())
	root := t.TempDir()
	for _, p := range []string{"site/package.json", "site/node_modules/x.js", "photos/a.jpg"} {
		full := filepath.Join(root, p)
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, make([]byte, 300<<10), 0o644)
	}
	m := New(root, []core.Module{media.New(), devjunk.New()}, nil, t.TempDir())
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.Init()
	pump(t, m, func() bool { return m.st == stBrowse })
	v := m.View()
	t.Log("\n" + v)
	if lines := strings.Count(v, "\n"); lines > 30 {
		t.Errorf("browse view is %d lines, terminal is 30", lines)
	}
	for _, want := range []string{"node_modules", "a.jpg", "[p]", "[i]", "[d]"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q", want)
		}
	}
}

func TestToggleModules(t *testing.T) {
	t.Setenv("SPACE_SAVER_HOME", t.TempDir())
	root := t.TempDir()
	for _, p := range []string{"site/package.json", "site/node_modules/x.js", "photos/a.jpg"} {
		full := filepath.Join(root, p)
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, make([]byte, 300<<10), 0o644)
	}
	med, dj := media.New(), devjunk.New()
	m := New(root, []core.Module{med, dj}, nil, t.TempDir())
	m.SetEnabled(dj, false) // like -m media
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.Init()
	pump(t, m, func() bool { return m.st == stBrowse })

	if v := m.View(); strings.Contains(v, "node_modules") || strings.Contains(v, "[i]") {
		t.Fatal("devjunk is off but its items or options are shown")
	}
	for _, tb := range m.tabs {
		if tb.kind == "DIR" {
			t.Fatal("DIR tab shown for a switched-off module")
		}
	}

	// open the panel, move to devjunk, switch it on
	m.Update(key("m"))
	if m.st != stModules || !strings.Contains(m.View(), "Dev folders") {
		t.Fatal("module panel not shown")
	}
	t.Log("\n" + m.View())
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m.Update(key(" "))
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.st != stBrowse {
		t.Fatal("esc did not close the panel")
	}
	if v := m.View(); !strings.Contains(v, "node_modules") || !strings.Contains(v, "[i]") {
		t.Fatal("devjunk switched on but not shown")
	}

	// switch media off: its selected photo must not be processed
	m.Update(key("m"))
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m.Update(key(" "))
	m.Update(key("m"))
	for _, it := range m.selected() {
		if it.Module == med {
			t.Fatalf("%s is selected although media is off", it.Rel)
		}
	}
	if strings.Contains(m.View(), "a.jpg") {
		t.Error("media is off but a.jpg is listed")
	}
}

// A photo that is both compressible (media) and a duplicate copy (dupes)
// must be handled once: by dupes, which frees the most.
func TestFileSelectedByTwoModulesRunsOnce(t *testing.T) {
	t.Setenv("SPACE_SAVER_HOME", t.TempDir())
	root := t.TempDir()
	data := make([]byte, 400<<10)
	for i := range data {
		data[i] = byte(i * 7)
	}
	old := time.Now().Add(-48 * time.Hour)
	for i, p := range []string{"a/photo.jpg", "b/photo.jpg"} {
		full := filepath.Join(root, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, data, 0o644)
		ts := old.Add(time.Duration(i) * time.Hour)
		os.Chtimes(full, ts, ts)
	}
	m := New(root, []core.Module{media.New(), dupes.New()}, nil, t.TempDir())
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.Init()
	pump(t, m, func() bool { return m.st == stBrowse })

	sel := m.selected()
	items, dropped := runnable(sel)
	// media selected both photos, dupes selected b/photo.jpg (a is kept)
	if len(sel) != 3 || dropped != 1 || len(items) != 2 {
		t.Fatalf("selected %d, dropped %d, runnable %d", len(sel), dropped, len(items))
	}
	for _, it := range items {
		if strings.HasSuffix(filepath.ToSlash(it.Path), "b/photo.jpg") && it.Kind != "DUP" {
			t.Errorf("b/photo.jpg handled by %s, want dupes", it.Module.ID())
		}
	}
	m.Update(key("c"))
	if !strings.Contains(m.View(), "selected in two modules") {
		t.Error("confirm screen doesn't explain the overlap")
	}
}
