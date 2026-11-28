<script setup>
import { EditorContent, useEditor } from '@tiptap/vue-3'
import { createExtensions } from '@/editor/extensions'
import EditorToolbar from './EditorToolbar.vue'

const props = defineProps({
  content: { type: String, required: true }, // markdown without frontmatter
  docPath: { type: String, required: true },
})

const emit = defineEmits(['dirty'])

let base // the document that matches the unchanged text

const editor = useEditor({
  extensions: createExtensions(props.docPath, { previews: true }),
  content: props.content,
  contentType: 'markdown',
  editorProps: { attributes: { 'class': 'markdown-body', 'aria-label': 'Document', 'spellcheck': 'true' } },
  onCreate: ({ editor }) => { base = editor.state.doc },
  onUpdate: ({ editor }) => emit('dirty', !editor.state.doc.eq(base)),
})

// The markdown now, plus a commit() to call once it has been saved.
function snapshot() {
  const sent = editor.value.state.doc

  return {
    markdown: editor.value.getMarkdown(),
    commit() {
      base = sent
      if (editor.value && !editor.value.isDestroyed)
        emit('dirty', !editor.value.state.doc.eq(base))
    },
  }
}

defineExpose({ snapshot })
</script>

<template>
  <div>
    <EditorToolbar
      v-if="editor"
      :editor="editor"
    />
    <VDivider />
    <EditorContent
      :editor="editor"
      class="rich-editor markdown-surface"
    />
  </div>
</template>
