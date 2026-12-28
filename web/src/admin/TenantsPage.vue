<script setup lang="ts">
import { onMounted, ref } from "vue";
import { ApiError } from "../shared/http";
import { serverUnreachable } from "../shared/offline";
import { createTenant, listTenants, updateTenant, type Tenant } from "./api";
import TextField from "./components/TextField.vue";
import TopBar from "./components/TopBar.vue";
import { navigate } from "./usePath";

// Every organizer on this server. Only the site owner gets here.
const tenants = ref<Tenant[]>([]);
const errorText = ref<string | null>(null);
const busy = ref(false);

const name = ref("");
const slug = ref("");
const password = ref("");

/** Shown once after it was set: the server only keeps a hash. */
const access = ref<{ name: string; address: string; password: string } | null>(
  null,
);

async function run(action: () => Promise<unknown>): Promise<boolean> {
  if (busy.value) return false;
  busy.value = true;
  errorText.value = null;
  try {
    await action();
    tenants.value = await listTenants();
    return true;
  } catch (e) {
    errorText.value =
      e instanceof ApiError ? e.message : "Could not reach the server";
    return false;
  } finally {
    busy.value = false;
  }
}

function newPassword(): string {
  const letters = "abcdefghjkmnpqrstuvwxyz23456789";
  const bytes = crypto.getRandomValues(new Uint8Array(20));
  // 31 letters; the slight bias of the modulo leaves over 95 bits.
  const text = Array.from(bytes, (b) => letters[b % letters.length]).join("");
  return text.replace(/(.{5})(?=.)/g, "$1-");
}

function suggestSlug() {
  slug.value = name.value
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/đ/gi, "d")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "")
    .slice(0, 40)
    .replace(/-$/, "");
}

function addressOf(tenantSlug: string): string {
  return `${window.location.origin}/t/${tenantSlug}`;
}

async function add() {
  const secret = password.value || newPassword();
  const made = { name: name.value, address: addressOf(slug.value) };
  const ok = await run(() =>
    createTenant({ name: name.value, slug: slug.value, password: secret }),
  );
  if (!ok) return;
  access.value = { ...made, password: secret };
  name.value = slug.value = password.value = "";
}

async function resetPassword(t: Tenant) {
  const secret = newPassword();
  if (await run(() => updateTenant(t.id, { password: secret }))) {
    access.value = { name: t.name, address: addressOf(t.slug), password: secret };
  }
}

onMounted(() => run(async () => {}));
</script>

<template>
  <div class="adm-page">
    <TopBar title="Tenants" @back="navigate('/admin')" />
    <div class="adm-page-body">
      <p v-if="errorText" class="adm-error-line" role="alert">{{ errorText }}</p>

      <div v-if="access" class="adm-access" role="status">
        <p>
          Sign-in for {{ access.name }}. The password is shown only now, so pass
          it on before you leave this page.
        </p>
        <span class="mono">{{ access.address }}/admin</span>
        <span class="mono">{{ access.password }}</span>
      </div>

      <ul class="adm-signup-list">
        <li v-for="t in tenants" :key="t.id" class="adm-voucher-row">
          <span class="adm-signup-main">
            <span class="adm-signup-name">{{ t.name }}</span>
            <span class="adm-secondary-line">
              <span class="mono">{{ t.id === 1 ? "/" : `/t/${t.slug}` }}</span>
              · {{ t.events }} events{{ t.active ? "" : " · paused" }}
            </span>
            <span v-if="t.id !== 1" class="adm-row-actions">
              <a v-if="t.active" class="adm-btn-quiet" :href="`/t/${t.slug}`">Site</a>
              <a v-if="t.active" class="adm-btn-quiet" :href="`/t/${t.slug}/admin`">Manage</a>
              <button
                type="button"
                class="adm-btn-quiet"
                :disabled="busy || serverUnreachable"
                @click="resetPassword(t)"
              >
                {{ t.has_password ? "New password" : "Set password" }}
              </button>
              <button
                type="button"
                class="adm-btn-quiet"
                :disabled="busy || serverUnreachable"
                @click="run(() => updateTenant(t.id, { active: !t.active }))"
              >
                {{ t.active ? "Pause" : "Resume" }}
              </button>
            </span>
          </span>
        </li>
      </ul>

      <form class="adm-step" @submit.prevent="add">
        <TextField
          v-model="name"
          label="New tenant"
          placeholder="Harbour Hall"
          required
          @change="slug || suggestSlug()"
        />
        <TextField v-model="slug" label="Address, after /t/" placeholder="harbour-hall" required />
        <TextField
          v-model="password"
          label="Password"
          placeholder="Leave empty to generate one"
        />
        <button
          type="submit"
          class="adm-btn-primary"
          :disabled="busy || serverUnreachable"
        >
          Create tenant
        </button>
      </form>
    </div>
  </div>
</template>
