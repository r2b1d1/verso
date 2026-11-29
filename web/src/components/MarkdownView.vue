<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { withCopyButton } from '@/editor/copy'
import { onDiagramThemeChange, showDiagram, showDiagramFile } from '@/editor/diagrams'
import { splitDocument } from '@/editor/markdown'
import { followLink, renderMarkdown } from '@/editor/render'

const props = defineProps({
  content: { type: String, required: true }, // markdown, with any frontmatter
  docPath: { type: String, required: true },
})

const emit = defineEmits(['open'])

const body = ref(null)
const parts = computed(() => splitDocument(props.content))

let diagrams = []

function drawDiagrams() {
  for (const { holder, kind, source, file } of diagrams) {
    if (file)
      showDiagramFile(holder, kind, file)
    else
      showDiagram(holder, kind, source, { path: props.docPath })
  }
}

function render() {
  body.value.replaceChildren(renderMarkdown(parts.value.body, props.docPath))
  diagrams = [...body.value.querySelectorAll('.diagram[data-kind]')]
    .map(holder => ({ holder, kind: holder.dataset.kind, file: holder.dataset.file, source: holder.textContent }))
  for (const block of body.value.querySelectorAll('pre')) {
    // A diagram's code gives way to its drawing.
    if (!block.closest('.diagram'))
      withCopyButton(block, () => block.textContent)
  }
  drawDiagrams()
}

onMounted(render)
onBeforeUnmount(onDiagramThemeChange(drawDiagrams))
watch(() => [props.content, props.docPath], render, { flush: 'post' })

// Links must never navigate the app away.
function onClick(event) {
  const link = event.target.closest('a, area')
  // The right button keeps its context menu.
  if (!link || event.button === 2)
    return

  const href = link.getAttribute('href')
  const target = followLink(props.docPath, href)

  event.preventDefault()
  if (target.type === 'external')
    window.open(href, '_blank', 'noopener,noreferrer')
  else if (target.type === 'document')
    emit('open', target.path)
  else if (target.type === 'anchor')
    [...body.value.querySelectorAll('[id]')].find(element => element.id === target.id)?.scrollIntoView()
}
</script>

<template>
  <div class="markdown-view markdown-surface">
    <details
      v-if="parts.front"
      class="frontmatter"
    >
      <summary>Frontmatter</summary>
      <pre>{{ parts.front.trim() }}</pre>
    </details>
    <p
      v-if="!content.trim()"
      class="text-medium-emphasis"
    >
      This file is empty. Click Edit to write in it.
    </p>
    <div
      ref="body"
      class="markdown-body"
      @click="onClick"
      @auxclick="onClick"
    />
  </div>
</template>
