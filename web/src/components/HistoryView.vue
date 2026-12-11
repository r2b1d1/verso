<!-- The history of the open file, in the main area: the commits on the left and the
     file as it was in the selected one, with what that commit changed marked. -->
<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { api } from '@/api'
import IconButton from '@/components/IconButton.vue'
import { markedLines, renderDelta } from '@/editor/delta'
import { diffLines, splitLines } from '@/editor/diff'
import { diagramFileKind } from '@/editor/files'
import { errorText } from '@/messages'

const props = defineProps({
  path: { type: String, required: true },
  diskVersion: { type: String, default: '' }, // of the file on disk; a new one refreshes the uncommitted changes
})

defineEmits(['close'])

// The listing stops here; the oldest commit shown may have older ones.
const listed = 200

// The first entry is not a commit: the file on disk against the last commit.
const uncommitted = 'uncommitted'

const commits = ref([])
const pending = ref(null) // { before, after } while the file on disk differs from HEAD; before is null when never committed
const loading = ref(false)
const reading = ref(false)
const problem = ref('')
const selected = ref(null)
const current = ref(null) // { before, after, known }: texts, null where the file did not exist
const mode = ref('view') // 'view' or 'plain'
const body = ref(null)
const columns = ref(null)
const listWidth = ref(340)

// Diagram files have no rendered view of their text.
const diagram = computed(() => !!diagramFileKind(props.path))
const shown = computed(() => diagram.value ? 'plain' : mode.value)

// What is listed: the uncommitted changes, if any, then the commits.
const entries = computed(() => [
  ...pending.value ? [{ hash: uncommitted, title: 'Uncommitted changes', subtitle: 'The file on disk now' }] : [],
  ...commits.value.map(commit => ({
    hash: commit.hash,
    title: commit.subject || '(no message)',
    subtitle: `${when(commit.date)} · ${commit.author} · ${commit.hash.slice(0, 7)}`,
  })),
])

let turn = 0
let versions = new Map()

const when = iso => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })

// The text of the file in a commit, or null where the commit has no such file.
async function version(hash) {
  if (!versions.has(hash)) {
    try {
      versions.set(hash, (await api.getVersion(props.path, hash)).content)
    }
    catch (error) {
      if (error?.key !== 'not_found')
        throw error
      versions.set(hash, null)
    }
  }

  return versions.get(hash)
}

// The file on disk against the last commit; null when they are the same or there is no git.
async function readPending(path) {
  try {
    const [file, head] = await Promise.all([
      api.getFile(path),
      api.getVersion(path, 'HEAD').then(found => found.content, (error) => {
        if (error?.key === 'not_found')
          return null
        throw error
      }),
    ])

    return file.content === head ? null : { before: head, after: file.content }
  }
  catch {
    return null
  }
}

async function load(path) {
  const mine = ++turn
  versions = new Map()
  commits.value = []
  selected.value = null
  current.value = null
  pending.value = null
  problem.value = ''
  loading.value = true
  try {
    const [found, changed] = await Promise.all([api.getHistory(path), readPending(path)])
    if (mine !== turn)
      return
    commits.value = found.commits
    pending.value = changed
  }
  catch (error) {
    if (mine === turn)
      problem.value = error?.key === 'not_found' ? 'No history is available for this file.' : errorText(error)
  }
  finally {
    if (mine === turn)
      loading.value = false
  }
  if (mine === turn && entries.value.length)
    await choose(entries.value[0].hash)
}

async function choose(hash, { again = false } = {}) {
  if (!hash || (hash === selected.value && !again))
    return

  const mine = ++turn
  if (hash === uncommitted) {
    selected.value = hash
    problem.value = ''
    current.value = pending.value ? { ...pending.value, known: true, uncommitted: true } : null

    return
  }
  const index = commits.value.findIndex(commit => commit.hash === hash)
  const older = commits.value[index + 1]
  selected.value = hash
  reading.value = true
  problem.value = ''
  try {
    const after = await version(hash)
    // The commit before this one in the list is the one this file changed from.
    const before = older ? await version(older.hash) : null
    if (mine === turn)
      current.value = { after, before, known: !!older || commits.value.length < listed }
  }
  catch (error) {
    if (mine === turn) {
      current.value = null
      problem.value = errorText(error)
    }
  }
  finally {
    if (mine === turn)
      reading.value = false
  }
}

watch(() => props.path, load, { immediate: true })

// The file changed on disk, or was saved: what is not committed yet may have changed.
watch(() => props.diskVersion, async () => {
  const mine = turn
  const changed = await readPending(props.path)
  if (mine !== turn)
    return
  pending.value = changed
  if (selected.value === uncommitted)
    await choose(changed ? uncommitted : commits.value[0]?.hash, { again: true })
})

// What the commit did to the file, in words.
const summary = computed(() => {
  const now = current.value
  if (!now)
    return ''
  if (now.uncommitted)
    return now.before === null ? 'This file is not committed yet.' : 'Changes not committed yet.'
  if (now.after === null)
    return 'This commit deleted the file.'
  if (!now.known)
    return 'Older commits are not listed, so what this one changed is not shown.'
  if (now.before === null)
    return 'This commit added the file.'
  if (now.before === now.after)
    return 'This commit did not change the text of the file.'

  return 'Changes made by this commit.'
})

// Without a known earlier version nothing is marked.
const base = computed(() => current.value?.known ? current.value.before ?? '' : current.value?.after ?? '')

const lineOps = computed(() => {
  if (!current.value)
    return []
  const after = current.value.after ?? ''
  if (splitLines(after).length + splitLines(base.value).length > markedLines)
    return splitLines(after).map(value => ({ type: 'same', value }))

  return diffLines(base.value, after)
})

function renderChanges() {
  if (body.value && shown.value === 'view' && current.value)
    renderDelta(body.value, base.value, current.value.after, props.path)
}

watch([current, shown], () => nextTick(renderChanges), { flush: 'post' })

// Links in an old version must not take the page anywhere.
function onClick(event) {
  if (event.target.closest('a, area'))
    event.preventDefault()
}

const separatorLimits = () => ({ min: 200, max: Math.max(200, (columns.value?.clientWidth ?? 800) - 300) })
const setWidth = (width) => {
  const { min, max } = separatorLimits()
  listWidth.value = Math.round(Math.min(max, Math.max(min, width)))
}

let dragging = false
function startDrag(event) {
  dragging = true
  event.currentTarget.setPointerCapture(event.pointerId)
}

function drag(event) {
  if (dragging)
    setWidth(event.clientX - columns.value.getBoundingClientRect().left)
}

function endDrag() {
  dragging = false
}

function onKeydown(event) {
  const step = event.shiftKey ? 64 : 16
  if (event.key === 'ArrowLeft')
    setWidth(listWidth.value - step)
  else if (event.key === 'ArrowRight')
    setWidth(listWidth.value + step)
  else
    return
  event.preventDefault()
}

onBeforeUnmount(() => {
  turn++ // answers still on their way are not wanted
})
</script>

<template>
  <VCard class="history-view">
    <div class="history-bar d-flex align-center ga-3 pa-3">
      <span class="text-title-medium text-truncate">History</span>
      <VChip
        v-if="summary"
        size="small"
        variant="tonal"
        class="flex-shrink-1"
      >
        {{ summary }}
      </VChip>
      <VSpacer />
      <VBtnToggle
        v-if="!diagram"
        v-model="mode"
        density="compact"
        variant="outlined"
        color="primary"
        class="flex-shrink-0"
        mandatory
      >
        <VBtn
          value="view"
          size="small"
        >
          View
        </VBtn>
        <VBtn
          value="plain"
          size="small"
        >
          Plain
        </VBtn>
      </VBtnToggle>
      <IconButton
        label="Close history"
        icon="mdi-close"
        @click="$emit('close')"
      />
    </div>
    <VProgressLinear
      :active="loading || reading"
      indeterminate
      height="2"
    />
    <VAlert
      v-if="problem"
      type="warning"
      variant="tonal"
      class="ma-4"
      :text="problem"
    />
    <p
      v-else-if="!loading && !entries.length"
      class="pa-4 text-medium-emphasis"
    >
      This file has no commits yet. Commit it with git to see its history here.
    </p>
    <div
      v-if="entries.length"
      ref="columns"
      class="history-columns d-flex"
    >
      <VList
        class="history-list flex-shrink-0"
        :style="{ inlineSize: `${listWidth}px` }"
        density="compact"
        aria-label="Commits"
        :selected="selected ? [selected] : []"
        select-strategy="single-independent"
        @update:selected="choose($event[0])"
      >
        <VListItem
          v-for="entry in entries"
          :key="entry.hash"
          :value="entry.hash"
          :title="entry.title"
          :subtitle="entry.subtitle"
        />
      </VList>
      <div
        class="history-resizer"
        role="separator"
        aria-orientation="vertical"
        aria-label="Resize commit list"
        :aria-valuenow="listWidth"
        tabindex="0"
        title="Drag to resize"
        @pointerdown.prevent="startDrag"
        @pointermove="drag"
        @pointerup="endDrag"
        @pointercancel="endDrag"
        @keydown="onKeydown"
        @dblclick="listWidth = 340"
      />
      <div class="history-content flex-grow-1">
        <div
          v-if="shown === 'plain'"
          class="diff-lines"
          tabindex="0"
          aria-label="The file in the selected commit, changes marked"
        >
          <div
            v-for="(op, index) in lineOps"
            :key="index"
            class="diff-line"
            :class="`diff-${op.type}`"
          ><span
            class="diff-mark"
            aria-hidden="true"
          >{{ { add: '+', del: '-', same: ' ' }[op.type] }}</span><span class="visually-hidden">{{ { add: 'Added: ', del: 'Removed: ', same: '' }[op.type] }}</span>{{ op.value }}</div>
        </div>
        <div
          v-else
          ref="body"
          class="markdown-view markdown-surface markdown-body diff-view"
          @click="onClick"
          @auxclick="onClick"
        />
      </div>
    </div>
  </VCard>
</template>

<style lang="scss" scoped>
.history-columns {
  block-size: calc(100dvh - 190px);
  min-block-size: 320px;
}

.history-list {
  overflow-y: auto;
  background: transparent;

  :deep(.v-list-item-title),
  :deep(.v-list-item-subtitle) {
    overflow-wrap: anywhere;
    white-space: normal;
  }
}

.history-resizer {
  position: relative;
  cursor: col-resize;
  flex: 0 0 6px;
  border-inline-end: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  touch-action: none;

  &:hover,
  &:focus-visible {
    background: rgba(var(--v-theme-primary), 0.35);
    outline: none;
  }
}

.history-content {
  overflow: auto;
  min-inline-size: 0;
}

.diff-view {
  padding: 16px;
}

.diff-lines {
  padding-block: 8px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.8125rem;
}

.diff-line {
  padding-inline: 12px;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.diff-mark {
  display: inline-block;
  inline-size: 1.5ch;
  user-select: none;
}

.visually-hidden {
  position: absolute;
  overflow: hidden;
  clip: rect(0 0 0 0);
  block-size: 1px;
  inline-size: 1px;
}

// The colours of a diff on GitHub: red for what was removed, green for what was added.
.diff-line.diff-add,
.diff-view :deep(.diff-add) {
  background: rgba(46, 160, 67, 0.18);
}

.diff-line.diff-del,
.diff-view :deep(.diff-del) {
  background: rgba(248, 81, 73, 0.18);
}

.diff-view :deep(.diff-block) {
  padding: 2px 12px;
  margin-block: 4px;
  border-radius: 4px;
}

.diff-view :deep(.diff-add) {
  box-shadow: inset 3px 0 0 #2da44e;
}

.diff-view :deep(.diff-del) {
  box-shadow: inset 3px 0 0 #cf222e;
}

.diff-view :deep(.diff-block > :first-child) {
  margin-block-start: 0;
}

.diff-view :deep(.diff-block > :last-child) {
  margin-block-end: 0;
}
</style>
