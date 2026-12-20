import { createApp } from "vue";
import App from "./App.vue";
import AdminApp from "./admin/AdminApp.vue";
import CancelLinkPage from "./features/registrations/components/CancelLinkPage.vue";
import "./style.css";

const path = window.location.pathname;
const useAdmin = path === "/admin" || path.startsWith("/admin/");
const useCancelPage = path === "/cancel";

const root = useCancelPage
  ? CancelLinkPage
  : useAdmin
    ? AdminApp
    : App;

createApp(root).mount("#app");

// Production only: cache the shell and last events data so the client
// still loads and shows saved state when the server is unreachable.
if (import.meta.env.PROD && "serviceWorker" in navigator) {
  window.addEventListener("load", () => {
    navigator.serviceWorker.register("/sw.js", { scope: "/" }).catch(() => {
      // Offline support is best-effort; the app works without it.
    });
  });
}