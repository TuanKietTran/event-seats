<script setup lang="ts" generic="T extends string">
import { useId } from "vue";

defineProps<{
  label: string;
  options: { value: T; label: string }[];
}>();

const model = defineModel<T>({ required: true });
const id = useId();
</script>

<template>
  <div class="adm-field">
    <label class="adm-field-label" :for="id">{{ label }}</label>
    <select :id="id" v-model="model" class="adm-field-input">
      <option v-for="o in options" :key="o.value" :value="o.value">
        {{ o.label }}
      </option>
    </select>
  </div>
</template>
