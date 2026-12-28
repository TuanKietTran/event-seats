<script setup lang="ts">
import { computed } from "vue";
import { factsOf } from "../facts";
import type { EventSummary } from "../types";

const props = defineProps<{ event: EventSummary }>();

const facts = computed(() => factsOf(props.event));
</script>

<template>
  <header class="poster">
    <h1 class="poster-title">{{ event.title }}</h1>
    <dl class="poster-facts">
      <div v-for="[name, value] in facts" :key="name">
        <dt>{{ name }}</dt>
        <dd>{{ value }}</dd>
      </div>
    </dl>
  </header>
</template>
