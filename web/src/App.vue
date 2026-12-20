<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import BottomSheet from "./shared/BottomSheet.vue";
import { formatShortDate, getInitials } from "./shared/format";
import { fetchHealth } from "./shared/http";
import ActionDock from "./features/events/components/ActionDock.vue";
import EventCreateForm from "./features/events/components/EventCreateForm.vue";
import EventPicker from "./features/events/components/EventPicker.vue";
import EventSummaryCard from "./features/events/components/EventSummaryCard.vue";
import GeneralAdmission from "./features/events/components/GeneralAdmission.vue";
import SeatGrid from "./features/events/components/SeatGrid.vue";
import { resolveLayout } from "./features/events/layout";
import type { CreateEventPayload } from "./features/events/types";
import { useEvents } from "./features/events/useEvents";
import PastRegistrationsCard from "./features/registrations/components/PastRegistrationsCard.vue";
import SignupForm from "./features/registrations/components/SignupForm.vue";
import type { Registration, SignupPayload } from "./features/registrations/types";
import { useRegistrations } from "./features/registrations/useRegistrations";
import WaitlistCard from "./features/waitlist/components/WaitlistCard.vue";
import { useWaitlist } from "./features/waitlist/useWaitlist";

type SheetKind = "none" | "events" | "signup" | "seat";

interface ActiveSeat {
  reg: Registration;
  seatNumber: number | null;
  isWaitlist: boolean;
}

const REFRESH_INTERVAL_MS = 10_000;
const TOAST_DURATION_MS = 4_000;

const healthy = ref<boolean | null>(null);
const sheet = ref<SheetKind>("none");
const eventsSheetCreating = ref(false);
const railCreating = ref(false);
const activeSeat = ref<ActiveSeat | null>(null);

const sheetCreateFormRef = ref<InstanceType<typeof EventCreateForm> | null>(
  null,
);
const railCreateFormRef = ref<InstanceType<typeof EventCreateForm> | null>(null);
const signupFormRef = ref<InstanceType<typeof SignupForm> | null>(null);

let refreshTimer: number | null = null;
let toastTimer: number | null = null;
let autoRefreshing = false;

const {
  events,
  selectedEventId,
  selectedEvent,
  registrations,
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

const {
  leavingId,
  waitlistError,
  waitlistedRegistrations,
  clearWaitlistError,
  leaveWaitlist,
  schedulePromotionRefresh,
} = useWaitlist({
  selectedEventId,
  registrations,
  reloadEvent: loadEventDetail,
});

const {
  signingUp,
  signupNotice,
  cancellingId,
  cancelError,
  confirmedRegistrations,
  pastRegistrations,
  clearNotice,
  clearCancelError,
  submitSignup,
  cancelSeat,
} = useRegistrations({
  selectedEvent,
  registrations,
  reloadEvent: loadEventDetail,
  onSeatReleased: schedulePromotionRefresh,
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
  if (isSelectedFull.value) return "Join waitlist";
  return isGeneralEvent.value ? "Reserve place" : "Reserve seat";
});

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

const seatActionBusy = computed(() => {
  if (!activeSeat.value) return false;
  const id = activeSeat.value.reg.id;
  return cancellingId.value === id || leavingId.value === id;
});

const seatActionLabel = computed(() => {
  if (!activeSeat.value) return "";
  if (activeSeat.value.isWaitlist) {
    return seatActionBusy.value ? "Leaving" : "Leave waitlist";
  }
  if (seatActionBusy.value) return "Cancelling";
  return isGeneralEvent.value ? "Cancel place" : "Cancel seat";
});

const seatActionError = computed(() => {
  if (!activeSeat.value) return null;
  return activeSeat.value.isWaitlist ? waitlistError.value : cancelError.value;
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

async function checkHealth() {
  try {
    await fetchHealth();
    healthy.value = true;
  } catch {
    healthy.value = false;
  }
}

async function runBackgroundRefresh() {
  if (autoRefreshing || document.visibilityState !== "visible") return;
  autoRefreshing = true;
  try {
    await Promise.all([checkHealth(), refreshEvents(true, true)]);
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

function closeSheet() {
  sheet.value = "none";
  eventsSheetCreating.value = false;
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

function openSeatSheet(reg: Registration, isWaitlist: boolean) {
  clearCancelError();
  clearWaitlistError();
  const seatNumber = isWaitlist
    ? null
    : confirmedRegistrations.value.findIndex((r) => r.id === reg.id) + 1;
  activeSeat.value = {
    reg,
    seatNumber: seatNumber && seatNumber > 0 ? seatNumber : null,
    isWaitlist,
  };
  sheet.value = "seat";
}

async function handleSelectEvent(eventId: number, fromSheet = false) {
  clearNotice();
  clearWaitlistError();
  clearCancelError();
  if (fromSheet) {
    closeSheet();
  }
  await selectEvent(eventId);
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
    onSuccess();
    closeSheet();
  }
}

async function handleSeatAction() {
  if (!activeSeat.value) return;
  const { reg, isWaitlist } = activeSeat.value;
  const ok = isWaitlist ? await leaveWaitlist(reg) : await cancelSeat(reg);
  if (ok) {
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
  void checkHealth();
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
  <div class="app-shell">
    <aside class="rail" aria-label="Events">
      <div class="rail-header">
        <span class="wordmark">event-seats</span>
        <button
          v-if="!railCreating"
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

      <EventPicker
        v-else
        :events="events"
        :selected-event-id="selectedEventId"
        :loading="loadingEvents"
        @select="handleSelectEvent($event, false)"
      />
    </aside>

    <main class="content">
      <div class="content-stack">
        <div v-if="healthy === false" class="offline-banner" role="status">
          <span class="status-dot-err" aria-hidden="true" />
          <span>Can't reach the server</span>
        </div>

        <p v-if="pageError" class="form-error" role="alert">
          <span class="status-dot-err" aria-hidden="true" />
          <span>{{ pageError }}</span>
        </p>

        <template v-if="selectedEvent">
          <EventSummaryCard :event="selectedEvent" />

          <GeneralAdmission
            v-if="isGeneralEvent"
            :event="selectedEvent"
            :confirmed="confirmedRegistrations"
            :waitlisted="waitlistedRegistrations"
            @select="openSeatSheet($event.registration, $event.isWaitlist)"
          />

          <template v-else>
            <SeatGrid
              :registrations="confirmedRegistrations"
              :capacity="selectedEvent.capacity"
              :waitlisted-count="selectedEvent.waitlisted_count"
              :is-past="selectedEvent.is_past"
              :layout="seatLayout"
              @select="openSeatSheet($event, false)"
            />
          </template>

          <ActionDock
            :event="selectedEvent"
            @open-events="openEventsSheet(false)"
            @open-signup="openSignupSheet"
            @open-create="openEventsSheet(true)"
          />

          <WaitlistCard
            v-if="!isGeneralEvent"
            :entries="waitlistedRegistrations"
            @select="openSeatSheet($event, true)"
          />

          <PastRegistrationsCard :registrations="pastRegistrations" />
        </template>

        <template v-else>
          <p v-if="loadingEvents" class="empty-line">Loading events</p>
          <p v-else class="empty-line">No events yet. Create the first one.</p>

          <ActionDock
            :event="null"
            @open-events="openEventsSheet(false)"
            @open-signup="openSignupSheet"
            @open-create="openEventsSheet(true)"
          />
        </template>
      </div>
    </main>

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
        <EventPicker
          :events="events"
          :selected-event-id="selectedEventId"
          :loading="loadingEvents"
          @select="handleSelectEvent($event, true)"
        />

        <button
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
      <SignupForm
        v-if="selectedEvent"
        ref="signupFormRef"
        :event="selectedEvent"
        :signing-up="signingUp"
        :error="signupError"
        @submit="handleSignup"
      />
    </BottomSheet>

    <BottomSheet
      :open="sheet === 'seat' && activeSeat !== null"
      :title="activeSeat?.reg.name ?? ''"
      :subtitle="activeSeat?.reg.email ?? ''"
      :subtitle-mono="true"
      @close="closeSheet"
    >
      <div v-if="activeSeat" class="seat-sheet-body">
        <div class="seat-sheet-summary">
          <span
            v-if="!activeSeat.isWaitlist && isGeneralEvent"
            class="keycap keycap-place mono"
            aria-hidden="true"
          >
            {{ activeSeat.seatNumber ?? "" }}
          </span>

          <div
            v-else-if="!activeSeat.isWaitlist"
            class="seat-tile-mini"
            :class="{ 'is-past': selectedEvent?.is_past }"
            aria-hidden="true"
          >
            <span class="seat-tile-num mono">
              {{ activeSeat.seatNumber ?? "" }}
            </span>
            <span class="seat-tile-initials mono">
              {{ getInitials(activeSeat.reg.name) }}
            </span>
            <span class="seat-tile-cushion" />
          </div>

          <span v-else class="keycap mono" aria-hidden="true">
            {{ activeSeat.reg.waitlist_position ?? "" }}
          </span>

          <p class="seat-sheet-status">
            <template v-if="!activeSeat.isWaitlist">
              {{ isGeneralEvent ? "Place" : "Seat" }}
              <span class="mono">{{ activeSeat.seatNumber }}</span>
              · Confirmed
            </template>
            <template v-else>
              Waitlist<template v-if="activeSeat.reg.waitlist_position">
                #<span class="mono">{{
                  activeSeat.reg.waitlist_position
                }}</span>
              </template>
            </template>
          </p>
        </div>

        <button
          type="button"
          class="btn-danger btn-full"
          :disabled="seatActionBusy"
          @click="handleSeatAction"
        >
          {{ seatActionLabel }}
        </button>

        <p v-if="seatActionError" class="form-error" role="alert">
          <span class="status-dot-err" aria-hidden="true" />
          <span>{{ seatActionError }}</span>
        </p>
      </div>
    </BottomSheet>
  </div>
</template>
