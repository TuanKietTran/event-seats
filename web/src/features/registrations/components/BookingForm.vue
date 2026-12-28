<script setup lang="ts">
import { computed, ref, useId } from "vue";
import { formatMoney } from "../../../shared/format";
import { ApiError } from "../../../shared/http";
import { serverUnreachable } from "../../../shared/offline";
import { bookingState, rulesOf } from "../../events/rules";
import type { EventSummary, FlowStep } from "../../events/types";
import { quoteVoucher } from "../api";
import type { SeatHold, SignupPayload, VoucherQuote } from "../types";

// One booking: the event's own steps one after the other, then checkout.
const props = defineProps<{
  event: EventSummary;
  hold: SeatHold | null;
  waitSeat: string | null;
  signingUp: boolean;
  error: string | null;
}>();

const emit = defineEmits<{
  submit: [payload: SignupPayload, onSuccess: () => void];
}>();

const idPrefix = useId();
const steps = props.event.flow_steps ?? [];
const index = ref(0);
const step = computed<FlowStep | undefined>(() => steps[index.value]);

const answers = ref<Record<string, string[]>>({});
const name = ref("");
const email = ref("");

const given = computed(() =>
  step.value ? (answers.value[step.value.key] ?? []) : [],
);
const canContinue = computed(
  () => !step.value?.required || given.value.some((a) => a.trim() !== ""),
);

function toggle(s: FlowStep, id: string) {
  const has = given.value.includes(id);
  if (s.kind === "choice") {
    answers.value[s.key] = has && !s.required ? [] : [id];
  } else {
    answers.value[s.key] = has
      ? given.value.filter((a) => a !== id)
      : [...given.value, id];
  }
}

const voucherRule = computed(() => rulesOf(props.event).voucher);
const code = ref("");
const quote = ref<VoucherQuote | null>(null);
const quotedCode = ref("");
const quoting = ref(false);
const voucherError = ref<string | null>(null);

async function applyVoucher() {
  const wanted = code.value.trim();
  if (!wanted || quoting.value) return;
  quoting.value = true;
  voucherError.value = null;
  quote.value = null;
  try {
    quote.value = await quoteVoucher(props.event.id, wanted);
    quotedCode.value = wanted;
  } catch (err) {
    voucherError.value =
      err instanceof ApiError ? err.message : "Could not check the code";
  } finally {
    quoting.value = false;
  }
}

const activeQuote = computed(() =>
  quote.value && quotedCode.value === code.value.trim() ? quote.value : null,
);

const heldUntil = computed(() =>
  props.hold
    ? new Intl.DateTimeFormat(undefined, {
        hour: "numeric",
        minute: "2-digit",
      }).format(new Date(props.hold.expires_at))
    : "",
);

const buttonLabel = computed(() => {
  if (props.signingUp) return "Booking";
  if (props.hold) return `Book seat ${props.hold.seat}`;
  if (props.waitSeat) return "Join the line for this seat";
  return bookingState(props.event).label;
});

function handleSubmit() {
  if (step.value) {
    if (canContinue.value) index.value += 1;
    return;
  }
  emit(
    "submit",
    {
      name: name.value,
      email: email.value,
      hold_token: props.hold?.hold_token,
      seat: props.waitSeat ?? undefined,
      voucher_code: code.value.trim() || undefined,
      answers: answers.value,
    },
    () => {},
  );
}
</script>

<template>
  <form class="sheet-form" @submit.prevent="handleSubmit">
    <p v-if="hold" class="field-hint">Kept for you until {{ heldUntil }}.</p>

    <fieldset v-if="step" :key="step.key" class="booking-step">
      <legend>
        {{ step.title }}
        <span v-if="!step.required" class="field-hint">Optional</span>
      </legend>
      <textarea
        v-if="step.kind === 'text'"
        :value="given[0] ?? ''"
        :aria-label="step.title"
        rows="3"
        maxlength="500"
        @input="answers[step.key] = [($event.target as HTMLTextAreaElement).value]"
      />
      <template v-else>
        <button
          v-for="option in step.options"
          :key="option.id"
          type="button"
          class="type-card"
          :class="{ 'is-selected': given.includes(option.id) }"
          :aria-pressed="given.includes(option.id)"
          @click="toggle(step, option.id)"
        >
          <span class="type-card-title">{{ option.label }}</span>
        </button>
      </template>
    </fieldset>

    <template v-else>
      <div class="field">
        <label :for="`${idPrefix}-name`">Name</label>
        <input
          :id="`${idPrefix}-name`"
          v-model="name"
          type="text"
          required
          autocomplete="name"
          enterkeyhint="next"
          placeholder="Ada Lovelace"
        >
      </div>

      <div class="field">
        <label :for="`${idPrefix}-email`">Email</label>
        <input
          :id="`${idPrefix}-email`"
          v-model="email"
          type="email"
          inputmode="email"
          required
          autocomplete="email"
          enterkeyhint="done"
          placeholder="ada@example.com"
        >
      </div>

      <div v-if="voucherRule !== 'off'" class="field">
        <label :for="`${idPrefix}-code`">
          Voucher code{{ voucherRule === "required" ? "" : " (optional)" }}
        </label>
        <div class="voucher-row">
          <input
            :id="`${idPrefix}-code`"
            v-model="code"
            type="text"
            :required="voucherRule === 'required'"
            autocomplete="off"
            autocapitalize="characters"
            spellcheck="false"
          >
          <button
            type="button"
            class="btn-secondary"
            :disabled="!code.trim() || quoting || serverUnreachable"
            @click="applyVoucher"
          >
            Check
          </button>
        </div>
        <p v-if="voucherError" class="form-error" role="alert">
          <span class="status-dot-err" aria-hidden="true" />
          <span>{{ voucherError }}</span>
        </p>
      </div>

      <p v-if="event.price_minor > 0" class="booking-total" role="status">
        <span>Total</span>
        <span>
          <s v-if="activeQuote && activeQuote.discount_minor > 0">
            {{ formatMoney(activeQuote.price_minor, activeQuote.currency) }}
          </s>
          {{ formatMoney(activeQuote?.total_minor ?? event.price_minor, event.currency) }}
        </span>
      </p>
    </template>

    <p v-if="error" class="form-error" role="alert">
      <span class="status-dot-err" aria-hidden="true" />
      <span>{{ error }}</span>
    </p>

    <div class="form-actions">
      <button
        v-if="index > 0"
        type="button"
        class="btn-quiet"
        @click="index -= 1"
      >
        Back
      </button>
      <button
        type="submit"
        class="btn-primary btn-full"
        :disabled="step ? !canContinue : signingUp || serverUnreachable"
      >
        {{ step ? "Continue" : buttonLabel }}
      </button>
    </div>
    <p v-if="serverUnreachable" class="paused-note">
      Paused while the server is unreachable.
    </p>
  </form>
</template>
