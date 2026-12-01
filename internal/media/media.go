// Package media is the space-saver module that recompresses photos (JPEG)
// and videos (to H.265/HEVC) with a quality loss that is hard to notice.
package media

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/ProductionPanic/space-saver/internal/core"
)

const (
	kindImage = "IMG"
	kindVideo = "VID"

	// A result has to be at least this much smaller, otherwise the original
	// is kept (re-encoding an already efficient file only loses quality).
	minSavingPct = 10

	// Below these sizes files are not selected by default.
	minImageSize = 200 << 10
	minVideoSize = 5 << 20
)

type Preset struct {
	Name          string
	JPEGQuality   int
	MaxImageDim   int // longest side in px, 0 = keep
	CRF           int // x265 CRF; hardware encoders derive their quality from it (hwArgs)
	MaxVideoShort int // shortest side in px (1080 = 1080p), 0 = keep
	EstImg        float64
	EstVid        float64
}

var presets = []Preset{
	{"Balanced", 82, 4096, 26, 0, 0.35, 0.55},
	{"Max savings", 75, 2560, 28, 1080, 0.55, 0.70},
	{"High quality", 90, 0, 23, 0, 0.15, 0.35},
}

func (p Preset) describe() string {
	img := fmt.Sprintf("JPEG q%d", p.JPEGQuality)
	if p.MaxImageDim > 0 {
		img += fmt.Sprintf(" ≤%dpx", p.MaxImageDim)
	}
	vid := fmt.Sprintf("HEVC CRF %d", p.CRF)
	if p.MaxVideoShort > 0 {
		vid += fmt.Sprintf(" ≤%dp", p.MaxVideoShort)
	}
	return p.Name + " (" + img + " · " + vid + ")"
}

type action int

const (
	actRecompress action = iota // overwrite in place, same name
	actConvert                  // write .mp4 next to it, remove the original
)

type itemData struct{ act action }

var (
	jpegExts         = set(".jpg", ".jpeg", ".jpe", ".jfif")
	efficientImgExts = set(".heic", ".heif", ".avif", ".webp")
	rawImgExts       = set(".dng", ".cr2", ".cr3", ".nef", ".arw", ".raf", ".orf", ".rw2")
	otherImgExts     = set(".png", ".gif", ".bmp", ".tif", ".tiff")
	videoInPlaceExts = set(".mp4", ".m4v", ".mov", ".mkv")
	videoConvertExts = set(".avi", ".wmv", ".flv", ".mts", ".m2ts", ".ts", ".3gp", ".mpg", ".mpeg", ".vob", ".mod", ".tod", ".asf", ".divx", ".webm")
	skipDirNames     = set("node_modules")
)

func set(xs ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

type Module struct {
	tools     Tools
	presetIdx int
	encoder   Encoder
	seq       atomic.Int64
}

func New() *Module {
	m := &Module{tools: DetectTools()}
	// NVENC is the default when it works. VideoToolbox is not: its files are
	// about three times the size of x265's at the same quality, too big a
	// trade for a tool meant to save space. `e` switches to it.
	if m.tools.HW != "" && m.tools.HWEnc == EncNVENC {
		m.encoder = m.tools.HWEnc
	}
	return m
}

func (m *Module) ID() string   { return "media" }
func (m *Module) Name() string { return "Photos & videos" }
func (m *Module) Info() string { return m.tools.Summary() }
func (m *Module) preset() Preset {
	return presets[m.presetIdx]
}

func (m *Module) Options() []core.Option {
	return []core.Option{
		{Key: "p", Label: "Preset", Value: func() string { return m.preset().describe() },
			Cycle: func() { m.presetIdx = (m.presetIdx + 1) % len(presets) }},
		{Key: "e", Label: "Video encoder", Value: func() string {
			if m.tools.HW == "" {
				return m.encoder.String() + " (no GPU encoder)"
			}
			return m.encoder.String()
		}, Cycle: func() {
			if m.tools.HW == "" {
				return
			}
			if m.encoder == EncX265 {
				m.encoder = m.tools.HWEnc
			} else {
				m.encoder = EncX265
			}
		}},
	}
}

func (m *Module) Match(path string, d fs.DirEntry) (*core.Item, bool) {
	if d.IsDir() {
		name := d.Name()
		return nil, strings.HasPrefix(name, ".") || skipDirNames[strings.ToLower(name)]
	}
	if strings.HasSuffix(d.Name(), tmpSuffix) {
		return nil, false
	}
	ext := strings.ToLower(filepath.Ext(path))
	if sniffExts[ext] && !looksLikeVideo(path, ext) {
		return nil, false // e.g. TypeScript .ts or Go's go.mod
	}
	it := &core.Item{Path: path}
	var act action
	switch {
	case jpegExts[ext]:
		it.Kind, it.Actionable = kindImage, true
	case efficientImgExts[ext]:
		it.Kind, it.Note = kindImage, "already efficient format"
	case rawImgExts[ext]:
		it.Kind, it.Note = kindImage, "RAW, left alone"
	case otherImgExts[ext]:
		it.Kind, it.Note = kindImage, "format not supported"
	case videoInPlaceExts[ext], videoConvertExts[ext]:
		it.Kind = kindVideo
		if m.tools.FFmpeg == "" {
			it.Note = "ffmpeg not found"
			break
		}
		it.Actionable = true
		if videoConvertExts[ext] {
			act = actConvert
			it.Note = "→ .mp4"
		}
	default:
		return nil, false
	}
	info, err := d.Info()
	if err != nil {
		return nil, false
	}
	it.Size, it.ModTime = info.Size(), info.ModTime()
	it.Data = itemData{act: act}
	if it.Actionable {
		it.Selected = (it.Kind == kindImage && it.Size >= minImageSize) || (it.Kind == kindVideo && it.Size >= minVideoSize)
	}
	return it, false
}

func (m *Module) Estimate(it *core.Item) int64 {
	p := m.preset()
	if it.Kind == kindImage {
		return int64(float64(it.Size) * p.EstImg)
	}
	return int64(float64(it.Size) * p.EstVid)
}

func (m *Module) ConfirmLines(items []*core.Item) []string {
	var nImg, nVid, nConv int
	var sImg, sVid int64
	for _, it := range items {
		if it.Kind == kindImage {
			nImg++
			sImg += it.Size
		} else {
			nVid++
			sVid += it.Size
			if it.Data.(itemData).act == actConvert {
				nConv++
			}
		}
	}
	p := m.preset()
	lines := []string{
		fmt.Sprintf("Photos: %d (%s)   Videos: %d (%s)", nImg, core.HumanBytes(sImg), nVid, core.HumanBytes(sVid)),
		"Settings: " + p.describe() + " · encoder " + m.encoder.String(),
		fmt.Sprintf("Originals are overwritten in place, only if the result is at least %d%% smaller.", minSavingPct),
		"Dates and photo metadata (EXIF, color profile) are kept; motion photos and HEVC/AV1 videos are skipped.",
	}
	if nConv > 0 {
		lines = append(lines, fmt.Sprintf("%d old-format video(s) become .mp4; the original file is deleted.", nConv))
	}
	lines = append(lines, "There is no undo: make sure you have a backup (or version history from a sync service) first.")
	return lines
}

func (m *Module) CanPreview() bool { return true }

func (m *Module) Lane(it *core.Item) string { return it.Kind }

func (m *Module) LaneWorkers(lane string) int {
	if lane == kindImage {
		return 4
	}
	if m.encoder != EncX265 {
		return 2
	}
	return 1 // x265 already uses all cores
}

func (m *Module) Process(ctx context.Context, it *core.Item, job core.Job) core.Result {
	res := core.Result{OldSize: it.Size}
	var err error
	if it.Kind == kindImage {
		err = m.processImage(it, job, &res)
	} else {
		err = m.processVideo(ctx, it, job, &res)
	}
	var skip core.SkipError
	switch {
	case err == nil:
		res.Status = core.StatusOK
	case errors.As(err, &skip):
		res.Status, res.Reason = core.StatusSkipped, skip.Reason
	case ctx.Err() != nil:
		res.Status, res.Reason = core.StatusCanceled, "stopped"
	default:
		res.Status, res.Reason = core.StatusFailed, err.Error()
	}
	return res
}

func (m *Module) tmpPath(job core.Job, ext string) string {
	return filepath.Join(job.TmpDir, fmt.Sprintf("job%d%s", m.seq.Add(1), ext))
}

func notWorthIt(oldSize, newSize int64) error {
	if newSize*100 > oldSize*(100-minSavingPct) {
		pct := 100 - newSize*100/max(oldSize, 1)
		return core.Skip("only %d%% smaller, kept original", pct)
	}
	return nil
}

func (m *Module) processImage(it *core.Item, job core.Job, res *core.Result) error {
	out, err := compressJPEG(it.Path, m.preset())
	if err != nil {
		return err
	}
	res.NewSize = int64(len(out))
	worth := notWorthIt(it.Size, res.NewSize)
	if job.Mode == core.ModeApply && worth != nil {
		res.NewSize = it.Size
		return worth
	}
	tmp := m.tmpPath(job, ".jpg")
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	defer os.Remove(tmp)
	if job.Mode == core.ModePreview {
		return writePreview(job.PreviewDir, it, tmp, ".jpg", worth, res)
	}
	return replaceInPlace(it, tmp)
}

func (m *Module) processVideo(ctx context.Context, it *core.Item, job core.Job, res *core.Result) error {
	act := it.Data.(itemData).act
	ext := strings.ToLower(filepath.Ext(it.Path))
	if act == actConvert {
		ext = ".mp4"
	}
	tmp := m.tmpPath(job, ext)
	defer os.Remove(tmp)
	if err := m.encodeVideo(ctx, it.Path, tmp, job.Progress); err != nil {
		return err
	}
	st, err := os.Stat(tmp)
	if err != nil {
		return err
	}
	res.NewSize = st.Size()
	if job.Mode == core.ModePreview {
		return writePreview(job.PreviewDir, it, tmp, ext, notWorthIt(it.Size, res.NewSize), res)
	}
	if err := notWorthIt(it.Size, res.NewSize); err != nil {
		res.NewSize = it.Size
		return err
	}
	if act == actConvert {
		newPath, err := convertReplace(it, tmp)
		res.NewPath = newPath
		return err
	}
	return replaceInPlace(it, tmp)
}
