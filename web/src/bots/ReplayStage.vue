<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { describeRules, momentAt, timeAt, type Reel } from "./reel";

const props = defineProps<{ reel: Reel; position: number }>();

/** The crowd is drawn as 1,000 dots, whatever its size. */
const DOTS = 1000;
const COLUMNS = 40;

/** When each dot goes: a fixed shuffle, so the field thins out evenly. */
const leaves = Array.from({ length: DOTS }, (_, i) => i);
for (let i = DOTS - 1, seed = 7; i > 0; i--) {
  seed = (seed * 48271) % 2147483647;
  const j = seed % (i + 1);
  [leaves[i], leaves[j]] = [leaves[j], leaves[i]];
}

const hall = ref<HTMLCanvasElement | null>(null);
const crowd = ref<HTMLCanvasElement | null>(null);

const now = computed(() => momentAt(props.reel, timeAt(props.reel, props.position)));
const summary = computed(() => props.reel.summary);
const perDot = computed(() => Math.max(1, Math.round(summary.value.bots / DOTS)));
const clock = computed(() => {
  const s = Math.floor(now.value.ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
});
const count = (n: number) => n.toLocaleString("en-US");

interface Space {
  ctx: CanvasRenderingContext2D;
  width: number;
  height: number;
  color: (name: string) => string;
}

function open(canvas: HTMLCanvasElement | null): Space | null {
  const ctx = canvas?.getContext("2d");
  if (!canvas || !ctx) return null;
  const { width, height } = canvas.getBoundingClientRect();
  const scale = window.devicePixelRatio || 1;
  canvas.width = Math.round(width * scale);
  canvas.height = Math.round(height * scale);
  ctx.scale(scale, scale);
  const style = getComputedStyle(canvas);
  return { ctx, width, height, color: (name) => style.getPropertyValue(name).trim() };
}

function drawHall(): void {
  const space = open(hall.value);
  if (!space) return;
  const { ctx, width, height, color } = space;
  const { places } = now.value;
  const perRow = props.reel.per_row || Math.ceil(Math.sqrt((places.length * width) / height));
  const rows = Math.ceil(places.length / perRow);
  const aisle = props.reel.aisle > 0 ? 1 : 0;
  const cell = Math.min(width / (perRow + aisle), height / rows, 28);
  const gap = Math.max(1, cell * 0.16);
  const left = (width - cell * (perRow + aisle)) / 2;
  const paint = [color("--hairline-strong"), color("--lamp"), color("--lamp"), color("--text")];
  places.forEach((what, i) => {
    const col = i % perRow;
    const x = left + (col + (aisle && col >= props.reel.aisle ? 1 : 0)) * cell + gap / 2;
    const y = Math.floor(i / perRow) * cell + gap / 2;
    const side = cell - gap;
    ctx.beginPath();
    if (props.reel.kind === "general") ctx.arc(x + side / 2, y + side / 2, side / 2 - 0.5, 0, Math.PI * 2);
    else ctx.roundRect(x + 0.5, y + 0.5, side - 1, side - 1, Math.max(1, side * 0.2));
    if (what >= 2) {
      ctx.fillStyle = paint[what];
      ctx.fill();
    } else {
      ctx.strokeStyle = paint[what];
      ctx.lineWidth = 1;
      ctx.stroke();
    }
  });
}

function drawCrowd(): void {
  const space = open(crowd.value);
  if (!space) return;
  const { ctx, width, height, color } = space;
  const cell = Math.min(width / COLUMNS, height / (DOTS / COLUMNS));
  const here = Math.ceil(now.value.live / perDot.value);
  const there = color("--text-secondary");
  const gone = color("--hairline");
  for (let i = 0; i < DOTS; i++) {
    ctx.fillStyle = leaves[i] < here ? there : gone;
    ctx.beginPath();
    ctx.arc((i % COLUMNS) * cell + cell / 2, Math.floor(i / COLUMNS) * cell + cell / 2, cell * 0.28, 0, Math.PI * 2);
    ctx.fill();
  }
}

function draw(): void {
  drawHall();
  drawCrowd();
}

const resized = new ResizeObserver(draw);
onMounted(() => {
  if (hall.value) resized.observe(hall.value);
  if (crowd.value) resized.observe(crowd.value);
});
onBeforeUnmount(() => resized.disconnect());
watch(now, draw, { flush: "post" });
</script>

<template>
  <div class="stage">
    <header class="stage-head">
      <div>
        <h2 class="stage-title">{{ reel.title }}</h2>
        <p class="stage-rules">{{ describeRules(summary) }}</p>
      </div>
      <p class="stage-clock mono">{{ clock }}</p>
    </header>

    <div class="stage-hall">
      <canvas ref="hall" role="img" :aria-label="`${now.taken} of ${summary.capacity} places taken`" />
      <p class="stage-key">
        <span class="key key-held" />Being booked
        <span class="key key-taken" />Taken
        <span class="key key-passed" />Returned, given to the waitlist
      </p>
    </div>
    <div class="stage-crowd">
      <canvas ref="crowd" role="img" :aria-label="`${count(now.live)} bots on the site`" />
      <p class="stage-key">One dot is {{ count(perDot) }} {{ perDot === 1 ? "bot" : "bots" }}</p>
    </div>

    <dl class="stage-figures">
      <div>
        <dt>Bots on the site</dt>
        <dd>{{ count(now.live) }}</dd>
      </div>
      <div>
        <dt>Places taken</dt>
        <dd>{{ count(now.taken) }} of {{ count(summary.capacity) }}</dd>
      </div>
      <div>
        <dt>Waiting</dt>
        <dd>{{ count(now.waiting) }}</dd>
      </div>
      <div>
        <dt>Looks answered</dt>
        <dd>{{ count(now.looks) }}</dd>
      </div>
    </dl>
  </div>
</template>
