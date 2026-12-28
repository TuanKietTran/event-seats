<script setup lang="ts">
import { computed } from "vue";
import { pictureOf } from "../../../look/art";
import ArtCredit from "../../../look/ArtCredit.vue";
import ArtPicture from "../../../look/ArtPicture.vue";
import { look } from "../../../look/look";
import { factsOf } from "../facts";
import type { EventSummary } from "../types";

const props = defineProps<{ event: EventSummary }>();

const facts = computed(() => factsOf(props.event));
// The split layout already shows the picture.
const picture = computed(() =>
  look.value.layout === "split" ? null : pictureOf(props.event),
);
</script>

<template>
  <header class="scene" :class="{ 'has-art': picture }">
    <ArtPicture v-if="picture" :picture="picture" sizes="100vw" described eager />
    <div class="scene-text">
      <h1 class="scene-title">{{ event.title }}</h1>
      <dl class="poster-facts">
        <div v-for="[name, value] in facts" :key="name">
          <dt>{{ name }}</dt>
          <dd>{{ value }}</dd>
        </div>
      </dl>
      <ArtCredit v-if="picture" :picture="picture" />
    </div>
  </header>
</template>
