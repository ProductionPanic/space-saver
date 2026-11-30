# Roadmap and module ideas

Ideas for space-saver, roughly ordered by space saved versus effort. Each
module implements `core.Module` (see [CONTRIBUTING.md](CONTRIBUTING.md#adding-a-module)).

## Done

- **`media`**: compress photos (JPEG) and videos (to H.265), with previews.
- **`devjunk`**: leftover dependency and build folders of software projects
  (`node_modules`, `target`, `.venv`, …), only where the matching project file
  is next to them. Shows how long the project has been idle and moves folders
  to the Recycle Bin / Trash.

## Big wins, easy to build

- **`dupes`: duplicate files.** The same photo in three backup folders. Group
  by size first, then a hash of the first 64 KB, then a full hash, so very
  little is read. Keep one per group (oldest, or shortest path) and send the
  rest to the Recycle Bin.
  *Needs a core addition:* an "after the walk" step, because duplicates are
  only known once everything has been seen.
- **`downloads`: old installers and archives.** `.exe`, `.msi`, `.dmg`,
  `.iso`, `.zip` over a size threshold and older than N months. Flag a `.zip`
  when a folder with the same name sits next to it (already extracted).

## Fits next to the media module

- **Photo formats.** PNG photos (not screenshots) to JPEG; BMP/TIFF to JPEG
  or HEIC/AVIF. Lossless PNG optimisation (oxipng-style) for screenshots:
  10–40% smaller with zero quality loss.
- **Similar photos.** Burst shots and near-duplicates via a perceptual hash.
  The UI shows groups so you keep the best one. Needs the same after-walk
  step as `dupes`.
- **Audio.** WAV/AIFF to FLAC (lossless, about half the size), or Opus/AAC for
  voice memos.

## System clean-up (mostly Windows)

- **`caches`.** Browser caches, `%TEMP%`, Go/npm/pnpm/pip/NuGet/Gradle caches,
  Docker build cache, old Windows Update files. Show what each one is and
  whether it rebuilds itself.
- **`stale`: large, forgotten files.** Anything over 500 MB that wasn't
  opened in more than a year (last access time, where the OS records it).
  Only lists them; you decide.

## Core features every module benefits from

- **Move instead of delete.** Send items to an archive drive or folder
  instead of the Recycle Bin, as a core action.
- **Report export.** Write the list to an HTML or CSV file to clean up later
  or share.
- **After-walk step** for modules that compare items with each other
  (`dupes`, similar photos).
- **Memory limit** for the photo workers: very large JPEGs on four workers
  can use several GB of RAM.
