<!-- The open comments on the file, above it. Their text is shown as text only. -->
<script setup>
defineProps({
  comments: { type: Array, required: true },
})

defineEmits(['resolve', 'show'])
</script>

<template>
  <VCard
    class="comment-list mb-4"
    variant="outlined"
    role="region"
    aria-label="Comments"
  >
    <ul class="pa-0 ma-0">
      <li
        v-for="comment in comments"
        :key="comment.id"
        class="comment d-flex align-start ga-3 pa-3"
      >
        <VIcon icon="mdi-comment-text-outline" />
        <div class="flex-grow-1 min-w-0">
          <button
            v-if="comment.heading"
            type="button"
            class="comment-heading-link text-title-small"
            @click="$emit('show', comment.heading)"
          >
            {{ comment.title || comment.heading }}
          </button>
          <div
            v-else
            class="text-title-small"
          >
            The whole file
          </div>
          <div class="comment-text text-body-medium">
            {{ comment.text }}
          </div>
        </div>
        <VBtn
          size="small"
          variant="text"
          @click="$emit('resolve', comment.id)"
        >
          Resolve
        </VBtn>
      </li>
    </ul>
  </VCard>
</template>

<style lang="scss" scoped>
.comment-list ul {
  list-style: none;
}

.comment + .comment {
  border-block-start: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}

.comment-heading-link {
  cursor: pointer;
  text-align: start;
  text-decoration: underline;
}

.comment-text {
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
</style>
