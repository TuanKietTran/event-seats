<script setup lang="ts">
defineProps<{
  title: string;
  dateLine: string;
  statusLine: string;
  active?: boolean;
}>();

const emit = defineEmits<{
  select: [];
}>();
</script>

<template>
  <button
    type="button"
    class="adm-event-row"
    :class="{ 'is-active': active }"
    @click="emit('select')"
  >
    <span class="adm-event-row-main">
      <span class="adm-event-row-title">{{ title }}</span>
      <span class="adm-event-row-date">{{ dateLine }}</span>
      <span class="adm-event-row-status">{{ statusLine }}</span>
    </span>
    <svg
      class="adm-event-row-chevron"
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="m9 18 6-6-6-6" />
    </svg>
  </button>
</template>