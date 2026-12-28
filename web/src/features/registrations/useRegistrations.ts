import { computed, ref, type Ref } from "vue";
import { ApiError } from "../../shared/http";
import { isNetworkError } from "../../shared/offline";
import type { EventSummary } from "../events/types";
import { sendCancelLinkForEvent, signupForEvent } from "./api";
import type { PublicRegistration, SignupNotice, SignupPayload } from "./types";

interface UseRegistrationsOptions {
  selectedEvent: Ref<EventSummary | null>;
  registrations: Ref<PublicRegistration[]>;
  reloadEvent: (eventId: number) => Promise<void>;
}

export function useRegistrations(options: UseRegistrationsOptions) {
  const signingUp = ref(false);
  const signupNotice = ref<SignupNotice | null>(null);
  const sendingCancelLink = ref(false);
  const cancelError = ref<string | null>(null);

  const confirmedRegistrations = computed(() =>
    options.registrations.value.filter(
      (r) => r.status === "confirmed" || r.status === "promoted",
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
              : `${reg.name} has seat ${reg.seat}`,
        };
      } else if (reg.status === "waitlisted") {
        signupNotice.value = {
          kind: "wait",
          text: reg.waitlist_position
            ? `${reg.name} is #${reg.waitlist_position} in line${reg.wanted_seat ? ` for ${reg.wanted_seat}` : ""}`
            : `${reg.name} is on the waitlist`,
        };
      }
      await options.reloadEvent(event.id);
      return true;
    } catch (err) {
      signupNotice.value = {
        kind: "err",
        text: isNetworkError(err)
          ? "Paused while the server is unreachable."
          : err instanceof ApiError && err.kind === "hold_not_found"
            ? "The time to book this seat ran out. Pick a seat again."
          : err instanceof ApiError || err instanceof Error
            ? err.message
            : "Signup failed",
      };
      return false;
    } finally {
      signingUp.value = false;
    }
  }

  // Public cancel flow: ask for the signup email and email a one-time
  // cancel link. The endpoint always answers 202, so the only failure we
  // can surface is a network error. No token is ever stored or logged.
  async function requestCancelLink(email: string): Promise<boolean> {
    const event = options.selectedEvent.value;
    if (!event) return false;
    sendingCancelLink.value = true;
    cancelError.value = null;
    try {
      await sendCancelLinkForEvent(event.id, email.trim());
      return true;
    } catch (err) {
      cancelError.value = isNetworkError(err)
        ? "Paused while the server is unreachable."
        : err instanceof ApiError || err instanceof Error
          ? err.message
          : "Could not send the cancel link";
      return false;
    } finally {
      sendingCancelLink.value = false;
    }
  }

  return {
    signingUp,
    signupNotice,
    sendingCancelLink,
    cancelError,
    confirmedRegistrations,
    clearNotice,
    clearCancelError,
    submitSignup,
    requestCancelLink,
  };
}
