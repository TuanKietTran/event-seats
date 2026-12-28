<script setup lang="ts">
import type { Picture } from "./art";

defineProps<{
  picture: Picture;
  /** How wide it is shown, for the browser's choice of file. */
  sizes: string;
  /** Says what it shows, where it is more than decoration. */
  described?: boolean;
  eager?: boolean;
}>();
</script>

<template>
  <img
    class="art"
    :src="`/art/${picture.id}.webp`"
    :srcset="`/art/${picture.id}-s.webp 560w, /art/${picture.id}.webp ${picture.width}w`"
    :sizes="sizes"
    :width="picture.width"
    :height="picture.height"
    :alt="described ? `${picture.title}, ${picture.artist}` : ''"
    :loading="eager ? 'eager' : 'lazy'"
    :style="{ objectPosition: picture.focus }"
  >
</template>
