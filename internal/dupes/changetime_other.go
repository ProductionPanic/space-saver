//go:build !darwin && !linux

package dupes

import "os"

// changeTime is not available here; the cache then relies on size and
// modification time alone.
func changeTime(os.FileInfo) int64 { return 0 }
