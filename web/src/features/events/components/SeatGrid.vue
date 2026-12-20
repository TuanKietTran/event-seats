<script setup lang="ts">
import { computed } from "vue";
import { getFirstName, getInitials } from "../../../shared/format";
import type { Registration } from "../../registrations/types";
import { seatLabel } from "../layout";
import type { EventLayout } from "../types";

const MAX_TILES = 40;

const props = defineProps<{
  registrations: Registration[];
  capacity: number;
  waitlistedCount: number;
  isPast: boolean;
  layout?: EventLayout;
}>();

const emit = defineEmits<{
  select: [registration: Registration];
}>();

const freeTotal = computed(() =>
  Math.max(0, props.capacity - props.registrations.length),
);

const visibleFreeCount = computed(() =>
  Math.max(0, Math.min(freeTotal.value, MAX_TILES - props.registrations.length)),
);

const overflowOpen = computed(() =>
  Math.max(0, freeTotal.value - visibleFreeCount.value),
);

const perRow = computed(() =>
  Math.max(1, props.layout?.seats_per_row ?? 8),
);

const rowLabels = computed(() => props.layout?.row_labels ?? "letters");

const aisleAfter = computed(() => props.layout?.aisle_after ?? 0);

const resolvedLayout = computed<EventLayout>(() => ({
  seats_per_row: perRow.value,
  row_labels: rowLabels.value,
  aisle_after: aisleAfter.value,
}));

const isDefaultLayout = computed(
  () =>
    perRow.value === 8 &&
    rowLabels.value === "letters" &&
    aisleAfter.value === 0,
);

const gridStyle = computed(() =>
  isDefaultLayout.value ? undefined : { "--seats-per-row": perRow.value },
);

const freeSlots = computed(() =>
  Array.from({ length: visibleFreeCount.value }, (_, idx) => {
    const seatNumber = props.registrations.length + idx + 1;
    return {
      seatNumber,
      label: seatLabel(seatNumber, resolvedLayout.value),
      isNext: !props.isPast && idx === 0,
    };
  }),
);

function isAisleAfter(index: number): boolean {
  return (
    aisleAfter.value > 0 &&
    ((index + 1) % perRow.value === aisleAfter.value ||
      (perRow.value === aisleAfter.value && (index + 1) % perRow.value === 0))
  );
}

const summaryText = computed(() => {
  const unit = props.capacity === 1 ? "seat" : "seats";
  const base = `${props.registrations.length} of ${props.capacity} ${unit} taken`;
  if (props.waitlistedCount > 0) {
    return `${base} · ${props.waitlistedCount} waiting`;
  }
  return base;
});
</script>

<template>
  <section class="seat-section" aria-label="Seat map">
    <p class="sr-only">{{ summaryText }}</p>

    <div class="seat-grid" :class="{ 'is-fixed': !isDefaultLayout }" :style="gridStyle">
      <button
        v-for="(reg, idx) in registrations"
        :key="reg.id"
        type="button"
        class="seat-tile seat-tile-taken"
        :class="{
          'is-past': isPast,
          'is-aisle-after': isAisleAfter(idx),
        }"
        :aria-label="`Seat ${seatLabel(idx + 1, resolvedLayout)}, ${reg.name}, confirmed. Manage`"
        @click="emit('select', reg)"
      >
        <span class="seat-tile-num mono" aria-hidden="true">
          {{ seatLabel(idx + 1, resolvedLayout) }}
        </span>
        <span class="seat-tile-initials mono" aria-hidden="true">
          {{ getInitials(reg.name) }}
        </span>
        <span class="seat-tile-name" aria-hidden="true">
          {{ getFirstName(reg.name) }}
        </span>
        <span class="seat-tile-cushion" aria-hidden="true" />
      </button>

      <div
        v-for="(slot, idx) in freeSlots"
        :key="`free-${slot.seatNumber}`"
        class="seat-tile seat-tile-free"
        :class="{
          'seat-tile-next': slot.isNext,
          'is-aisle-after': isAisleAfter(registrations.length + idx),
        }"
        aria-hidden="true"
      >
        <span class="seat-tile-free-num mono">{{ slot.label }}</span>
        <span v-if="slot.isNext" class="seat-tile-next-label mono">Next</span>
        <span class="seat-tile-cushion" />
      </div>
    </div>

    <p v-if="overflowOpen > 0" class="seat-grid-overflow">
      <span class="mono">+{{ overflowOpen }}</span> more
      {{ overflowOpen === 1 ? "seat" : "seats" }} open
    </p>
  </section>
</template>