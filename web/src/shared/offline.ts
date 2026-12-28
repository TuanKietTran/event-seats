import { computed, ref } from "vue";
import { siteSlug } from "./site";

// Shared "server unreachable" state. Availability over consistency: when a
// fetch fails at the network level (or the service worker serves a cached
// copy), the UI keeps showing the last known data with a quiet banner and
// pauses writes instead of showing an error screen.

export const serverUnreachable = ref(false);
export const savedDataAt = ref<number | null>(null);
const bannerDismissed = ref(false);

export const offlineBannerVisible = computed(
  () => serverUnreachable.value && !bannerDismissed.value,
);

export function markUnreachable(savedAt?: number | null): void {
  serverUnreachable.value = true;
  if (savedAt !== undefined) {
    savedDataAt.value = savedAt;
  }
}

export function markReachable(): void {
  serverUnreachable.value = false;
  bannerDismissed.value = false;
}

export function dismissOfflineBanner(): void {
  bannerDismissed.value = true;
}

// An HTTP error means the server answered; anything else (fetch TypeError,
// abort) means it could not be reached at all.
export function isNetworkError(err: unknown): boolean {
  if (err !== null && typeof err === "object" && "status" in err) {
    return typeof (err as { status: unknown }).status !== "number";
  }
  return true;
}

const STORAGE_PREFIX = siteSlug
  ? `event-seats:t:${siteSlug}:`
  : "event-seats:";

interface SavedCopy<T> {
  savedAt: number;
  data: T;
}

export function saveCopy<T>(key: string, data: T): void {
  try {
    const copy: SavedCopy<T> = { savedAt: Date.now(), data };
    window.localStorage.setItem(STORAGE_PREFIX + key, JSON.stringify(copy));
    if (!serverUnreachable.value) {
      savedDataAt.value = copy.savedAt;
    }
  } catch {
    // Storage full or unavailable; the in-memory state still works.
  }
}

export function loadCopy<T>(key: string): SavedCopy<T> | null {
  try {
    const raw = window.localStorage.getItem(STORAGE_PREFIX + key);
    if (!raw) return null;
    const copy = JSON.parse(raw) as SavedCopy<T>;
    if (typeof copy.savedAt !== "number" || !("data" in copy)) return null;
    return copy;
  } catch {
    return null;
  }
}

let watchStarted = false;

// While unreachable, retry every 15s; also react to the browser going
// offline/online. The retry callback should re-run the page's normal load.
export function startOfflineWatch(retry: () => void): void {
  if (watchStarted) return;
  watchStarted = true;
  if (!navigator.onLine) {
    markUnreachable();
  }
  window.addEventListener("offline", () => markUnreachable());
  window.addEventListener("online", () => retry());
  window.setInterval(() => {
    if (serverUnreachable.value) retry();
  }, 15_000);
}
