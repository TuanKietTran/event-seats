import { ref } from "vue";
import { ApiError } from "../../shared/http";
import type { PublicRegistration } from "../registrations/types";
import { createEvent, fetchEventDetail, listEvents } from "./api";
import type { CreateEventPayload, EventSummary } from "./types";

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

export function useEvents() {
  const events = ref<EventSummary[]>([]);
  const selectedEventId = ref<number | null>(null);
  const selectedEvent = ref<EventSummary | null>(null);
  const registrations = ref<PublicRegistration[]>([]);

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
      const idx = events.value.findIndex((e) => e.id === detail.event.id);
      if (idx >= 0) {
        events.value[idx] = detail.event;
      }
    } catch (err) {
      if (!silent) {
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
    try {
      const list = sortEvents(await listEvents());
      events.value = list;
      if (!keepSelection || selectedEventId.value === null) {
        selectedEventId.value = list[0]?.id ?? null;
      } else if (!list.some((e) => e.id === selectedEventId.value)) {
        selectedEventId.value = list[0]?.id ?? null;
      }
      if (selectedEventId.value !== null) {
        await loadEventDetail(selectedEventId.value, silent);
      } else {
        selectedEvent.value = null;
        registrations.value = [];
      }
      if (silent) {
        pageError.value = null;
      }
    } catch (err) {
      if (!silent) {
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
      createError.value =
        err instanceof ApiError || err instanceof Error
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
