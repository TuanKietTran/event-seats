<script setup lang="ts">
import { computed } from "vue";
import { dateParts } from "../dates";
import { leftLabel, sectionsOf } from "../facts";
import type { EventSummary } from "../types";

// Like the board in a station hall: one line per event.
const props = defineProps<{
  events: EventSummary[];
  selectedEventId: number | null;
  loading: boolean;
}>();

const emit = defineEmits<{
  select: [eventId: number];
}>();

const sections = computed(() =>
  sectionsOf(props.events).map((s) => ({
    past: s.past,
    rows: s.events.map((ev) => ({ ev, at: dateParts(ev.starts_at) })),
  })),
);
</script>

<template>
  <div class="board">
    <p v-if="events.length === 0" class="empty-line">
      {{ loading ? "Loading events" : "No events yet" }}
    </p>
    <component
      :is="section.past ? 'details' : 'div'"
      v-for="section in sections"
      :key="String(section.past)"
    >
      <summary v-if="section.past" class="agenda-past">Past events</summary>
      <ul class="board-rows">
        <li v-for="{ ev, at } in section.rows" :key="ev.id">
          <button
            type="button"
            class="board-row mono"
            :aria-current="ev.id === selectedEventId ? 'true' : undefined"
            @click="emit('select', ev.id)"
          >
            <span class="board-date">{{ at.day }} {{ at.month }}</span>
            <span class="board-time">{{ at.time }}</span>
            <span class="board-title">{{ ev.title }}</span>
            <span class="board-venue">{{ ev.venue }}</span>
            <span
              class="board-left"
              :class="{ 'is-open': !ev.is_past && ev.confirmed_count < ev.capacity }"
            >{{ ev.is_past ? "Past" : leftLabel(ev) }}</span>
          </button>
        </li>
      </ul>
    </component>
  </div>
</template>
