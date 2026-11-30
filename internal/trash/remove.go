// Package trash removes files and folders for modules: to the Recycle Bin
// (Windows) or Trash (macOS, Linux), or permanently.
package trash

import (
	"io/fs"
	"os"
	"path/filepath"
)

// RemoveAll deletes path permanently, also when it contains read-only files.
func RemoveAll(path string) error {
	if err := os.RemoveAll(path); err == nil {
		return nil
	}
	filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err == nil {
			os.Chmod(p, 0o777)
		}
		return nil
	})
	return os.RemoveAll(path)
}

// Remove moves path to the trash, or deletes it permanently.
func Remove(path string, permanent bool) error {
	if permanent {
		return RemoveAll(path)
	}
	return Move(path)
}

// Where describes where Remove puts things, for confirmation screens.
func Where(permanent bool) string {
	if permanent {
		return "deleted permanently"
	}
	return "moved to the " + Name() + " (empty it to actually free the space)"
}
