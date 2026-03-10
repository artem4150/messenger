"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { Bell, Plus } from "lucide-react";
import { usePathname, useRouter } from "next/navigation";
import gsap from "gsap";
import { apiRequest, clearTokens, me } from "../lib/auth";
import { fetchPresence, type PresenceEntry } from "../lib/presence";
import { realtime } from "../lib/realtime";
import { registerServiceWorker, subscribeToPush } from "../lib/push";
import AppShell from "../components/AppShell";
import ChatList from "../components/ChatList";
import LeftRail from "../components/LeftRail";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "../components/ui/dialog";
import { Avatar } from "../components/ui/avatar";
import { getAvatarUrl } from "../lib/localProfile";

type Contact = {
  user_id: string;
  display_name: string;
  email: string;
  status: string;
};

export default function ChatsPage() {
  const router = useRouter();
  const pathname = usePathname();
  const mainRef = useRef<HTMLDivElement | null>(null);
  const [userId, setUserId] = useState<string | null>(null);
  const [chats, setChats] = useState<any[]>([]);
  const [lastMessages, setLastMessages] = useState<Record<string, { text: string; createdAt: number }>>({});
  const [contacts, setContacts] = useState<Contact[]>([]);
  const [createError, setCreateError] = useState<string | null>(null);
  const [presence, setPresence] = useState<Record<string, PresenceEntry>>({});
  const [pushReady, setPushReady] = useState(false);
  const [pushError, setPushError] = useState<string | null>(null);
  const [pushPermission, setPushPermission] = useState<NotificationPermission>("default");

  const [createGroupOpen, setCreateGroupOpen] = useState(false);
  const [groupName, setGroupName] = useState("");
  const [groupMembers, setGroupMembers] = useState<Set<string>>(new Set());
  const [isCreatingGroup, setIsCreatingGroup] = useState(false);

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

  useEffect(() => {
    if (typeof window === "undefined" || !("Notification" in window)) return;
    setPushPermission(Notification.permission);
    registerServiceWorker().then(() => setPushReady(true));
  }, []);

  useEffect(() => {
    apiRequest("/api/chats")
      .then((resp) => resp.json())
      .then((data) => setChats(data.chats || []))
      .catch(() => setChats([]));
  }, []);

  useEffect(() => {
    if (chats.length === 0) return;
    let mounted = true;
    const load = async () => {
      const entries = await Promise.all(
        chats.map(async (chat) => {
          const resp = await apiRequest(`/api/chats/messages?chatId=${chat.id}&limit=1`);
          if (!resp.ok) return [chat.id, null] as const;
          const data = await resp.json();
          const msg = data.messages?.[0];
          if (!msg) return [chat.id, null] as const;
          return [
            chat.id,
            {
              text: msg.text || (msg.kind === "MESSAGE_KIND_VOICE" ? "Voice message" : "New message"),
              createdAt: msg.createdAt ? msg.createdAt * 1000 : Date.now(),
            },
          ] as const;
        })
      );
      if (!mounted) return;
      const map: Record<string, { text: string; createdAt: number }> = {};
      for (const [id, info] of entries) {
        if (info) map[id] = info;
      }
      setLastMessages(map);
    };
    load();
    return () => {
      mounted = false;
    };
  }, [chats]);

  useEffect(() => {
    apiRequest("/api/contacts")
      .then((resp) => resp.json())
      .then((data) => setContacts(data.contacts || []))
      .catch(() => setContacts([]));
  }, []);

  useEffect(() => {
    let mounted = true;
    const load = async () => {
      const ids = new Set<string>();
      chats.forEach((chat) => {
        (chat.members || []).forEach((m: any) => {
          if (m.userId && m.userId !== userId) {
            ids.add(m.userId);
          }
        });
      });
      const data = await fetchPresence(Array.from(ids));
      if (mounted) {
        setPresence(data);
      }
    };
    load();
    const timer = window.setInterval(load, 15000);
    const unsub = realtime.subscribe((event) => {
      if (event.type === "presence.update") {
        const id = event.userId as string;
        const status = event.status as "online" | "offline";
        setPresence((prev) => ({ ...prev, [id]: { status } }));
      }
    });
    return () => {
      mounted = false;
      window.clearInterval(timer);
      unsub();
    };
  }, [chats, userId]);

  const enablePush = async () => {
    setPushError(null);
    const ok = await subscribeToPush();
    if (!ok) {
      setPushError("Unable to enable notifications");
      return;
    }
    setPushPermission("granted");
  };

  const deleteChat = async (chatId: string) => {
    const ok = window.confirm("Delete this chat? This will remove it from your list.");
    if (!ok) return;
    const resp = await apiRequest(`/api/chats?chatId=${chatId}`, { method: "DELETE" });
    if (!resp.ok) {
      setCreateError("Failed to delete chat.");
      return;
    }
    setChats((prev) => prev.filter((chat) => chat.id !== chatId));
  };

  const createGroup = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!groupName.trim() || groupMembers.size === 0) return;
    setIsCreatingGroup(true);
    setCreateError(null);
    try {
      const resp = await apiRequest("/api/chats", {
        method: "POST",
        body: JSON.stringify({
          type: "group",
          title: groupName.trim(),
          memberIds: Array.from(groupMembers),
        }),
      });
      if (!resp.ok) {
        const data = await resp.json().catch(() => ({}));
        throw new Error(data.message || "Failed to create group");
      }
      const data = await resp.json();
      const createdChat = data.chat || data;
      if (createdChat?.id) {
        setChats((prev) => [createdChat, ...prev]);
        setCreateGroupOpen(false);
        setGroupName("");
        setGroupMembers(new Set());
        router.push(`/chats/${createdChat.id}`);
      }
    } catch (err: any) {
      setCreateError(err.message);
    } finally {
      setIsCreatingGroup(false);
    }
  };

  const toggleGroupMember = (id: string) => {
    setGroupMembers((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  return (
    <main>
      <AppShell
        leftRail={<LeftRail active="chats" userId={userId || ""} onLogout={() => { clearTokens(); router.push("/login"); }} />}
        secondaryPane={
          <>
            <div className="flex items-center gap-2 border-b border-slate-100 p-4 dark:border-white/5">
              <Input placeholder="Search chats" className="h-11 flex-1 rounded-xl border-slate-200 bg-slate-50 text-slate-800 placeholder:text-slate-400 dark:border-white/10 dark:bg-black/20 dark:text-white dark:placeholder:text-white/30" />
              <Dialog open={createGroupOpen} onOpenChange={setCreateGroupOpen}>
                <DialogTrigger asChild>
                  <Button size="icon" variant="outline" className="h-11 w-11 rounded-xl shrink-0 dark:border-white/10 dark:bg-white/5 dark:hover:bg-white/10">
                    <Plus className="h-5 w-5" />
                  </Button>
                </DialogTrigger>
                <DialogContent className="sm:max-w-md bg-white dark:bg-[#0a061d] dark:border-white/10">
                  <DialogHeader>
                    <DialogTitle className="dark:text-white">Create Group</DialogTitle>
                    <DialogDescription className="dark:text-white/60">Select participants to join your new group chat.</DialogDescription>
                  </DialogHeader>
                  <form onSubmit={createGroup} className="space-y-4 pt-4">
                    <div className="space-y-2">
                      <Input
                        placeholder="Group Name"
                        value={groupName}
                        onChange={(e) => setGroupName(e.target.value)}
                        required
                        className="dark:border-white/10 dark:bg-black/20 dark:text-white"
                      />
                    </div>
                    <div className="space-y-2">
                      <div className="text-sm font-medium dark:text-white/80">Select Members ({groupMembers.size})</div>
                      <div className="flex max-h-[300px] flex-col gap-2 overflow-y-auto rounded-lg border border-slate-100 p-2 dark:border-white/5">
                        {contacts.filter(c => c.user_id !== userId).map((contact) => (
                          <label key={contact.user_id} className="flex cursor-pointer items-center justify-between rounded-md p-2 hover:bg-slate-50 dark:hover:bg-white/5">
                            <div className="flex items-center gap-3">
                              <Avatar className="h-8 w-8 text-xs font-semibold" src={getAvatarUrl(contact.user_id)}>
                                {(contact.display_name || contact.email || contact.user_id).slice(0, 2).toUpperCase()}
                              </Avatar>
                              <div>
                                <div className="text-sm font-medium dark:text-white">{contact.display_name || "Unknown"}</div>
                                <div className="text-xs text-slate-500 dark:text-white/40">{contact.email}</div>
                              </div>
                            </div>
                            <input
                              type="checkbox"
                              checked={groupMembers.has(contact.user_id)}
                              onChange={() => toggleGroupMember(contact.user_id)}
                              className="h-4 w-4 rounded border-border text-primary focus:ring-primary bg-background"
                            />
                          </label>
                        ))}
                      </div>
                    </div>
                    {createError && <p className="text-sm text-destructive">{createError}</p>}
                    <DialogFooter>
                      <Button type="button" variant="outline" onClick={() => setCreateGroupOpen(false)} className="dark:border-white/10 dark:text-white">Cancel</Button>
                      <Button type="submit" disabled={isCreatingGroup || !groupName.trim() || groupMembers.size === 0} className="rounded-full bg-primary text-primary-foreground hover:bg-primary/90">
                        {isCreatingGroup ? "Creating..." : "Create"}
                      </Button>
                    </DialogFooter>
                  </form>
                </DialogContent>
              </Dialog>
            </div>
            <ChatList
              chats={chats}
              activeChatId={pathname?.replace("/chats/", "")}
              userId={userId}
              contacts={contacts}
              presence={Object.fromEntries(Object.entries(presence).map(([k, v]) => [k, v.status]))}
              lastMessages={lastMessages}
              onDeleteChat={deleteChat}
            />
          </>
        }
        mainPane={
          <div ref={mainRef} className="flex h-full flex-col">
            <div className="flex items-center justify-between border-b border-slate-100 px-5 py-4 dark:border-white/5">
              <div>
                <strong className="text-xl font-bold tracking-tight text-slate-800 dark:text-white">Choose a chat</strong>
                <p className="text-sm font-medium text-slate-500 dark:text-white/40">Select a chat to start messaging</p>
              </div>
              <div className="flex items-center gap-3">
                {pushReady && pushPermission !== "granted" && (
                  <Button variant="outline" onClick={enablePush} className="rounded-xl border-slate-200 bg-transparent text-slate-700 hover:bg-slate-100 dark:border-white/10 dark:text-white/80 dark:hover:bg-white/5">
                    <Bell className="mr-2 h-4 w-4" />
                    Notifications
                  </Button>
                )}
                <Link href="/contacts">
                  <Button className="rounded-full bg-primary text-primary-foreground hover:bg-primary/90">
                    <Plus className="mr-2 h-4 w-4" />
                    New Chat
                  </Button>
                </Link>
              </div>
            </div>

            <div className="flex flex-1 items-center justify-center p-6">
              <div className="flex flex-col items-center gap-5 text-center">
                <div className="flex h-16 w-16 items-center justify-center rounded-full bg-secondary text-primary">
                  <svg className="h-8 w-8" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
                  </svg>
                </div>
                <div>
                  <h3 className="text-xl font-semibold text-slate-800 dark:text-white/90">Your Messages</h3>
                  <p className="mt-2 text-sm text-slate-500 dark:text-white/40">
                    Send private messages to a friend or create a group chat.
                  </p>
                </div>
                {createError ? <p className="text-sm font-medium text-red-500">{createError}</p> : null}
                {pushError ? <p className="text-sm font-medium text-red-500">{pushError}</p> : null}
              </div>
            </div>
          </div>
        }
      />
    </main>
  );
}
