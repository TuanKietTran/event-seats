<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { listEvents } from "../features/events/api";
import { ADMIN_UNAUTHORIZED_EVENT } from "../shared/http";
import OfflineBanner from "../shared/OfflineBanner.vue";
import {
  isNetworkError,
  loadCopy,
  markUnreachable,
  saveCopy,
  serverUnreachable,
  startOfflineWatch,
} from "../shared/offline";
import { siteName, siteSlug } from "../shared/site";
import { checkSession, logout } from "./auth";
import LoginPage from "./LoginPage.vue";
import type { EventSummary } from "../features/events/types";
import { navigate, routePath } from "./usePath";
import { eventDateLine, eventStatusLine } from "./rowText";
import AdminEventRow from "./components/AdminEventRow.vue";
import EventsList from "./EventsList.vue";
import EventPage from "./EventPage.vue";
import LookPage from "./LookPage.vue";
import NewEventPage from "./NewEventPage.vue";
import TenantsPage from "./TenantsPage.vue";
import "./admin.css";

const events = ref<EventSummary[]>([]);
const loadError = ref(false);
const managesTenants = ref(false);
const authState = ref<"checking" | "login" | "ready" | "error">("checking");

async function loadEvents(): Promise<void> {
  loadError.value = false;
  try {
    const list = await listEvents();
    events.value = list;
    if (!serverUnreachable.value) {
      saveCopy("events", list);
    }
  } catch (err) {
    if (isNetworkError(err)) {
      // Server unreachable: show the last good copy (or an empty list)
      // with the offline banner instead of an error line.
      const copy = loadCopy<EventSummary[]>("events");
      if (copy) {
        events.value = copy.data;
        markUnreachable(copy.savedAt);
      } else {
        events.value = [];
        markUnreachable();
      }
    } else {
      loadError.value = true;
      events.value = [];
    }
  }
}

async function init(silent = false): Promise<void> {
  if (!silent) {
    authState.value = "checking";
  }
  try {
    const session = await checkSession();
    if (session) {
      managesTenants.value = session.owner && siteSlug === "";
      authState.value = "ready";
      await loadEvents();
    } else {
      authState.value = "login";
    }
  } catch (err) {
    if (isNetworkError(err)) {
      // Never an unable-to-connect screen: stay on the login view (or
      // keep the ready shell) with the offline banner; the watch below
      // retries until the server answers again.
      if (authState.value !== "ready") {
        authState.value = "login";
      }
    } else {
      authState.value = "error";
    }
  }
}

function retryOffline(): void {
  if (authState.value === "ready") {
    void loadEvents();
  } else {
    void init(true);
  }
}

async function onLoggedIn(): Promise<void> {
  managesTenants.value = siteSlug === ""; // only the owner signs in there
  authState.value = "ready";
  await loadEvents();
}

function returnToLogin(): void {
  events.value = [];
  authState.value = "login";
  navigate("/admin");
}

async function onLogout(): Promise<void> {
  try {
    await logout();
  } catch {
    // Still drop to the login view locally.
  }
  returnToLogin();
}

onMounted(() => {
  window.addEventListener(ADMIN_UNAUTHORIZED_EVENT, returnToLogin);
  startOfflineWatch(retryOffline);
  void init();
});
onUnmounted(() => {
  window.removeEventListener(ADMIN_UNAUTHORIZED_EVENT, returnToLogin);
});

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
  if (path === "/admin/look") return { name: "look" as const };
  if (path === "/admin/tenants") return { name: "tenants" as const };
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
  <LoginPage v-if="authState === 'login'" @logged-in="onLoggedIn" />
  <main v-else-if="authState !== 'ready'" class="adm-login">
    <OfflineBanner variant="admin" />
    <p v-if="authState === 'checking'" class="adm-empty-line">Loading…</p>
    <template v-else>
      <p class="adm-error-line" role="alert">
        Could not reach the server. Check your connection and try again.
      </p>
      <button type="button" class="adm-btn-primary" @click="init()">
        Retry
      </button>
    </template>
  </main>
  <div v-else class="adm-shell">
    <aside class="adm-rail" aria-label="Events">
      <div class="adm-rail-header">
        <span class="adm-wordmark">{{ siteName }}</span>
        <span class="adm-meta">Admin</span>
      </div>
      <p v-if="loadError && !serverUnreachable" class="adm-empty-line">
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
        :disabled="serverUnreachable"
        @click="navigate('/admin/new')"
      >
        New event
      </button>
      <p v-if="serverUnreachable" class="adm-paused-note">
        Paused while the server is unreachable.
      </p>
      <button type="button" class="adm-btn-quiet" @click="navigate('/admin/look')">
        Look
      </button>
      <button
        v-if="managesTenants"
        type="button"
        class="adm-btn-quiet"
        @click="navigate('/admin/tenants')"
      >
        Tenants
      </button>
      <button type="button" class="adm-btn-quiet adm-rail-logout" @click="onLogout">
        Log out
      </button>
    </aside>

    <main class="adm-main">
      <OfflineBanner variant="admin" />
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
      <LookPage v-else-if="route.name === 'look'" />
      <TenantsPage v-else-if="route.name === 'tenants' && managesTenants" />
      <template v-else>
        <EventsList
          v-if="!isDesktop"
          :manages-tenants="managesTenants"
          :events="orderedEvents"
          :load-error="loadError && !serverUnreachable"
          @select="openEvent"
          @new-event="navigate('/admin/new')"
          @logout="onLogout"
          @look="navigate('/admin/look')"
          @tenants="navigate('/admin/tenants')"
        />
        <p v-else class="adm-empty-line adm-desktop-hint">
          Select an event to manage it.
        </p>
      </template>
    </main>
  </div>
</template>