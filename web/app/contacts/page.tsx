"use client";

import { useEffect, useRef, useState } from "react";
import { MoreHorizontal, Plus, Shield, UserMinus } from "lucide-react";
import { useRouter } from "next/navigation";
import gsap from "gsap";
import { apiRequest, clearTokens, me } from "../lib/auth";
import { fetchPresence, type PresenceEntry } from "../lib/presence";
import { realtime } from "../lib/realtime";
import AppShell from "../components/AppShell";
import LeftRail from "../components/LeftRail";
import { Avatar } from "../components/ui/avatar";
import { Button } from "../components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../components/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "../components/ui/dropdown-menu";
import { Input } from "../components/ui/input";
import { getAvatarUrl } from "../lib/localProfile";

type Contact = {
  user_id: string;
  display_name: string;
  email: string;
  status: string;
};

export default function ContactsPage() {
  const router = useRouter();
  const mainRef = useRef<HTMLDivElement | null>(null);
  const [userId, setUserId] = useState<string>("");
  const [contacts, setContacts] = useState<Contact[]>([]);
  const [query, setQuery] = useState("");
  const [searchResults, setSearchResults] = useState<Contact[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [presence, setPresence] = useState<Record<string, PresenceEntry>>({});
  const [showAddModal, setShowAddModal] = useState(false);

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

  const search = async () => {
    if (!query.trim()) return;
    const resp = await apiRequest(`/api/contacts/search?query=${encodeURIComponent(query)}`);
    if (!resp.ok) {
      setError("Search failed");
      return;
    }
    const data = await resp.json();
    setSearchResults(data.users || []);
  };

  const updateContact = async (path: string, userId: string) => {
    const resp = await apiRequest(path, {
      method: "POST",
      body: JSON.stringify({ userId }),
    });
    if (!resp.ok) {
      setError("Action failed");
      return;
    }
    await loadContacts();
  };

  const startChat = async (userId: string) => {
    const resp = await apiRequest("/api/chats", {
      method: "POST",
      body: JSON.stringify({ type: "direct", memberIds: [userId] }),
    });
    if (!resp.ok) {
      setError("Failed to create chat");
      return;
    }
    const chat = await resp.json();
    router.push(`/chats/${chat.id}`);
  };

  return (
    <main>
      <AppShell
        leftRail={<LeftRail active="contacts" userId={userId || ""} onLogout={() => { clearTokens(); router.push("/login"); }} />}
        mainPane={
          <div ref={mainRef} className="flex h-full flex-col">
            <div className="flex items-center justify-between border-b border-slate-100 px-5 py-4 dark:border-white/5">
              <div>
                <h2 className="text-xl font-bold tracking-tight text-slate-800 dark:text-white">Contacts</h2>
                <p className="text-sm font-medium text-slate-500 dark:text-white/40">Signed in as {userId || "..."}</p>
              </div>
              <Button onClick={() => setShowAddModal(true)} className="rounded-full bg-primary text-primary-foreground hover:bg-primary/90">
                <Plus className="mr-2 h-4 w-4" />
                Add contact
              </Button>
            </div>
            {error ? <p className="px-5 pt-3 text-sm font-medium text-red-500">{error}</p> : null}
            <div className="border-b border-slate-100 p-4 dark:border-white/5">
              <Input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Search by name or email"
                className="h-11 rounded-xl border-slate-200 bg-slate-50 text-slate-800 placeholder:text-slate-400 dark:border-white/10 dark:bg-black/20 dark:text-white dark:placeholder:text-white/30"
              />
            </div>
            <div className="flex-1 space-y-2 overflow-y-auto p-4">
              {contacts.length === 0 ? <p className="text-center text-sm font-medium text-slate-400 dark:text-white/30 mt-10">No contacts yet.</p> : null}
              {contacts.map((contact) => (
                <div key={contact.user_id} className="grid grid-cols-[44px_1fr_auto] items-center gap-4 rounded-2xl border border-transparent bg-slate-50 p-3 transition-all duration-300 hover:border-slate-200 hover:bg-slate-100 hover:shadow-sm dark:bg-white/5 dark:hover:bg-white/10 dark:hover:border-white/10">
                  <Avatar className="h-11 w-11 text-sm font-semibold" src={getAvatarUrl(contact.user_id)}>
                    {getInitials(contact.display_name || contact.email || contact.user_id)}
                  </Avatar>
                  <div className="min-w-0">
                    <div className="truncate text-base font-semibold text-slate-800 dark:text-white/90">
                      <span className="mr-2 inline-block h-2.5 w-2.5 rounded-full bg-slate-300 align-middle shadow-sm dark:bg-white/20" style={{ backgroundColor: presence[contact.user_id]?.status === "online" ? "#10b981" : undefined }} />
                      {contact.display_name || contact.email}
                    </div>
                    <p className="truncate text-sm font-medium text-slate-500 dark:text-white/40">{contact.email}</p>
                  </div>
                  <div className="flex items-center gap-2">
                    <Button size="sm" onClick={() => startChat(contact.user_id)}>Chat</Button>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button size="icon" variant="ghost" className="h-8 w-8"><MoreHorizontal className="h-4 w-4" /></Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onClick={() => updateContact("/api/contacts/remove", contact.user_id)}>
                          <UserMinus className="mr-2 h-4 w-4" />
                          Remove
                        </DropdownMenuItem>
                        {contact.status !== "blocked" ? (
                          <DropdownMenuItem onClick={() => updateContact("/api/contacts/block", contact.user_id)}>
                            <Shield className="mr-2 h-4 w-4" />
                            Block
                          </DropdownMenuItem>
                        ) : (
                          <DropdownMenuItem onClick={() => updateContact("/api/contacts/unblock", contact.user_id)}>
                            <Shield className="mr-2 h-4 w-4" />
                            Unblock
                          </DropdownMenuItem>
                        )}
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </div>
                </div>
              ))}
            </div>
          </div>
        }
      />
      <Dialog open={showAddModal} onOpenChange={setShowAddModal}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Find users</DialogTitle>
            <DialogDescription>Search by email or display name.</DialogDescription>
          </DialogHeader>
          <div className="flex gap-2">
            <Input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search by email or name" />
            <Button onClick={search}>Search</Button>
          </div>
          <div className="max-h-[300px] space-y-2 overflow-y-auto">
            {searchResults.length === 0 ? <p className="text-sm text-muted-foreground">No results</p> : null}
            {searchResults.map((user) => (
              <div key={user.user_id} className="grid grid-cols-[40px_1fr_auto] items-center gap-3 rounded-lg border p-2">
                <Avatar className="h-10 w-10 text-xs" src={getAvatarUrl(user.user_id)}>{getInitials(user.display_name || user.email || user.user_id)}</Avatar>
                <div className="min-w-0">
                  <p className="truncate font-medium">{user.display_name || user.email}</p>
                  <p className="truncate text-xs text-muted-foreground">{user.email}</p>
                </div>
                <Button size="sm" onClick={() => updateContact("/api/contacts/add", user.user_id)}>Add</Button>
              </div>
            ))}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setShowAddModal(false)}>Close</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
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
