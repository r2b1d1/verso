# Accessibility

verso should be usable with a keyboard, with a screen reader and without relying on colour. It aims for
[WCAG 2.2](https://www.w3.org/TR/WCAG22/) level AA. It does not claim to conform yet: the app has been checked
with an automated tool (axe-core) and some keyboard and narrow-screen checks, but it has had no formal audit and
has not been verified with a screen reader.

## Where it runs

verso is used in a current web browser, on Linux and Windows. The browser's own zoom, text settings and
assistive technology apply.

## What is in place

In the app:

- Icon-only buttons have an accessible name and a tooltip. Dialogs and task checkboxes have names.
- Each screen has a heading, and the commit list is a list box.
- The file list, the formatting toolbar and the editor are labelled for assistive technology.
- The handles that resize the file list and the commit list can be focused and moved with the keyboard.
- `Ctrl+S` saves.
- In the line-by-line view of changes, added and removed lines are marked with `+` and `-` and announced as
  "Added" and "Removed", not only coloured.
- In the rendered view of changes, added and removed blocks carry a `+` or `-` sign and are announced as such.
- Marks in the file list are letters with a text description, not only colours.
- Links in documents are underlined, and the area to click for a task box in the editor is 24 pixels.
- The tab title stops blinking after five seconds.
- The animation of the file list is turned off when the system asks for reduced motion.

In exported PDFs:

- They are tagged: headings, lists, tables with column headers, links, quotes, code and pictures, in reading
  order. Decoration and repeated table headers are not read.
- Pictures carry their text from the document. The language is English unless the frontmatter names another,
  such as `lang: fr`.

On the documentation website (with the theme this project uses):

- The page language is set, and there is a link to skip to the content.
- Light and dark themes.

## Known limitations

- Exported PDFs do not claim PDF/UA. Samples checked with veraPDF 1.30.4 passed its PDF/UA-1 machine checks,
  apart from that missing declaration. No screen reader has been tried, and no person has judged the reading
  order or descriptions.
- In exported PDFs, a document in another language that does not name it is marked as English, and may be
  mispronounced. How right-to-left text is read depends on the reader. A diagram is described by its code.
- Diagrams are drawn as pictures, without a text description that verso adds for you. Keep the important
  information in the text around them as well.
- The reason a button is disabled is shown in its tooltip only, which the keyboard and screen readers do not reach.
- Keyboard-only use has not been checked in every screen.

## Reporting a barrier

[Open an issue](https://github.com/r2b1d1/verso/issues) and say what you were trying to do, what stopped you,
and your operating system, browser and assistive technology. Barriers are treated as bugs. Patches are
welcome: see [CONTRIBUTING.md](CONTRIBUTING.md).
