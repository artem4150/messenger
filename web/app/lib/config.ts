export const API_BASE_URL =
  process.env.NEXT_PUBLIC_API_BASE_URL || "http://localhost:8080";

export function wsBaseUrl() {
  if (API_BASE_URL.startsWith("https")) {
    return API_BASE_URL.replace("https", "wss");
  }
  return API_BASE_URL.replace("http", "ws");
}
