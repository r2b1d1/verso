<script setup>
import { computed, ref, watch } from 'vue'
import { diagramFileKind, foldersAbove } from '@/editor/files'

const markTitles = {
  M: 'Changed, not marked as seen yet',
  A: 'Added, not marked as seen yet',
  '?': 'Not in git yet, not marked as seen yet',
  U: 'In conflict, not marked as seen yet',
}

const props = defineProps({
  nodes: { type: Array, required: true },
  active: { type: String, required: true },
  busy: { type: Object, default: () => new Set() }, // paths being modified on disk right now
  reveal: { type: Array, default: () => [] }, // paths just changed: their folders are opened
  marks: { type: Object, default: () => ({}) }, // path -> M, A, ? or U: how a file differs from the last commit
})

const emit = defineEmits(['open'])

const maxMatches = 200
const filter = ref('')
const opened = ref([])

// The open file is always visible, however it was opened.
watch(() => props.active, path => {
  opened.value = [...new Set([...opened.value, ...foldersAbove(path)])]
}, { immediate: true })

// Folders of files that just changed are opened, so the change can be found.
const maxRevealed = 20
watch(() => props.reveal, paths => {
  const folders = paths.flatMap(foldersAbove).filter(folder => !opened.value.includes(folder))
  if (folders.length)
    opened.value = [...opened.value, ...new Set(folders)].slice(0, opened.value.length + maxRevealed)
})

// Folders that hold a marked file show a dot, folded or not.
const markedFolders = computed(() => new Set(Object.keys(props.marks).flatMap(foldersAbove)))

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
        <span
          class="tree-icon"
          :class="{ 'tree-busy': busy.has(item.path) }"
          :title="busy.has(item.path) ? 'Being modified' : undefined"
        >
          <VIcon
            :icon="icon(item, isOpen)"
            size="18"
          />
          <span
            v-if="busy.has(item.path)"
            class="tree-busy-text"
          >Being modified</span>
        </span>
      </template>
      <template #append="{ item }">
        <span
          v-if="marks[item.path]"
          class="tree-mark"
          :class="`tree-mark-${marks[item.path] === '?' ? 'new' : marks[item.path]}`"
          :title="markTitles[marks[item.path]]"
          role="img"
          :aria-label="markTitles[marks[item.path]]"
        >{{ marks[item.path] }}</span>
        <span
          v-else-if="markedFolders.has(item.path)"
          class="tree-mark tree-mark-folder"
          title="Holds files not marked as seen yet"
          role="img"
          aria-label="Holds files not marked as seen yet"
        >&bull;</span>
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
      class="text-body-medium text-medium-emphasis px-2"
    >
      No file matches.
    </p>
    <p
      v-else-if="matches && matches.length > maxMatches"
      class="text-body-medium text-medium-emphasis px-2 mt-2"
    >
      Showing {{ maxMatches }} of {{ matches.length }} matches.
    </p>
  </div>
</template>

<style lang="scss" scoped>
.tree-icon {
  position: relative;
  display: inline-flex;
}

// A dot is always there while a path is busy; the pulse is an addition to it.
.tree-busy::after {
  content: '';
  position: absolute;
  inset-block-start: -2px;
  inset-inline-end: -3px;
  inline-size: 7px;
  block-size: 7px;
  border-radius: 50%;
  background: rgb(var(--v-theme-warning));
}

.tree-busy :deep(.v-icon) {
  animation: tree-pulse 1s ease-in-out infinite;
}

.tree-busy-text {
  position: absolute;
  overflow: hidden;
  clip: rect(0 0 0 0);
  block-size: 1px;
  inline-size: 1px;
}

.tree-mark {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.75rem;
  font-weight: 600;
  line-height: 1;
  padding-inline: 4px;
}

.tree-mark-M {
  color: rgb(var(--v-theme-warning));
}

.tree-mark-A {
  color: rgb(var(--v-theme-success));
}

.tree-mark-new {
  color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
}

.tree-mark-folder {
  color: rgb(var(--v-theme-warning));
}

.tree-mark-U {
  color: rgb(var(--v-theme-error));
}

@keyframes tree-pulse {
  50% {
    opacity: 0.35;
    transform: scale(1.15);
  }
}

@media (prefers-reduced-motion: reduce) {
  .tree-busy :deep(.v-icon) {
    animation: none;
  }
}
</style>
