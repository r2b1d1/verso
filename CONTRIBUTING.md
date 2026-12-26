# Contributing to verso

Bug reports, ideas and patches are welcome. For security problems, follow [SECURITY.md](SECURITY.md) instead of
opening a public issue.

## Reporting a bug

Please include:

- what you did, what you expected and what happened
- your operating system and browser
- the output of `verso --version`
- a small markdown or diagram file that shows the problem, if one is involved (remove anything private)

Never paste the sign-in address (`#code=…`) or your `tls.pem`.

## Set up

Install the build requirements listed in the [README](README.md#build-from-source), then:

```bash
make test
```

```bash
make demo ARGS=--open
```

`make demo` serves a copy of `demo/` from `bin/demo`; delete that folder to get a fresh copy.

## Where things are

| Path | Contents |
|---|---|
| `main.go`, `browser.go` | command line, startup and shutdown |
| `internal/workspace/` | all file access: listing, reading, saving, creating, deleting |
| `internal/server/` | HTTP API, sign-in and security checks |
| `internal/certificate/` | the self-signed certificate |
| `internal/picker/` | folder and error dialogs |
| `internal/pdf/` | PDF export: layout, Arabic shaping and text order, fonts |
| `web/src/` | the Vue app; `editor/` holds the markdown and diagram logic |
| `web/src/@core`, `web/src/@layouts` | layout and styles adapted from a template (see their `LICENSE`) |
| `web/plantuml-themes.js` | which PlantUML themes ship, by their license |
| `web/test/` | web tests |
| `web/build-notices.mjs`, `web/notices/` | the generator of the third-party notices and the license texts it cannot find in packages |
| `tools/winicon/`, `rsrc_windows_*.syso` | the Windows icon and the tool that draws it from the logo |
| `demo/` | the sample folder |

## Guidelines

- **Never damage a user's file.** Unedited files are not rewritten, and anything the rich editor would write
  differently, beyond the style changes listed in the README, must open as source. An edit changes only what
  was typed or pasted. Add a case to `web/test/editor.test.js` or `web/test/safety.test.js` for every kind of
  text you fix, and try typing and pasting changes in a real browser: the tests cannot do that.
- **Stay offline.** The app must not load anything from the network on its own.
- **Be careful with security.** For changes to file access, sign-in, headers or rendering, add tests for what
  must be refused, not only for what must work.
- **Keep it small.** Prefer the standard library and existing dependencies. Pin the versions of new web packages.
- After changing `web/public/logo.svg`, run `make icon` and commit the `.syso` files it writes.
- **Icon-only buttons** use `IconButton`, which gives them a tooltip and an accessible name.
- Add or update tests with every change, and update the README or the demo when behaviour changes.
- Note changes that users will notice under "Unreleased" in [CHANGELOG.md](CHANGELOG.md).
- When you add, update or remove something that ships in the binary, run `make notices` and commit
  [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). A component without a license file needs its text in
  `web/notices/` and an entry in `web/build-notices.mjs`.

## Dependency updates

Dependencies are raised for a security fix or a new major version, not for every patch or minor release.
[Dependabot](https://github.com/r2b1d1/verso/blob/main/.github/dependabot.yml) is set up that way. Its pull requests do not regenerate the third-party
notices: run `make notices` on the branch and commit the result when that CI step fails.

## Sending a change

1. Keep each pull request to one subject and explain why it is needed.
2. Run `make check V=0` (linters, tests and the vulnerability check) and `make build V=0`.
3. Format Go code with `gofmt`.
4. Sign off your commits (`git commit -s`) to certify the
   [Developer Certificate of Origin](https://developercertificate.org/). CI checks it on pull requests.

## Website

The documentation website is built from `site/site.yml` with verso itself, and the "Website" workflow publishes
it on GitHub Pages when `main` changes. In the repository settings, choose "GitHub Actions" as the source of
Pages once. The build is strict, so a broken link or a diagram without a picture in `site/diagrams` fails it;
to check before you push:

```bash
./bin/verso --build --strict --browser none --base-url https://r2b1d1.github.io/verso/
```

## Releases

Maintainers publish a release by pushing a version tag, such as `v1.2.3` (or `v1.2.3-rc.1` for a pre-release):

First move the entries under "Unreleased" in [CHANGELOG.md](CHANGELOG.md) to the new version. The release notes on GitHub are
that section of the changelog, so the workflow stops when the version has none.

```bash
make tag VERSION=v1.2.3 SIGN=1
```

```bash
git push origin v1.2.3
```

Always create tags this way: `go install` needs the built web app, which `make tag` adds in a commit that only
the tag points to, so no build output enters a branch. Leave out `SIGN=1` if you have no signing key (the files of a public release are attested by the
workflow either way). The release workflow refuses a tag whose web app differs from a build of its sources.

The release workflow runs the tests on Linux, builds the binaries and publishes them with
`SHA256SUMS`, one archive per platform, and attests where the files come from (public repositories only).

Release tags sit on commits of their own, off `main`, and each holds a copy of the built web app (a few MB), so
the repository grows with every release. For that reason `git describe`, and with it `verso --version` of a
build from `main`, names an old tag such as `v1.0.0-21-g1234abc`; releases print their exact version.
The Go and Node.js versions of CI and releases are set in the two workflows; raise them when they stop being supported.
The oldest versions the README promises (Go and Node.js) are tested once a week by the "Minimum versions" workflow.

By contributing, you agree that your contribution is released under the [MIT License](https://github.com/r2b1d1/verso/blob/main/LICENSE).
