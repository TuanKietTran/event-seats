<script setup lang="ts">
import { computed, ref } from "vue";
import { ApiError, request } from "../shared/http";
import { isNetworkError, serverUnreachable } from "../shared/offline";
import type { EventKind, EventSummary } from "../features/events/types";
import { isoToLocalInput, localInputToIso } from "./datetime";
import BottomBar from "./components/BottomBar.vue";
import Stepper from "./components/Stepper.vue";
import TypeOption from "./components/TypeOption.vue";

const props = defineProps<{
  event: EventSummary;
  kind: EventKind;
}>();

const emit = defineEmits<{
  saved: [event: EventSummary];
}>();

const title = ref(props.event.title);
const startsLocal = ref(isoToLocalInput(props.event.starts_at));
const capacity = ref(props.event.capacity);

const saving = ref(false);
const errorText = ref<string | null>(null);
const saveFailed = ref(false);

const dirty = computed(
  () =>
    title.value !== props.event.title ||
    startsLocal.value !== isoToLocalInput(props.event.starts_at) ||
    capacity.value !== props.event.capacity,
);

const canSave = computed(
  () => dirty.value && !saving.value && !serverUnreachable.value,
);

function reset(): void {
  title.value = props.event.title;
  startsLocal.value = isoToLocalInput(props.event.starts_at);
  capacity.value = props.event.capacity;
  errorText.value = null;
  saveFailed.value = false;
}

async function save(): Promise<void> {
  if (!canSave.value) return;

  const patch: Record<string, unknown> = {};
  if (title.value.trim() && title.value !== props.event.title) {
    patch.title = title.value.trim();
  }
  const startsIso = localInputToIso(startsLocal.value);
  if (startsIso && startsIso !== props.event.starts_at) {
    patch.starts_at = startsIso;
  }
  if (capacity.value !== props.event.capacity) {
    patch.capacity = capacity.value;
  }

  if (Object.keys(patch).length === 0) return;

  saving.value = true;
  errorText.value = null;
  saveFailed.value = false;
  try {
    const updated = await request<EventSummary>(
      `/api/events/${props.event.id}`,
      { method: "PATCH", body: JSON.stringify(patch) },
    );
    emit("saved", updated);
    reset();
  } catch (e) {
    errorText.value = isNetworkError(e)
      ? null
      : e instanceof ApiError
        ? e.message
        : "Save failed";
    saveFailed.value = true;
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <form class="adm-page-body" @submit.prevent="save">
    <div class="adm-field">
      <label class="adm-field-label" for="adm-title">Title</label>
      <input
        id="adm-title"
        v-model="title"
        class="adm-field-input"
        type="text"
        autocomplete="off"
      >
    </div>

    <div class="adm-field">
      <span class="adm-field-label">Type</span>
      <div class="adm-type-stack">
        <template v-if="kind === 'seated'">
          <TypeOption
            label="Seated"
            subline="Guests get a numbered seat"
            :selected="true"
            readonly
          />
          <TypeOption
            label="General admission"
            subline="Everyone stands, capacity capped"
            :selected="false"
            readonly
          />
        </template>
        <template v-else>
          <TypeOption
            label="General admission"
            subline="Everyone stands, capacity capped"
            :selected="true"
            readonly
          />
          <TypeOption
            label="Seated"
            subline="Guests get a numbered seat"
            :selected="false"
            readonly
          />
        </template>
      </div>
    </div>

    <div class="adm-field">
      <label class="adm-field-label" for="adm-starts">Starts at</label>
      <input
        id="adm-starts"
        v-model="startsLocal"
        class="adm-field-input"
        type="datetime-local"
      >
    </div>

    <Stepper
      v-model="capacity"
      :label="kind === 'seated' ? 'Seats' : 'Places'"
      :min="1"
      :max="100000"
    />

    <p v-if="errorText" class="adm-error-line" role="alert">
      {{ errorText }}
    </p>

    <p v-if="serverUnreachable" class="adm-paused-note">
      Paused while the server is unreachable.
    </p>

    <BottomBar>
      <div class="adm-bottombar-actions">
        <button
          type="button"
          class="adm-btn-quiet"
          :disabled="!dirty || saving"
          @click="reset"
        >
          Discard
        </button>
        <button type="submit" class="adm-btn-primary" :disabled="!canSave">
          Save changes
        </button>
      </div>
    </BottomBar>
  </form>
</template>