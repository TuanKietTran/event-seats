<script setup lang="ts">
import { computed } from "vue";
import { formatDateTokens } from "./format";

const props = defineProps<{
  iso: string;
}>();

const tokens = computed(() => formatDateTokens(props.iso));
</script>

<template>
  <span>
    <template v-for="(token, idx) in tokens" :key="idx">
      <span v-if="token.numeric" class="mono">{{ token.text }}</span>
      <template v-else>{{ token.text }}</template>
    </template>
  </span>
</template>
