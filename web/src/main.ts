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