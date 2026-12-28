<script setup lang="ts">
import { computed, ref } from "vue";
import type { EventSummary, FlowStep, Rules } from "../features/events/types";
import { toMajor, toMinor } from "../shared/format";
import { ApiError } from "../shared/http";
import { isNetworkError, serverUnreachable } from "../shared/offline";
import { looks } from "../look/look";
import { slugOf } from "../shared/slug";
import { patchEvent, saveTemplate } from "./api";
import { isoToLocalInput, localInputToIso } from "./datetime";
import BottomBar from "./components/BottomBar.vue";
import SelectField from "./components/SelectField.vue";
import Stepper from "./components/Stepper.vue";
import TextField from "./components/TextField.vue";

const props = defineProps<{ event: EventSummary }>();
const emit = defineEmits<{ saved: [event: EventSummary] }>();

const MAX_STEPS = 4;

const seated = computed(() => props.event.kind === "seated");

// Steps are edited with their options as one line per option.
interface StepDraft {
  key: string;
  title: string;
  kind: FlowStep["kind"];
  required: boolean;
  options: string;
}

function draftOf(event: EventSummary) {
  return {
    rules: { ...event.rules } as Rules,
    price: String(toMajor(event.price_minor, event.currency)),
    currency: event.currency,
    series: event.series,
    venue: event.venue,
    look: event.look,
    opens: event.booking_opens_at ? isoToLocalInput(event.booking_opens_at) : "",
    closes: event.booking_closes_at ? isoToLocalInput(event.booking_closes_at) : "",
    steps: event.flow_steps.map(
      (s): StepDraft => ({
        ...s,
        options: (s.options ?? []).map((o) => o.label).join("\n"),
      }),
    ),
  };
}

const draft = ref(draftOf(props.event));
const saving = ref(false);
const errorText = ref<string | null>(null);
const notice = ref<string | null>(null);

const conflictOptions = computed(() => {
  const lines: { value: Rules["conflict"]; label: string }[] = [
    { value: "event_line", label: "One waitlist: earliest gets any freed place" },
    { value: "no_line", label: "No waitlist: sold out is sold out" },
  ];
  if (seated.value && draft.value.rules.seat_choice === "pick") {
    lines.unshift({
      value: "seat_line",
      label: "A waitlist per seat: first in line for that seat",
    });
  }
  return lines;
});

/** Keeps the ids people already answered with when only other text changed. */
function stepsPayload(): FlowStep[] {
  return draft.value.steps.map((s, i) => {
    const before = props.event.flow_steps.find((o) => o.key === s.key);
    const step: FlowStep = {
      key: s.key || `${slugOf(s.title) || "step"}-${i + 1}`,
      title: s.title,
      kind: s.kind,
      required: s.required,
    };
    if (s.kind !== "text") {
      step.options = s.options
        .split("\n")
        .map((label) => label.trim())
        .filter(Boolean)
        .map((label, n) => ({
          id:
            before?.options?.find((o) => o.label === label)?.id ??
            `${slugOf(label) || "option"}-${n + 1}`,
          label,
        }));
    }
    return step;
  });
}

function addStep() {
  draft.value.steps.push({
    key: "",
    title: "",
    kind: "choice",
    required: false,
    options: "",
  });
}

async function run(action: () => Promise<void>) {
  if (saving.value) return;
  saving.value = true;
  errorText.value = null;
  notice.value = null;
  try {
    await action();
  } catch (e) {
    errorText.value = isNetworkError(e)
      ? null
      : e instanceof ApiError
        ? e.message
        : "Save failed";
  } finally {
    saving.value = false;
  }
}

function rulesPayload(): Rules {
  const rules = { ...draft.value.rules };
  if (!conflictOptions.value.some((o) => o.value === rules.conflict)) {
    rules.conflict = "event_line";
  }
  return rules;
}

function save() {
  return run(async () => {
    const d = draft.value;
    const updated = await patchEvent(props.event.id, {
      rules: rulesPayload(),
      flow_steps: stepsPayload(),
      price_minor: toMinor(Number(d.price) || 0, d.currency),
      series: d.series,
      venue: d.venue,
      look: d.look,
      booking_opens_at: d.opens ? localInputToIso(d.opens) : null,
      booking_closes_at: d.closes ? localInputToIso(d.closes) : null,
    });
    draft.value = draftOf(updated);
    notice.value = "Saved";
    emit("saved", updated);
  });
}

const templateName = ref("");

function saveAsTemplate() {
  return run(async () => {
    const e = props.event;
    const saved = await saveTemplate({
      key: slugOf(templateName.value),
      name: templateName.value.trim(),
      description: `Saved from ${e.title}`,
      kind: e.kind,
      seats_per_row: e.seats_per_row,
      row_labels: e.row_labels,
      aisle_after: e.aisle_after,
      capacity: e.capacity,
      rules: rulesPayload(),
      flow_steps: stepsPayload(),
      look: draft.value.look,
    });
    templateName.value = "";
    notice.value = `Template "${saved.name}" saved`;
  });
}
</script>

<template>
  <form class="adm-page-body" @submit.prevent="save">
    <SelectField
      v-if="seated"
      v-model="draft.rules.seat_choice"
      label="Seats"
      :options="[
        { value: 'pick', label: 'Guests pick their seat' },
        { value: 'assigned', label: 'First free seat is given out' },
      ]"
    />
    <SelectField
      v-model="draft.rules.conflict"
      label="When a place is contested"
      :options="conflictOptions"
    />
    <Stepper
      v-model="draft.rules.max_per_person"
      label="Bookings per person"
      :min="1"
      :max="10"
    />
    <Stepper
      v-if="seated && draft.rules.seat_choice === 'pick'"
      v-model="draft.rules.hold_minutes"
      label="Minutes to check out (0: default)"
      :min="0"
      :max="60"
    />
    <SelectField
      v-model="draft.rules.voucher"
      label="Vouchers"
      :options="[
        { value: 'off', label: 'Not used' },
        { value: 'optional', label: 'Optional' },
        { value: 'required', label: 'Only with a code' },
      ]"
    />

    <SelectField
      v-model="draft.rules.window"
      label="Booking window"
      :options="[
        { value: 'optional', label: 'Optional' },
        { value: 'required', label: 'Always set' },
      ]"
    />
    <TextField v-model="draft.opens" label="Booking opens" type="datetime-local" />
    <TextField v-model="draft.closes" label="Booking closes" type="datetime-local" />

    <TextField v-model="draft.price" :label="`Price (${draft.currency})`" type="number" />
    <TextField v-model="draft.series" label="Series" placeholder="Film or tour" />
    <TextField v-model="draft.venue" label="Venue" placeholder="Branch or hall" />
    <SelectField
      v-model="draft.look"
      label="Look of this event's page"
      :options="[
        { value: '', label: 'Same as the site' },
        ...looks.map((l) => ({ value: l.key, label: l.name })),
      ]"
    />

    <fieldset
      v-for="(step, i) in draft.steps"
      :key="i"
      class="adm-step"
    >
      <legend class="adm-field-label">Checkout step {{ i + 1 }}</legend>
      <TextField v-model="step.title" label="Question" required />
      <SelectField
        v-model="step.kind"
        label="Answer"
        :options="[
          { value: 'choice', label: 'One option' },
          { value: 'multi', label: 'Any options' },
          { value: 'text', label: 'Text' },
        ]"
      />
      <div v-if="step.kind !== 'text'" class="adm-field">
        <label class="adm-field-label" :for="`adm-step-${i}`">
          Options, one per line
        </label>
        <textarea
          :id="`adm-step-${i}`"
          v-model="step.options"
          class="adm-field-input adm-textarea"
          rows="3"
        />
      </div>
      <label class="adm-check">
        <input v-model="step.required" type="checkbox"> Needs an answer
      </label>
      <button
        type="button"
        class="adm-btn-quiet"
        @click="draft.steps.splice(i, 1)"
      >
        Remove step
      </button>
    </fieldset>
    <button
      v-if="draft.steps.length < MAX_STEPS"
      type="button"
      class="adm-btn-quiet"
      @click="addStep"
    >
      Add checkout step
    </button>

    <div class="adm-step">
      <TextField
        v-model="templateName"
        label="Save these rules as a template"
        placeholder="Template name"
      />
      <button
        type="button"
        class="adm-btn-quiet"
        :disabled="!slugOf(templateName) || saving || serverUnreachable"
        @click="saveAsTemplate"
      >
        Save template
      </button>
    </div>

    <p v-if="errorText" class="adm-error-line" role="alert">{{ errorText }}</p>
    <p v-else-if="notice" class="adm-secondary-line" role="status">{{ notice }}</p>

    <BottomBar>
      <button
        type="submit"
        class="adm-btn-primary"
        :disabled="saving || serverUnreachable"
      >
        Save rules
      </button>
    </BottomBar>
  </form>
</template>
