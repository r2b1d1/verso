<!-- Adapted from the Sneat admin template: no router, no footer. -->
<script setup>
import { computed, reactive, ref } from 'vue'
import { useDisplay } from 'vuetify'
import VerticalNav from '@layouts/components/VerticalNav.vue'
import IconButton from '@/components/IconButton.vue'
import { clampWidth, defaultWidth, minWidth, railWidth, readSize, settle, writeSize } from '@/composables/navSize'

const isOverlayNavActive = ref(false)
const { mdAndDown } = useDisplay()

// The panel is resizable on wide screens only; below that it is an overlay.
const size = reactive(readSize(window.innerWidth))
const dragging = ref(false)
const navWidth = computed(() => size.railed ? railWidth : size.width)
const wrapperStyle = computed(() => mdAndDown.value ? undefined : { '--verso-nav-width': `${navWidth.value}px` })

function apply(next) {
  size.railed = next.railed
  if (next.width !== null)
    size.width = next.width
}

function startDrag(event) {
  dragging.value = true
  event.currentTarget.setPointerCapture(event.pointerId)
}

function drag(event) {
  if (dragging.value)
    apply(settle(event.clientX, window.innerWidth))
}

function endDrag() {
  if (!dragging.value)
    return
  dragging.value = false
  writeSize(size)
}

function nudge(delta) {
  // Growing from the rail opens it at the last width; shrinking past the minimum folds it.
  if (size.railed) {
    if (delta > 0)
      size.railed = false
  }
  else if (size.width + delta < minWidth) {
    size.railed = true
  }
  else {
    size.width = clampWidth(size.width + delta, window.innerWidth)
  }
  writeSize(size)
}

function onKeydown(event) {
  const step = event.shiftKey ? 64 : 16
  if (event.key === 'ArrowLeft')
    nudge(-step)
  else if (event.key === 'ArrowRight')
    nudge(step)
  else
    return
  event.preventDefault()
}

function reset() {
  apply({ railed: false, width: defaultWidth })
  writeSize(size)
}

// The button on the edge folds the panel into the rail and opens it again.
function toggleRail() {
  size.railed = !size.railed
  writeSize(size)
}

const toggleIsOverlayNavActive = value => {
  isOverlayNavActive.value = value ?? !isOverlayNavActive.value
}
</script>

<template>
  <div
    class="layout-wrapper layout-nav-type-vertical layout-navbar-sticky layout-content-width-fluid"
    :class="{ 'layout-overlay-nav': mdAndDown, 'layout-nav-resizing': dragging, 'layout-nav-rail': size.railed && !mdAndDown }"
    :style="wrapperStyle"
  >
    <VerticalNav
      :is-overlay-nav-active="isOverlayNavActive"
      :railed="size.railed && !mdAndDown"
    >
      <template #nav-header>
        <slot
          name="vertical-nav-header"
          :toggle-is-overlay-nav-active="toggleIsOverlayNavActive"
          :railed="size.railed && !mdAndDown"
        />
      </template>
      <slot
        name="vertical-nav-content"
        :toggle-is-overlay-nav-active="toggleIsOverlayNavActive"
      />
      <template #edge>
        <span
          v-if="!mdAndDown"
          class="nav-toggle"
        >
          <IconButton
            :label="size.railed ? 'Show files' : 'Hide files'"
            :icon="size.railed ? 'mdi-chevron-right' : 'mdi-chevron-left'"
            @click="toggleRail"
          />
        </span>
        <div
          v-if="!mdAndDown"
          class="nav-resizer"
          role="separator"
          aria-orientation="vertical"
          aria-label="Resize file list"
          :aria-valuenow="navWidth"
          :aria-valuemin="railWidth"
          aria-valuemax="720"
          tabindex="0"
          title="Drag to resize; double-click to reset"
          @pointerdown.prevent="startDrag"
          @pointermove="drag"
          @pointerup="endDrag"
          @pointercancel="endDrag"
          @keydown="onKeydown"
          @dblclick="reset"
        />
      </template>
    </VerticalNav>
    <div class="layout-content-wrapper">
      <header class="layout-navbar navbar-blur">
        <div class="navbar-content-container">
          <slot
            name="navbar"
            :toggle-vertical-overlay-nav-active="toggleIsOverlayNavActive"
          />
        </div>
      </header>
      <main class="layout-page-content">
        <div class="page-content-container">
          <slot />
        </div>
      </main>
    </div>
    <div
      class="layout-overlay"
      :class="{ visible: isOverlayNavActive }"
      @click="toggleIsOverlayNavActive(false)"
    />
  </div>
</template>

<style lang="scss">
@use "@configured-variables" as variables;
@use "@layouts/styles/placeholders";
@use "@layouts/styles/mixins";

.layout-wrapper.layout-nav-type-vertical {
  block-size: 100%;

  .layout-content-wrapper {
    display: flex;
    flex-direction: column;
    flex-grow: 1;
    min-block-size: 100dvh;
    transition: padding-inline-start 0.2s ease-in-out;
    will-change: padding-inline-start;

    @media screen and (min-width: 1280px) {
      padding-inline-start: var(--verso-nav-width, #{variables.$layout-vertical-nav-width});
    }
  }

  // No animation while the edge follows the pointer.
  &.layout-nav-resizing {
    user-select: none;

    .layout-content-wrapper,
    .layout-vertical-nav {
      transition: none;
    }
  }

  .layout-navbar {
    z-index: variables.$layout-vertical-nav-layout-navbar-z-index;

    .navbar-content-container {
      block-size: variables.$layout-vertical-nav-navbar-height;
    }

    @at-root {
      .layout-wrapper.layout-nav-type-vertical {
        .layout-navbar {
          @if variables.$layout-vertical-nav-navbar-is-contained {
            @include mixins.boxed-content;
          }

          // else
          @else {
            .navbar-content-container {
              @include mixins.boxed-content;
            }
          }
        }
      }
    }
  }

  &.layout-navbar-sticky .layout-navbar {
    @extend %layout-navbar-sticky;
  }

  &.layout-navbar-hidden .layout-navbar {
    @extend %layout-navbar-hidden;
  }

  // 👉 Layout overlay
  .layout-overlay {
    position: fixed;
    z-index: variables.$layout-overlay-z-index;
    background-color: rgb(0 0 0 / 60%);
    cursor: pointer;
    inset: 0;
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.25s ease-in-out;
    will-change: opacity;

    &.visible {
      opacity: 1;
      pointer-events: auto;
    }
  }

  // Adjust right column pl when vertical nav is collapsed
  &.layout-vertical-nav-collapsed .layout-content-wrapper {
    @media screen and (min-width: 1280px) {
      padding-inline-start: variables.$layout-vertical-nav-collapsed-width;
    }
  }

  // 👉 Content height fixed
  &.layout-content-height-fixed {
    .layout-content-wrapper {
      max-block-size: 100dvh;
    }

    .layout-page-content {
      display: flex;
      overflow: hidden;

      .page-content-container {
        inline-size: 100%;

        > :first-child {
          max-block-size: 100%;
          overflow-y: auto;
        }
      }
    }
  }
}
</style>
