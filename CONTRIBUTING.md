# Contributing to space-saver

Thanks for helping out. Bug reports and ideas go in
[GitHub issues](https://github.com/ProductionPanic/space-saver/issues). For
anything bigger than a small fix, open an issue first so we can agree on the
approach before you write the code.

## Building and testing

You need Go 1.27 or newer. The video tests also need `ffmpeg` and `ffprobe`
on your `PATH`; without them those tests are skipped.

```bash
git clone https://github.com/ProductionPanic/space-saver.git
cd space-saver
go build ./cmd/space-saver   # builds ./space-saver
go test ./...
go vet ./...
gofmt -l .                   # should print nothing
```

CI runs the same checks on Linux, macOS and Windows for every pull request.

To try a build without touching your own files or history, use a throwaway
folder and home:

```bash
export SPACE_SAVER_HOME=$(mktemp -d)
sh docs/demo-media.sh /tmp/demo-media    # fictional photos and videos (needs ffmpeg)
./space-saver /tmp/demo-media
```

### Tests

- Tests never touch your real files: everything runs in `t.TempDir()`, and
  the photos and videos are generated (Go images and ffmpeg test patterns).
- Tests that write history or logs set `SPACE_SAVER_HOME` to a temporary
  directory.
- The TUI is tested by feeding key messages to the Bubble Tea model and
  checking the rendered view, with a fake module (`internal/tui/tui_test.go`).
- Anything that replaces or deletes files needs a test that proves the
  original survives failure and cancellation.
- Moving to the real Recycle Bin / Trash is only tested when you ask for it,
  because it leaves an item there:
  `SPACE_SAVER_TEST_TRASH=1 go test ./internal/devjunk -run TestMoveToTrash`.

## Code layout

```
cmd/space-saver/     main package: flags and the module registry
internal/core/       Item and Module types, the folder walk, the job runner
internal/history/    "already handled" history, per-run logs, the app directory
internal/media/      the media module: JPEG and video compression, ffmpeg detection
internal/devjunk/    the devjunk module: project build folders
internal/dupes/      the dupes module: duplicate files
internal/trash/      Recycle Bin / Trash and permanent removal, shared by modules
internal/tui/        Bubble Tea screens: scanning, list, confirm, progress, done
docs/                demo GIF, its VHS tape and the demo-media generator
```

The UI is built on [Charm](https://charm.land) (Bubble Tea, Bubbles,
Lip Gloss). JPEG work is pure Go (`image/jpeg` and `golang.org/x/image/draw`),
so space-saver builds without cgo. Keep it that way. Videos go through the
`ffmpeg` binary.

## Adding a module

A module finds items (files or whole folders) and processes one item at a
time. Everything else is shared: the walk, the list with its views and folder
grouping, selection, confirmation, previews, the worker pools, progress,
history and logs.

1. Create a package under `internal/` with a type that implements
   `core.Module` (`internal/core/core.go`):
   - `Match` is called for every file and folder during the single walk.
     Return an `*core.Item` to list it. Return `skipDir = true` for a folder
     you claimed as a whole (such as `node_modules`), so nothing below it is
     walked.
   - `Process` does the work for one item and returns a `core.Result`. Return
     `core.Skip(...)` for "deliberately not done", and respect `ctx` so the
     user can stop.
   - `Lane` and `LaneWorkers` decide what runs in parallel.
   - `Options` adds settings the user can cycle with a key.
   - `ConfirmLines` explains on the confirmation screen what is about to
     happen.
   - Optional: implement `core.Finalizer` when you can only decide after
     seeing everything (duplicates). Return nil from `Match`, remember
     candidates, and return the items from `Finalize`.
2. Register it in `registry` in `cmd/space-saver/main.go`.
3. Add it to the module table in the README.

Rules for modules:

- Never change anything in `Match`; indexing must stay read-only. Reading a
  few bytes to identify a file is fine.
- Do the work somewhere else first (`job.TmpDir`) and only replace or delete
  the original at the very end, after checking the result.
- Check that the original didn't change since it was indexed before touching
  it.
- Prefer moving deleted things to the trash / Recycle Bin over removing them:
  use `trash.Remove`.
- Support `core.ModePreview` when it makes sense: write to `job.PreviewDir`
  and change nothing.

## Pull requests

- Keep a pull request to one change, with tests.
- Run `go test ./...`, `go vet ./...` and `gofmt` before pushing.
- Update the README when you change behaviour users can see.
- The demo GIF is recorded with [VHS](https://github.com/charmbracelet/vhs):
  see the comments at the top of `docs/demo.tape`. Use the generated demo
  media, never real photos or paths.

## Releases

Pushing a `v*` tag (for example `v0.2.0`) builds binaries for Linux, macOS and
Windows with [GoReleaser](https://goreleaser.com) and attaches them to a
GitHub release.

By contributing you agree that your contributions are licensed under the
[MIT License](LICENSE).
