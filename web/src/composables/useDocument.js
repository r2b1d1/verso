// The file being edited: what is on disk, what is in the editor, and saving.
import { computed, reactive, shallowRef } from 'vue'
import { diagramFileKind } from '@/editor/files'
import { findLoss, isFinal } from '@/editor/guard'
import { joinDocument, splitDocument } from '@/editor/markdown'

export function useDocument(api) {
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
    })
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
      richDirty: false, editing: false, mode: 'source', loss: null,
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

  return { doc, dirty, richEditor, text, open, close, edit, view, save, remove, overwrite, toSource, toRich }
}
