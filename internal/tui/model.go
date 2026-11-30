// Package tui is the generic Bubble Tea interface: it lists whatever items
// the active modules found and runs the selected ones.
package tui

import (
	"context"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/ProductionPanic/space-saver/internal/core"
	"github.com/ProductionPanic/space-saver/internal/history"
)

type state int

const (
	stScanning state = iota
	stBrowse
	stConfirm
	stRunning
	stDone
	stModules // module on/off panel
)

type tab struct {
	label   string
	kind    string // "" = all kinds
	folders bool
}

type folderRow struct {
	name                 string
	items                []*core.Item
	size, selSize        int64
	actionable, selected int
}

type activeJob struct {
	it      *core.Item
	frac    float64
	hasFrac bool
	start   time.Time
}

type Model struct {
	root     string
	mods     []core.Module
	disabled map[core.Module]bool
	modCur   int
	hist     *history.History
	tmpDir   string
	events   chan any

	st   state
	w, h int
	spin spinner.Model
	bar  progress.Model
	jbar progress.Model

	// scanning
	scan       core.WalkProgress
	items      []*core.Item
	unreadable int
	fatal      error

	// browsing
	tabs         []tab
	tabIdx       int
	folderFilter string
	sortByName   bool
	rows         []*core.Item
	folders      []*folderRow
	cursor       int
	offset       int
	flash        string

	// running
	mode       core.Mode
	previewDir string
	cancel     context.CancelFunc
	runDone    chan struct{}
	runItems   []*core.Item
	total      int64
	doneBytes  int64
	doneCount  int
	okCount    int
	skipCount  int
	failCount  int
	saved      int64
	active     []*activeJob
	recent     []core.Result
	failures   []core.Result
	started    time.Time
	finished   time.Time
	stopping   bool
	logPath    string

	// totals over all apply runs, for the summary printed after exit
	sessionSaved int64
	sessionOK    int
}

func New(root string, mods []core.Module, hist *history.History, tmpDir string) *Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = accent
	return &Model{
		root: root, mods: mods, hist: hist, tmpDir: tmpDir,
		disabled: map[core.Module]bool{},
		events:   make(chan any, 512),
		spin:     sp,
		bar:      progress.New(progress.WithDefaultGradient(), progress.WithWidth(50)),
		jbar:     progress.New(progress.WithDefaultGradient(), progress.WithWidth(20)),
	}
}

// SetEnabled switches a module on or off. A switched-off module still scans,
// but its items are hidden, not counted and never processed.
func (m *Model) SetEnabled(mod core.Module, on bool) {
	m.disabled[mod] = !on
	if len(m.tabs) > 0 {
		label := m.tabs[m.tabIdx].label
		m.buildTabs()
		m.tabIdx = 0
		for i, t := range m.tabs {
			if t.label == label {
				m.tabIdx = i
			}
		}
		m.rebuild()
	}
}

func (m *Model) enabled(mod core.Module) bool { return !m.disabled[mod] }

// activeMods are the modules that are switched on.
func (m *Model) activeMods() []core.Module {
	var out []core.Module
	for _, mod := range m.mods {
		if m.enabled(mod) {
			out = append(out, mod)
		}
	}
	return out
}

// visible are the items of switched-on modules.
func (m *Model) visible() []*core.Item {
	var out []*core.Item
	for _, it := range m.items {
		if m.enabled(it.Module) {
			out = append(out, it)
		}
	}
	return out
}

func waitFor(ch chan any) tea.Cmd { return func() tea.Msg { return <-ch } }

type walkDone core.WalkResult

func (m *Model) Init() tea.Cmd {
	go func() {
		res := core.Walk(m.root, m.mods, m.hist, func(p core.WalkProgress) {
			select {
			case m.events <- p:
			default:
			}
		})
		m.events <- walkDone(res)
	}()
	return tea.Batch(m.spin.Tick, waitFor(m.events))
}

// Shutdown stops a running job (kills ffmpeg etc.) and waits a moment for
// workers to clean up. Call after the program exits.
func (m *Model) Shutdown() {
	if m.cancel != nil {
		m.cancel()
	}
	if m.runDone != nil {
		// drain events so workers never block on a full channel
		go func() {
			for range m.events {
			}
		}()
		select {
		case <-m.runDone:
		case <-time.After(15 * time.Second):
		}
	}
}

// Summary is printed to the normal terminal after the UI closes.
func (m *Model) Summary() string {
	if m.fatal != nil {
		return "space-saver: " + m.fatal.Error()
	}
	if m.sessionOK == 0 {
		return ""
	}
	s := "space-saver: " + itoa(m.sessionOK) + " items processed, saved " + core.HumanBytes(m.sessionSaved) + "."
	if m.logPath != "" {
		s += "\nLog: " + m.logPath
	}
	return s
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.bar.Width = max(10, min(60, m.w-30))
		m.clampCursor()
		return m, nil

	case spinner.TickMsg:
		if m.st == stScanning || m.st == stRunning {
			var cmd tea.Cmd
			m.spin, cmd = m.spin.Update(msg)
			return m, cmd
		}
		return m, nil

	case core.WalkProgress:
		m.scan = msg
		return m, waitFor(m.events)

	case walkDone:
		if msg.Err != nil {
			m.fatal = msg.Err
			return m, tea.Quit
		}
		m.items, m.unreadable = msg.Items, msg.Unreadable
		m.st = stBrowse
		m.buildTabs()
		m.rebuild()
		return m, nil

	case core.JobStarted:
		m.active = append(m.active, &activeJob{it: msg.Item, start: time.Now()})
		return m, waitFor(m.events)

	case core.JobProgress:
		for _, a := range m.active {
			if a.it == msg.Item {
				a.frac, a.hasFrac = msg.Frac, true
			}
		}
		return m, waitFor(m.events)

	case core.JobFinished:
		m.finishJob(msg.Result)
		return m, waitFor(m.events)

	case core.RunFinished:
		m.st = stDone
		m.finished = time.Now()
		m.active = nil
		m.runDone = nil
		m.cancel = nil
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) finishJob(r core.Result) {
	for i, a := range m.active {
		if a.it == r.Item {
			m.active = append(m.active[:i], m.active[i+1:]...)
			break
		}
	}
	if r.Status == core.StatusCanceled {
		return
	}
	m.doneCount++
	m.doneBytes += r.Item.Size
	switch r.Status {
	case core.StatusOK:
		m.okCount++
		m.saved += r.Saved()
	case core.StatusSkipped:
		m.skipCount++
	case core.StatusFailed:
		m.failCount++
		m.failures = append(m.failures, r)
	}
	m.recent = append(m.recent, r)
	if len(m.recent) > 50 {
		m.recent = m.recent[len(m.recent)-50:]
	}
	if m.mode != core.ModeApply {
		return
	}
	// keep the list truthful so you can go back to it after the run
	it := r.Item
	switch r.Status {
	case core.StatusOK:
		m.sessionOK++
		m.sessionSaved += r.Saved()
		it.Size = r.NewSize
		if r.NewPath != "" {
			it.Path = r.NewPath
			it.Rel, _ = filepath.Rel(m.root, r.NewPath)
		}
		note := "done (" + pct(r.Saved(), r.OldSize) + ")"
		if r.NewSize == 0 {
			note = "removed"
		}
		it.Done, it.Selected, it.Note = true, false, note
	case core.StatusSkipped:
		it.Done, it.Selected, it.Note = true, false, r.Reason
	}
}

func (m *Model) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	m.flash = ""
	switch m.st {
	case stScanning:
		if key == "q" || key == "ctrl+c" {
			return m, tea.Quit
		}
	case stBrowse:
		return m.browseKey(key)
	case stModules:
		switch key {
		case "up", "k":
			m.modCur = max(0, m.modCur-1)
		case "down", "j":
			m.modCur = min(len(m.mods)-1, m.modCur+1)
		case " ", "x", "enter":
			mod := m.mods[m.modCur]
			m.SetEnabled(mod, !m.enabled(mod))
		case "esc", "m", "q":
			m.st = stBrowse
			m.clampCursor()
		case "ctrl+c":
			return m, tea.Quit
		}
	case stConfirm:
		switch key {
		case "y", "Y":
			items, _ := runnable(m.selected())
			return m, m.startRun(core.ModeApply, items)
		case "n", "N", "esc", "q":
			m.st = stBrowse
		case "ctrl+c":
			return m, tea.Quit
		}
	case stRunning:
		switch key {
		case "q", "esc", "ctrl+c":
			if m.stopping && key == "ctrl+c" {
				return m, tea.Quit // Shutdown() kills what's left
			}
			if !m.stopping {
				m.stopping = true
				m.cancel()
			}
		}
	case stDone:
		switch key {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "b", "esc", "enter":
			m.st = stBrowse
			m.rebuild()
		case "o":
			if m.mode == core.ModePreview {
				openFolder(m.previewDir)
			}
		}
	}
	return m, nil
}

func (m *Model) browseKey(key string) (tea.Model, tea.Cmd) {
	t := m.tabs[m.tabIdx]
	n := m.rowCount()
	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		m.cursor--
	case "down", "j":
		m.cursor++
	case "pgup":
		m.cursor -= m.listHeight()
	case "pgdown":
		m.cursor += m.listHeight()
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = n - 1
	case "tab", "right", "l":
		m.tabIdx = (m.tabIdx + 1) % len(m.tabs)
		m.folderFilter, m.cursor, m.offset = "", 0, 0
		m.rebuild()
	case "shift+tab", "left", "h":
		m.tabIdx = (m.tabIdx + len(m.tabs) - 1) % len(m.tabs)
		m.folderFilter, m.cursor, m.offset = "", 0, 0
		m.rebuild()
	case "enter":
		if t.folders && n > 0 {
			m.folderFilter = m.folders[m.cursor].name
			m.tabIdx, m.cursor, m.offset = 0, 0, 0
			m.rebuild()
		}
	case "esc", "backspace":
		if m.folderFilter != "" {
			name := m.folderFilter
			m.folderFilter = ""
			m.tabIdx = len(m.tabs) - 1
			m.rebuild()
			for i, f := range m.folders {
				if f.name == name {
					m.cursor = i
				}
			}
		}
	case " ", "x":
		if n == 0 {
			break
		}
		if t.folders {
			f := m.folders[m.cursor]
			setSelected(f.items, f.selected < f.actionable)
		} else if it := m.rows[m.cursor]; it.Actionable {
			it.Selected = !it.Selected
		}
		m.cursor++
		m.rebuild()
	case "a":
		setSelected(m.viewItems(), true)
		m.rebuild()
	case "n":
		setSelected(m.viewItems(), false)
		m.rebuild()
	case "s":
		m.sortByName = !m.sortByName
		m.rebuild()
	case "v":
		if t.folders || n == 0 {
			m.flash = "Preview works on a single file: open a folder or use a file tab"
			break
		}
		it := m.rows[m.cursor]
		if !it.Actionable || !it.Module.CanPreview() {
			m.flash = "Nothing to preview for this file"
			break
		}
		return m, m.startRun(core.ModePreview, []*core.Item{it})
	case "P":
		var pool []*core.Item
		for _, it := range m.selected() {
			if it.Module.CanPreview() {
				pool = append(pool, it)
			}
		}
		if len(pool) == 0 {
			m.flash = "Select some files first"
			break
		}
		rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		return m, m.startRun(core.ModePreview, pool[:min(6, len(pool))])
	case "m":
		m.st = stModules
	case "c":
		if len(m.selected()) == 0 {
			m.flash = "Nothing selected"
			break
		}
		m.st = stConfirm
	default:
		for _, mod := range m.activeMods() {
			for _, o := range mod.Options() {
				if o.Key == key {
					o.Cycle()
					m.rebuild()
				}
			}
		}
	}
	m.clampCursor()
	return m, nil
}

// openFolder shows dir in the system file manager.
func openFolder(dir string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("explorer", dir).Start()
	case "darwin":
		exec.Command("open", dir).Start()
	default:
		exec.Command("xdg-open", dir).Start()
	}
}

func setSelected(items []*core.Item, v bool) {
	for _, it := range items {
		if it.Actionable {
			it.Selected = v
		}
	}
}

// runnable makes sure every path is handled by one module only (say a photo
// selected for compression and as a duplicate to remove): the item that frees
// the most wins. It returns the items to run and how many were dropped.
func runnable(sel []*core.Item) ([]*core.Item, int) {
	best := map[string]*core.Item{}
	for _, it := range sel {
		k := strings.ToLower(it.Path)
		if b, ok := best[k]; !ok || it.Module.Estimate(it) > b.Module.Estimate(b) {
			best[k] = it
		}
	}
	var out []*core.Item
	for _, it := range sel {
		if best[strings.ToLower(it.Path)] == it {
			out = append(out, it)
		}
	}
	return out, len(sel) - len(out)
}

func (m *Model) selected() []*core.Item {
	var out []*core.Item
	for _, it := range m.visible() {
		if it.Selected && it.Actionable {
			out = append(out, it)
		}
	}
	return out
}

func (m *Model) startRun(mode core.Mode, items []*core.Item) tea.Cmd {
	m.mode = mode
	m.runItems = items
	m.total, m.doneBytes, m.saved = 0, 0, 0
	m.doneCount, m.okCount, m.skipCount, m.failCount = 0, 0, 0, 0
	m.active, m.recent, m.failures = nil, nil, nil
	m.stopping = false
	for _, it := range items {
		m.total += it.Size
	}
	cfg := core.RunConfig{Mode: mode, TmpDir: m.tmpDir}
	if mode == core.ModePreview {
		dir, err := history.AppDir()
		if err == nil {
			m.previewDir = filepath.Join(dir, "preview", time.Now().Format("2006-01-02_150405"))
			err = os.MkdirAll(m.previewDir, 0o755)
		}
		if err != nil {
			m.flash = "can't create preview folder: " + err.Error()
			return nil
		}
		cfg.PreviewDir = m.previewDir
	} else {
		cfg.Hist = m.hist
		if lg, err := history.NewLogger("run"); err == nil {
			cfg.Log = lg
			m.logPath = lg.Path
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	done := make(chan struct{})
	m.runDone = done
	go func() {
		defer close(done)
		core.Run(ctx, items, cfg, m.events)
		if cfg.Log != nil {
			cfg.Log.Close()
		}
	}()
	m.st = stRunning
	m.started = time.Now()
	return tea.Batch(waitFor(m.events), m.spin.Tick)
}

// ---- list building ----

func (m *Model) buildTabs() {
	m.tabs = []tab{{label: "All"}}
	seen := map[string]bool{}
	var kinds []string
	for _, it := range m.visible() {
		if !seen[it.Kind] {
			seen[it.Kind] = true
			kinds = append(kinds, it.Kind)
		}
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		m.tabs = append(m.tabs, tab{label: k, kind: k})
	}
	m.tabs = append(m.tabs, tab{label: "Folders", folders: true})
}

func (m *Model) viewItems() []*core.Item {
	t := m.tabs[m.tabIdx]
	var out []*core.Item
	for _, it := range m.visible() {
		if t.kind != "" && it.Kind != t.kind {
			continue
		}
		if m.folderFilter != "" && it.Group != m.folderFilter {
			continue
		}
		out = append(out, it)
	}
	return out
}

func (m *Model) rebuild() {
	items := m.viewItems()
	if m.tabs[m.tabIdx].folders {
		byName := map[string]*folderRow{}
		m.folders = m.folders[:0]
		for _, it := range items {
			f := byName[it.Group]
			if f == nil {
				f = &folderRow{name: it.Group}
				byName[it.Group] = f
				m.folders = append(m.folders, f)
			}
			f.items = append(f.items, it)
			f.size += it.Size
			if it.Actionable {
				f.actionable++
				if it.Selected {
					f.selected++
					f.selSize += it.Size
				}
			}
		}
		sort.Slice(m.folders, func(i, j int) bool {
			if m.sortByName {
				return m.folders[i].name < m.folders[j].name
			}
			return m.folders[i].size > m.folders[j].size
		})
	} else {
		sort.SliceStable(items, func(i, j int) bool {
			if m.sortByName {
				return items[i].Rel < items[j].Rel
			}
			return items[i].Size > items[j].Size
		})
		m.rows = items
	}
	m.clampCursor()
}

func (m *Model) rowCount() int {
	if m.tabs[m.tabIdx].folders {
		return len(m.folders)
	}
	return len(m.rows)
}

func (m *Model) listHeight() int {
	optLines := 0
	for _, mod := range m.activeMods() {
		if len(mod.Options()) > 0 {
			optLines++
		}
	}
	return max(3, m.h-11-optLines)
}

func (m *Model) clampCursor() {
	if m.st != stBrowse || len(m.tabs) == 0 {
		return
	}
	n := m.rowCount()
	m.cursor = max(0, min(m.cursor, n-1))
	h := m.listHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+h {
		m.offset = m.cursor - h + 1
	}
	m.offset = max(0, min(m.offset, n-h))
}
