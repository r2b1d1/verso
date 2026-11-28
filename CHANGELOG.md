# Changelog

All changes that users notice are listed here. Versions follow [semantic versioning](https://semver.org).

## Unreleased

## 0.1.1 - 2026-11-28

- Can be installed with `go install github.com/r2b1d1/mdtap@latest`.
- A table with a row longer than its header opens as source: the rich editor dropped the extra cells.
- Line wraps survive typing, pasting, splitting and joining in the rich editor.
- Saving from the rich editor writes unedited blocks exactly as they were.
- Typed or pasted literal text no longer becomes a list, heading or quote when saved.
- Links and images to addresses with spaces are saved as such.
- A new logo.

## 0.1.0 - 2026-11-27

First release.

- Browse, view and edit the markdown files of a folder from your browser, with explicit save.
- Rich editor and source editor. Files whose text the rich editor would rewrite open as source.
- Mermaid and PlantUML diagrams, in markdown or in their own files, drawn offline with a live preview.
- Create and delete files; changes made by other programs are detected before saving.
- HTTPS with a self-signed certificate, single-use sign-in, and signing in again without losing unsaved text.
- `--public-url` and `--http` for use behind a reverse proxy.
- Folder dialog on Windows; Linux and Windows binaries.
