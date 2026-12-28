<script setup lang="ts">
import { computed } from "vue";
import { pictureOf } from "../../../look/art";
import ArtCredit from "../../../look/ArtCredit.vue";
import ArtPicture from "../../../look/ArtPicture.vue";
import { look } from "../../../look/look";
import { factsOf } from "../facts";
import type { EventSummary } from "../types";

// A picture shown whole, with a label next to it as on a museum wall.
const props = defineProps<{ event: EventSummary }>();

const facts = computed(() => factsOf(props.event));
const picture = computed(() =>
  look.value.layout === "split" ? null : pictureOf(props.event),
);
</script>

<template>
  <header class="plate">
    <figure v-if="picture" class="plate-art">
      <ArtPicture :picture="picture" sizes="(min-width: 960px) 50vw, 100vw" described eager />
      <figcaption><ArtCredit :picture="picture" /></figcaption>
    </figure>
    <div class="plate-label">
      <h1 class="plate-title">{{ event.title }}</h1>
      <dl class="poster-facts">
        <div v-for="[name, value] in facts" :key="name">
          <dt>{{ name }}</dt>
          <dd>{{ value }}</dd>
        </div>
      </dl>
    </div>
  </header>
</template>
