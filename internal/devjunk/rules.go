package devjunk

import (
	"os"
	"path/filepath"
	"strings"
)

// rule describes one kind of regenerable folder. A folder only matches when
// one of the markers proves it belongs to a project of that ecosystem, so a
// random "bin" or "build" folder is never touched.
type rule struct {
	names   []string // folder names, lower case; a trailing * is a prefix match
	eco     string   // label shown in the list
	parent  []string // files next to the folder (globs allowed); any one is enough
	inside  []string // files inside the folder itself; any one is enough
	rebuild string   // how it comes back
}

// Rules without parent and inside markers are caches that are always safe.
var rules = []rule{
	{names: []string{"node_modules"}, eco: "Node", parent: []string{"package.json"}, rebuild: "npm/pnpm/yarn install"},
	{names: []string{".next", ".nuxt", ".svelte-kit", ".turbo", ".parcel-cache", ".angular", ".vite"}, eco: "Node", parent: []string{"package.json"}, rebuild: "the next dev/build run"},
	{names: []string{"target"}, eco: "Rust", parent: []string{"Cargo.toml"}, rebuild: "cargo build"},
	{names: []string{"target"}, eco: "Maven", parent: []string{"pom.xml"}, rebuild: "mvn package"},
	{names: []string{".venv", "venv", "env", ".env"}, eco: "Python", inside: []string{"pyvenv.cfg"}, rebuild: "python -m venv + pip install"},
	{names: []string{"__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".tox"}, eco: "Python", rebuild: "automatically"},
	{names: []string{"bin", "obj"}, eco: ".NET", parent: []string{"*.csproj", "*.fsproj", "*.vbproj"}, rebuild: "dotnet build"},
	{names: []string{".gradle", "build"}, eco: "Gradle", parent: []string{"build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"}, rebuild: "gradle build"},
	{names: []string{"build", ".dart_tool"}, eco: "Flutter", parent: []string{"pubspec.yaml"}, rebuild: "flutter pub get / build"},
	{names: []string{"vendor"}, eco: "PHP", parent: []string{"composer.json"}, rebuild: "composer install"},
	{names: []string{"pods"}, eco: "CocoaPods", parent: []string{"Podfile"}, rebuild: "pod install"},
	{names: []string{".terraform"}, eco: "Terraform", parent: []string{"*.tf"}, rebuild: "terraform init"},
	{names: []string{"zig-cache", ".zig-cache", "zig-out"}, eco: "Zig", parent: []string{"build.zig"}, rebuild: "zig build"},
	{names: []string{"cmake-build-*"}, eco: "CMake", parent: []string{"CMakeLists.txt"}, rebuild: "cmake build"},
	{names: []string{".stack-work"}, eco: "Haskell", parent: []string{"stack.yaml"}, rebuild: "stack build"},
	{names: []string{"_build", "deps"}, eco: "Elixir", parent: []string{"mix.exs"}, rebuild: "mix deps.get / compile"},
	{names: []string{"elm-stuff"}, eco: "Elm", parent: []string{"elm.json"}, rebuild: "elm make"},
}

// junkNames are all folder names any rule can match, used to ignore them
// when working out when a project was last touched.
var junkNames = func() map[string]bool {
	m := map[string]bool{}
	for _, r := range rules {
		for _, n := range r.names {
			m[n] = true
		}
	}
	return m
}()

func (r rule) matchesName(name string) bool {
	name = strings.ToLower(name)
	for _, n := range r.names {
		if p, ok := strings.CutSuffix(n, "*"); ok {
			if strings.HasPrefix(name, p) {
				return true
			}
		} else if name == n {
			return true
		}
	}
	return false
}

func anyExists(dir string, patterns []string) bool {
	for _, p := range patterns {
		if strings.ContainsAny(p, "*?[") {
			if m, _ := filepath.Glob(filepath.Join(dir, p)); len(m) > 0 {
				return true
			}
		} else if _, err := os.Stat(filepath.Join(dir, p)); err == nil {
			return true
		}
	}
	return false
}

// match returns the rule a folder matches, or nil.
func match(path, name string) *rule {
	for i := range rules {
		r := &rules[i]
		if !r.matchesName(name) {
			continue
		}
		if len(r.parent) == 0 && len(r.inside) == 0 {
			return r
		}
		if anyExists(filepath.Dir(path), r.parent) || anyExists(path, r.inside) {
			return r
		}
	}
	return nil
}
