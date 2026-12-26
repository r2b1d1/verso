<script setup>
import { ref, watch } from 'vue'

const props = defineProps({
  target: { type: Object, default: null }, // { heading, title }, or null when closed
  error: { type: String, default: '' },
  busy: { type: Boolean, default: false },
})

const emit = defineEmits(['add', 'close'])

const text = ref('')

// What was typed stays until it is sent or another heading is chosen.
let about = ''
watch(() => props.target, (target) => {
  if (!target)
    return
  if (target.key !== about)
    text.value = ''
  about = target.key
})

function submit() {
  if (text.value.trim() && !props.busy)
    emit('add', text.value)
}
</script>

<template>
  <VDialog
    :model-value="!!target"
    max-width="600"
    aria-label="Comment"
    @update:model-value="$emit('close')"
  >
    <VCard :title="target?.title ? `Comment on “${target.title}”` : 'Comment on this file'">
      <VForm @submit.prevent="submit">
        <VCardText>
          <VTextarea
            v-model="text"
            label="Comment"
            hint="Kept by verso, not written into the file. An agent reads it with: verso --comments"
            persistent-hint
            :error-messages="error"
            maxlength="4000"
            rows="4"
            auto-grow
            autofocus
            @keydown.ctrl.enter="submit"
            @keydown.meta.enter="submit"
          />
        </VCardText>
        <VCardActions>
          <VSpacer />
          <VBtn @click="$emit('close')">
            Cancel
          </VBtn>
          <VBtn
            type="submit"
            :disabled="!text.trim() || busy"
            :loading="busy"
          >
            Comment
          </VBtn>
        </VCardActions>
      </VForm>
    </VCard>
  </VDialog>
</template>
