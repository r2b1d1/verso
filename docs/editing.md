# Editing

## Read, then edit

A file opens in a read-only view. **Edit** switches to the **rich** editor, which shows formatting as you type,
or to **source**, the markdown text itself. The eye button goes back to the view without losing unsaved
changes.

**Save**, or Ctrl+S (Cmd+S on a Mac), writes the file. Nothing is saved automatically, and a file changed on
disk since you opened it is not overwritten without asking.

## What is kept as it was

verso is careful with your text:

- Blocks you did not edit are written back exactly as they were.
- A block you edit keeps its line wraps, but may be restyled: list markers and numbering, table padding,
  heading and code fence style, emphasis characters.
- [Frontmatter](frontmatter.md) is kept as is.
- Text you type or paste stays text: where it would read as a list, heading or formatting, only the character
  that causes this is escaped.

## Files that open as source

Before offering the rich editor, verso checks that saving would keep what the file says. HTML, comments,
footnotes, link definitions and anything else the rich editor would rewrite make the file open as **source**,
with the reason shown. A table row with more cells than its header also opens as source, since the extra text
would be dropped.

## Files and folders

- **New file** in the **⋮** menu creates a file, with any folders in its name.
- **Delete** removes the open file **permanently**, after asking.
- **Refresh** reloads the list and the open file when it changed on disk. This also happens by itself, see
  [changes made by other programs](live-changes.md); unsaved changes are never replaced without asking.
- Documents up to 5 MB open, and images up to 20 MB are shown; larger files are refused with a message.
- Saving replaces the file. Its permissions and, where allowed, owner are kept; hard links, access control
  lists and extended attributes are not.

## Comments

The button beside a heading, or **Add comment** in the **⋮** menu, keeps a remark on that place, and shows the ones already there. It is not written
into the file or its repository: it is kept in `~/.verso`, on the machine verso runs on, and listed above the
document until you press **Resolve**. **All comments** in the menu lists those of every file, and opens the one you
choose. To hand the comments to an AI agent, or read them yourself:

```bash
verso --comments path/to/folder
```

It prints each open comment with its file and heading, changes nothing, and needs no running verso. Comments are
remembered per folder path, so they stay behind when a folder is moved.

## Code blocks

The button in the corner of a code block copies its code, in the view and in the rich editor. A diagram shows
its code, with that button, in the rich editor.

## If verso restarts

If verso restarts while you are editing, the page asks for the new address and keeps your unsaved text. This
works when it restarts on the same port.
