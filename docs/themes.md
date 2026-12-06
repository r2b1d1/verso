# Themes

A site uses one Hugo theme. Choose it in the app, with `theme` in the site map, or with `--theme`. mdtap sets the
theme up for the site map's menu and search; it only adds its own handling of links and pictures.

| Theme | Notes |
|---|---|
| [Book](https://github.com/alex-shpak/hugo-book) | the default; a simple book-like layout |
| [Hextra](https://github.com/imfing/hextra) | modern, light and dark; its code blocks keep the theme's own look |
| [Hudocs](https://github.com/zkreations/hudocs) | a documentation layout with a section menu and search |
| [Lotus Docs](https://github.com/colinwilson/lotusdocs) | a documentation layout, styled with Bootstrap |

Every site has a copy button on its code blocks and a footer saying it was built by mdtap, which links to this
project.

## Differences worth knowing

- **Hextra** shows each page's title above it, so a heading that opens the page is left out. Its sections stay
  open in the side menu, since they have no page of their own. Its search engine,
  [FlexSearch](https://github.com/nextapps-de/flexsearch), which Hextra would fetch from a CDN on every build,
  is downloaded once with the theme, pinned like it.
- **Hudocs** also shows each page's title above it. Its icon list, which it would fetch from unpkg on every
  build, is downloaded once with the theme, pinned like it, and its styles are built with Dart Sass. mdtap
  adapts a few of its files in each build so that its menu, links and search work from any folder, and so that a
  section's name opens and closes it. It offers no link that sends a page's address to an AI service.
- **Lotus Docs** also shows each page's title above it. Its styles are written in Sass and built with Bootstrap,
  so it comes with the Bootstrap modules it imports, and the first build asks before downloading Dart Sass.
- **Book** and **Lotus Docs** have no copy button of their own, so mdtap adds one.

All themes are downloaded at a fixed version and checked against a size and SHA-256 built into mdtap; see
[Hugo and downloads](downloads.md).
