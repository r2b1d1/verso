<script setup>
import { computed, ref, watch } from 'vue'

const props = defineProps({
  kind: { type: String, default: null }, // 'link', 'image' or null when closed
  initial: { type: String, default: '' },
})

const emit = defineEmits(['apply', 'close'])

const url = ref('')
const text = ref('')

watch(() => props.kind, kind => {
  if (kind) {
    url.value = props.initial
    text.value = ''
  }
})

// Addresses that could run code are refused.
const problem = computed(() => /^\s*(javascript|vbscript|data|file):/i.test(url.value ?? '') ? 'This kind of address is not allowed.' : '')
const canApply = computed(() => !problem.value && (props.kind === 'link' || !!url.value?.trim()))

function apply() {
  if (!canApply.value)
    return
  emit('apply', { url: (url.value ?? '').trim(), text: text.value })
  emit('close')
}
</script>

<template>
  <VDialog
    :model-value="!!kind"
    max-width="480"
    :aria-label="kind === 'image' ? 'Insert image' : 'Link'"
    @update:model-value="$emit('close')"
  >
    <VCard :title="kind === 'image' ? 'Insert image' : 'Link'">
      <VForm @submit.prevent="apply">
        <VCardText class="d-flex flex-column ga-4">
          <VTextField
            v-model="url"
            :label="kind === 'image' ? 'Address or relative path' : 'Address'"
            :hint="kind === 'link' ? 'Leave empty to remove the link.' : 'A .mmd or .puml file is drawn as a diagram.'"
            :error-messages="problem"
            autofocus
          />
          <VTextField
            v-if="kind === 'image'"
            v-model="text"
            label="Description"
          />
        </VCardText>
        <VCardActions>
          <VSpacer />
          <VBtn
            @click="$emit('close')"
          >
            Cancel
          </VBtn>
          <VBtn
            type="submit"
            :disabled="!canApply"
          >
            Apply
          </VBtn>
        </VCardActions>
      </VForm>
    </VCard>
  </VDialog>
</template>
