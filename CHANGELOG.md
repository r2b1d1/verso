# Changelog

All changes that users notice are listed here. Versions follow [semantic versioning](https://semver.org).

## Unreleased

## 0.4.0 - 2026-11-30

- Code blocks have a button that copies them with one click.
- PlantUML diagrams can include `.puml`, `.plantuml`, `.iuml` and `.pu` files of the folder.

## 0.3.2 - 2026-11-30

- The Windows program has the mdtap icon.

## 0.3.1 - 2026-11-28

- PlantUML themes under the GPL or without a stated license are no longer included, `plain` among them.
- Link titles, picture descriptions and addresses pasted from web pages can no longer leave live HTML in a file.
- A PDF export can no longer exhaust memory or hold up the server: documents of extreme shape are refused, and an
  export gives up after 30 seconds.

## 0.3.0 - 2026-11-28

- PDF export is made by mdtap and downloaded, instead of using the browser's print dialog; Ctrl+P prints as
  usual again. It supports Latin, Greek, Cyrillic and Arabic text.

## 0.2.0 - 2026-11-28

- Export a page as PDF, with selectable text, from the ⋮ menu or with Ctrl+P.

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
