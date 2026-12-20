<script setup lang="ts">
defineProps<{
  label?: string;
  aisle?: boolean;
}>();
</script>

<template>
  <span v-if="aisle" class="adm-mini-seat-aisle" aria-hidden="true" />
  <span v-else class="adm-mini-seat" aria-hidden="true">
    <span class="adm-mini-seat-label mono">{{ label }}</span>
    <span class="adm-mini-seat-bar" />
  </span>
</template>