const AVATAR_KEY = "messenger_local_avatars";

type AvatarMap = Record<string, string>;

function loadMap(): AvatarMap {
  if (typeof window === "undefined") return {};
  try {
    const raw = localStorage.getItem(AVATAR_KEY);
    if (!raw) return {};
    return JSON.parse(raw) as AvatarMap;
  } catch {
    return {};
  }
}

function saveMap(map: AvatarMap) {
  if (typeof window === "undefined") return;
  localStorage.setItem(AVATAR_KEY, JSON.stringify(map));
}

export function getAvatarUrl(userId: string): string {
  if (!userId) return "";
  return loadMap()[userId] || "";
}

export function setAvatarUrl(userId: string, value: string) {
  if (!userId) return;
  const map = loadMap();
  map[userId] = value;
  saveMap(map);
}
