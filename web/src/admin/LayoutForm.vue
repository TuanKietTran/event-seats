<script setup lang="ts">
import { computed, ref } from "vue";
import { ApiError, request } from "../shared/http";
import { isNetworkError, serverUnreachable } from "../shared/offline";
import type { EventSummary, RowLabel } from "../features/events/types";
import { resolveLayout, seatLabel } from "../features/events/layout";
import BottomBar from "./components/BottomBar.vue";
import MiniSeat from "./components/MiniSeat.vue";
import Segment from "./components/Segment.vue";
import Stepper from "./components/Stepper.vue";

const props = defineProps<{
  event: EventSummary;
}>();

const emit = defineEmits<{
  saved: [event: EventSummary];
}>();

const initialLayout = resolveLayout(props.event);

const seatsPerRow = ref(initialLayout.seats_per_row);
const aisleAfter = ref(initialLayout.aisle_after);
const rowLabels = ref<RowLabel>(initialLayout.row_labels);
const labelTab = computed({
  get: () => (rowLabels.value === "letters" ? 0 : 1),
  set: (v: number) => {
    rowLabels.value = v === 0 ? "letters" : "numbers";
  },
});

const layout = computed(() =>
  resolveLayout({
    kind: props.event.kind,
    seats_per_row: seatsPerRow.value,
    row_labels: rowLabels.value,
    aisle_after: aisleAfter.value,
  }),
);

const saving = ref(false);
const errorText = ref<string | null>(null);

const aisleMax = computed(() => Math.max(0, seatsPerRow.value - 1));
const aisle = computed(() => Math.min(aisleAfter.value, aisleMax.value));

const rowCount = computed(() =>
  Math.max(1, Math.ceil(props.event.capacity / seatsPerRow.value)),
);

const seatCountLine = computed(() => {
  const seats = `${props.event.capacity} seat${
    props.event.capacity === 1 ? "" : "s"
  }`;
  const rows =
    rowCount.value === 1 ? "1 row" : `${rowCount.value} rows`;
  return `${seats} in ${rows}`;
});

const MAX_PREVIEW_ROWS = 6;

const previewRowCount = computed(() =>
  Math.min(rowCount.value, MAX_PREVIEW_ROWS),
);

const previewSeatCount = computed(() =>
  Math.min(props.event.capacity, previewRowCount.value * seatsPerRow.value),
);

const overflowSeatCount = computed(
  () => props.event.capacity - previewSeatCount.value,
);

const previewRows = computed(() =>
  Array.from({ length: previewRowCount.value }, (_, row) =>
    Array.from(
      {
        length: Math.min(
          seatsPerRow.value,
          props.event.capacity - row * seatsPerRow.value,
        ),
      },
      (_, i) => {
        const seatNumber = row * seatsPerRow.value + i + 1;
        return {
          position: i + 1,
          seatNumber,
          label: seatLabel(seatNumber, layout.value),
        };
      },
    ),
  ),
);

function reset(): void {
  seatsPerRow.value = initialLayout.seats_per_row;
  aisleAfter.value = initialLayout.aisle_after;
  rowLabels.value = initialLayout.row_labels;
  errorText.value = null;
}

const dirty = computed(
  () =>
    seatsPerRow.value !== initialLayout.seats_per_row ||
    aisle.value !== initialLayout.aisle_after ||
    rowLabels.value !== initialLayout.row_labels,
);

const canSave = computed(
  () => dirty.value && !saving.value && !serverUnreachable.value,
);

async function save(): Promise<void> {
  if (!canSave.value) return;

  const patch: Record<string, unknown> = {};
  if (seatsPerRow.value !== initialLayout.seats_per_row) {
    patch.seats_per_row = seatsPerRow.value;
  }
  if (aisle.value !== initialLayout.aisle_after) {
    patch.aisle_after = aisle.value;
  }
  if (rowLabels.value !== initialLayout.row_labels) {
    patch.row_labels = rowLabels.value;
  }

  saving.value = true;
  errorText.value = null;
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
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <form class="adm-page-body adm-layout" @submit.prevent="save">
    <div class="adm-layout-controls">
      <Stepper
        v-model="seatsPerRow"
        label="Seats per row"
        :min="1"
        :max="20"
      />

      <div class="adm-field">
        <span class="adm-field-label">Row labels</span>
        <Segment v-model="labelTab" :options="['Letters', 'Numbers']" />
      </div>

      <Stepper
        v-model="aisleAfter"
        label="Aisle after seat"
        :min="0"
        :max="aisleMax"
      />
    </div>

    <div class="adm-layout-preview">
      <div class="adm-field">
        <span class="adm-field-label">Preview</span>
        <div class="adm-preview-box">
          <div
            v-for="(row, rowIndex) in previewRows"
            :key="rowIndex"
            class="adm-preview-row"
          >
            <template v-for="seat in row" :key="seat.position">
              <MiniSeat :label="seat.label" />
              <MiniSeat v-if="seat.position === aisle && aisle > 0" aisle />
            </template>
          </div>
        </div>
        <p v-if="overflowSeatCount > 0" class="adm-secondary-line">
          +{{ overflowSeatCount }} more
          {{ overflowSeatCount === 1 ? "seat" : "seats" }}
        </p>
        <p class="adm-secondary-line">{{ seatCountLine }}</p>
      </div>
    </div>

    <p v-if="errorText" class="adm-error-line adm-layout-full" role="alert">
      {{ errorText }}
    </p>

    <p v-if="serverUnreachable" class="adm-paused-note adm-layout-full">
      Paused while the server is unreachable.
    </p>

    <BottomBar class="adm-layout-full">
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