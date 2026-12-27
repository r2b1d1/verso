<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import { useDisplay, useTheme } from 'vuetify'
import VerticalNavLayout from '@layouts/components/VerticalNavLayout.vue'
import { api } from '@/api'
import ChangesView from '@/components/ChangesView.vue'
import ChoiceDialog from '@/components/ChoiceDialog.vue'
import CommentDialog from '@/components/CommentDialog.vue'
import CommentList from '@/components/CommentList.vue'
import CommentsDialog from '@/components/CommentsDialog.vue'
import DiagramView from '@/components/DiagramView.vue'
import FileTree from '@/components/FileTree.vue'
import HistoryView from '@/components/HistoryView.vue'
import IconButton from '@/components/IconButton.vue'
import MarkdownView from '@/components/MarkdownView.vue'
import NewFileDialog from '@/components/NewFileDialog.vue'
import SignInForm from '@/components/SignInForm.vue'
import RichEditor from '@/components/RichEditor.vue'
import SiteView from '@/components/SiteView.vue'
import { useActivity } from '@/composables/useActivity'
import { useChanges } from '@/composables/useChanges'
import { useComments } from '@/composables/useComments'
import { useGitMarks } from '@/composables/useGitMarks'
import { seenStore } from '@/composables/seenStore'
import { useTitleAlert } from '@/composables/useTitleAlert'
import { useDocument } from '@/composables/useDocument'
import { diagramTemplates, setDiagramTheme } from '@/editor/diagrams'
import { parseAddress } from '@/editor/address'
import { drawAll, download, pdfName } from '@/editor/export'
import { diagramFileKind, folderOf } from '@/editor/files'
import { isFinal } from '@/editor/guard'
import { splitDocument } from '@/editor/markdown'
import { setFolderDepth } from '@/editor/paths'
import { showHeading } from '@/editor/reveal'
import { errorText, lossText } from '@/messages'
import { rememberTheme } from '@/plugins/vuetify'

const theme = useTheme()
// On a phone the top bar is short of room.
const { xs } = useDisplay()
const headText = async (path) => {
  if (!tree.value?.history)
    return null
  try {
    return (await api.getVersion(path, 'HEAD')).content
  }
  catch {
    return null // not committed, or git cannot say
  }
}

const { doc, dirty, onDisk, richEditor, text, open, close, edit, view, save, remove, overwrite, toSource, toRich, sync, acceptDisk, keepMine, markSeen: markDocumentSeen, writeBack } = useDocument(api, { seen: seenStore, head: headText })

const tree = shallowRef(null)
// Blinks the tab title when something changes while another tab is in front.
const titleAlert = useTitleAlert()
const signedOut = ref(false)
const loading = ref(false)
const message = ref('')
const notice = ref('')
const question = shallowRef(null)
let resolveQuestion

const richBody = computed(() => splitDocument(doc.richBase).body)
// The engine of an open diagram file; null for markdown.
const diagramKind = computed(() => diagramFileKind(doc.path))
// An example shown in an empty diagram file.
const example = computed(() => diagramTemplates.find(item => item.language === diagramKind.value)?.source)
const isDark = computed(() => theme.global.current.value.dark)

watch(isDark, setDiagramTheme, { immediate: true })

function toggleTheme() {
  theme.global.name.value = isDark.value ? 'light' : 'dark'
  rememberTheme(theme.global.name.value)
}

function report(error) {
  if (error?.status === 401)
    signedOut.value = true
  else
    message.value = errorText(error)
  if (!error?.key)
    console.error(error)
}

function ask(title, text, choices) {
  resolveQuestion?.('cancel')
  question.value = { title, text, choices }

  return new Promise(resolve => { resolveQuestion = resolve })
}

function answer(key) {
  question.value = null
  resolveQuestion?.(key)
  resolveQuestion = undefined
}

async function loadTree() {
  loading.value = true
  try {
    tree.value = await api.getTree()
    titleAlert.setBase(`${tree.value.name} - verso`)
    setFolderDepth(tree.value.folders ? 1 : 0)
    comments.load()
    if (tree.value.history)
      gitMarks.request()
    else
      gitMarks.clear()
  }
  catch (error) {
    report(error)
  }
  finally {
    loading.value = false
  }
}

// Reloads the list and the open file when it changed on disk. Unsaved changes are never dropped
// unasked: a newer file is kept aside and offered next to the document.
async function refresh() {
  await loadTree()
  await syncOpen()
}

let syncing = false
let again = false

async function syncOpen() {
  if (syncing) {
    again = true

    return
  }
  syncing = true
  try {
    do {
      again = false
      const { path } = doc
      if (!path)
        return
      if (await sync() === 'gone' && doc.path === path) {
        message.value = `${path} no longer exists on disk.`
        close()
        await loadTree()
      }
    } while (again)
  }
  catch (error) {
    report(error)
  }
  finally {
    syncing = false
  }
}

// Something changed on disk: look at the open file at once, and at the list soon, at most every so often.
let treeTimer = null

function onChange({ paths, all }) {
  noteChanged(paths)
  titleAlert.alert(alertText(paths, all))
  activity.note(paths, doc.path)
  reveal.value = paths.slice(0, 20)
  if (!treeTimer) {
    treeTimer = setTimeout(() => {
      treeTimer = null
      loadTree()
    }, 1500)
  }
  if (all || paths.includes(doc.path))
    syncOpen().then(() => {
      // Nothing to look at in the open file: nothing to confirm.
      if (doc.path && !unseen.value)
        confirm(doc.path)
    })
}

// Files changed while this page was hidden, to name them in the tab title.
const hiddenChanges = new Set()
const maxNamed = 1000

function alertText(paths, all) {
  if (document.visibilityState !== 'hidden')
    return undefined
  for (const path of paths) {
    if (hiddenChanges.size < maxNamed)
      hiddenChanges.add(path)
  }
  if (all || hiddenChanges.size !== 1)
    return all || hiddenChanges.size === 0 ? 'Files changed' : `${hiddenChanges.size} files changed`

  return `${[...hiddenChanges][0].split('/').pop()} changed`
}

// Files changed during this visit and not confirmed yet show M, even without git or after a commit.
// A path in confirmed was marked as seen and shows no letter until it changes again.
const touched = reactive(new Set())
const confirmed = reactive(new Set())
const reveal = ref([])
// The changes card shows the whole text with the changes marked, so the plain document is not shown too.
const changesReplace = ref(false)

function noteChanged(paths) {
  for (const path of paths) {
    confirmed.delete(path)
    if (touched.size < 5000)
      touched.add(path)
  }
}

function confirm(path) {
  touched.delete(path)
  confirmed.add(path)
}

function markSeen() {
  const path = doc.path
  const done = markDocumentSeen()
  if (!path)
    return
  confirm(path)
  Promise.resolve(done).then(() => gitMarks.request())
}

async function undoChange(text) {
  try {
    if (await writeBack(text))
      notice.value = 'Change undone.'
  }
  catch (error) {
    if (error.key !== 'conflict') {
      report(error)

      return
    }
    message.value = 'The file changed on disk, so nothing was undone. This is its current content.'
    await syncOpen()
  }
}

const shownMarks = computed(() => {
  const shown = {}
  const { marks, reviewed } = gitMarks
  for (const [path, letter] of Object.entries(marks.value)) {
    if (!reviewed.value.has(path) && !confirmed.has(path))
      shown[path] = letter
  }
  for (const path of touched) {
    if (!shown[path] && !confirmed.has(path))
      shown[path] = 'M'
  }

  return shown
})

const activity = useActivity()
const gitMarks = useGitMarks(api.getStatus)
const changes = useChanges({ onReady: refresh, onChange })

// What changed on disk since the user last looked at the open file.
const unseen = computed(() => !!doc.path && onDisk.value !== doc.seen)

// The editor stays as it was: nothing typed is lost by signing in again.
async function signedIn() {
  signedOut.value = false
  message.value = ''
  await loadTree()
  changes.restart()
  await showWanted()
  if (dirty.value)
    notice.value = 'Signed in. Your changes are not saved yet.'
}

// The file the address asks for, until it is shown.
let wanted = null
let stopRevealing = () => {}

async function showWanted() {
  const target = wanted
  if (!target || !tree.value)
    return
  wanted = null
  stopRevealing()
  await openFile(target.file)
  if (target.heading && doc.path === target.file)
    stopRevealing = showHeading(target.heading)
}

// The part of the address after #: the sign-in code, and a file to show. An
// address pasted into this tab changes only that part, so the page is not loaded
// again. Returns true if it signed in.
async function useAddress() {
  const { code, file, heading } = parseAddress(window.location.hash)
  if (!code && !file)
    return false
  // Take it out of the address bar and history at once.
  window.history.replaceState(null, '', window.location.pathname)
  if (file)
    wanted = { file, heading }
  if (!code)
    return false
  try {
    await api.signIn(code)

    return true
  }
  catch {
    // A used code is fine if the cookie from the first visit is still there.
    return false
  }
}

async function onHashChange() {
  if (await useAddress())
    await signedIn()
  else
    await showWanted()
}

// Saves, handling a file that changed on disk. Returns true once saved.
async function trySave() {
  try {
    const saved = await save()
    if (saved && doc.path)
      confirm(doc.path)

    return saved
  }
  catch (error) {
    if (error.key !== 'conflict') {
      report(error)

      return false
    }
  }

  const choice = await ask(
    'File changed on disk',
    `${doc.path} was changed outside verso since you opened it.`,
    [{ key: 'reload', label: 'Discard mine and reload', color: 'warning' }, { key: 'overwrite', label: 'Overwrite', color: 'error' }],
  )
  try {
    if (choice === 'reload') {
      const wasEditing = doc.editing
      await open(doc.path)
      if (wasEditing)
        edit()
    }
    else if (choice === 'overwrite')
      return await overwrite()
  }
  catch (error) {
    report(error)
  }

  return false
}

async function openFile(path, closeNav) {
  closeNav?.(false)
  siteOpen.value = false
  if (path === doc.path || doc.saving)
    return
  if (dirty.value) {
    const choice = await ask(
      'Unsaved changes',
      `Save the changes to ${doc.path} first?`,
      [{ key: 'discard', label: 'Discard', color: 'warning' }, { key: 'save', label: 'Save' }],
    )
    if (choice === 'cancel' || (choice === 'save' && !await trySave()))
      return
  }
  try {
    window.scrollTo(0, 0) // before, so that the changes can scroll to their first change
    await open(path)
    activity.forget(path)
    if (!unseen.value)
      touched.delete(path) // looked at, and there is nothing to compare
  }
  catch (error) {
    report(error)
  }
}

const newFile = reactive({ open: false, folder: '', error: '', busy: false })

function askNewFile() {
  // With several folders a new file goes into one of them.
  const folder = folderOf(doc.path) || (tree.value.folders ? `${tree.value.children[0].path}/` : '')

  Object.assign(newFile, { open: true, folder, error: '', busy: false })
}

async function createFile(path) {
  newFile.busy = true
  try {
    await api.createFile(path)
  }
  catch (error) {
    if (error.status === 401)
      report(error)
    else
      newFile.error = errorText(error)

    return
  }
  finally {
    newFile.busy = false
  }
  newFile.open = false
  await loadTree()
  // Unsaved changes in the current file are asked about first.
  await openFile(path)
  if (doc.path === path)
    edit()
}

async function deleteFile() {
  const { path } = doc
  const lost = dirty.value ? ' Your unsaved changes are lost too.' : ''
  const choice = await ask(
    'Delete file',
    `Permanently delete ${path}? This cannot be undone.${lost}`,
    [{ key: 'delete', label: 'Delete', color: 'error' }],
  )
  if (choice !== 'delete' || doc.path !== path)
    return
  try {
    await remove()
  }
  catch (error) {
    if (error.key === 'conflict') {
      // Show what is there now, so that the decision can be made again.
      await open(path).catch(report)
      message.value = 'The file changed on disk, so it was not deleted. This is its current content.'
    }
    else {
      if (error.key === 'not_found')
        close()
      report(error)
    }
  }
  await loadTree()
}

const exporting = ref(false)

// Downloads the open document, with any unsaved changes, as a PDF.
async function exportPdf() {
  const { path } = doc
  if (!path || exporting.value)
    return
  exporting.value = true
  notice.value = 'Making the PDF…'
  try {
    // The server takes markdown without its frontmatter.
    const content = text()
    const body = diagramKind.value ? content : splitDocument(content).body
    const diagrams = await drawAll(body, path, { load: api.getFile })
    const { blob, missing } = await api.exportPdf(path, body, diagrams)

    download(blob, pdfName(path))
    notice.value = missing
      ? `PDF exported. ${missing === 1 ? 'One character has' : `${missing} characters have`} no font in it and show${missing === 1 ? 's' : ''} as \ufffd.`
      : 'PDF exported.'
  }
  catch (error) {
    notice.value = ''
    report(error)
  }
  finally {
    exporting.value = false
  }
}

// The static site replaces the document in the main area until closed; it
// stays mounted once opened, so changes not saved yet survive closing it.
const siteOpen = ref(false)
const siteUsed = ref(false)

function showSite(show) {
  siteOpen.value = show
  if (show) {
    siteUsed.value = true
    historyOpen.value = false
  }
}

const historyOpen = ref(false)

const comments = useComments(api, () => doc.path, report)
const commenting = reactive({ target: null, error: '', busy: false })
const allComments = ref(false)

// Those on the place the dialog is about.
const onTarget = computed(() => comments.list.value.filter(c => commenting.target && (c.heading ?? '') === commenting.target.heading))

async function showComment({ path, heading }) {
  allComments.value = false
  historyOpen.value = false
  await openFile(path)
  if (heading && doc.path === path)
    stopRevealing = showHeading(heading)
}

// The key tells apart the places, so that a half-written comment is not moved to another.
function askComment({ heading = '', title = '' } = {}) {
  Object.assign(commenting, { target: { heading, title, path: doc.path, key: `${doc.path}#${heading}` }, error: '', busy: false })
}

async function addComment(text, clear) {
  const { path, heading, title } = commenting.target

  commenting.busy = true
  try {
    await comments.add({ path, heading, title, text })
    clear()
    commenting.target = null
  }
  catch (error) {
    if (error.status === 401)
      report(error)
    else
      commenting.error = errorText(error)
  }
  finally {
    commenting.busy = false
  }
}

// Without a file there is nothing to show the history of.
watch(() => doc.path, (path) => {
  if (!path)
    historyOpen.value = false
})

const menu = computed(() => [
  { title: 'New file', color: 'success', icon: 'mdi-file-plus-outline', disabled: !tree.value, run: askNewFile },
  ...doc.path ? [{ title: 'Delete file', color: 'error', icon: 'mdi-delete-outline', disabled: doc.saving, run: deleteFile }] : [],
  { title: 'Refresh files', color: 'info', icon: 'mdi-refresh', disabled: loading.value, run: refresh },
  ...doc.path && tree.value?.history ? [{ title: historyOpen.value ? 'Hide history' : 'File history', color: 'primary', icon: 'mdi-history', run: () => { historyOpen.value = !historyOpen.value; siteOpen.value = false } }] : [],
  ...doc.path && comments.enabled.value ? [{ title: 'Add comment', color: 'info', icon: 'mdi-comment-plus-outline', run: () => askComment() }] : [],
  ...comments.enabled.value ? [{ title: `All comments (${comments.all.value.length})`, color: 'info', icon: 'mdi-comment-text-multiple-outline', run: () => { allComments.value = true } }] : [],
  ...doc.path ? [{ title: 'Export as PDF', color: 'warning', icon: 'mdi-file-pdf-box', disabled: exporting.value, run: exportPdf }] : [],
  // A static site is that of one folder.
  ...tree.value?.folders ? [] : [{ title: siteOpen.value ? 'Hide static site' : 'Static site', color: 'info', icon: 'mdi-web', disabled: !tree.value, run: () => showSite(!siteOpen.value) }],
  {
    title: isDark.value ? 'Use light theme' : 'Use dark theme',
    color: 'secondary',
    icon: isDark.value ? 'mdi-weather-sunny' : 'mdi-weather-night',
    run: toggleTheme,
  },
])

async function switchMode(mode) {
  if (mode === 'source')
    return toSource()
  if (toRich())
    return

  if (isFinal(doc.loss)) {
    await ask('Rich editing is not available', lossText[doc.loss], [])

    return
  }

  const choice = await ask(
    'Rich editing may lose content',
    `${lossText[doc.loss]} Saving from the rich editor would rewrite the file without it.`,
    [{ key: 'force', label: 'Edit as rich text anyway', color: 'warning' }],
  )
  if (choice === 'force')
    toRich({ force: true })
}

function onKeydown(event) {
  if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 's') {
    event.preventDefault()
    if (!question.value && !newFile.open && !signedOut.value)
      trySave()
  }
}

// A commit changes nothing the stream reports, so coming back to the page looks again.
function onVisible() {
  if (document.visibilityState === 'visible')
    hiddenChanges.clear()
  if (document.visibilityState === 'visible' && tree.value?.history)
    gitMarks.request()
}

function onBeforeUnload(event) {
  if (dirty.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}

onMounted(async () => {
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('beforeunload', onBeforeUnload)
  document.addEventListener('visibilitychange', onVisible)
  window.addEventListener('focus', onVisible)

  await useAddress()
  window.addEventListener('hashchange', onHashChange)
  await loadTree()
  changes.start()
  await showWanted()
})

onBeforeUnmount(() => {
  changes.stop()
  titleAlert.stop()
  activity.stop()
  gitMarks.clear()
  clearTimeout(treeTimer)
  stopRevealing()
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('beforeunload', onBeforeUnload)
  document.removeEventListener('visibilitychange', onVisible)
  window.removeEventListener('focus', onVisible)
  window.removeEventListener('hashchange', onHashChange)
})
</script>

<template>
  <VApp>
    <!-- Before anything is loaded there is nothing to keep on screen. -->
    <VMain v-if="signedOut && !tree">
      <h1 class="visually-hidden">
        verso
      </h1>
      <VCard
        class="mx-auto mt-16"
        max-width="520"
        title="Not signed in"
      >
        <SignInForm @signed-in="signedIn" />
      </VCard>
    </VMain>

    <VerticalNavLayout v-else>
      <template #vertical-nav-header="{ toggleIsOverlayNavActive, railed }">
        <img
          src="/logo.svg"
          alt=""
          width="32"
          height="32"
          class="flex-shrink-0"
          :class="railed ? '' : 'me-3'"
        >
        <span
          v-if="!railed"
          class="app-name"
          :title="tree?.name"
        >{{ tree?.name ?? 'verso' }}</span>
        <IconButton
          v-if="!railed"
          class="d-lg-none ms-3"
          label="Close file list"
          icon="mdi-close"
          @click="toggleIsOverlayNavActive(false)"
        />
      </template>

      <template #vertical-nav-content="{ toggleIsOverlayNavActive }">
        <li v-if="tree">
          <VAlert
            v-if="tree.truncated"
            type="warning"
            variant="tonal"
            class="mx-3 mb-3"
            text="This folder is very large, so not every file is listed. Start verso in a smaller folder."
          />
          <p
            v-if="!tree.children.length"
            class="px-5 text-medium-emphasis"
          >
            No markdown or diagram files here yet.
          </p>
          <FileTree
            v-else
            :nodes="tree.children"
            :active="doc.path"
            :busy="activity.busy.value"
            :marks="shownMarks"
            :reveal="reveal"
            @open="openFile($event, toggleIsOverlayNavActive)"
          />
        </li>
      </template>

      <template #navbar="{ toggleVerticalOverlayNavActive }">
        <div
          class="d-flex h-100 align-center"
          :class="xs ? 'ga-1' : 'ga-2'"
        >
          <IconButton
            class="d-lg-none"
            label="Show files"
            icon="mdi-menu"
            @click="toggleVerticalOverlayNavActive(true)"
          />
          <div
            class="doc-path text-truncate"
            :title="doc.path"
          >
            {{ doc.path }}
          </div>
          <!-- A dot on phones, where the word does not fit. -->
          <span
            v-if="dirty && xs"
            class="d-flex flex-shrink-0"
            role="img"
            aria-label="Unsaved"
            title="Unsaved"
          >
            <VIcon
              icon="mdi-circle"
              color="warning"
              size="10"
            />
          </span>
          <VChip
            v-else-if="dirty"
            color="warning"
            size="small"
          >
            Unsaved
          </VChip>
          <VSpacer />
          <!-- The update listener makes the toggle follow doc.mode only. -->
          <VBtnToggle
            v-if="doc.editing && !diagramKind && !historyOpen && !siteOpen"
            :model-value="doc.mode"
            density="compact"
            variant="outlined"
            color="primary"
            class="flex-shrink-0"
            mandatory
            @update:model-value="switchMode"
          >
            <VBtn
              value="rich"
              size="small"
            >
              Rich
            </VBtn>
            <VBtn
              value="source"
              size="small"
            >
              Source
            </VBtn>
          </VBtnToggle>
          <IconButton
            v-if="(doc.editing || dirty) && !historyOpen && !siteOpen"
            label="Save (Ctrl+S)"
            icon="mdi-content-save-outline"
            :disabled="!dirty || doc.saving"
            :disabled-reason="doc.saving ? 'Saving' : 'No changes to save'"
            :loading="doc.saving"
            @click="trySave"
          />
          <IconButton
            v-if="doc.editing && !historyOpen && !siteOpen"
            label="View"
            icon="mdi-eye-outline"
            :disabled="doc.saving"
            disabled-reason="Saving"
            @click="view"
          />
          <VBtn
            v-else-if="doc.path && !historyOpen && !siteOpen"
            size="small"
            prepend-icon="mdi-pencil-outline"
            class="flex-shrink-0"
            @click="edit"
          >
            Edit
          </VBtn>
          <!-- A button that only opens a menu needs no tooltip. -->
          <VBtn
            icon="mdi-dots-vertical"
            color="default"
            size="small"
            class="flex-shrink-0"
            aria-label="More actions"
          >
            <VIcon icon="mdi-dots-vertical" />
            <VMenu activator="parent">
              <VList>
                <VListItem
                  v-for="item in menu"
                  :key="item.title"
                  :title="item.title"
                  :disabled="item.disabled"
                  @click="item.run"
                >
                  <template #prepend>
                    <VIcon
                      :icon="item.icon"
                      :color="item.color"
                    />
                  </template>
                </VListItem>
              </VList>
            </VMenu>
          </VBtn>
        </div>
      </template>

      <h1 class="visually-hidden">
        {{ siteOpen ? 'Static site' : doc.path || 'verso' }}
      </h1>

      <SiteView
        v-if="siteUsed"
        v-show="siteOpen"
        :open="siteOpen"
        :nodes="tree?.children ?? []"
        @close="siteOpen = false"
        @built="loadTree"
      />
      <div v-show="!siteOpen">
        <CommentList
          v-if="comments.list.value.length && !historyOpen"
          :comments="comments.list.value"
          @resolve="comments.resolve"
          @show="stopRevealing = showHeading($event.heading, 0)"
        />
        <ChangesView
          v-if="unseen && !historyOpen"
          :path="doc.path"
          :before="doc.seen"
          :after="onDisk"
          :held="!!doc.disk"
          :declined="!!doc.disk && doc.disk.version === doc.declined"
          :editing="doc.editing"
          :since="doc.seenFrom"
          :undoable="!dirty && !doc.disk && !doc.saving"
          @undo="undoChange"
          @replaces="changesReplace = $event"
          @seen="markSeen"
          @load="acceptDisk"
          @keep="keepMine"
        />
        <p
          v-if="!doc.path"
          class="text-center text-medium-emphasis mt-16"
        >
          Choose a file to start editing.
        </p>
        <HistoryView
          v-else-if="historyOpen"
          :path="doc.path"
          :disk-version="doc.version"
          @close="historyOpen = false"
        />
        <VCard
          v-else-if="!doc.editing"
          v-show="!changesReplace"
        >
          <DiagramView
            v-if="diagramKind"
            :key="doc.path"
            :content="doc.draft"
            :kind="diagramKind"
            :path="doc.path"
          />
          <MarkdownView
            v-else
            :content="doc.draft"
            :doc-path="doc.path"
            :commentable="comments.enabled.value"
            :comments="comments.counts.value"
            @open="openFile"
            @comment="askComment"
          />
        </VCard>
        <template v-else>
          <VAlert
            v-if="doc.loss && doc.mode === 'source'"
            type="info"
            variant="tonal"
            class="mb-4"
            :text="`Opened as source text to protect this file. ${lossText[doc.loss]}`"
          />
          <VAlert
            v-if="doc.front && doc.mode === 'rich'"
            type="info"
            variant="tonal"
            density="compact"
            class="mb-4"
            text="This file has frontmatter. It is kept as it is; switch to Source to edit it."
          />
          <VCard class="editor-card">
            <RichEditor
              v-if="doc.mode === 'rich'"
              :key="doc.revision"
              ref="richEditor"
              :content="richBody"
              :doc-path="doc.path"
              @dirty="doc.richDirty = $event"
            />
            <textarea
              v-else
              v-model="doc.draft"
              class="source-editor"
              :class="{ 'source-editor-diagram': diagramKind }"
              :aria-label="diagramKind ? 'Diagram source' : 'Markdown source'"
              :placeholder="example"
              spellcheck="false"
            />
          </VCard>
          <VCard
            v-if="diagramKind"
            class="mt-4"
          >
            <DiagramView
              :key="doc.path"
              :content="doc.draft"
              :kind="diagramKind"
              :path="doc.path"
              live
            />
          </VCard>
        </template>
      </div>
    </VerticalNavLayout>

    <VDialog
      :model-value="signedOut && !!tree"
      max-width="520"
      aria-label="Sign in again"
      persistent
    >
      <VCard title="Sign in again">
        <VCardText
          v-if="dirty"
          class="pb-0"
        >
          Your unsaved changes are still here.
        </VCardText>
        <SignInForm @signed-in="signedIn">
          <VBtn @click="signedOut = false">
            Back to my text
          </VBtn>
        </SignInForm>
      </VCard>
    </VDialog>
    <VSnackbar
      :model-value="!!notice"
      timeout="6000"
      @update:model-value="notice = ''"
    >
      {{ notice }}
    </VSnackbar>
    <NewFileDialog
      v-bind="newFile"
      @create="createFile"
      @close="newFile.open = false"
      @edited="newFile.error = ''"
    />
    <CommentsDialog
      :open="allComments"
      :comments="comments.all.value"
      @resolve="comments.resolve"
      @show="showComment"
      @close="allComments = false"
    />

    <CommentDialog
      v-bind="commenting"
      :comments="onTarget"
      @resolve="comments.resolve"
      @add="addComment"
      @close="commenting.target = null"
    />
    <ChoiceDialog
      :question="question"
      @answer="answer"
    />
    <VSnackbar
      :model-value="!!message"
      color="error"
      timeout="6000"
      @update:model-value="message = ''"
    >
      {{ message }}
    </VSnackbar>
  </VApp>
</template>
