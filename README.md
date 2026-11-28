# mdtap

**Your markdown folder, as an editor in your browser.** Point mdtap at any directory, edit with a rich editor or
as source, and save straight back to your files. One binary, no account, no cloud, works offline.

![Starting mdtap, browsing files, editing a mermaid diagram with a live preview, saving, and switching to dark theme](docs/demo.gif)

## Quick start

With Go, Node and `make` installed (see [Build](#build)), from the project folder:

```bash
make demo ARGS=--open
```

That builds mdtap and opens a sample folder to play in. It is a copy in `bin/demo`, so change anything you like;
your edits stay until you delete that folder or run `make clean`. For your own notes:

```bash
make run DIR=~/notes ARGS=--open
```

Your browser warns about the certificate on the first visit, because mdtap signs it itself; see [HTTPS](#https).

## Why mdtap

- **Your files stay files.** Plain `.md` on your disk, next to your code, in your git history. No database, no
  import, no lock-in.
- **It will not quietly mangle them.** Nothing is saved until you press save, unedited files are never rewritten,
  and line endings and frontmatter are kept. Files a rich editor would damage open as source, with the reason.
  Saving from the rich editor may still restyle markdown, such as list markers.
- **No surprises on save.** If a file changed on disk since you opened it, mdtap asks before overwriting.
- **Diagrams included.** Mermaid and PlantUML draw in your browser, with a live preview while you edit. No Java,
  no server.
- **Reads like a docs site.** GitHub colors, highlighted code, task lists, tables and links between files, in
  light and dark.
- **Local and locked down.** Listens on your machine only, over HTTPS, with a single-use sign-in address.
- **Easy to ship.** A single executable for Linux and Windows, with the web app built in.

> **Status:** young project. It is tested on Linux. The Windows build compiles, but has not yet been tried on a
> real Windows machine; reports are welcome.

## Build

Needs Go 1.25 or newer, Node 20.19+ or 22.12+ with npm, and `make`. On Windows, run `make` from Git Bash or
another shell that provides `sh`, and use `make windows`.

```bash
make
```

The binary is `bin/mdtap`.

| Command | Does |
|---|---|
| `make` | install web dependencies if needed, build the UI and `bin/mdtap` |
| `make windows` | build `bin/mdtap.exe` for 64-bit Windows (works from Linux too) |
| `make release` | build Linux and Windows binaries, amd64 and arm64, into `dist/` |
| `make test` | vet and test the Go and web code |
| `make run DIR=path` | build and run on a folder |
| `make demo` | build and run on a copy of the demo folder |
| `make clean` | remove build output |

Builds show every command Go runs (`go build -x`). Add `V=0` for a quiet build, such as `make V=0` or
`make release V=0`.

## Use

```bash
mdtap [flags] [directory]
```

Without a directory, mdtap serves the current one, on port 63827. Open the address it prints in your browser, or
start it with `--open` to have that done for you. Press Ctrl+C to stop.

```bash
mdtap ~/notes
```

To run two folders at once, give the second one another port:

```bash
mdtap --port 63828 ~/work
```

| Flag | Meaning |
|---|---|
| `--pick` | choose the folder in a dialog (on Linux this needs `zenity` or `qarma`) |
| `--port N` | listen on port N instead of 63827 (`0` picks any free port) |
| `--open` | open the browser (off by default, except for a Windows double click) |
| `--http` | serve plain HTTP instead of HTTPS |
| `--public-url URL` | the address a reverse proxy serves mdtap at |
| `--remote-images` | load images from the internet (blocked by default) |
| `--version` | print the version |

## Diagrams

Write a fenced block marked `mermaid` or `plantuml` (or `puml`):

````markdown
```mermaid
flowchart LR
  A --> B
```
````

Diagrams can also live in their own files: `.mmd` or `.mermaid` for mermaid, `.puml` or `.plantuml` for
PlantUML. They are listed with your markdown, shown as drawings and edited as code with a live preview. To show
one inside a page, use the image syntax; a normal link opens the file:

```markdown
![Flow](diagrams/flow.mmd)
[Edit the flow](diagrams/flow.mmd)
```

For a block inside a page, the view shows the drawing. In the rich editor you edit the code and see the drawing update below it; the
diagram button in the toolbar inserts a starter block. Diagrams are drawn in your browser, so they work offline
and need no Java or server. PlantUML's standard library (`!include <...>`) is not included.

## HTTPS

mdtap serves HTTPS with a certificate it signs itself, so your browser warns on the first visit. To check that
you are really talking to your mdtap, compare the SHA-256 fingerprint it prints with the one in the browser's
certificate details, then accept the certificate.

The key and certificate are kept in `.mdtap/tls.pem` in your home directory (`%USERPROFILE%\.mdtap` on
Windows). The folder is created on the first run, for your user only. The certificate is renewed automatically;
delete the file to force a new one. Never share it.

### Behind a reverse proxy

Run the proxy on the same machine, turn mdtap's own TLS off and tell it the address people use:

```bash
mdtap --http --public-url https://notes.example.com ~/notes
```

It prints a sign-in address on that host. The proxy must pass the `Host` header on, and mdtap needs a host name
of its own (not a sub-path). For nginx:

```nginx
location / {
    proxy_pass http://127.0.0.1:63827;
    proxy_set_header Host $http_host;
    client_max_body_size 32m;   # saving large files
}
```

> **Warning:** this puts a tool that writes your files on the network. Use HTTPS on the proxy, add the proxy's
> own authentication, and do not expose it to the internet without it. mdtap itself has no passwords: its only
> protection is the single-use sign-in address.

## Windows

- Double-click `mdtap.exe` and choose a folder in the dialog; your browser opens. A console window stays open;
  close it to stop mdtap.
- You can also drag a folder onto `mdtap.exe`.
- From a terminal it behaves as above: `mdtap` serves the current folder, `mdtap C:\notes` serves that folder.
- The exe is not code-signed, so Windows SmartScreen may ask you to confirm the first start.

## Viewing and editing

- Files open in the view, which renders the markdown (including safe HTML) in GitHub's colors and follows links
  between files.
- **Edit** starts editing; the eye button goes back to the view without losing unsaved changes.
- Press **Save** or Ctrl+S (Cmd+S) to write the file. Nothing is saved automatically.
- **New file** (in the ⋮ menu, top right) creates a markdown or diagram file, and any folders in its name.
- **Delete file** (in the same menu) removes the open file **permanently**, after asking.
- Some markdown cannot survive a rich editor: HTML, comments, footnotes and unused link definitions. mdtap
  opens such files as **source** text and says why. You can force rich mode, which will drop that content.
- Saving from rich mode may restyle the markdown, for example list markers and table spacing. Files you do not
  edit are never rewritten.
- Frontmatter is kept exactly as it is; edit it in source mode.
- Remote images, such as badges, show as broken unless you start mdtap with `--remote-images`.

## Safety

- mdtap only listens on your own machine (127.0.0.1), using HTTPS unless you turn it off.
- The address ends in `#code=…`, a random single-use code that signs in one browser. The page trades it for a
  cookie and removes it from the address bar. Only a browser holding that cookie can read or change files.
  Restart mdtap to sign in again, for example after closing the browser or to use a second one.
- Browsers share cookies between ports of 127.0.0.1, so another web server running on your machine could receive
  mdtap's session cookie if you visit it.
- Only markdown and diagram files inside the chosen folder can be created, changed or deleted. Symlinks, hidden folders and `node_modules`
  are ignored.

## Contributing

The core is a small Go program in `internal/`, the editor is a Vue app in `web/`. Run `make test` before sending
a change.

## Licensing

mdtap is released under the [MIT License](LICENSE).

### External packages

The binary contains the packages below and their own dependencies.

| Package | License | Used for |
|---|---|---|
| [Go standard library](https://go.dev) | BSD-3-Clause | server and CLI |
| [ncruces/zenity](https://github.com/ncruces/zenity) | MIT | folder and error dialogs |
| [golang.org/x/image](https://pkg.go.dev/golang.org/x/image), [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | BSD-3-Clause | used by the dialogs |
| [Vue](https://vuejs.org) | MIT | UI framework |
| [Vuetify](https://vuetifyjs.com) | MIT | components |
| [Sneat Vuetify admin template (free)](https://github.com/themeselection/sneat-vuetify-vuejs-admin-template-free) | MIT | layout and styles, adapted in `web/src/@core` and `web/src/@layouts` |
| [Tiptap](https://tiptap.dev) and [ProseMirror](https://prosemirror.net) | MIT | editor and markdown conversion |
| [Marked](https://marked.js.org) | MIT | markdown rendering and the loss check |
| [DOMPurify](https://github.com/cure53/DOMPurify) | MPL-2.0 or Apache-2.0 | sanitizing the view |
| [lowlight](https://github.com/wooorm/lowlight) | MIT | code highlighting |
| [Mermaid](https://mermaid.js.org) | MIT | mermaid diagrams |
| [PlantUML for the browser](https://www.npmjs.com/package/@plantuml/core) | MIT | PlantUML diagrams |
| [Viz.js](https://github.com/mdaines/viz-js), shipped with PlantUML | MIT | diagram layout |
| [Graphviz](https://graphviz.org), compiled into Viz.js | EPL-2.0 | diagram layout |
| [Expat](https://libexpat.github.io), compiled into Viz.js | MIT | used by Graphviz |
| [highlight.js](https://highlightjs.org) | BSD-3-Clause | code highlighting, grammars and the GitHub code colors |
| [Public Sans](https://fontsource.org/fonts/public-sans) via Fontsource | OFL-1.1 | font |
| [Boxicons](https://github.com/box-icons/boxicons) via Iconify | MIT | icons |
| [Material Design Icons](https://github.com/Templarian/MaterialDesign) via Iconify | Apache-2.0 | icons |

Graphviz is distributed under the [Eclipse Public License 2.0](https://www.eclipse.org/legal/epl-2.0/). Its
source code is at <https://gitlab.com/graphviz/graphviz>, and the build that ships here is made by
[Viz.js](https://github.com/mdaines/viz-js).

Used only to build and test: [Vite](https://vite.dev), [@vitejs/plugin-vue](https://github.com/vitejs/vite-plugin-vue),
[vite-plugin-vuetify](https://github.com/vuetifyjs/vuetify-loader), [Sass](https://sass-lang.com),
[Iconify utils](https://iconify.design), [Vitest](https://vitest.dev) (all MIT) and [jsdom](https://github.com/jsdom/jsdom) (MIT).

### Sneat template notice

```
MIT License

Copyright (c) 2022 ThemeSelection

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```
