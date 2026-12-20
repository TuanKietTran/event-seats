<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, useId, watch } from "vue";

const props = defineProps<{
  open: boolean;
  title: string;
  subtitle?: string;
  subtitleMono?: boolean;
}>();

const emit = defineEmits<{
  close: [];
}>();

const titleId = useId();
const panelRef = ref<HTMLElement | null>(null);
const closeBtnRef = ref<HTMLButtonElement | null>(null);

const isDragging = ref(false);
const dragY = ref(0);
let activePointerId: number | null = null;
let startY = 0;
let startTime = 0;

let openerEl: HTMLElement | null = null;
let previousOverflow = "";
let scrollLocked = false;

const panelStyle = computed(() => {
  if (dragY.value > 0) {
    return { transform: `translateY(${dragY.value}px)` };
  }
  return undefined;
});

function getFocusableElements(): HTMLElement[] {
  if (!panelRef.value) return [];
  const selector = [
    "a[href]",
    "button:not(:disabled)",
    "input:not(:disabled)",
    "select:not(:disabled)",
    "textarea:not(:disabled)",
    '[tabindex]:not([tabindex="-1"])',
  ].join(",");
  return Array.from(panelRef.value.querySelectorAll<HTMLElement>(selector)).filter(
    (el) => el.offsetParent !== null || el === document.activeElement,
  );
}

function lockScroll() {
  if (scrollLocked) return;
  previousOverflow = document.documentElement.style.overflow;
  document.documentElement.style.overflow = "hidden";
  scrollLocked = true;
}

function unlockScroll() {
  if (!scrollLocked) return;
  document.documentElement.style.overflow = previousOverflow;
  scrollLocked = false;
}

function handleKeydown(e: KeyboardEvent) {
  if (!props.open) return;

  if (e.key === "Escape") {
    e.preventDefault();
    emit("close");
    return;
  }

  if (e.key === "Tab") {
    const focusables = getFocusableElements();
    if (focusables.length === 0) {
      e.preventDefault();
      return;
    }
    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    const active = document.activeElement as HTMLElement | null;

    if (e.shiftKey) {
      if (!active || active === first || !panelRef.value?.contains(active)) {
        e.preventDefault();
        last.focus();
      }
    } else if (!active || active === last || !panelRef.value?.contains(active)) {
      e.preventDefault();
      first.focus();
    }
  }
}

function onPointerDown(e: PointerEvent) {
  if (window.matchMedia("(min-width: 960px)").matches) return;
  if (e.button !== 0) return;
  const target = e.target as HTMLElement | null;
  if (target?.closest(".sheet-close")) return;

  activePointerId = e.pointerId;
  startY = e.clientY;
  startTime = performance.now();
  isDragging.value = true;
  dragY.value = 0;

  try {
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  } catch {
    // Ignore if pointer capture is unavailable.
  }
}

function onPointerMove(e: PointerEvent) {
  if (!isDragging.value || e.pointerId !== activePointerId) return;
  dragY.value = Math.max(0, e.clientY - startY);
}

function finishDrag(e: PointerEvent, allowClose: boolean) {
  if (!isDragging.value || e.pointerId !== activePointerId) return;
  const currentEl = e.currentTarget as HTMLElement;
  if (currentEl.hasPointerCapture?.(e.pointerId)) {
    currentEl.releasePointerCapture(e.pointerId);
  }

  const elapsed = Math.max(1, performance.now() - startTime);
  const velocity = dragY.value / elapsed;
  const shouldClose =
    allowClose && (dragY.value > 80 || (velocity > 0.5 && dragY.value > 24));

  isDragging.value = false;
  activePointerId = null;

  if (shouldClose) {
    emit("close");
  }
  dragY.value = 0;
}

function onPointerUp(e: PointerEvent) {
  finishDrag(e, true);
}

function onPointerCancel(e: PointerEvent) {
  finishDrag(e, false);
}

watch(
  () => props.open,
  async (isOpen) => {
    if (isOpen) {
      openerEl =
        document.activeElement instanceof HTMLElement
          ? document.activeElement
          : null;
      lockScroll();
      window.addEventListener("keydown", handleKeydown);
      await nextTick();
      const firstInput = panelRef.value?.querySelector<HTMLInputElement>(
        "input:not(:disabled):not([type='hidden'])",
      );
      if (firstInput) {
        firstInput.focus();
      } else {
        closeBtnRef.value?.focus();
      }
    } else {
      unlockScroll();
      window.removeEventListener("keydown", handleKeydown);
      isDragging.value = false;
      dragY.value = 0;
      activePointerId = null;
      if (openerEl && openerEl.isConnected) {
        openerEl.focus();
      }
      openerEl = null;
    }
  },
);

onUnmounted(() => {
  unlockScroll();
  window.removeEventListener("keydown", handleKeydown);
});
</script>

<template>
  <Teleport to="body">
    <Transition name="sheet" :duration="{ enter: 240, leave: 240 }">
      <div v-if="open" class="sheet-root">
        <div class="sheet-scrim" aria-hidden="true" @click="emit('close')" />
        <div
          ref="panelRef"
          class="sheet-panel"
          :class="{ 'is-dragging': isDragging }"
          :style="panelStyle"
          role="dialog"
          aria-modal="true"
          :aria-labelledby="titleId"
        >
          <div
            class="sheet-drag-area"
            @pointerdown="onPointerDown"
            @pointermove="onPointerMove"
            @pointerup="onPointerUp"
            @pointercancel="onPointerCancel"
          >
            <div class="sheet-handle" aria-hidden="true" />
            <div class="sheet-header">
              <div class="sheet-titles">
                <h2 :id="titleId" class="sheet-title">{{ title }}</h2>
                <p
                  v-if="subtitle"
                  class="sheet-subtitle"
                  :class="{ mono: subtitleMono }"
                >
                  {{ subtitle }}
                </p>
              </div>
              <button
                ref="closeBtnRef"
                type="button"
                class="sheet-close"
                aria-label="Close"
                @click="emit('close')"
              >
                <svg
                  width="20"
                  height="20"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="1.5"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  aria-hidden="true"
                >
                  <path d="M18 6 6 18" />
                  <path d="m6 6 12 12" />
                </svg>
              </button>
            </div>
          </div>

          <div class="sheet-body">
            <slot />
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
