package core

import (
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/ProductionPanic/space-saver/internal/history"
)

type WalkProgress struct {
	Count int
	Bytes int64
	Dir   string
}

type WalkResult struct {
	Items      []*Item
	Unreadable int
	Err        error
}

const rootGroup = "(this folder)"

// Walk goes through root once and lets every module look at every entry.
// A directory is skipped as soon as any module asks for it.
func Walk(root string, mods []Module, hist *history.History, progress func(WalkProgress)) WalkResult {
	var (
		res   WalkResult
		bytes int64
		last  time.Time
	)
	add := func(m Module, it *Item) {
		it.Module = m
		it.Rel, _ = filepath.Rel(root, it.Path)
		it.Group = rootGroup
		if i := strings.IndexRune(it.Rel, filepath.Separator); i >= 0 {
			it.Group = it.Rel[:i]
		}
		if hist != nil {
			if e, ok := hist.Lookup(m.ID(), it.Path, it.Size, it.ModTime); ok {
				it.Done = true
				it.Selected = false
				if e.Result == "ok" {
					it.Note = "done earlier"
				} else {
					it.Note = "earlier: " + strings.TrimPrefix(e.Result, "skip: ")
				}
			}
		}
		res.Items = append(res.Items, it)
		bytes += it.Size
	}

	res.Err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			res.Unreadable++
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() && p != root {
			name := d.Name()
			if strings.EqualFold(name, "$RECYCLE.BIN") || name == "System Volume Information" {
				return fs.SkipDir
			}
		}
		skip := false
		for _, m := range mods {
			it, s := m.Match(p, d)
			if it != nil {
				add(m, it)
			}
			skip = skip || s
		}
		if progress != nil && time.Since(last) > 100*time.Millisecond {
			last = time.Now()
			dir := p
			if !d.IsDir() {
				dir = filepath.Dir(p)
			}
			progress(WalkProgress{Count: len(res.Items), Bytes: bytes, Dir: dir})
		}
		if skip && d.IsDir() && p != root {
			return fs.SkipDir
		}
		return nil
	})
	if res.Err != nil {
		return res
	}
	for _, m := range mods {
		f, ok := m.(Finalizer)
		if !ok {
			continue
		}
		items := f.Finalize(func(status string) {
			if progress != nil {
				progress(WalkProgress{Count: len(res.Items), Bytes: bytes, Dir: m.Name() + ": " + status})
			}
		})
		for _, it := range items {
			add(m, it)
		}
	}
	return res
}
