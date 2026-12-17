<script setup>
import { computed, ref } from 'vue'
import { diagramTemplates } from '@/editor/diagrams'
import IconButton from './IconButton.vue'
import UrlDialog from './UrlDialog.vue'

const props = defineProps({
  editor: { type: Object, required: true },
})

const chain = () => props.editor.chain().focus()
const active = (...args) => props.editor.isActive(...args)

const marks = computed(() => [
  { label: 'Bold', icon: 'mdi-format-bold', active: active('bold'), run: () => chain().toggleBold().run() },
  { label: 'Italic', icon: 'mdi-format-italic', active: active('italic'), run: () => chain().toggleItalic().run() },
  { label: 'Strikethrough', icon: 'mdi-format-strikethrough', active: active('strike'), run: () => chain().toggleStrike().run() },
  { label: 'Inline code', icon: 'mdi-code-tags', active: active('code'), run: () => chain().toggleCode().run() },
])

const blocks = computed(() => [
  { label: 'Bulleted list', icon: 'mdi-format-list-bulleted', active: active('bulletList'), run: () => chain().toggleBulletList().run() },
  { label: 'Numbered list', icon: 'mdi-format-list-numbered', active: active('orderedList'), run: () => chain().toggleOrderedList().run() },
  { label: 'Task list', icon: 'mdi-format-list-checks', active: active('taskList'), run: () => chain().toggleTaskList().run() },
  { label: 'Quote', icon: 'mdi-format-quote-close', active: active('blockquote'), run: () => chain().toggleBlockquote().run() },
  { label: 'Code block', icon: 'mdi-code-braces-box', active: active('codeBlock'), run: () => chain().toggleCodeBlock().run() },
  { label: 'Divider', icon: 'mdi-minus', run: () => chain().setHorizontalRule().run() },
])

const levels = [1, 2, 3, 4, 5, 6]
const heading = computed(() => levels.find(level => active('heading', { level })))

function setHeading(level) {
  if (level)
    chain().setHeading({ level }).run()
  else
    chain().setParagraph().run()
}

const tableActions = [
  { title: 'Add row below', icon: 'mdi-table-row-plus-after', run: () => chain().addRowAfter().run() },
  { title: 'Add column after', icon: 'mdi-table-column-plus-after', run: () => chain().addColumnAfter().run() },
  { title: 'Delete row', icon: 'mdi-table-row-remove', run: () => chain().deleteRow().run() },
  { title: 'Delete column', icon: 'mdi-table-column-remove', run: () => chain().deleteColumn().run() },
  { title: 'Delete table', icon: 'mdi-table-remove', run: () => chain().deleteTable().run() },
]

function insertDiagram({ language, source }) {
  chain().insertContent({ type: 'codeBlock', attrs: { language }, content: [{ type: 'text', text: source }] }).run()
}

const insertTable = () => chain().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()

// null, 'link' or 'image'
const asking = ref(null)
const initialUrl = ref('')

function ask(kind) {
  initialUrl.value = kind === 'link' ? props.editor.getAttributes('link').href ?? '' : ''
  asking.value = kind
}

function applyUrl({ url, text }) {
  if (asking.value === 'image') {
    chain().setImage({ src: url, alt: text }).run()
  }
  else if (!url) {
    chain().extendMarkRange('link').unsetLink().run()
  }
  else if (props.editor.state.selection.empty && !active('link')) {
    chain().insertContent({ type: 'text', text: url, marks: [{ type: 'link', attrs: { href: url } }] }).run()
  }
  else {
    chain().extendMarkRange('link').setLink({ href: url }).run()
  }
}
</script>

<template>
  <div
    class="editor-toolbar d-flex flex-wrap align-center ga-1 pa-2"
    role="toolbar"
    aria-label="Formatting"
  >
    <IconButton
      label="Undo"
      icon="mdi-undo"
      :disabled="!editor.can().undo()"
      disabled-reason="Nothing to undo"
      @click="chain().undo().run()"
    />
    <IconButton
      label="Redo"
      icon="mdi-redo"
      :disabled="!editor.can().redo()"
      disabled-reason="Nothing to redo"
      @click="chain().redo().run()"
    />
    <VDivider
      vertical
      class="mx-1"
    />
    <VBtn
      color="default"
      size="small"
      append-icon="bx-chevron-down"
      :aria-label="heading ? `Heading ${heading}, text style` : 'Text style'"
    >
      {{ heading ? `Heading ${heading}` : 'Text' }}
      <VMenu activator="parent">
        <VList>
          <VListItem
            title="Text"
            @click="setHeading()"
          />
          <VListItem
            v-for="level in levels"
            :key="level"
            :title="`Heading ${level}`"
            :active="heading === level"
            @click="setHeading(level)"
          />
        </VList>
      </VMenu>
    </VBtn>
    <IconButton
      v-for="item in marks"
      :key="item.label"
      :label="item.label"
      :icon="item.icon"
      :active="item.active"
      @click="item.run"
    />
    <VDivider
      vertical
      class="mx-1"
    />
    <IconButton
      v-for="item in blocks"
      :key="item.label"
      :label="item.label"
      :icon="item.icon"
      :active="item.active"
      @click="item.run"
    />
    <VDivider
      vertical
      class="mx-1"
    />
    <IconButton
      label="Link"
      icon="mdi-link-variant"
      :active="active('link')"
      @click="ask('link')"
    />
    <IconButton
      label="Image"
      icon="mdi-image-outline"
      @click="ask('image')"
    />
    <VBtn
      icon
      color="default"
      size="small"
      aria-label="Insert diagram"
    >
      <VIcon icon="mdi-sitemap-outline" />
      <VMenu activator="parent">
        <VList>
          <VListItem
            v-for="item in diagramTemplates"
            :key="item.language"
            :title="item.title"
            @click="insertDiagram(item)"
          />
        </VList>
      </VMenu>
    </VBtn>
    <IconButton
      v-if="!active('table')"
      label="Insert table"
      icon="mdi-table-plus"
      @click="insertTable"
    />
    <VBtn
      v-else
      icon="mdi-table-cog"
      color="default"
      size="small"
      aria-label="Table actions"
    >
      <VIcon icon="mdi-table-cog" />
      <VMenu activator="parent">
        <VList>
          <VListItem
            v-for="item in tableActions"
            :key="item.title"
            :title="item.title"
            :prepend-icon="item.icon"
            @click="item.run"
          />
        </VList>
      </VMenu>
    </VBtn>

    <UrlDialog
      :kind="asking"
      :initial="initialUrl"
      @apply="applyUrl"
      @close="asking = null"
    />
  </div>
</template>
