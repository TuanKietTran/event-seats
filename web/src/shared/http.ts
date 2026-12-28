import { markReachable, markUnreachable } from "./offline";
import { apiAddress, toAppPath } from "./site";

export class ApiError extends Error {
  status: number;
  kind: string;

  constructor(status: number, kind: string, message: string) {
    super(message);
    this.status = status;
    this.kind = kind;
  }
}

// Fired when an /api write made from the admin UI gets a 401 (session
// expired or revoked); AdminApp listens and returns to the login view.
export const ADMIN_UNAUTHORIZED_EVENT = "admin-unauthorized";

function isAdminWrite(url: string, init?: RequestInit): boolean {
  const method = (init?.method ?? "GET").toUpperCase();
  if (method === "GET" || method === "HEAD") return false;
  if (!url.startsWith("/api/") || url.startsWith("/api/admin/")) return false;
  const path = toAppPath(window.location.pathname);
  return path === "/admin" || path.startsWith("/admin/");
}

export async function request<T>(url: string, init?: RequestInit): Promise<T> {
  let res: Response;
  try {
    res = await fetch(apiAddress(url), {
      headers: {
        "Content-Type": "application/json",
        ...(init?.headers ?? {}),
      },
      ...init,
    });
  } catch (err) {
    // Network-level failure: the server could not be reached at all.
    markUnreachable();
    throw err;
  }

  // The service worker marks copies it served from cache while the
  // server was unreachable; any other response means it answered.
  if (res.headers.get("x-event-seats-cached") === "1") {
    const cachedAt = Number(res.headers.get("x-event-seats-cached-at"));
    markUnreachable(Number.isFinite(cachedAt) && cachedAt > 0 ? cachedAt : null);
  } else {
    markReachable();
  }

  const text = await res.text();
  const data = text ? (JSON.parse(text) as Record<string, unknown>) : {};

  if (!res.ok) {
    if (res.status === 401 && isAdminWrite(url, init)) {
      window.dispatchEvent(new Event(ADMIN_UNAUTHORIZED_EVENT));
    }
    const kind = typeof data.error === "string" ? data.error : "error";
    const message =
      typeof data.message === "string" ? data.message : res.statusText;
    throw new ApiError(res.status, kind, message);
  }

  return data as T;
}

export async function fetchHealth(): Promise<{ status: string }> {
  return request<{ status: string }>("/api/health");
}
