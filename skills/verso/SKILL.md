---
name: verso
description: Open a folder of markdown files in verso so the user can read, correct and review in the browser what you wrote. Use when the user asks to review or read plans, specs or docs in verso or in the browser, or after writing several markdown files that they need to check.
---

# Review markdown in verso

[verso](https://github.com/r2b1d1/verso) serves one folder as a markdown editor in the browser. It runs on this
machine only, needs no account, and shows what changes on disk in green and red.

## 1. Get verso

```bash
verso --version
```

If it is missing, or the user asks for the latest version, tell them what you are about to install and wait for
their yes. There are builds for Linux and Windows, not for macOS.

With Go 1.26 or newer:

```bash
go install github.com/r2b1d1/verso@latest
```

The program is put in `$(go env GOPATH)/bin`, which may not be on `PATH`.

Without Go, on Linux (use `linux-arm64` on ARM), in a new empty folder:

```bash
tag=$(curl -fsSL -o /dev/null -w '%{url_effective}' https://github.com/r2b1d1/verso/releases/latest)
tag=${tag##*/}
base=https://github.com/r2b1d1/verso/releases/download/$tag
curl -fsSLO "$base/verso-$tag-linux-amd64.tar.gz" -O "$base/SHA256SUMS"
sha256sum -c SHA256SUMS --ignore-missing && tar -xzf "verso-$tag-linux-amd64.tar.gz"
```

The program is `verso-$tag-linux-amd64/verso`. Stop if the checksum fails. On Windows, the archives are on the
[latest release](https://github.com/r2b1d1/verso/releases/latest) page.

## 2. Start it

Serve the narrowest folder that holds the files to review, never a home folder. Run it in the background:

```bash
verso --open --quiet path/to/folder
```

It prints one address, such as `https://127.0.0.1:63827/#code=…`, and `--open` opens it in the browser.

- The address signs in **once**. Give it to the user as printed. Do not open or request it yourself, and do not
  write it to a file, a commit or a message to anyone else. If it was already used, restart verso.
- The browser warns about the self-signed certificate on the first visit. That is expected.
- Keep the default of HTTPS on this machine only. Do not add `--http`, `--public-url` or `--remote-images`
  unless the user asks.
- On a remote machine, the user can forward the same port, then open the address on their own computer:
  `ssh -L 63827:127.0.0.1:63827 host`.

## 3. Review together

Tell the user which files to look at.

- Edit the files in place as usual. The open page follows them and shows what changed since the user last
  looked.
- The user may edit and save in verso. Read a file again before you change it, so their edits are kept.

verso lists markdown and diagram files (Mermaid, PlantUML) of up to 5 MiB. It leaves out `node_modules` and
folders whose name starts with a dot; to review files in one of those, serve that folder itself.

## 4. Stop

When the user is done, stop the verso you started, and no other.
