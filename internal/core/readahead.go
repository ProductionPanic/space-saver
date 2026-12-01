package core

import (
	"io/fs"
	"os"
)

// readAhead lists directories in the background, so the disk is already
// busy with the next directories while the modules look at this one.
//
// Measured on macOS (APFS, 1.3M files): a few readers are as fast as many,
// since the file system answers listing requests about one at a time anyway.
// Looking up every file's details (lstat) ahead of time cost more than it
// saved, because most modules only need them for some files.
type readAhead struct {
	sem chan struct{}
}

func newReadAhead() *readAhead { return &readAhead{sem: make(chan struct{}, 4)} }

type listing struct {
	done    chan struct{}
	entries []fs.DirEntry
	err     error
}

func (l *listing) wait() ([]fs.DirEntry, error) {
	<-l.done
	return l.entries, l.err
}

// read starts listing dir and returns at once.
func (r *readAhead) read(dir string) *listing {
	l := &listing{done: make(chan struct{})}
	go func() {
		r.sem <- struct{}{}
		defer func() { <-r.sem }()
		defer close(l.done)
		l.entries, l.err = os.ReadDir(dir) // sorted by name, like WalkDir
	}()
	return l
}
