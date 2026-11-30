package dupes

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

const headSize = 64 << 10

type digest [sha256.Size]byte

func headHash(path string) (digest, error) {
	f, err := os.Open(path)
	if err != nil {
		return digest{}, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.CopyN(h, f, headSize); err != nil && err != io.EOF {
		return digest{}, err
	}
	return digest(h.Sum(nil)), nil
}

func fullHash(path string) (digest, error) {
	f, err := os.Open(path)
	if err != nil {
		return digest{}, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return digest{}, err
	}
	return digest(h.Sum(nil)), nil
}

// hasher hashes files in parallel and reports progress.
type hasher struct {
	progress func(string)
	mu       sync.Mutex
	done     int
	errs     int
	last     time.Time
}

func newHasher(progress func(string)) *hasher { return &hasher{progress: progress} }

// split hashes every candidate with fn and returns the subsets (of 2 or
// more) that share a hash. Unreadable files are dropped.
func (h *hasher) split(l []candidate, fn func(string) (digest, error)) [][]candidate {
	sums := make([]digest, len(l))
	ok := make([]bool, len(l))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, c := range l {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			d, err := fn(c.path)
			h.tick(c.path, err)
			sums[i], ok[i] = d, err == nil
		}()
	}
	wg.Wait()
	by := map[digest][]candidate{}
	var order []digest
	for i, c := range l {
		if !ok[i] {
			continue
		}
		if by[sums[i]] == nil {
			order = append(order, sums[i])
		}
		by[sums[i]] = append(by[sums[i]], c)
	}
	var out [][]candidate
	for _, d := range order {
		if len(by[d]) > 1 {
			out = append(out, by[d])
		}
	}
	return out
}

func (h *hasher) tick(path string, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.done++
	if err != nil {
		h.errs++
	}
	if h.progress != nil && time.Since(h.last) > 100*time.Millisecond {
		h.last = time.Now()
		h.progress(fmt.Sprintf("comparing files (%d read) %s", h.done, path))
	}
}
