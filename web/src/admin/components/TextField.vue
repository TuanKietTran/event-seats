<script setup lang="ts">
import { useId } from "vue";

defineProps<{
  label: string;
  type?: "text" | "number" | "datetime-local";
  placeholder?: string;
  required?: boolean;
}>();

const model = defineModel<string>({ required: true });
const id = useId();
</script>

<template>
  <div class="adm-field">
    <label class="adm-field-label" :for="id">{{ label }}</label>
    <input
      :id="id"
      :value="model"
      class="adm-field-input"
      :type="type ?? 'text'"
      :min="type === 'number' ? 0 : undefined"
      :step="type === 'number' ? 'any' : undefined"
      :placeholder="placeholder"
      :required="required"
      autocomplete="off"
      @input="model = ($event.target as HTMLInputElement).value"
    >
  </div>
</template>
