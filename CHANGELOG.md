# Changelog

All changes that users notice are listed here. Versions follow [semantic versioning](https://semver.org).

## 1.5.2 - 2026-12-27

- Static sites with the Hudocs theme: the title at the top leads to the site's home page, also when the site is
  served below a folder, as on GitHub Pages. It gave a "not found" page.

## 1.5.1 - 2026-12-27

- A heading's comment button shows the comments already there, and **All comments** in the menu lists those of
  every file.
- A sent comment no longer stays in the box.

## 1.5.0 - 2026-12-26

- Security: a repository could make verso run a program. Opening a folder whose own git configuration named a
  filter ran it when the git marks were read, so update if you open folders that others made. The marks now run
  no filter, hook or signature check and fetch nothing. A file kept by Git LFS can now be marked as modified
  when it is not.
- Comment on a heading or a file. Comments are kept by verso, not in your files, and `verso --comments folder`
  prints them, for an agent to act on.
- In the changes view, **Undo this change** puts one change back and leaves the rest of the file as it is.
- A link can open a file at a heading, with `--show file#heading` or `#file=…&heading=…` in the address.
- Several directories can be served in one page: `verso docs specs`.
- Two headings that read alike no longer get the same link name.

## 1.4.1 - 2026-12-20

- Changes to a list are shown item by item, not as the whole list removed and added again, and in an edited
  paragraph or item the words that differ are marked.

## 1.4.0 - 2026-12-17

- Exported PDFs are tagged: screen readers get headings, lists, tables, links and code, in reading order, and
  a description of each picture. The language is English unless the frontmatter names another, such as
  `lang: fr`. The pages look as before; the files are larger.
- On a built website, a page title no longer starts with a space when its heading begins with a picture, such as a
  logo.
- Accessibility: task checkboxes and dialogs have names for screen readers, the commit list is a proper list box,
  each screen has a heading, and tooltips have names. Added and removed blocks carry a + or - sign as
  well as their colour, links in documents are underlined, one code colour of the light theme is darker, and the
  tab title stops blinking after five seconds instead of thirty.

## 1.3.2 - 2026-12-12

- Fixes in following changes on disk (fsnotify 1.10.1): a folder whose name starts like another one's is no
  longer affected when that one is removed or renamed, and a crash on Windows is gone.
- The line counts of changes made on disk and the messages of the file filter are in the same font as the rest, not
  in a serif one.

## 1.3.1 - 2026-12-11

- The documentation is published as a website, and the README links to it.

## 1.3.0 - 2026-12-11

- Updates the markdown renderer (marked 18.4.0) and the Vue build plugin (6.1.1).
- The website has a page for coming from mdtap.

## 1.2.1 - 2026-12-11

- The license notice of fsnotify, which 1.2.0 uses to watch the folder, was missing from the third-party notices.
  The checks of 1.2.0 caught it, so that version was tagged but never published: use 1.2.1.

## 1.2.0 - 2026-12-11

- **Files changed by other programs show up by themselves.** When an editor or an agent writes to a file of the
  folder, the open file updates at once, without **Refresh files**, and the list of files follows. A card shows
  the file with what changed since you last looked, added text in green and removed text in red, in place of the
  plain document. The page scrolls to the first change, and **Mark as seen** clears the card; **Hide changes**
  brings the plain document back. Your own saves count as seen. Several changes in a row add up against the same
  text.
- **What happened while you were away is still shown.** verso remembers the version you last looked at, also for
  files you only opened. A file that changed since, even through a commit, opens compared with that version, read
  from the file's git history; otherwise it is compared with the last commit. verso stores no copy of your
  documents: it keeps file names and version hashes in `~/.verso/seen`, readable only by you, and nothing in the
  browser.
- **Unsaved changes are never replaced.** When the open file changes on disk while you have unsaved changes, the
  newer file is kept aside and the card offers **Load it, discard mine** or **Keep mine**. Saving still asks
  what to do about the newer file. This replaces the question **Refresh files** used to ask.
- **The file list shows where something happened.** A file or folder that was just modified shows a dot and a
  pulsing icon for a few seconds, folded folders included (only the dot with reduced motion set). In a git
  repository, a letter at the end of a row says it is modified (M), added (A), not tracked (?) or in conflict
  (U); it stays until you mark the file as seen, also after a commit. Files that changed while the page is open
  show M even without git, and the folders of changed files open by themselves. Letters update as files change
  and when you return to the tab; nothing is shown when git is slow.
- **File history starts with the changes not committed yet.** The first entry, **Uncommitted changes**, shows the
  file on disk against the last commit in red and green, and follows the file while the history is open.
- **The tab title blinks, naming the file, when a file changes while you are in another tab.** For example
  "plan.md changed", or "3 files changed". It stays marked after half a minute and goes back to normal when you
  return. A tab left in the background keeps listening for 30 minutes.
- Nothing runs for this until a page is open: verso watches the folder only while a browser listens, uses the
  system's file notifications, and falls back to checking every two seconds where those are not available. It
  prints when a page starts and stops listening, how it watches, and which files changed, never their content.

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
