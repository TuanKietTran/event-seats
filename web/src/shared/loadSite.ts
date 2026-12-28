import { ApiError, request } from "./http";
import { looks, siteLookKey, type Look } from "../look/look";
import { siteMissing, siteName, siteSlug } from "./site";

interface Site {
  name: string;
  look: string;
  looks: Look[];
}

/** Learns the site's name and look before the first render. */
export async function loadSite(): Promise<void> {
  try {
    // A server that hangs must not keep the page blank.
    const signal = AbortSignal.timeout(3000);
    const site = await request<Site>("/api/tenant", { signal });
    siteName.value = site.name;
    siteLookKey.value = site.look;
    looks.value = site.looks;
    document.title = siteName.value;
  } catch (err) {
    // Unreachable: the app has its own offline state, so carry on.
    siteMissing.value =
      siteSlug !== "" && err instanceof ApiError && err.status === 404;
  }
}
