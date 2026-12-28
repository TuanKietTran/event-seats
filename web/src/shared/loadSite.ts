import { ApiError, request } from "./http";
import { siteMissing, siteName, siteSlug } from "./site";

/** Learns the site's name before the first render. */
export async function loadSite(): Promise<void> {
  try {
    // A server that hangs must not keep the page blank.
    const signal = AbortSignal.timeout(3000);
    const site = await request<{ name: string }>("/api/tenant", { signal });
    siteName.value = site.name;
    document.title = siteName.value;
  } catch (err) {
    // Unreachable: the app has its own offline state, so carry on.
    siteMissing.value =
      siteSlug !== "" && err instanceof ApiError && err.status === 404;
  }
}
