# Changelog

## 0.1.1

- Fixed: after a failed save or a conflict, switching notes, New and Delete no longer replace unsaved text. Closing the tab after a conflict saves a conflict copy.
- Fixed: search highlighting could match inside its own markup.
- Faster backlinks (link targets are resolved from one map, 3000 notes in about 0.1 s). Same-title notes resolve deterministically.
- Preview shows the label of `[[name|label]]`. Conflict copies use readable local times.
- Note names that Windows cannot store (CON, NUL, COM1, trailing dot) are refused.
- Added a release workflow that sets `-version`, a browser test and JS unit tests.

## 0.1.0

First version: markdown files on disk, instant search, `[[backlinks]]`, a saved version on every change, atomic saves, conflict protection, trash instead of delete.
