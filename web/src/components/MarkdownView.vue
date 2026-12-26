<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { addCommentButtons, showCommentCounts } from '@/editor/commentButtons'
import { withCopyButton } from '@/editor/copy'
import { onDiagramThemeChange, showDiagram, showDiagramFile } from '@/editor/diagrams'
import { splitDocument } from '@/editor/markdown'
import { followLink, renderMarkdown } from '@/editor/render'

const props = defineProps({
  content: { type: String, required: true }, // markdown, with any frontmatter
  docPath: { type: String, required: true },
  commentable: { type: Boolean, default: false },
  comments: { type: Object, default: () => ({}) }, // how many on each heading
})

const emit = defineEmits(['open', 'comment'])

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
  if (props.commentable) {
    addCommentButtons(body.value, target => emit('comment', target))
    showCommentCounts(body.value, props.comments)
  }
}

onMounted(render)
onBeforeUnmount(onDiagramThemeChange(drawDiagrams))
watch(() => [props.content, props.docPath, props.commentable], render, { flush: 'post' })
watch(() => props.comments, counts => showCommentCounts(body.value, counts))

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

<style lang="scss" scoped>
.markdown-body :deep(.comment-heading) {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  margin-inline-start: 8px;
  padding: 2px;
  border: 0;
  border-radius: 4px;
  background: none;
  color: inherit;
  font-size: 1rem;
  vertical-align: middle;
  cursor: pointer;
  opacity: 0.35;
}

.markdown-body :deep(:is(h1, h2, h3, h4, h5, h6):hover .comment-heading),
.markdown-body :deep(.comment-heading:focus-visible),
.markdown-body :deep(.comment-heading.has-comments) {
  opacity: 1;
}

@media print {
  .markdown-body :deep(.comment-heading) {
    display: none;
  }
}
</style>
