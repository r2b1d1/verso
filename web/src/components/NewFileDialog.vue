<script setup>
import { computed, ref, watch } from 'vue'
import { newFilePath } from '@/editor/files'

const props = defineProps({
  open: { type: Boolean, default: false },
  folder: { type: String, default: '' }, // suggested, such as "guide/"
  error: { type: String, default: '' }, // why the server refused the last name
  busy: { type: Boolean, default: false },
})

const emit = defineEmits(['create', 'close', 'edited'])

const name = ref('')

watch(() => props.open, open => {
  if (open)
    name.value = props.folder
})

const path = computed(() => newFilePath(name.value))

function submit() {
  if (path.value && !props.busy)
    emit('create', path.value)
}
</script>

<template>
  <VDialog
    :model-value="open"
    max-width="520"
    aria-label="New file"
    @update:model-value="$emit('close')"
  >
    <VCard title="New file">
      <VForm @submit.prevent="submit">
        <VCardText>
          <VTextField
            v-model="name"
            label="File name"
            :hint="path ? `Creates ${path}` : 'Such as notes/ideas, or notes/flow.mmd or .puml for a diagram. Folders are created as needed.'"
            :error-messages="error"
            persistent-hint
            autofocus
            @update:model-value="$emit('edited')"
          />
        </VCardText>
        <VCardActions>
          <VSpacer />
          <VBtn @click="$emit('close')">
            Cancel
          </VBtn>
          <VBtn
            type="submit"
            :disabled="!path || busy"
            :loading="busy"
          >
            Create
          </VBtn>
        </VCardActions>
      </VForm>
    </VCard>
  </VDialog>
</template>
