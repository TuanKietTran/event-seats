<script setup lang="ts">
import type { Registration } from "../types";

defineProps<{
  registrations: Registration[];
}>();
</script>

<template>
  <details v-if="registrations.length > 0" class="cancelled-details">
    <summary class="cancelled-summary">
      <svg
        class="cancelled-chevron"
        width="16"
        height="16"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="m9 18 6-6-6-6" />
      </svg>
      <span>
        Cancelled (<span class="mono">{{ registrations.length }}</span>)
      </span>
    </summary>

    <ul class="cancelled-list">
      <li v-for="reg in registrations" :key="reg.id" class="cancelled-row">
        <div class="cancelled-identity">
          <span class="cancelled-name">{{ reg.name }}</span>
          <span class="cancelled-email">{{ reg.email }}</span>
        </div>
        <span v-if="reg.status === 'rejected'" class="cancelled-meta mono">
          rejected
        </span>
      </li>
    </ul>
  </details>
</template>
