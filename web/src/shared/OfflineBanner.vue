<script setup lang="ts">
import { computed } from "vue";
import {
  dismissOfflineBanner,
  offlineBannerVisible,
  savedDataAt,
} from "./offline";

defineProps<{
  variant?: "admin";
}>();

const message = computed(() => {
  if (savedDataAt.value === null) {
    return "Server unreachable. Nothing saved to show yet.";
  }
  const when = new Date(savedDataAt.value).toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });
  return `Server unreachable. Showing saved data from ${when}; it may be out of date.`;
});
</script>

<template>
  <div
    v-if="offlineBannerVisible"
    class="offline-banner"
    :class="{ 'adm-offline-banner': variant === 'admin' }"
    role="status"
    aria-live="polite"
  >
    <span class="status-dot-err" aria-hidden="true" />
    <span class="offline-banner-text">{{ message }}</span>
    <button
      type="button"
      class="offline-banner-dismiss"
      aria-label="Dismiss"
      @click="dismissOfflineBanner"
    >
      <svg
        width="14"
        height="14"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-linecap="round"
        aria-hidden="true"
      >
        <path d="M18 6 6 18" />
        <path d="m6 6 12 12" />
      </svg>
    </button>
  </div>
</template>
