package core

import (
	"context"
	"sort"
	"sync"

	"github.com/ProductionPanic/space-saver/internal/history"
)

// Events sent by Run.
type (
	JobStarted  struct{ Item *Item }
	JobProgress struct {
		Item *Item
		Frac float64
	}
	JobFinished struct{ Result Result }
	RunFinished struct{}
)

type RunConfig struct {
	Mode       Mode
	PreviewDir string
	TmpDir     string
	Hist       *history.History // nil = don't record
	Log        *history.Logger  // nil = don't log
}

type laneKey struct {
	m    Module
	lane string
}

// Run processes items, each module lane with its own worker pool, biggest
// items first. It sends events on ch and RunFinished at the very end.
// Cancelling ctx stops starting new items and aborts running ones where the
// module supports that.
func Run(ctx context.Context, items []*Item, cfg RunConfig, ch chan<- any) {
	lanes := map[laneKey][]*Item{}
	for _, it := range items {
		k := laneKey{it.Module, it.Module.Lane(it)}
		lanes[k] = append(lanes[k], it)
	}
	var wg sync.WaitGroup
	for k, list := range lanes {
		sort.Slice(list, func(i, j int) bool { return list[i].Size > list[j].Size })
		n := max(1, k.m.LaneWorkers(k.lane))
		feed := make(chan *Item)
		for range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for it := range feed {
					runOne(ctx, it, cfg, ch)
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer close(feed)
			for _, it := range list {
				select {
				case feed <- it:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	wg.Wait()
	ch <- RunFinished{}
}

func runOne(ctx context.Context, it *Item, cfg RunConfig, ch chan<- any) {
	if ctx.Err() != nil {
		return
	}
	ch <- JobStarted{Item: it}
	job := Job{
		Mode: cfg.Mode, PreviewDir: cfg.PreviewDir, TmpDir: cfg.TmpDir,
		Progress: func(f float64) {
			select { // progress is best-effort, never block on it
			case ch <- JobProgress{Item: it, Frac: f}:
			default:
			}
		},
	}
	r := it.Module.Process(ctx, it, job)
	r.Item = it
	if r.OldSize == 0 {
		r.OldSize = it.Size
	}

	if cfg.Log != nil && r.Status != StatusCanceled {
		line := it.Path
		if r.NewPath != "" && r.NewPath != it.Path {
			line += " => " + r.NewPath
		}
		cfg.Log.Printf("%-8s\t%10s -> %10s\t%s\t%s", r.Status, HumanBytes(r.OldSize), HumanBytes(r.NewSize), line, r.Reason)
	}
	if cfg.Hist != nil && cfg.Mode == ModeApply {
		id := it.Module.ID()
		switch r.Status {
		case StatusOK:
			p := it.Path
			if r.NewPath != "" {
				p = r.NewPath
			}
			cfg.Hist.Record(id, p, r.NewSize, it.ModTime, "ok")
		case StatusSkipped:
			cfg.Hist.Record(id, it.Path, it.Size, it.ModTime, "skip: "+r.Reason)
		}
	}
	ch <- JobFinished{Result: r}
}
