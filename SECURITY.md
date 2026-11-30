# Security and data safety

space-saver overwrites and deletes files, so bugs that can lose data matter
as much as classic security problems. If you find one, please **do not open a
public issue**. Report it privately through GitHub's
[private vulnerability reporting](https://github.com/ProductionPanic/space-saver/security/advisories/new)
instead. You'll get a reply within a few working days.

Things that are in scope:

- space-saver changing, replacing or deleting a file that wasn't selected, or
  a file outside the folder it was started in.
- An original being replaced by a broken, truncated or wrong result, or
  replaced while the user asked it to stop.
- Indexing or a preview changing anything in the scanned folder.
- Metadata (dates, location, color profiles) being lost when the README says
  it is kept.

## What space-saver stores

- History, logs and previews live in a `space-saver` folder in your user
  config directory (or `SPACE_SAVER_HOME`). The history and logs hold the
  full paths and sizes of processed files; previews hold copies of the
  previewed files. Nothing is sent anywhere: space-saver makes no network
  connections.
- Temporary files are written to the system temp directory and removed when
  space-saver exits.
