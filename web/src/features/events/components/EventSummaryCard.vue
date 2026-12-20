<script setup lang="ts">
import { computed } from "vue";
import FormattedDate from "../../../shared/FormattedDate.vue";
import type { EventSummary } from "../types";

const props = defineProps<{
  event: EventSummary;
}>();

const summaryWord = computed(() =>
  props.event.kind === "general"
    ? "places"
    : props.event.capacity === 1
      ? "seat"
      : "seats",
);
</script>

<template>
  <header class="event-header">
    <p class="event-date">
      <FormattedDate :iso="event.starts_at" />
      <template v-if="event.is_past"> · Past</template>
    </p>

    <h1 class="event-title">{{ event.title }}</h1>

    <p class="event-summary-line">
      <span class="mono">{{ event.confirmed_count }}</span> of
      <span class="mono">{{ event.capacity }}</span>
      {{ summaryWord }} taken<template
        v-if="event.waitlisted_count > 0"
      >
        · <span class="mono">{{ event.waitlisted_count }}</span> waiting
      </template>
    </p>
  </header>
</template>
