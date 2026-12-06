---
title: Frontmatter
tags: [documentation]
---

# Frontmatter

The block between two `---` lines at the very top of a markdown file is its **frontmatter**: metadata such as a
title or tags, which tools like site generators read.

```markdown
---
title: Setup
tags: [guide]
---

# Setup
```

## In mdtap

- In the view it is folded under "Frontmatter".
- The rich editor leaves it alone and saves it back unchanged.
- To change it, switch to **Source**.

(This very page has frontmatter.)

## In a built site and in PDFs

- The frontmatter of a page is not published: a [site](build-a-site.md) shows the page's first heading as its
  title, and a [PDF](pdf-export.md) leaves it out.
- `draft: true` is the exception: a page whose frontmatter says so is left out of the site, with a warning, and
  the app marks it **draft** in the list of pages. Remove that line to publish the page.
