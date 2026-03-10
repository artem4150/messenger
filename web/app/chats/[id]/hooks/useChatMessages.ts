import { useState, useEffect, useRef } from "react";
import { Message } from "../../../lib/chatStore";
import { apiRequest } from "../../../lib/auth";
import { realtime } from "../../../lib/realtime";

export function getDirectMember(members: any[], userId: string): string {
    for (const member of members) {
        if (member.userId && member.userId !== userId) {
            return member.userId as string;
        }
    }
    return "";
}

function sortMessages(list: Message[]): Message[] {
    return [...list].sort((a, b) => a.createdAt - b.createdAt);
}

function insertSorted(list: Message[], msg: Message): Message[] {
    if (list.length === 0) return [msg];
    const next = [...list, msg];
    return sortMessages(next);
}

export function useChatMessages(chatId: string, userId: string) {
    const [messages, setMessages] = useState<Message[]>([]);
    const [typingUsers, setTypingUsers] = useState<Set<string>>(new Set());
    const readAtRef = useRef<number>(0);

    // Load initial messages
    useEffect(() => {
        if (!chatId || chatId === "ai") return;
        apiRequest(`/api/chats/messages?chatId=${chatId}`)
            .then((resp) => resp.json())
            .then((data) => {
                const loaded = (data.messages || []).map((msg: any) => ({
                    id: msg.id,
                    chatId: msg.chatId,
                    userId: msg.senderId,
                    text: msg.text,
                    kind: msg.kind,
                    mediaUrl: msg.mediaUrl,
                    createdAt: msg.createdAt * 1000,
                    clientMessageId: msg.clientMessageId,
                    read: msg.read,
                }));
                setMessages(sortMessages(loaded));
            })
            .catch(() => setMessages([]));
    }, [chatId]);

    // Handle realtime events
    useEffect(() => {
        if (!chatId || chatId === "ai") return;
        const unsub = realtime.subscribe((event) => {
            const eventChatId = (event.chatId as string) || (event.chat_id as string);
            const eventUserId = (event.userId as string) || (event.sender_id as string);
            const eventClientMessageId =
                (event.clientMessageId as string) || (event.client_message_id as string);

            if (event.type === "typing.start" && eventChatId === chatId) {
                if (eventUserId !== userId) {
                    setTypingUsers((prev) => new Set(prev).add(eventUserId));
                }
            }

            if (event.type === "typing.stop" && eventChatId === chatId) {
                setTypingUsers((prev) => {
                    const next = new Set(prev);
                    next.delete(eventUserId);
                    return next;
                });
            }

            if ((event.type === "message.new" || event.type === "chat.message.created") && eventChatId === chatId) {
                const text = (event.text as string) || "New message";
                const kind = ((event.kind as string) || "MESSAGE_KIND_TEXT").toUpperCase();
                const mediaUrl = (event.mediaUrl as string) || (event.media_url as string) || "";
                const messageId = (event.messageId as string) || (event.message_id as string) || `rt-${Date.now()}`;
                const createdAtSeconds = (event.createdAt as number) || (event.created_at as number);
                const createdAt = createdAtSeconds ? createdAtSeconds * 1000 : Date.now();

                setMessages((prev) => {
                    if (prev.some((m) => m.id === messageId)) return prev;

                    if (eventClientMessageId) {
                        const idx = prev.findIndex((m) => m.clientMessageId === eventClientMessageId);
                        if (idx >= 0) {
                            const next = [...prev];
                            next[idx] = {
                                ...next[idx],
                                id: messageId,
                                text,
                                kind,
                                mediaUrl,
                                createdAt,
                            };
                            return sortMessages(next);
                        }
                    }

                    const newMsg: Message = {
                        id: messageId,
                        chatId,
                        userId: eventUserId || "unknown",
                        text,
                        kind,
                        mediaUrl,
                        createdAt,
                        clientMessageId: eventClientMessageId,
                        read: false,
                    };
                    return insertSorted(prev, newMsg);
                });
            }

            if (event.type === "message.read" && eventChatId === chatId) {
                const readAtSeconds = (event.readAt as number) || (event.read_at as number);
                if (!readAtSeconds) return;
                const readAt = readAtSeconds * 1000;
                setMessages((prev) =>
                    prev.map((msg) => {
                        if (msg.userId !== userId) return msg;
                        if (msg.createdAt <= readAt) {
                            if (msg.read) return msg;
                            return { ...msg, read: true };
                        }
                        return msg;
                    })
                );
            }
        });

        return () => unsub();
    }, [chatId, userId]);

    // Mark read
    useEffect(() => {
        if (!userId || messages.length === 0) return;
        const last = messages[messages.length - 1];
        if (!last) return;

        const readAt = Math.floor(last.createdAt / 1000);
        if (readAt <= readAtRef.current) return;
        readAtRef.current = readAt;

        const timer = window.setTimeout(() => {
            apiRequest("/api/chats/read", {
                method: "POST",
                body: JSON.stringify({ chatId, readAt }),
            }).catch(() => undefined);
        }, 400);

        return () => window.clearTimeout(timer);
    }, [messages, chatId, userId]);

    return {
        messages,
        setMessages,
        typingUsers,
        insertSorted,
        sortMessages,
    };
}
