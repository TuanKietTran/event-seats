<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { createEvent, listTemplates } from "../features/events/api";
import type { EventKind, EventTemplate } from "../features/events/types";
import { defaultStartsAtInput, toMinor } from "../shared/format";
import { ApiError } from "../shared/http";
import { isNetworkError, serverUnreachable } from "../shared/offline";
import { isoToLocalInput, localInputToIso } from "./datetime";
import { navigate } from "./usePath";
import BottomBar from "./components/BottomBar.vue";
import Stepper from "./components/Stepper.vue";
import TextField from "./components/TextField.vue";
import TopBar from "./components/TopBar.vue";
import TypeOption from "./components/TypeOption.vue";

const emit = defineEmits<{
  created: [id: number];
}>();

const CURRENCY = "VND";
const HOUR_MS = 60 * 60 * 1000;

const templates = ref<EventTemplate[]>([]);
const template = ref<EventTemplate | null>(null);
const kind = ref<EventKind>("seated");
const title = ref("");
const startsLocal = ref(defaultStartsAtInput());
const capacity = ref(24);
const seatsPerRow = ref(8);
const price = ref("");
const series = ref("");
const venue = ref("");
const opensLocal = ref("");
const closesLocal = ref("");

// The blank template is the only one that leaves the type of event open.
const isCustom = computed(() => template.value?.key === "custom");
const needsWindow = computed(() => template.value?.rules.window === "required");

function choose(t: EventTemplate): void {
  template.value = t;
  kind.value = t.kind;
  capacity.value = t.capacity;
  seatsPerRow.value = t.seats_per_row ?? 8;
  if (t.rules.window === "required" && !closesLocal.value) {
    const starts = Date.parse(localInputToIso(startsLocal.value)) || Date.now();
    opensLocal.value = isoToLocalInput(new Date().toISOString());
    closesLocal.value = isoToLocalInput(new Date(starts - HOUR_MS).toISOString());
  }
}

onMounted(async () => {
  try {
    templates.value = await listTemplates();
    choose(templates.value[0]);
  } catch (e) {
    errorText.value = isNetworkError(e) ? null : "Could not load the templates";
  }
});

const saving = ref(false);
const errorText = ref<string | null>(null);

const canCreate = computed(
  () =>
    template.value !== null &&
    title.value.trim().length > 0 &&
    localInputToIso(startsLocal.value) !== "" &&
    capacity.value >= 1 &&
    !serverUnreachable.value,
);

async function create(): Promise<void> {
  if (!canCreate.value || saving.value) return;

  const seatedLayout =
    kind.value === "seated"
      ? {
          seats_per_row: seatsPerRow.value,
          row_labels: template.value?.row_labels ?? undefined,
          // Keep the aisle only while the row still reaches past it.
          aisle_after:
            (template.value?.aisle_after ?? 0) < seatsPerRow.value
              ? (template.value?.aisle_after ?? 0)
              : 0,
        }
      : {};
  const body = {
    template: template.value?.key,
    title: title.value.trim(),
    starts_at: localInputToIso(startsLocal.value),
    capacity: capacity.value,
    kind: kind.value,
    ...seatedLayout,
    series: series.value,
    venue: venue.value,
    price_minor: toMinor(Number(price.value) || 0, CURRENCY),
    currency: CURRENCY,
    booking_opens_at: localInputToIso(opensLocal.value) || undefined,
    booking_closes_at: localInputToIso(closesLocal.value) || undefined,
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
        <span class="adm-field-label">Template</span>
        <div class="adm-type-stack">
          <TypeOption
            v-for="t in templates"
            :key="t.key"
            :label="t.name"
            :subline="t.description"
            :selected="template?.key === t.key"
            @select="choose(t)"
          />
        </div>
      </div>

      <div v-if="isCustom" class="adm-field">
        <span class="adm-field-label">Type</span>
        <div class="adm-type-stack">
          <TypeOption
            label="Seated"
            subline="Guests get a numbered seat"
            :selected="kind === 'seated'"
            @select="kind = 'seated'"
          />
          <TypeOption
            label="General admission"
            subline="Everyone stands, capacity capped"
            :selected="kind === 'general'"
            @select="kind = 'general'"
          />
        </div>
      </div>

      <TextField v-model="title" label="Title" placeholder="Evening recital" />
      <TextField v-model="startsLocal" label="Starts at" type="datetime-local" />
      <template v-if="needsWindow">
        <TextField v-model="opensLocal" label="Booking opens" type="datetime-local" />
        <TextField v-model="closesLocal" label="Booking closes" type="datetime-local" />
      </template>
      <TextField v-model="price" :label="`Price (${CURRENCY})`" type="number" placeholder="Free" />
      <TextField v-model="series" label="Series" placeholder="Film or tour" />
      <TextField v-model="venue" label="Venue" placeholder="Branch or hall" />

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