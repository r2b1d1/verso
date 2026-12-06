# Getting started

mdtap turns a folder of markdown files into an editor in your browser. Your files stay plain files on your disk;
mdtap only reads and writes them when you ask.

## Install

With [Go](https://go.dev/dl/) 1.26 or newer:

```bash
go install github.com/r2b1d1/mdtap@latest
```

Or download the archive for your system from the
[latest release](https://github.com/r2b1d1/mdtap/releases/latest), unpack it and run `mdtap`. On Windows, unzip
it and double-click `mdtap.exe`. To run mdtap you need only a current web browser. The home page of this site
lists every archive and how to check it.

## Open a folder

```bash
mdtap ~/notes
```

Without a folder, mdtap serves the current one. It prints an address; open it in your browser. Add `--open` to
have mdtap open the browser itself, or `--pick` to choose the folder in a dialog. Press Ctrl+C to stop.

```mermaid
flowchart LR
  A[mdtap ~/notes] --> B[prints an address]
  B --> C[open it in your browser]
  C --> D[edit and save your files]
```

## The sign-in address

The address holds a code that works once and signs in one browser. Opening it again from another browser, or
after mdtap restarted, does not work: start mdtap again to get a new address. Nothing but your folder's markdown
and diagram files can be changed, and mdtap listens on your machine only.

mdtap serves HTTPS with a certificate it signs itself, so the browser warns on the first visit. See
[HTTPS and proxies](https-and-proxies.md) to check the certificate and to serve mdtap behind a proxy.

## What you see

- The **file list** on the left, with a filter box. Drag its edge to resize it, or fold it into a rail.
- The **page** in the middle. It opens read-only; **Edit** switches to the editor.
- The **⋮** menu: new file, delete, refresh, file history, PDF export and the light or dark theme.

Next: [editing](editing.md).
