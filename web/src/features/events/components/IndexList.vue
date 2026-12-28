<script setup lang="ts">
import { computed } from "vue";
import { dateParts } from "../dates";
import { leftLabel, sectionsOf } from "../facts";
import type { EventSummary } from "../types";

// Titles set large, with every date of a series under its name.
const props = defineProps<{
  events: EventSummary[];
  selectedEventId: number | null;
  loading: boolean;
}>();

const emit = defineEmits<{
  select: [eventId: number];
}>();

const sections = computed(() =>
  sectionsOf(props.events).map((s) => {
    const groups = new Map<string, EventSummary[]>();
    for (const ev of s.events) {
      const name = ev.series || ev.title;
      groups.set(name, [...(groups.get(name) ?? []), ev]);
    }
    return { past: s.past, groups: [...groups] };
  }),
);

function dateOf(ev: EventSummary): string {
  const at = dateParts(ev.starts_at);
  return `${at.weekday} ${at.day} ${at.month}, ${at.time}`;
}
</script>

<template>
  <div class="index">
    <p v-if="events.length === 0" class="empty-line">
      {{ loading ? "Loading events" : "No events yet" }}
    </p>
    <component
      :is="section.past ? 'details' : 'div'"
      v-for="section in sections"
      :key="String(section.past)"
    >
      <summary v-if="section.past" class="agenda-past">Past events</summary>
      <section v-for="[name, dates] in section.groups" :key="name" class="index-group">
        <h3
          class="index-name"
          :class="{ 'is-current': dates.some((e) => e.id === selectedEventId) }"
        >
          {{ name }}
        </h3>
        <ul class="index-dates">
          <li v-for="ev in dates" :key="ev.id">
            <button
              type="button"
              class="index-date"
              :aria-current="ev.id === selectedEventId ? 'true' : undefined"
              :aria-label="`${ev.title}, ${dateOf(ev)}`"
              @click="emit('select', ev.id)"
            >
              <span>{{ dateOf(ev) }}</span>
              <span v-if="ev.venue" class="agenda-meta">{{ ev.venue }}</span>
              <span class="agenda-meta">{{ leftLabel(ev) }}</span>
            </button>
          </li>
        </ul>
      </section>
    </component>
  </div>
</template>
