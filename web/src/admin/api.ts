export class ApiError extends Error {
  status: number;
  data?: unknown;
  constructor(status: number, message: string, data?: unknown) {
    super(message);
    this.status = status;
    this.data = data;
  }
}

export class UnauthorizedError extends ApiError {
  constructor(message = "登录会话已过期，请重新验证") {
    super(401, message);
  }
}

export class ConflictError extends ApiError {
  constructor(message: string, data?: unknown) {
    super(409, message, data);
  }
}

function readMeta(name: string): string {
  if (typeof document === "undefined") return "";
  return document.querySelector<HTMLMetaElement>(`meta[name="${name}"]`)?.content ?? "";
}

let csrfToken = readMeta("csrf-token");

export function getAdminBase(): string {
  return readMeta("admin-base");
}

export function getCsrfToken(): string {
  if (!csrfToken) csrfToken = readMeta("csrf-token");
  return csrfToken;
}

export function setCsrfToken(token: string): void {
  csrfToken = token;
  if (typeof document !== "undefined") {
    const el = document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]');
    if (el) el.content = token;
  }
}

export async function apiFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const base = getAdminBase();
  const method = (init.method ?? "GET").toUpperCase();
  const headers = new Headers(init.headers);
  if (method !== "GET" && method !== "HEAD") {
    headers.set("X-CSRF-Token", getCsrfToken());
  }
  if (init.body && !(init.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  let res: Response;
  try {
    res = await fetch(`${base}/api${path}`, {
      ...init,
      headers,
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError(0, "网络连接失败，请稍后重试");
  }

  const contentType = res.headers.get("Content-Type") ?? "";
  const isJSON = contentType.includes("application/json");
  let body: unknown = null;
  if (isJSON) {
    body = await res.json().catch(() => null);
  } else {
    body = await res.text().catch(() => "");
  }

  if (res.status === 401) {
    throw new UnauthorizedError();
  }
  const msg =
    body && typeof body === "object" && "error" in body && typeof (body as { error: unknown }).error === "string"
      ? (body as { error: string }).error
      : `请求失败 (${res.status})`;

  if (res.status === 409) {
    throw new ConflictError(msg, body);
  }
  if (!res.ok) {
    throw new ApiError(res.status, msg, body);
  }
  return body as T;
}

export async function reauthSession(username: string, password: string): Promise<string> {
  const base = getAdminBase();
  const res = await fetch(`${base}/api/reauth`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "same-origin",
    body: JSON.stringify({ username, password }),
  });
  const data = (await res.json().catch(() => ({}))) as { csrfToken?: string; error?: string; retryAfter?: number };
  if (res.status === 429) {
    throw new ApiError(429, `尝试过于频繁，请在 ${data.retryAfter ?? 60} 秒后重试`, data);
  }
  if (!res.ok || !data.csrfToken) {
    throw new ApiError(res.status, "账号或口令错误", data);
  }
  setCsrfToken(data.csrfToken);
  return data.csrfToken;
}

export async function logoutSession(): Promise<void> {
  await apiFetch("/logout", { method: "POST" });
  window.location.assign(getAdminBase());
}
