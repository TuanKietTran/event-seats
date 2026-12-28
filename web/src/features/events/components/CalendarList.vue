<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { dateParts } from "../dates";
import { leftLabel } from "../facts";
import type { EventSummary } from "../types";

// A month at a time; the events of the chosen day are listed next to it.
const props = defineProps<{
  events: EventSummary[];
  selectedEventId: number | null;
  loading: boolean;
}>();

const emit = defineEmits<{
  select: [eventId: number];
}>();

const dayKey = (d: Date) => `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;

const byDay = computed(() => {
  const out = new Map<string, EventSummary[]>();
  for (const ev of props.events) {
    const key = dayKey(new Date(ev.starts_at));
    out.set(key, [...(out.get(key) ?? []), ev]);
  }
  return out;
});

const day = ref(new Date());
const month = ref(new Date());

function show(d: Date) {
  day.value = d;
  month.value = new Date(d.getFullYear(), d.getMonth(), 1);
}

const selected = computed(() =>
  props.events.find((e) => e.id === props.selectedEventId),
);
watch(
  () => selected.value?.id,
  () => selected.value && show(new Date(selected.value.starts_at)),
  { immediate: true },
);

function turn(by: number) {
  month.value = new Date(month.value.getFullYear(), month.value.getMonth() + by, 1);
}

const monthName = computed(() =>
  new Intl.DateTimeFormat(undefined, { month: "long", year: "numeric" }).format(month.value),
);

// 1 January 2024 was a Monday.
const weekdays = Array.from({ length: 7 }, (_, i) =>
  new Intl.DateTimeFormat(undefined, { weekday: "short" }).format(new Date(2024, 0, 1 + i)),
);

const cells = computed(() => {
  const first = month.value;
  const lead = (first.getDay() + 6) % 7;
  const days = new Date(first.getFullYear(), first.getMonth() + 1, 0).getDate();
  return Array.from({ length: lead + days }, (_, i) => {
    if (i < lead) return null;
    const date = new Date(first.getFullYear(), first.getMonth(), i - lead + 1);
    return { date, key: dayKey(date), count: byDay.value.get(dayKey(date))?.length ?? 0 };
  });
});

const ofDay = computed(() => byDay.value.get(dayKey(day.value)) ?? []);
const dayName = computed(() =>
  new Intl.DateTimeFormat(undefined, { weekday: "long", day: "numeric", month: "long" }).format(day.value),
);
</script>

<template>
  <div class="calendar">
    <p v-if="events.length === 0" class="empty-line">
      {{ loading ? "Loading events" : "No events yet" }}
    </p>
    <div class="calendar-month">
      <div class="calendar-bar">
        <h2 class="calendar-name" aria-live="polite">{{ monthName }}</h2>
        <button type="button" class="calendar-turn" aria-label="Previous month" @click="turn(-1)">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m15 18-6-6 6-6" /></svg>
        </button>
        <button type="button" class="calendar-turn" aria-label="Next month" @click="turn(1)">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m9 18 6-6-6-6" /></svg>
        </button>
      </div>
      <div class="calendar-grid">
        <span v-for="name in weekdays" :key="name" class="calendar-weekday">{{ name }}</span>
        <template v-for="(cell, i) in cells" :key="cell?.key ?? `lead-${i}`">
          <span v-if="!cell" />
          <button
            v-else-if="cell.count > 0"
            type="button"
            class="calendar-day"
            :aria-pressed="cell.key === dayKey(day)"
            :aria-label="`${cell.date.getDate()}, ${cell.count} ${cell.count === 1 ? 'event' : 'events'}`"
            @click="day = cell.date"
          >
            {{ cell.date.getDate() }}
            <span class="calendar-marks" aria-hidden="true">
              <span v-for="n in Math.min(cell.count, 4)" :key="n" />
            </span>
          </button>
          <span v-else class="calendar-day is-empty">{{ cell.date.getDate() }}</span>
        </template>
      </div>
    </div>
    <section class="calendar-events">
      <h3 class="agenda-month-name">{{ dayName }}</h3>
      <p v-if="ofDay.length === 0" class="empty-line">Nothing on this day</p>
      <ul class="agenda-rows">
        <li v-for="ev in ofDay" :key="ev.id">
          <button
            type="button"
            class="calendar-row"
            :aria-current="ev.id === selectedEventId ? 'true' : undefined"
            @click="emit('select', ev.id)"
          >
            <span class="agenda-title">{{ ev.title }}</span>
            <span class="agenda-meta">
              {{ dateParts(ev.starts_at).time }}{{ ev.venue ? ` · ${ev.venue}` : "" }}
            </span>
            <span class="agenda-meta">{{ ev.is_past ? "Past" : leftLabel(ev) }}</span>
          </button>
        </li>
      </ul>
    </section>
  </div>
</template>
