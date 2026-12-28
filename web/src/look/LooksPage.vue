<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { collections } from "./art";
import ArtCredit from "./ArtCredit.vue";
import ArtPicture from "./ArtPicture.vue";
import { looks, PARTS, type Look, type PartName } from "./look";
import "./looks-page.css";

// A public tour of the looks: every built-in one on a demo site, a bench to
// mix the parts, and the pictures with their credits.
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

const shown = computed(() => looks.value.filter((l) => l.builtin));
const addressOf = (l: Look) => (SITES[l.key] ? `/t/${SITES[l.key]}` : "/");

function partsOf(l: Look): string {
  const label = (part: PartName) => (PARTS[part] as Record<string, string>)[l[part]];
  return [label("theme"), label("type"), label("layout")].join(" · ");
}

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
    <header class="looks-head">
      <p class="looks-site">event-seats</p>
      <h1>{{ shown.length }} looks, one booking engine</h1>
      <p>
        A look is a page template put together from ten smaller ones. Each of
        these is a working site with its own programme: open one and book.
      </p>
    </header>

    <ul class="looks-grid">
      <li v-for="l in shown" :key="l.key">
        <a :href="addressOf(l)" class="look-card">
          <img :src="`/looks/${l.key}.webp`" alt="" width="960" height="600" loading="lazy">
          <span class="look-name">{{ l.name }}</span>
          <span class="look-parts">{{ partsOf(l) }}</span>
        </a>
      </li>
    </ul>

    <section class="looks-section" aria-labelledby="mix-title">
      <h2 id="mix-title">Mix your own</h2>
      <p>Change any part and the site below follows. Nothing is saved.</p>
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
