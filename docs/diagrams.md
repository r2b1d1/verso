# Diagrams

verso draws [Mermaid](https://mermaid.js.org) and [PlantUML](https://plantuml.com) diagrams in your browser,
with no Java and no server.

## In a page

Write a fenced block marked `mermaid` or `plantuml`:

````markdown
```mermaid
flowchart LR
  A --> B
```
````

which draws:

```mermaid
flowchart LR
  A[Write the code] --> B[See the drawing] --> C[Save the page]
```

## In their own files

A diagram can live in its own file: `.mmd` or `.mermaid` for Mermaid, `.puml` or `.plantuml` for PlantUML. Show
it inside a page with the image syntax; a normal link opens the file for editing:

```markdown
![Flow](diagrams/flow.mmd)
[Edit the flow](diagrams/flow.mmd)
```

A diagram is edited as code, with a live preview beside it.

## PlantUML includes

A PlantUML diagram can include `.puml`, `.plantuml`, `.iuml` and `.pu` files of the folder, with `!include`,
`!includesub` and the like. A name is relative to the file it is written in, or to the top of the folder when
it starts with `/`. Included files are read as saved on disk.

Files outside the folder, web addresses and PlantUML's standard library (`!include <...>`) are not available.
Mermaid has no way to include files.

## PlantUML themes

Of PlantUML's themes, those under the MIT or Apache 2.0 license ship with verso; see the
[list](../THIRD_PARTY_NOTICES.md#plantuml-themes). Others, among them `plain`, are not available.

## In exports and sites

[PDF export](pdf-export.md) and [static sites](build-a-site.md) draw the diagrams of your pages too. In a site
they are published as pictures, drawn in the light theme on white. If a diagram cannot be drawn, it shows as its
code.
