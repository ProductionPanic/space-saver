package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#5A4FCF")).Padding(0, 1)
	dim         = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	bold        = lipgloss.NewStyle().Bold(true)
	accent      = lipgloss.NewStyle().Foreground(lipgloss.Color("141")).Bold(true)
	okStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	warnStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	cursorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("231")).Bold(true)
	keyStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("141"))
	kindColors  = map[string]string{"IMG": "39", "VID": "205", "DIR": "214", "DUP": "177"}
)

func kindLabel(k string) string {
	c, ok := kindColors[k]
	if !ok {
		c = "250"
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Bold(true).Render(fmt.Sprintf("%-3s", k))
}

// help renders "key desc · key desc".
func help(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, keyStyle.Render(pairs[i])+" "+dim.Render(pairs[i+1]))
	}
	return strings.Join(parts, dim.Render(" · "))
}

// truncLeft keeps the end of s (the file name), cutting the start.
func truncLeft(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && runewidth.StringWidth(string(r))+1 > w {
		r = r[1:]
	}
	return "…" + string(r)
}

func padRight(s string, w int) string {
	if d := w - runewidth.StringWidth(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func fmtDur(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%dh%02dm", h, m)
	}
	if m > 0 {
		return fmt.Sprintf("%dm%02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func pct(saved, old int64) string {
	if old <= 0 {
		return ""
	}
	return fmt.Sprintf("-%d%%", saved*100/old)
}
