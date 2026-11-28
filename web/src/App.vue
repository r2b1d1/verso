<script setup>
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useTheme } from 'vuetify'
import VerticalNavLayout from '@layouts/components/VerticalNavLayout.vue'
import { api } from '@/api'
import ChoiceDialog from '@/components/ChoiceDialog.vue'
import FileTree from '@/components/FileTree.vue'
import IconButton from '@/components/IconButton.vue'
import MarkdownView from '@/components/MarkdownView.vue'
import RichEditor from '@/components/RichEditor.vue'
import { useDocument } from '@/composables/useDocument'
import { setDiagramTheme } from '@/editor/diagrams'
import { splitDocument } from '@/editor/markdown'
import { errorText, lossText } from '@/messages'
import { rememberTheme } from '@/plugins/vuetify'

const theme = useTheme()
const { doc, dirty, richEditor, open, edit, view, save, overwrite, toSource, toRich } = useDocument(api)

const tree = shallowRef(null)
const signedOut = ref(false)
const loading = ref(false)
const message = ref('')
const question = shallowRef(null)
let resolveQuestion

const richBody = computed(() => splitDocument(doc.richBase).body)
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
    document.title = `${tree.value.name} - mdtap`
  }
  catch (error) {
    report(error)
  }
  finally {
    loading.value = false
  }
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
    `${doc.path} was changed outside mdtap since you opened it.`,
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

async function switchMode(mode) {
  if (mode === 'source')
    return toSource()
  if (toRich())
    return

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
    if (!question.value)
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

  const code = new URLSearchParams(window.location.hash.slice(1)).get('code')
  if (code) {
    // Take the code out of the address bar and history at once.
    window.history.replaceState(null, '', window.location.pathname)
    // A used code is fine if the cookie from the first visit is still there.
    await api.signIn(code).catch(() => {})
  }
  await loadTree()
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('beforeunload', onBeforeUnload)
})
</script>

<template>
  <VApp>
    <VMain v-if="signedOut">
      <VCard
        class="mx-auto mt-16"
        max-width="520"
        title="Not signed in"
      >
        <VCardText>
          Stop mdtap and start it again, then use the address it prints. Each address signs in one browser, once.
        </VCardText>
      </VCard>
    </VMain>

    <VerticalNavLayout v-else>
      <template #vertical-nav-header="{ toggleIsOverlayNavActive }">
        <span
          class="app-name"
          :title="tree?.name"
        >{{ tree?.name ?? 'mdtap' }}</span>
        <IconButton
          label="Refresh files"
          icon="mdi-refresh"
          :loading="loading"
          @click="loadTree"
        />
        <IconButton
          class="d-lg-none"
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
            text="This folder is very large, so not every file is listed. Start mdtap in a smaller folder."
          />
          <p
            v-if="!tree.children.length"
            class="px-5 text-medium-emphasis"
          >
            No markdown files here.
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
        <div class="d-flex h-100 align-center ga-2">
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
          <VChip
            v-if="dirty"
            color="warning"
            size="small"
          >
            Unsaved
          </VChip>
          <VSpacer />
          <!-- The update listener makes the toggle follow doc.mode only. -->
          <VBtnToggle
            v-if="doc.editing"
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
            v-if="doc.editing || dirty"
            label="Save (Ctrl+S)"
            icon="mdi-content-save-outline"
            :disabled="!dirty || doc.saving"
            :disabled-reason="doc.saving ? 'Saving' : 'No changes to save'"
            :loading="doc.saving"
            @click="trySave"
          />
          <IconButton
            v-if="doc.editing"
            label="View"
            icon="mdi-eye-outline"
            :disabled="doc.saving"
            disabled-reason="Saving"
            @click="view"
          />
          <VBtn
            v-else-if="doc.path"
            variant="elevated"
            size="small"
            prepend-icon="mdi-pencil-outline"
            class="flex-shrink-0"
            @click="edit"
          >
            Edit
          </VBtn>
          <IconButton
            :label="isDark ? 'Use light theme' : 'Use dark theme'"
            :icon="isDark ? 'mdi-weather-sunny' : 'mdi-weather-night'"
            @click="toggleTheme"
          />
        </div>
      </template>

      <p
        v-if="!doc.path"
        class="text-center text-medium-emphasis mt-16"
      >
        Choose a file to start editing.
      </p>
      <VCard v-else-if="!doc.editing">
        <MarkdownView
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
            aria-label="Markdown source"
            spellcheck="false"
          />
        </VCard>
      </template>
    </VerticalNavLayout>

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
