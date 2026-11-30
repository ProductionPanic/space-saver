package tui

import (
	"fmt"
	"strings"

	"github.com/ProductionPanic/space-saver/internal/core"
)

// viewModules is the panel behind "m": switch modules on and off.
func (m *Model) viewModules() string {
	var b strings.Builder
	b.WriteString(m.header(m.root))
	b.WriteString("  " + bold.Render("Modules") + dim.Render("   switched-off modules are hidden and never run") + "\n\n")

	type agg struct {
		n, sel        int
		size, selSize int64
	}
	stats := map[core.Module]*agg{}
	for _, it := range m.items {
		a := stats[it.Module]
		if a == nil {
			a = &agg{}
			stats[it.Module] = a
		}
		a.n++
		a.size += it.Size
		if it.Selected && it.Actionable {
			a.sel++
			a.selSize += it.Size
		}
	}

	for i, mod := range m.mods {
		cur := i == m.modCur
		ptr := "  "
		name := padRight(mod.Name(), 18)
		if cur {
			ptr = accent.Render("▸ ")
			name = cursorStyle.Render(name)
		}
		a := stats[mod]
		if a == nil {
			a = &agg{}
		}
		line := fmt.Sprintf("%s%s %s %s %6d items · %10s", ptr, checkbox(m.enabled(mod), true), name,
			dim.Render(padRight(mod.ID(), 9)), a.n, core.HumanBytes(a.size))
		if a.sel > 0 {
			line += okStyle.Render(fmt.Sprintf("   %d selected · %s", a.sel, core.HumanBytes(a.selSize)))
		}
		b.WriteString(line + "\n")
		if info := mod.Info(); info != "" {
			b.WriteString("        " + dim.Render(info) + "\n")
		}
	}
	b.WriteString("\n  " + help("↑↓", "move", "space", "switch on/off", "esc", "back") + "\n")
	return b.String()
}
