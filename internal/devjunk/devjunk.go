// Package devjunk is the space-saver module for leftover dependency and build
// folders of software projects: node_modules, target, .venv and friends. It
// only claims a folder when the project file that produces it sits next to it
// (or, for virtualenvs, inside it), and moves folders to the Recycle Bin /
// Trash unless told to delete them permanently.
package devjunk

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ProductionPanic/space-saver/internal/core"
)

const kindDir = "DIR"

var idleSteps = []time.Duration{0, 30 * 24 * time.Hour, 90 * 24 * time.Hour, 180 * 24 * time.Hour, 365 * 24 * time.Hour}

type itemData struct {
	rule *rule
	idle time.Duration // time since the project was last touched
	pnpm bool
}

type Module struct {
	idleIdx   int
	permanent bool
	items     []*core.Item
	now       func() time.Time
}

func New() *Module { return &Module{idleIdx: 2, now: time.Now} }

func (m *Module) ID() string   { return "devjunk" }
func (m *Module) Name() string { return "Dev folders" }
func (m *Module) Info() string { return "" }

func (m *Module) Options() []core.Option {
	return []core.Option{
		{Key: "i", Label: "Select projects idle", Value: func() string {
			if d := idleSteps[m.idleIdx]; d > 0 {
				return "≥ " + fmtIdle(d)
			}
			return "any"
		}, Cycle: func() {
			m.idleIdx = (m.idleIdx + 1) % len(idleSteps)
			for _, it := range m.items {
				if !it.Done {
					it.Selected = m.defaultSelected(it)
				}
			}
		}},
		{Key: "d", Label: "Remove to", Value: func() string {
			if m.permanent {
				return "deleted permanently"
			}
			return trashName()
		}, Cycle: func() { m.permanent = !m.permanent }},
	}
}

func (m *Module) defaultSelected(it *core.Item) bool {
	return it.Data.(itemData).idle >= idleSteps[m.idleIdx]
}

func (m *Module) Match(path string, d fs.DirEntry) (*core.Item, bool) {
	if !d.IsDir() {
		return nil, false
	}
	if d.Name() == ".git" {
		return nil, true // never look inside a repository's internals
	}
	r := match(path, d.Name())
	if r == nil {
		return nil, false
	}
	size := dirSize(path)
	last := projectActivity(filepath.Dir(path))
	data := itemData{rule: r, idle: max(0, m.now().Sub(last))}
	if strings.EqualFold(d.Name(), "node_modules") {
		if st, err := os.Stat(filepath.Join(path, ".pnpm")); err == nil && st.IsDir() {
			data.pnpm = true
		}
	}
	note := r.eco + " · idle " + fmtIdle(data.idle)
	if data.pnpm {
		note += " · pnpm: hard links, frees less"
	}
	it := &core.Item{
		Path: path, Kind: kindDir, Size: size, ModTime: last,
		Actionable: true, Note: note, Data: data,
	}
	it.Selected = m.defaultSelected(it)
	m.items = append(m.items, it)
	return it, true
}

func (m *Module) Estimate(it *core.Item) int64 { return it.Size }

func (m *Module) ConfirmLines(items []*core.Item) []string {
	var size int64
	ecos := map[string]int{}
	var order []string
	for _, it := range items {
		size += it.Size
		e := it.Data.(itemData).rule.eco
		if ecos[e] == 0 {
			order = append(order, e)
		}
		ecos[e]++
	}
	var parts []string
	for _, e := range order {
		parts = append(parts, fmt.Sprintf("%s %d", e, ecos[e]))
	}
	where := "moved to the " + trashName() + " (empty it to actually free the space)"
	if m.permanent {
		where = "deleted permanently"
	}
	return []string{
		fmt.Sprintf("%d folders (%s): %s", len(items), core.HumanBytes(size), strings.Join(parts, " · ")),
		"They will be " + where + ".",
		"These folders are rebuilt by the project's own tooling (npm install, cargo build, …) the next time you work on it.",
	}
}

func (m *Module) CanPreview() bool { return false }

func (m *Module) Lane(*core.Item) string { return "remove" }

func (m *Module) LaneWorkers(string) int {
	if m.permanent {
		return 4
	}
	return 1 // the shell's recycle operation is not something to run in parallel
}

func (m *Module) Process(ctx context.Context, it *core.Item, job core.Job) core.Result {
	res := core.Result{OldSize: it.Size}
	st, err := os.Lstat(it.Path)
	switch {
	case err != nil:
		res.Status, res.Reason = core.StatusSkipped, "already gone"
		return res
	case !st.IsDir():
		res.Status, res.Reason = core.StatusFailed, "no longer a folder"
		return res
	}
	if m.permanent {
		err = removeAll(it.Path)
	} else {
		err = moveToTrash(it.Path)
	}
	if err != nil {
		res.Status, res.Reason = core.StatusFailed, err.Error()
		return res
	}
	res.Status, res.NewSize = core.StatusOK, 0
	return res
}

// removeAll is os.RemoveAll that also copes with read-only files.
func removeAll(path string) error {
	if err := os.RemoveAll(path); err == nil {
		return nil
	}
	filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err == nil {
			os.Chmod(p, 0o777)
		}
		return nil
	})
	return os.RemoveAll(path)
}

func dirSize(path string) int64 {
	var total int64
	filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

// projectActivity estimates when a project was last worked on: the newest
// modification time of its files (a few levels deep, ignoring junk folders),
// and of git's index and HEAD, which change on commits, checkouts and adds.
func projectActivity(dir string) time.Time {
	var newest time.Time
	seen := 0
	take := func(t time.Time) {
		if t.After(newest) {
			newest = t
		}
	}
	for _, f := range []string{filepath.Join(dir, ".git", "index"), filepath.Join(dir, ".git", "HEAD")} {
		if st, err := os.Stat(f); err == nil {
			take(st.ModTime())
		}
	}
	base := strings.Count(dir, string(filepath.Separator))
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if seen++; seen > 5000 {
			return fs.SkipAll
		}
		if d.IsDir() {
			name := strings.ToLower(d.Name())
			if p != dir && (strings.HasPrefix(name, ".") || junkNames[name] || strings.HasPrefix(name, "cmake-build-") ||
				strings.Count(p, string(filepath.Separator))-base > 3) {
				return fs.SkipDir
			}
			return nil
		}
		if info, err := d.Info(); err == nil {
			take(info.ModTime())
		}
		return nil
	})
	return newest
}

func fmtIdle(d time.Duration) string {
	days := int(d.Hours() / 24)
	switch {
	case days < 1:
		return "today"
	case days < 60:
		return fmt.Sprintf("%dd", days)
	case days < 730:
		return fmt.Sprintf("%d mo", days/30)
	default:
		return fmt.Sprintf("%d yr", days/365)
	}
}
