import { createApp } from "vue";
import App from "./App.vue";
import AdminApp from "./admin/AdminApp.vue";
import "./style.css";

const useAdmin =
  window.location.pathname === "/admin" ||
  window.location.pathname.startsWith("/admin/");

createApp(useAdmin ? AdminApp : App).mount("#app");