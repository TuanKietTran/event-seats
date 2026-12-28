<script setup lang="ts">
import { ref } from "vue";
import { ApiError } from "../shared/http";
import OfflineBanner from "../shared/OfflineBanner.vue";
import { isNetworkError, serverUnreachable } from "../shared/offline";
import { siteName } from "../shared/site";
import { login } from "./auth";

const emit = defineEmits<{
  loggedIn: [];
}>();

const password = ref("");
const error = ref("");
const submitting = ref(false);

async function submit(): Promise<void> {
  if (submitting.value || password.value === "") return;
  submitting.value = true;
  error.value = "";
  try {
    await login(password.value);
    password.value = "";
    emit("loggedIn");
  } catch (err) {
    password.value = "";
    if (err instanceof ApiError && err.status === 401) {
      error.value = "Wrong password. Try again.";
    } else if (err instanceof ApiError && err.status === 429) {
      error.value = "Too many failed attempts. Wait a bit, then try again.";
    } else if (isNetworkError(err)) {
      error.value = "Paused while the server is unreachable.";
    } else if (err instanceof ApiError && err.status === 503) {
      error.value = "Admin login is disabled on this server.";
    } else {
      error.value = "Could not sign in. Check your connection and try again.";
    }
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <main class="adm-login">
    <OfflineBanner variant="admin" />
    <header class="adm-page-header">
      <span class="adm-meta">{{ siteName }} · Admin</span>
      <h1 class="adm-display-title">Sign in</h1>
    </header>

    <form class="adm-login-form" @submit.prevent="submit">
      <div class="adm-field">
        <label class="adm-field-label" for="admin-password">Password</label>
        <input
          id="admin-password"
          v-model="password"
          class="adm-field-input"
          type="password"
          autocomplete="current-password"
          autofocus
          :disabled="submitting"
        >
      </div>

      <p v-if="error" class="adm-error-line" role="alert">{{ error }}</p>

      <button
        type="submit"
        class="adm-btn-primary"
        :disabled="submitting || password === '' || serverUnreachable"
      >
        {{ submitting ? "Signing in…" : "Sign in" }}
      </button>

      <p v-if="serverUnreachable" class="adm-paused-note">
        Paused while the server is unreachable.
      </p>
    </form>
  </main>
</template>
