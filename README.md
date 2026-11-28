# mdtap

**Your markdown folder, as an editor in your browser.** Point mdtap at any directory, edit with a rich editor or
as source, and save straight back to your files. One binary, no account, no cloud, works offline.

![Starting mdtap, browsing files, editing diagrams with a live preview, saving, creating a file and switching to dark theme](docs/demo.gif)

## Why mdtap

- **Your files stay files.** Plain markdown on your disk, next to your code, in your git history.
- **It will not quietly mangle them.** Nothing is saved until you press save, unedited files are never rewritten,
  and files a rich editor would damage open as source, with the reason.
- **No surprises on save.** If a file changed on disk since you opened it, mdtap asks before overwriting.
- **Diagrams included.** Mermaid and PlantUML draw in your browser. No Java, no server.
- **Local and locked down.** Listens on your machine only, over HTTPS, with a single-use sign-in address.

> **Status:** young project, tested on Linux. The Windows build compiles but has not yet been tried on a real
> Windows machine; reports are welcome.

## Requirements

**To run** a built `mdtap`: only a current web browser.

**To build** it:

- [Go](https://go.dev/dl/) 1.25 or newer
- [Node.js](https://nodejs.org) 20.19+ or 22.12+, with npm
- `make` (on Windows, run it from Git Bash or another shell that provides `sh`)

**Optional:** on Linux, the `--pick` folder dialog needs `zenity` or `qarma`.

## Quick start

From the project folder, try it on a sample folder:

```bash
make demo ARGS=--open
```

The sample is a copy in `bin/demo`, so change anything you like; your edits stay until you run `make clean`.
For your own notes:

```bash
make run DIR=~/notes ARGS=--open
```

Your browser warns about the certificate on the first visit; see [HTTPS](#https).

## Build

```bash
make
```

The result is a single file, `bin/mdtap`; copy it wherever you like.

| Command | Does |
|---|---|
| `make` | build `bin/mdtap` |
| `make windows` | build `bin/mdtap.exe` for 64-bit Windows (works from Linux too) |
| `make release` | build Linux and Windows binaries, amd64 and arm64, into `dist/` |
| `make test` | run all tests |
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
- **Save** or Ctrl+S (Cmd+S) writes the file. Nothing is saved automatically.
- The **⋮** menu creates a file (with any folders in its name), deletes the open one **permanently** after
  asking, refreshes the list and switches the theme.
- HTML, comments, footnotes and unused link definitions cannot survive a rich editor, so such files open as
  **source**. Saving from the rich editor may restyle markdown, such as list markers. Frontmatter is kept as is.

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

Diagrams are edited as code with a live preview. PlantUML's standard library (`!include <...>`) is not included.

## HTTPS

mdtap serves HTTPS with a certificate it signs itself, so your browser warns on the first visit. Compare the
SHA-256 fingerprint mdtap prints with the one in the browser's certificate details, then accept it.

The key and certificate are kept in `.mdtap/tls.pem` in your home directory (`%USERPROFILE%\.mdtap` on
Windows), and renewed automatically. Never share that file.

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
    client_max_body_size 32m;   # saving large files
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

[MIT](LICENSE)
