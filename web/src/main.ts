import { createApp, defineAsyncComponent } from "vue";
import App from "./App.vue";
import AdminApp from "./admin/AdminApp.vue";
import CancelLinkPage from "./features/registrations/components/CancelLinkPage.vue";
import SiteMissing from "./shared/SiteMissing.vue";
import { applyLook } from "./look/look";
import { loadSite } from "./shared/loadSite";
import { siteMissing, toAppPath } from "./shared/site";
import "./style.css";
import "./look/looks.css";

const path = toAppPath(window.location.pathname);
const useAdmin = path === "/admin" || path.startsWith("/admin/");
const useCancelPage = path === "/cancel";
const useBotsPage = window.location.pathname.replace(/\/$/, "") === "/bots";

const root = useBotsPage
  ? defineAsyncComponent(() => import("./bots/BotsPage.vue"))
  : useCancelPage
  ? CancelLinkPage
  : useAdmin
    ? AdminApp
    : App;

void loadSite().then(() => {
  // The admin pages keep one look, so tools stay where they are.
  if (!useAdmin && !useBotsPage) applyLook();
  createApp(siteMissing.value ? SiteMissing : root).mount("#app");
});

// Production only: cache the shell and last events data so the client
// still loads and shows saved state when the server is unreachable.
if (import.meta.env.PROD && "serviceWorker" in navigator) {
  window.addEventListener("load", () => {
    navigator.serviceWorker.register("/sw.js", { scope: "/" }).catch(() => {
      // Offline support is best-effort; the app works without it.
    });
  });
}