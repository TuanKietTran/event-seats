<script setup lang="ts">
import type { Picture } from "./art";

defineProps<{ picture: Picture }>();
</script>

<template>
  <p class="art-credit">
    <a :href="picture.source" target="_blank" rel="noopener">{{ picture.title }}</a>,
    {{ picture.artist }}, {{ picture.year }}
  </p>
</template>
