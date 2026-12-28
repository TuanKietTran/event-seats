<script setup lang="ts">
import { computed, ref } from "vue";
import { serverUnreachable } from "../shared/offline";
import type { EventSummary } from "../features/events/types";
import { eventDateLine, eventStatusLine } from "./rowText";
import AdminEventRow from "./components/AdminEventRow.vue";
import BottomBar from "./components/BottomBar.vue";
import Segment from "./components/Segment.vue";

const props = defineProps<{
  events: EventSummary[];
  loadError: boolean;
  managesTenants: boolean;
}>();

const emit = defineEmits<{
  select: [event: EventSummary];
  newEvent: [];
  logout: [];
  tenants: [];
  look: [];
}>();

const segment = ref(0);

const visibleEvents = computed(() =>
  props.events.filter((e) =>
    segment.value === 0 ? !e.is_past : e.is_past,
  ),
);
</script>

<template>
  <div class="adm-page">
    <header class="adm-page-header">
      <div class="adm-page-header-row">
        <span class="adm-meta">Admin</span>
        <span class="adm-row-actions">
          <button type="button" class="adm-btn-quiet" @click="emit('look')">
            Look
          </button>
          <button
            v-if="managesTenants"
            type="button"
            class="adm-btn-quiet"
            @click="emit('tenants')"
          >
            Tenants
          </button>
          <button type="button" class="adm-btn-quiet" @click="emit('logout')">
            Log out
          </button>
        </span>
      </div>
      <h1 class="adm-display-title">Events</h1>
    </header>

    <Segment
      v-model="segment"
      :options="['Upcoming', 'Past']"
      class="adm-segment-page"
    />

    <p v-if="loadError" class="adm-empty-line">
      Could not load events. Refresh to try again.
    </p>
    <p
      v-else-if="visibleEvents.length === 0"
      class="adm-empty-line"
    >
      {{ segment === 0 ? "No upcoming events" : "No past events" }}
    </p>

    <div class="adm-event-list">
      <AdminEventRow
        v-for="event in visibleEvents"
        :key="event.id"
        :title="event.title"
        :date-line="eventDateLine(event)"
        :status-line="eventStatusLine(event)"
        @select="emit('select', event)"
      />
    </div>

    <BottomBar>
      <p v-if="serverUnreachable" class="adm-paused-note">
        Paused while the server is unreachable.
      </p>
      <button
        type="button"
        class="adm-btn-primary"
        :disabled="serverUnreachable"
        @click="emit('newEvent')"
      >
        New event
      </button>
    </BottomBar>
  </div>
</template>