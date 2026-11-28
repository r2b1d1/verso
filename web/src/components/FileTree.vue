<script setup>
import { computed, ref, watch } from 'vue'
import { diagramFileKind, foldersAbove } from '@/editor/files'

const props = defineProps({
  nodes: { type: Array, required: true },
  active: { type: String, required: true },
})

const emit = defineEmits(['open'])

const maxMatches = 200
const filter = ref('')
const opened = ref([])

// The open file is always visible, however it was opened.
watch(() => props.active, path => {
  opened.value = [...new Set([...opened.value, ...foldersAbove(path)])]
}, { immediate: true })

const files = nodes => nodes.flatMap(node => node.dir ? files(node.children) : [node])

// Filtering shows matching files as a flat list, named by their path.
const matches = computed(() => {
  const wanted = (filter.value ?? '').trim().toLowerCase()
  if (!wanted)
    return null

  return files(props.nodes)
    .filter(node => node.path.toLowerCase().includes(wanted))
    .map(node => ({ ...node, name: node.path }))
})

const items = computed(() => matches.value?.slice(0, maxMatches) ?? props.nodes)

// Only files are activatable; the highlight follows the open document.
const isFile = path => files(props.nodes).some(node => node.path === path)

function activate([path]) {
  if (path && isFile(path))
    emit('open', path)
}

const icon = (item, isOpen) => {
  if (!item.dir)
    return diagramFileKind(item.path) ? 'mdi-sitemap-outline' : 'mdi-language-markdown-outline'

  return isOpen ? 'mdi-folder-open-outline' : 'mdi-folder-outline'
}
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
    <VTreeview
      v-model:opened="opened"
      :activated="active ? [active] : []"
      :items="items"
      item-title="name"
      item-value="path"
      item-children="children"
      density="compact"
      :indent-lines="false"
      active-strategy="single-independent"
      color="primary"
      class="file-tree bg-transparent pa-0"
      aria-label="Files"
      activatable
      open-on-click
      @update:activated="activate"
    >
      <template #prepend="{ item, isOpen }">
        <VIcon
          :icon="icon(item, isOpen)"
          size="18"
        />
      </template>
      <template #title="{ item }">
        <span
          class="file-tree-name"
          :title="item.path"
        >{{ item.name }}</span>
      </template>
    </VTreeview>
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
