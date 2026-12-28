<script setup lang="ts">
import { computed, onMounted } from "vue";
import { looks, PARTS, type Look, type PartName } from "../look/look";
import PageNav from "./PageNav.vue";
import "../look/looks-page.css";

// Every built-in look on a demo site of its own, and the way to the bot runs.
const SITES: Record<string, string> = {
  hall: "harbour-hall",
  cinema: "lantern-cinemas",
  studio: "north-studio",
  playhouse: "old-market-theatre",
  terrace: "riverside-ground",
  field: "long-sand",
  museum: "rain-museum",
  observatory: "hilltop-observatory",
  press: "paper-mill",
  ferry: "ferry-line",
  glasshouse: "glasshouse",
  basement: "low-ceiling",
  table: "long-table",
};

const shown = computed(() => looks.value.filter((l) => l.builtin && SITES[l.key]));

function partsOf(l: Look): string {
  const label = (part: PartName) => (PARTS[part] as Record<string, string>)[l[part]];
  return [label("theme"), label("type"), label("layout")].join(" · ");
}

onMounted(() => {
  document.title = "Demo sites, event-seats";
});
</script>

<template>
  <main class="looks-page">
    <PageNav />
    <header class="looks-head">
      <h1>{{ shown.length }} venues on one booking engine</h1>
      <p>
        Each is a working site with its own programme, rules and look. Open one
        and book. The people and events are made up.
      </p>
    </header>

    <ul class="looks-grid">
      <li v-for="l in shown" :key="l.key">
        <a :href="`/t/${SITES[l.key]}`" class="look-card">
          <img :src="`/looks/${l.key}.webp`" alt="" width="960" height="600" loading="lazy">
          <span class="look-name">{{ l.name }}</span>
          <span class="look-parts">{{ partsOf(l) }}</span>
        </a>
      </li>
    </ul>

    <section class="looks-section" aria-labelledby="runs-title">
      <h2 id="runs-title">Bot runs</h2>
      <p>A million bots at the door of each of the ten booking templates, recorded.</p>
      <a href="/demo/bots" class="look-card demo-runs">
        <img src="/bots/reel.jpg" alt="" loading="lazy">
        <span class="look-name">Watch the runs</span>
      </a>
    </section>
  </main>
</template>
