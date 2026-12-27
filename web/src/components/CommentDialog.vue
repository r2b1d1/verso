<script setup>
import { ref, watch } from 'vue'
import CommentList from '@/components/CommentList.vue'

const props = defineProps({
  target: { type: Object, default: null }, // { heading, title }, or null when closed
  error: { type: String, default: '' },
  busy: { type: Boolean, default: false },
  comments: { type: Array, default: () => [] }, // those already there
})

const emit = defineEmits(['add', 'resolve', 'close'])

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
    emit('add', text.value, () => { text.value = '' })
}
</script>

<template>
  <VDialog
    :model-value="!!target"
    max-width="600"
    aria-label="Comments"
    scrollable
    @update:model-value="$emit('close')"
  >
    <VCard :title="target?.title ? `Comments on “${target.title}”` : 'Comments on this file'">
      <VForm @submit.prevent="submit">
        <VCardText>
          <CommentList
            v-if="comments.length"
            :comments="comments"
            bare
            @resolve="id => emit('resolve', id)"
          />
          <VTextarea
            v-model="text"
            :label="comments.length ? 'New comment' : 'Comment'"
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
            Close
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
