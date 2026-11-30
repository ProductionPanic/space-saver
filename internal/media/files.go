package media

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ProductionPanic/space-saver/internal/core"
)

const tmpSuffix = ".space-saver-tmp"

func unchanged(it *core.Item) error {
	st, err := os.Stat(it.Path)
	if err != nil {
		return err
	}
	if st.Size() != it.Size || !st.ModTime().Equal(it.ModTime) {
		return fmt.Errorf("file changed while compressing, left alone")
	}
	return nil
}

func copyInto(dst *os.File, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if _, err := io.Copy(dst, in); err != nil {
		return err
	}
	return dst.Sync()
}

// replaceInPlace overwrites the original's contents (instead of delete +
// rename), so sync clients and backup tools see a new version of the same
// file and keep its sharing, links and version history. The modification
// date is restored.
func replaceInPlace(it *core.Item, newFile string) error {
	if err := unchanged(it); err != nil {
		return err
	}
	f, err := os.OpenFile(it.Path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	if err := copyInto(f, newFile); err != nil {
		f.Close()
		return fmt.Errorf("writing failed, the original may be damaged (restore it from a backup): %w", err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chtimes(it.Path, it.ModTime, it.ModTime)
}

// convertReplace writes the new .mp4 next to the original and then removes
// the original.
func convertReplace(it *core.Item, newFile string) (string, error) {
	if err := unchanged(it); err != nil {
		return "", err
	}
	newPath := strings.TrimSuffix(it.Path, filepath.Ext(it.Path)) + ".mp4"
	f, err := os.OpenFile(newPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return "", core.Skip("%s already exists", filepath.Base(newPath))
		}
		return "", err
	}
	if err := copyInto(f, newFile); err != nil {
		f.Close()
		os.Remove(newPath)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(newPath)
		return "", err
	}
	os.Chtimes(newPath, it.ModTime, it.ModTime)
	if err := os.Remove(it.Path); err != nil {
		return newPath, fmt.Errorf("new .mp4 written but original not removed: %w", err)
	}
	return newPath, nil
}

// writePreview copies the original and the compressed version side by side
// into dir. note (may be nil) is the "not worth it" verdict, so it still
// shows up in the results.
func writePreview(dir string, it *core.Item, compressed, newExt string, note error, res *core.Result) error {
	base := strings.NewReplacer(`\`, "__", "/", "__", ":", "").Replace(it.Rel)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	comp := filepath.Join(dir, stem+".2-compressed"+newExt)
	if err := copyFile(compressed, comp); err != nil {
		return err
	}
	if err := copyFile(it.Path, filepath.Join(dir, stem+".1-original"+filepath.Ext(base))); err != nil {
		return err
	}
	res.NewPath = comp
	if note != nil {
		res.Reason = "would keep original: " + note.Error()
	}
	return nil
}

func copyFile(src, dst string) error {
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if err := copyInto(out, src); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
