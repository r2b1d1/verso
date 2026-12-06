# Hugo and downloads

verso downloads what it needs to build a site, once, and only after asking.

## What is downloaded

| What | Where it is kept |
|---|---|
| Hugo, one fixed version (the standard edition) | `~/.verso/hugo/<version>` |
| the theme, one fixed version | `~/.verso/themes/<name>/<version>` |
| Dart Sass, for Hudocs and Lotus Docs | `~/.verso/dart-sass/<version>` |

(`%USERPROFILE%\.verso` on Windows.)

## How it is kept safe

- Everything comes from GitHub, or for two theme files from jsDelivr, at a fixed address.
- Each download must match the size and SHA-256 checksum built into verso, or nothing is installed.
- It says what it would download, how large it is and where it goes, and waits for your **y**, or the app's
  **Download and build** button. Without a terminal it refuses, unless you add `--allow-download`.
- Files are readable by you only, and checked again before each build: a changed file is refused.
- verso runs Hugo with a time limit, without Hugo's own `HUGO_` settings, and with a configuration that lets it
  run no other program and fetch nothing from the network.

## Fetch ahead of time

```bash
verso --install-hugo
```

## See and remove what is downloaded

```bash
ls ~/.verso/hugo ~/.verso/dart-sass ~/.verso/themes
```

To remove it, name it. verso shows what it would delete and how much space that frees, and asks first; `--yes`
answers for scripts. It deletes only its own download folders, and never your sites or its key. A later build
downloads what it needs again, after asking.

```bash
verso --remove-theme hextra      # one theme; or: all
verso --remove-hugo              # Hugo and the Dart Sass that came with it
verso --remove-hugo --remove-theme all
```
