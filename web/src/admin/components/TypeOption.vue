<script setup lang="ts">
defineProps<{
  label: string;
  subline?: string;
  selected: boolean;
  readonly?: boolean;
}>();

const emit = defineEmits<{
  select: [];
}>();
</script>

<template>
  <button
    type="button"
    class="adm-type-option"
    :class="{ 'is-selected': selected, 'is-readonly': readonly }"
    :aria-pressed="selected"
    :disabled="readonly"
    @click="emit('select')"
  >
    <span class="adm-type-option-main">
      <span class="adm-type-option-label">{{ label }}</span>
      <span v-if="subline" class="adm-type-option-sub">{{ subline }}</span>
    </span>
    <span
      class="adm-type-option-check"
      :class="{ 'is-on': selected }"
      aria-hidden="true"
    >
      <svg
        width="20"
        height="20"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-linecap="round"
        stroke-linejoin="round"
      >
        <path d="M20 6 9 17l-5-5" />
      </svg>
    </span>
  </button>
</template>