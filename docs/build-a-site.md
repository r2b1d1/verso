# Build a site

mdtap turns chosen pages of a folder into a static website with [Hugo](https://gohugo.io), for GitHub Pages or
any web server. You need mdtap and nothing else: it downloads Hugo and the theme itself, after asking.

## In the app

Choose **Static site** in the menu. It opens in place of the file: list the pages, in order and in sections,
then **Build**. Drag a row by its handle to put it before or after another row or into a section, or use its
buttons. The app saves the list, draws the diagrams of those pages, and builds the site.

## The site map

The list is a site map, `site/site.yml` in the folder you open with mdtap, so you can keep it in git, edit it by
hand, and build again without the app. The `site` folder holds everything of this project's site: the map, the
pictures of its diagrams and, by default, the built site in `site/public`.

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

## From the command line

1. **Install mdtap** and write the site map above.
2. **Fetch Hugo** once; optional, since the first build offers to do it too:

   ```bash
   mdtap --install-hugo
   ```

3. **Build the site.** The first build also offers to download the theme, and Dart Sass for Hudocs and Lotus
   Docs; each time it says what, how large and from where, and waits for your **y**:

   ```bash
   mdtap --build ~/notes
   ```

4. **Look at it** with any web server on the output folder:

   ```bash
   python3 -m http.server 8000 --directory ~/notes/site/public
   ```

5. **Publish it.** For GitHub Pages, or any server that serves the site below an address, build with that
   address and publish the output folder. A site built with an address works only at that address, so look at it
   first, as above, or build it twice:

   ```bash
   mdtap --build --base-url https://me.github.io/notes/ ~/notes
   ```

In a script or on a build server there is no terminal to answer in: add `--allow-download` to agree to the
downloads, and `--strict` to fail on warnings.

| Flag | What it does |
|---|---|
| `--theme name` | the theme: `book`, `hextra`, `hudocs` or `lotusdocs`; overrides the site map |
| `--out folder` | where the site goes; overrides `out` |
| `--base-url address` | the address the site is served at; adds a sitemap and canonical links |
| `--strict` | fail on warnings, such as a link to a page that is not in the site map |
| `--browser program` | the Chrome, Chromium or Edge that draws diagrams, or `none` to draw nothing |
| `--allow-download` | download what is needed without asking |
| `--quiet` | leave out the lines that say what mdtap is doing |

## What the build does

- Pages are listed in the menu in that order, titled by their first heading. A section only groups pages; it has
  no page of its own. Sections can hold sections, 7 deep.
- A file may be listed more than once, such as in two sections. Its first listing is its page; each later one
  publishes a copy under the address of its sections, left out of the sitemap. Links to the file go to its page.
- Each page keeps an address from its path, `guide/setup/` for `guide/setup.md`. `index.md`, or `README.md`
  without an `index.md` beside it, is the page of its folder. The home page is at the top of the site.
- Files with `draft: true` in their [frontmatter](frontmatter.md) are left out with a warning, and so is the rest
  of the frontmatter. A link to a page that is not in the site map keeps only its text, with a warning.
- The site goes to the `out` folder, or to `--out folder`. That folder must be new, empty or made by an earlier
  build, which it replaces, and must not be the project itself.
- `base_url`, or `--base-url`, adds a sitemap and canonical links. Without it, links are relative and the site
  works from any folder.
- Only the pictures that pages show or link to are published. Links to other files keep only their text, with a
  warning. Raw HTML is left out, as in the editor, and Hugo shortcodes in a page show as written.

## Diagrams

[Mermaid and PlantUML diagrams](diagrams.md), in code blocks or in diagram files that pages show, are published
as SVG pictures, drawn in the light theme on white. They are kept in `site/diagrams`, named by a checksum of
their code; pictures no page shows any more are removed after a build from the app.

The app draws them in your browser. `mdtap --build` draws those that have no picture yet, or whose code changed,
with an installed Chrome, Chromium or Edge, headless, so a site builds without the app. Without a browser, or
when a diagram cannot be drawn, it shows as its code, with a warning.

Next: [choose a theme](themes.md), and see [Hugo and downloads](downloads.md).
