<script setup lang="ts">
import { computed, ref } from "vue";
import { createEvent } from "../features/events/api";
import { ApiError } from "../shared/http";
import { isNetworkError, serverUnreachable } from "../shared/offline";
import type { EventKind } from "../features/events/types";
import { defaultStartsAtInput } from "../shared/format";
import { localInputToIso } from "./datetime";
import { navigate } from "./usePath";
import BottomBar from "./components/BottomBar.vue";
import Stepper from "./components/Stepper.vue";
import TopBar from "./components/TopBar.vue";
import TypeOption from "./components/TypeOption.vue";

const emit = defineEmits<{
  created: [id: number];
}>();

const kindTab = ref(0);
const title = ref("");
const startsLocal = ref(defaultStartsAtInput());
const capacity = ref(24);
const seatsPerRow = ref(8);

const kind = computed<EventKind>(() =>
  kindTab.value === 1 ? "general" : "seated",
);

const saving = ref(false);
const errorText = ref<string | null>(null);

const canCreate = computed(
  () =>
    title.value.trim().length > 0 &&
    localInputToIso(startsLocal.value) !== "" &&
    capacity.value >= 1 &&
    !serverUnreachable.value,
);

async function create(): Promise<void> {
  if (!canCreate.value || saving.value) return;

  const body = {
    title: title.value.trim(),
    starts_at: localInputToIso(startsLocal.value),
    capacity: capacity.value,
    kind: kind.value,
    ...(kind.value === "seated" ? { seats_per_row: seatsPerRow.value } : {}),
  };

  saving.value = true;
  errorText.value = null;
  try {
    const created = await createEvent(body);
    emit("created", created.id);
    navigate(`/admin/events/${created.id}`);
  } catch (e) {
    errorText.value = isNetworkError(e)
      ? null
      : e instanceof ApiError
        ? e.message
        : "Could not create the event";
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div class="adm-page">
    <TopBar title="New event" @back="navigate('/admin')" />

    <form class="adm-page-body" @submit.prevent="create">
      <div class="adm-field">
        <span class="adm-field-label">Type</span>
        <div class="adm-type-stack">
          <TypeOption
            label="Seated"
            subline="Guests get a numbered seat"
            :selected="kind === 'seated'"
            @select="kindTab = 0"
          />
          <TypeOption
            label="General admission"
            subline="Everyone stands, capacity capped"
            :selected="kind === 'general'"
            @select="kindTab = 1"
          />
        </div>
      </div>

      <div class="adm-field">
        <label class="adm-field-label" for="adm-new-title">Title</label>
        <input
          id="adm-new-title"
          v-model="title"
          class="adm-field-input"
          type="text"
          placeholder="Evening recital"
          autocomplete="off"
        >
      </div>

      <div class="adm-field">
        <label class="adm-field-label" for="adm-new-starts">Starts at</label>
        <input
          id="adm-new-starts"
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

      <Stepper
        v-if="kind === 'seated'"
        v-model="seatsPerRow"
        label="Seats per row"
        :min="1"
        :max="20"
      />

      <p v-if="errorText" class="adm-error-line" role="alert">
        {{ errorText }}
      </p>

      <p v-if="serverUnreachable" class="adm-paused-note">
        Paused while the server is unreachable.
      </p>

      <BottomBar>
        <button
          type="submit"
          class="adm-btn-primary"
          :disabled="!canCreate || saving"
        >
          Create event
        </button>
      </BottomBar>
    </form>
  </div>
</template>