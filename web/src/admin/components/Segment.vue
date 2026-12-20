<script setup lang="ts">
const props = defineProps<{
  options: string[];
  modelValue: number;
  counts?: (number | undefined)[];
}>();

const emit = defineEmits<{
  "update:modelValue": [value: number];
}>();
</script>

<template>
  <div class="adm-segment" role="group">
    <button
      v-for="(option, index) in props.options"
      :key="option"
      type="button"
      class="adm-segment-item"
      :class="{ 'is-selected': modelValue === index }"
      :aria-pressed="modelValue === index"
      @click="emit('update:modelValue', index)"
    >
      <span class="adm-segment-label">{{ option }}</span>
      <span
        v-if="props.counts"
        class="adm-segment-count mono"
      >
        {{ props.counts[index] }}
      </span>
    </button>
  </div>
</template>