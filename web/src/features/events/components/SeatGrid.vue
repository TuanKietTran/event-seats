<script setup lang="ts">
import { computed } from "vue";
import { seatLabel } from "../layout";
import type { EventLayout, SeatMap } from "../types";

const props = defineProps<{
  capacity: number;
  seats: SeatMap;
  layout: EventLayout;
  isPast: boolean;
  /** Free seats can be picked. */
  pickable: boolean;
  /** Seats that are gone can be picked too, to wait for them. */
  linePerSeat: boolean;
  /** What is in front of the first row, if the map should say so. */
  front?: string;
}>();

const emit = defineEmits<{
  pick: [seat: string, free: boolean];
}>();

type State = "free" | "held" | "taken";

const tiles = computed(() => {
  const taken = new Set(props.seats.taken_seats);
  const held = new Set(props.seats.held_seats);
  const { seats_per_row: perRow, aisle_after: aisle } = props.layout;
  let nextFound = props.pickable || props.isPast;
  return Array.from({ length: props.capacity }, (_, i) => {
    const seat = seatLabel(i + 1, props.layout);
    const state: State = taken.has(seat)
      ? "taken"
      : held.has(seat)
        ? "held"
        : "free";
    // Without seat picking, the first free seat is the one given out next.
    const next = !nextFound && state === "free";
    nextFound ||= next;
    const waiting = props.seats.seat_waits[seat] ?? 0;
    const free = state === "free" && waiting === 0;
    return {
      seat,
      state,
      next,
      waiting,
      free,
      enabled: props.pickable && (free || props.linePerSeat),
      across: (((i % perRow) + 0.5) / perRow) * 2 - 1,
      aisle: aisle > 0 && (i % perRow) + 1 === aisle,
    };
  });
});

const summaryText = computed(() => {
  const unit = props.capacity === 1 ? "seat" : "seats";
  return `${props.seats.taken_seats.length} of ${props.capacity} ${unit} taken`;
});

function describe(tile: (typeof tiles.value)[number]): string {
  const state = tile.state === "held" ? "being booked" : tile.state;
  const waiting = tile.waiting > 0 ? `, ${tile.waiting} waiting` : "";
  return `Seat ${tile.seat}, ${state}${waiting}`;
}
</script>

<template>
  <section class="seat-section" aria-label="Seat map">
    <p class="sr-only">{{ summaryText }}</p>

    <div class="seat-scroll">
      <p v-if="front" class="seat-front">{{ front }}</p>
      <div
        class="seat-grid is-fixed"
        :class="{ 'is-dense': layout.seats_per_row > 8 }"
        :style="{ '--seats-per-row': layout.seats_per_row }"
      >
        <component
          :is="pickable ? 'button' : 'div'"
          v-for="tile in tiles"
          :key="tile.seat"
          :type="pickable ? 'button' : undefined"
          :role="pickable ? undefined : 'img'"
          class="seat-tile"
          :class="{
            'seat-tile-taken': tile.state === 'taken',
            'seat-tile-free': tile.state !== 'taken',
            'seat-tile-held': tile.state === 'held',
            'seat-tile-next': tile.next,
            'is-past': isPast,
            'is-aisle-after': tile.aisle,
          }"
          :style="{ '--across': tile.across }"
          :disabled="pickable ? !tile.enabled : undefined"
          :aria-label="describe(tile)"
          @click="tile.enabled && emit('pick', tile.seat, tile.free)"
        >
          <span class="seat-tile-label mono" aria-hidden="true">{{ tile.seat }}</span>
          <span v-if="tile.waiting > 0" class="seat-tile-waits mono" aria-hidden="true">
            +{{ tile.waiting }}
          </span>
          <span v-if="tile.next" class="seat-tile-next-label mono" aria-hidden="true">
            Next
          </span>
          <span class="seat-tile-cushion" aria-hidden="true" />
        </component>
      </div>
    </div>

    <p v-if="front" class="seat-legend" aria-hidden="true">
      <span class="seat-key seat-key-free" />Free
      <span class="seat-key seat-key-held" />Being booked
      <span class="seat-key" />Taken
    </p>
  </section>
</template>
