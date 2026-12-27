# <img src="web/public/logo.svg" alt="" width="40" height="40" align="top"> verso: a markdown editor for your folder

**Your markdown folder, as an editor in your browser.** Point verso at any directory, edit with a rich editor or
as source, and save straight back to your files. One binary, no account, no cloud, works offline.

AI agents write plans, specs and docs as markdown files. verso is a comfortable place to read, correct and
share what they wrote: diagrams are drawn, your own edits never reformat the rest, and git shows what changed.

![Starting verso in a terminal, browsing files, editing a page, redrawing a diagram as its code changes, resizing and folding the file panel, creating a file, exporting a page as PDF, browsing a file's git history, choosing the pages of a documentation website in sections, switching to the dark theme and following the changes an agent makes to files, in the file list and in red and green, undoing one of those changes, commenting on a heading and reading the comment from the terminal, opening a file at a heading, and two folders in one page](docs/demo.gif)

## Why verso

- **Your files stay files.** Plain markdown on your disk, next to your code, in your git history.
- **Careful with your text.** Nothing is saved until you press save, and what you did not edit is not rewritten.
  A file whose text would not survive the rich editor opens as source, with the reason.
- **No surprises on save.** If a file changed on disk since you opened it, verso asks before overwriting.
- **Diagrams included.** Mermaid and PlantUML draw in your browser. No Java, no server.
- **Live review.** Files that other programs change update in front of you, with what was added and removed
  since you last looked in green and red, and the tab title blinks when you are elsewhere.
- **Comments for your agent.** Comment on a heading; `verso --comments folder` prints the open comments, and
  nothing is written into your files.
- **File history.** See what each git commit changed in the open file, in red and green, and what is not
  committed yet.
- **Documentation websites.** Pick pages, group them in sections, and build a site with search and your
  diagrams, for GitHub Pages or any web server. See [Hugo](#hugo).
- **PDF export.** One click gives a PDF with selectable text and your diagrams, in Latin or Arabic script and
  more, with no extra software.
- **Made for what agents write.** Point it at the folder an AI agent is working in. Mermaid and PlantUML
  diagrams are drawn, text you did not touch is saved exactly as it was, file history shows what each commit
  changed, and a page exports to PDF to share. Nothing leaves your machine.
- **Local and locked down.** Listens on your machine only, over HTTPS, with a single-use sign-in address.

> **Status:** young project, tested on Linux and Windows. Reports are welcome.

The documentation is also a website: <https://r2b1d1.github.io/verso/>.

## Install

With [Go](https://go.dev/dl/) 1.26 or newer, and nothing else:

```bash
go install github.com/r2b1d1/verso@latest
```

The program is put in `$(go env GOPATH)/bin`.

Or download the archive for your system and `SHA256SUMS` from the
[latest release](https://github.com/r2b1d1/verso/releases/latest). To run verso you need only a current web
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
tar -xzf verso-*-linux-amd64.tar.gz
```

```bash
./verso-*-linux-amd64/verso --open ~/notes
```

`SHA256SUMS` only catches a damaged download: it comes from the same place as the archive. To check that
a file was built from this repository by its release workflow, use the [GitHub CLI](https://cli.github.com):

```bash
gh attestation verify verso-*-linux-amd64.tar.gz --repo r2b1d1/verso
```

On Windows, unzip it and double-click `verso.exe`; see [Windows](#windows). There are no macOS builds.

**Optional:** on Linux, the `--pick` folder dialog needs `zenity` or `qarma`.

### Coming from mdtap

verso was called mdtap before its first release, 1.0.0. Run `verso` where you ran `mdtap`; the flags are the same. On its
first run it moves your `~/.mdtap` folder (certificate, downloaded Hugo and themes) to `~/.verso`, and it still
replaces a site folder that an earlier build made. The default port is unchanged.
See also [docs/coming-from-mdtap.md](docs/coming-from-mdtap.md).

## Build from source

You need:

- [Go](https://go.dev/dl/) 1.26 or newer
- [Node.js](https://nodejs.org) 22.22.2 or newer, with npm
- `make` (on Windows, run it from Git Bash or another shell that provides `sh`)

Get the source, then try it on a sample folder:

```bash
git clone https://github.com/r2b1d1/verso.git
```

```bash
cd verso
```

```bash
make demo ARGS=--open
```

The sample is a copy in `bin/demo`, so change anything you like; your edits stay until you run `make clean`.
For your own notes:

```bash
make run DIR="$HOME/notes" ARGS=--open
```

verso listens on port 63827, or on the next free one when another verso or program holds it. To choose the port
yourself, or to let it pick any free one:

```bash
make demo ARGS="--open --port 0"
```

Your browser warns about the certificate on the first visit; see [HTTPS](#https).

### Make targets

```bash
make
```

The result is a single file, `bin/verso`; copy it wherever you like.

| Command | Does |
|---|---|
| `make` | build `bin/verso` |
| `make run DIR=folder` | build and run on a folder |
| `make demo` | build and run on a copy of the sample folder |
| `make windows` | build `bin/verso.exe` for 64-bit Windows (works from Linux too) |
| `make release` | build Linux and Windows binaries, amd64 and arm64, into `dist/` |
| `make package` | build the release archives and checksums in `dist/` (needs `zip`) |
| `make test` | run the linters (go vet, staticcheck, ESLint) and all tests |
| `make lint` | run only the linters |
| `make unit` | run only the tests |
| `make vuln` | look for known vulnerabilities in the Go code and its Go release (needs the network) |
| `make check` | everything a change should pass: `test` and `vuln` |
| `make icon` | regenerate the Windows icon resources (maintainers) |
| `make notices` | regenerate `THIRD_PARTY_NOTICES.md` after a dependency changes (maintainers) |
| `make tag VERSION=v1.2.3` | create a release tag; refuses when `make vuln` finds something (maintainers) |
| `make clean` | remove build output |

Add `V=0` for a quiet build.

## Use

```bash
verso [flags] [directory ...]
```

Without a directory, verso serves the current one on port 63827, or on the next free port when that one is taken (a
second verso gets 63828, a third 63829, up to 100 ports). It says which one it uses. Open the address it prints, or
add `--open`.
Press Ctrl+C to stop.

Give several directories, up to 10, to have them in one page: `verso docs specs`. Each is an entry at the top of
the file list, with its own history, marks and comments. A link stays inside its directory, and the static site is
not offered. None may be inside another.

| Flag | Meaning |
|---|---|
| `--open` | open the browser (off by default, except for a Windows double click) |
| `--show file` | show this file first, or `file#heading` to scroll to a heading; with several directories the file starts with the entry's name |
| `--comments` | print the comments written on the files, and exit; see [Comments](#comments) |
| `--pick` | choose the folder in a dialog |
| `--port N` | listen on port N, and on no other: it fails if N is taken (`0` picks any free port). Without it, 63827 or the next free port |
| `--http` | serve plain HTTP instead of HTTPS |
| `--public-url URL` | the address a reverse proxy serves verso at |
| `--remote-images` | load images from the internet (blocked by default) |
| `--version` | print the version |
| `--completion shell` | print the [tab-completion](#tab-completion) script for bash, zsh, fish or PowerShell |
| `--install-hugo` | download [Hugo](#hugo) for building sites, after asking; `--allow-download` agrees without asking |

### Links to a file and heading

The sign-in address can name what to show: `…/#code=…&file=plan.md&heading=risks`. In a page that is already
signed in, adding `#file=plan.md&heading=risks` to its address does the same. A heading's name is its text in
lower case, with `-` for spaces and most punctuation left out, as in links between files. `--show plan.md#risks`
prints the address with it.

## Tab completion

verso completes its flags, the theme names and folders when you press Tab, so you do not have to remember them.
It offers only the flags that go together: after `--build` it offers the build flags, not `--port`. Load the
script for your shell:

```bash
source <(verso --completion bash)                            # bash: add this line to ~/.bashrc
```

```bash
source <(verso --completion zsh)                             # zsh: add it to ~/.zshrc, after compinit
```

```bash
verso --completion fish > ~/.config/fish/completions/verso.fish   # fish
```

```powershell
verso --completion powershell | Out-String | Invoke-Expression    # PowerShell: add it to $PROFILE
```

The script is made by the program from its own flags, so it matches the version you have installed: load it
again after an upgrade.

## Editing

- Files open in a read-only view. **Edit** switches to the rich editor or to source text; the eye button goes
  back without losing unsaved changes.
- The button in the corner of a code block copies its code, in the view and in the rich editor. A diagram
  shows its code, with that button, in the rich editor.
- verso opens documents up to 5 MB and shows images up to 20 MB; larger files are refused with a message.
- **Save** or Ctrl+S (Cmd+S) writes the file. Nothing is saved automatically.
- If verso restarts while you are editing, the page asks for the new address and keeps your unsaved text. This
  works when it restarts on the same port.
- Saving replaces the file. Its permissions and, where allowed, owner are kept; hard links, access control lists
  and extended attributes are not.
- The file panel can be resized: drag its edge (double-click resets it; with the keyboard, focus the edge and use the
  left and right arrow keys). The round button on the edge, or dragging the edge far enough, folds it into a narrow
  rail; the button opens it again. Width and fold state are remembered. On narrow windows it is an overlay instead.
- The **⋮** menu has, in this order: new file (with any folders in its name), delete the open file
  **permanently** after asking, refresh the list and the open file (this also happens by itself, see
  [changes made by other programs](#changes-made-by-other-programs); unsaved changes are never replaced without
  asking), [file history](#file-history), [export as PDF](#pdf-export) and
  the theme switch.
- Before offering rich editing, verso checks that saving would keep what the file says. HTML, comments,
  footnotes, link definitions and anything else it would rewrite make the file open as **source**.
- A table row with more cells than its header always opens as source, with no way to force the rich editor:
  the extra text would be dropped.
- Saving from the rich editor writes the blocks you did not edit exactly as they were. A block you edit keeps
  its line wraps, but may be restyled: list markers and numbering, table padding, heading and code fence style,
  emphasis characters and spacing. Frontmatter is kept as is.
- Text typed or pasted in the rich editor stays text: where it would read as a list, heading, quote or
  formatting, only the character that causes this is escaped. Pasted plain text keeps its line wraps. Typing a
  shortcut such as `- ` at the start of a line still makes a list, which you can undo.

## Changes made by other programs

verso follows the folder while a browser has it open, so what an editor or an AI agent writes shows up without
**Refresh**:

- The open file updates at once. A card shows the file with what changed since you last looked, added text in
  green and removed text in red, in place of the plain document, and scrolls to the first change. **Mark as seen**
  clears it. Your own saves count as seen. A change committed while you were away is still shown, against the
  version you last saw, which verso reads from git.
- **Undo this change**, below each change in that card, puts that one back as you last saw it and leaves the rest
  of the file as it is, its bytes included. It is not offered while you have unsaved changes.
- With unsaved changes, the newer file is kept aside: the card offers **Load it, discard mine** or **Keep mine**,
  and saving still asks. Your text is never replaced without asking.
- In the file list, a file or folder that was just changed shows a dot and a pulsing icon for a few seconds
  (only the dot with reduced motion set). A letter at the end of a row (**M** modified, **A** added, **?** not in
  git yet, **U** in conflict) stays until you mark the file as seen, also after a commit. verso runs none of
  git's filters for these letters, so a file kept by Git LFS can show **M** although nothing in it changed.
- The tab title blinks, naming the file, when something changes while you are in another tab.

The browser is told only the names of the files that changed and then asks for them as usual, after the same
sign-in. verso watches the folder only while a page is open and uses the system's file notifications, or checks
every two seconds where it cannot. Earlier versions are read from git and verso stores no copy of your
documents; it remembers only file names and version hashes, in `~/.verso`. Details:
[docs/live-changes.md](docs/live-changes.md).

## File history

If `git` is installed and the folder is inside a git repository, **File history** in the menu shows, in place of
the document, the commits that changed the open file (the newest 200) and the file as it was in the selected
one, with what that commit changed marked in red (removed) and green (added). **View** shows the rendered
document, with a changed list shown item by item and the words that differ highlighted; **Plain** shows the
source, line by line. Drag the line between the list and the text to widen the
list. In the list, **Uncommitted changes** comes first when the file on disk differs from the last commit.
Other files show their own history while it stays open; the cross closes it. It is read-only: nothing is
restored or changed. Renames are not followed.

## Comments

The button beside a heading, or **Add comment** in the menu, keeps a remark on that place, and shows the ones already there. It is not written into
the file or its repository: it is kept in `~/.verso`, on the machine verso runs on, and listed above the document
until you press **Resolve**. **All comments** in the menu lists those of every file, and opens the one you choose. To hand the comments to an agent, or read them yourself:

```bash
verso --comments path/to/folder
```

It prints each open comment with its file and heading, changes nothing, and needs no running verso. Comments are
remembered per folder path, so they stay behind when a folder is moved.

## PDF export

Choose **Export as PDF** in the **⋮** menu. verso writes the file and your browser downloads it. Text is real,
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
`!includesub` and the like (verso does not list or edit `.iuml` and `.pu` files). A name is relative to the file it is written in, or to the top of the folder when it
starts with `/`. Included files are read as saved on disk. Files outside the folder, web addresses and
PlantUML's standard library (`!include <...>`) are not available. Mermaid has no way to include files.

Of PlantUML's themes, those under the MIT or Apache 2.0 license ship with verso
([list](THIRD_PARTY_NOTICES.md#plantuml-themes)). Others, among them `plain`, are not available.

## Hugo

verso can turn chosen pages of the folder into a static website with [Hugo](https://gohugo.io), for GitHub
Pages or any web server. In the app, choose **Static site** in the menu, which opens in place of the file:
list the pages, in order and in sections, then **Build**. Drag a row by its handle to put it before or after
another row or into a section, or use its buttons. The app saves the list, draws the diagrams of those pages,
and builds the site.

The list is a site map, `site/site.yml` in the folder you open with verso, so you can keep it in git, edit it
by hand, and build again without the app. That `site` folder holds everything of this project's site: the site
map, the pictures of its diagrams and, by default, the built site in `site/public`. What every project can
reuse, Hugo and its themes, is kept in `.verso` in your home directory.

### Build a site from the command line

You need verso and nothing else: it downloads Hugo and the theme itself, after asking. To draw diagrams without
the app, an installed Chrome, Chromium or Edge helps; without one, diagrams show as their code.

1. **Install verso**, as in [Install](#install).
2. **Write the site map**, `site/site.yml` in the folder with your markdown files. The app's **Static site**
   view writes the same file.

   ```yaml
   title: My notes                          # optional, default the folder name
   out: site/public                         # optional, a folder of the project, default site/public
   theme: book                              # optional: book (default), hextra, hudocs or lotusdocs
   pages:
     - README.md                            # the first page is the home page
     - guide/setup.md
     - section: Reference                   # a named group in the menu
       pages:
         - reference/commands.md
         - reference/settings.md
   ```

3. **Fetch Hugo** once. This step is optional: the first build offers to do it too.

   ```bash
   verso --install-hugo
   ```

4. **Build the site**. The first build also offers to download the theme, and Dart Sass for Hudocs and Lotus
   Docs; each time it says what, how large and from where, and waits for your **y**.

   ```bash
   verso --build ~/notes
   ```

5. **Look at it** with any web server on the output folder:

   ```bash
   python3 -m http.server 8000 --directory ~/notes/site/public
   ```

   Then open `http://127.0.0.1:8000/`. Without a `base_url`, the links are relative, so the folder also works
   from any other place on a server.
6. **Publish it**. For GitHub Pages, or any server that serves the site below an address, build with that
   address and publish the output folder. A site built with an address works only at that address, so look at
   it first, as above, or build it twice:

   ```bash
   verso --build --base-url https://me.github.io/notes/ ~/notes
   ```

In a script or on a build server, there is no terminal to answer in, so add `--allow-download` to agree to the
downloads, and `--strict` to fail on warnings:

```bash
verso --build --allow-download --strict --base-url https://me.github.io/notes/ ~/notes
```

| Flag | What it does |
|---|---|
| `--theme name` | the theme, one of `book`, `hextra`, `hudocs`, `lotusdocs`; overrides `theme` in the site map |
| `--out folder` | where the site goes; overrides `out` |
| `--base-url address` | the address the site is served at; overrides `base_url`, and adds a sitemap and canonical links |
| `--strict` | fail on warnings, such as a link to a page that is not in the site map |
| `--browser program` | the Chrome, Chromium or Edge that draws diagrams, or `none` to draw nothing |
| `--allow-download` | download what is needed without asking |
| `--quiet` | leave out the lines that say what verso is doing; warnings, errors and questions stay |

### What verso says

`verso --build` prints a line for each step: the site map, the theme, Hugo, the diagrams, the build. When the
app is served, verso prints how it started (folder, address, file history, where Hugo and themes are kept) and
a line for each change the app makes and each request that is refused, with the reason: a wrong launch code, a
request from another site, a file that is not found. These lines never hold a launch code, a cookie or the text of your files. The sign-in address, which holds
the launch code, is always printed, even with `--quiet`.
`--quiet` leaves all of this out, with the questions, warnings and errors.

### What the build does

- Pages are listed in the menu in that order, titled by their first heading. A section only groups pages; it
  has no page of its own. Sections can hold sections, 7 deep.
- A file may be listed more than once, such as in two sections. Its first listing is its page; each later one
  publishes a copy under the address of its sections, such as `reference/guide/setup/`, left out of the sitemap.
  Links to the file go to its page.
- Each page keeps an address from its path, `guide/setup/` for `guide/setup.md`; `index.md`, or `README.md`
  without an `index.md` beside it, is the page of its folder. The home page is at the top of the site.
- Files with `draft: true` in their frontmatter are left out with a warning, and so is the rest of the
  frontmatter. The app marks them **draft** in the list of pages; remove that line to publish one. A link to a page that is not in the site map keeps only its text, with a warning.
- The site goes to the `out` folder of the project, or to `--out folder`. That folder must be new, empty or made
  by an earlier build, which it replaces, and must not be the project itself.
- `base_url`, or `--base-url`, adds a sitemap and canonical links. Without it, links are relative and the site
  works from any folder.
- `--strict` fails the build when there are warnings, such as a broken link.
- Only the pictures that pages show or link to are published. Links to other files keep only their text, with a
  warning. Raw HTML is left out, as in the editor, and Hugo shortcodes in a page show as written.
- Mermaid and PlantUML diagrams, in code blocks or in diagram files that pages show, are published as SVG
  pictures, drawn in the light theme on white. They are kept in `site/diagrams`, named by a checksum of their
  code, and pictures no page shows any more are removed after a build from the app. The app draws them in your
  browser. `verso --build` draws those that have no picture yet, or whose code changed, with an installed
  Chrome, Chromium or Edge, headless, so a site builds without the app; `--browser` chooses the program, and
  `--browser none` draws nothing. Without a browser, or when a diagram cannot be drawn, it shows as its code,
  with a warning. The server only keeps plain SVG drawings, without scripts, event handlers or links to anything
  but the web and pictures.
- The site uses a Hugo theme: [Book](https://github.com/alex-shpak/hugo-book) (the default),
  [Hextra](https://github.com/imfing/hextra), [Hudocs](https://github.com/zkreations/hudocs) or
  [Lotus Docs](https://github.com/colinwilson/lotusdocs). Choose it in the app, with `theme` in the site
  map, or with `--theme`. verso sets the theme up for the site map's menu and search; it only adds its own
  handling of links and pictures.
- Hextra shows each page's title above it, so a heading that opens the page is left out. Its sections stay open
  in the side menu, since they have no page of their own, and it shows the site's title without a logo. Its
  search engine, [FlexSearch](https://github.com/nextapps-de/flexsearch), which Hextra would fetch from a CDN on
  every build, is downloaded once with the theme, pinned like it, from jsDelivr.
- Hudocs also shows each page's title above it, and puts the pages in its documentation menu. Its icon list,
  which it would fetch from unpkg on every build, is downloaded once with the theme, pinned like it, from
  jsDelivr, and its styles are built with Dart Sass, downloaded the same way as for Lotus Docs. verso adapts a
  few of its files in each build: so that its menu, links and search work from any folder, so that a section's
  name opens and closes it, and to leave out the build's date and Sass's deprecation notices. It offers no
  link that sends a page's address to an AI service.
- Code blocks have a copy button. Hextra and Hudocs have their own; for Book and Lotus Docs, which have none, verso adds one.
- Lotus Docs also shows each page's title above it. Its styles are written in Sass and built with Bootstrap, so
  it comes with the Bootstrap modules it imports, and the first build also asks before downloading
  [Dart Sass](https://github.com/sass/dart-sass) into `.verso/dart-sass/<version>`. verso adapts a few of its
  files in each build: for the current Hugo, to show a page's own text above the list of its section, to leave
  out the meta tags naming the theme's author and the CSS source map, and to quiet Sass's deprecation notices.

### Downloads and removal

The first build asks before downloading Hugo, and before downloading the theme; the app shows what it would
download and waits for **Download and build**. Each is one fixed version, from
GitHub, checked against a size and SHA-256 built into verso, and kept in `.verso` in your home directory
(`hugo/<version>`, `dart-sass/<version>` and `themes/<name>/<version>`). Each is checked again before each
build: a changed file is refused. To see what is downloaded:

```bash
ls ~/.verso/hugo ~/.verso/dart-sass ~/.verso/themes
```

To remove it, name it. verso shows what it would delete and how much space that frees, and asks first; `--yes`
answers for scripts. It deletes only its own download folders, and never your sites or its key. A later build
downloads what it needs again, after asking.

```bash
verso --remove-theme hextra
```

```bash
verso --remove-theme all
```

```bash
verso --remove-hugo
```

`--remove-hugo` removes Hugo and the Dart Sass that came with it. The two can be given together, to remove
everything: `verso --remove-hugo --remove-theme all`.

- verso uses one fixed Hugo version (the standard edition) and only downloads it from Hugo's GitHub releases.
- It says what it would download, how large it is and where it goes, and waits for your **y**, or the app's
  button. Without a terminal it refuses, unless you add `--allow-download`.
- The archive must match the size and SHA-256 checksum built into verso, or nothing is installed.
- Hugo is kept in `.verso/hugo/<version>` in your home directory, readable by you only, and is checked again
  before each use: a changed file is refused.
- verso runs Hugo with a time limit, without Hugo's own `HUGO_` settings, and with a configuration that lets it
  run no other program and fetch nothing from the network.

## HTTPS

verso serves HTTPS with a certificate it signs itself, so your browser warns on the first visit. Compare the
SHA-256 fingerprint verso prints with the one in the browser's certificate details, then accept it.

The key and certificate are kept in `.verso/tls.pem` in your home directory (`%USERPROFILE%\.verso` on
Windows). verso renews the certificate when it starts and finds it close to expiry (within 30 days), so a
long-running instance should be restarted now and then. Never share that file.

### Behind a reverse proxy

Run the proxy on the same machine and tell verso the address people use:

```bash
verso --http --public-url https://notes.example.com ~/notes
```

The proxy must pass the `Host` header on, and verso needs a host name of its own (not a sub-path). For nginx:

```nginx
location / {
    proxy_pass http://127.0.0.1:63827;
    proxy_set_header Host $http_host;
    client_max_body_size 64m;   # a PDF export of a long document with diagrams can reach 54 MB
}
```

> **Warning:** this puts a tool that changes your files on the network. Use HTTPS on the proxy and the proxy's
> own authentication. verso has no passwords.

## Windows

- Double-click `verso.exe` and choose a folder; your browser opens. Close the console window to stop verso.
- You can also drag a folder onto `verso.exe`, or run it from a terminal as above.
- The exe is not code-signed, so SmartScreen may ask you to confirm the first start.

## Security

The address verso prints contains a single-use code that signs in one browser. Only markdown and diagram files
inside the chosen folder can be changed. See [SECURITY.md](SECURITY.md) for details and for reporting a problem.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](https://github.com/r2b1d1/verso/blob/main/LICENSE). The components verso contains are under their own licenses, listed with their texts in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

verso is an independent project. It is not affiliated with or endorsed by Mermaid, PlantUML or any other
project it contains or names; their names belong to their owners.
