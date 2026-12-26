<!-- What changed on disk in the open file since the user last looked at it, with
     what was added in green and what was removed in red. When there are unsaved
     changes the newer file is not loaded: the choice is offered here. -->
<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { countChanges, markedLinesOf, renderDelta } from '@/editor/delta'
import { diagramFileKind } from '@/editor/files'

const props = defineProps({
  path: { type: String, required: true },
  before: { type: String, required: true }, // what the user last saw
  after: { type: String, required: true }, // what is on disk now
  held: { type: Boolean, default: false }, // unsaved changes keep the newer file from being loaded
  declined: { type: Boolean, default: false }, // and the user chose to keep them
  editing: { type: Boolean, default: false },
  undoable: { type: Boolean, default: false }, // a change can be written back to the file
  since: { type: String, default: 'seen' }, // 'commit' when before is the last commit, else what the user saw
})

const emit = defineEmits(['seen', 'load', 'keep', 'replaces', 'undo'])

// While watching, the changes are shown; while editing they are one click away.
const expanded = ref(!props.editing)
watch(() => props.editing, (editing) => { expanded.value = !editing })
// Another file, or a newer change in this one, is something new to look at: the changes are shown again,
// also after "Hide changes", unless the file is being edited.
watch(() => [props.path, props.after], () => { expanded.value = !props.editing })

const body = ref(null)
const listing = ref(null)
const diagram = computed(() => !!diagramFileKind(props.path))
const counts = computed(() => countChanges(props.before, props.after))
const lines = computed(() => expanded.value && diagram.value ? markedLinesOf(props.before, props.after) : null)
const shown = computed(() => lines.value ?? [])

// The changes take the place of the plain document while they are shown, so there is one view of the
// text, not two. Diagram files keep their drawing: their card lists the changed lines only.
const replaces = computed(() => expanded.value && !diagram.value && !!counts.value)
watch(replaces, value => emit('replaces', value), { immediate: true })

// The first change is brought into view, so that it is not hunted for in a long file. What the user
// scrolled to by hand is left alone when the text changes under them.
let scrolledFor = ''

function toFirstChange() {
  const first = (diagram.value ? listing.value : body.value)?.querySelector('.diff-add, .diff-del')
  if (!first)
    return
  if (!diagram.value) {
    first.scrollIntoView({ block: 'start' })

    return
  }
  const box = listing.value
  const offset = first.getBoundingClientRect().top - box.getBoundingClientRect().top
  box.scrollTop = Math.max(0, box.scrollTop + offset - 24)
}

watch(
  () => [expanded.value, diagram.value, props.before, props.after, body.value, props.undoable],
  () => nextTick(() => {
    const kept = diagram.value ? listing.value?.scrollTop ?? 0 : 0
    if (body.value && expanded.value && !diagram.value && counts.value)
      renderDelta(body.value, props.before, props.after, props.path, props.undoable ? text => emit('undo', text) : null)
    if (kept > 0)
      listing.value.scrollTop = kept
    else if (!diagram.value && scrolledFor === `${props.path}\n${props.before}`)
      return // already shown to the first change; the page stays where the user left it
    else
      toFirstChange()
    scrolledFor = `${props.path}\n${props.before}`
  }),
  { immediate: true, flush: 'post' },
)

// The first change is shown again when the user comes back to the page.
function onVisible() {
  if (document.visibilityState === 'visible')
    nextTick(toFirstChange)
}

onMounted(() => document.addEventListener('visibilitychange', onVisible))
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', onVisible)
  emit('replaces', false)
})

// Links in the text must not take the page anywhere from here.
function onClick(event) {
  if (event.target.closest('a, area'))
    event.preventDefault()
}
</script>

<template>
  <VCard
    class="changes-view mb-4"
    variant="outlined"
    color="info"
    role="region"
    aria-label="Changes made on disk"
  >
    <div class="changes-view__bar d-flex align-center flex-wrap ga-2 pa-3">
      <VIcon icon="mdi-file-sync-outline" />
      <span class="text-title-small">{{ since === 'commit' ? 'Changed since the last commit' : 'Changed on disk since you last looked' }}</span>
      <span
        v-if="counts"
        class="text-body-medium"
      >
        <span class="text-success font-weight-medium">+{{ counts.added }}</span>
        <span class="text-error font-weight-medium ms-1">&minus;{{ counts.removed }}</span>
        lines
      </span>
      <VSpacer />
      <VBtn
        v-if="held && !declined"
        size="small"
        color="warning"
        variant="flat"
        @click="$emit('load')"
      >
        Load it, discard mine
      </VBtn>
      <VBtn
        v-if="held && !declined"
        size="small"
        variant="outlined"
        @click="$emit('keep')"
      >
        Keep mine
      </VBtn>
      <VBtn
        size="small"
        variant="text"
        :aria-expanded="expanded"
        @click="expanded = !expanded"
      >
        {{ expanded ? 'Hide changes' : 'Show changes' }}
      </VBtn>
      <VBtn
        v-if="!held"
        size="small"
        variant="flat"
        @click="$emit('seen')"
      >
        Mark as seen
      </VBtn>
    </div>
    <div
      v-if="held"
      class="px-3 pb-3 text-body-medium"
    >
      {{ declined
        ? 'Your unsaved changes are kept. Saving will ask what to do about the newer file.'
        : 'This file also has unsaved changes here, so the newer one was not loaded.' }}
    </div>
    <div
      v-if="expanded && !counts"
      class="px-3 pb-3 text-body-medium"
    >
      The file is too long to show what changed.
    </div>
    <div
      v-else-if="expanded && diagram"
      ref="listing"
      class="changes-lines"
      tabindex="0"
      aria-label="The file now, changes marked"
    >
      <div
        v-for="(op, index) in shown"
        :key="index"
        class="diff-line"
        :class="`diff-${op.type}`"
      ><span
        class="diff-mark"
        aria-hidden="true"
      >{{ { add: '+', del: '-', same: ' ' }[op.type] }}</span><span class="visually-hidden">{{ { add: 'Added: ', del: 'Removed: ', same: '' }[op.type] }}</span>{{ op.value }}</div>
    </div>
    <div
      v-else-if="expanded"
      ref="body"
      class="markdown-view markdown-surface markdown-body diff-view changes-body"
      @click="onClick"
      @auxclick="onClick"
    />
  </VCard>
</template>

<style lang="scss" scoped>
.changes-view.v-card {
  overflow: visible; // so that the bar below can stay in view while the page scrolls
}

.changes-view__bar {
  border-radius: inherit;
  position: sticky;
  inset-block-start: 88px; // under the top bar of the page, which stays in view
  z-index: 1;
  background: rgb(var(--v-theme-surface));
}

.changes-lines {
  max-block-size: 50dvh;
  overflow: auto;
  background: rgb(var(--v-theme-surface));
}

.changes-body {
  padding: 16px;
  background: rgb(var(--v-theme-surface));
}

.changes-body :deep(.diff-block) {
  scroll-margin-block-start: 150px;
}

.changes-lines {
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

.diff-line.diff-add,
.changes-body :deep(.diff-add) {
  background: rgba(46, 160, 67, 0.18);
}

.diff-line.diff-del,
.changes-body :deep(.diff-del) {
  background: rgba(248, 81, 73, 0.18);
}

.changes-body :deep(.diff-block) {
  padding: 2px 12px;
  margin-block: 4px;
  border-radius: 4px;
}

.changes-body :deep(.diff-add) {
  box-shadow: inset 3px 0 0 #2da44e;
}

.changes-body :deep(.diff-del) {
  box-shadow: inset 3px 0 0 #cf222e;
}

.changes-body :deep(.undo-change) {
  display: block;
  margin-block: 0 8px;
  margin-inline: auto 0;
  padding: 2px 10px;
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  border-radius: 4px;
  font-size: 0.8125rem;
  cursor: pointer;
}

.changes-body :deep(.undo-change:hover),
.changes-body :deep(.undo-change:focus-visible) {
  background: rgba(var(--v-theme-on-surface), 0.06);
}

.changes-body :deep(.diff-block > div > :first-child) {
  margin-block-start: 0;
}

.changes-body :deep(.diff-block > div > :last-child) {
  margin-block-end: 0;
}
</style>
