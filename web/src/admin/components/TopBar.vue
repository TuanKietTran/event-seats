<script setup lang="ts">
defineProps<{
  title: string;
}>();

const emit = defineEmits<{
  back: [];
}>();
</script>

<template>
  <header class="adm-topbar">
    <button
      type="button"
      class="adm-iconbtn"
      aria-label="Back"
      @click="emit('back')"
    >
      <svg
        width="24"
        height="24"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="m15 18-6-6 6-6" />
      </svg>
    </button>
    <h1 class="adm-topbar-title">{{ title }}</h1>
  </header>
</template>