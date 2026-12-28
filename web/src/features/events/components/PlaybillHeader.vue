<script setup lang="ts">
import { computed } from "vue";
import { formatDate, formatMoney } from "../../../shared/format";
import { leftLabel } from "../facts";
import type { EventSummary } from "../types";

const props = defineProps<{ event: EventSummary }>();

const foot = computed(() => {
  const e = props.event;
  const out = [e.is_past ? "Past" : leftLabel(e)];
  if (e.price_minor > 0) out.unshift(formatMoney(e.price_minor, e.currency));
  if (e.booking_closes_at && !e.is_past) out.push(`Book until ${formatDate(e.booking_closes_at)}`);
  return out;
});
</script>

<template>
  <header class="playbill">
    <p v-if="event.venue" class="playbill-venue">{{ event.venue }}</p>
    <h1 class="playbill-title">{{ event.title }}</h1>
    <p class="playbill-when">{{ formatDate(event.starts_at) }}</p>
    <p class="playbill-foot">
      <span v-for="part in foot" :key="part">{{ part }}</span>
    </p>
  </header>
</template>
