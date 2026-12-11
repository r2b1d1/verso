# Changelog

All changes that users notice are listed here. Versions follow [semantic versioning](https://semver.org).

## Unreleased

## 1.1.0 - 2026-12-11

- **A second verso takes the next free port.** When the default port, 63827, is taken, verso tries 63828, 63829
  and so on, up to 100 ports, and says which one it uses. A port you ask for with `--port N`, or any port with
  `--public-url`, is used as given: verso refuses to start when it is taken, as before.

## 1.0.1 - 2026-12-11

- Built with Go 1.27.5. The 1.0.0 files were built with Go 1.27.4, whose standard library has four known
  vulnerabilities (excessive CPU or memory use in `net/http` and `encoding/json`) that verso's code calls.
  Use 1.0.1 and not 1.0.0.
- `make test` now also runs go vet, staticcheck and ESLint, `make vuln` checks for known vulnerabilities
  (`govulncheck`), and `make tag` refuses to tag a release when it finds one. CI runs the same checks.
- The license names its copyright holder.

## 1.0.0 - 2026-12-11

The first release. This lists everything verso does, from the first commit on. The project began under the
name mdtap and was renamed before this release.

### The editor

- Browse, view and edit the markdown files of a folder from your browser, with explicit save. Files open as a
  rendered page; **Edit** switches to the rich editor or to the source.
- Files whose text the rich editor would rewrite open as source. Unedited blocks are saved exactly as they were,
  line wraps survive typing, pasting and splitting, and typed or pasted literal text never turns into a list,
  heading or quote. A table with a row longer than its header opens as source.
- Unsaved text survives a restart or signing in again. Changes made by other programs are detected before saving,
  and **Refresh files** reloads the open file, asking first if you have unsaved changes.
- Create and delete files from the menu. A new file cannot be named like a Windows device (`CON`, `NUL`, `COM1`,
  and so on).
- The file panel can be resized by dragging its edge or with the arrow keys, folds into a narrow rail, and keeps
  its size between visits. A filter box narrows the file list.
- A light and a dark theme.
- Code blocks have a button that copies them with one click.
- Links, picture descriptions and addresses pasted from web pages can no longer leave live HTML in a file.

### Diagrams

- Mermaid and PlantUML diagrams, in a markdown file or in their own `.mmd`, `.puml`, `.plantuml`, `.iuml` and
  `.pu` files, are drawn offline with a live preview.
- A PlantUML diagram can include files of the folder, up to 200 KB each. PlantUML themes under the GPL, or without
  a stated license, are not included.

### File history and PDF

- **File history** shows the commits of the open file and the file as it was in each, with the changes of the
  commit marked in red and green, when git is installed and the folder is in a repository. It follows the open
  file and has a rendered and a plain view.
- **Export as PDF** makes a PDF with selectable text, made by verso and downloaded, in Latin, Greek, Cyrillic and
  Arabic. Documents of extreme shape are refused, and an export gives up after 30 seconds. Ctrl+P prints as usual.

### Static websites

- `--build` writes a static website with Hugo from a site map, `site/site.yml`, which lists the pages in order and
  groups them in sections. It asks before it downloads Hugo the first time. The site goes to a folder of the
  project; `--out`, `--base-url` and `--strict` override where it goes and where it is served, and make warnings
  fail it.
- Built sites use the Hugo theme Book, Hextra, Hudocs or Lotus Docs, downloaded after asking and checked against a
  pinned size and checksum. `theme` in the site map, the Static site view or `--theme` chooses the theme.
  Hextra's search engine and Hudocs's icon list come with the theme, so builds stay offline; Lotus Docs and Hudocs
  need Dart Sass for their styles, downloaded the same way.
- **Static site** in the menu edits the site map (pages, order, sections, title, theme, address and output
  folder) in place of the open file, and builds the site. Pages and sections are dragged into place, or moved with
  buttons; sections can hold sections, and a file can be listed in several sections. Drafts, which the site
  leaves out, are marked.
- Mermaid and PlantUML diagrams of the pages are drawn as SVG pictures, kept in `site/diagrams`. `--build` draws
  the ones that have no picture yet with an installed Chrome, Chromium or Edge, headless, so a site builds without
  the app. `--browser` chooses the program; `--browser none` leaves them as code.
- Code blocks of built sites have a copy button in all four themes, also on pages served without HTTPS. Hextra and
  Hudocs keep their own code look.
- Every built site ends with "Built by verso" in its footer, linking to the project.
- `--install-hugo` downloads a fixed version of Hugo, after asking. `--remove-hugo` and `--remove-theme name` (or
  `all`) delete what verso downloaded, showing what they delete and asking first; `--yes` answers for scripts.

### Command line

- `verso [directory]` serves a folder, by default the current one, on port 63827. `--pick` chooses the folder in
  a dialog, which is also what starting verso by double click does on Windows. Without a display, `--pick` says
  so and exits with an error.
- verso tells what it is doing: how it started, each change the app makes and each request refused or failed, with
  the reason. `--build` says its steps, which one failed and why. `--quiet` leaves these lines out; warnings,
  errors, questions and the sign-in address stay.
- `--completion bash|zsh|fish|powershell` prints a tab-completion script that completes the flags that go
  together, the theme names and folders.
- The folder verso keeps in your home directory is `~/.verso`. The first run moves an existing `~/.mdtap` there,
  with its certificate and downloads, and a site folder made by a build of the old name is still replaced by the
  next build.

### Security and installation

- HTTPS with a self-signed certificate, and a single-use sign-in address. `--public-url` and `--http` are for use
  behind a reverse proxy.
- Release files for Linux and Windows, with the verso icon on the Windows program. The files of a public
  repository carry a signed statement of where they were built (GitHub build provenance), and the third-party
  notices hold the copyright and license text of every component.
- Can be installed with `go install github.com/r2b1d1/verso@latest`. Building from source needs Node.js 22.22.2
  or newer.
