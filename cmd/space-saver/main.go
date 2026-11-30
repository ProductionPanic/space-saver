// space-saver indexes a folder and frees disk space with pluggable modules.
//
//	space-saver [-m media] [folder]
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ProductionPanic/space-saver/internal/core"
	"github.com/ProductionPanic/space-saver/internal/devjunk"
	"github.com/ProductionPanic/space-saver/internal/history"
	"github.com/ProductionPanic/space-saver/internal/media"
	"github.com/ProductionPanic/space-saver/internal/tui"
)

// registry lists every available module. Adding a module = one line here.
var registry = []struct {
	id  string
	new func() core.Module
}{
	{"media", func() core.Module { return media.New() }},
	{"devjunk", func() core.Module { return devjunk.New() }},
}

func main() {
	var ids []string
	for _, r := range registry {
		ids = append(ids, r.id)
	}
	modFlag := flag.String("m", strings.Join(ids, ","), "modules to run, comma separated: "+strings.Join(ids, ", "))
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: space-saver [-m modules] [folder]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	root := "."
	if flag.NArg() > 0 {
		root = flag.Arg(0)
	}
	root, err := filepath.Abs(root)
	if err == nil {
		var st os.FileInfo
		if st, err = os.Stat(root); err == nil && !st.IsDir() {
			err = fmt.Errorf("%s is not a folder", root)
		}
	}
	if err != nil {
		fail(err)
	}

	want := map[string]bool{}
	for _, id := range strings.Split(*modFlag, ",") {
		want[strings.TrimSpace(id)] = true
	}
	fmt.Println("space-saver: checking tools…")
	var mods []core.Module
	for _, r := range registry {
		if want[r.id] {
			mods = append(mods, r.new())
			delete(want, r.id)
		}
	}
	for id := range want {
		fail(fmt.Errorf("unknown module %q (available: %s)", id, strings.Join(ids, ", ")))
	}

	hist, err := history.Load()
	if err != nil {
		fail(err)
	}
	defer hist.Close()
	tmp, err := os.MkdirTemp("", "space-saver-*")
	if err != nil {
		fail(err)
	}
	defer os.RemoveAll(tmp)

	m := tui.New(root, mods, hist, tmp)
	_, runErr := tea.NewProgram(m, tea.WithAltScreen()).Run()
	m.Shutdown()
	if s := m.Summary(); s != "" {
		fmt.Println(s)
	}
	if runErr != nil {
		fail(runErr)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "space-saver:", err)
	os.Exit(1)
}
