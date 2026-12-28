<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import type { EventSummary } from "../features/events/types";
import { formatMoney, toMinor } from "../shared/format";
import { ApiError } from "../shared/http";
import { serverUnreachable } from "../shared/offline";
import {
  createVoucher,
  fetchVoucherSheet,
  setVoucherActive,
  voucherSheetUrl,
  type Voucher,
  type VoucherSheet,
} from "./api";
import SelectField from "./components/SelectField.vue";
import TextField from "./components/TextField.vue";

// The codes that work for this event and who used them.
const props = defineProps<{ event: EventSummary }>();

const sheet = ref<VoucherSheet | null>(null);
const errorText = ref<string | null>(null);
const busy = ref(false);

async function run(action: () => Promise<unknown>): Promise<boolean> {
  if (busy.value) return false;
  busy.value = true;
  errorText.value = null;
  try {
    await action();
    sheet.value = await fetchVoucherSheet(props.event.id);
    return true;
  } catch (e) {
    errorText.value =
      e instanceof ApiError ? e.message : "Could not reach the server";
    return false;
  } finally {
    busy.value = false;
  }
}

onMounted(() => run(async () => {}));

type Scope = "event" | "series" | "all";

const code = ref("");
const label = ref("");
const kind = ref<Voucher["kind"]>("percent");
const value = ref("10");
const maxUses = ref("");
const scope = ref<Scope>("event");

const scopeOptions = computed(() => {
  const out: { value: Scope; label: string }[] = [
    { value: "event", label: "This event" },
  ];
  if (props.event.series) {
    out.push({ value: "series", label: `Every "${props.event.series}" event` });
  }
  out.push({ value: "all", label: "Every event" });
  return out;
});

async function add() {
  const { currency, series, id } = props.event;
  const ok = await run(() =>
    createVoucher({
      code: code.value,
      label: label.value,
      kind: kind.value,
      value:
        kind.value === "percent"
          ? Math.round(Number(value.value))
          : toMinor(Number(value.value), currency),
      currency: kind.value === "amount" ? currency : "",
      max_uses: maxUses.value ? Math.round(Number(maxUses.value)) : null,
      all_events: scope.value === "all",
      series: scope.value === "series" ? series : "",
      event_ids: scope.value === "event" ? [id] : [],
    }),
  );
  if (ok) {
    code.value = "";
    label.value = "";
  }
}

function worth(v: Voucher): string {
  return v.kind === "percent"
    ? `${v.value}% off`
    : `${formatMoney(v.value, v.currency)} off`;
}

function usage(v: VoucherSheet["vouchers"][number]): string {
  const total = v.max_uses ? `${v.used} of ${v.max_uses}` : `${v.used}`;
  return `${v.used_here} used here, ${total} in total`;
}
</script>

<template>
  <div class="adm-page-body">
    <p v-if="event.rules.voucher === 'off'" class="adm-secondary-line">
      This event does not take vouchers. Turn them on under Rules.
    </p>

    <p v-if="errorText" class="adm-error-line" role="alert">{{ errorText }}</p>

    <template v-if="sheet">
      <p v-if="sheet.vouchers.length === 0" class="adm-empty-line">
        No voucher works here yet
      </p>
      <ul v-else class="adm-signup-list">
        <li v-for="v in sheet.vouchers" :key="v.id" class="adm-voucher-row">
          <span class="adm-signup-main">
            <span class="adm-signup-name mono">{{ v.code }}</span>
            <span class="adm-secondary-line">
              {{ worth(v) }}{{ v.label ? ` · ${v.label}` : "" }}
            </span>
            <span class="adm-secondary-line">
              {{ usage(v) }}<template v-if="v.discount_here_minor > 0">,
                {{ formatMoney(v.discount_here_minor, event.currency) }} given</template>
            </span>
          </span>
          <button
            type="button"
            class="adm-btn-quiet"
            :disabled="busy || serverUnreachable"
            @click="run(() => setVoucherActive(v.id, !v.active))"
          >
            {{ v.active ? "Stop" : "Start" }}
          </button>
        </li>
      </ul>

      <template v-if="sheet.entries.length > 0">
        <h2 class="adm-field-label">Bookings with a voucher</h2>
        <ul class="adm-signup-list">
          <li
            v-for="entry in sheet.entries"
            :key="entry.registration_id"
            class="adm-voucher-row"
          >
            <span class="adm-signup-main">
              <span class="adm-signup-name">{{ entry.name }}</span>
              <span class="adm-secondary-line">
                <span class="mono">{{ entry.code }}</span>
                {{ entry.seat ? `· seat ${entry.seat}` : "" }}
                {{ entry.released_at ? "· cancelled, use given back" : "" }}
              </span>
            </span>
            <span class="adm-secondary-line">
              {{ formatMoney(entry.discount_minor, event.currency) }}
            </span>
          </li>
        </ul>
        <a class="adm-btn-quiet" :href="`${voucherSheetUrl(event.id)}?format=csv`" download>
          Download sheet (CSV)
        </a>
      </template>
    </template>

    <form class="adm-step" @submit.prevent="add">
      <TextField v-model="code" label="New voucher code" placeholder="EARLY10" required />
      <TextField v-model="label" label="Note" />
      <SelectField
        v-model="kind"
        label="Discount"
        :options="[
          { value: 'percent', label: 'Percent' },
          { value: 'amount', label: `Amount in ${event.currency}` },
        ]"
      />
      <TextField v-model="value" label="Value" type="number" required />
      <TextField v-model="maxUses" label="Total uses" type="number" placeholder="No limit" />
      <SelectField v-model="scope" label="Works for" :options="scopeOptions" />
      <button
        type="submit"
        class="adm-btn-primary"
        :disabled="busy || serverUnreachable"
      >
        Add voucher
      </button>
    </form>
  </div>
</template>
