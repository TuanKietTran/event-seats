<script setup lang="ts">
const props = defineProps<{
  label: string;
  modelValue: number;
  min: number;
  max: number;
}>();

const emit = defineEmits<{
  "update:modelValue": [value: number];
}>();

function decrement(): void {
  const next = Math.max(props.min, props.modelValue - 1);
  if (next !== props.modelValue) emit("update:modelValue", next);
}

function increment(): void {
  const next = Math.min(props.max, props.modelValue + 1);
  if (next !== props.modelValue) emit("update:modelValue", next);
}
</script>

<template>
  <div class="adm-stepper">
    <span class="adm-stepper-label">{{ label }}</span>
    <div class="adm-stepper-box">
      <button
        type="button"
        class="adm-stepper-btn"
        aria-label="Decrease"
        :disabled="modelValue <= min"
        @click="decrement"
      >
        <svg
          width="20"
          height="20"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.5"
          stroke-linecap="round"
          aria-hidden="true"
        >
          <path d="M5 12h14" />
        </svg>
      </button>
      <span class="adm-stepper-value mono">{{ modelValue }}</span>
      <button
        type="button"
        class="adm-stepper-btn"
        aria-label="Increase"
        :disabled="modelValue >= max"
        @click="increment"
      >
        <svg
          width="20"
          height="20"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.5"
          stroke-linecap="round"
          aria-hidden="true"
        >
          <path d="M5 12h14" />
          <path d="M12 5v14" />
        </svg>
      </button>
    </div>
  </div>
</template>