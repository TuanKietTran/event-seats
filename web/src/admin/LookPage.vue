<script setup lang="ts">
import { computed, ref, watch } from "vue";
import {
  looks,
  PARTS,
  siteLookKey,
  type Look,
  type PartName,
} from "../look/look";
import { ApiError } from "../shared/http";
import { serverUnreachable } from "../shared/offline";
import { toAddress } from "../shared/site";
import { slugOf } from "../shared/slug";
import { saveLook, setSiteLook } from "./api";
import SelectField from "./components/SelectField.vue";
import TextField from "./components/TextField.vue";
import TopBar from "./components/TopBar.vue";
import { navigate } from "./usePath";

// Pick a look for the site, change its parts, save the mix as a new one.
const groups: { title: string; parts: [PartName, string][] }[] = [
  {
    title: "Base theme",
    parts: [["theme", "Colors"], ["type", "Titles"], ["corners", "Corners"]],
  },
  {
    title: "Page",
    parts: [["layout", "Layout"], ["list", "Event list"]],
  },
  {
    title: "Event and booking",
    parts: [
      ["header", "Header"],
      ["art", "Pictures"],
      ["seats", "Seats"],
      ["booking", "Booking opens in"],
      ["flow", "Booking steps"],
    ],
  },
];

const inUse = computed(
  () => looks.value.find((l) => l.key === siteLookKey.value) ?? looks.value[0],
);
const draft = ref<Look>({ ...inUse.value });
const name = ref("");
const busy = ref(false);
const errorText = ref<string | null>(null);
const notice = ref<string | null>(null);

/** The saved look the draft started from. */
const start = computed(() => looks.value.find((l) => l.key === draft.value.key));
const changed = computed(
  () => JSON.stringify(start.value) !== JSON.stringify(draft.value),
);

const previewUrl = computed(
  () =>
    `${toAddress("/")}?look=${encodeURIComponent(JSON.stringify(draft.value))}`,
);

function choose(look: Look) {
  draft.value = { ...look };
  name.value = look.builtin ? "" : look.name;
}

function optionsOf(part: PartName) {
  return Object.entries(PARTS[part]).map(([value, label]) => ({ value, label }));
}

function setPart(part: PartName, value: string) {
  (draft.value as Record<PartName, string>)[part] = value;
}

watch(draft, () => (notice.value = null), { deep: true });

async function run(done: string, action: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  errorText.value = null;
  try {
    await action();
    notice.value = done;
  } catch (e) {
    errorText.value =
      e instanceof ApiError ? e.message : "Could not reach the server";
  } finally {
    busy.value = false;
  }
}

function save() {
  const title = name.value.trim();
  return run(`Saved as "${title}"`, async () => {
    const saved = await saveLook({
      ...draft.value,
      key: slugOf(title),
      name: title,
      builtin: false,
    });
    looks.value = [...looks.value.filter((l) => l.key !== saved.key), saved];
    choose(saved);
  });
}

function use() {
  return run("The site now has this look", async () => {
    await setSiteLook(draft.value.key);
    siteLookKey.value = draft.value.key;
  });
}
</script>

<template>
  <div class="adm-page">
    <TopBar title="Look" @back="navigate('/admin')" />
    <div class="adm-look">
      <div class="adm-page-body">
        <div class="adm-look-list" role="group" aria-label="Saved looks">
          <button
            v-for="l in looks"
            :key="l.key"
            type="button"
            class="adm-look-choice"
            :aria-pressed="l.key === draft.key"
            @click="choose(l)"
          >
            {{ l.name }}
            <span v-if="l.key === inUse.key" class="adm-secondary-line">In use</span>
          </button>
        </div>

        <fieldset v-for="g in groups" :key="g.title" class="adm-step">
          <legend class="adm-field-label">{{ g.title }}</legend>
          <SelectField
            v-for="[part, label] in g.parts"
            :key="part"
            :model-value="draft[part]"
            :label="label"
            :options="optionsOf(part)"
            @update:model-value="setPart(part, $event)"
          />
          <TextField
            v-if="g.title === 'Base theme'"
            v-model="draft.accent"
            label="Accent"
            placeholder="From the theme, or #d98ca6"
          />
        </fieldset>

        <p v-if="errorText" class="adm-error-line" role="alert">{{ errorText }}</p>
        <p v-if="notice" class="adm-secondary-line" role="status">{{ notice }}</p>

        <form v-if="changed" class="adm-step" @submit.prevent="save">
          <TextField v-model="name" label="Save this mix as" placeholder="Winter season" required />
          <button
            type="submit"
            class="adm-btn-primary"
            :disabled="busy || serverUnreachable || !slugOf(name)"
          >
            Save look
          </button>
        </form>
        <button
          v-else
          type="button"
          class="adm-btn-primary"
          :disabled="busy || serverUnreachable || draft.key === inUse.key"
          @click="use"
        >
          {{ draft.key === inUse.key ? "The site has this look" : "Use for the site" }}
        </button>
      </div>
      <iframe class="adm-look-preview" title="Preview of the site" :src="previewUrl" />
    </div>
  </div>
</template>
