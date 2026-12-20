<script setup lang="ts">
import { ref } from "vue";
import type { Registration } from "../../registrations/types";
import type { EventSummary } from "../types";
import CapacityMeter from "./CapacityMeter.vue";

defineProps<{
  event: EventSummary;
  confirmed: Registration[];
  waitlisted: Registration[];
}>();

const emit = defineEmits<{
  select: [payload: { registration: Registration; isWaitlist: boolean }];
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
      <button
        v-for="(reg, idx) in confirmed"
        :key="reg.id"
        type="button"
        class="waitlist-row"
        :aria-label="`Place ${idx + 1}, ${reg.name}, confirmed. Manage`"
        @click="emit('select', { registration: reg, isWaitlist: false })"
      >
        <span class="keycap keycap-place mono" aria-hidden="true">
          {{ idx + 1 }}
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

      <p v-if="confirmed.length === 0" class="empty-line">
        No confirmed places yet
      </p>
    </div>

    <template v-else>
      <div class="people-list">
        <button
          v-for="reg in waitlisted"
          :key="reg.id"
          type="button"
          class="waitlist-row"
          :aria-label="`Waitlist position ${reg.waitlist_position ?? ''}, ${reg.name}. Manage`"
          @click="emit('select', { registration: reg, isWaitlist: true })"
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