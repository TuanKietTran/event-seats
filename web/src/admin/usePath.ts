import { readonly, ref } from "vue";

const currentPath = ref(window.location.pathname);

window.addEventListener("popstate", () => {
  currentPath.value = window.location.pathname;
});

export function navigate(path: string): void {
  if (path === currentPath.value) return;
  window.history.pushState(null, "", path);
  currentPath.value = path;
}

export function currentRoutePath(): string {
  return currentPath.value;
}

export function isAdminPath(path: string): boolean {
  return path === "/admin" || path.startsWith("/admin/");
}

export const routePath = readonly(currentPath);