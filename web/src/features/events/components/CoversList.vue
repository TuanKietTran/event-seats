<script setup lang="ts">
import { computed } from "vue";
import { pictureOf } from "../../../look/art";
import ArtPicture from "../../../look/ArtPicture.vue";
import { dateParts } from "../dates";
import { leftLabel, sectionsOf } from "../facts";
import type { EventSummary } from "../types";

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
    cards: s.events.map((ev) => ({ ev, at: dateParts(ev.starts_at), picture: pictureOf(ev) })),
  })),
);
</script>

<template>
  <div class="covers">
    <p v-if="events.length === 0" class="empty-line">
      {{ loading ? "Loading events" : "No events yet" }}
    </p>
    <component
      :is="section.past ? 'details' : 'div'"
      v-for="section in sections"
      :key="String(section.past)"
    >
      <summary v-if="section.past" class="agenda-past">Past events</summary>
      <ul class="covers-grid">
        <li v-for="{ ev, at, picture } in section.cards" :key="ev.id">
          <button
            type="button"
            class="cover"
            :aria-current="ev.id === selectedEventId ? 'true' : undefined"
            @click="emit('select', ev.id)"
          >
            <span class="cover-face">
              <ArtPicture v-if="picture" :picture="picture" sizes="280px" />
              <span v-else class="cover-day" aria-hidden="true">{{ at.day }}</span>
            </span>
            <span class="cover-title">{{ ev.title }}</span>
            <span class="agenda-meta">
              {{ at.weekday }} {{ at.day }} {{ at.month }}, {{ at.time }}
            </span>
            <span v-if="!ev.is_past" class="agenda-meta">{{ leftLabel(ev) }}</span>
          </button>
        </li>
      </ul>
    </component>
  </div>
</template>
