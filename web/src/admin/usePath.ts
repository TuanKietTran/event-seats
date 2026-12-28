import { readonly, ref } from "vue";
import { toAddress, toAppPath } from "../shared/site";

// App paths: the tenant prefix is only in the address bar.
const currentPath = ref(toAppPath(window.location.pathname));

window.addEventListener("popstate", () => {
  currentPath.value = toAppPath(window.location.pathname);
});

export function navigate(path: string): void {
  if (path === currentPath.value) return;
  window.history.pushState(null, "", toAddress(path));
  currentPath.value = path;
}

export function currentRoutePath(): string {
  return currentPath.value;
}

export function isAdminPath(path: string): boolean {
  return path === "/admin" || path.startsWith("/admin/");
}

export const routePath = readonly(currentPath);