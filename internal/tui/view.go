package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/ProductionPanic/space-saver/internal/core"
)

func itoa(n int) string { return strconv.Itoa(n) }

func (m *Model) View() string {
	switch m.st {
	case stScanning:
		return m.viewScanning()
	case stBrowse:
		return m.viewBrowse()
	case stConfirm:
		return m.viewConfirm()
	case stRunning:
		return m.viewRunning()
	case stDone:
		return m.viewDone()
	case stModules:
		return m.viewModules()
	}
	return ""
}

func (m *Model) header(sub string) string {
	return titleStyle.Render("space-saver") + "  " + dim.Render(sub) + "\n\n"
}

func (m *Model) viewScanning() string {
	var b strings.Builder
	b.WriteString(m.header(m.root))
	fmt.Fprintf(&b, "  %s Indexing… %s items · %s\n", m.spin.View(), bold.Render(itoa(m.scan.Count)), bold.Render(core.HumanBytes(m.scan.Bytes)))
	b.WriteString("  " + dim.Render(truncLeft(m.scan.Dir, max(20, m.w-4))) + "\n\n")
	b.WriteString("  " + dim.Render("Nothing is changed while indexing.") + "\n\n")
	b.WriteString("  " + help("q", "quit") + "\n")
	return b.String()
}

func (m *Model) viewBrowse() string {
	var b strings.Builder
	b.WriteString(m.header(m.root))

	// per-kind totals
	type agg struct {
		n    int
		size int64
	}
	kinds := map[string]*agg{}
	var selN int
	var selSize, est int64
	for _, it := range m.visible() {
		a := kinds[it.Kind]
		if a == nil {
			a = &agg{}
			kinds[it.Kind] = a
		}
		a.n++
		a.size += it.Size
		if it.Selected && it.Actionable {
			selN++
			selSize += it.Size
			est += it.Module.Estimate(it)
		}
	}
	var parts []string
	for _, t := range m.tabs {
		if a := kinds[t.kind]; t.kind != "" && a != nil {
			parts = append(parts, fmt.Sprintf("%s %s files · %s", kindLabel(t.kind), bold.Render(itoa(a.n)), bold.Render(core.HumanBytes(a.size))))
		}
	}
	b.WriteString("  " + strings.Join(parts, "     ") + "\n")
	fmt.Fprintf(&b, "  Selected %s files · %s   %s\n",
		accent.Render(itoa(selN)), accent.Render(core.HumanBytes(selSize)),
		dim.Render("→ rough estimate: saves ~")+okStyle.Render(core.HumanBytes(est)))

	// one settings line per module, so they don't wrap
	for _, mod := range m.activeMods() {
		var opts []string
		for _, o := range mod.Options() {
			opts = append(opts, dim.Render(o.Label+":")+" "+o.Value()+" "+keyStyle.Render("["+o.Key+"]"))
		}
		if len(opts) > 0 {
			b.WriteString("  " + strings.Join(opts, "   ") + "\n")
		}
	}
	var infos []string
	for _, mod := range m.activeMods() {
		if s := mod.Info(); s != "" {
			infos = append(infos, s)
		}
	}
	if m.unreadable > 0 {
		infos = append(infos, fmt.Sprintf("%d entries unreadable", m.unreadable))
	}
	b.WriteString("  " + dim.Render(strings.Join(infos, " · ")) + "\n\n")

	// tabs
	var tabs []string
	for i, t := range m.tabs {
		if i == m.tabIdx {
			tabs = append(tabs, accent.Render("["+t.label+"]"))
		} else {
			tabs = append(tabs, dim.Render(" "+t.label+" "))
		}
	}
	sortLbl := "size"
	if m.sortByName {
		sortLbl = "name"
	}
	line := "  " + strings.Join(tabs, " ") + "   " + dim.Render("sort: "+sortLbl)
	if m.folderFilter != "" {
		line += "   " + warnStyle.Render("in folder: "+m.folderFilter) + dim.Render(" (esc)")
	}
	b.WriteString(line + "\n")

	// list
	h := m.listHeight()
	w := max(40, m.w-2)
	n := m.rowCount()
	end := min(n, m.offset+h)
	for i := m.offset; i < end; i++ {
		if m.tabs[m.tabIdx].folders {
			b.WriteString(m.folderLine(m.folders[i], i == m.cursor, w) + "\n")
		} else {
			b.WriteString(m.itemLine(m.rows[i], i == m.cursor, w) + "\n")
		}
	}
	if n == 0 {
		b.WriteString("  " + dim.Render("(nothing here)") + "\n")
	}
	for i := max(end-m.offset, 1); i < h; i++ {
		b.WriteString("\n")
	}
	if n > h {
		b.WriteString(dim.Render(fmt.Sprintf("  %d–%d of %d", m.offset+1, end, n)) + "\n")
	} else {
		b.WriteString("\n")
	}
	if m.flash != "" {
		b.WriteString("  " + warnStyle.Render(m.flash) + "\n")
	} else {
		enter := ""
		if m.tabs[m.tabIdx].folders {
			enter = "open folder"
		}
		pairs := []string{"↑↓", "move", "space", "select", "a/n", "all/none", "tab", "view"}
		if enter != "" {
			pairs = append(pairs, "enter", enter)
		}
		pairs = append(pairs, "s", "sort", "v", "preview file", "P", "preview sample", "c", "start", "m", "modules", "q", "quit")
		b.WriteString("  " + ansi.Truncate(help(pairs...), max(10, m.w-3), "…") + "\n")
	}
	return b.String()
}

func checkbox(sel, actionable bool) string {
	switch {
	case !actionable:
		return dim.Render(" · ")
	case sel:
		return okStyle.Render("[x]")
	default:
		return "[ ]"
	}
}

func (m *Model) itemLine(it *core.Item, cur bool, w int) string {
	ptr := "  "
	if cur {
		ptr = accent.Render("▸ ")
	}
	size := fmt.Sprintf("%10s", core.HumanBytes(it.Size))
	note := it.Note
	noteW := len([]rune(note))
	pathW := max(10, w-2-3-1-3-1-10-2-noteW-2)
	path := padRight(truncLeft(it.Rel, pathW), pathW)
	if cur {
		path = cursorStyle.Render(path)
	} else if !it.Actionable || it.Done {
		path = dim.Render(path)
	}
	return ptr + checkbox(it.Selected, it.Actionable) + " " + kindLabel(it.Kind) + " " + size + "  " + path + "  " + dim.Render(note)
}

func (m *Model) folderLine(f *folderRow, cur bool, w int) string {
	ptr := "  "
	if cur {
		ptr = accent.Render("▸ ")
	}
	box := checkbox(f.selected > 0, f.actionable > 0)
	if f.selected > 0 && f.selected < f.actionable {
		box = warnStyle.Render("[~]")
	}
	stats := fmt.Sprintf("%6d files %10s", len(f.items), core.HumanBytes(f.size))
	const selW = 28 // fixed, so the columns line up whether or not a folder has a selection
	sel := ""
	if f.selected > 0 {
		sel = fmt.Sprintf("  %d selected · %s", f.selected, core.HumanBytes(f.selSize))
	}
	sel = padRight(sel, selW)
	nameW := max(10, w-2-3-1-len(stats)-2-selW)
	name := padRight(truncLeft(f.name, nameW), nameW)
	if cur {
		name = cursorStyle.Render(name)
	}
	return ptr + box + " " + name + "  " + stats + okStyle.Render(sel)
}

func (m *Model) viewConfirm() string {
	var b strings.Builder
	b.WriteString(m.header(m.root))
	sel, dropped := runnable(m.selected())
	var size int64
	byMod := map[core.Module][]*core.Item{}
	for _, it := range sel {
		size += it.Size
		byMod[it.Module] = append(byMod[it.Module], it)
	}
	fmt.Fprintf(&b, "  %s\n\n", bold.Render(fmt.Sprintf("Process %d selected items (%s)?", len(sel), core.HumanBytes(size))))
	if dropped > 0 {
		b.WriteString("  " + warnStyle.Render(fmt.Sprintf("%d files are selected in two modules; each is handled once, by the module that frees the most.", dropped)) + "\n\n")
	}
	for _, mod := range m.mods {
		items := byMod[mod]
		if len(items) == 0 {
			continue
		}
		b.WriteString("  " + accent.Render(mod.Name()) + "\n")
		for _, l := range mod.ConfirmLines(items) {
			b.WriteString("   • " + l + "\n")
		}
		b.WriteString("\n")
	}
	for _, it := range sel {
		if it.Module.CanPreview() {
			b.WriteString("  " + dim.Render("Tip: press n, then P to try a sample first and compare the files side by side.") + "\n\n")
			break
		}
	}
	b.WriteString("  " + help("y", "start", "n", "back") + "\n")
	return b.String()
}

func (m *Model) resultLine(r core.Result, w int) string {
	var icon, detail string
	switch r.Status {
	case core.StatusOK:
		icon = okStyle.Render("✓")
		detail = fmt.Sprintf("%s → %s %s", core.HumanBytes(r.OldSize), core.HumanBytes(r.NewSize), okStyle.Render(pct(r.Saved(), r.OldSize)))
		if r.Reason != "" {
			detail += " " + warnStyle.Render(r.Reason)
		}
	case core.StatusSkipped:
		icon = dim.Render("–")
		detail = dim.Render("skipped: " + r.Reason)
	default:
		icon = errStyle.Render("✗")
		detail = errStyle.Render(r.Reason)
	}
	pathW := max(15, min(60, w/2))
	return "  " + icon + " " + padRight(truncLeft(r.Item.Rel, pathW), pathW) + "  " + detail
}

func (m *Model) viewRunning() string {
	var b strings.Builder
	what := "Working"
	if m.mode == core.ModePreview {
		what = "Making preview"
	}
	if m.stopping {
		what = "Stopping (finishing what's safe to finish)"
	}
	b.WriteString(m.header(what + "…"))

	inFlight := 0.0
	for _, a := range m.active {
		if a.hasFrac {
			inFlight += a.frac * float64(a.it.Size)
		}
	}
	frac := 0.0
	if m.total > 0 {
		frac = min(1, (float64(m.doneBytes)+inFlight)/float64(m.total))
	}
	elapsed := time.Since(m.started)
	eta := ""
	if frac > 0.01 && !m.stopping {
		eta = " · ETA ~" + fmtDur(time.Duration(float64(elapsed)*(1-frac)/frac))
	}
	b.WriteString("  " + m.bar.ViewAs(frac) + "\n")
	fmt.Fprintf(&b, "  %d/%d items · %s of %s · elapsed %s%s\n", m.doneCount, len(m.runItems),
		core.HumanBytes(m.doneBytes), core.HumanBytes(m.total), fmtDur(elapsed), eta)
	fmt.Fprintf(&b, "  saved %s · %s ok · %s skipped · %s failed\n\n",
		okStyle.Render(core.HumanBytes(m.saved)), okStyle.Render(itoa(m.okCount)), dim.Render(itoa(m.skipCount)), errStyle.Render(itoa(m.failCount)))

	b.WriteString("  " + bold.Render("Working on") + "\n")
	w := max(40, m.w-2)
	for _, a := range m.active {
		line := "  " + m.spin.View() + " " + kindLabel(a.it.Kind) + " " + padRight(truncLeft(a.it.Rel, max(15, min(60, w/2))), max(15, min(60, w/2))) +
			fmt.Sprintf(" %9s ", core.HumanBytes(a.it.Size))
		if a.hasFrac {
			line += m.jbar.ViewAs(a.frac)
		}
		line += dim.Render(" " + fmtDur(time.Since(a.start)))
		b.WriteString(line + "\n")
	}
	if len(m.active) == 0 {
		b.WriteString("  " + dim.Render("…") + "\n")
	}

	b.WriteString("\n  " + bold.Render("Recent") + "\n")
	room := max(3, m.h-12-len(m.active))
	start := max(0, len(m.recent)-room)
	for i := len(m.recent) - 1; i >= start; i-- {
		b.WriteString(m.resultLine(m.recent[i], w) + "\n")
	}
	b.WriteString("\n  " + help("q", "stop (originals stay intact)", "ctrl+c twice", "force quit") + "\n")
	return b.String()
}

func (m *Model) viewDone() string {
	var b strings.Builder
	title := "Done"
	if m.stopping {
		title = "Stopped"
	}
	if m.mode == core.ModePreview {
		title = "Preview ready"
	}
	b.WriteString(m.header(title + " in " + fmtDur(m.finished.Sub(m.started))))

	if m.mode == core.ModePreview {
		fmt.Fprintf(&b, "  Compressed copies are next to the originals in:\n  %s\n\n", accent.Render(m.previewDir))
		b.WriteString("  " + dim.Render("Nothing in your folder was changed. Compare *.1-original.* with *.2-compressed.*") + "\n\n")
		for _, r := range m.recent {
			b.WriteString(m.resultLine(r, max(40, m.w-2)) + "\n")
		}
		b.WriteString("\n  " + help("o", "open folder", "b", "back to list", "q", "quit") + "\n")
		return b.String()
	}

	old := m.doneBytes
	fmt.Fprintf(&b, "  %d items processed: %s done · %s skipped · %s failed\n",
		m.doneCount, okStyle.Render(itoa(m.okCount)), dim.Render(itoa(m.skipCount)), errStyle.Render(itoa(m.failCount)))
	fmt.Fprintf(&b, "  Saved %s %s\n\n", okStyle.Render(core.HumanBytes(m.saved)), dim.Render("("+pct(m.saved, old)+" of what was processed)"))
	if len(m.failures) > 0 {
		b.WriteString("  " + bold.Render("Failures") + "\n")
		for i, r := range m.failures {
			if i == 8 {
				b.WriteString(dim.Render(fmt.Sprintf("  … and %d more, see the log", len(m.failures)-8)) + "\n")
				break
			}
			b.WriteString(m.resultLine(r, max(40, m.w-2)) + "\n")
		}
		b.WriteString("\n")
	}
	if m.logPath != "" {
		b.WriteString("  Log: " + dim.Render(m.logPath) + "\n")
	}
	b.WriteString("\n")
	b.WriteString("  " + help("b", "back to list", "q", "quit") + "\n")
	return b.String()
}
