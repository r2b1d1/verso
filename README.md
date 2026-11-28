# mdtap

Edit the markdown files of a folder in your browser. One binary, Linux and Windows.

mdtap shows the folder's `.md` files in a sidebar. A file opens in a read-only view; **Edit** switches to a rich
(WYSIWYG) editor or to source text.
Saving writes straight back to the file. Everything runs on your machine and works offline.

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
| `make clean` | remove build output |

## Use

```bash
mdtap [flags] [directory]
```

Without a directory, mdtap serves the current one. It prints an address and opens it in your browser.
Press Ctrl+C to stop.

```bash
mdtap ~/notes
```

| Flag | Meaning |
|---|---|
| `--pick` | choose the folder in a dialog (on Linux this needs `zenity` or `qarma`) |
| `--port N` | listen on port N instead of a free one |
| `--no-open` | do not open the browser |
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

The view shows the drawing. In the rich editor you edit the code and see the drawing update below it; the
diagram button in the toolbar inserts a starter block. Diagrams are drawn in your browser, so they work offline
and need no Java or server. PlantUML's standard library (`!include <...>`) is not included.

## Windows

- Double-click `mdtap.exe` and choose a folder in the dialog. A console window stays open; close it to stop mdtap.
- You can also drag a folder onto `mdtap.exe`.
- From a terminal it behaves as above: `mdtap` serves the current folder, `mdtap C:\notes` serves that folder.
- The exe is not code-signed, so Windows SmartScreen may ask you to confirm the first start.

## Viewing and editing

- Files open in the view, which renders the markdown (including safe HTML) and follows links between files.
- **Edit** starts editing; the eye button goes back to the view without losing unsaved changes.
- Press **Save** or Ctrl+S (Cmd+S) to write the file. Nothing is saved automatically.
- Some markdown cannot survive a rich editor: HTML, comments, footnotes and unused link definitions. mdtap
  opens such files as **source** text and says why. You can force rich mode, which will drop that content.
- Saving from rich mode may restyle the markdown, for example list markers and table spacing. Files you do not
  edit are never rewritten.
- Frontmatter is kept exactly as it is; edit it in source mode.
- Remote images, such as badges, show as broken unless you start mdtap with `--remote-images`.

## Safety

- mdtap only listens on your own machine (127.0.0.1).
- The printed address signs in one browser, once. Restart mdtap to sign in again, for example after closing the browser.
- Browsers share cookies between ports of 127.0.0.1, so another web server running on your machine could receive
  mdtap's session cookie if you visit it.
- Only existing `.md` files inside the chosen folder can be changed. Symlinks, hidden folders and `node_modules`
  are ignored.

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
| [highlight.js](https://highlightjs.org) | BSD-3-Clause | code highlighting and language grammars |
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
