"use client";

import { useEffect, useRef, useState, useCallback } from "react";
import { useRouter } from "next/navigation";
import {
    Sparkles, Send, Loader2, Trash2, Lightbulb, Languages, PenTool, FileText
} from "lucide-react";
import AppShell from "../components/AppShell";
import LeftRail from "../components/LeftRail";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { Avatar } from "../components/ui/avatar";
import { me, clearTokens, apiRequest } from "../lib/auth";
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
    { label: "Explain", icon: Lightbulb, prompt: "Explain simply: " },
    { label: "Translate", icon: Languages, prompt: "Translate to English: " },
    { label: "Write", icon: PenTool, prompt: "Write a professional text: " },
    { label: "Summarize", icon: FileText, prompt: "Summarize briefly: " },
];

export default function AIPage() {
    const router = useRouter();
    const bottomRef = useRef<HTMLDivElement | null>(null);
    const inputRef = useRef<HTMLInputElement | null>(null);

    const [userId, setUserId] = useState("");
    const [messages, setMessages] = useState<AIMessage[]>([]);
    const [input, setInput] = useState("");
    const [loading, setLoading] = useState(false);

    useEffect(() => {
        me().then((d) => setUserId(d.user_id)).catch(() => router.push("/login"));
        setMessages(loadHistory());
    }, [router]);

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

            let reply = "Sorry, I couldn't get a response.";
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
                content: "⚠️ Connection error to AI service.",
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
        if (!window.confirm("Clear all AI chat history?")) return;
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
        <main>
            <AppShell
                leftRail={
                    <LeftRail
                        active="ai"
                        userId={userId}
                        onLogout={() => { clearTokens(); router.push("/login"); }}
                    />
                }
                secondaryPane={<></>}
                mainPane={
                    <div className="flex h-full flex-col bg-background">
                        {/* ── Header ── */}
                        <div className="sticky top-0 z-10 flex items-center justify-between border-b border-border/50 bg-background/80 px-6 py-3.5 backdrop-blur-xl">
                            <div className="flex items-center gap-3">
                                <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-primary/10 text-primary">
                                    <Sparkles className="h-5 w-5" />
                                </div>
                                <div className="flex flex-col">
                                    <span className="text-[15px] font-semibold text-foreground leading-tight">AI Assistant</span>
                                    <span className="text-[12px] font-medium text-muted-foreground">Personal Assistant</span>
                                </div>
                            </div>
                            <Button
                                size="sm"
                                variant="ghost"
                                onClick={clearHistory}
                                className="h-8 rounded-full px-3 text-xs font-semibold text-muted-foreground hover:bg-destructive/10 hover:text-destructive transition-colors"
                            >
                                <Trash2 className="h-[14px] w-[14px] mr-1" />
                                Clear
                            </Button>
                        </div>

                        {/* ── Messages ── */}
                        <div className="flex-1 overflow-y-auto px-4 py-6 scrollbar-default">
                            {messages.length === 0 ? (
                                <div className="flex h-full flex-col items-center justify-center gap-6 text-center text-muted-foreground">
                                    <div className="flex h-16 w-16 items-center justify-center rounded-2xl bg-primary/10 text-primary">
                                        <Sparkles className="h-8 w-8" />
                                    </div>
                                    <div>
                                        <h2 className="mb-2 text-xl font-bold text-foreground tracking-tight">
                                            How can I help you?
                                        </h2>
                                        <p className="max-w-[260px] text-[13px] leading-relaxed mx-auto">
                                            I can explain concepts, write text, translate languages, and answer questions.
                                        </p>
                                    </div>

                                    {/* Quick actions */}
                                    <div className="mt-4 grid grid-cols-2 gap-3 max-w-[340px]">
                                        {quickActions.map((qa) => (
                                            <button
                                                key={qa.label}
                                                onClick={() => handleQuickAction(qa.prompt)}
                                                className="flex flex-col items-center gap-2 rounded-xl bg-secondary px-4 py-4 text-[13px] font-semibold text-foreground transition-all hover:bg-secondary/80 active:scale-95 border border-border/50"
                                            >
                                                <div className="flex h-10 w-10 items-center justify-center rounded-full bg-background shadow-sm border border-border/50 text-primary">
                                                    <qa.icon className="h-5 w-5" />
                                                </div>
                                                {qa.label}
                                            </button>
                                        ))}
                                    </div>
                                </div>
                            ) : (
                                <div className="space-y-4 max-w-4xl mx-auto">
                                    {messages.map((msg) => (
                                        <div
                                            key={msg.id}
                                            className={cn(
                                                "flex gap-2 group",
                                                msg.role === "user" ? "flex-row-reverse" : "flex-row"
                                            )}
                                        >
                                            {msg.role === "assistant" ? (
                                                <div className="flex h-7 w-7 mt-0.5 shrink-0 items-center justify-center rounded-full bg-primary/10 text-primary">
                                                    <Sparkles className="h-3.5 w-3.5" />
                                                </div>
                                            ) : (
                                                <div className="w-7 shrink-0" />
                                            )}

                                            <div
                                                className={cn(
                                                    "relative max-w-[75%] px-3.5 py-2 text-[15px] leading-[1.35] tracking-tight",
                                                    msg.role === "user"
                                                        ? "bg-primary text-primary-foreground rounded-[18px] rounded-br-[4px]"
                                                        : "bg-secondary text-foreground rounded-[18px] rounded-bl-[4px]"
                                                )}
                                            >
                                                <div className="whitespace-pre-wrap">{msg.content}</div>
                                                <div
                                                    className={cn(
                                                        "flex items-center justify-end gap-1 mt-1 text-[10px] font-medium opacity-60",
                                                        msg.role === "user" ? "text-primary-foreground" : "text-muted-foreground"
                                                    )}
                                                >
                                                    {new Date(msg.timestamp).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
                                                </div>
                                            </div>
                                        </div>
                                    ))}

                                    {loading && (
                                        <div className="flex gap-2 mt-4">
                                            <div className="flex h-7 w-7 mt-0.5 shrink-0 items-center justify-center rounded-full bg-primary/10 text-primary">
                                                <Sparkles className="h-3.5 w-3.5" />
                                            </div>
                                            <div className="bg-secondary rounded-[18px] rounded-bl-[4px] px-4 py-2 text-[15px]">
                                                <div className="flex items-center gap-2 text-muted-foreground">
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
                        <div className="absolute bottom-0 left-0 right-0 bg-background/95 backdrop-blur-xl border-t border-border/50 p-3 pt-2">
                            <div className="mx-auto flex flex-col gap-2 max-w-4xl relative">
                                {/* Inline quick actions */}
                                {messages.length > 0 && (
                                    <div className="flex gap-2 overflow-x-auto pb-1 scrollbar-hide">
                                        {quickActions.map((qa) => (
                                            <button
                                                key={qa.label}
                                                onClick={() => handleQuickAction(qa.prompt)}
                                                className="flex shrink-0 items-center gap-1.5 rounded-full bg-secondary border border-border/50 px-3 py-1.5 text-[12px] font-semibold text-muted-foreground hover:bg-secondary/80 hover:text-foreground transition-colors"
                                            >
                                                <qa.icon className="h-3 w-3" />
                                                {qa.label}
                                            </button>
                                        ))}
                                    </div>
                                )}

                                <form onSubmit={handleSubmit} className="flex gap-2 max-w-4xl mx-auto w-full">
                                    <div className="flex-1 bg-secondary rounded-[20px] border border-border/80 flex items-end overflow-hidden focus-within:ring-2 focus-within:ring-primary/20 transition-shadow">
                                        <Input
                                            ref={inputRef}
                                            value={input}
                                            onChange={(e) => setInput(e.target.value)}
                                            placeholder="Ask AI..."
                                            disabled={loading}
                                            className="min-h-[38px] flex-1 border-0 bg-transparent shadow-none focus-visible:ring-0 text-[15px] font-medium rounded-none px-4"
                                        />
                                        <div className="flex items-center pb-1 pr-1 shrink-0">
                                            <Button
                                                type="submit"
                                                disabled={!input.trim() || loading}
                                                size="icon"
                                                className="h-[30px] w-[30px] rounded-full bg-primary text-primary-foreground shrink-0 transition-transform hover:scale-105 active:scale-95 disabled:opacity-50"
                                            >
                                                {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4 ml-0.5" />}
                                            </Button>
                                        </div>
                                    </div>
                                </form>
                            </div>
                        </div>
                    </div>
                }
            />
        </main>
    );
}
