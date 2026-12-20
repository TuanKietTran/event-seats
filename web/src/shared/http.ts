export class ApiError extends Error {
  status: number;
  kind: string;

  constructor(status: number, kind: string, message: string) {
    super(message);
    this.status = status;
    this.kind = kind;
  }
}

export async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
    ...init,
  });

  const text = await res.text();
  const data = text ? (JSON.parse(text) as Record<string, unknown>) : {};

  if (!res.ok) {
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
