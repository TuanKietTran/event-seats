<script setup lang="ts">
import { computed, ref, useId } from "vue";
import { serverUnreachable } from "../../../shared/offline";
import type { EventSummary } from "../../events/types";
import type { SignupPayload } from "../types";

const props = defineProps<{
  event: EventSummary;
  signingUp: boolean;
  error: string | null;
}>();

const emit = defineEmits<{
  submit: [payload: SignupPayload, onSuccess: () => void];
}>();

const idPrefix = useId();
const name = ref("");
const email = ref("");

const isFull = computed(
  () => props.event.confirmed_count >= props.event.capacity,
);

const reserveLabel = computed(() =>
  props.event.kind === "general" ? "Reserve place" : "Reserve seat",
);

const buttonLabel = computed(() => {
  if (props.signingUp) {
    return isFull.value ? "Joining" : "Reserving";
  }
  return isFull.value ? "Join waitlist" : reserveLabel.value;
});

function clear() {
  name.value = "";
  email.value = "";
}

function handleSubmit() {
  emit("submit", { name: name.value, email: email.value }, () => {
    clear();
  });
}

defineExpose({ clear });
</script>

<template>
  <form class="sheet-form" @submit.prevent="handleSubmit">
    <div class="field">
      <label :for="`${idPrefix}-name`">Name</label>
      <input
        :id="`${idPrefix}-name`"
        v-model="name"
        type="text"
        required
        autocomplete="name"
        enterkeyhint="next"
        placeholder="Ada Lovelace"
      >
    </div>

    <div class="field">
      <label :for="`${idPrefix}-email`">Email</label>
      <input
        :id="`${idPrefix}-email`"
        v-model="email"
        type="email"
        inputmode="email"
        required
        autocomplete="email"
        enterkeyhint="done"
        placeholder="ada@example.com"
      >
    </div>

    <p v-if="error" class="form-error" role="alert">
      <span class="status-dot-err" aria-hidden="true" />
      <span>{{ error }}</span>
    </p>

    <button
      type="submit"
      class="btn-primary btn-full"
      :disabled="signingUp || serverUnreachable"
    >
      {{ buttonLabel }}
    </button>
    <p v-if="serverUnreachable" class="paused-note">
      Paused while the server is unreachable.
    </p>
  </form>
</template>
