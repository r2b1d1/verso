# Command line

```bash
mdtap [flags] [directory]
```

Without a directory, mdtap serves the current one on port 63827. Open the address it prints, or add `--open`.

## Serving

| Flag | Meaning |
|---|---|
| `--open` | open the browser (off by default, except for a Windows double click) |
| `--pick` | choose the folder in a dialog |
| `--port N` | listen on port N instead of 63827 (`0` picks any free port) |
| `--http` | serve plain HTTP instead of HTTPS |
| `--public-url URL` | the address a reverse proxy serves mdtap at |
| `--remote-images` | load images from the internet (blocked by default) |
| `--quiet` | leave out the lines that say what mdtap is doing |
| `--version` | print the version |

## Other commands

| Command | Meaning |
|---|---|
| `mdtap --build [flags] [directory]` | build the [static site](build-a-site.md) |
| `mdtap --install-hugo` | download [Hugo](downloads.md), after asking |
| `mdtap --remove-hugo` | delete the downloaded Hugo and Dart Sass, after asking |
| `mdtap --remove-theme name` | delete a downloaded theme, or `all`, after asking |

## What mdtap says

When serving, mdtap prints how it started (folder, address, file history, where Hugo and themes are kept) and
then a line for each change the app makes and each request that is refused, with the reason: a wrong launch
code, a request from another site, a file that is not found. These lines never hold a launch code, a cookie or
the text of your files. The sign-in address, which holds the launch code, is always printed, even with
`--quiet`.

`mdtap --build` prints a line for each step: the site map, the theme, Hugo, the diagrams, the build. When it
fails, the error names the step and the reason.

## Windows

- Double-click `mdtap.exe` and choose a folder; your browser opens. Close the console window to stop mdtap.
- You can also drag a folder onto `mdtap.exe`, or run it from a terminal as above.
- The exe is not code-signed, so SmartScreen may ask you to confirm the first start.
