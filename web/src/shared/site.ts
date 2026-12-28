import { ref } from "vue";

// Whose site this is. A tenant's pages live under /t/<slug>, the main site at
// the root. Both run the same app; only the address prefix differs.

const match = /^\/t\/([a-z0-9-]+)(?=\/|$)/.exec(window.location.pathname);

/** The tenant's slug, or "" on the main site. */
export const siteSlug = match?.[1] ?? "";

const base = siteSlug ? `/t/${siteSlug}` : "";

/** Turns an app path such as "/admin" into the address on this site. */
export function toAddress(path: string): string {
  return base + (path === "/" && base ? "" : path);
}

/** Turns an address into the app path, without the tenant prefix. */
export function toAppPath(address: string): string {
  return address.slice(base.length) || "/";
}

/** Points an /api/... path at this site's data. */
export function apiAddress(path: string): string {
  return siteSlug ? path.replace(/^\/api\//, `/api/t/${siteSlug}/`) : path;
}

export const siteName = ref("event-seats");
/** True when the address names a tenant that does not exist. */
export const siteMissing = ref(false);
