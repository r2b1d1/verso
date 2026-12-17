<!-- The static site, in the main area: the site map, kept in the project, and the
     build with Hugo. Pages and sections are dragged into place, or moved with
     the buttons of each row. -->
<script setup>
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { api } from '@/api'
import IconButton from '@/components/IconButton.vue'
import { drawSite, flatten, markdownFiles, moveEntry, moves, newPage, newSection, pagesFromTree, removeEntry, repeatedIds, themeItems, treeFromPages, treeProblem } from '@/editor/site'
import { detailedErrorText } from '@/messages'

const props = defineProps({
  open: { type: Boolean, default: false },
  nodes: { type: Array, default: () => [] }, // the file tree
})

const emit = defineEmits(['close', 'built'])

const settings = reactive({ title: '', theme: '', baseURL: '', out: 'site/public' })
const tree = ref([])
const problem = ref('') // what is wrong with the saved site map
const themes = ref([])
const drafts = ref(new Set()) // documents whose frontmatter says draft: true, which the site leaves out
const defaultTheme = ref('')
const themeChoices = computed(() => themeItems(themes.value, defaultTheme.value))
const available = ref(true)
const loading = ref(false)
const busy = ref(false)
const step = ref('')
const error = ref('')
const downloads = ref(null) // what the build would download first, to agree to
const result = ref(null) // {out, warnings, failed}
const chosen = ref(null)
const search = ref('')
const saved = ref(null) // the site map as last loaded or saved, to tell unsaved changes; null before

const current = () => JSON.stringify({ ...settings, pages: pagesFromTree(tree.value) })
const dirty = computed(() => saved.value !== null && !loading.value && current() !== saved.value)

// Opening it again keeps changes not saved yet; otherwise it reads the file
// again, which may have changed.
watch(() => props.open, open => {
  if (open && !dirty.value)
    load()
}, { immediate: true })

function apply(site) {
  problem.value = site.problem ?? ''
  themes.value = site.themes
  defaultTheme.value = site.defaultTheme
  available.value = site.available
  drafts.value = new Set(site.drafts ?? [])
  const map = site.siteMap
  Object.assign(settings, { title: map?.title ?? '', theme: map?.theme === defaultTheme.value ? '' : (map?.theme ?? ''), baseURL: map?.baseURL ?? '', out: map?.out || 'site/public' })
  tree.value = treeFromPages(map?.pages ?? [])
  saved.value = current()
}

async function load() {
  loading.value = true
  error.value = ''
  result.value = null
  downloads.value = null
  try {
    apply(await api.getSite())
  }
  catch (failure) {
    error.value = detailedErrorText(failure)
  }
  finally {
    loading.value = false
  }
}

const rows = computed(() => flatten(tree.value))
const repeated = computed(() => repeatedIds(tree.value))
const files = computed(() => markdownFiles(props.nodes, settings.out))
const listed = computed(() => new Set(rows.value.map(({ entry }) => entry.page)))
const fileItems = computed(() => files.value.map(path => ({ title: path, value: path, listed: listed.value.has(path), draft: drafts.value.has(path) })))

// What the picker says about a file it lists.
function fileNote(item) {
  const notes = []
  if (item.draft)
    notes.push('A draft: the site leaves it out')
  if (item.listed)
    notes.push('Listed already: adding it again publishes a copy')

  return notes.join('. ') || undefined
}
const treeError = computed(() => rows.value.length ? treeProblem(tree.value) : '')
const canSave = computed(() => !treeProblem(tree.value) && !busy.value && !loading.value)

async function addPage() {
  if (chosen.value)
    tree.value.push(newPage(chosen.value))
  // Emptied once the field has shown the choice, ready for the next page.
  await nextTick()
  chosen.value = null
  search.value = ''
}

async function addSection() {
  const section = newSection()
  tree.value.push(section)
  await nextTick()
  document.getElementById(`section-${section.id}`)?.focus()
}

const rowMoves = computed(() => Object.fromEntries(rows.value.map(({ entry }) => [entry.id, moves(tree.value, entry.id)])))
const remove = id => removeEntry(tree.value, id)

// Dragging: the row under the pointer and where the dragged one would go.
const dragged = ref(null)
const drop = ref(null) // { id, where } or { id: 'end' }

function dragStart(event, row, element) {
  dragged.value = row.entry.id
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', row.entry.page ?? row.entry.section)
  event.dataTransfer.setDragImage(element, 16, 16)
}

// A page takes the dragged entry before or after it; a section before it, or
// at the start of its pages.
function dragOver(event, row) {
  if (dragged.value === null)
    return
  const box = event.currentTarget.getBoundingClientRect()
  const share = (event.clientY - box.top) / box.height
  const where = row.entry.pages ? (share < 0.35 ? 'before' : 'start') : (share < 0.5 ? 'before' : 'after')
  event.preventDefault()
  event.dataTransfer.dropEffect = 'move'
  drop.value = { id: row.entry.id, where }
}

function dragOverEnd(event) {
  if (dragged.value === null)
    return
  event.preventDefault()
  drop.value = { id: 'end' }
}

function dropHere(event) {
  event.preventDefault()
  const id = dragged.value
  const target = drop.value
  dragEnd()
  if (id === null || !target)
    return
  if (target.id === 'end') {
    const last = tree.value.at(-1)
    if (last && last.id !== id)
      moveEntry(tree.value, id, last.id, 'after')
    return
  }
  moveEntry(tree.value, id, target.id, target.where)
}

function dragEnd() {
  dragged.value = null
  drop.value = null
}

const rowElements = {}

async function save() {
  apply(await api.saveSite({ ...settings, pages: pagesFromTree(tree.value) }))
}

async function run(task) {
  busy.value = true
  error.value = ''
  result.value = null
  try {
    await task()
  }
  catch (failure) {
    error.value = detailedErrorText(failure)
    if (failure?.data?.warnings?.length)
      result.value = { warnings: failure.data.warnings, failed: [] }
  }
  finally {
    busy.value = false
    step.value = ''
  }
}

const saveOnly = () => run(async () => {
  await save()
  result.value = { saved: true, warnings: [], failed: [] }
})

// Saves the map, draws the diagrams that have no picture yet, then builds.
const build = (allowDownload = false) => run(async () => {
  downloads.value = null
  step.value = 'Saving the site map…'
  await save()
  step.value = 'Finding the diagrams…'
  const { diagrams } = await api.getSiteDiagrams()
  const { failed } = await drawSite(diagrams, {
    save: api.saveSiteDiagram,
    progress: (done, total) => { step.value = total ? `Drawing diagrams: ${done} of ${total}…` : '' },
  })
  step.value = allowDownload ? 'Downloading, then building the site…' : 'Building the site…'
  try {
    const built = await api.buildSite(allowDownload)
    result.value = { ...built, failed }
    emit('built')
  }
  catch (failure) {
    if (failure?.key !== 'download_needed')
      throw failure
    downloads.value = failure.data.downloads
  }
})

// What the view says about saving and building is shown, even below the pages.
const feedback = ref(null)
watch([downloads, step, error, result], async () => {
  await nextTick()
  feedback.value?.scrollIntoView?.({ block: 'nearest', behavior: 'smooth' })
})

const size = bytes => bytes < 1e6 ? `${Math.ceil(bytes / 1000)} kB` : `${(bytes / 1e6).toFixed(1)} MB`
</script>

<template>
  <VCard class="site-view">
    <div class="site-bar d-flex align-center flex-wrap ga-2 pa-3">
      <span class="text-title-medium">Static site</span>
      <VChip
        v-if="dirty"
        color="warning"
        size="small"
      >
        Not saved
      </VChip>
      <VSpacer />
      <VBtn
        size="small"
        :disabled="!canSave || !dirty"
        @click="saveOnly"
      >
        Save
      </VBtn>
      <VBtn
        size="small"
        color="primary"
        variant="flat"
        prepend-icon="mdi-web"
        :disabled="!canSave || !available"
        :loading="busy"
        @click="build()"
      >
        Build
      </VBtn>
      <IconButton
        label="Close static site"
        icon="mdi-close"
        @click="$emit('close')"
      />
    </div>
    <VDivider />
    <VProgressLinear
      v-if="loading"
      indeterminate
    />
    <VCardText
      v-else
      class="site-body"
    >
      <p class="mb-4">
        Build a website from the pages listed below, for GitHub Pages or any web server.
        The list is kept in the project as <code>site/site.yml</code>, and the pictures of diagrams in
        <code>site/diagrams</code>, so <code>verso --build</code> can build it again.
      </p>
      <!-- The settings, one under the other, each as wide as the view. -->
      <div class="d-flex flex-column ga-4 mb-4">
        <VTextField
          v-model="settings.title"
          label="Title"
          placeholder="The folder name"
          persistent-placeholder
          hide-details="auto"
        />
        <VTextField
          v-model="settings.baseURL"
          label="Address of the site"
          placeholder="https://me.github.io/notes/"
          hint="Optional: where the site is published. It adds a sitemap and canonical links for search engines. Without it, links are relative and the site works from any folder."
          persistent-placeholder
          persistent-hint
        />
        <VSelect
          v-model="settings.theme"
          label="Theme"
          :items="themeChoices"
          hide-details
        />
        <VTextField
          v-model="settings.out"
          label="Output folder"
          hint="A folder of the project, such as site/public or docs. Its content is replaced."
          persistent-hint
        />
      </div>
      <VAlert
        v-if="!available"
        type="warning"
        variant="tonal"
        class="mb-4"
      >
        Building needs the .verso folder in your home directory, which verso could not create.
      </VAlert>
      <VAlert
        v-if="problem"
        type="warning"
        variant="tonal"
        class="mb-4"
      >
        The saved site map cannot be used: {{ problem }}. Saving replaces it with the list here.
      </VAlert>
      <h2 class="site-pages-title mb-1">
        Pages
      </h2>
      <p class="mb-2 text-medium-emphasis">
        The first page is the home page. Drag a row by its handle, or use its buttons, to move it
        before or after another row, or into a section. A file may be in several sections.
      </p>
      <div
        role="list"
        aria-label="Pages and sections of the site"
        class="site-rows mb-2"
        @dragend="dragEnd"
      >
        <div
          v-for="row in rows"
          :key="row.entry.id"
          :ref="element => { rowElements[row.entry.id] = element }"
          role="listitem"
          class="site-row d-flex align-center ga-1 py-1"
          :class="{
            'site-row-dragged': dragged === row.entry.id,
            [`site-drop-${drop?.where}`]: drop?.id === row.entry.id,
          }"
          :style="{ paddingInlineStart: `${row.depth * 28}px` }"
          @dragover="dragOver($event, row)"
          @drop="dropHere"
        >
          <span
            class="site-handle d-flex"
            draggable="true"
            title="Drag to move"
            @dragstart="dragStart($event, row, rowElements[row.entry.id])"
          >
            <VIcon
              icon="mdi-drag"
              aria-hidden="true"
            />
          </span>
          <VIcon
            :icon="row.entry.pages ? 'mdi-folder-outline' : 'mdi-file-document-outline'"
            aria-hidden="true"
          />
          <span
            v-if="!row.entry.pages"
            class="flex-grow-1 text-truncate"
            :title="row.entry.page"
          >
            {{ row.entry.page }}<span
              v-if="row.entry === tree[0]"
              class="text-medium-emphasis"
            > (home page)</span>
            <VChip
              v-if="drafts.has(row.entry.page)"
              size="x-small"
              color="warning"
              class="ms-1"
              title="Its frontmatter says draft: true, so the site leaves it out. Remove that line from the file to publish it."
            >
              draft
            </VChip>
            <VChip
              v-if="repeated.has(row.entry.id)"
              size="x-small"
              class="ms-1"
              title="Listed earlier too: this one publishes a copy under its sections' address, and links go to the first."
            >
              copy
            </VChip>
          </span>
          <VTextField
            v-else
            :id="`section-${row.entry.id}`"
            v-model="row.entry.section"
            label="Section name"
            density="compact"
            hide-details
            class="flex-grow-1"
          />
          <IconButton
            label="Move up"
            variant="text"
            icon="mdi-arrow-up"
            :disabled="!rowMoves[row.entry.id].up"
            disabled-reason="First in its section"
            @click="rowMoves[row.entry.id].up()"
          />
          <IconButton
            label="Move down"
            variant="text"
            icon="mdi-arrow-down"
            :disabled="!rowMoves[row.entry.id].down"
            disabled-reason="Last in its section"
            @click="rowMoves[row.entry.id].down()"
          />
          <IconButton
            label="Move into the section above"
            variant="text"
            icon="mdi-format-indent-increase"
            :disabled="!rowMoves[row.entry.id].into"
            disabled-reason="No section right above, or sections are as deep as they go"
            @click="rowMoves[row.entry.id].into()"
          />
          <IconButton
            label="Move out of its section"
            variant="text"
            icon="mdi-format-indent-decrease"
            :disabled="!rowMoves[row.entry.id].out"
            disabled-reason="Not in a section"
            @click="rowMoves[row.entry.id].out()"
          />
          <IconButton
            label="Remove"
            variant="text"
            icon="mdi-close"
            @click="remove(row.entry.id)"
          />
        </div>
        <div
          v-if="dragged !== null"
          class="site-end text-medium-emphasis text-center py-2"
          :class="{ 'site-drop-end': drop?.id === 'end' }"
          @dragover="dragOverEnd"
          @drop="dropHere"
        >
          Drop here to put it last
        </div>
      </div>
      <VAlert
        v-if="treeError"
        type="error"
        variant="tonal"
        density="compact"
        class="mb-2"
      >
        {{ treeError }}
      </VAlert>
      <div class="d-flex align-center flex-wrap gap-2">
        <VAutocomplete
          v-model="chosen"
          v-model:search="search"
          :items="fileItems"
          label="Add a markdown file"
          density="compact"
          hide-details
          class="flex-grow-1"
          :no-data-text="files.length ? 'No file has that name.' : 'The folder has no markdown files.'"
          :item-props="item => ({ subtitle: fileNote(item) })"
          @update:model-value="addPage"
        />
        <VBtn
          prepend-icon="mdi-folder-plus-outline"
          @click="addSection"
        >
          Add section
        </VBtn>
      </div>
      <div ref="feedback">
        <VAlert
          v-if="downloads"
          type="info"
          variant="tonal"
          class="mt-4"
          title="Download first?"
        >
          Building needs these, downloaded once into your home directory and checked against their recorded checksums:
          <ul class="ms-4 my-2">
            <li
              v-for="item in downloads"
              :key="item.URL"
            >
              {{ item.what }}: {{ item.File }}, {{ size(item.Size) }}, from {{ item.URL }}
            </li>
          </ul>
          <div class="d-flex gap-2">
            <VBtn
              color="primary"
              @click="build(true)"
            >
              Download and build
            </VBtn>
            <VBtn @click="downloads = null">
              Not now
            </VBtn>
          </div>
        </VAlert>
        <div
          v-if="step"
          class="mt-4"
        >
          {{ step }}
          <VProgressLinear
            indeterminate
            class="mt-1"
          />
        </div>
        <VAlert
          v-if="error"
          type="error"
          variant="tonal"
          class="mt-4"
        >
          {{ error }}
        </VAlert>
        <VAlert
          v-if="result"
          :type="result.warnings.length || result.failed.length ? 'warning' : 'success'"
          variant="tonal"
          class="mt-4"
        >
          <template v-if="result.saved">
            Site map saved.
          </template>
          <template v-else-if="result.out">
            The site is built in the folder <code>{{ result.out }}</code>.
          </template>
          <ul
            v-if="result.failed.length || result.warnings.length"
            class="ms-4 mt-2"
          >
            <li
              v-for="(item, index) in result.failed"
              :key="`f${index}`"
            >
              A {{ item.kind }} diagram in {{ item.path }} could not be drawn, so it shows as code: {{ item.reason }}
            </li>
            <li
              v-for="(line, index) in result.warnings"
              :key="`w${index}`"
            >
              {{ line }}
            </li>
          </ul>
        </VAlert>
      </div>
    </VCardText>
  </VCard>
</template>

<style lang="scss" scoped>
.site-pages-title {
  font-size: 1.17em;
}

.site-row {
  border-block: 2px solid transparent;
  border-radius: 4px;
}

.site-row-dragged {
  opacity: 0.4;
}

.site-handle {
  cursor: grab;
}

.site-drop-before {
  border-block-start-color: rgb(var(--v-theme-primary));
}

.site-drop-after {
  border-block-end-color: rgb(var(--v-theme-primary));
}

.site-drop-start {
  background: rgba(var(--v-theme-primary), 0.12);
}

.site-end {
  border: 2px dashed rgba(var(--v-border-color), var(--v-border-opacity));
  border-radius: 4px;
}

.site-drop-end {
  border-color: rgb(var(--v-theme-primary));
}
</style>
