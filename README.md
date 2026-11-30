# space-saver

Terminal UI that indexes a folder and frees space with pluggable modules.

```
space-saver "G:\My Drive"            # all modules
space-saver -m media "G:\My Drive\Photos"
```

## Media module

- **Photos (JPEG):** re-encoded (quality 82 by default; very large photos are scaled down to 4096 px on the longest side). EXIF (date, orientation, GPS), XMP, ICC color profile and the file date are kept. Motion photos are skipped.
- **Videos:** re-encoded to H.265/HEVC. Audio, metadata and dates are kept. Videos that are already HEVC/AV1/VP9 are skipped. Old formats (`.avi`, `.mts`, `.3gp`, …) become `.mp4`, and the original is deleted.
- A file is only replaced if the result is at least 10% smaller. Each video is checked (it must play and its length must match) before it replaces the original.
- Originals are overwritten **in place**, so Google Drive keeps the file's identity (shares, links) and its previous version (~30 days).
- Files that were already handled are remembered in `%APPDATA%\space-saver\history.jsonl` and are not selected again. Logs go to `%APPDATA%\space-saver\logs`.

Presets (`p`): Balanced · Max savings (also scales to 1080p and 2560 px) · High quality.
Encoder (`e`): x265 on the CPU (best quality per MB, slow) or NVENC on the GPU (fast).

### GPU encoding on a GTX 10-series card

NVIDIA's 580 driver branch is the last one for Pascal cards, but current ffmpeg builds need a newer NVENC API.
space-saver also looks for a second ffmpeg in `%LOCALAPPDATA%\space-saver\ffmpeg-nvenc\bin` (an ffmpeg 8.0 build works with driver 58x) and uses it for NVENC if it works.

## Keys

`↑↓` move · `space` select · `a`/`n` all/none in view · `tab` All/kind/Folders view · `enter` open folder · `s` sort ·
`v` preview the highlighted file · `P` preview 6 random selected files · `c` compress · `q` quit

A preview writes `name.1-original.ext` and `name.2-compressed.ext` to `%APPDATA%\space-saver\preview\…` and does not touch your files.

## Adding a module

Implement `core.Module` (`internal/core/core.go`) in a new package under `internal/` and add one line to `registry` in `main.go`.
The walk, list, selection, confirmation, progress, history and logs are shared.
A module only decides what it matches (`Match`) and how it processes one item (`Process`).
For example, a dev-junk module would claim `node_modules`/`target`/`.venv` directories (returning `skipDir=true`), sum their size, and delete them to the Recycle Bin.

## Build

```
go build -o space-saver.exe .
go test ./...
```
