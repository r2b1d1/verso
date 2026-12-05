# <img src="web/public/logo.svg" alt="" width="40" height="40" align="top"> mdtap

**Your markdown folder, as an editor in your browser.** Point mdtap at any directory, edit with a rich editor or
as source, and save straight back to your files. One binary, no account, no cloud, works offline.

![Starting mdtap, browsing files, editing diagrams with a live preview, saving, resizing and folding the file panel, creating a file, browsing a file's git history, exporting a page as PDF and switching to dark theme](docs/demo.gif)

## Why mdtap

- **Your files stay files.** Plain markdown on your disk, next to your code, in your git history.
- **Careful with your text.** Nothing is saved until you press save, and what you did not edit is not rewritten.
  A file whose text would not survive the rich editor opens as source, with the reason.
- **No surprises on save.** If a file changed on disk since you opened it, mdtap asks before overwriting.
- **Diagrams included.** Mermaid and PlantUML draw in your browser. No Java, no server.
- **File history.** See what each git commit changed in the open file, in red and green.
- **PDF export.** One click gives a PDF with selectable text and your diagrams, in Latin or Arabic script and
  more, with no extra software.
- **Local and locked down.** Listens on your machine only, over HTTPS, with a single-use sign-in address.

> **Status:** young project, tested on Linux and Windows. Reports are welcome.

## Install

With [Go](https://go.dev/dl/) 1.26 or newer, and nothing else:

```bash
go install github.com/r2b1d1/mdtap@latest
```

The program is put in `$(go env GOPATH)/bin`.

Or download the archive for your system and `SHA256SUMS` from the
[latest release](https://github.com/r2b1d1/mdtap/releases/latest). To run mdtap you need only a current web
browser.

| System | Archive ends in |
|---|---|
| Linux, 64-bit Intel or AMD | `linux-amd64.tar.gz` |
| Linux, ARM | `linux-arm64.tar.gz` |
| Windows, 64-bit Intel or AMD | `windows-amd64.zip` |
| Windows, ARM | `windows-arm64.zip` |

On Linux, check the download, unpack it and start it:

```bash
sha256sum -c SHA256SUMS --ignore-missing
```

```bash
tar -xzf mdtap-*-linux-amd64.tar.gz
```

```bash
./mdtap-*-linux-amd64/mdtap --open ~/notes
```

`SHA256SUMS` only catches a damaged download: it comes from the same place as the archive. To check that
a file was built from this repository by its release workflow, use the [GitHub CLI](https://cli.github.com):

```bash
gh attestation verify mdtap-*-linux-amd64.tar.gz --repo r2b1d1/mdtap
```

On Windows, unzip it and double-click `mdtap.exe`; see [Windows](#windows). There are no macOS builds.

**Optional:** on Linux, the `--pick` folder dialog needs `zenity` or `qarma`.

## Build from source

You need:

- [Go](https://go.dev/dl/) 1.26 or newer
- [Node.js](https://nodejs.org) 22.22.2 or newer, with npm
- `make` (on Windows, run it from Git Bash or another shell that provides `sh`)

Get the source, then try it on a sample folder:

```bash
git clone https://github.com/r2b1d1/mdtap.git
```

```bash
cd mdtap
```

```bash
make demo ARGS=--open
```

The sample is a copy in `bin/demo`, so change anything you like; your edits stay until you run `make clean`.
For your own notes:

```bash
make run DIR="$HOME/notes" ARGS=--open
```

mdtap listens on port 63827. If that is taken, for example by another mdtap, let it pick a free one:

```bash
make demo ARGS="--open --port 0"
```

Your browser warns about the certificate on the first visit; see [HTTPS](#https).

### Make targets

```bash
make
```

The result is a single file, `bin/mdtap`; copy it wherever you like.

| Command | Does |
|---|---|
| `make` | build `bin/mdtap` |
| `make run DIR=folder` | build and run on a folder |
| `make demo` | build and run on a copy of the sample folder |
| `make windows` | build `bin/mdtap.exe` for 64-bit Windows (works from Linux too) |
| `make release` | build Linux and Windows binaries, amd64 and arm64, into `dist/` |
| `make package` | build the release archives and checksums in `dist/` (needs `zip`) |
| `make test` | run all tests |
| `make icon` | regenerate the Windows icon resources (maintainers) |
| `make notices` | regenerate `THIRD_PARTY_NOTICES.md` after a dependency changes (maintainers) |
| `make tag VERSION=v1.2.3` | create a release tag (maintainers) |
| `make clean` | remove build output |

Add `V=0` for a quiet build.

## Use

```bash
mdtap [flags] [directory]
```

Without a directory, mdtap serves the current one on port 63827. Open the address it prints, or add `--open`.
Press Ctrl+C to stop.

| Flag | Meaning |
|---|---|
| `--open` | open the browser (off by default, except for a Windows double click) |
| `--pick` | choose the folder in a dialog |
| `--port N` | listen on port N instead of 63827 (`0` picks any free port) |
| `--http` | serve plain HTTP instead of HTTPS |
| `--public-url URL` | the address a reverse proxy serves mdtap at |
| `--remote-images` | load images from the internet (blocked by default) |
| `--version` | print the version |

## Editing

- Files open in a read-only view. **Edit** switches to the rich editor or to source text; the eye button goes
  back without losing unsaved changes.
- The button in the corner of a code block copies its code, in the view and in the rich editor. A diagram
  shows its code, with that button, in the rich editor.
- mdtap opens documents up to 5 MB and shows images up to 20 MB; larger files are refused with a message.
- **Save** or Ctrl+S (Cmd+S) writes the file. Nothing is saved automatically.
- If mdtap restarts while you are editing, the page asks for the new address and keeps your unsaved text. This
  works when it restarts on the same port.
- Saving replaces the file. Its permissions and, where allowed, owner are kept; hard links, access control lists
  and extended attributes are not.
- The file panel can be resized: drag its edge (double-click resets it; with the keyboard, focus the edge and use the
  left and right arrow keys). The round button on the edge, or dragging the edge far enough, folds it into a narrow
  rail; the button opens it again. Width and fold state are remembered. On narrow windows it is an overlay instead.
- The **⋮** menu has, in this order: new file (with any folders in its name), delete the open file
  **permanently** after asking, refresh the list and the open file (if it changed on disk; unsaved changes are only
  discarded after asking), [file history](#file-history), [export as PDF](#pdf-export) and
  the theme switch.
- Before offering rich editing, mdtap checks that saving would keep what the file says. HTML, comments,
  footnotes, link definitions and anything else it would rewrite make the file open as **source**.
- A table row with more cells than its header always opens as source, with no way to force the rich editor:
  the extra text would be dropped.
- Saving from the rich editor writes the blocks you did not edit exactly as they were. A block you edit keeps
  its line wraps, but may be restyled: list markers and numbering, table padding, heading and code fence style,
  emphasis characters and spacing. Frontmatter is kept as is.
- Text typed or pasted in the rich editor stays text: where it would read as a list, heading, quote or
  formatting, only the character that causes this is escaped. Pasted plain text keeps its line wraps. Typing a
  shortcut such as `- ` at the start of a line still makes a list, which you can undo.

## File history

If `git` is installed and the folder is inside a git repository, **File history** in the menu shows, in place of
the document, the commits that changed the open file (the newest 200) and the file as it was in the selected
one, with what that commit changed marked in red (removed) and green (added). **View** shows the rendered
document; **Plain** shows the source, line by line. Drag the line between the list and the text to widen the
list. Other files show their own history while it stays open; the cross closes it. It is read-only: nothing is
restored or changed. Renames are not followed.

## PDF export

Choose **Export as PDF** in the **⋮** menu. mdtap writes the file and your browser downloads it. Text is real,
selectable text.

- The open document is exported with its unsaved changes, on A4 pages, in light colors.
- Diagrams and SVG pictures are drawn by the browser and placed as sharp pictures, so their text cannot be
  selected. A diagram that cannot be drawn appears as its code.
- Latin, Greek, Cyrillic and Arabic text is supported. Other characters, such as Chinese or most emoji, show
  as a replacement mark and the app tells you.
- Frontmatter is left out. Web links, links to headings and a heading outline work; links to other files become
  plain text.
- Raw HTML keeps only its words, code is not colored, and pictures from the internet are not fetched.
- Some documents are refused with a message: more than 1,000 pages, tables over 60 columns or 20,000 cells, very
  deep nesting, huge unbroken blocks of text, or an export that takes over 30 seconds.

## Diagrams

Write a fenced block marked `mermaid` or `plantuml`:

````markdown
```mermaid
flowchart LR
  A --> B
```
````

Or keep a diagram in its own file (`.mmd`, `.mermaid`, `.puml`, `.plantuml`). Show it inside a page with the
image syntax; a normal link opens the file:

```markdown
![Flow](diagrams/flow.mmd)
[Edit the flow](diagrams/flow.mmd)
```

Diagrams are edited as code with a live preview.

A PlantUML diagram can include `.puml`, `.plantuml`, `.iuml` and `.pu` files of the folder, with `!include`,
`!includesub` and the like (mdtap does not list or edit `.iuml` and `.pu` files). A name is relative to the file it is written in, or to the top of the folder when it
starts with `/`. Included files are read as saved on disk. Files outside the folder, web addresses and
PlantUML's standard library (`!include <...>`) are not available. Mermaid has no way to include files.

Of PlantUML's themes, those under the MIT or Apache 2.0 license ship with mdtap
([list](THIRD_PARTY_NOTICES.md#plantuml-themes)). Others, among them `plain`, are not available.

## HTTPS

mdtap serves HTTPS with a certificate it signs itself, so your browser warns on the first visit. Compare the
SHA-256 fingerprint mdtap prints with the one in the browser's certificate details, then accept it.

The key and certificate are kept in `.mdtap/tls.pem` in your home directory (`%USERPROFILE%\.mdtap` on
Windows). mdtap renews the certificate when it starts and finds it close to expiry (within 30 days), so a
long-running instance should be restarted now and then. Never share that file.

### Behind a reverse proxy

Run the proxy on the same machine and tell mdtap the address people use:

```bash
mdtap --http --public-url https://notes.example.com ~/notes
```

The proxy must pass the `Host` header on, and mdtap needs a host name of its own (not a sub-path). For nginx:

```nginx
location / {
    proxy_pass http://127.0.0.1:63827;
    proxy_set_header Host $http_host;
    client_max_body_size 64m;   # a PDF export of a long document with diagrams can reach 54 MB
}
```

> **Warning:** this puts a tool that changes your files on the network. Use HTTPS on the proxy and the proxy's
> own authentication. mdtap has no passwords.

## Windows

- Double-click `mdtap.exe` and choose a folder; your browser opens. Close the console window to stop mdtap.
- You can also drag a folder onto `mdtap.exe`, or run it from a terminal as above.
- The exe is not code-signed, so SmartScreen may ask you to confirm the first start.

## Security

The address mdtap prints contains a single-use code that signs in one browser. Only markdown and diagram files
inside the chosen folder can be changed. See [SECURITY.md](SECURITY.md) for details and for reporting a problem.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE). The components mdtap contains are under their own licenses, listed with their texts in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

mdtap is an independent project. It is not affiliated with or endorsed by Mermaid, PlantUML or any other
project it contains or names; their names belong to their owners.
