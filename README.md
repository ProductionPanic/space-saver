# space-saver 🗜️

Win back disk space without losing what matters. space-saver indexes a folder,
shows you where the space goes, and cleans up what you select: photos and
videos are recompressed with a quality loss that is hard to notice, and
leftover `node_modules`, `target`, `.venv` and other build folders of projects
you no longer work on go to the Recycle Bin, as do duplicate copies of the
same file. It runs as a single Go binary with a terminal UI, and modules are
pluggable.

![space-saver: browsing a folder of photos and videos, then compressing them](docs/demo.gif)

## Features
* **See where the space goes:** every photo and video, biggest first, with per-type and per-folder totals.
* **Pick what to shrink:** select files or whole folders, or filter to photos or videos.
* **Preview first:** compress one file or a random sample into a separate folder and compare them side by side. Nothing in your folder changes.
* **Careful by default:** a file is only replaced when the result is at least 10% smaller. Each new video is checked before it replaces the original, and dates and photo metadata are kept.
* **Fast:** photos are compressed in parallel, and videos can use the GPU (NVIDIA NVENC, Apple VideoToolbox) or the CPU (x265).
* **Clear out old projects:** dependency and build folders of 20+ ecosystems, only where the project file that creates them is present, with how long each project has been idle.
* **Find duplicates:** files with exactly the same content in more than one place; one copy of each is always kept.
* **Remembers its work:** files it already handled are skipped on the next run.
* **Extensible:** a module only decides what it matches and how to process one item. The UI, selection, progress, history and logs are shared.

---

## Installation

### Prerequisites
* **[ffmpeg](https://ffmpeg.org)** (with `ffprobe`) on your `PATH` for videos.
  Photos work without it.
  * Windows: `winget install Gyan.FFmpeg`
  * macOS: `brew install ffmpeg`
  * Debian/Ubuntu: `sudo apt install ffmpeg`
* **Go 1.27+** to build from source.

### Install
On macOS or Linux, with [Homebrew](https://brew.sh):

```bash
brew install productionpanic/tap/space-saver
```

Or download a binary for your platform from the
[releases page](https://github.com/ProductionPanic/space-saver/releases), or
build it with Go:

```bash
go install github.com/ProductionPanic/space-saver/cmd/space-saver@latest
```

This installs a binary called `space-saver` in `$(go env GOPATH)/bin`.

### Platforms
space-saver is developed on Windows and also builds and runs on macOS and
Linux. GPU encoding needs an NVIDIA card, or a Mac with Apple silicon. Without
one, videos are encoded on the CPU.

---

## Usage

```
space-saver [folder]              index a folder (default: the current one) with all modules
space-saver -m media [folder]     start with only these modules switched on (comma separated)
space-saver -version             print the version
```

space-saver first indexes the folder: it reads only names and sizes, and
changes nothing. Then you choose what to process.

| Key | Action |
|-----|--------|
| `↑` `↓` `pgup` `pgdn` | move |
| `space` | select / deselect the file, or every file in a folder |
| `a` / `n` | select all / none in the current view |
| `tab` / `shift+tab` | switch view: All, per type (IMG, VID), Folders |
| `enter` | open the folder under the cursor (`esc` goes back) |
| `s` | sort by size or by name |
| `v` | media: preview the file under the cursor |
| `P` | media: preview a random sample of 6 selected files |
| `p` | media: cycle the preset |
| `e` | media: switch the video encoder (GPU / CPU) |
| `i` | dev folders: select projects idle for at least any / 30d / 90d / 180d / 1 year |
| `d` | dev folders: Recycle Bin / Trash, or delete permanently |
| `o` | duplicates: which copy to keep (oldest, newest, shortest path) |
| `r` | duplicates: Recycle Bin / Trash, or delete permanently |
| `m` | switch modules on and off |
| `c` | process the selection (asks for confirmation first) |
| `q` | quit; while processing, stop safely |

While it works you see overall progress, an ETA, the files in progress
(videos with their own progress bar) and the most recent results. `q` stops:
running video encodes are aborted, and originals are only ever replaced by a
finished, verified result.

### Photos & videos (`media` module)

| | Balanced (default) | Max savings | High quality |
|---|---|---|---|
| JPEG quality | 82 | 75 | 90 |
| Photos larger than | 4096 px → scaled down | 2560 px → scaled down | never scaled |
| Video (H.265 CRF) | 26 | 28 | 23 |
| Videos larger than | never scaled | 1080p → scaled down | never scaled |

**Photos (JPEG)** are decoded and re-encoded. EXIF (date, orientation, GPS),
XMP, IPTC and the ICC color profile are copied into the new file. Motion
photos (a JPEG with a video inside, made by some phones) are skipped, because
re-encoding would drop the video. PNG, HEIC, WebP, AVIF and RAW files are
listed but left alone.

**Videos** are re-encoded to H.265/HEVC with ffmpeg. Audio is copied when it
is already AAC and converted to AAC otherwise; metadata such as recording date
and location is kept. Videos that are already HEVC, AV1 or VP9 are skipped.
`.mp4`, `.mov`, `.m4v` and `.mkv` keep their name and container. Older formats
(`.avi`, `.mts`, `.3gp`, `.wmv`, `.mpg`, …) become `.mp4`, and the original
file is deleted.

Ambiguous extensions are checked by content, so TypeScript `.ts` files and
Go's `go.mod` are not mistaken for videos.

#### What happens to your files

1. The file is compressed into a temporary folder; your file is untouched.
2. If the result isn't at least 10% smaller, the original is kept and the file
   is marked as "not worth it".
3. A video's result is probed: it must contain video and have the same length
   as the original.
4. The file is checked to be unchanged since it was indexed.
5. The original's contents are overwritten **in place** and its modification
   date is restored. Overwriting (instead of delete + rename) keeps the file's
   identity for sync clients and backup tools, including sharing and version
   history.

There is no undo: lossy compression can't be reversed. Use the preview first,
and make sure you have a backup or a sync service with version history.

#### GPU encoding

`e` switches between the GPU encoder and **x265** (CPU: slower, smallest
files). The GPU encoder is **VideoToolbox** on a Mac with Apple silicon and
**NVENC** on an NVIDIA card. It is much faster, but the files are larger at the
same quality (VideoToolbox's files can be two to three times the size of
x265's). NVENC is used by default when it works. On a Mac, x265 stays the
default because VideoToolbox gives back much less space; switch to it with `e`
when speed matters more.

Recent ffmpeg builds need a recent NVIDIA driver for NVENC. Older cards that
no longer get driver updates (such as the GTX 10 series, whose last driver
branch is 580) can use an older ffmpeg build instead: put an ffmpeg 8.0 build
in the `space-saver/ffmpeg-nvenc/bin` folder of your user cache directory
(`%LOCALAPPDATA%` on Windows, `~/Library/Caches` on macOS, `~/.cache` on
Linux). At startup, space-saver tests NVENC with the ffmpeg on your `PATH` and
then with that build, and uses the first one that works. The header shows which
one is used.

### Dev folders (`devjunk` module)

Lists dependency and build folders that the project's own tooling recreates.
A folder only matches when the file that produces it sits next to it (for
virtualenvs: `pyvenv.cfg` inside it), so a random `bin`, `build` or `vendor`
folder is never touched:

| Folder | Only when next to it |
|--------|----------------------|
| `node_modules`, `.next`, `.nuxt`, `.svelte-kit`, `.turbo`, `.parcel-cache`, `.angular`, `.vite` | `package.json` |
| `target` | `Cargo.toml` (Rust) or `pom.xml` (Maven) |
| `.venv`, `venv`, `env` | `pyvenv.cfg` inside |
| `__pycache__`, `.pytest_cache`, `.mypy_cache`, `.ruff_cache`, `.tox` | always (caches) |
| `bin`, `obj` | a `.csproj`, `.fsproj` or `.vbproj` |
| `.gradle`, `build` | `build.gradle(.kts)` or `settings.gradle(.kts)` |
| `build`, `.dart_tool` | `pubspec.yaml` (Flutter/Dart) |
| `vendor` | `composer.json` (PHP) |
| `Pods` | `Podfile` |
| `.terraform` | `*.tf` |
| `zig-cache`, `.zig-cache`, `zig-out` | `build.zig` |
| `cmake-build-*` | `CMakeLists.txt` |
| `.stack-work` | `stack.yaml` |
| `_build`, `deps` | `mix.exs` |
| `elm-stuff` | `elm.json` |

Each folder shows its size and how long its project has been idle: the newest
change to the project's files (a few levels deep, ignoring the junk folders)
or to its git index. By default, projects idle for 90 days or more are
selected; cycle that with `i`.

Folders go to the Recycle Bin (Windows) or Trash (macOS, Linux) so you can
still restore them, which also means the space only comes back once you empty
it. If Windows can't recycle a folder (too big for the bin, or a drive
without one), it asks before deleting it for good. `d` switches to deleting
permanently, which is faster. A pnpm `node_modules` mostly holds hard links
into pnpm's store, so removing it frees less than its listed size.

### Duplicates (`dupes` module)

Finds files of 100 KB or more with exactly the same content: re-downloaded
installers, photos copied into three backup folders, the same video in two
projects. It reads as little as possible: files are compared by size first,
then by a hash of their first 64 KB, and only files that still match are read
in full (SHA-256). Hard links to the same file are not duplicates, since
removing one frees nothing. Files inside hidden folders (`.git`, …) are left
out, and so are online-only files of sync clients that support it (such as
OneDrive files on demand), so nothing is downloaded. Other synced drives
(for example a streaming network drive) may still download files as they
are compared.

One copy of every group is always **kept** and can't be selected: by default
the oldest one, or the newest or the one with the shortest path (`o`). All
other copies are selected and go to the Recycle Bin / Trash, or are deleted
permanently (`r`). Right before a copy is removed, the kept copy is checked:
if it is gone or changed since the scan, the copy stays.

When one file is selected in two modules (a photo that is both compressible
and a duplicate copy), it is handled once, by the module that frees the most,
and the confirmation screen says so.

### Storage

History, logs and previews live in `space-saver` in your user config
directory (`%APPDATA%` on Windows, `~/Library/Application Support` on macOS,
`~/.config` on Linux). Override it with `SPACE_SAVER_HOME`.

* `history.jsonl`: files that were handled, with their size and date. A file
  that changes afterwards is offered again.
* `hashes.json`: content hashes from the duplicate search, so unchanged files
  aren't read again on the next scan. A hash is only reused while the file's
  size, modification time and (on macOS and Linux) change time are the same.
  Safe to delete; it is rebuilt as needed.
* `logs/`: one log per run, with every file's old and new size.
* `preview/`: preview runs, with `name.1-original.ext` and
  `name.2-compressed.ext` side by side.

---

## Modules

| Module | What it does |
|--------|--------------|
| `media` | Compresses photos (JPEG) and videos (to H.265). |
| `devjunk` | Removes dependency and build folders of idle projects. |
| `dupes` | Removes duplicate copies of files, keeping one of each. |

All modules scan the folder together. Press `m` to switch modules on and
off: a switched-off module's items are hidden, left out of the totals and
never processed, and switching it back on is instant (no rescan). `-m` picks
which modules start switched on, for example `space-saver -m devjunk ~/projects`.
Ideas for more modules are in [ROADMAP.md](ROADMAP.md); to build one, see
[CONTRIBUTING.md](CONTRIBUTING.md#adding-a-module).

## Contributing

Bug reports, ideas and pull requests are welcome. See
[CONTRIBUTING.md](CONTRIBUTING.md) for how to build space-saver, run the tests
and add a module. To report a problem that could cause data loss, see
[SECURITY.md](SECURITY.md).

## License

space-saver is released under the [MIT License](LICENSE).
