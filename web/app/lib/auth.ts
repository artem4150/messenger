import { API_BASE_URL } from "./config";

type Tokens = {
  access: string;
  refresh: string;
};

const ACCESS_KEY = "messenger_access";
const REFRESH_KEY = "messenger_refresh";

export function getTokens(): Tokens | null {
  if (typeof window === "undefined") return null;
  const access = localStorage.getItem(ACCESS_KEY) || "";
  const refresh = localStorage.getItem(REFRESH_KEY) || "";
  if (!access || !refresh) return null;
  return { access, refresh };
}

export function setTokens(tokens: Tokens) {
  if (typeof window === "undefined") return;
  localStorage.setItem(ACCESS_KEY, tokens.access);
  localStorage.setItem(REFRESH_KEY, tokens.refresh);
}

export function clearTokens() {
  if (typeof window === "undefined") return;
  localStorage.removeItem(ACCESS_KEY);
  localStorage.removeItem(REFRESH_KEY);
}

export async function apiRequest(path: string, options: RequestInit = {}) {
  const headers = new Headers(options.headers || {});
  headers.set("Content-Type", "application/json");
  const tokens = getTokens();
  if (tokens?.access) {
    headers.set("Authorization", `Bearer ${tokens.access}`);
  }

  const resp = await fetch(`${API_BASE_URL}${path}`, {
    ...options,
    headers,
  });

  if (resp.status === 401 && tokens?.refresh) {
    const refreshed = await refresh(tokens.refresh);
    if (refreshed) {
      headers.set("Authorization", `Bearer ${refreshed.access}`);
      const retry = await fetch(`${API_BASE_URL}${path}`, {
        ...options,
        headers,
      });
      return retry;
    }
  }
  return resp;
}

export async function login(email: string, password: string) {
  const resp = await fetch(`${API_BASE_URL}/api/auth/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, password }),
  });
  if (!resp.ok) {
    throw new Error("Login failed");
  }
  const data = (await resp.json()) as { access_token: string; refresh_token: string };
  setTokens({ access: data.access_token, refresh: data.refresh_token });
}

export async function register(email: string, password: string, displayName: string) {
  const resp = await fetch(`${API_BASE_URL}/api/auth/register`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, password, display_name: displayName }),
  });
  if (!resp.ok) {
    throw new Error("Register failed");
  }
}

export async function refresh(refreshToken: string): Promise<Tokens | null> {
  const resp = await fetch(`${API_BASE_URL}/api/auth/refresh`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ refresh_token: refreshToken }),
  });
  if (!resp.ok) {
    clearTokens();
    return null;
  }
  const data = (await resp.json()) as { access_token: string; refresh_token: string };
  const tokens = { access: data.access_token, refresh: data.refresh_token };
  setTokens(tokens);
  return tokens;
}

export async function me() {
  const resp = await apiRequest("/api/me");
  if (!resp.ok) {
    throw new Error("Unauthorized");
  }
  return (await resp.json()) as { user_id: string; claims: Record<string, string> };
}
