# PDF export

Choose **Export as PDF** in the **⋮** menu. verso writes the file and your browser downloads it. The text is
real, selectable text.

## What you get

- The open document, with its unsaved changes, on A4 pages, in light colors.
- Diagrams and SVG pictures drawn by the browser and placed as sharp pictures, so their text cannot be selected.
  A diagram that cannot be drawn appears as its code.
- Latin, Greek, Cyrillic and Arabic text. Other characters, such as Chinese or most emoji, show as a replacement
  mark, and the app tells you.
- Web links, links to headings and a heading outline. Links to other files become plain text.
- Tags for screen readers: headings, lists, tables, links and code, in reading order, with a description of each
  picture. The text is marked as English: for another language, add it to the frontmatter, such as `lang: fr`.

## What is left out

- Frontmatter.
- Raw HTML keeps only its words, code is not colored, and pictures from the internet are not fetched.

## When it is refused

Some documents are refused with a message: more than 1,000 pages, tables over 60 columns or 20,000 cells, very
deep nesting, huge unbroken blocks of text, or an export that takes over 30 seconds.
