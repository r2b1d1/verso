# Command line

```bash
verso [flags] [directory ...]
```

Without a directory, verso serves the current one on port 63827, or on the next free port when that one is taken (a
second verso gets 63828, a third 63829, up to 100 ports). It says which one it uses. Open the address it prints, or
add `--open`.

Give several directories, up to 10, to have them in one page: `verso docs specs`. Each is an entry at the top of
the file list, with its own history, marks and comments. A link stays inside its directory, and the static site is
not offered. None may be inside another.

## Serving

| Flag | Meaning |
|---|---|
| `--open` | open the browser (off by default, except for a Windows double click) |
| `--show file` | show this file first, or `file#heading` to scroll to a heading; with several directories the file starts with the entry's name |
| `--pick` | choose the folder in a dialog |
| `--port N` | listen on port N, and on no other: it fails if N is taken (`0` picks any free port). Without it, 63827 or the next free port |
| `--http` | serve plain HTTP instead of HTTPS |
| `--public-url URL` | the address a reverse proxy serves verso at |
| `--remote-images` | load images from the internet (blocked by default) |
| `--quiet` | leave out the lines that say what verso is doing |
| `--version` | print the version |
| `--completion shell` | print the tab-completion script for bash, zsh, fish or PowerShell |

## Other commands

| Command | Meaning |
|---|---|
| `verso --comments [directory ...]` | print the open [comments](editing.md#comments) on the files |
| `verso --build [flags] [directory]` | build the [static site](build-a-site.md) |
| `verso --install-hugo` | download [Hugo](downloads.md), after asking |
| `verso --remove-hugo` | delete the downloaded Hugo and Dart Sass, after asking |
| `verso --remove-theme name` | delete a downloaded theme, or `all`, after asking |

## Links to a file and heading

The sign-in address can name what to show: `…/#code=…&file=plan.md&heading=risks`, which `--show plan.md#risks`
prints. In a page that is already signed in, adding `#file=plan.md&heading=risks` to its address does the same.
A heading's name is its text in lower case, with `-` for spaces and most punctuation left out, as in links between
files.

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

## What verso says

When serving, verso prints how it started (folder, address, file history, where Hugo and themes are kept) and
then a line for each change the app makes and each request that is refused, with the reason: a wrong launch
code, a request from another site, a file that is not found. These lines never hold a launch code, a cookie or
the text of your files. The sign-in address, which holds the launch code, is always printed, even with
`--quiet`.

`verso --build` prints a line for each step: the site map, the theme, Hugo, the diagrams, the build. When it
fails, the error names the step and the reason.

## Windows

- Double-click `verso.exe` and choose a folder; your browser opens. Close the console window to stop verso.
- You can also drag a folder onto `verso.exe`, or run it from a terminal as above.
- The exe is not code-signed, so SmartScreen may ask you to confirm the first start.
