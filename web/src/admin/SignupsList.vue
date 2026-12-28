<script setup lang="ts">
import { computed, ref } from "vue";
import { ApiError } from "../shared/http";
import { isNetworkError, serverUnreachable } from "../shared/offline";
import { cancelRegistration } from "../features/registrations/api";
import type { EventSummary } from "../features/events/types";
import type { Registration } from "../features/registrations/types";
import { formatMoney, getInitials } from "../shared/format";
import BottomSheet from "../shared/BottomSheet.vue";
import SearchField from "./components/SearchField.vue";
import Segment from "./components/Segment.vue";

const props = defineProps<{
  event: EventSummary;
  registrations: Registration[];
}>();

const emit = defineEmits<{
  changed: [];
}>();

const kind = computed(() => props.event.kind);

const confirmed = computed(() =>
  props.registrations.filter(
    (r) => r.status === "confirmed" || r.status === "promoted",
  ),
);
const waitlisted = computed(() =>
  props.registrations.filter((r) => r.status === "waitlisted"),
);

const query = ref("");

function matches(reg: Registration): boolean {
  const q = query.value.trim().toLowerCase();
  if (!q) return true;
  return (
    reg.name.toLowerCase().includes(q) || reg.email.toLowerCase().includes(q)
  );
}

const shownConfirmed = computed(() => confirmed.value.filter(matches));
const shownWaitlisted = computed(() => waitlisted.value.filter(matches));

const tab = ref(0);
const unit = computed(() => (kind.value === "seated" ? "seats" : "places"));

const summaryLine = computed(() => {
  const taken = `${confirmed.value.length} of ${props.event.capacity} ${unit.value} taken`;
  return `${taken} · ${waitlisted.value.length} waiting`;
});

const confirmedWithKeys = computed(() =>
  shownConfirmed.value.map((reg, index) => ({
    reg,
    key: reg.seat ?? String(index + 1),
  })),
);

const waitlistedWithKeys = computed(() =>
  shownWaitlisted.value.map((reg, index) => ({
    reg,
    key: String(reg.waitlist_position ?? index + 1),
  })),
);

const rows = computed(() =>
  tab.value === 0 ? confirmedWithKeys.value : waitlistedWithKeys.value,
);

const selected = ref<Registration | null>(null);
const cancelling = ref(false);
const cancelError = ref<string | null>(null);

function openSheet(reg: Registration): void {
  selected.value = reg;
  cancelError.value = null;
}

const selectedKey = computed(() => {
  if (!selected.value) return "";
  if (selected.value.status === "waitlisted") {
    return `#${selected.value.waitlist_position ?? ""}`;
  }
  const index = confirmed.value.findIndex((r) => r.id === selected.value?.id);
  if (index < 0) return "";
  return selected.value.seat ?? String(index + 1);
});

const selectedStatusLine = computed(() => {
  const reg = selected.value;
  if (!reg) return "";
  if (reg.status === "waitlisted") {
    const seat = reg.wanted_seat ? ` for ${reg.wanted_seat}` : "";
    return `${selectedKey.value}${seat} · Waitlisted`;
  }
  const prefix = kind.value === "seated" ? "Seat" : "Place";
  return `${prefix} ${selectedKey.value} · Confirmed`;
});

// What the person chose on the way, in the words of the event's steps.
const selectedAnswers = computed(() => {
  const answers = selected.value?.answers ?? {};
  return props.event.flow_steps
    .filter((step) => answers[step.key])
    .map((step) => {
      const given = answers[step.key].map(
        (id) => step.options?.find((o) => o.id === id)?.label ?? id,
      );
      return `${step.title}: ${given.join(", ")}`;
    });
});

const selectedPrice = computed(() => {
  const reg = selected.value;
  if (!reg || !reg.price_minor) return "";
  const { currency } = props.event;
  const total = formatMoney(reg.price_minor - reg.discount_minor, currency);
  return reg.discount_minor > 0
    ? `${total} (${formatMoney(reg.discount_minor, currency)} off)`
    : total;
});

async function cancelSeat(): Promise<void> {
  const reg = selected.value;
  if (!reg || cancelling.value || serverUnreachable.value) return;
  cancelling.value = true;
  cancelError.value = null;
  try {
    await cancelRegistration(reg.id);
    selected.value = null;
    emit("changed");
  } catch (e) {
    cancelError.value = isNetworkError(e)
      ? null
      : e instanceof ApiError
        ? e.message
        : kind.value === "seated"
          ? "Could not cancel the seat"
          : "Could not cancel the place";
  } finally {
    cancelling.value = false;
  }
}
</script>

<template>
  <div class="adm-page-body">
    <p class="adm-secondary-line">{{ summaryLine }}</p>

    <SearchField v-model="query" />

    <Segment
      v-model="tab"
      :options="['Confirmed', 'Waitlist']"
      :counts="[confirmed.length, waitlisted.length]"
    />

    <p v-if="rows.length === 0" class="adm-empty-line">
      {{ query.trim() ? "No matches" : `No one is ${tab === 0 ? "confirmed" : "waitlisted"}` }}
    </p>

    <ul class="adm-signup-list">
      <li v-for="{ reg, key } in rows" :key="reg.id">
        <button
          type="button"
          class="adm-signup-row"
          @click="openSheet(reg)"
        >
          <span class="adm-signup-key mono">{{ key }}</span>
          <span class="adm-signup-main">
            <span class="adm-signup-name">{{ reg.name }}</span>
            <span class="adm-signup-email">{{ reg.email }}</span>
          </span>
        </button>
      </li>
    </ul>

    <BottomSheet
      :open="selected !== null"
      :title="selected?.name ?? ''"
      :subtitle="selected?.email ?? ''"
      subtitle-mono
      @close="selected = null"
    >
      <div v-if="selected" class="adm-sheet-body">
        <div class="adm-sheet-seat-row">
          <span class="adm-sheet-tile" aria-hidden="true">
            <span class="adm-sheet-initials">{{ getInitials(selected.name) }}</span>
            <span class="adm-sheet-tile-num mono">{{ selectedKey }}</span>
          </span>
          <span class="adm-secondary-line">{{ selectedStatusLine }}</span>
        </div>

        <p v-if="selectedPrice" class="adm-secondary-line">{{ selectedPrice }}</p>
        <p
          v-for="answer in selectedAnswers"
          :key="answer"
          class="adm-secondary-line"
        >
          {{ answer }}
        </p>

        <p v-if="cancelError" class="adm-error-line" role="alert">
          {{ cancelError }}
        </p>

        <p v-if="serverUnreachable" class="adm-paused-note">
          Paused while the server is unreachable.
        </p>

        <button
          type="button"
          class="adm-btn-danger"
          :disabled="cancelling || serverUnreachable"
          @click="cancelSeat"
        >
          {{ kind === "seated" ? "Cancel seat" : "Cancel place" }}
        </button>
      </div>
    </BottomSheet>
  </div>
</template>