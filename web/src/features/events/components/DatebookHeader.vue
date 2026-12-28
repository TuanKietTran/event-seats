<script setup lang="ts">
import { computed } from "vue";
import { formatDate, formatMoney } from "../../../shared/format";
import { dateParts } from "../dates";
import { leftLabel } from "../facts";
import type { EventSummary } from "../types";

const props = defineProps<{ event: EventSummary }>();

const at = computed(() => dateParts(props.event.starts_at));
const lines = computed(() => {
  const e = props.event;
  const out = [e.is_past ? "Past" : leftLabel(e)];
  if (e.venue) out.unshift(e.venue);
  if (e.price_minor > 0) out.push(formatMoney(e.price_minor, e.currency));
  if (e.booking_closes_at && !e.is_past) out.push(`Book until ${formatDate(e.booking_closes_at)}`);
  return out;
});
</script>

<template>
  <header class="datebook">
    <span class="datebook-day">{{ at.day }}</span>
    <p class="datebook-when">
      <span>{{ at.weekday }}</span>
      <span>{{ at.month }}</span>
      <span>{{ at.time }}</span>
    </p>
    <div class="datebook-main">
      <h1 class="datebook-title">{{ event.title }}</h1>
      <p class="datebook-lines">
        <span v-for="line in lines" :key="line">{{ line }}</span>
      </p>
    </div>
  </header>
</template>
