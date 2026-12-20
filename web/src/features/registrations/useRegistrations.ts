import { computed, ref, type Ref } from "vue";
import { ApiError } from "../../shared/http";
import type { EventSummary } from "../events/types";
import { cancelRegistration, signupForEvent } from "./api";
import type { Registration, SignupNotice, SignupPayload } from "./types";

interface UseRegistrationsOptions {
  selectedEvent: Ref<EventSummary | null>;
  registrations: Ref<Registration[]>;
  reloadEvent: (eventId: number) => Promise<void>;
  onSeatReleased: (eventId: number) => void;
}

export function useRegistrations(options: UseRegistrationsOptions) {
  const signingUp = ref(false);
  const signupNotice = ref<SignupNotice | null>(null);
  const cancellingId = ref<number | null>(null);
  const cancelError = ref<string | null>(null);

  const confirmedRegistrations = computed(() =>
    options.registrations.value.filter(
      (r) => r.status === "confirmed" || r.status === "promoted",
    ),
  );

  const pastRegistrations = computed(() =>
    options.registrations.value.filter(
      (r) => r.status === "cancelled" || r.status === "rejected",
    ),
  );

  function clearNotice() {
    signupNotice.value = null;
  }

  function clearCancelError() {
    cancelError.value = null;
  }

  async function submitSignup(payload: SignupPayload): Promise<boolean> {
    const event = options.selectedEvent.value;
    if (!event) return false;
    signupNotice.value = null;
    signingUp.value = true;
    try {
      const reg = await signupForEvent(event.id, payload);
      if (reg.status === "confirmed") {
        signupNotice.value = {
          kind: "ok",
          text:
            event.kind === "general"
              ? `${reg.name} has a place`
              : `${reg.name} has a seat`,
        };
      } else if (reg.status === "waitlisted") {
        signupNotice.value = {
          kind: "wait",
          text: reg.waitlist_position
            ? `${reg.name} is #${reg.waitlist_position} on the waitlist`
            : `${reg.name} is on the waitlist`,
        };
      }
      await options.reloadEvent(event.id);
      return true;
    } catch (err) {
      signupNotice.value = {
        kind: "err",
        text:
          err instanceof ApiError || err instanceof Error
            ? err.message
            : "Signup failed",
      };
      return false;
    } finally {
      signingUp.value = false;
    }
  }

  async function cancelSeat(reg: Registration): Promise<boolean> {
    const event = options.selectedEvent.value;
    if (!event) return false;
    cancellingId.value = reg.id;
    cancelError.value = null;
    try {
      await cancelRegistration(reg.id);
      await options.reloadEvent(event.id);
      options.onSeatReleased(event.id);
      return true;
    } catch (err) {
      cancelError.value =
        err instanceof ApiError || err instanceof Error
          ? err.message
          : "Cancel failed";
      return false;
    } finally {
      cancellingId.value = null;
    }
  }

  return {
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
  };
}
