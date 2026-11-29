<!-- The drawing of a diagram file. While editing it follows the typing. -->
<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onDiagramThemeChange, showDiagram } from '@/editor/diagrams'

const props = defineProps({
  content: { type: String, required: true },
  kind: { type: String, required: true },
  path: { type: String, required: true }, // of the diagram file
  live: { type: Boolean, default: false }, // wait for a pause in typing
})

const delay = 600
const drawing = ref(null)
let timer

// The code is next to the drawing while editing; only the view repeats it.
const draw = () => showDiagram(drawing.value, props.kind, props.content, { showSource: !props.live, path: props.path })

onMounted(draw)
watch(() => [props.content, props.kind], () => {
  clearTimeout(timer)
  timer = setTimeout(draw, props.live ? delay : 0)
}, { flush: 'post' })

const stopListening = onDiagramThemeChange(draw)

onBeforeUnmount(() => {
  clearTimeout(timer)
  stopListening()
})
</script>

<template>
  <div class="diagram-file markdown-surface">
    <div
      ref="drawing"
      class="diagram"
      aria-live="polite"
    />
  </div>
</template>
