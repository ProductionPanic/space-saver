package media

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/ProductionPanic/space-saver/internal/core"
)

// photoLike makes a smooth image with mild noise (compresses like a photo).
func photoLike(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewPCG(1, 2))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			n := uint8(r.IntN(12))
			img.Set(x, y, color.RGBA{uint8(x*255/w) + n, uint8(y*255/h) + n, 128 + n, 255})
		}
	}
	return img
}

func fakeEXIF() []byte {
	payload := append([]byte("Exif\x00\x00"), bytes.Repeat([]byte("E"), 100)...)
	n := len(payload) + 2
	return append([]byte{0xFF, 0xE1, byte(n >> 8), byte(n)}, payload...)
}

func writeJPEG(t *testing.T, path string, q int, extra []byte) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, photoLike(1600, 1200), &jpeg.Options{Quality: q}); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	out := append([]byte{0xFF, 0xD8}, extra...)
	out = append(out, b[2:]...)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func item(t *testing.T, m *Module, path string) *core.Item {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	it, _ := m.Match(path, fsEntry{st})
	if it == nil {
		t.Fatalf("no item for %s", path)
	}
	it.Module = m
	it.Rel = filepath.Base(path)
	return it
}

func TestJPEGKeepsMetadataAndDate(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "photo.jpg")
	writeJPEG(t, p, 98, fakeEXIF())
	old := time.Date(2019, 7, 1, 12, 0, 0, 0, time.Local)
	os.Chtimes(p, old, old)

	m := &Module{}
	it := item(t, m, p)
	r := m.Process(context.Background(), it, core.Job{Mode: core.ModeApply, TmpDir: dir})
	if r.Status != core.StatusOK {
		t.Fatalf("status %v: %s", r.Status, r.Reason)
	}
	data, _ := os.ReadFile(p)
	if !bytes.Contains(data[:200], []byte("Exif\x00\x00EEEE")) {
		t.Error("EXIF segment lost")
	}
	if _, err := jpeg.Decode(bytes.NewReader(data)); err != nil {
		t.Errorf("result not a valid JPEG: %v", err)
	}
	st, _ := os.Stat(p)
	if !st.ModTime().Equal(old) {
		t.Errorf("mod time %v, want %v", st.ModTime(), old)
	}
	t.Logf("%d -> %d bytes", r.OldSize, r.NewSize)

	// second pass: already compressed -> not worth it
	it2 := item(t, m, p)
	r2 := m.Process(context.Background(), it2, core.Job{Mode: core.ModeApply, TmpDir: dir})
	if r2.Status != core.StatusSkipped {
		t.Errorf("second pass: got %v (%s), want skipped", r2.Status, r2.Reason)
	}
}

func TestMotionPhotoSkipped(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "mp.jpg")
	xmp := []byte("http://ns.adobe.com/xap/1.0/\x00<x GCamera:MotionPhoto=\"1\"/>")
	n := len(xmp) + 2
	writeJPEG(t, p, 98, append([]byte{0xFF, 0xE1, byte(n >> 8), byte(n)}, xmp...))
	m := &Module{}
	r := m.Process(context.Background(), item(t, m, p), core.Job{Mode: core.ModeApply, TmpDir: dir})
	if r.Status != core.StatusSkipped {
		t.Fatalf("got %v, want skipped", r.Status)
	}
}

func pathTools(t *testing.T) Tools {
	ff, err1 := exec.LookPath("ffmpeg")
	fp, err2 := exec.LookPath("ffprobe")
	if err1 != nil || err2 != nil {
		t.Skip("ffmpeg not on PATH")
	}
	return Tools{FFmpeg: ff, FFprobe: fp}
}

func makeVideo(t *testing.T, tools Tools, path string, extra ...string) {
	args := []string{"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=4",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=4"}
	args = append(args, extra...)
	args = append(args, path)
	if out, err := exec.Command(tools.FFmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("make video: %v\n%s", err, out)
	}
}

func TestVideoInPlace(t *testing.T) {
	tools := pathTools(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "clip.mp4")
	makeVideo(t, tools, p, "-c:v", "libx264", "-b:v", "20M", "-c:a", "aac")
	old := time.Date(2018, 3, 3, 3, 3, 3, 0, time.Local)
	os.Chtimes(p, old, old)

	m := &Module{tools: tools}
	var progressed bool
	r := m.Process(context.Background(), item(t, m, p), core.Job{Mode: core.ModeApply, TmpDir: dir, Progress: func(float64) { progressed = true }})
	if r.Status != core.StatusOK {
		t.Fatalf("status %v: %s", r.Status, r.Reason)
	}
	t.Logf("%d -> %d bytes, progress seen: %v", r.OldSize, r.NewSize, progressed)
	pr, err := m.probe(context.Background(), p)
	if err != nil || pr.VCodec != "hevc" || len(pr.AudioCodecs) != 1 {
		t.Fatalf("probe after: %+v %v", pr, err)
	}
	if st, _ := os.Stat(p); !st.ModTime().Equal(old) {
		t.Error("mod time not kept")
	}
	// now it is HEVC -> skipped
	r2 := m.Process(context.Background(), item(t, m, p), core.Job{Mode: core.ModeApply, TmpDir: dir})
	if r2.Status != core.StatusSkipped {
		t.Errorf("second pass %v (%s), want skipped", r2.Status, r2.Reason)
	}
}

// TestVideoHardwareEncoder runs a full encode with the GPU encoder this
// machine has (VideoToolbox on a Mac, NVENC on an NVIDIA box).
func TestVideoHardwareEncoder(t *testing.T) {
	pathTools(t)
	tools := DetectTools()
	if tools.HW == "" {
		t.Skip("no working hardware encoder")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "clip.mp4")
	makeVideo(t, tools, p, "-c:v", "libx264", "-b:v", "20M", "-c:a", "aac")
	m := &Module{tools: tools, encoder: tools.HWEnc}
	r := m.Process(context.Background(), item(t, m, p), core.Job{Mode: core.ModeApply, TmpDir: dir})
	if r.Status != core.StatusOK {
		t.Fatalf("%s: status %v: %s", tools.HWEnc, r.Status, r.Reason)
	}
	pr, err := m.probe(context.Background(), p)
	if err != nil || pr.VCodec != "hevc" {
		t.Fatalf("probe after: %+v %v", pr, err)
	}
	t.Logf("%s: %d -> %d bytes", tools.HWEnc, r.OldSize, r.NewSize)
}

func TestVideoConvertAVI(t *testing.T) {
	tools := pathTools(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "old.avi")
	makeVideo(t, tools, p, "-c:v", "mpeg4", "-q:v", "2", "-c:a", "pcm_s16le")
	m := &Module{tools: tools}
	r := m.Process(context.Background(), item(t, m, p), core.Job{Mode: core.ModeApply, TmpDir: dir})
	if r.Status != core.StatusOK {
		t.Fatalf("status %v: %s", r.Status, r.Reason)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Error("original .avi still there")
	}
	if r.NewPath != filepath.Join(dir, "old.mp4") {
		t.Errorf("new path %q", r.NewPath)
	}
	t.Logf("%d -> %d bytes", r.OldSize, r.NewSize)
}

func TestPreviewTouchesNothing(t *testing.T) {
	tools := pathTools(t)
	dir, prev := t.TempDir(), t.TempDir()
	p := filepath.Join(dir, "clip.mov")
	makeVideo(t, tools, p, "-c:v", "libx264", "-b:v", "15M", "-c:a", "aac")
	before, _ := os.ReadFile(p)
	m := &Module{tools: tools}
	r := m.Process(context.Background(), item(t, m, p), core.Job{Mode: core.ModePreview, TmpDir: dir, PreviewDir: prev})
	if r.Status != core.StatusOK {
		t.Fatalf("status %v: %s", r.Status, r.Reason)
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(before, after) {
		t.Error("preview changed the original")
	}
	entries, _ := os.ReadDir(prev)
	if len(entries) != 2 {
		t.Errorf("preview dir has %d files, want 2", len(entries))
	}
}

func TestCancelKeepsOriginal(t *testing.T) {
	tools := pathTools(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "clip.mp4")
	makeVideo(t, tools, p, "-c:v", "libx264", "-b:v", "20M")
	before, _ := os.ReadFile(p)
	ctx, cancel := context.WithCancel(context.Background())
	m := &Module{tools: tools}
	go func() { time.Sleep(300 * time.Millisecond); cancel() }()
	r := m.Process(ctx, item(t, m, p), core.Job{Mode: core.ModeApply, TmpDir: dir})
	after, _ := os.ReadFile(p)
	if r.Status == core.StatusOK {
		t.Skip("finished before cancel")
	}
	if r.Status != core.StatusCanceled || !bytes.Equal(before, after) {
		t.Errorf("status %v, original intact: %v", r.Status, bytes.Equal(before, after))
	}
}

// fsEntry adapts os.FileInfo to fs.DirEntry for Match.
type fsEntry struct{ os.FileInfo }

func (e fsEntry) Type() os.FileMode          { return e.Mode().Type() }
func (e fsEntry) Info() (os.FileInfo, error) { return e.FileInfo, nil }

func TestDetectTools(t *testing.T) {
	tools := DetectTools()
	t.Logf("ffmpeg=%s hw=%q (%s) · %s", tools.FFmpeg, tools.HW, tools.HWEnc, tools.Summary())
}

func TestTypeScriptAndGoModAreNotVideos(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "app.ts"), []byte("export const x: number = 1;\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n\ngo 1.26\n"), 0o644)
	m := &Module{tools: Tools{FFmpeg: "ffmpeg", FFprobe: "ffprobe"}}
	for _, name := range []string{"app.ts", "go.mod"} {
		st, _ := os.Stat(filepath.Join(dir, name))
		if it, _ := m.Match(filepath.Join(dir, name), fsEntry{st}); it != nil {
			t.Errorf("%s matched as %s", name, it.Kind)
		}
	}
}

func TestRealTransportStreamIsVideo(t *testing.T) {
	tools := pathTools(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "rec.ts")
	makeVideo(t, tools, p, "-c:v", "libx264", "-c:a", "aac", "-f", "mpegts")
	m := &Module{tools: tools}
	st, _ := os.Stat(p)
	if it, _ := m.Match(p, fsEntry{st}); it == nil || it.Kind != kindVideo {
		t.Fatalf("real .ts not matched as video: %+v", it)
	}
}
