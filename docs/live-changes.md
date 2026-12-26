# Changes made by other programs

verso follows the folder while a browser has it open. When another program, such as an editor or an AI agent,
writes to a file, you see it without pressing anything, and you can review what it did.

![A file changed by another program, shown in red and green with one change undone, and the letters in the file list](live-changes.gif)

## The file you have open

The file updates at once, and a card says **Changed on disk since you last looked**, with how many lines were
added and removed. The card shows the whole file with what was added in **green** and what was removed in **red**,
in place of the plain document, so the text is not on the page twice. The page scrolls to the first change when
you open the file and when you come back to the tab; the buttons of the card stay in view while you read.

- **Undo this change**, below each change, puts that one back as you last saw it and leaves the rest of the file
  as it is. It is not offered while you have unsaved changes.
- **Mark as seen** clears the card.
- **Hide changes** brings the plain document back. A new change, or another file, shows the changes again.
- While you are editing, the card is folded to one line. Diagram files list the changed lines next to the
  drawing, and a file of more than 20,000 lines is only reloaded, not compared.

Several changes in a row add up against the same text, so you can read what an agent did over a few minutes in one
place.

As in [file history](file-history.md), a changed list is shown item by item, with the words that differ
highlighted in an edited paragraph or item.

### What it is compared with

The text you last saw: the one you opened, the one you marked as seen, or the one you saved yourself. verso
remembers it for every file you have opened, so this also works for what happened while you were away:

- A file that changed while you were not looking, even if the change was **committed** meanwhile, is compared
  with the version you last saw, taken from the file's git history (the 30 newest commits are searched). Its
  card says **Changed on disk since you last looked**.
- If that version was never committed, or you never opened the file, it is compared with the **last commit**, and
  the card says **Changed since the last commit**. A file equal to the last commit, or one git does not know,
  shows nothing.
- Without git there is no earlier text: the card compares with the text you had when you opened the file, and
  only while the page is open.

### When you have unsaved changes

verso never replaces what you typed. The newer file is kept aside and the card offers:

- **Load it, discard mine** takes the file on disk.
- **Keep mine** keeps your text. Saving then asks what to do about the newer file, as it always has.

## The file list

- A file or folder that was just changed shows a dot and a pulsing icon for a few seconds. Folded folders show
  it too, so you can tell where something is happening. With reduced motion set in your system, only the dot
  shows. The file you have open is not marked: it updates in front of you.
- A letter at the end of a row says that a file has changes you have not marked as seen: **M** modified, **A**
  added, **?** not in git yet, **U** in conflict. It stays after a commit and goes when you press **Mark as
  seen** on the file (saving it yourself counts too). Files that changed while the page was open show **M** even
  without git. A folder that holds such files has a dot, and the folders of files that just changed open by
  themselves.
- In a git repository the letters are checked every few seconds at most, and when you return to the tab. When git
  is slow to answer, nothing is shown rather than letters that may be out of date.

In a git repository, [file history](file-history.md) also starts with the changes that are not committed yet.

## When you are in another tab

The tab title blinks between the normal title and a message such as `● plan.md changed - …` (or `● 3 files
changed - …`) when a file changes while the page is hidden. After five seconds it stays marked, and it goes back
to normal when you return. A tab in the background keeps listening for 30 minutes.

## Where earlier versions come from

verso keeps no history of its own and stores no copy of your documents. Every earlier version it shows, in the
changes card and in [file history](file-history.md), is read from git, from the `.git` folder of the folder you
serve, with fixed `git log` and `git cat-file` commands.

What verso itself remembers is one small file per served folder, `~/.verso/seen/<hash of the folder>.json`,
readable only by you. It holds file names and version hashes (for the last 300 files), never text. Nothing is kept
in the browser.

This has consequences:

- A version that was never committed cannot be shown later. If you marked an uncommitted edit as seen and the
  file changed again, the card compares with the last commit instead.
- Rewriting history (a rebase, a `git gc` that prunes) can remove a version you had seen. The card then falls
  back on the last commit as well.
- Only the 30 newest commits of a file are searched for the version you last saw, and at most 100 remembered
  files that git shows as clean are checked for changes each time the letters are refreshed.

## How it works

- The browser keeps one connection to verso, which tells it the **names** of the files that changed, never their
  content. The page then asks for what it needs in the usual way, so it can only learn what it could already
  read. The connection needs the same sign-in as everything else.
- verso watches the folder only while a page is listening, with the system's file notifications. It stops when
  the last page leaves. Where those are not available, or the folder has more than 4,096 subfolders, it looks
  at the folder every two seconds instead.
- Only documents are reported, the files the file list shows. Hidden folders, `node_modules` and linked folders
  are not watched.
- Plain `--http` allows a browser six connections to one address, and each open tab uses one. Use the default
  HTTPS when you keep many tabs open.

## In the terminal

verso says what it does here, in the lines it prints for each action (not with `--quiet`):

```
15:28:26 watching /home/me/notes with system notifications (12 folders)
15:28:26 a page listens for changes (watch, 1 listening)
15:28:28 changed: plan.md, sub/notes.md (told 1 listening)
15:28:40 a page stopped listening after 14s (0 left)
15:28:40 stopped watching /home/me/notes: no page is listening
```

`watch` becomes `poll` when verso looks every two seconds instead, and the line about watching then says why.
Only names are printed, never what is in the files. A page that cannot listen shows up as a refused request, and
a `git status` that fails or is slow is reported too.
