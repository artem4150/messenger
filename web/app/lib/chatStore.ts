export type Chat = {
  id: string;
  title: string;
  lastMessage?: string;
};

export type Message = {
  id: string;
  chatId: string;
  userId: string;
  text: string;
  createdAt: number;
  kind?: string;
  mediaUrl?: string;
  clientMessageId?: string;
  system?: boolean;
  summaryRoomId?: string;
  read?: boolean;
};

const CHATS_KEY = "messenger_chats";
const MESSAGES_KEY = "messenger_messages";

function load<T>(key: string, fallback: T): T {
  if (typeof window === "undefined") return fallback;
  const raw = localStorage.getItem(key);
  if (!raw) return fallback;
  try {
    return JSON.parse(raw) as T;
  } catch {
    return fallback;
  }
}

function save<T>(key: string, value: T) {
  if (typeof window === "undefined") return;
  localStorage.setItem(key, JSON.stringify(value));
}

export function getChats(): Chat[] {
  const chats = load<Chat[]>(CHATS_KEY, []);
  if (chats.length === 0) {
    const seeded = [
      { id: "chat-demo", title: "Demo chat", lastMessage: "Welcome to Messenger" },
    ];
    save(CHATS_KEY, seeded);
    return seeded;
  }
  return chats;
}

export function setChats(chats: Chat[]) {
  save(CHATS_KEY, chats);
}

export function getMessages(chatId: string): Message[] {
  const messages = load<Record<string, Message[]>>(MESSAGES_KEY, {});
  return messages[chatId] || [];
}

export function addMessage(message: Message) {
  const messages = load<Record<string, Message[]>>(MESSAGES_KEY, {});
  const list = messages[message.chatId] || [];
  const updated = [...list, message];
  messages[message.chatId] = updated;
  save(MESSAGES_KEY, messages);

  const chats = getChats();
  const idx = chats.findIndex((c) => c.id === message.chatId);
  if (idx >= 0) {
    chats[idx] = { ...chats[idx], lastMessage: message.text };
    setChats(chats);
  }
}

export function createLocalMessage(chatId: string, userId: string, text: string): Message {
  return {
    id: `local-${Date.now()}`,
    chatId,
    userId,
    text,
    createdAt: Date.now(),
  };
}
