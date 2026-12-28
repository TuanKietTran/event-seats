<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import BottomSheet from "./shared/BottomSheet.vue";
import { formatShortDate } from "./shared/format";
import { ApiError } from "./shared/http";
import OfflineBanner from "./shared/OfflineBanner.vue";
import { serverUnreachable, startOfflineWatch } from "./shared/offline";
import { siteName, siteSlug } from "./shared/site";
import ActionDock from "./features/events/components/ActionDock.vue";
import EventCreateForm from "./features/events/components/EventCreateForm.vue";
import GeneralAdmission from "./features/events/components/GeneralAdmission.vue";
import SeatGrid from "./features/events/components/SeatGrid.vue";
import { resolveLayout } from "./features/events/layout";
import { bookingState, canPickSeats, rulesOf } from "./features/events/rules";
import type { CreateEventPayload } from "./features/events/types";
import { useEvents } from "./features/events/useEvents";
import { holdSeat, releaseHold } from "./features/registrations/api";
import BookingForm from "./features/registrations/components/BookingForm.vue";
import type { SeatHold, SignupPayload } from "./features/registrations/types";
import { useRegistrations } from "./features/registrations/useRegistrations";
import { programme } from "./look/art";
import ArtPanel from "./look/ArtPanel.vue";
import { eventLookKey, look } from "./look/look";
import { headerParts, listParts } from "./look/parts";
import WaitlistCard from "./features/waitlist/components/WaitlistCard.vue";
import { useWaitlist } from "./features/waitlist/useWaitlist";

type SheetKind = "none" | "events" | "signup" | "cancel-link";

// Tenants create events in their admin pages, not in front of guests.
const createsHere = siteSlug === "";

const REFRESH_INTERVAL_MS = 10_000;
const TOAST_DURATION_MS = 4_000;

const sheet = ref<SheetKind>("none");
const eventsSheetCreating = ref(false);
const railCreating = ref(false);

const cancelLinkEmail = ref("");
const cancelLinkSent = ref(false);

const sheetCreateFormRef = ref<InstanceType<typeof EventCreateForm> | null>(
  null,
);
const railCreateFormRef = ref<InstanceType<typeof EventCreateForm> | null>(null);

// The seat being booked: held for us, or one we want to wait for.
const hold = ref<SeatHold | null>(null);
const waitSeat = ref<string | null>(null);
const picking = ref(false);
const pickError = ref<string | null>(null);

let refreshTimer: number | null = null;
let toastTimer: number | null = null;
let autoRefreshing = false;

const {
  events,
  selectedEventId,
  selectedEvent,
  registrations,
  seatMap,
  loadingEvents,
  pageError,
  creatingEvent,
  createError,
  clearCreateError,
  loadEventDetail,
  refreshEvents,
  selectEvent,
  submitCreateEvent,
} = useEvents();

const { waitlistedRegistrations } = useWaitlist({ registrations });

const {
  signingUp,
  signupNotice,
  sendingCancelLink,
  cancelError,
  confirmedRegistrations,
  clearNotice,
  clearCancelError,
  submitSignup,
  requestCancelLink,
} = useRegistrations({
  selectedEvent,
  registrations,
  reloadEvent: loadEventDetail,
});

const isSelectedFull = computed(() =>
  selectedEvent.value
    ? selectedEvent.value.confirmed_count >= selectedEvent.value.capacity
    : false,
);

const isGeneralEvent = computed(
  () => selectedEvent.value?.kind === "general",
);

const seatLayout = computed(() =>
  resolveLayout({
    seats_per_row: selectedEvent.value?.seats_per_row,
    row_labels: selectedEvent.value?.row_labels,
    aisle_after: selectedEvent.value?.aisle_after,
  }),
);

const signupSheetTitle = computed(() => {
  if (hold.value) return `Seat ${hold.value.seat}`;
  if (waitSeat.value) return `Wait for seat ${waitSeat.value}`;
  if (isSelectedFull.value) return "Join waitlist";
  return isGeneralEvent.value ? "Reserve place" : "Reserve seat";
});

const linePerSeat = computed(
  () =>
    selectedEvent.value !== null &&
    rulesOf(selectedEvent.value).conflict === "seat_line",
);

const listPart = computed(() => listParts[look.value.list]);
const headerPart = computed(() => headerParts[look.value.header]);
// These layouts show the event first and the list under it.
const listBelow = computed(() =>
  ["stage", "spread", "split"].includes(look.value.layout),
);
watch(events, (list) => (programme.value = list), { immediate: true });
watch(
  () => selectedEvent.value?.look ?? "",
  (key) => {
    eventLookKey.value = key;
  },
);

// Which way the seats face. The chairs show it by their shape.
const seatFront = computed(() => {
  if (look.value.seats === "chairs") return "";
  const fronts: Record<string, string> = {
    concert: "Stage", theatre: "Stage", cinema: "Screen", match: "Pitch",
  };
  return fronts[selectedEvent.value?.template ?? ""] ?? "Front";
});

const seatsPickable = computed(
  () =>
    selectedEvent.value !== null &&
    canPickSeats(selectedEvent.value) &&
    bookingState(selectedEvent.value).open &&
    !serverUnreachable.value,
);

const signupSheetSubtitle = computed(() => {
  if (!selectedEvent.value) return "";
  return `${selectedEvent.value.title} · ${formatShortDate(selectedEvent.value.starts_at)}`;
});

const signupError = computed(() =>
  signupNotice.value?.kind === "err" ? signupNotice.value.text : null,
);

const toastNotice = computed(() => {
  if (
    signupNotice.value &&
    (signupNotice.value.kind === "ok" || signupNotice.value.kind === "wait")
  ) {
    return signupNotice.value;
  }
  return null;
});

function clearToastTimer() {
  if (toastTimer !== null) {
    window.clearTimeout(toastTimer);
    toastTimer = null;
  }
}

watch(toastNotice, (notice) => {
  clearToastTimer();
  if (notice) {
    toastTimer = window.setTimeout(() => {
      clearNotice();
    }, TOAST_DURATION_MS);
  }
});

async function runBackgroundRefresh() {
  if (autoRefreshing || document.visibilityState !== "visible") return;
  autoRefreshing = true;
  try {
    await refreshEvents(true, true);
  } finally {
    autoRefreshing = false;
  }
}

function stopRefreshTimer() {
  if (refreshTimer !== null) {
    window.clearInterval(refreshTimer);
    refreshTimer = null;
  }
}

function startRefreshTimer() {
  stopRefreshTimer();
  if (document.visibilityState === "visible") {
    refreshTimer = window.setInterval(() => {
      void runBackgroundRefresh();
    }, REFRESH_INTERVAL_MS);
  }
}

function handleVisibilityChange() {
  if (document.visibilityState === "visible") {
    void runBackgroundRefresh();
    startRefreshTimer();
  } else {
    stopRefreshTimer();
  }
}

function handleWindowFocus() {
  void runBackgroundRefresh();
}

/** Gives an unused seat back so others do not wait for it to expire. */
function dropHold() {
  const token = hold.value?.hold_token;
  hold.value = null;
  waitSeat.value = null;
  if (!token) return;
  releaseHold(token)
    .catch(() => {
      // Already used or expired: nothing to give back.
    })
    .finally(() => void refreshEvents(true, true));
}

async function handlePickSeat(seat: string, free: boolean) {
  const event = selectedEvent.value;
  if (!event || picking.value) return;
  clearNotice();
  pickError.value = null;
  if (!free) {
    waitSeat.value = seat;
    sheet.value = "signup";
    return;
  }
  picking.value = true;
  try {
    hold.value = await holdSeat(event.id, seat);
    sheet.value = "signup";
  } catch (err) {
    pickError.value =
      err instanceof ApiError && err.kind === "seat_taken"
        ? `Someone was faster: ${seat} is taken.`
        : err instanceof Error
          ? err.message
          : "Could not hold the seat";
    void loadEventDetail(event.id, true);
  } finally {
    picking.value = false;
  }
}

function closeSheet() {
  dropHold();
  sheet.value = "none";
  eventsSheetCreating.value = false;
  cancelLinkSent.value = false;
  cancelLinkEmail.value = "";
}

async function handleCancelLink() {
  if (sendingCancelLink.value) return;
  const ok = await requestCancelLink(cancelLinkEmail.value);
  if (ok) {
    cancelLinkSent.value = true;
    cancelLinkEmail.value = "";
  }
}

function openEventsSheet(startCreating = false) {
  clearCreateError();
  eventsSheetCreating.value = startCreating;
  sheet.value = "events";
}

function openSignupSheet() {
  if (signupNotice.value?.kind === "err") {
    clearNotice();
  }
  sheet.value = "signup";
}

function openCancelSheet() {
  if (signupNotice.value?.kind === "err") {
    clearNotice();
  }
  clearCancelError();
  cancelLinkSent.value = false;
  cancelLinkEmail.value = "";
  sheet.value = "cancel-link";
}

async function handleSelectEvent(eventId: number, fromSheet = false) {
  clearNotice();
  clearCancelError();
  pickError.value = null;
  if (fromSheet) {
    closeSheet();
  }
  await selectEvent(eventId);
}

/** The programme sits below the event, so go back up to what was chosen. */
async function handleSelectFromProgramme(eventId: number) {
  await handleSelectEvent(eventId);
  window.scrollTo({ top: 0 });
}

async function handleCreateEvent(
  payload: CreateEventPayload,
  source: "sheet" | "rail",
) {
  const ok = await submitCreateEvent(payload);
  if (ok) {
    if (source === "sheet") {
      sheetCreateFormRef.value?.reset();
      closeSheet();
    } else {
      railCreateFormRef.value?.reset();
      railCreating.value = false;
    }
  }
}

async function handleSignup(payload: SignupPayload, onSuccess: () => void) {
  const ok = await submitSignup(payload);
  if (ok) {
    hold.value = null; // booked, so there is nothing to give back
    onSuccess();
    closeSheet();
  }
}

function openRailCreate() {
  clearCreateError();
  railCreating.value = true;
}

function closeRailCreate() {
  clearCreateError();
  railCreating.value = false;
}

onMounted(() => {
  startOfflineWatch(() => void refreshEvents(true, true));
  void refreshEvents(false);
  startRefreshTimer();
  document.addEventListener("visibilitychange", handleVisibilityChange);
  window.addEventListener("focus", handleWindowFocus);
});

onUnmounted(() => {
  stopRefreshTimer();
  clearToastTimer();
  document.removeEventListener("visibilitychange", handleVisibilityChange);
  window.removeEventListener("focus", handleWindowFocus);
});
</script>

<template>
  <div class="app-shell" :data-layout="look.layout">
    <ArtPanel v-if="look.layout === 'split' && selectedEvent" :event="selectedEvent" />

    <aside class="rail" aria-label="Events">
      <div class="rail-header">
        <span class="wordmark">{{ siteName }}</span>
        <button
          v-if="createsHere && !railCreating"
          type="button"
          class="btn-quiet"
          @click="openRailCreate"
        >
          <svg
            width="16"
            height="16"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M5 12h14" />
            <path d="M12 5v14" />
          </svg>
          <span>New event</span>
        </button>
      </div>

      <EventCreateForm
        v-if="railCreating"
        ref="railCreateFormRef"
        :creating="creatingEvent"
        :error="createError"
        @submit="handleCreateEvent($event, 'rail')"
        @back="closeRailCreate"
      />

      <component
        :is="listPart"
        v-else-if="!listBelow"
        :events="events"
        :selected-event-id="selectedEventId"
        :loading="loadingEvents"
        @select="handleSelectEvent($event, false)"
      />
    </aside>

    <main class="content">
      <div class="content-stack">
        <OfflineBanner />

        <p
          v-if="pageError && !serverUnreachable"
          class="form-error"
          role="alert"
        >
          <span class="status-dot-err" aria-hidden="true" />
          <span>{{ pageError }}</span>
        </p>

        <template v-if="selectedEvent">
          <component :is="headerPart" class="event-head" :event="selectedEvent" />

          <GeneralAdmission
            v-if="isGeneralEvent"
            :event="selectedEvent"
            :confirmed="confirmedRegistrations"
            :waitlisted="waitlistedRegistrations"
          />

          <div v-else class="content-map">
            <SeatGrid
              :capacity="selectedEvent.capacity"
              :seats="seatMap"
              :is-past="selectedEvent.is_past"
              :layout="seatLayout"
              :pickable="seatsPickable"
              :line-per-seat="linePerSeat"
              :front="seatFront"
              @pick="handlePickSeat"
            />
            <p v-if="pickError" class="form-error" role="alert">
              <span class="status-dot-err" aria-hidden="true" />
              <span>{{ pickError }}</span>
            </p>
          </div>

          <div class="content-side">
            <p
              v-if="confirmedRegistrations.length + waitlistedRegistrations.length > 0"
              class="cancel-hint"
            >
              <button type="button" class="btn-quiet" @click="openCancelSheet">
                Cancel my {{ isGeneralEvent ? "place" : "seat" }}
              </button>
            </p>

            <ActionDock
              :event="selectedEvent"
              @open-events="openEventsSheet(false)"
              @open-signup="openSignupSheet"
              @open-create="openEventsSheet(true)"
            />

            <WaitlistCard
              v-if="!isGeneralEvent"
              :entries="waitlistedRegistrations"
              :seat-waits="linePerSeat ? seatMap.seat_waits : undefined"
            />
          </div>
        </template>

        <template v-else>
          <p v-if="loadingEvents" class="empty-line">Loading events</p>
          <p v-else class="empty-line">
            {{ createsHere ? "No events yet. Create the first one." : "No events yet" }}
          </p>

          <ActionDock
            v-if="createsHere"
            :event="null"
            @open-events="openEventsSheet(false)"
            @open-signup="openSignupSheet"
            @open-create="openEventsSheet(true)"
          />
        </template>
      </div>
    </main>

    <section v-if="listBelow" class="programme" aria-label="Programme">
      <component
        :is="listPart"
        :events="events"
        :selected-event-id="selectedEventId"
        :loading="loadingEvents"
        @select="handleSelectFromProgramme"
      />
    </section>

    <Transition name="toast">
      <div v-if="toastNotice" class="toast" role="status">
        <span
          class="seat-mark"
          :class="{ 'seat-mark-filled': toastNotice.kind === 'ok' }"
          aria-hidden="true"
        />
        <span class="toast-text">{{ toastNotice.text }}</span>
      </div>
    </Transition>

    <BottomSheet
      :open="sheet === 'events'"
      :title="eventsSheetCreating ? 'New event' : 'Events'"
      @close="closeSheet"
    >
      <EventCreateForm
        v-if="eventsSheetCreating"
        ref="sheetCreateFormRef"
        :creating="creatingEvent"
        :error="createError"
        @submit="handleCreateEvent($event, 'sheet')"
        @back="
          clearCreateError();
          eventsSheetCreating = false;
        "
      />

      <div v-else class="events-sheet-body">
        <component
          :is="listPart"
          :events="events"
          :selected-event-id="selectedEventId"
          :loading="loadingEvents"
          @select="handleSelectEvent($event, true)"
        />

        <button
          v-if="createsHere"
          type="button"
          class="btn-secondary btn-full"
          @click="
            clearCreateError();
            eventsSheetCreating = true;
          "
        >
          <svg
            width="16"
            height="16"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M5 12h14" />
            <path d="M12 5v14" />
          </svg>
          <span>New event</span>
        </button>
      </div>
    </BottomSheet>

    <BottomSheet
      :open="sheet === 'signup' && selectedEvent !== null"
      :title="signupSheetTitle"
      :subtitle="signupSheetSubtitle"
      @close="closeSheet"
    >
      <BookingForm
        v-if="selectedEvent"
        :key="`${selectedEvent.id}-${hold?.hold_token ?? waitSeat ?? ''}`"
        :event="selectedEvent"
        :hold="hold"
        :wait-seat="waitSeat"
        :signing-up="signingUp"
        :error="signupError"
        :one-page="look.flow === 'page'"
        @submit="handleSignup"
      />
    </BottomSheet>

    <BottomSheet
      :open="sheet === 'cancel-link' && selectedEvent !== null"
      title="Email me a cancel link"
      :subtitle="selectedEvent?.title ?? ''"
      @close="closeSheet"
    >
      <div class="sheet-form">
        <template v-if="cancelLinkSent">
          <p class="cancel-link-notice" role="status">
            If that address matches the signup, a link is on its way. It
            works once and expires in about an hour.
          </p>
          <button
            type="button"
            class="btn-secondary btn-full"
            @click="closeSheet"
          >
            Done
          </button>
        </template>

        <form v-else @submit.prevent="handleCancelLink">
          <div class="field">
            <label for="cancel-link-email">Signup email</label>
            <input
              id="cancel-link-email"
              v-model="cancelLinkEmail"
              type="email"
              inputmode="email"
              required
              autocomplete="email"
              enterkeyhint="done"
              placeholder="ada@example.com"
            >
          </div>

          <p v-if="cancelError" class="form-error" role="alert">
            <span class="status-dot-err" aria-hidden="true" />
            <span>{{ cancelError }}</span>
          </p>

          <button
            type="submit"
            class="btn-primary btn-full"
            :disabled="sendingCancelLink || serverUnreachable"
          >
            {{ sendingCancelLink ? "Sending" : "Send cancel link" }}
          </button>
          <p v-if="serverUnreachable" class="paused-note">
            Paused while the server is unreachable.
          </p>
        </form>
      </div>
    </BottomSheet>
  </div>
</template>
