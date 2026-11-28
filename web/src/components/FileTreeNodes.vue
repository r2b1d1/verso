<script setup>
defineProps({
  nodes: { type: Array, required: true },
  active: { type: String, required: true },
  expanded: { type: Set, required: true },
})

defineEmits(['open', 'toggle'])
</script>

<template>
  <ul class="file-tree">
    <li
      v-for="node in nodes"
      :key="node.path"
    >
      <button
        type="button"
        class="file-tree-item"
        :class="{ active: node.path === active }"
        :title="node.path"
        :aria-expanded="node.dir ? expanded.has(node.path) : undefined"
        :aria-current="node.path === active || undefined"
        @click="$emit(node.dir ? 'toggle' : 'open', node.path)"
      >
        <VIcon
          :icon="!node.dir ? 'mdi-language-markdown-outline' : expanded.has(node.path) ? 'mdi-folder-open-outline' : 'mdi-folder-outline'"
          size="18"
        />
        <span class="file-tree-name">{{ node.label ?? node.name }}</span>
      </button>
      <FileTreeNodes
        v-if="node.dir && expanded.has(node.path)"
        :nodes="node.children"
        :active="active"
        :expanded="expanded"
        @open="$emit('open', $event)"
        @toggle="$emit('toggle', $event)"
      />
    </li>
  </ul>
</template>
