<script setup lang="ts">
import { ref } from "vue";
import type { PublicRegistration } from "../../registrations/types";
import type { EventSummary } from "../types";
import CapacityMeter from "./CapacityMeter.vue";

defineProps<{
  event: EventSummary;
  confirmed: PublicRegistration[];
  waitlisted: PublicRegistration[];
}>();

const tab = ref<"confirmed" | "waitlist">("confirmed");

function switchTab(next: "confirmed" | "waitlist") {
  tab.value = next;
}
</script>

<template>
  <section class="general-section" aria-label="Places">
    <CapacityMeter
      :confirmed-count="confirmed.length"
      :capacity="event.capacity"
      :waitlisted-count="event.waitlisted_count"
    />

    <div class="seg-tabs" role="tablist" aria-label="Registration lists">
      <button
        type="button"
        role="tab"
        class="seg-tab"
        :class="{ 'is-selected': tab === 'confirmed' }"
        :aria-selected="tab === 'confirmed' ? 'true' : 'false'"
        @click="switchTab('confirmed')"
      >
        <span>Confirmed</span>
        <span class="seg-count mono">{{ confirmed.length }}</span>
      </button>
      <button
        type="button"
        role="tab"
        class="seg-tab"
        :class="{ 'is-selected': tab === 'waitlist' }"
        :aria-selected="tab === 'waitlist' ? 'true' : 'false'"
        @click="switchTab('waitlist')"
      >
        <span>Waitlist</span>
        <span class="seg-count mono">{{ event.waitlisted_count }}</span>
      </button>
    </div>

    <div v-if="tab === 'confirmed'" class="people-list">
      <div
        v-for="(_reg, idx) in confirmed"
        :key="`place-${idx}`"
        class="waitlist-row"
        role="img"
        :aria-label="`Place ${idx + 1}, taken`"
      >
        <span class="keycap keycap-place mono" aria-hidden="true">
          {{ idx + 1 }}
        </span>
        <span class="waitlist-row-text">
          <span class="waitlist-row-name">Place taken</span>
        </span>
      </div>

      <p v-if="confirmed.length === 0" class="empty-line">
        No confirmed places yet
      </p>
    </div>

    <template v-else>
      <div class="people-list">
        <div
          v-for="(reg, idx) in waitlisted"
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

        <p v-if="waitlisted.length === 0" class="empty-line">
          Nobody on the waitlist
        </p>
      </div>

      <p v-if="waitlisted.length > 0" class="general-promote-note">
        You move up when a place opens
      </p>
    </template>
  </section>
</template>