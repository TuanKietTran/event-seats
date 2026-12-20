<script setup lang="ts">
import type { PublicRegistration } from "../../registrations/types";

defineProps<{
  entries: PublicRegistration[];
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
      <div
        v-for="(reg, idx) in entries"
        :key="`wait-${idx}`"
        class="waitlist-row"
        role="img"
        :aria-label="`Waitlist position ${reg.waitlist_position ?? idx + 1}`"
      >
        <span class="keycap mono" aria-hidden="true">
          {{ reg.waitlist_position ?? idx + 1 }}
        </span>
        <span class="waitlist-row-text">
          <span class="waitlist-row-name">On the waitlist</span>
        </span>
      </div>
    </div>
  </section>
</template>
