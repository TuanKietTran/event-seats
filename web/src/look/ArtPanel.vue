<script setup lang="ts">
import { computed } from "vue";
import { dateParts } from "../features/events/dates";
import type { EventSummary } from "../features/events/types";
import { pictureOf } from "./art";
import ArtCredit from "./ArtCredit.vue";
import ArtPicture from "./ArtPicture.vue";

// The side of the "split" layout: the event's picture, or its date set large.
const props = defineProps<{ event: EventSummary }>();

const picture = computed(() => pictureOf(props.event));
const at = computed(() => dateParts(props.event.starts_at));
</script>

<template>
  <figure class="art-panel">
    <template v-if="picture">
      <ArtPicture :picture="picture" sizes="(min-width: 960px) 40vw, 100vw" described eager />
      <figcaption><ArtCredit :picture="picture" /></figcaption>
    </template>
    <p v-else class="art-panel-date" aria-hidden="true">
      <span>{{ at.day }}</span>
      {{ at.month }}
    </p>
  </figure>
</template>
