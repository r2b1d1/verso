<!-- The open comments on every file. -->
<script setup>
import CommentList from '@/components/CommentList.vue'

defineProps({
  open: { type: Boolean, default: false },
  comments: { type: Array, required: true },
})

defineEmits(['resolve', 'show', 'close'])
</script>

<template>
  <VDialog
    :model-value="open"
    max-width="700"
    aria-label="All comments"
    scrollable
    @update:model-value="$emit('close')"
  >
    <VCard title="All comments">
      <VCardText>
        <CommentList
          v-if="comments.length"
          :comments="comments"
          files
          @resolve="id => $emit('resolve', id)"
          @show="comment => $emit('show', comment)"
        />
        <p v-else>
          No open comments.
        </p>
      </VCardText>
      <VCardActions>
        <VSpacer />
        <VBtn @click="$emit('close')">
          Close
        </VBtn>
      </VCardActions>
    </VCard>
  </VDialog>
</template>
