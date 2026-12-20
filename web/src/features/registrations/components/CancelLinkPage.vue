<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { ApiError } from "../../../shared/http";
import OfflineBanner from "../../../shared/OfflineBanner.vue";
import {
  isNetworkError,
  serverUnreachable,
  startOfflineWatch,
} from "../../../shared/offline";
import { confirmCancelLink, fetchCancelLink } from "../api";
import type { CancelLinkInfo } from "../types";

type PageState = "loading" | "ready" | "done" | "expired" | "error";

// The token lives only here, in memory, for the lifetime of this page.
// Never log it or persist it anywhere.
const token =
  new URLSearchParams(window.location.search).get("token") ?? "";

const state = ref<PageState>("loading");
const info = ref<CancelLinkInfo | null>(null);
const confirming = ref(false);

const canConfirm = computed(
  () =>
    state.value === "ready" &&
    info.value !== null &&
    info.value.status !== "cancelled",
);

function isGone(err: unknown): boolean {
  return err instanceof ApiError && (err.status === 410 || err.status === 404);
}

onMounted(() => {
  startOfflineWatch(() => {
    if (state.value === "loading" || state.value === "error") {
      void load();
    }
  });
  void load();
});

async function load() {
  if (!token) {
    state.value = "expired";
    return;
  }
  try {
    info.value = await fetchCancelLink(token);
    state.value = "ready";
  } catch (err) {
    // Unreachable server: keep waiting with the banner; the offline
    // watch retries every 15s. No error screen.
    state.value = isNetworkError(err)
      ? "loading"
      : isGone(err)
        ? "expired"
        : "error";
  }
}

async function confirm() {
  if (!token || confirming.value || !canConfirm.value) return;
  confirming.value = true;
  try {
    await confirmCancelLink(token);
    state.value = "done";
  } catch (err) {
    state.value = isNetworkError(err)
      ? "ready"
      : isGone(err)
        ? "expired"
        : "error";
  } finally {
    confirming.value = false;
  }
}
</script>

<template>
  <main class="cancel-page">
    <OfflineBanner />
    <div class="cancel-card" role="status">
      <p v-if="state === 'loading'" class="cancel-line">Loading…</p>

      <template v-else-if="state === 'ready' && info">
        <h1 class="cancel-title">Cancel your registration</h1>
        <p class="cancel-line">
          <strong>{{ info.event_title }}</strong>
        </p>
        <p class="cancel-line">Registered as {{ info.name }}</p>
        <button
          type="button"
          class="btn-danger btn-full"
          :disabled="confirming || serverUnreachable"
          @click="confirm"
        >
          {{ confirming ? "Cancelling" : "Confirm cancel" }}
        </button>
        <p v-if="serverUnreachable" class="paused-note">
          Paused while the server is unreachable.
        </p>
      </template>

      <template v-else-if="state === 'done'">
        <h1 class="cancel-title">Registration cancelled</h1>
        <p class="cancel-line">
          Your registration has been cancelled. Thanks for letting us know.
        </p>
      </template>

      <template v-else-if="state === 'expired'">
        <h1 class="cancel-title">Link no longer valid</h1>
        <p class="cancel-line">
          This link has expired or was already used.
        </p>
      </template>

      <template v-else>
        <h1 class="cancel-title">Something went wrong</h1>
        <p class="cancel-line">
          We could not process this link. Please try again later.
        </p>
      </template>

      <a class="btn-secondary btn-full cancel-home" href="/">Back home</a>
    </div>
  </main>
</template>