<!-- A question with a few answers. Closing it counts as "cancel". -->
<script setup>
defineProps({
  question: { type: Object, default: null }, // {title, text, choices: [{key, label, color}]}
})

defineEmits(['answer'])
</script>

<template>
  <VDialog
    :model-value="!!question"
    max-width="520"
    :aria-label="question?.title"
    @update:model-value="$emit('answer', 'cancel')"
  >
    <VCard
      v-if="question"
      :title="question.title"
    >
      <VCardText>{{ question.text }}</VCardText>
      <VCardActions class="flex-wrap">
        <VSpacer />
        <VBtn
          @click="$emit('answer', 'cancel')"
        >
          Cancel
        </VBtn>
        <VBtn
          v-for="choice in question.choices"
          :key="choice.key"
          :color="choice.color ?? 'primary'"
          @click="$emit('answer', choice.key)"
        >
          {{ choice.label }}
        </VBtn>
      </VCardActions>
    </VCard>
  </VDialog>
</template>
