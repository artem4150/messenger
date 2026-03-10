"use client";

import { useEffect, useRef, useState, useCallback } from "react";
import {
    Sparkles, Send, Loader2, Trash2, Lightbulb, Languages, PenTool, FileText, RotateCcw
} from "lucide-react";
import { Button } from "./ui/button";
import { Input } from "./ui/input";
import { Avatar } from "./ui/avatar";
import { apiRequest } from "../lib/auth";
import { cn } from "../lib/utils";

/* ─── types ─── */
type AIMessage = {
    id: string;
    role: "user" | "assistant";
    content: string;
    timestamp: number;
};

const STORAGE_KEY = "messenger_ai_history";
const MAX_CONTEXT = 20;

function loadHistory(): AIMessage[] {
    if (typeof window === "undefined") return [];
    try {
        const raw = localStorage.getItem(STORAGE_KEY);
        return raw ? JSON.parse(raw) : [];
    } catch {
        return [];
    }
}

function saveHistory(msgs: AIMessage[]) {
    if (typeof window === "undefined") return;
    localStorage.setItem(STORAGE_KEY, JSON.stringify(msgs.slice(-100)));
}

/* ─── Quick Actions ─── */
const quickActions = [
    { label: "Объясни", icon: Lightbulb, prompt: "Объясни простыми словами: " },
    { label: "Переведи", icon: Languages, prompt: "Переведи на английский: " },
    { label: "Напиши текст", icon: PenTool, prompt: "Напиши профессиональный текст: " },
    { label: "Резюмируй", icon: FileText, prompt: "Резюмируй кратко: " },
];

export default function AIChatPane({ userId }: { userId: string }) {
    const bottomRef = useRef<HTMLDivElement | null>(null);
    const inputRef = useRef<HTMLInputElement | null>(null);

    const [messages, setMessages] = useState<AIMessage[]>([]);
    const [input, setInput] = useState("");
    const [loading, setLoading] = useState(false);

    useEffect(() => {
        setMessages(loadHistory());
    }, []);

    useEffect(() => {
        bottomRef.current?.scrollIntoView({ behavior: "smooth" });
    }, [messages]);

    const sendMessage = useCallback(async (text: string) => {
        const userMsg: AIMessage = {
            id: crypto.randomUUID(),
            role: "user",
            content: text.trim(),
            timestamp: Date.now(),
        };
        const next = [...messages, userMsg];
        setMessages(next);
        saveHistory(next);
        setInput("");
        setLoading(true);

        try {
            // Build context for AI
            const context = next.slice(-MAX_CONTEXT).map((m) => ({
                role: m.role,
                content: m.content,
            }));

            const resp = await apiRequest("/api/ai/chat", {
                method: "POST",
                body: JSON.stringify({ messages: context }),
            });

            let reply = "Извините, не удалось получить ответ.";
            if (resp.ok) {
                const data = await resp.json();
                reply = data.reply || data.variants?.[0] || reply;
            }

            const assistantMsg: AIMessage = {
                id: crypto.randomUUID(),
                role: "assistant",
                content: reply,
                timestamp: Date.now(),
            };
            const updated = [...next, assistantMsg];
            setMessages(updated);
            saveHistory(updated);
        } catch {
            const errorMsg: AIMessage = {
                id: crypto.randomUUID(),
                role: "assistant",
                content: "⚠️ Ошибка соединения с AI-сервисом. Попробуйте позже.",
                timestamp: Date.now(),
            };
            const updated = [...next, errorMsg];
            setMessages(updated);
            saveHistory(updated);
        } finally {
            setLoading(false);
        }
    }, [messages]);

    const clearHistory = () => {
        setMessages([]);
        saveHistory([]);
    };

    const handleSubmit = (e: React.FormEvent) => {
        e.preventDefault();
        if (!input.trim() || loading) return;
        sendMessage(input);
    };

    const handleQuickAction = (prompt: string) => {
        setInput(prompt);
        inputRef.current?.focus();
    };

    return (
        <div className="relative flex h-full flex-col bg-transparent">
            {/* ── Header ── */}
            <div className="sticky top-0 z-20 flex items-center justify-between border-b border-white/10 bg-white/40 px-6 py-4 backdrop-blur-xl dark:bg-black/20">
                <div className="flex items-center gap-3">
                    <div className="flex h-[42px] w-[42px] items-center justify-center rounded-xl bg-primary shadow-md shadow-primary/20 ring-2 ring-white/50 dark:ring-transparent">
                        <Sparkles className="h-5 w-5 text-primary-foreground" />
                    </div>
                    <div>
                        <div className="text-[15px] font-semibold tracking-tight text-slate-800 dark:text-white/90">AI Assistant</div>
                        <div className="text-[13px] text-slate-500 dark:text-white/40">Personal helper</div>
                    </div>
                </div>
                <Button
                    size="icon"
                    variant="ghost"
                    onClick={clearHistory}
                    className="h-9 w-9 rounded-full text-slate-400 hover:bg-red-50 hover:text-red-500 dark:hover:bg-red-500/10 dark:hover:text-red-400"
                    title="Clear history"
                >
                    <Trash2 className="h-[18px] w-[18px]" />
                </Button>
            </div>

            {/* ── Messages ── */}
            <div className="flex-1 overflow-y-auto px-6 py-6 pb-40 scrollbar-hide flex flex-col">
                {messages.length === 0 ? (
                    <div className="flex h-full flex-col items-center justify-center gap-6 text-center m-auto">
                        <div className="flex h-20 w-20 items-center justify-center rounded-[28px] bg-primary shadow-xl shadow-primary/30 ring-4 ring-white/50 dark:ring-black/20">
                            <Sparkles className="h-10 w-10 text-primary-foreground" />
                        </div>
                        <div>
                            <h2 className="mb-2 text-xl font-bold tracking-tight text-slate-800 dark:text-white/90">
                                Hi! I'm your AI Assistant 🤖
                            </h2>
                            <p className="max-w-sm text-[15px] leading-relaxed text-slate-500 dark:text-white/50">
                                I can help you summarize conversations, write texts, translate, and explain complex topics.
                            </p>
                        </div>

                        {/* Quick actions */}
                        <div className="mt-4 grid grid-cols-2 gap-3 max-w-sm w-full">
                            {quickActions.map((qa) => (
                                <button
                                    key={qa.label}
                                    onClick={() => handleQuickAction(qa.prompt)}
                                    className="flex items-center justify-center gap-2 rounded-[20px] bg-white/70 backdrop-blur-md px-4 py-3.5 text-[14px] font-medium text-slate-700 shadow-sm transition-all hover:-translate-y-0.5 hover:shadow-md hover:bg-white dark:bg-white/10 dark:text-white/80 dark:hover:bg-white/20 border border-white/50 dark:border-white/10"
                                >
                                    <qa.icon className="h-4 w-4 text-primary" />
                                    {qa.label}
                                </button>
                            ))}
                        </div>
                    </div>
                ) : (
                    <div className="space-y-4">
                        {messages.map((msg) => (
                            <div
                                key={msg.id}
                                className={cn(
                                    "flex gap-3",
                                    msg.role === "user" ? "justify-end" : "justify-start"
                                )}
                            >
                                {msg.role === "assistant" && (
                                    <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-primary shadow-sm mt-1">
                                        <Sparkles className="h-4 w-4 text-primary-foreground" />
                                    </div>
                                )}
                                <div
                                    className={cn(
                                        "max-w-[80%] rounded-[24px] px-5 py-3.5 text-[15px] leading-relaxed shadow-sm transition-all hover:shadow-md",
                                        msg.role === "user"
                                            ? "rounded-br-sm bg-primary text-primary-foreground shadow-primary/20 border border-primary/30"
                                            : "rounded-bl-sm bg-white/80 backdrop-blur-md text-slate-800 border border-white/40 dark:border-white/5 dark:bg-white/10 dark:text-white/95"
                                    )}
                                >
                                    <div className="whitespace-pre-wrap">{msg.content}</div>
                                    <div
                                        className={cn(
                                            "mt-2 text-[11px] font-medium text-right",
                                            msg.role === "user" ? "text-white/60" : "text-slate-400 dark:text-white/30"
                                        )}
                                    >
                                        {new Date(msg.timestamp).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
                                    </div>
                                </div>
                                {msg.role === "user" && (
                                    <Avatar className="h-9 w-9 shrink-0 text-xs shadow-sm ring-2 ring-white/50 dark:ring-transparent mt-1">
                                        {(userId || "ME").slice(0, 2).toUpperCase()}
                                    </Avatar>
                                )}
                            </div>
                        ))}

                        {loading && (
                            <div className="flex gap-3">
                                <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-primary shadow-sm mt-1">
                                    <Sparkles className="h-4 w-4 text-primary-foreground" />
                                </div>
                                <div className="rounded-[24px] rounded-bl-sm border border-white/40 bg-white/80 backdrop-blur-md px-5 py-4 shadow-sm dark:border-white/10 dark:bg-white/10">
                                    <div className="flex items-center gap-2 text-[14px] font-medium text-slate-500 dark:text-white/50 animate-pulse">
                                        <Loader2 className="h-4 w-4 animate-spin" />
                                        Thinking...
                                    </div>
                                </div>
                            </div>
                        )}

                        <div ref={bottomRef} className="h-4" />
                    </div>
                )}
            </div>

            {/* ── Composer ── */}
            <div className="absolute bottom-6 left-0 right-0 z-20 mx-auto w-full max-w-3xl px-4 pointer-events-none">
                <div className="mx-auto flex flex-col gap-2 relative pointer-events-auto">
                    {/* quick actions inline */}
                    {messages.length > 0 && (
                        <div className="mb-2 flex gap-2 overflow-x-auto scrollbar-hide pl-2 pr-6">
                            {quickActions.map((qa) => (
                                <button
                                    key={qa.label}
                                    onClick={() => handleQuickAction(qa.prompt)}
                                    className="flex shrink-0 items-center gap-1.5 rounded-full border border-white/40 bg-white/70 backdrop-blur-md px-3.5 py-1.5 text-[13px] font-medium text-slate-600 shadow-sm transition-all hover:-translate-y-0.5 hover:shadow-md hover:bg-white dark:border-white/10 dark:bg-black/40 dark:text-white/60 dark:hover:bg-white/10"
                                >
                                    <qa.icon className="h-[14px] w-[14px]" />
                                    {qa.label}
                                </button>
                            ))}
                        </div>
                    )}

                    <form onSubmit={handleSubmit} className="relative flex items-end gap-2 rounded-[28px] border border-white/40 bg-white/70 p-[6px] text-slate-800 shadow-xl shadow-black/5 backdrop-blur-2xl transition-all focus-within:bg-white/90 focus-within:ring-2 focus-within:ring-primary/20 dark:border-white/10 dark:bg-black/40 dark:text-white dark:focus-within:bg-black/60">
                        <Input
                            ref={inputRef}
                            value={input}
                            onChange={(e) => setInput(e.target.value)}
                            placeholder="Message..."
                            disabled={loading}
                            className="h-11 min-h-[44px] flex-1 border-0 bg-transparent px-4 text-[15px] font-medium tracking-wide placeholder:text-slate-400 focus-visible:ring-0 dark:placeholder:text-white/30"
                        />
                        <Button
                            type="submit"
                            size="icon"
                            disabled={!input.trim() || loading}
                            className="h-10 w-10 shrink-0 rounded-full bg-primary text-primary-foreground shadow-md shadow-primary/20 transition-transform hover:scale-105 active:scale-95 disabled:opacity-50"
                        >
                            {loading ? (
                                <Loader2 className="h-[18px] w-[18px] animate-spin" />
                            ) : (
                                <Send className="h-[18px] w-[18px]" />
                            )}
                        </Button>
                    </form>
                </div>
            </div>
        </div>
    );
}
