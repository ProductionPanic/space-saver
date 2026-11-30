//go:build !windows

package devjunk

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
)

func trashName() string { return "Trash" }

// moveToTrash moves path into the user's trash: ~/.Trash on macOS, the
// freedesktop.org trash ($XDG_DATA_HOME/Trash) elsewhere. Only works when the
// folder is on the same drive as the trash; otherwise it says so instead of
// copying gigabytes around.
func moveToTrash(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	var filesDir, infoDir string
	if runtime.GOOS == "darwin" {
		filesDir = filepath.Join(home, ".Trash")
	} else {
		data := os.Getenv("XDG_DATA_HOME")
		if data == "" {
			data = filepath.Join(home, ".local", "share")
		}
		filesDir = filepath.Join(data, "Trash", "files")
		infoDir = filepath.Join(data, "Trash", "info")
		if err := os.MkdirAll(infoDir, 0o700); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return err
	}
	name := filepath.Base(abs)
	for i := 2; ; i++ {
		if _, err := os.Lstat(filepath.Join(filesDir, name)); os.IsNotExist(err) {
			break
		}
		name = filepath.Base(abs) + " " + strconv.Itoa(i)
	}
	if infoDir != "" {
		info := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n",
			(&url.URL{Path: abs}).EscapedPath(), time.Now().Format("2006-01-02T15:04:05"))
		if err := os.WriteFile(filepath.Join(infoDir, name+".trashinfo"), []byte(info), 0o600); err != nil {
			return err
		}
	}
	if err := os.Rename(abs, filepath.Join(filesDir, name)); err != nil {
		if infoDir != "" {
			os.Remove(filepath.Join(infoDir, name+".trashinfo"))
		}
		if errors.Is(err, syscall.EXDEV) {
			return fmt.Errorf("on another drive than the Trash; use permanent delete (d)")
		}
		return err
	}
	return nil
}
