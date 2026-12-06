# Changelog

All changes that users notice are listed here. Versions follow [semantic versioning](https://semver.org).

## Unreleased

## 0.8.0 - 2026-12-07

- **mdtap is now called verso.** The command is `verso`, the repository is `r2b1d1/verso`, and the folder it
  keeps in your home directory is `~/.verso`. The first run moves an existing `~/.mdtap` there, with its
  certificate and downloads. The default port, 63827, and the sites built before are unchanged: a folder made by
  a build of the old name is still replaced by the next build. Earlier entries below use the old name.
- `--completion bash|zsh|fish|powershell` prints a tab-completion script: it completes the flags that go together,
  the theme names and folders. See the README.
- `--build` writes a static website with Hugo from a site map, `site/site.yml`, which lists the pages in
  order and groups them in sections. It asks before it downloads Hugo the first time. The site goes to a folder
  of the project; `--out`, `--base-url` and `--strict` override where it goes and where it is served, and make
  warnings fail it.
- Built sites use the Hugo theme Book, Hextra, Hudocs or Lotus Docs, downloaded after asking and checked like Hugo;
  `theme` in the site map, the Static site view or `--theme` chooses the theme. Hextra's search engine comes
  with it, pinned too, so builds stay offline. Lotus Docs comes with the Bootstrap modules it imports, and needs
  Dart Sass for its styles, which mdtap downloads the same way. Hudocs also needs Dart Sass, and comes with the
  icon list it would fetch while building.
- **Static site** in the menu edits the site map (pages, order, sections, title, theme, address and output
  folder) in place of the open file, and builds the site. Pages and sections are dragged into place, or moved
  with buttons; sections can hold sections, and a file can be listed in several sections. Drafts, which the
  site leaves out, are marked. It draws the Mermaid
  and PlantUML diagrams of those pages as SVG pictures, kept in `site/diagrams` so that `--build` shows them
  too, and asks before downloading Hugo or the theme.
- `--build` draws the diagrams that have no picture yet with an installed Chrome, Chromium or Edge, headless,
  so a site builds without the app. `--browser` chooses the program; `--browser none` leaves them as code.
- Code blocks of built sites have a copy button in all four themes: Hextra and Hudocs bring their own, and
  mdtap adds one for Book and Lotus Docs.
- Every built site ends with "Built by mdtap" in its footer, linking to the project, in all three themes.
- `mdtap --build` says what it is doing (the site map, the theme, Hugo, the diagrams, the build), which step
  failed and why. A home page that cannot be published, which used to say "see above" with nothing above,
  now gives the reason.
- The served app tells what it is doing: how it started, each change the app makes, and each request refused or
  failed, with the reason (a wrong launch code, another site, a file not found). `--quiet` leaves out these lines
  and those of `--build`; warnings, errors, questions and the sign-in address stay.
- `--remove-hugo` deletes the Hugo and Dart Sass that mdtap downloaded, and `--remove-theme name` (or `all`)
  deletes a downloaded theme. They show what they would delete and how much space it frees, and ask first;
  `--yes` answers for scripts. Building a site downloads what it needs again, after asking.
- `--install-hugo` downloads a fixed version of Hugo, after asking, and checks it against a built-in checksum.

## 0.7.0 - 2026-12-05

- **Refresh files** also reloads the open file when it changed on disk, asking first if you have unsaved changes.
- The file panel can be resized by dragging its edge or with the arrow keys, and folds into a narrow rail.
  It has its own grey background and keeps its size between visits.
- **File history** in the menu shows the commits of the open file and the file as it was in each, with the
  changes of the commit marked in red and green, when git is installed and the folder is in a repository.
  It replaces the document until closed, follows the open file, and has a rendered and a plain view.

## 0.6.0 - 2026-12-02

- Tested on Windows.
- Releases are built with Node.js 26; building from source still needs only Node.js 22.22.2 or newer.

## 0.5.1 - 2026-12-02

- Updated the web dependencies tiptap, jsdom and @iconify/utils.
- Building the web app and running its tests needs Node.js 22.22.2 or newer.

## 0.5.0 - 2026-12-02

- A new file cannot be named like a Windows device (`CON`, `NUL`, `COM1`, and so on).
- Updated dependencies, among them `golang.org/x/image`, whose WebP decoder could use excessive memory on a crafted picture
  in a PDF export.
- `--pick` on Linux without a graphical display now says so and exits with an error, instead of ending silently.
- The third-party notices hold the copyright and license text of every component, as their licenses require.
- Release files of a public repository carry a signed statement of where they were built (GitHub build provenance).
- A PlantUML file included in a diagram can be at most 200 KB.
- Updated the web dependencies marked, sass, vite and vuetify.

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
