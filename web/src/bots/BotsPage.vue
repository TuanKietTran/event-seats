<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import ReplayStage from "./ReplayStage.vue";
import { describeRules, type Reel, type Summary } from "./reel";
import "./bots.css";

/** How long a replay takes on screen. */
const PLAY_MS = 14_000;

const runs = ref<Summary[]>([]);
const reel = ref<Reel | null>(null);
const position = ref(0);
const playing = ref(false);
const failed = ref(false);

const total = computed(() => runs.value.reduce((n, r) => n + r.bots, 0));
const booked = computed(() => runs.value.reduce((n, r) => n + r.confirmed, 0));
const broken = computed(() => runs.value.reduce((n, r) => n + r.broken.length + r.errors, 0));
const count = (n: number) => n.toLocaleString("en-US");
const seconds = (n: number | undefined) => (n ? `${n.toFixed(n < 10 ? 1 : 0)} s` : "Not sold out");

async function read<T>(file: string): Promise<T> {
  const res = await fetch(`/bots/${file}.json`);
  if (!res.ok) throw new Error(`${file}: ${res.status}`);
  return (await res.json()) as T;
}

let frame = 0;
let last = 0;

function step(at: number): void {
  if (!playing.value) return;
  position.value = Math.min(1, position.value + (at - last) / PLAY_MS);
  last = at;
  if (position.value >= 1) playing.value = false;
  else frame = requestAnimationFrame(step);
}

function play(): void {
  if (position.value >= 1) position.value = 0;
  playing.value = true;
  last = performance.now();
  frame = requestAnimationFrame(step);
}

function pause(): void {
  playing.value = false;
  cancelAnimationFrame(frame);
}

async function show(name: string, at = 0): Promise<void> {
  pause();
  try {
    reel.value = await read<Reel>(name);
    position.value = at;
  } catch {
    failed.value = true;
  }
}

async function choose(name: string): Promise<void> {
  await show(name);
  history.replaceState(null, "", `#${name}`);
  if (!window.matchMedia("(prefers-reduced-motion: reduce)").matches) play();
}

/** "#cinema@0.4" opens a run at a moment. */
async function openAddress(): Promise<void> {
  const [name, at] = window.location.hash.slice(1).split("@");
  const known = runs.value.find((r) => r.name === name) ?? runs.value[0];
  if (!known) return;
  const moment = Math.min(1, Math.max(0, Number(at) || 0));
  if (reel.value?.summary.name === known.name) {
    pause();
    position.value = moment;
  } else {
    await show(known.name, moment);
  }
}

onMounted(async () => {
  document.title = "Bot runs, event-seats";
  try {
    runs.value = await read<Summary[]>("index");
    await openAddress();
  } catch {
    failed.value = true;
  }
  window.addEventListener("hashchange", openAddress);
});
onBeforeUnmount(() => {
  pause();
  window.removeEventListener("hashchange", openAddress);
});
</script>

<template>
  <main class="bots">
    <nav class="bots-nav"><a href="/">event-seats</a></nav>

    <header class="bots-head">
      <h1>{{ runs.length ? `${runs.length} sold-out nights, ${count(runs[0].bots)} bots at each door` : "Bot runs" }}</h1>
      <p>
        Each booking template got its own crowd, all let in at the same moment. The bots look, pick
        seats, check out, queue, bring friends and change their minds. They ran on a copy of this
        site on one laptop, never on the live one, and everything here is made up.
      </p>
    </header>

    <p v-if="failed" class="bots-note" role="alert">Could not load the recordings</p>

    <section v-if="reel" aria-label="Replay">
      <ReplayStage :reel="reel" :position="position" />
      <div class="bots-controls">
        <button type="button" class="btn-secondary" @click="playing ? pause() : play()">
          {{ playing ? "Pause" : position >= 1 ? "Play again" : "Play" }}
        </button>
        <input
          v-model.number="position"
          type="range"
          min="0"
          max="1"
          step="0.001"
          aria-label="Moment in the run"
          @pointerdown="pause"
        />
        <a :href="`/bots/${reel.summary.name}.mp4`">Video</a>
      </div>
    </section>

    <section v-if="runs.length" class="bots-section">
      <h2>The runs</h2>
      <div class="bots-scroll">
        <table>
          <thead>
            <tr>
              <th scope="col">Template</th>
              <th scope="col" class="num">Places</th>
              <th scope="col" class="num">Sold out in</th>
              <th scope="col" class="num">Waiting</th>
              <th scope="col" class="num">Off the waitlist</th>
              <th scope="col" class="num">Looks per second</th>
              <th scope="col" class="num">Slowest 1% of looks</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in runs" :key="r.name" :class="{ 'is-shown': reel?.summary.name === r.name }">
              <th scope="row">
                <button type="button" @click="choose(r.name)">{{ r.name[0].toUpperCase() + r.name.slice(1) }}</button>
                <span>{{ describeRules(r) }}</span>
              </th>
              <td class="num">{{ count(r.capacity) }}</td>
              <td class="num">{{ seconds(r.sold_out_seconds) }}</td>
              <td class="num">{{ count(r.waiting) }}</td>
              <td class="num">{{ count(r.promoted) }}</td>
              <td class="num">{{ count(r.looks_per_second) }}</td>
              <td class="num">{{ r.look_p99_ms }} ms</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="bots-note">
        {{ count(total) }} bots in all, {{ count(booked) }} places sold,
        {{ broken === 0 ? "no request failed and no rule broke" : `${count(broken)} problems` }}. All bots
        of a run are on the site together; the server works on up to {{ runs[0].peak_in_flight }} of
        their requests at once and the rest wait their turn.
      </p>
    </section>

    <section class="bots-section">
      <h2>All runs in one video</h2>
      <video controls preload="none" :poster="`/bots/reel.jpg`" :src="`/bots/reel.mp4`" />
    </section>

    <section class="bots-section bots-text">
      <h2>What was checked after every run</h2>
      <ul>
        <li>No seat sold twice, and never more bookings than places</li>
        <li>Nobody over the limit per person, and no code used more often than it allows</li>
        <li>Every booking a bot was told about is still there, on the same seat</li>
        <li>No free place while somebody waits for it, and nobody overtaken in line</li>
      </ul>
      <p>
        Besides the ten templates, 500 bots went through each of the 240 combinations of seating,
        waitlist, voucher, booking window, limit, hold and checkout question. Each recording was
        also sent again, request by request, to a fresh event: every answer was the same.
      </p>
      <h2>What the bots found</h2>
      <ul>
        <li>
          Returned seats waited behind confirmation mails, up to 30 seconds in a rush. They have a
          queue of their own now
        </li>
        <li>
          Somebody whose request arrived first but was handled second could overtake the waitlist.
          The order is now the one in which the event took them
        </li>
        <li>
          One busy event could use up every database connection, so other pages stalled. With 20,000
          bots the slowest 1% of looks went from 203 ms to 12 ms
        </li>
      </ul>
    </section>
  </main>
</template>
