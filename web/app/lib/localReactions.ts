const PREFIX = "messenger_reactions_";

export type ReactionsByMessage = Record<string, Record<string, string[]>>;

export function loadReactions(chatId: string): ReactionsByMessage {
  if (typeof window === "undefined") return {};
  try {
    const raw = localStorage.getItem(`${PREFIX}${chatId}`);
    if (!raw) return {};
    return JSON.parse(raw) as ReactionsByMessage;
  } catch {
    return {};
  }
}

export function saveReactions(chatId: string, value: ReactionsByMessage) {
  if (typeof window === "undefined") return;
  localStorage.setItem(`${PREFIX}${chatId}`, JSON.stringify(value));
}
