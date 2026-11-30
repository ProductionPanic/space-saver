# space-saver 🗜️

Win back disk space without losing what matters. space-saver indexes a folder,
shows you where the space goes, and shrinks what you select: photos are
re-encoded, and videos are converted to H.265 with a quality loss that is hard
to notice. It runs as a single Go binary with a terminal UI. Modules are
pluggable, so other kinds of clean-up can be added later.

![space-saver: browsing a folder of photos and videos, then compressing them](docs/demo.gif)

## Features
* **See where the space goes:** every photo and video, biggest first, with per-type and per-folder totals.
* **Pick what to shrink:** select files or whole folders, or filter to photos or videos.
* **Preview first:** compress one file or a random sample into a separate folder and compare them side by side. Nothing in your folder changes.
* **Careful by default:** a file is only replaced when the result is at least 10% smaller. Each new video is checked before it replaces the original, and dates and photo metadata are kept.
* **Fast:** photos are compressed in parallel, and videos can use the GPU (NVIDIA NVENC) or the CPU (x265).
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
Download a binary for your platform from the
[releases page](https://github.com/ProductionPanic/space-saver/releases), or
build it with Go:

```bash
go install github.com/ProductionPanic/space-saver/cmd/space-saver@latest
```

This installs a binary called `space-saver` in `$(go env GOPATH)/bin`.

### Platforms
space-saver is developed on Windows and also builds and runs on macOS and
Linux. GPU encoding needs an NVIDIA card. Without one, videos are encoded on
the CPU.

---

## Usage

```
space-saver [folder]              index a folder (default: the current one) with all modules
space-saver -m media [folder]     only run the given modules (comma separated)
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
| `v` | preview the file under the cursor |
| `P` | preview a random sample of 6 selected files |
| `p` | cycle the preset |
| `e` | switch the video encoder (GPU / CPU) |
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

`e` switches between **NVENC** (NVIDIA GPU: much faster, files somewhat
larger) and **x265** (CPU: slower, smallest files). NVENC is used by default
when it works.

Recent ffmpeg builds need a recent NVIDIA driver for NVENC. Older cards that
no longer get driver updates (such as the GTX 10 series, whose last driver
branch is 580) can use an older ffmpeg build instead: put an ffmpeg 8.0 build
in the `space-saver/ffmpeg-nvenc/bin` folder of your user cache directory
(`%LOCALAPPDATA%` on Windows, `~/Library/Caches` on macOS, `~/.cache` on
Linux). At startup, space-saver tests NVENC with the ffmpeg on your `PATH` and
then with that build, and uses the first one that works. The header shows which
one is used.

### Storage

History, logs and previews live in `space-saver` in your user config
directory (`%APPDATA%` on Windows, `~/Library/Application Support` on macOS,
`~/.config` on Linux). Override it with `SPACE_SAVER_HOME`.

* `history.jsonl`: files that were handled, with their size and date. A file
  that changes afterwards is offered again.
* `logs/`: one log per run, with every file's old and new size.
* `preview/`: preview runs, with `name.1-original.ext` and
  `name.2-compressed.ext` side by side.

---

## Modules

| Module | What it does |
|--------|--------------|
| `media` | Compresses photos (JPEG) and videos (to H.265). |

Ideas for future modules: leftover development folders (`node_modules`,
`target`, `.venv`, …), duplicate files, and large files you haven't opened in
years. See [CONTRIBUTING.md](CONTRIBUTING.md#adding-a-module).

## Contributing

Bug reports, ideas and pull requests are welcome. See
[CONTRIBUTING.md](CONTRIBUTING.md) for how to build space-saver, run the tests
and add a module. To report a problem that could cause data loss, see
[SECURITY.md](SECURITY.md).

## License

space-saver is released under the [MIT License](LICENSE).
