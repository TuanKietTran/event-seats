import { ApiError, request } from "../shared/http";

export async function checkSession(): Promise<boolean> {
  try {
    await request<{ admin: boolean }>("/api/admin/session");
    return true;
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) return false;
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
