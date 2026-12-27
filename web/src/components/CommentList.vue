<!-- Open comments, with what each is on. Their text is shown as text only. -->
<script setup>
const props = defineProps({
  comments: { type: Array, required: true },
  files: { type: Boolean, default: false }, // name the file of each, when they are of several
  bare: { type: Boolean, default: false }, // only the texts, when all are on the place already named
})

defineEmits(['resolve', 'show'])

function where({ path, heading, title }) {
  const place = heading ? title || heading : 'The whole file'

  return props.files ? `${path}: ${place}` : place
}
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
            v-if="!bare && (files || comment.heading)"
            type="button"
            class="comment-heading-link text-title-small"
            @click="$emit('show', comment)"
          >
            {{ where(comment) }}
          </button>
          <div
            v-else-if="!bare"
            class="text-title-small"
          >
            {{ where(comment) }}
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
