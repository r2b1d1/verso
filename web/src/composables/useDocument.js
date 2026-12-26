// The file being edited: what is on disk, what is in the editor, and saving.
import { computed, reactive, shallowRef } from 'vue'
import { diagramFileKind } from '@/editor/files'
import { findLoss, isFinal } from '@/editor/guard'
import { joinDocument, splitDocument } from '@/editor/markdown'

// seen remembers, per file, the version the user marked as seen ({ async get(path), set(path, version) });
// head says what the file was in the last commit (text, or null when git does not know it).
export function useDocument(api, { seen = null, head = null } = {}) {
  const doc = reactive({
    path: '',
    version: '',
    saved: '', // the content on disk
    editing: false, // false shows the read-only view
    mode: 'source', // 'source' or 'rich'; the view uses 'source'
    draft: '', // text of the source editor
    front: '', // frontmatter kept aside in rich mode
    richBase: '', // text the rich editor currently stands for when unchanged
    richDirty: false,
    loss: null, // why rich editing is unsafe, or null
    revision: 0, // changes when the rich editor must be rebuilt
    saving: false,
    seen: '', // the text the user last looked at: what changes on disk are shown against
    seenFrom: 'seen', // 'commit' while that text is the last commit's, for files changed before they were opened
    disk: null, // { version, content } of a newer file on disk, held back while there are unsaved changes
    declined: '', // the version of disk the user chose to ignore
  })

  // The mounted rich editor; it provides snapshot().
  const richEditor = shallowRef(null)
  let latestOpen = 0

  const dirty = computed(() => {
    if (!doc.path)
      return false
    if (doc.mode === 'source')
      return doc.draft !== doc.saved

    return doc.richDirty || doc.richBase !== doc.saved
  })

  function enterRich(text) {
    doc.front = splitDocument(text).front
    doc.richBase = text
    doc.richDirty = false
    doc.mode = 'rich'
    doc.revision++
  }

  async function open(path) {
    const request = ++latestOpen
    const file = await api.getFile(path)
    if (request !== latestOpen)
      return

    Object.assign(doc, {
      path: file.path,
      version: file.version,
      saved: file.content,
      draft: file.content,
      editing: false,
      mode: 'source',
      loss: null,
      seen: file.content,
      seenFrom: 'seen',
      disk: null,
      declined: '',
    })
    await compareWithEarlier(file)
  }

  // What a file is compared with when it is opened, for changes made before the user looked:
  // the version the user last saw, found in the history (so a commit in between changes nothing),
  // else the last commit. A file with nothing to compare is recorded as seen as it is.
  async function compareWithEarlier(file) {
    let remembered
    let before
    let fromSeen
    try {
      remembered = (await seen?.get(file.path)) ?? ''
      fromSeen = false
      if (remembered === file.version)
        return
      if (remembered && seen.base)
        before = await seen.base(file.path)
      fromSeen = typeof before === 'string'
      if (typeof before !== 'string' && head)
        before = await head(file.path)
    }
    catch {
      return
    }
    // Only if still the same file, not yet changed again, and not already compared.
    if (doc.path !== file.path || doc.version !== file.version || doc.seen !== file.content)
      return
    if (typeof before === 'string' && before !== file.content) {
      doc.seen = before
      doc.seenFrom = fromSeen ? 'seen' : 'commit'

      return
    }
    seen?.set(file.path, file.version) // looked at, and there is nothing to compare
  }

  // Puts what is on disk into the document; the unsaved changes, if any, are given up.
  function apply(file) {
    doc.version = file.version
    doc.saved = file.content
    doc.draft = file.content
    doc.disk = null
    doc.declined = ''
    if (doc.mode !== 'rich')
      return
    // The rich editor is rebuilt from the new text, unless that would lose some of it.
    doc.loss = findLoss(splitDocument(file.content).body)
    if (doc.loss) {
      doc.mode = 'source'

      return
    }
    doc.front = splitDocument(file.content).front
    doc.richBase = file.content
    doc.richDirty = false
    doc.revision++
  }

  // Looks at the file on disk. A newer one replaces the text shown, unless there are
  // unsaved changes: then it is only kept aside. Returns 'same', 'applied', 'held' or 'gone'.
  async function sync() {
    const { path } = doc
    if (!path || doc.saving)
      return 'same'
    let file
    try {
      file = await api.getFile(path)
    }
    catch (error) {
      if (error?.key === 'not_found' && doc.path === path)
        return 'gone'
      throw error
    }
    if (doc.path !== path || doc.saving)
      return 'same'
    if (file.version === doc.version) {
      doc.disk = null

      return 'same'
    }
    if (dirty.value) {
      if (doc.disk?.version !== file.version)
        doc.disk = { version: file.version, content: file.content }

      return 'held'
    }
    apply(file)

    return 'applied'
  }

  // Takes the file on disk, giving up the unsaved changes.
  function acceptDisk() {
    if (doc.disk)
      apply({ path: doc.path, ...doc.disk })
  }

  // Keeps the unsaved changes; the file on disk is not offered again (saving will still ask).
  function keepMine() {
    if (doc.disk)
      doc.declined = doc.disk.version
  }

  // Writes text, the file with one change undone, over what is on disk. What
  // the user last saw stays, so the other changes are still shown.
  async function writeBack(text) {
    if (!doc.path || doc.saving || dirty.value || doc.disk)
      return false

    const { path, version } = doc

    doc.saving = true
    try {
      const file = await api.saveFile(path, text, version)
      if (doc.path === path)
        apply(file)

      return true
    }
    finally {
      doc.saving = false
    }
  }

  // What is on disk, as far as is known: the text changes are shown against.
  const onDisk = computed(() => doc.disk ? doc.disk.content : doc.saved)

  // The user has looked at what is on disk.
  function markSeen() {
    doc.seen = onDisk.value
    doc.seenFrom = 'seen'
    if (doc.path)
      return seen?.set(doc.path, doc.disk?.version ?? doc.version)
  }

  // The text that saving would write, and what to do once it is written.
  function current() {
    if (doc.mode === 'source')
      return { text: doc.draft }
    // Unedited rich text is never re-serialized, so nothing gets reformatted.
    if (!doc.richDirty || !richEditor.value)
      return { text: doc.richBase }

    const { markdown, commit } = richEditor.value.snapshot()

    return { text: joinDocument(doc.front, markdown), commit }
  }

  // The text as it is now, unsaved changes included.
  const text = () => current().text

  function toSource() {
    if (doc.mode === 'source')
      return
    doc.draft = current().text
    doc.mode = 'source'
  }

  // Returns false, staying in source mode, when content would be lost.
  function toRich({ force = false } = {}) {
    if (doc.mode === 'rich')
      return true
    // A diagram file is code; there is no rich text to edit.
    if (diagramFileKind(doc.path))
      return false
    doc.loss = findLoss(splitDocument(doc.draft).body)
    if (doc.loss && (!force || isFinal(doc.loss)))
      return false
    enterRich(doc.draft)

    return true
  }

  // Starts editing: as rich text when that is safe, otherwise as source.
  function edit() {
    if (!doc.path || doc.editing)
      return
    doc.editing = true
    toRich()
  }

  // Shows the current text, keeping unsaved changes.
  function view() {
    toSource()
    doc.editing = false
    doc.loss = null
  }

  // version overrides the one read, to overwrite after a conflict.
  async function save({ version } = {}) {
    if (!doc.path || doc.saving || (!dirty.value && !version))
      return false

    const { path } = doc
    const { text, commit } = current()

    doc.saving = true
    try {
      const file = await api.saveFile(path, text, version ?? doc.version)
      if (doc.path !== path)
        return true

      doc.version = file.version
      doc.saved = file.content
      doc.seen = file.content // the user wrote it, so there is nothing new to look at
      doc.seenFrom = 'seen'
      seen?.set(path, file.version)
      doc.disk = null
      doc.declined = ''
      if (doc.mode === 'rich') {
        // Edits made while saving stay unsaved.
        commit?.()
        doc.richBase = file.content
      }
      else if (doc.draft === text) {
        doc.draft = file.content
      }

      return true
    }
    finally {
      doc.saving = false
    }
  }

  function close() {
    latestOpen++ // a file still loading must not reappear
    Object.assign(doc, {
      path: '', version: '', saved: '', draft: '', front: '', richBase: '',
      richDirty: false, editing: false, mode: 'source', loss: null, seen: '', seenFrom: 'seen', disk: null, declined: '',
    })
  }

  // Permanently deletes the open file, unless it changed on disk.
  async function remove() {
    if (!doc.path || doc.saving)
      return false

    const { path, version } = doc

    doc.saving = true
    try {
      await api.deleteFile(path, version)
    }
    finally {
      doc.saving = false
    }
    if (doc.path === path)
      close()

    return true
  }

  async function overwrite() {
    const latest = await api.getFile(doc.path)

    return save({ version: latest.version })
  }

  return { doc, dirty, onDisk, richEditor, text, open, close, edit, view, save, remove, overwrite, toSource, toRich, sync, acceptDisk, keepMine, markSeen, writeBack }
}
