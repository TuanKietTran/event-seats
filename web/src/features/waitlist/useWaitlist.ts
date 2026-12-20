import { computed, type Ref } from "vue";
import type { PublicRegistration } from "../registrations/types";

interface UseWaitlistOptions {
  registrations: Ref<PublicRegistration[]>;
}

export function useWaitlist(options: UseWaitlistOptions) {
  const waitlistedRegistrations = computed(() =>
    options.registrations.value
      .filter((r) => r.status === "waitlisted")
      .sort((a, b) => (a.waitlist_position ?? 0) - (b.waitlist_position ?? 0)),
  );

  return { waitlistedRegistrations };
}
