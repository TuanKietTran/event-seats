<script setup lang="ts">
import { computed } from "vue";
import { dateParts } from "../dates";
import type { EventSummary } from "../types";

const props = defineProps<{
  events: EventSummary[];
  selectedEventId: number | null;
  loading: boolean;
}>();

const emit = defineEmits<{
  select: [eventId: number];
}>();

function group(events: EventSummary[]) {
  const months = new Map<string, { ev: EventSummary; at: ReturnType<typeof dateParts> }[]>();
  for (const ev of events) {
    const at = dateParts(ev.starts_at);
    const rows = months.get(at.monthYear) ?? [];
    rows.push({ ev, at });
    months.set(at.monthYear, rows);
  }
  return [...months];
}

const sections = computed(() =>
  [
    { past: false, months: group(props.events.filter((e) => !e.is_past)) },
    { past: true, months: group(props.events.filter((e) => e.is_past)) },
  ].filter((s) => s.months.length > 0),
);

function left(ev: EventSummary): string {
  if (ev.is_past) return "";
  const n = ev.capacity - ev.confirmed_count;
  if (n > 0) return `${n} left`;
  return ev.waitlisted_count > 0 ? `Full, ${ev.waitlisted_count} waiting` : "Full";
}
</script>

<template>
  <div class="agenda">
    <p v-if="events.length === 0" class="empty-line">
      {{ loading ? "Loading events" : "No events yet" }}
    </p>
    <component
      :is="section.past ? 'details' : 'div'"
      v-for="section in sections"
      :key="String(section.past)"
    >
      <summary v-if="section.past" class="agenda-past">Past events</summary>
      <section v-for="[month, rows] in section.months" :key="month" class="agenda-month">
        <h2 class="agenda-month-name">{{ month }}</h2>
        <ul class="agenda-rows">
          <li v-for="{ ev, at } in rows" :key="ev.id">
            <button
              type="button"
              class="agenda-row"
              :aria-current="ev.id === selectedEventId ? 'true' : undefined"
              @click="emit('select', ev.id)"
            >
              <span class="agenda-day">
                <span class="agenda-day-number">{{ at.day }}</span>
                <span class="agenda-meta">{{ at.weekday }}</span>
              </span>
              <span class="agenda-main">
                <span class="agenda-title">{{ ev.title }}</span>
                <span class="agenda-meta">
                  {{ at.time }}{{ ev.venue ? ` · ${ev.venue}` : "" }}
                </span>
              </span>
              <span class="agenda-meta agenda-left">{{ left(ev) }}</span>
            </button>
          </li>
        </ul>
      </section>
    </component>
  </div>
</template>
