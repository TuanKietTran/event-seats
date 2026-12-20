<script setup lang="ts">
import { computed } from "vue";
import FormattedDate from "../../../shared/FormattedDate.vue";
import type { EventSummary } from "../types";

const props = defineProps<{
  events: EventSummary[];
  selectedEventId: number | null;
  loading: boolean;
}>();

const emit = defineEmits<{
  select: [eventId: number];
}>();

const upcomingEvents = computed(() =>
  props.events.filter((ev) => !ev.is_past),
);

const pastEvents = computed(() => props.events.filter((ev) => ev.is_past));

function openSeats(ev: EventSummary): number {
  return Math.max(0, ev.capacity - ev.confirmed_count);
}
</script>

<template>
  <div class="event-picker">
    <p v-if="loading && events.length === 0" class="empty-line">
      Loading events
    </p>
    <p v-else-if="events.length === 0" class="empty-line">
      No events yet. Create the first one.
    </p>

    <template v-else>
      <div v-if="upcomingEvents.length > 0" class="picker-group">
        <p class="picker-group-label">Upcoming</p>
        <ul class="picker-list">
          <li v-for="ev in upcomingEvents" :key="ev.id">
            <button
              type="button"
              class="picker-row"
              :class="{ 'is-selected': ev.id === selectedEventId }"
              :aria-current="ev.id === selectedEventId ? 'true' : undefined"
              @click="emit('select', ev.id)"
            >
              <span
                class="seat-mark"
                :class="{
                  'seat-mark-filled': ev.id === selectedEventId,
                  'seat-mark-round': ev.kind === 'general',
                }"
                aria-hidden="true"
              />

              <span class="picker-row-main">
                <span class="picker-row-title">{{ ev.title }}</span>
                <span class="picker-row-meta">
                  <FormattedDate :iso="ev.starts_at" />
                </span>
                <span class="picker-row-meta">
                  <template v-if="openSeats(ev) === 0">
                    <template v-if="ev.waitlisted_count > 0">
                      Full, <span class="mono">{{ ev.waitlisted_count }}</span> waiting
                    </template>
                    <template v-else>Full</template>
                  </template>
                  <template v-else>
                    <span class="mono">{{ openSeats(ev) }}</span> left
                  </template>
                </span>
              </span>

              <span class="picker-row-count mono">
                {{ ev.confirmed_count }}/{{ ev.capacity }}
              </span>
            </button>
          </li>
        </ul>
      </div>

      <div v-if="pastEvents.length > 0" class="picker-group">
        <p class="picker-group-label">Past</p>
        <ul class="picker-list">
          <li v-for="ev in pastEvents" :key="ev.id">
            <button
              type="button"
              class="picker-row is-past"
              :class="{ 'is-selected': ev.id === selectedEventId }"
              :aria-current="ev.id === selectedEventId ? 'true' : undefined"
              @click="emit('select', ev.id)"
            >
              <span
                class="seat-mark"
                :class="{
                  'seat-mark-past': ev.id === selectedEventId,
                  'seat-mark-round': ev.kind === 'general',
                }"
                aria-hidden="true"
              />

              <span class="picker-row-main">
                <span class="picker-row-title">{{ ev.title }}</span>
                <span class="picker-row-meta">
                  <FormattedDate :iso="ev.starts_at" />
                </span>
                <span class="picker-row-meta">Past</span>
              </span>

              <span class="picker-row-count mono">
                {{ ev.confirmed_count }}/{{ ev.capacity }}
              </span>
            </button>
          </li>
        </ul>
      </div>
    </template>
  </div>
</template>
