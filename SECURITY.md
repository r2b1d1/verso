# Security

## Reporting a vulnerability

Please report it privately with
[Report a vulnerability](https://github.com/r2b1d1/verso/security/advisories/new) (the **Security** tab of the
repository). Do not open a public issue.

Include the version (`verso --version`), your operating system, steps to reproduce and what an attacker could
gain. Leave out real sign-in addresses, keys and private files.

## Supported versions

Fixes are made on the latest version only.

## What verso protects

verso can change and delete files, so it assumes that other web pages and other programs may try to reach it.

- **Local only.** It listens on `127.0.0.1`.
- **HTTPS** (TLS 1.2 or newer) by default, with a self-signed certificate kept in `~/.verso`, readable by your
  user only.
- **Sign-in.** Each start creates a random, single-use code. It is exchanged for an HttpOnly, SameSite=Strict
  cookie (marked Secure over HTTPS).
- **Other websites.** Requests with an unexpected `Host` are refused (DNS rebinding), as are cross-site and
  same-site API requests. Changes also need a matching `Origin` and a custom header.
- **Files.** Access is confined to the chosen folders, each one on its own. Only markdown and diagram files can be created, changed
  or deleted. Symlinks, folders whose name starts with a dot, and `node_modules` are ignored; files with a leading dot in
  their name are shown like any other. Relative images, and the `.puml`, `.plantuml`,
  `.iuml` and `.pu` files that diagrams include, are served read-only.
- **Comments** are kept in `~/.verso/comments`, readable by your user only, never in the folder. Their number and
  size are limited, only signed-in pages can add or resolve them, and they are shown as plain text. `--comments`
  only reads them, and leaves out control characters.
- **Links** that name a file or heading open nothing by themselves: the page needs a signed-in session, and the
  file is read with the same checks as any other.
- **Content from files** is treated as untrusted: rendered HTML is sanitized, diagrams are shown as images,
  scripts are restricted by a content security policy, and remote images are blocked.
- **PDF export** reads only pictures inside the chosen folder and never fetches anything. Its requests, page
  count, picture sizes and the shape of documents are limited, and it gives up after 30 seconds.

## Limits

- **The first visitor wins.** Whoever opens an unused sign-in address gets access, including another user of the
  same machine who can see your terminal or process list. Keep it private.
- **No passwords or user accounts.** One session per start, with full access to the folder.
- **Cookies are shared across ports** of `127.0.0.1`, so another web server on your machine could receive the
  session cookie if you visit it.
- **Self-signed certificate.** Your browser cannot verify it for you; compare the printed fingerprint.
- **Reverse proxy.** `--public-url` puts verso on the network. Add authentication on the proxy and use HTTPS
  there. With `--http` or an `http://` public address, traffic is not encrypted by verso.
- **`--remote-images`** lets a document make your browser contact other servers.
- **File history and git marks run `git`.** Only to read: `log`, `cat-file`, `status`, `config` and `rev-parse`,
  started without a shell, with a time limit, a size limit, and commit ids checked to be full hexadecimal names.
  The repository's configuration is kept from making them run a program: hooks, the file system monitor, the pager,
  signature checks and every filter are off, no missing object is fetched, and submodules are not looked into.
  A repository that someone else made can still hold settings you do not expect, and one that is changed while
  verso reads it could add a filter in between; open folders you trust, as with any git tool.
- **Downloading Hugo** (`--install-hugo`) runs a program from the Hugo project. verso asks first, takes one fixed
  version from Hugo's GitHub releases only, refuses an archive whose size or SHA-256 differs from the values built
  into verso, and checks the program again before running it. Trust in it is trust in the Hugo project.
- **Hugo themes** are downloaded the same way: after asking, one fixed version per theme from its GitHub
  repository, refused unless its size and SHA-256 match the values built into verso. Only the folders Hugo reads
  and the licence are kept; links and other special files are skipped. The files are checked again, as a whole,
  before each build. A theme's templates run in Hugo, so trust in them is trust in the theme's authors. A file a
  theme would fetch while building, such as Hextra's FlexSearch or Hudocs's icon list, is pinned and downloaded with the theme instead,
  so that Hugo still fetches nothing. The Hugo modules a theme imports, such as Bootstrap for Lotus Docs, are
  pinned and downloaded with it in the same way.
- **Dart Sass**, which Hudocs and Lotus Docs need, is downloaded the same way as Hugo: after asking, one fixed version from
  its GitHub releases, checked against a built-in size and SHA-256, and checked again before each build. Only
  for such a theme may Hugo run a program, and only `sass`, from that folder, seeing no environment but `PATH`.
- **Removing downloads** (`--remove-hugo`, `--remove-theme`) deletes only Hugo's, Dart Sass's or a theme's folder
  directly inside `~/.verso`, named by verso and not by the command line (a theme name must be one verso knows,
  or `all`), never follows a link, never touches the key or a site, and asks first; without a terminal it
  refuses unless `--yes` is given.
- **Building a site** (`--build`) runs that Hugo on a project verso writes in a temporary folder: the theme,
  verso's link and picture hooks, the pages without their frontmatter, and Hugo shortcodes made literal, so that a page cannot call Hugo's
  functions. Hugo's configuration forbids running other programs (but Dart Sass for a theme that needs it), reading environment variables and fetching from
  the network. Only pages listed in the site map and the pictures they use are published, never a linked SVG.
  The output folder must be new, empty or made by verso (it is replaced on each build), and must not be the
  project or contain it.
- **Drawing diagrams for `--build`** runs an installed Chrome, Chromium or Edge, headless, with a new profile
  removed after, and its sandbox left on. It opens one page of verso's, served on 127.0.0.1 for that build only,
  signed in with a one-time code: that server can only list the diagrams of the saved site map, read what
  PlantUML diagrams include, save their pictures (checked as below) and take the page's report. It cannot read,
  write or delete other files, or build. The page's policy allows connections to that server only, and the
  browser is given a proxy that does not exist and a name resolver that finds nothing, so it cannot reach
  other hosts. It starts only when a diagram has no picture yet, and is stopped after 5 minutes at most.
- **The Static site view** saves the site map and diagram pictures only in the `site` folder of the project,
  refusing links in the way. A picture is kept only for a diagram that the site map's pages show, and only if it
  is a plain SVG drawing: no scripts, event handlers, embedded documents or links other than to the web and
  pictures. Building from the app downloads Hugo or a theme only after you agree in the app, and only one
  build runs at a time.
- **Deleting is permanent.**
- **Saving replaces the file.** Permissions and, where allowed, owner are kept; hard links, access control lists
  and extended attributes are lost. A change made by another program in the instant of replacing can still be
  overwritten.
- Programs running as your own user can already read your files and are outside what verso can protect against.
