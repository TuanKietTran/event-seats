<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { fetchEventDetail } from "../features/events/api";
import type {
  EventDetailResponse,
  EventSummary,
} from "../features/events/types";
import {
  isNetworkError,
  loadCopy,
  markUnreachable,
  saveCopy,
  serverUnreachable,
} from "../shared/offline";
import type { Registration } from "../features/registrations/types";
import { navigate } from "./usePath";
import DetailsForm from "./DetailsForm.vue";
import LayoutForm from "./LayoutForm.vue";
import RulesForm from "./RulesForm.vue";
import VoucherSheet from "./VoucherSheet.vue";
import SignupsList from "./SignupsList.vue";
import Segment from "./components/Segment.vue";
import TopBar from "./components/TopBar.vue";

const props = defineProps<{
  eventId: number;
}>();

const emit = defineEmits<{
  refresh: [];
}>();

const event = ref<EventSummary | null>(null);
const registrations = ref<Registration[]>([]);
const loading = ref(true);
const loadFailed = ref(false);

async function load(silent = false): Promise<void> {
  loading.value = !silent;
  loadFailed.value = false;
  try {
    const detail = await fetchEventDetail(props.eventId);
    event.value = detail.event;
    // The admin session cookie makes the API return the full records.
    registrations.value = detail.registrations as Registration[];
    if (!serverUnreachable.value) {
      // Keep a local copy for offline use; emails stay out of it.
      saveCopy(`event:${props.eventId}`, {
        event: detail.event,
        registrations: detail.registrations.map((r) => ({
          ...r,
          email: "",
        })),
      });
    }
  } catch (err) {
    if (isNetworkError(err)) {
      // Server unreachable: show the last good copy (or the empty page)
      // with the offline banner instead of an error line.
      const copy = loadCopy<EventDetailResponse>(`event:${props.eventId}`);
      if (copy) {
        event.value = copy.data.event;
        registrations.value = copy.data.registrations as Registration[];
        markUnreachable(copy.savedAt);
      } else {
        markUnreachable();
      }
    } else {
      loadFailed.value = true;
    }
  } finally {
    loading.value = false;
  }
}

onMounted(() => load());

const kind = computed(() => event.value?.kind ?? "seated");

const tab = ref(0);
const options = computed(() =>
  kind.value === "seated"
    ? ["Details", "Seats", "Rules", "Vouchers", "Signups"]
    : ["Details", "Rules", "Vouchers", "Signups"],
);
const tabName = computed(() => options.value[tab.value]);

async function onSaved(updated: EventSummary): Promise<void> {
  event.value = updated;
  emit("refresh");
  await load(true);
}

async function onRegistrationsChanged(): Promise<void> {
  await load();
  emit("refresh");
}
</script>

<template>
  <div class="adm-page">
    <TopBar :title="event?.title ?? 'Event'" @back="navigate('/admin')" />

    <p v-if="loading" class="adm-secondary-line" style="padding: 12px 16px">
      Loading…
    </p>
    <p
      v-else-if="loadFailed && !serverUnreachable"
      class="adm-error-line"
      role="alert"
    >
      Could not load this event.
    </p>

    <template v-else-if="event">
      <Segment v-model="tab" :options="options" />

      <DetailsForm
        v-if="tabName === 'Details'"
        :key="`details-${event.id}`"
        :event="event"
        :kind="kind"
        @saved="onSaved"
      />

      <LayoutForm
        v-else-if="tabName === 'Seats'"
        :key="`layout-${event.id}`"
        :event="event"
        @saved="onSaved"
      />

      <RulesForm
        v-else-if="tabName === 'Rules'"
        :key="`rules-${event.id}`"
        :event="event"
        @saved="onSaved"
      />

      <VoucherSheet
        v-else-if="tabName === 'Vouchers'"
        :key="`vouchers-${event.id}`"
        :event="event"
      />

      <SignupsList
        v-else-if="tabName === 'Signups'"
        :key="`signups-${event.id}`"
        :event="event"
        :registrations="registrations"
        @changed="onRegistrationsChanged"
      />
    </template>
  </div>
</template>