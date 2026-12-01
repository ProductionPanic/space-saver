// Package dupes is the space-saver module for duplicate files: files with
// exactly the same content in more than one place. One copy of every group is
// always kept; the others can be moved to the Recycle Bin / Trash.
package dupes

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ProductionPanic/space-saver/internal/core"
	"github.com/ProductionPanic/space-saver/internal/trash"
)

const (
	kindDup = "DUP"
	// Smaller files are not worth the reading (and the list clutter).
	minSize = 100 << 10
)

type keepRule int

const (
	keepOldest keepRule = iota
	keepNewest
	keepShortest
)

var keepNames = []string{"oldest", "newest", "shortest path"}

type candidate struct {
	path string
	size int64
	mod  time.Time
	chg  int64 // change time, see changeTime
}

type group struct {
	items  []*core.Item
	keeper *core.Item
}

type itemData struct {
	g *group
}

type Module struct {
	keep      keepRule
	permanent bool
	cands     []candidate
	groups    []*group
	cloudOnly int
	readErrs  int
	root      string // first directory Match sees: the scan root
}

func New() *Module { return &Module{} }

func (m *Module) ID() string   { return "dupes" }
func (m *Module) Name() string { return "Duplicates" }

func (m *Module) Info() string {
	var parts []string
	if m.cloudOnly > 0 {
		parts = append(parts, fmt.Sprintf("%d online-only files not compared (not downloaded)", m.cloudOnly))
	}
	if m.readErrs > 0 {
		parts = append(parts, fmt.Sprintf("%d files unreadable", m.readErrs))
	}
	return strings.Join(parts, " · ")
}

func (m *Module) Options() []core.Option {
	return []core.Option{
		{Key: "o", Label: "Keep", Value: func() string { return keepNames[m.keep] }, Cycle: func() {
			m.keep = (m.keep + 1) % keepRule(len(keepNames))
			for _, g := range m.groups {
				m.applyKeep(g)
			}
		}},
		{Key: "r", Label: "Remove copies to", Value: func() string {
			if m.permanent {
				return "deleted permanently"
			}
			return trash.Name()
		}, Cycle: func() { m.permanent = !m.permanent }},
	}
}

func (m *Module) Match(path string, d fs.DirEntry) (*core.Item, bool) {
	if d.IsDir() {
		if m.root == "" {
			m.root = path // Walk shows the root first
		}
		return nil, strings.HasPrefix(d.Name(), ".") // .git and friends
	}
	if !d.Type().IsRegular() {
		return nil, false
	}
	info, err := d.Info()
	if err != nil || info.Size() < minSize {
		return nil, false
	}
	if onlineOnly(info) {
		m.cloudOnly++
		return nil, false
	}
	m.cands = append(m.cands, candidate{path: filepath.Clean(path), size: info.Size(), mod: info.ModTime(), chg: changeTime(info)})
	return nil, false
}

// Finalize finds the duplicate groups: same size, then same first 64 KB, then
// same full content (SHA-256). Hard links to one file are not duplicates.
func (m *Module) Finalize(progress func(string)) []*core.Item {
	cands, root := m.cands, m.root
	m.cands, m.root = nil, ""

	cache := loadHashCache()
	defer func() {
		seen := make(map[string]bool, len(cands))
		for _, c := range cands {
			seen[c.path] = true
		}
		cache.prune(root, seen)
		cache.save()
	}()
	head, full := cache.cached(kindHead, headHash), cache.cached(kindFull, fullHash)

	bySize := map[int64][]candidate{}
	for _, c := range cands {
		bySize[c.size] = append(bySize[c.size], c)
	}
	var sameSize [][]candidate
	for _, l := range bySize {
		if len(l) > 1 {
			sameSize = append(sameSize, l)
		}
	}

	h := newHasher(progress)
	var sets [][]candidate
	for _, l := range sameSize {
		for _, sub := range h.split(l, head) {
			if sub[0].size <= headSize {
				sets = append(sets, sub) // the head was the whole file
				continue
			}
			sets = append(sets, h.split(sub, full)...)
		}
	}
	m.readErrs = h.errs

	var items []*core.Item
	for _, set := range sets {
		set = withoutHardLinks(set)
		if len(set) < 2 {
			continue
		}
		g := &group{}
		for _, c := range set {
			it := &core.Item{Path: c.path, Kind: kindDup, Size: c.size, ModTime: c.mod, Data: itemData{g: g}}
			g.items = append(g.items, it)
		}
		m.applyKeep(g)
		m.groups = append(m.groups, g)
		items = append(items, g.items...)
	}
	return items
}

// applyKeep picks the copy to keep under the current rule; it can't be
// selected. All other copies are selected (unless handled before).
func (m *Module) applyKeep(g *group) {
	l := append([]*core.Item(nil), g.items...)
	sort.SliceStable(l, func(i, j int) bool {
		a, b := l[i], l[j]
		switch m.keep {
		case keepNewest:
			if !a.ModTime.Equal(b.ModTime) {
				return a.ModTime.After(b.ModTime)
			}
		case keepShortest:
			if len(a.Path) != len(b.Path) {
				return len(a.Path) < len(b.Path)
			}
		}
		if !a.ModTime.Equal(b.ModTime) {
			return a.ModTime.Before(b.ModTime)
		}
		if len(a.Path) != len(b.Path) {
			return len(a.Path) < len(b.Path)
		}
		return a.Path < b.Path
	})
	g.keeper = l[0]
	for _, it := range g.items {
		if it == g.keeper {
			it.Actionable, it.Selected = false, false
			n := len(g.items) - 1
			it.Note = fmt.Sprintf("kept · %d copies elsewhere", n)
			if n == 1 {
				it.Note = "kept · 1 copy elsewhere"
			}
			continue
		}
		it.Actionable = true
		it.Selected = !it.Done
		it.Note = "copy of " + shortPath(g.keeper.Path)
	}
}

func shortPath(p string) string {
	return filepath.Join(filepath.Base(filepath.Dir(p)), filepath.Base(p))
}

func (m *Module) Estimate(it *core.Item) int64 { return it.Size }

func (m *Module) ConfirmLines(items []*core.Item) []string {
	var size int64
	groups := map[*group]bool{}
	for _, it := range items {
		size += it.Size
		groups[it.Data.(itemData).g] = true
	}
	return []string{
		fmt.Sprintf("%d duplicate copies (%s) from %d groups.", len(items), core.HumanBytes(size), len(groups)),
		"One copy of every file is always kept (the " + keepNames[m.keep] + " one); the rest are " + trash.Where(m.permanent) + ".",
		"Right before removing a copy, the kept file is checked to still exist unchanged.",
	}
}

func (m *Module) CanPreview() bool { return false }

func (m *Module) Lane(*core.Item) string { return "remove" }

func (m *Module) LaneWorkers(string) int {
	if m.permanent {
		return 4
	}
	return 1
}

func (m *Module) Process(ctx context.Context, it *core.Item, job core.Job) core.Result {
	res := core.Result{OldSize: it.Size}
	fail := func(status core.Status, format string, a ...any) core.Result {
		res.Status, res.Reason = status, fmt.Sprintf(format, a...)
		return res
	}
	g := it.Data.(itemData).g
	k := g.keeper
	if k == it {
		return fail(core.StatusSkipped, "this is the copy that is kept")
	}
	ks, err := os.Stat(k.Path)
	if err != nil {
		return fail(core.StatusFailed, "kept copy %s is gone, this one stays", shortPath(k.Path))
	}
	if ks.Size() != k.Size || !ks.ModTime().Equal(k.ModTime) {
		return fail(core.StatusFailed, "kept copy %s changed, this one stays", shortPath(k.Path))
	}
	st, err := os.Stat(it.Path)
	if err != nil {
		return fail(core.StatusSkipped, "already gone")
	}
	if st.Size() != it.Size || !st.ModTime().Equal(it.ModTime) {
		return fail(core.StatusFailed, "file changed since the scan, left alone")
	}
	if os.SameFile(ks, st) {
		return fail(core.StatusSkipped, "same file as the kept copy (link)")
	}
	if err := trash.Remove(it.Path, m.permanent); err != nil {
		return fail(core.StatusFailed, "%v", err)
	}
	res.Status, res.NewSize = core.StatusOK, 0
	return res
}

// withoutHardLinks drops entries that are the same file on disk as an
// earlier entry: removing a hard link frees nothing.
func withoutHardLinks(set []candidate) []candidate {
	var out []candidate
	var infos []os.FileInfo
next:
	for _, c := range set {
		st, err := os.Stat(c.path)
		if err != nil {
			continue
		}
		for _, o := range infos {
			if os.SameFile(o, st) {
				continue next
			}
		}
		infos = append(infos, st)
		out = append(out, c)
	}
	return out
}
