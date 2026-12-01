package media

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ProductionPanic/space-saver/internal/core"
)

type Encoder int

const (
	EncX265         Encoder = iota // CPU, best quality per MB, slow
	EncNVENC                       // NVIDIA GPU, much faster, files a bit larger
	EncVideoToolbox                // Apple media engine, much faster, files a bit larger
)

func (e Encoder) String() string {
	switch e {
	case EncNVENC:
		return "NVENC (GPU)"
	case EncVideoToolbox:
		return "VideoToolbox (GPU)"
	}
	return "x265 (CPU)"
}

// Tools are the ffmpeg binaries in use.
type Tools struct {
	FFmpeg  string // used for probing and x265
	FFprobe string
	HW      string  // ffmpeg binary whose hardware encoder works here, "" = none
	HWEnc   Encoder // which hardware encoder HW runs (NVENC or VideoToolbox)
	hwOf    string  // human description of where the hardware encoder comes from
}

// bundledDir holds an optional extra ffmpeg build, e.g. an older one whose
// NVENC API matches a GPU that no longer gets driver updates
// (%LOCALAPPDATA%\space-saverfmpeg-nvencin on Windows).
func bundledDir() string {
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "space-saver", "ffmpeg-nvenc", "bin")
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func DetectTools() Tools {
	var t Tools
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		t.FFmpeg = p
		if q, err := exec.LookPath("ffprobe"); err == nil {
			t.FFprobe = q
		}
	}
	bundled := filepath.Join(bundledDir(), exe("ffmpeg"))
	if _, err := os.Stat(bundled); bundledDir() == "" || err != nil {
		bundled = ""
	}
	if t.FFmpeg == "" || t.FFprobe == "" {
		if bundled != "" {
			t.FFmpeg, t.FFprobe = bundled, filepath.Join(bundledDir(), exe("ffprobe"))
		} else {
			t.FFmpeg, t.FFprobe = "", ""
		}
	}
	if runtime.GOOS == "darwin" && t.FFmpeg != "" && encoderWorks(t.FFmpeg, EncVideoToolbox) {
		t.HW, t.HWEnc, t.hwOf = t.FFmpeg, EncVideoToolbox, "VideoToolbox"
		return t
	}
	for _, c := range []struct{ bin, desc string }{{t.FFmpeg, "ffmpeg on PATH"}, {bundled, "bundled ffmpeg"}} {
		if c.bin != "" && encoderWorks(c.bin, EncNVENC) {
			t.HW, t.HWEnc, t.hwOf = c.bin, EncNVENC, "NVENC ("+c.desc+")"
			break
		}
	}
	return t
}

func (t Tools) Summary() string {
	if t.FFmpeg == "" {
		return "ffmpeg not found: videos can't be compressed (winget install Gyan.FFmpeg)"
	}
	if t.HW == "" {
		return "ffmpeg found · GPU encoding unavailable, using CPU (x265)"
	}
	return "ffmpeg found · GPU encoding via " + t.hwOf
}

// hwArgs are the ffmpeg video arguments for a hardware encoder, with quality
// derived from the preset's x265 CRF so every encoder follows the presets.
func hwArgs(e Encoder, crf int) []string {
	if e == EncVideoToolbox {
		return []string{"-c:v", "hevc_videotoolbox", "-q:v", strconv.Itoa(vtQuality(crf)),
			"-pix_fmt", "yuv420p"}
	}
	return []string{"-c:v", "hevc_nvenc", "-preset", "p6", "-tune", "hq", "-rc", "vbr",
		"-cq", strconv.Itoa(crf + 2), "-b:v", "0", "-spatial-aq", "1", "-pix_fmt", "yuv420p"}
}

// vtQuality maps an x265 CRF to VideoToolbox's -q:v (1-100, higher is
// better), calibrated with VMAF so both land at a similar quality.
func vtQuality(crf int) int {
	return max(1, min(100, 121-2*crf)) // CRF 28 → 65, 26 → 69, 23 → 75
}

// encoderWorks test-encodes a short clip: an encoder can be listed by ffmpeg
// yet fail at runtime (old driver, no media engine, Intel Mac without
// constant-quality mode).
func encoderWorks(ffmpeg string, e Encoder) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	args := append([]string{"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=size=640x360:duration=0.5"},
		hwArgs(e, 26)...)
	args = append(args, "-f", "null", "-")
	return exec.CommandContext(ctx, ffmpeg, args...).Run() == nil
}

type probeResult struct {
	Duration    float64
	VideoIndex  int
	VCodec      string
	Width       int
	Height      int
	AudioCodecs []string
	Subtitles   int
}

func (m *Module) probe(ctx context.Context, path string) (probeResult, error) {
	pr := probeResult{VideoIndex: -1}
	cmd := exec.CommandContext(ctx, m.tools.FFprobe, "-v", "error",
		"-show_entries", "format=duration:stream=index,codec_type,codec_name,width,height:stream_disposition=attached_pic",
		"-of", "json", path)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return pr, fmt.Errorf("ffprobe: %s", lastLine(string(ee.Stderr)))
		}
		return pr, err
	}
	var j struct {
		Streams []struct {
			Index       int    `json:"index"`
			CodecType   string `json:"codec_type"`
			CodecName   string `json:"codec_name"`
			Width       int    `json:"width"`
			Height      int    `json:"height"`
			Disposition struct {
				AttachedPic int `json:"attached_pic"`
			} `json:"disposition"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &j); err != nil {
		return pr, fmt.Errorf("ffprobe output: %w", err)
	}
	for _, s := range j.Streams {
		switch s.CodecType {
		case "video":
			if s.Disposition.AttachedPic == 0 && pr.VideoIndex < 0 {
				pr.VideoIndex, pr.VCodec, pr.Width, pr.Height = s.Index, s.CodecName, s.Width, s.Height
			}
		case "audio":
			pr.AudioCodecs = append(pr.AudioCodecs, s.CodecName)
		case "subtitle":
			pr.Subtitles++
		}
	}
	pr.Duration, _ = strconv.ParseFloat(j.Format.Duration, 64)
	return pr, nil
}

// encodeVideo re-encodes src into out (container chosen by out's extension)
// and verifies the result.
func (m *Module) encodeVideo(ctx context.Context, src, out string, progress func(float64)) error {
	pr, err := m.probe(ctx, src)
	if err != nil {
		return err
	}
	if pr.VideoIndex < 0 {
		return core.Skip("no video stream")
	}
	switch pr.VCodec {
	case "hevc", "av1", "vp9":
		return core.Skip("already %s", strings.ToUpper(pr.VCodec))
	}
	p := m.preset()
	ext := strings.ToLower(filepath.Ext(out))
	ffmpeg := m.tools.FFmpeg

	args := []string{"-hide_banner", "-nostdin", "-y", "-loglevel", "error", "-i", src,
		"-map", fmt.Sprintf("0:%d", pr.VideoIndex), "-map", "0:a?"}
	if ext == ".mkv" && pr.Subtitles > 0 {
		args = append(args, "-map", "0:s?", "-c:s", "copy")
	}
	if s := p.MaxVideoShort; s > 0 && min(pr.Width, pr.Height) > s {
		// scale the shortest side down, works for portrait and landscape
		args = append(args, "-vf", fmt.Sprintf("scale='if(gte(iw,ih),-2,%d)':'if(gte(iw,ih),%d,-2)'", s, s))
	}
	if m.encoder != EncX265 && m.encoder == m.tools.HWEnc && m.tools.HW != "" {
		ffmpeg = m.tools.HW
		args = append(args, hwArgs(m.encoder, p.CRF)...)
	} else {
		args = append(args, "-c:v", "libx265", "-preset", "medium", "-crf", strconv.Itoa(p.CRF),
			"-pix_fmt", "yuv420p", "-x265-params", "log-level=error")
	}
	allAAC := true
	for _, c := range pr.AudioCodecs {
		allAAC = allAAC && c == "aac"
	}
	if allAAC {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "160k")
	}
	switch ext {
	case ".mkv":
		args = append(args, "-f", "matroska")
	case ".mov":
		args = append(args, "-f", "mov", "-tag:v", "hvc1", "-movflags", "+faststart+use_metadata_tags")
	default:
		args = append(args, "-f", "mp4", "-tag:v", "hvc1", "-movflags", "+faststart+use_metadata_tags")
	}
	args = append(args, "-map_metadata", "0", "-max_muxing_queue_size", "4096", "-progress", "pipe:1", "-nostats", out)

	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr tailBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	var last time.Time
	for sc.Scan() {
		v, ok := strings.CutPrefix(sc.Text(), "out_time_us=")
		if !ok || pr.Duration <= 0 || progress == nil {
			continue
		}
		if us, err := strconv.ParseInt(v, 10, 64); err == nil && us >= 0 && time.Since(last) > 250*time.Millisecond {
			last = time.Now()
			progress(math.Min(1, float64(us)/1e6/pr.Duration))
		}
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if msg := lastLine(stderr.String()); msg != "" {
			return fmt.Errorf("ffmpeg: %s", msg)
		}
		return fmt.Errorf("ffmpeg: %w", err)
	}

	// Sanity check before anything replaces the original.
	op, err := m.probe(ctx, out)
	if err != nil || op.VideoIndex < 0 {
		return fmt.Errorf("output check failed: %v", err)
	}
	if pr.Duration > 0 && math.Abs(op.Duration-pr.Duration) > math.Max(1.5, pr.Duration*0.02) {
		return fmt.Errorf("output is %.1fs long but source is %.1fs, kept original", op.Duration, pr.Duration)
	}
	return nil
}

type tailBuffer struct{ b []byte }

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 8192 {
		t.b = t.b[len(t.b)-8192:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return string(t.b) }

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
