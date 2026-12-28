import { ref } from "vue";
import { ApiError } from "../../shared/http";
import {
  isNetworkError,
  loadCopy,
  markUnreachable,
  saveCopy,
  serverUnreachable,
} from "../../shared/offline";
import { openingEvent } from "./rules";
import type { EventDetailResponse } from "./types";
import type { PublicRegistration } from "../registrations/types";
import { createEvent, fetchEventDetail, listEvents } from "./api";
import type { CreateEventPayload, EventSummary, SeatMap } from "./types";

function sortEvents(list: EventSummary[]): EventSummary[] {
  return [...list].sort((a, b) => {
    if (a.is_past !== b.is_past) {
      return a.is_past ? 1 : -1;
    }
    const timeA = new Date(a.starts_at).getTime();
    const timeB = new Date(b.starts_at).getTime();
    return a.is_past ? timeB - timeA : timeA - timeB;
  });
}

function seatMapOf(detail: Partial<SeatMap>): SeatMap {
  return {
    held_seats: detail.held_seats ?? [],
    taken_seats: detail.taken_seats ?? [],
    seat_waits: detail.seat_waits ?? {},
  };
}

export function useEvents() {
  const events = ref<EventSummary[]>([]);
  const selectedEventId = ref<number | null>(null);
  const selectedEvent = ref<EventSummary | null>(null);
  const registrations = ref<PublicRegistration[]>([]);
  const seatMap = ref<SeatMap>(seatMapOf({}));

  const loadingEvents = ref(false);
  const loadingDetail = ref(false);
  const pageError = ref<string | null>(null);

  const creatingEvent = ref(false);
  const createError = ref<string | null>(null);

  async function loadEventDetail(eventId: number, silent = false) {
    if (!silent) {
      loadingDetail.value = true;
    }
    try {
      const detail = await fetchEventDetail(eventId);
      selectedEvent.value = detail.event;
      registrations.value = detail.registrations;
      seatMap.value = seatMapOf(detail);
      const idx = events.value.findIndex((e) => e.id === detail.event.id);
      if (idx >= 0) {
        events.value[idx] = detail.event;
      }
      if (!serverUnreachable.value) {
        // Keep a local copy for offline use; emails stay out of it.
        saveCopy(`event:${eventId}`, {
          event: detail.event,
          ...seatMapOf(detail),
          registrations: detail.registrations.map((r) => ({
            ...r,
            email: "",
          })),
        });
      }
    } catch (err) {
      if (isNetworkError(err)) {
        const copy = loadCopy<EventDetailResponse>(`event:${eventId}`);
        if (copy) {
          selectedEvent.value = copy.data.event;
          registrations.value = copy.data.registrations;
          seatMap.value = seatMapOf(copy.data);
          markUnreachable(copy.savedAt);
        } else {
          markUnreachable();
        }
        pageError.value = null;
      } else if (!silent) {
        pageError.value =
          err instanceof Error ? err.message : "Failed to load event";
      }
    } finally {
      if (!silent) {
        loadingDetail.value = false;
      }
    }
  }

  async function refreshEvents(keepSelection = true, silent = false) {
    if (!silent) {
      loadingEvents.value = true;
      pageError.value = null;
    }
    const applyList = async (list: EventSummary[]) => {
      events.value = list;
      if (!keepSelection || selectedEventId.value === null) {
        selectedEventId.value = openingEvent(list)?.id ?? null;
      } else if (!list.some((e) => e.id === selectedEventId.value)) {
        selectedEventId.value = openingEvent(list)?.id ?? null;
      }
      if (selectedEventId.value !== null) {
        await loadEventDetail(selectedEventId.value, silent);
      } else {
        selectedEvent.value = null;
        registrations.value = [];
      }
    };
    try {
      const list = sortEvents(await listEvents());
      if (!serverUnreachable.value) {
        saveCopy("events", list);
      }
      await applyList(list);
      if (silent) {
        pageError.value = null;
      }
    } catch (err) {
      if (isNetworkError(err)) {
        // Server unreachable: show the last good copy (or an empty page)
        // with the offline banner instead of an error.
        const copy = loadCopy<EventSummary[]>("events");
        if (copy) {
          markUnreachable(copy.savedAt);
          await applyList(sortEvents(copy.data));
        } else {
          markUnreachable();
          if (events.value.length === 0) {
            selectedEvent.value = null;
            registrations.value = [];
          }
        }
        pageError.value = null;
      } else if (!silent) {
        pageError.value =
          err instanceof Error ? err.message : "Failed to load events";
      }
    } finally {
      if (!silent) {
        loadingEvents.value = false;
      }
    }
  }

  async function selectEvent(eventId: number) {
    selectedEventId.value = eventId;
    await loadEventDetail(eventId);
  }

  async function submitCreateEvent(
    payload: CreateEventPayload,
  ): Promise<boolean> {
    createError.value = null;
    creatingEvent.value = true;
    try {
      const created = await createEvent(payload);
      selectedEventId.value = created.id;
      await refreshEvents(true);
      return true;
    } catch (err) {
      createError.value = isNetworkError(err)
        ? "Paused while the server is unreachable."
        : err instanceof ApiError || err instanceof Error
          ? err.message
          : "Failed to create event";
      return false;
    } finally {
      creatingEvent.value = false;
    }
  }

  function clearCreateError() {
    createError.value = null;
  }

  return {
    events,
    selectedEventId,
    selectedEvent,
    registrations,
    seatMap,
    loadingEvents,
    loadingDetail,
    pageError,
    creatingEvent,
    createError,
    clearCreateError,
    loadEventDetail,
    refreshEvents,
    selectEvent,
    submitCreateEvent,
  };
}
