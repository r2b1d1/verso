# File history

If `git` is installed and the folder is inside a git repository, **File history** in the **⋮** menu shows, in
place of the document:

- the commits that changed the open file (the newest 200), and
- the file as it was in the selected commit, with what that commit changed marked in **red** (removed) and
  **green** (added).

The first entry, **Uncommitted changes**, is the file on disk against the last commit, marked the same way.
It is there only when the file differs, follows the file while the history is open, and for a file git does not
know yet it shows the whole text as added. Changes you have typed but not saved are not part of it.

**View** shows the rendered document; **Plain** shows the source, line by line. In **View**, a changed list is
shown item by item, and in an edited paragraph or item the words that differ are highlighted, underlined where
added and struck through where removed. A rewritten block is marked as a whole. Drag the line between the list
and the text to widen the list.

Other files show their own history while it stays open; the cross closes it.

## Limits

- It is read-only: nothing is restored or changed. To bring an old version back, copy from it.
- Renames are not followed.
- Without `git`, or outside a repository, the entry is not available. When verso starts it prints whether file
  history is on, and why not.
