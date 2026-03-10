import { apiRequest } from "./auth";

export type PresenceStatus = "online" | "offline";

export type PresenceEntry = {
  status: PresenceStatus;
  lastSeen?: number; // Unix timestamp (seconds)
};

export async function fetchPresence(
  userIds: string[]
): Promise<Record<string, PresenceEntry>> {
  if (userIds.length === 0) return {};
  const resp = await apiRequest(
    `/api/presence?userIds=${encodeURIComponent(userIds.join(","))}`
  );
  if (!resp.ok) return {};
  const data = (await resp.json()) as {
    statuses: Array<{ userId: string; status: PresenceStatus; last_seen?: number }>;
  };
  const map: Record<string, PresenceEntry> = {};
  for (const item of data.statuses || []) {
    map[item.userId] = {
      status: item.status,
      lastSeen: item.last_seen,
    };
  }
  return map;
}

/** Returns "Online", "Last seen X ago", or "Offline" */
export function formatPresence(entry?: PresenceEntry): string {
  if (!entry || entry.status === "offline") {
    if (entry?.lastSeen) {
      return formatLastSeen(entry.lastSeen);
    }
    return "Offline";
  }
  return "Online";
}

function formatLastSeen(ts: number): string {
  const diffMs = Date.now() - ts * 1000;
  const diffMin = Math.floor(diffMs / 60_000);
  if (diffMin < 1) return "Last seen just now";
  if (diffMin < 60) return `Last seen ${diffMin}m ago`;
  const diffH = Math.floor(diffMin / 60);
  if (diffH < 24) return `Last seen ${diffH}h ago`;
  const diffD = Math.floor(diffH / 24);
  return `Last seen ${diffD}d ago`;
}
