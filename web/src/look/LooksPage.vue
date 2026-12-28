<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { collections } from "./art";
import PageNav from "../demo/PageNav.vue";
import ArtCredit from "./ArtCredit.vue";
import ArtPicture from "./ArtPicture.vue";
import { looks, PARTS, type Look, type PartName } from "./look";
import "./looks-page.css";

// Where a layout is chosen: a bench to mix the parts of a look on a working
// site, and the pictures with their credits. The demo sites are at /demo.
const shown = computed(() => looks.value.filter((l) => l.builtin));
const parts: [PartName, string][] = [
  ["theme", "Colors"], ["type", "Titles"], ["corners", "Corners"],
  ["layout", "Layout"], ["list", "Event list"], ["header", "Header"],
  ["art", "Pictures"], ["seats", "Seats"], ["booking", "Booking opens in"],
  ["flow", "Booking steps"],
];
const venues = [
  ["old-market-theatre", "Theatre, seats given out"],
  ["harbour-hall", "Concerts, pick a seat"],
  ["lantern-cinemas", "Cinema, pick a seat"],
  ["glasshouse", "Gardens, general admission"],
];

const mix = ref<Look>({ ...looks.value[0] });
const venue = ref(venues[0][0]);

function setPart(part: PartName, value: string) {
  (mix.value as Record<PartName, string>)[part] = value;
}

function start(key: string) {
  const from = shown.value.find((l) => l.key === key);
  if (from) mix.value = { ...from };
}

/** Any variant of every part: how mixes nobody planned hold together. */
function shuffle() {
  for (const [part] of parts) {
    const all = Object.keys(PARTS[part]);
    setPart(part, all[Math.floor(Math.random() * all.length)]);
  }
}

const mixUrl = computed(() => {
  const chosen = Object.fromEntries(parts.map(([part]) => [part, mix.value[part]]));
  return `/t/${venue.value}?look=${encodeURIComponent(JSON.stringify(chosen))}`;
});

const pictureCount = Object.values(collections).flat().length;

onMounted(() => {
  document.title = "Looks, event-seats";
  start("playhouse");
});
</script>

<template>
  <main class="looks-page">
    <PageNav />
    <header class="looks-head">
      <h1>Choose a look</h1>
      <p>
        A look is a page template put together from ten smaller ones. Start from
        one of {{ shown.length }}, change any part, and the site follows.
        Nothing is saved.
      </p>
    </header>

    <section class="looks-mix" aria-label="Mix a look">
      <div class="mix">
        <div class="mix-parts">
          <label>
            <span>Start from</span>
            <select
              :value="mix.key"
              @change="start(($event.target as HTMLSelectElement).value)"
            >
              <option v-for="l in shown" :key="l.key" :value="l.key">{{ l.name }}</option>
            </select>
          </label>
          <label>
            <span>Site</span>
            <select v-model="venue">
              <option v-for="[slug, label] in venues" :key="slug" :value="slug">{{ label }}</option>
            </select>
          </label>
          <label v-for="[part, label] in parts" :key="part">
            <span>{{ label }}</span>
            <select
              :value="mix[part]"
              @change="setPart(part, ($event.target as HTMLSelectElement).value)"
            >
              <option v-for="(name, value) in PARTS[part]" :key="value" :value="value">{{ name }}</option>
            </select>
          </label>
          <button type="button" class="btn-secondary" @click="shuffle">Shuffle all parts</button>
          <a class="mix-open" :href="mixUrl" target="_blank" rel="noopener">Open this mix</a>
        </div>
        <iframe class="mix-view" title="The site in this mix" loading="lazy" :src="mixUrl" />
      </div>
    </section>

    <section class="looks-section" aria-labelledby="art-title">
      <h2 id="art-title">Pictures</h2>
      <p>
        {{ pictureCount }} public domain works from the
        <a href="https://www.clevelandart.org/open-access" target="_blank" rel="noopener">Cleveland Museum of Art's open access collection</a>
        (CC0), cropped to fit. Each event of a site gets one.
      </p>
      <div v-for="(pictures, key) in collections" :key="key" class="art-set">
        <h3>{{ (PARTS.art as Record<string, string>)[key] }}</h3>
        <ul>
          <li v-for="p in pictures" :key="p.id">
            <ArtPicture :picture="p" sizes="200px" />
            <ArtCredit :picture="p" />
          </li>
        </ul>
      </div>
    </section>
  </main>
</template>
