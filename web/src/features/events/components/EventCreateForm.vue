<script setup lang="ts">
import { serverUnreachable } from "../../../shared/offline";
import { onMounted, ref, useId } from "vue";
import { defaultStartsAtInput } from "../../../shared/format";
import type { CreateEventPayload, EventKind } from "../types";

defineProps<{
  creating: boolean;
  error: string | null;
}>();

const emit = defineEmits<{
  submit: [payload: CreateEventPayload];
  back: [];
}>();

const idPrefix = useId();
const title = ref("");
const startsAt = ref("");
const capacity = ref(5);
const kind = ref<EventKind>("seated");
const validationError = ref<string | null>(null);

const kindOptions: Array<{ value: EventKind; title: string; desc: string }> =
  [
    {
      value: "seated",
      title: "Seated",
      desc: "Seat map, each person gets a seat",
    },
    {
      value: "general",
      title: "General admission",
      desc: "No seat map, places are counted",
    },
  ] as const;

function isGeneral(): boolean {
  return kind.value === "general";
}

function reset() {
  title.value = "";
  capacity.value = 5;
  kind.value = "seated";
  startsAt.value = defaultStartsAtInput();
  validationError.value = null;
}

function handleSubmit() {
  validationError.value = null;
  const parsedDate = new Date(startsAt.value);
  if (Number.isNaN(parsedDate.getTime())) {
    validationError.value = "Pick a valid start date and time";
    return;
  }
  emit("submit", {
    title: title.value,
    starts_at: parsedDate.toISOString(),
    capacity: Number(capacity.value),
    kind: kind.value,
  });
}

onMounted(() => {
  startsAt.value = defaultStartsAtInput();
});

defineExpose({ reset });
</script>

<template>
  <form class="sheet-form" @submit.prevent="handleSubmit">
    <div class="field">
      <label :for="`${idPrefix}-title`">Title</label>
      <input
        :id="`${idPrefix}-title`"
        v-model="title"
        type="text"
        required
        autocomplete="off"
        enterkeyhint="next"
        placeholder="Evening recital"
      >
    </div>

    <div class="field">
      <label :for="`${idPrefix}-starts`">Starts at</label>
      <input
        :id="`${idPrefix}-starts`"
        v-model="startsAt"
        type="datetime-local"
        required
      >
    </div>

    <div class="field">
      <span id="${idPrefix}-kind-label" class="field-label">Type</span>
      <div class="type-cards" role="radiogroup" :aria-labelledby="`${idPrefix}-kind-label`">
        <button
          v-for="option in kindOptions"
          :key="option.value"
          type="button"
          role="radio"
          class="type-card"
          :class="{ 'is-selected': kind === option.value }"
          :aria-checked="kind === option.value ? 'true' : 'false'"
          @click="kind = option.value"
        >
          <span class="type-card-title">{{ option.title }}</span>
          <span class="type-card-desc">{{ option.desc }}</span>
        </button>
      </div>
    </div>

    <div class="field">
      <label :for="`${idPrefix}-cap`">{{ isGeneral() ? "Places" : "Seats" }}</label>
      <input
        :id="`${idPrefix}-cap`"
        v-model.number="capacity"
        type="number"
        inputmode="numeric"
        min="1"
        required
        enterkeyhint="done"
      >
    </div>

    <p v-if="isGeneral()" class="field-hint">
      Places are counted, not mapped. No seat numbers are assigned.
    </p>

    <p v-if="validationError || error" class="form-error" role="alert">
      <span class="status-dot-err" aria-hidden="true" />
      <span>{{ validationError || error }}</span>
    </p>

    <div class="form-actions">
      <button
        type="submit"
        class="btn-primary btn-full"
        :disabled="creating || serverUnreachable"
      >
        {{ creating ? "Creating" : "Create event" }}
      </button>
      <p v-if="serverUnreachable" class="paused-note">
        Paused while the server is unreachable.
      </p>
      <button
        type="button"
        class="btn-quiet btn-full"
        :disabled="creating"
        @click="emit('back')"
      >
        Back
      </button>
    </div>
  </form>
</template>
