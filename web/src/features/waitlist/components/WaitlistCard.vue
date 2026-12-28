<script setup lang="ts">
import { computed } from "vue";
import type { PublicRegistration } from "../../registrations/types";

const props = defineProps<{
  entries: PublicRegistration[];
  /** People waiting per seat, when each seat has its own line. */
  seatWaits?: Record<string, number>;
}>();

const anySeat = computed(
  () =>
    props.entries.length -
    Object.values(props.seatWaits ?? {}).reduce((a, b) => a + b, 0),
);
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

    <div v-else-if="seatWaits" class="waitlist-list">
      <div v-for="(count, seat) in seatWaits" :key="seat" class="waitlist-row">
        <span class="keycap mono">{{ seat }}</span>
        <span class="waitlist-row-text">
          <span class="waitlist-row-name">{{ count }} waiting</span>
        </span>
      </div>
      <div v-if="anySeat > 0" class="waitlist-row">
        <span class="waitlist-row-text">
          <span class="waitlist-row-name">{{ anySeat }} waiting for any seat</span>
        </span>
      </div>
    </div>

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
