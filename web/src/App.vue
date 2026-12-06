<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import { useDisplay, useTheme } from 'vuetify'
import VerticalNavLayout from '@layouts/components/VerticalNavLayout.vue'
import { api } from '@/api'
import ChoiceDialog from '@/components/ChoiceDialog.vue'
import DiagramView from '@/components/DiagramView.vue'
import FileTree from '@/components/FileTree.vue'
import HistoryView from '@/components/HistoryView.vue'
import IconButton from '@/components/IconButton.vue'
import MarkdownView from '@/components/MarkdownView.vue'
import NewFileDialog from '@/components/NewFileDialog.vue'
import SignInForm from '@/components/SignInForm.vue'
import RichEditor from '@/components/RichEditor.vue'
import SiteView from '@/components/SiteView.vue'
import { useDocument } from '@/composables/useDocument'
import { diagramTemplates, setDiagramTheme } from '@/editor/diagrams'
import { drawAll, download, pdfName } from '@/editor/export'
import { diagramFileKind, folderOf } from '@/editor/files'
import { isFinal } from '@/editor/guard'
import { splitDocument } from '@/editor/markdown'
import { errorText, lossText } from '@/messages'
import { rememberTheme } from '@/plugins/vuetify'

const theme = useTheme()
// On a phone the top bar is short of room.
const { xs } = useDisplay()
const { doc, dirty, richEditor, text, open, close, edit, view, save, remove, overwrite, toSource, toRich } = useDocument(api)

const tree = shallowRef(null)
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
    document.title = `${tree.value.name} - verso`
  }
  catch (error) {
    report(error)
  }
  finally {
    loading.value = false
  }
}

// Reloads the list and the open file when it changed on disk. Unsaved changes are never dropped unasked.
async function refresh() {
  await loadTree()
  const { path } = doc
  if (!path)
    return
  try {
    const file = await api.getFile(path)
    if (doc.path !== path || file.version === doc.version)
      return
    if (dirty.value) {
      const choice = await ask(
        'File changed on disk',
        `${path} was changed outside verso. Reload it and discard your unsaved changes?`,
        [{ key: 'reload', label: 'Discard mine and reload', color: 'warning' }],
      )
      if (choice !== 'reload' || doc.path !== path)
        return
    }
    const wasEditing = doc.editing
    await open(path)
    if (wasEditing)
      edit()
  }
  catch (error) {
    if (error.key === 'not_found') {
      message.value = `${path} no longer exists on disk.`
      close()
    }
    else {
      report(error)
    }
  }
}

// The editor stays as it was: nothing typed is lost by signing in again.
async function signedIn() {
  signedOut.value = false
  message.value = ''
  await loadTree()
  if (dirty.value)
    notice.value = 'Signed in. Your changes are not saved yet.'
}

// An address pasted into this tab's address bar changes only the part after #,
// so the page is not loaded again. Returns true if it signed in.
async function useAddress() {
  const code = new URLSearchParams(window.location.hash.slice(1)).get('code')
  if (!code)
    return false
  // Take the code out of the address bar and history at once.
  window.history.replaceState(null, '', window.location.pathname)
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
}

// Saves, handling a file that changed on disk. Returns true once saved.
async function trySave() {
  try {
    return await save()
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
    await open(path)
    window.scrollTo(0, 0)
  }
  catch (error) {
    report(error)
  }
}

const newFile = reactive({ open: false, folder: '', error: '', busy: false })

function askNewFile() {
  Object.assign(newFile, { open: true, folder: folderOf(doc.path), error: '', busy: false })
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
  ...doc.path ? [{ title: 'Export as PDF', color: 'warning', icon: 'mdi-file-pdf-box', disabled: exporting.value, run: exportPdf }] : [],
  { title: siteOpen.value ? 'Hide static site' : 'Static site', color: 'info', icon: 'mdi-web', disabled: !tree.value, run: () => showSite(!siteOpen.value) },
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

function onBeforeUnload(event) {
  if (dirty.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}

onMounted(async () => {
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('beforeunload', onBeforeUnload)

  await useAddress()
  window.addEventListener('hashchange', onHashChange)
  await loadTree()
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('beforeunload', onBeforeUnload)
  window.removeEventListener('hashchange', onHashChange)
})
</script>

<template>
  <VApp>
    <!-- Before anything is loaded there is nothing to keep on screen. -->
    <VMain v-if="signedOut && !tree">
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

      <SiteView
        v-if="siteUsed"
        v-show="siteOpen"
        :open="siteOpen"
        :nodes="tree?.children ?? []"
        @close="siteOpen = false"
        @built="loadTree"
      />
      <div v-show="!siteOpen">
        <p
          v-if="!doc.path"
          class="text-center text-medium-emphasis mt-16"
        >
          Choose a file to start editing.
        </p>
        <HistoryView
          v-else-if="historyOpen"
          :path="doc.path"
          @close="historyOpen = false"
        />
        <VCard v-else-if="!doc.editing">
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
            @open="openFile"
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
