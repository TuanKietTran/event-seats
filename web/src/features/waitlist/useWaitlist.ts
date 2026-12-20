import { computed, ref, type Ref } from "vue";
import { ApiError } from "../../shared/http";
import type { Registration } from "../registrations/types";
import { cancelWaitlistEntry } from "./api";

interface UseWaitlistOptions {
  selectedEventId: Ref<number | null>;
  registrations: Ref<Registration[]>;
  reloadEvent: (eventId: number) => Promise<void>;
}

export function useWaitlist(options: UseWaitlistOptions) {
  const leavingId = ref<number | null>(null);
  const waitlistError = ref<string | null>(null);

  const waitlistedRegistrations = computed(() =>
    options.registrations.value
      .filter((r) => r.status === "waitlisted")
      .sort((a, b) => (a.waitlist_position ?? 0) - (b.waitlist_position ?? 0)),
  );

  function clearWaitlistError() {
    waitlistError.value = null;
  }

  async function leaveWaitlist(reg: Registration): Promise<boolean> {
    const eventId = options.selectedEventId.value;
    if (eventId === null) return false;
    leavingId.value = reg.id;
    waitlistError.value = null;
    try {
      await cancelWaitlistEntry(reg.id);
      await options.reloadEvent(eventId);
      return true;
    } catch (err) {
      waitlistError.value =
        err instanceof ApiError || err instanceof Error
          ? err.message
          : "Cancel failed";
      return false;
    } finally {
      leavingId.value = null;
    }
  }

  // Re-fetch shortly after a confirmed seat is cancelled so asynchronous
  // FIFO waitlist promotion appears immediately.
  function schedulePromotionRefresh(eventId: number) {
    window.setTimeout(() => {
      if (options.selectedEventId.value === eventId) {
        void options.reloadEvent(eventId);
      }
    }, 450);
  }

  return {
    leavingId,
    waitlistError,
    waitlistedRegistrations,
    clearWaitlistError,
    leaveWaitlist,
    schedulePromotionRefresh,
  };
}
