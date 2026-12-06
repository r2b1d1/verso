<!-- Adapted from the Sneat admin template: no router, no built-in logo. -->
<script setup>
import { ref } from 'vue'
import { useDisplay } from 'vuetify'

defineProps({
  isOverlayNavActive: { type: Boolean, required: true },
  // Folded completely: only the header icon; the button on the edge opens it again.
  railed: { type: Boolean, default: false },
})

const { mdAndDown } = useDisplay()
const isScrolled = ref(false)
</script>

<template>
  <aside
    class="layout-vertical-nav"
    :class="{ 'visible': isOverlayNavActive, 'scrolled': isScrolled, 'overlay-nav': mdAndDown, 'railed': railed }"
  >
    <div class="nav-header">
      <slot name="nav-header" />
    </div>
    <div class="vertical-nav-items-shadow" />
    <ul
      class="nav-items"
      @scroll="isScrolled = $event.target.scrollTop > 0"
    >
      <slot v-if="!railed" />
    </ul>
    <slot name="edge" />
  </aside>
</template>

<style lang="scss">
@use "@configured-variables" as variables;
@use "@layouts/styles/mixins";

// 👉 Vertical Nav
.layout-vertical-nav {
  position: fixed;
  z-index: variables.$layout-vertical-nav-z-index;
  display: flex;
  flex-direction: column;
  border-inline-end: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  block-size: 100%;
  inline-size: var(--verso-nav-width, #{variables.$layout-vertical-nav-width});
  inset-block-start: 0;
  inset-inline-start: 0;
  transition: inline-size 0.25s ease-in-out, box-shadow 0.25s ease-in-out;
  will-change: transform, inline-size;

  .nav-header {
    display: flex;
    align-items: center;

    .header-action {
      cursor: pointer;

      @at-root {
        #{variables.$selector-vertical-nav-mini} .nav-header .header-action {
          &.nav-pin,
          &.nav-unpin {
            display: none !important;
          }
        }
      }
    }
  }

  .app-title-wrapper {
    margin-inline-end: auto;
  }

  .nav-items {
    block-size: 100%;
    overflow-y: auto;
    overscroll-behavior: contain;

    // ℹ️ We no loner needs this overflow styles as perfect scrollbar applies it
    // overflow-x: hidden;

    // // ℹ️ We used `overflow-y` instead of `overflow` to mitigate overflow x. Revert back if any issue found.
    // overflow-y: auto;
  }

  .nav-toggle {
    position: absolute;
    z-index: 2;
    inset-block-start: 32px;
    inset-inline-end: -12px;

    .v-btn {
      border: 0;
      background: rgb(var(--v-theme-primary));
      box-shadow: 0 0 0 4px rgb(var(--v-theme-background));
      color: rgb(var(--v-theme-on-primary));

      // The theme sizes icon buttons with more specific rules; this one must stay small
      // enough not to cover the logo or the filter box.
      block-size: 24px !important;
      inline-size: 24px !important;
    }
  }

  // In the rail the logo stays left of the button on the border.
  .layout-nav-type-vertical &.railed .nav-header {
    justify-content: flex-start;
    margin-inline: 0;
    padding-inline: 6px 0;
  }

  // The grab area on the edge, wider than the line it shows.
  .nav-resizer {
    position: absolute;
    z-index: 1;
    cursor: col-resize;
    inline-size: 8px;
    inset-block: 0;
    inset-inline-end: -4px;
    touch-action: none;

    &::after {
      position: absolute;
      background: rgb(var(--v-theme-primary));
      content: "";
      inline-size: 2px;
      inset-block: 0;
      inset-inline-start: 3px;
      opacity: 0;
      transition: opacity 0.15s;
    }

    &:hover::after,
    &:focus-visible::after,
    .layout-nav-resizing &::after {
      opacity: 1;
    }
  }

  .nav-item-title {
    overflow: hidden;
    margin-inline-end: auto;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  // 👉 Collapsed
  .layout-vertical-nav-collapsed & {
    &:not(.hovered) {
      inline-size: variables.$layout-vertical-nav-collapsed-width;
    }
  }
}

// Small screen vertical nav transition
@media (max-width: 1279px) {
  .layout-vertical-nav {
    &:not(.visible) {
      transform: translateX(-#{variables.$layout-vertical-nav-width});

      @include mixins.rtl {
        transform: translateX(variables.$layout-vertical-nav-width);
      }
    }

    transition: transform 0.25s ease-in-out;
  }
}
</style>
