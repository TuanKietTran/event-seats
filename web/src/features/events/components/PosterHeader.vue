<script setup lang="ts">
import { computed } from "vue";
import { formatDate, formatMoney } from "../../../shared/format";
import { dateParts } from "../dates";
import type { EventSummary } from "../types";

const props = defineProps<{ event: EventSummary }>();

const facts = computed(() => {
  const e = props.event;
  const at = dateParts(e.starts_at);
  const left = e.capacity - e.confirmed_count;
  const out: [string, string][] = [
    ["Date", `${at.weekday} ${at.day} ${at.month}`],
    ["Starts", at.time],
  ];
  if (e.venue) out.push(["Venue", e.venue]);
  if (e.price_minor > 0) out.push(["Price", formatMoney(e.price_minor, e.currency)]);
  if (e.is_past) out.push(["Status", "Past"]);
  else out.push(["Available", left > 0 ? `${left} of ${e.capacity}` : "Sold out"]);
  if (e.waitlisted_count > 0) out.push(["Waiting", String(e.waitlisted_count)]);
  if (e.booking_closes_at && !e.is_past) out.push(["Book until", formatDate(e.booking_closes_at)]);
  return out;
});
</script>

<template>
  <header class="poster">
    <h1 class="poster-title">{{ event.title }}</h1>
    <dl class="poster-facts">
      <div v-for="[name, value] in facts" :key="name">
        <dt>{{ name }}</dt>
        <dd>{{ value }}</dd>
      </div>
    </dl>
  </header>
</template>
