import { ApiError, request } from "../shared/http";

export interface Session {
  admin: boolean;
  /** The site owner, who also manages tenants. */
  owner: boolean;
}

export async function checkSession(): Promise<Session | null> {
  try {
    return await request<Session>("/api/admin/session");
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) return null;
    throw err;
  }
}

export async function login(password: string): Promise<void> {
  await request<Record<string, never>>("/api/admin/login", {
    method: "POST",
    body: JSON.stringify({ password }),
  });
}

export async function logout(): Promise<void> {
  await request<Record<string, never>>("/api/admin/logout", {
    method: "POST",
  });
}
