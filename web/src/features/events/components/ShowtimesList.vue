<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { dateParts } from "../dates";
import type { EventSummary } from "../types";

// One film (series) at a time, then every showing of it by venue.
const props = defineProps<{
  events: EventSummary[];
  selectedEventId: number | null;
  loading: boolean;
}>();

const emit = defineEmits<{
  select: [eventId: number];
}>();

const filmOf = (ev: EventSummary) => ev.series || ev.title;

const films = computed(() => {
  const out = new Map<string, EventSummary[]>();
  for (const ev of props.events) {
    if (ev.is_past) continue;
    out.set(filmOf(ev), [...(out.get(filmOf(ev)) ?? []), ev]);
  }
  return out;
});

const film = ref("");
watch(
  () => [props.selectedEventId, films.value] as const,
  ([id], before) => {
    const selected = props.events.find((e) => e.id === id);
    if (selected && (id !== before?.[0] || !films.value.has(film.value))) {
      film.value = filmOf(selected);
    }
  },
  { immediate: true },
);

const venues = computed(() => {
  const out = new Map<string, EventSummary[]>();
  for (const ev of films.value.get(film.value) ?? []) {
    out.set(ev.venue, [...(out.get(ev.venue) ?? []), ev]);
  }
  return out;
});

function open(name: string) {
  film.value = name;
  const first = films.value.get(name)?.[0];
  if (first) emit("select", first.id);
}

function chip(ev: EventSummary) {
  const at = dateParts(ev.starts_at);
  const n = ev.capacity - ev.confirmed_count;
  return { day: `${at.weekday} ${at.day}`, time: at.time, left: n > 0 ? `${n} left` : "Full" };
}
</script>

<template>
  <div class="showtimes">
    <p v-if="films.size === 0" class="empty-line">
      {{ loading ? "Loading events" : "Nothing showing right now" }}
    </p>
    <div class="showtimes-films">
      <button
        v-for="[name] in films"
        :key="name"
        type="button"
        class="showtimes-film"
        :aria-current="name === film ? 'true' : undefined"
        @click="open(name)"
      >
        {{ name }}
      </button>
    </div>
    <div v-for="[venue, shows] in venues" :key="venue" class="showtimes-venue">
      <h3 v-if="venue" class="showtimes-venue-name">{{ venue }}</h3>
      <ul class="showtimes-times">
        <li v-for="ev in shows" :key="ev.id">
          <button
            type="button"
            class="showtime"
            :class="{ 'is-full': ev.confirmed_count >= ev.capacity }"
            :aria-current="ev.id === selectedEventId ? 'true' : undefined"
            @click="emit('select', ev.id)"
          >
            <span class="showtime-day">{{ chip(ev).day }}</span>
            <span class="showtime-time">{{ chip(ev).time }}</span>
            <span class="showtime-day">{{ chip(ev).left }}</span>
          </button>
        </li>
      </ul>
    </div>
  </div>
</template>
