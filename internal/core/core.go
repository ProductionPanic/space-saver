// Package core holds everything that is shared between scanner modules:
// the Item/Module types, the folder walker and the job runner. A module
// (media compression, leftover dev folders, ...) only decides which files or
// folders it cares about and how to process one of them; the walking,
// selection UI, confirmation, progress, history and logging are generic.
package core

import (
	"context"
	"fmt"
	"io/fs"
	"time"
)

// Item is one thing a module found: a file or a whole folder.
type Item struct {
	Module     Module
	Path       string
	Rel        string // path relative to the scan root
	Group      string // top-level folder below the scan root
	Kind       string // short label shown in the list, e.g. "IMG", "VID", "DIR"
	Size       int64
	ModTime    time.Time
	Actionable bool   // module can do something with it
	Note       string // short remark shown in the list
	Done       bool   // handled in an earlier run (from history)
	Selected   bool
	Data       any // module-private data
}

type Status int

const (
	StatusOK Status = iota
	StatusSkipped
	StatusFailed
	StatusCanceled
)

func (s Status) String() string {
	return [...]string{"OK", "SKIPPED", "FAILED", "CANCELED"}[s]
}

type Result struct {
	Item    *Item
	Status  Status
	OldSize int64
	NewSize int64
	NewPath string // set when the item moved (e.g. .avi -> .mp4) or was deleted ("")
	Reason  string
}

func (r Result) Saved() int64 {
	if r.Status != StatusOK {
		return 0
	}
	return r.OldSize - r.NewSize
}

type Mode int

const (
	ModeApply   Mode = iota // really change things
	ModePreview             // write results to PreviewDir, touch nothing
)

// Job carries per-run context to Module.Process.
type Job struct {
	Mode       Mode
	PreviewDir string
	TmpDir     string
	Progress   func(frac float64) // optional fine-grained progress (0..1)
}

// Option is a setting a module exposes in the UI; pressing Key cycles it.
type Option struct {
	Key   string
	Label string
	Value func() string
	Cycle func()
}

// Module is a pluggable scanner/processor.
type Module interface {
	ID() string   // stable id, used for history and the -m flag
	Name() string // human name
	Info() string // one status line for the header (tools found etc.), may be ""

	// Match is called for every directory and file during the walk.
	// Return an item to list it; return skipDir=true to not descend into a
	// directory (for example because the module claimed the whole folder).
	Match(path string, d fs.DirEntry) (it *Item, skipDir bool)

	Options() []Option
	Estimate(it *Item) int64             // rough expected saving in bytes
	ConfirmLines(items []*Item) []string // shown before applying
	CanPreview() bool

	// Lane groups items that share a worker pool; LaneWorkers says how many
	// items of that lane may be processed at the same time.
	Lane(it *Item) string
	LaneWorkers(lane string) int

	Process(ctx context.Context, it *Item, job Job) Result
}

// Finalizer is an optional interface for modules that can only decide once
// the whole folder has been seen, such as duplicate detection. Such a module
// returns nil from Match and remembers candidates; after the walk, Finalize
// returns the items to list. progress may be called (throttled) to show what
// it is doing.
type Finalizer interface {
	Finalize(progress func(status string)) []*Item
}

// SkipError marks an item that was deliberately not processed.
type SkipError struct{ Reason string }

func (e SkipError) Error() string { return e.Reason }

func Skip(format string, a ...any) error { return SkipError{Reason: fmt.Sprintf(format, a...)} }

func HumanBytes(b int64) string {
	sign := ""
	if b < 0 {
		sign, b = "-", -b
	}
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%s%d B", sign, b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%s%.1f %cB", sign, float64(b)/float64(div), "KMGTPE"[exp])
}
