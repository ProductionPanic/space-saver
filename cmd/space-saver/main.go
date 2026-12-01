// space-saver indexes a folder and frees disk space with pluggable modules.
//
//	space-saver [-m media] [folder]
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ProductionPanic/space-saver/internal/core"
	"github.com/ProductionPanic/space-saver/internal/devjunk"
	"github.com/ProductionPanic/space-saver/internal/dupes"
	"github.com/ProductionPanic/space-saver/internal/history"
	"github.com/ProductionPanic/space-saver/internal/media"
	"github.com/ProductionPanic/space-saver/internal/tui"
)

// version is set at release time by GoReleaser (-ldflags -X main.version=…).
var version = ""

// versionString is the release version, else the module version Go records
// for `go install …@vX.Y.Z`, else "dev" for a local build.
func versionString() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return strings.TrimPrefix(bi.Main.Version, "v")
	}
	return "dev"
}

// registry lists every available module. Adding a module = one line here.
var registry = []struct {
	id  string
	new func() core.Module
}{
	{"media", func() core.Module { return media.New() }},
	{"devjunk", func() core.Module { return devjunk.New() }},
	{"dupes", func() core.Module { return dupes.New() }},
}

func main() {
	var ids []string
	for _, r := range registry {
		ids = append(ids, r.id)
	}
	modFlag := flag.String("m", strings.Join(ids, ","), "modules switched on at start, comma separated ("+strings.Join(ids, ", ")+"); toggle them with m in the UI")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: space-saver [-m modules] [folder]\n       space-saver -version\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("space-saver " + versionString())
		return
	}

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
	for id := range want {
		if !slices.Contains(ids, id) {
			fail(fmt.Errorf("unknown module %q (available: %s)", id, strings.Join(ids, ", ")))
		}
	}
	// Every module scans, so switching one on in the UI needs no rescan;
	// -m only decides which ones start switched on.
	var mods []core.Module
	var off []core.Module
	for _, r := range registry {
		mod := r.new()
		mods = append(mods, mod)
		if !want[r.id] {
			off = append(off, mod)
		}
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
	for _, mod := range off {
		m.SetEnabled(mod, false)
	}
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
