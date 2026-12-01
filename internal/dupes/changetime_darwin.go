package dupes

import (
	"os"
	"syscall"
)

// changeTime is the inode change time (ctime), which programs can't set.
func changeTime(fi os.FileInfo) int64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return st.Ctimespec.Nano()
	}
	return 0
}
