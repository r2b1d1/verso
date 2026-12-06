# Hugo and downloads

mdtap downloads what it needs to build a site, once, and only after asking.

## What is downloaded

| What | Where it is kept |
|---|---|
| Hugo, one fixed version (the standard edition) | `~/.mdtap/hugo/<version>` |
| the theme, one fixed version | `~/.mdtap/themes/<name>/<version>` |
| Dart Sass, for Hudocs and Lotus Docs | `~/.mdtap/dart-sass/<version>` |

(`%USERPROFILE%\.mdtap` on Windows.)

## How it is kept safe

- Everything comes from GitHub, or for two theme files from jsDelivr, at a fixed address.
- Each download must match the size and SHA-256 checksum built into mdtap, or nothing is installed.
- It says what it would download, how large it is and where it goes, and waits for your **y**, or the app's
  **Download and build** button. Without a terminal it refuses, unless you add `--allow-download`.
- Files are readable by you only, and checked again before each build: a changed file is refused.
- mdtap runs Hugo with a time limit, without Hugo's own `HUGO_` settings, and with a configuration that lets it
  run no other program and fetch nothing from the network.

## Fetch ahead of time

```bash
mdtap --install-hugo
```

## See and remove what is downloaded

```bash
ls ~/.mdtap/hugo ~/.mdtap/dart-sass ~/.mdtap/themes
```

To remove it, name it. mdtap shows what it would delete and how much space that frees, and asks first; `--yes`
answers for scripts. It deletes only its own download folders, and never your sites or its key. A later build
downloads what it needs again, after asking.

```bash
mdtap --remove-theme hextra      # one theme; or: all
mdtap --remove-hugo              # Hugo and the Dart Sass that came with it
mdtap --remove-hugo --remove-theme all
```
