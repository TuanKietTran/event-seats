<script setup lang="ts">
import { computed } from "vue";

const SEGMENT_COUNT = 24;

const props = defineProps<{
  confirmedCount: number;
  capacity: number;
  waitlistedCount: number;
}>();

const free = computed(() =>
  Math.max(0, props.capacity - props.confirmedCount),
);
const isFull = computed(() => free.value === 0);

const segments = computed(() =>
  Array.from({ length: SEGMENT_COUNT }, (_, idx) => {
    const filledThrough = Math.min(
      SEGMENT_COUNT,
      Math.round((props.confirmedCount / Math.max(1, props.capacity)) * SEGMENT_COUNT),
    );
    return idx < filledThrough;
  }),
);

</script>

<template>
  <section class="capacity-meter" aria-label="Capacity">
    <p class="capacity-headline">
      <span class="capacity-number mono">{{ free }}</span>
      <span class="capacity-left">places left</span>
      <span class="capacity-of mono">of {{ capacity }}</span>
    </p>

    <div class="capacity-track" aria-hidden="true">
      <span
        v-for="(filled, idx) in segments"
        :key="idx"
        class="capacity-segment"
        :class="{ 'is-filled': filled }"
      />
    </div>

    <p class="capacity-caption">
      <template v-if="isFull">
        <span class="mono">{{ confirmedCount }}</span> taken<template
          v-if="waitlistedCount > 0"
        >
          · <span class="mono">{{ waitlistedCount }}</span> waiting
        </template>
      </template>
      <template v-else>
        <span class="mono">{{ confirmedCount }}</span> taken
      </template>
    </p>
  </section>
</template>