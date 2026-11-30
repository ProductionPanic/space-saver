//go:build !windows

package dupes

import "os"

func onlineOnly(os.FileInfo) bool { return false }
