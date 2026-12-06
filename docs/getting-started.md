# Getting started

verso turns a folder of markdown files into an editor in your browser. Your files stay plain files on your disk;
verso only reads and writes them when you ask.

## Install

With [Go](https://go.dev/dl/) 1.26 or newer:

```bash
go install github.com/r2b1d1/verso@latest
```

Or download the archive for your system from the
[latest release](https://github.com/r2b1d1/verso/releases/latest), unpack it and run `verso`. On Windows, unzip
it and double-click `verso.exe`. To run verso you need only a current web browser. The home page of this site
lists every archive and how to check it.

## Open a folder

```bash
verso ~/notes
```

Without a folder, verso serves the current one. It prints an address; open it in your browser. Add `--open` to
have verso open the browser itself, or `--pick` to choose the folder in a dialog. Press Ctrl+C to stop.

```mermaid
flowchart LR
  A[verso ~/notes] --> B[prints an address]
  B --> C[open it in your browser]
  C --> D[edit and save your files]
```

## The sign-in address

The address holds a code that works once and signs in one browser. Opening it again from another browser, or
after verso restarted, does not work: start verso again to get a new address. Nothing but your folder's markdown
and diagram files can be changed, and verso listens on your machine only.

verso serves HTTPS with a certificate it signs itself, so the browser warns on the first visit. See
[HTTPS and proxies](https-and-proxies.md) to check the certificate and to serve verso behind a proxy.

## What you see

- The **file list** on the left, with a filter box. Drag its edge to resize it, or fold it into a rail.
- The **page** in the middle. It opens read-only; **Edit** switches to the editor.
- The **⋮** menu: new file, delete, refresh, file history, PDF export and the light or dark theme.

Next: [editing](editing.md).
