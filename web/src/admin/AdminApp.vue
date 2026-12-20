<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { listEvents } from "../features/events/api";
import type { EventSummary } from "../features/events/types";
import { navigate, routePath } from "./usePath";
import { eventDateLine, eventStatusLine } from "./rowText";
import AdminEventRow from "./components/AdminEventRow.vue";
import EventsList from "./EventsList.vue";
import EventPage from "./EventPage.vue";
import NewEventPage from "./NewEventPage.vue";
import "./admin.css";

const events = ref<EventSummary[]>([]);
const loadError = ref(false);

async function loadEvents(): Promise<void> {
  loadError.value = false;
  try {
    events.value = await listEvents();
  } catch {
    loadError.value = true;
    events.value = [];
  }
}

onMounted(loadEvents);

const isDesktop = ref(window.matchMedia("(min-width: 960px)").matches);
window
  .matchMedia("(min-width: 960px)")
  .addEventListener("change", (e) => {
    isDesktop.value = e.matches;
  });

const route = computed(() => {
  const path = routePath.value;
  const match = /^\/admin\/events\/(\d+)\/?$/.exec(path);
  if (match) return { name: "event" as const, id: Number(match[1]) };
  if (path === "/admin/new") return { name: "new" as const };
  return { name: "list" as const };
});

const orderedEvents = computed(() => {
  const upcoming = events.value
    .filter((e) => !e.is_past)
    .sort((a, b) => a.starts_at.localeCompare(b.starts_at));
  const past = events.value
    .filter((e) => e.is_past)
    .sort((a, b) => b.starts_at.localeCompare(a.starts_at));
  return [...upcoming, ...past];
});

function openEvent(event: EventSummary): void {
  navigate(`/admin/events/${event.id}`);
}
</script>

<template>
  <div class="adm-shell">
    <aside class="adm-rail" aria-label="Events">
      <div class="adm-rail-header">
        <span class="adm-wordmark">event-seats</span>
        <span class="adm-meta">Admin</span>
      </div>
      <p v-if="loadError" class="adm-empty-line">
        Could not load events. Refresh to try again.
      </p>
      <AdminEventRow
        v-for="event in orderedEvents"
        :key="event.id"
        :title="event.title"
        :date-line="eventDateLine(event)"
        :status-line="eventStatusLine(event)"
        :active="route.name === 'event' && route.id === event.id"
        @select="openEvent(event)"
      />
      <button
        type="button"
        class="adm-btn-primary adm-rail-new"
        @click="navigate('/admin/new')"
      >
        New event
      </button>
    </aside>

    <main class="adm-main">
      <template v-if="route.name === 'event'">
        <EventPage
          :key="route.id"
          :event-id="route.id"
          @refresh="loadEvents"
        />
      </template>
      <NewEventPage
        v-else-if="route.name === 'new'"
        @created="loadEvents"
      />
      <template v-else>
        <EventsList
          v-if="!isDesktop"
          :events="orderedEvents"
          :load-error="loadError"
          @select="openEvent"
          @new-event="navigate('/admin/new')"
        />
        <p v-else class="adm-empty-line adm-desktop-hint">
          Select an event to manage it.
        </p>
      </template>
    </main>
  </div>
</template>