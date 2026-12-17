<!-- The one icon-only button: a label that is both tooltip and accessible name. -->
<script setup>
defineOptions({ inheritAttrs: false })

defineProps({
  label: { type: String, required: true },
  icon: { type: String, required: true },
  disabled: { type: Boolean, default: false },
  // Shown instead of the label to explain a disabled button.
  disabledReason: { type: String, default: '' },
  active: { type: Boolean, default: false },
  // The look when not active: outlined, or tonal for a quieter button in a dense list.
  variant: { type: String, default: 'outlined' },
})
</script>

<template>
  <!-- The wrapper keeps the tooltip working while the button is disabled. -->
  <span class="d-inline-flex">
    <VBtn
      v-bind="$attrs"
      :icon="icon"
      :disabled="disabled"
      :aria-label="label"
      :aria-pressed="active || undefined"
      :variant="active ? 'tonal' : variant"
      :color="active ? 'primary' : 'default'"
      size="small"
    />
    <VTooltip
      activator="parent"
      :aria-label="disabled && disabledReason ? disabledReason : label"
      location="bottom"
      open-delay="400"
    >
      {{ disabled && disabledReason ? disabledReason : label }}
    </VTooltip>
  </span>
</template>
