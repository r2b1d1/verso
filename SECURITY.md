# Security

## Reporting a vulnerability

Please report it privately with
[Report a vulnerability](https://github.com/r2b1d1/mdtap/security/advisories/new) (the **Security** tab of the
repository). Do not open a public issue.

Include the version (`mdtap --version`), your operating system, steps to reproduce and what an attacker could
gain. Leave out real sign-in addresses, keys and private files.

## Supported versions

Fixes are made on the latest version only.

## What mdtap protects

mdtap can change and delete files, so it assumes that other web pages and other programs may try to reach it.

- **Local only.** It listens on `127.0.0.1`.
- **HTTPS** (TLS 1.2 or newer) by default, with a self-signed certificate kept in `~/.mdtap`, readable by your
  user only.
- **Sign-in.** Each start creates a random, single-use code. It is exchanged for an HttpOnly, SameSite=Strict
  cookie (marked Secure over HTTPS).
- **Other websites.** Requests with an unexpected `Host` are refused (DNS rebinding), as are cross-site and
  same-site API requests. Changes also need a matching `Origin` and a custom header.
- **Files.** Access is confined to the chosen folder. Only markdown and diagram files can be created, changed
  or deleted. Symlinks, folders whose name starts with a dot, and `node_modules` are ignored; files with a leading dot in
  their name are shown like any other. Relative images, and the `.puml`, `.plantuml`,
  `.iuml` and `.pu` files that diagrams include, are served read-only.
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
- **Reverse proxy.** `--public-url` puts mdtap on the network. Add authentication on the proxy and use HTTPS
  there. With `--http` or an `http://` public address, traffic is not encrypted by mdtap.
- **`--remote-images`** lets a document make your browser contact other servers.
- **File history runs `git`.** Only to read: `log` and `cat-file`, started without a shell, with a time limit, a
  size limit, and commit ids checked to be full hexadecimal names. A repository that someone else made can still
  hold settings you do not expect; open folders you trust, as with any git tool.
- **Deleting is permanent.**
- **Saving replaces the file.** Permissions and, where allowed, owner are kept; hard links, access control lists
  and extended attributes are lost. A change made by another program in the instant of replacing can still be
  overwritten.
- Programs running as your own user can already read your files and are outside what mdtap can protect against.
