<script setup lang="ts">
import type { Registration } from "../../registrations/types";

defineProps<{
  entries: Registration[];
}>();

const emit = defineEmits<{
  select: [registration: Registration];
}>();
</script>

<template>
  <section class="waitlist-section">
    <div class="section-heading-row">
      <h2 class="section-heading">Waitlist</h2>
      <span class="section-count mono">{{ entries.length }}</span>
    </div>

    <p v-if="entries.length === 0" class="empty-line">
      Nobody on the waitlist
    </p>

    <div v-else class="waitlist-list">
      <button
        v-for="reg in entries"
        :key="reg.id"
        type="button"
        class="waitlist-row"
        :aria-label="`Waitlist position ${reg.waitlist_position ?? ''}, ${reg.name}. Manage`"
        @click="emit('select', reg)"
      >
        <span class="keycap mono" aria-hidden="true">
          {{ reg.waitlist_position ?? "" }}
        </span>

        <span class="waitlist-row-text">
          <span class="waitlist-row-name">{{ reg.name }}</span>
          <span class="waitlist-row-email">{{ reg.email }}</span>
        </span>

        <svg
          class="waitlist-row-chevron"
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
      </button>
    </div>
  </section>
</template>
