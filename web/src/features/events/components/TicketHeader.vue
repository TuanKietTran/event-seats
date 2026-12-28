<script setup lang="ts">
import { computed } from "vue";
import { formatDate, formatMoney } from "../../../shared/format";
import { dateParts } from "../dates";
import type { EventSummary } from "../types";

const props = defineProps<{ event: EventSummary }>();

const at = computed(() => dateParts(props.event.starts_at));
const left = computed(() => {
  const e = props.event;
  if (e.is_past) return "This event is over";
  const n = e.capacity - e.confirmed_count;
  const waiting = e.waitlisted_count > 0 ? `, ${e.waitlisted_count} waiting` : "";
  return (n > 0 ? `${n} of ${e.capacity} places left` : "Full") + waiting;
});
</script>

<template>
  <header class="ticket">
    <div class="ticket-main">
      <p v-if="event.venue" class="ticket-meta">{{ event.venue }}</p>
      <h1 class="ticket-title">{{ event.title }}</h1>
      <p class="ticket-meta">{{ left }}</p>
      <p v-if="event.booking_closes_at && !event.is_past" class="ticket-meta">
        Book until {{ formatDate(event.booking_closes_at) }}
      </p>
    </div>
    <div class="ticket-stub">
      <span class="ticket-day">{{ at.day }}</span>
      <span>{{ at.weekday }}, {{ at.month }}</span>
      <span>{{ at.time }}</span>
      <span v-if="event.price_minor > 0">
        {{ formatMoney(event.price_minor, event.currency) }}
      </span>
    </div>
  </header>
</template>
