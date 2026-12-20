<script setup lang="ts">
import { computed } from "vue";
import { serverUnreachable } from "../../../shared/offline";
import type { EventSummary } from "../types";

const props = defineProps<{
  event: EventSummary | null;
}>();

const emit = defineEmits<{
  openEvents: [];
  openSignup: [];
  openCreate: [];
}>();

const isFull = computed(() =>
  props.event ? props.event.confirmed_count >= props.event.capacity : false,
);

const ctaLabel = computed(() => {
  if (isFull.value) return "Join waitlist";
  return props.event?.kind === "general" ? "Reserve place" : "Reserve seat";
});

const showDesktopCta = computed(() =>
  Boolean(props.event && !props.event.is_past),
);
</script>

<template>
  <div
    class="action-dock"
    :class="{ 'action-dock-desktop-hidden': !showDesktopCta }"
  >
    <template v-if="event">
      <button
        type="button"
        class="dock-switcher"
        aria-label="Switch event"
        @click="emit('openEvents')"
      >
        <span
          class="seat-mark"
          :class="event.is_past ? 'seat-mark-past' : 'seat-mark-filled'"
          aria-hidden="true"
        />
        <span class="dock-switcher-text">
          <span class="dock-switcher-title">{{ event.title }}</span>
          <span class="dock-switcher-sub">
            <template v-if="event.is_past">Past</template>
            <template v-else>
              <span class="mono">{{ event.confirmed_count }}/{{ event.capacity }}</span>
              {{
                event.kind === "general"
                  ? "places"
                  : event.capacity === 1
                    ? "seat"
                    : "seats"
              }}<template
                v-if="event.waitlisted_count > 0"
              >
                · <span class="mono">{{ event.waitlisted_count }}</span> waiting
              </template>
            </template>
          </span>
        </span>
        <svg
          class="dock-switcher-chevron"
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
          <path d="m7 15 5 5 5-5" />
          <path d="m7 9 5-5 5 5" />
        </svg>
      </button>

      <button
        v-if="!event.is_past"
        type="button"
        class="btn-primary dock-cta"
        :disabled="serverUnreachable"
        @click="emit('openSignup')"
      >
        {{ ctaLabel }}
      </button>
    </template>

    <button
      v-else
      type="button"
      class="btn-primary dock-cta-full"
      @click="emit('openCreate')"
    >
      New event
    </button>
  </div>
</template>
