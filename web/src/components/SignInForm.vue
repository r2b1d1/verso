<!-- Signs in again without leaving the page, so that unsaved work stays. -->
<script setup>
import { ref } from 'vue'
import { api } from '@/api'
import { readCode } from '@/editor/session'
import { signInText } from '@/messages'

const emit = defineEmits(['signed-in'])

const address = ref('')
const problem = ref('')
const busy = ref(false)

async function attempt(action) {
  busy.value = true
  problem.value = ''
  try {
    await action()
    address.value = ''
    emit('signed-in')
  }
  catch (error) {
    problem.value = signInText[error.key] ?? signInText.internal
  }
  finally {
    busy.value = false
  }
}

function submit() {
  const found = readCode(address.value, window.location.origin)
  if (found.problem)
    problem.value = signInText[found.problem]
  else
    attempt(() => api.signIn(found.code))
}

// Signing in from another tab sets the same cookie.
const retry = () => attempt(() => api.getTree())
</script>

<template>
  <VForm @submit.prevent="submit">
    <VCardText>
      <p class="mb-4">
        Paste the address mdtap printed when it started. Each address signs in one browser, once.
      </p>
      <VTextField
        v-model="address"
        label="Address from mdtap"
        :error-messages="problem"
        autocomplete="off"
        spellcheck="false"
        autofocus
        @update:model-value="problem = ''"
      />
    </VCardText>
    <VCardActions class="flex-wrap">
      <slot />
      <VSpacer />
      <VBtn
        :disabled="busy"
        @click="retry"
      >
        Try again
      </VBtn>
      <VBtn
        type="submit"
        :disabled="!address?.trim() || busy"
        :loading="busy"
      >
        Sign in
      </VBtn>
    </VCardActions>
  </VForm>
</template>
