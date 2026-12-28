<script setup lang="ts">
const links = [
  ["/", "Booking"],
  ["/demo", "Demo sites"],
  ["/demo/bots", "Bot runs"],
  ["/looks", "Looks"],
];
const here = window.location.pathname.replace(/\/$/, "");
</script>

<template>
  <nav class="page-nav" aria-label="Pages">
    <a
      v-for="[path, label] in links"
      :key="path"
      :href="path"
      :aria-current="path === here ? 'page' : undefined"
    >{{ label }}</a>
  </nav>
</template>

<style>
.page-nav {
  display: flex;
  flex-wrap: wrap;
  gap: 0 24px;
}

.page-nav a {
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  font-weight: 500;
  color: var(--text-muted);
  text-decoration: none;
}

.page-nav a[aria-current="page"],
.page-nav a:hover {
  color: var(--text);
}

.page-nav a:focus-visible {
  outline: 2px solid var(--lamp);
  outline-offset: 2px;
}
</style>
