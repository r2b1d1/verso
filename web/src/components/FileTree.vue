<script setup>
import { computed, reactive, ref } from 'vue'
import FileTreeNodes from './FileTreeNodes.vue'

const props = defineProps({
  nodes: { type: Array, required: true },
  active: { type: String, required: true },
})

defineEmits(['open'])

const maxMatches = 200
const filter = ref('')
const expanded = reactive(new Set())

function toggle(path) {
  if (!expanded.delete(path))
    expanded.add(path)
}

const files = nodes => nodes.flatMap(node => node.dir ? files(node.children) : [node])

const matches = computed(() => {
  const wanted = (filter.value ?? '').trim().toLowerCase()
  if (!wanted)
    return null

  return files(props.nodes)
    .filter(node => node.path.toLowerCase().includes(wanted))
    .map(node => ({ ...node, label: node.path }))
})
</script>

<template>
  <div class="px-3 pb-4">
    <VTextField
      v-model="filter"
      class="mb-3"
      density="compact"
      placeholder="Filter files"
      aria-label="Filter files"
      prepend-inner-icon="mdi-magnify"
      clearable
      hide-details
    />
    <FileTreeNodes
      :nodes="matches ? matches.slice(0, maxMatches) : nodes"
      :active="active"
      :expanded="expanded"
      @open="$emit('open', $event)"
      @toggle="toggle"
    />
    <p
      v-if="matches && !matches.length"
      class="text-body-2 text-medium-emphasis px-2"
    >
      No file matches.
    </p>
    <p
      v-else-if="matches && matches.length > maxMatches"
      class="text-body-2 text-medium-emphasis px-2 mt-2"
    >
      Showing {{ maxMatches }} of {{ matches.length }} matches.
    </p>
  </div>
</template>
