"use client";

import { useEffect, useRef, useState } from "react";
import { PhoneCall } from "lucide-react";
import { useRouter } from "next/navigation";
import gsap from "gsap";
import { apiRequest, clearTokens, me } from "../lib/auth";
import { fetchPresence, type PresenceEntry } from "../lib/presence";
import { realtime } from "../lib/realtime";
import AppShell from "../components/AppShell";
import LeftRail from "../components/LeftRail";
import { Avatar } from "../components/ui/avatar";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { getAvatarUrl } from "../lib/localProfile";

type Contact = {
  user_id: string;
  display_name: string;
  email: string;
  status: string;
};

type Chat = {
  id: string;
  type: string;
  title: string;
  members?: { userId: string }[];
};

type CallItem = {
  roomId: string;
  chatId: string;
  createdBy: string;
  createdAt: number;
  endedAt: number;
  status: "incoming" | "outgoing" | "missed";
  joined: boolean;
};

export default function CallsPage() {
  const router = useRouter();
  const mainRef = useRef<HTMLDivElement | null>(null);
  const [userId, setUserId] = useState<string>("");
  const [chats, setChats] = useState<Chat[]>([]);
  const [contacts, setContacts] = useState<Contact[]>([]);
  const [calls, setCalls] = useState<CallItem[]>([]);
  const [presence, setPresence] = useState<Record<string, PresenceEntry>>({});
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!mainRef.current) return;
    gsap.fromTo(mainRef.current, { autoAlpha: 0, y: 12 }, { autoAlpha: 1, y: 0, duration: 0.35 });
  }, []);

  useEffect(() => {
    me()
      .then((data) => setUserId(data.user_id))
      .catch(() => {
        clearTokens();
        router.push("/login");
      });
  }, [router]);

  const loadContacts = async () => {
    const resp = await apiRequest("/api/contacts");
    if (!resp.ok) {
      setError("Failed to load contacts");
      return;
    }
    const data = await resp.json();
    setContacts(data.contacts || []);
  };

  useEffect(() => {
    loadContacts();
  }, []);

  useEffect(() => {
    apiRequest("/api/chats")
      .then((resp) => resp.json())
      .then((data) => setChats(data.chats || []))
      .catch(() => setChats([]));
  }, []);

  useEffect(() => {
    apiRequest("/api/calls?limit=50")
      .then((resp) => resp.json())
      .then((data) => setCalls(data.calls || []))
      .catch(() => setCalls([]));
  }, []);

  useEffect(() => {
    let mounted = true;
    const load = async () => {
      const ids = contacts.map((c) => c.user_id);
      const data = await fetchPresence(ids);
      if (mounted) {
        setPresence(data);
      }
    };
    load();
    const timer = window.setInterval(load, 15000);
    const unsub = realtime.subscribe((event) => {
      if (event.type === "presence.update") {
        const userId = event.userId as string;
        const status = event.status as "online" | "offline";
        setPresence((prev) => ({ ...prev, [userId]: { status } }));
      }
    });
    return () => {
      mounted = false;
      window.clearInterval(timer);
      unsub();
    };
  }, [contacts]);

  const startChat = async (targetId: string) => {
    const resp = await apiRequest("/api/chats", {
      method: "POST",
      body: JSON.stringify({ type: "direct", memberIds: [targetId] }),
    });
    if (!resp.ok) {
      setError("Failed to start call");
      return;
    }
    const chat = await resp.json();
    router.push(`/chats/${chat.id}?call=1`);
  };

  return (
    <main>
      <AppShell
        leftRail={<LeftRail active="calls" userId={userId || ""} onLogout={() => { clearTokens(); router.push("/login"); }} />}
        secondaryPane={
          <>
            <div className="border-b border-slate-100 p-4 dark:border-white/5">
              <Input placeholder="Search calls" className="h-11 rounded-xl border-slate-200 bg-slate-50 text-slate-800 placeholder:text-slate-400 dark:border-white/10 dark:bg-black/20 dark:text-white dark:placeholder:text-white/30" />
            </div>
            <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-4">
              <p className="text-[10px] font-bold uppercase tracking-widest text-slate-400 dark:text-white/30">Recent calls</p>
              {calls.length === 0 ? <p className="text-sm font-medium text-slate-400 dark:text-white/30">No recent calls yet.</p> : null}
              {calls.map((call) => {
                const chat = chats.find((item) => item.id === call.chatId);
                const title = displayCallTitle(chat, contacts, userId);
                return (
                  <div key={call.roomId} className="grid grid-cols-[44px_1fr_auto] items-center gap-4 rounded-2xl border border-transparent bg-slate-50 p-3 transition-all duration-300 hover:border-slate-200 hover:bg-slate-100 dark:bg-white/5 dark:hover:bg-white/10 dark:hover:border-white/10">
                    <Avatar className="h-11 w-11 text-sm font-semibold text-foreground bg-secondary dark:bg-secondary dark:text-white">{getInitials(title)}</Avatar>
                    <div className="min-w-0">
                      <p className="truncate text-base font-semibold text-slate-800 dark:text-white/90">{title}</p>
                      <p className="truncate text-sm font-medium text-slate-500 dark:text-white/40">
                        {call.status === "missed" ? "Missed" : call.status === "outgoing" ? "Outgoing" : "Incoming"} · {formatTime(call.createdAt * 1000)}
                      </p>
                    </div>
                    <Button size="sm" onClick={() => call.chatId && router.push(`/chats/${call.chatId}?call=1`)} disabled={!call.chatId}>
                      Call
                    </Button>
                  </div>
                );
              })}
              <p className="pt-4 text-[10px] font-bold uppercase tracking-widest text-slate-400 dark:text-white/30">Quick call</p>
              {contacts.length === 0 ? <p className="text-sm font-medium text-slate-400 dark:text-white/30">Add contacts to start calling.</p> : null}
              {contacts.map((contact) => (
                <div key={contact.user_id} className="grid grid-cols-[44px_1fr_auto] items-center gap-4 rounded-2xl border border-transparent bg-slate-50 p-3 transition-all duration-300 hover:border-slate-200 hover:bg-slate-100 dark:bg-white/5 dark:hover:bg-white/10 dark:hover:border-white/10">
                  <Avatar className="h-11 w-11 text-sm font-semibold" src={getAvatarUrl(contact.user_id)}>{getInitials(contact.display_name || contact.email || contact.user_id)}</Avatar>
                  <div className="min-w-0">
                    <p className="truncate text-base font-semibold text-slate-800 dark:text-white/90">
                      <span className="mr-2 inline-block h-2.5 w-2.5 rounded-full bg-slate-300 align-middle shadow-sm dark:bg-white/20" style={{ backgroundColor: presence[contact.user_id]?.status === "online" ? "#10b981" : undefined }} />
                      {contact.display_name || contact.email}
                    </p>
                    <p className="truncate text-sm font-medium text-slate-500 dark:text-white/40">{contact.email}</p>
                  </div>
                  <Button size="sm" onClick={() => startChat(contact.user_id)} className="rounded-full bg-secondary text-primary font-semibold hover:bg-secondary/80">Call</Button>
                </div>
              ))}
            </div>
          </>
        }
        mainPane={
          <div ref={mainRef} className="flex h-full flex-col">
            <div className="flex items-center justify-between border-b border-slate-100 px-5 py-4 dark:border-white/5">
              <div>
                <h2 className="text-xl font-bold tracking-tight text-slate-800 dark:text-white">Calls</h2>
                <p className="text-sm font-medium text-slate-500 dark:text-white/40">Signed in as {userId || "..."}</p>
              </div>
              <Button variant="outline" onClick={() => router.push("/contacts")} className="rounded-xl border-slate-200 bg-transparent text-slate-700 hover:bg-slate-100 dark:border-white/10 dark:text-white/80 dark:hover:bg-white/5">
                Add contact
              </Button>
            </div>
            {error ? <p className="px-5 pt-3 text-sm font-medium text-red-500">{error}</p> : null}
            <div className="flex flex-1 items-center justify-center p-6">
              <div className="flex flex-col items-center gap-5 text-center">
                <div className="flex h-16 w-16 items-center justify-center rounded-full bg-secondary text-primary">
                  <PhoneCall className="h-8 w-8" />
                </div>
                <div>
                  <h3 className="text-xl font-semibold text-slate-800 dark:text-white/90">Zero-latency Calls</h3>
                  <p className="mt-2 max-w-[260px] text-sm text-slate-500 dark:text-white/40">
                    Select a contact from the left menu or use Quick Call to start an encrypted voice call.
                  </p>
                </div>
              </div>
            </div>
          </div>
        }
      />
    </main>
  );
}

function getInitials(value: string): string {
  const trimmed = value.trim();
  if (!trimmed) return "C";
  const parts = trimmed.split(/\s+/);
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return `${parts[0][0] || ""}${parts[1][0] || ""}`.toUpperCase();
}

function displayCallTitle(chat: Chat | undefined, contacts: Contact[], userId: string): string {
  if (!chat) return "Unknown";
  if (chat.type === "CHAT_TYPE_DIRECT") {
    const peer = (chat.members || []).find((m) => m.userId && m.userId !== userId);
    if (peer?.userId) {
      const contact = contacts.find((c) => c.user_id === peer.userId);
      return contact?.display_name || contact?.email || peer.userId.slice(0, 8);
    }
  }
  return chat.title || `Chat ${chat.id.slice(0, 6)}`;
}

function formatTime(ts: number): string {
  const date = new Date(ts);
  return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}
