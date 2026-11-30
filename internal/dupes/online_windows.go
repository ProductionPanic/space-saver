package dupes

import (
	"os"
	"syscall"
)

const (
	fileAttributeOffline            = 0x1000
	fileAttributeRecallOnOpen       = 0x40000
	fileAttributeRecallOnDataAccess = 0x400000
)

// onlineOnly reports whether a file's content lives only in the cloud (for
// example OneDrive "files on demand"). Reading it would download it, so such
// files are not compared.
func onlineOnly(info os.FileInfo) bool {
	a, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && a.FileAttributes&(fileAttributeOffline|fileAttributeRecallOnOpen|fileAttributeRecallOnDataAccess) != 0
}
