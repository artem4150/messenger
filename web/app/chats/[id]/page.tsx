"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { apiRequest, clearTokens, me } from "../../lib/auth";
import { formatPresence } from "../../lib/presence";
import { realtime } from "../../lib/realtime";
import AppShell from "../../components/AppShell";
import ChatList from "../../components/ChatList";
import LeftRail from "../../components/LeftRail";
import AIChatPane from "../../components/AIChatPane";
import { Avatar } from "../../components/ui/avatar";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "../../components/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "../../components/ui/dropdown-menu";
import { Input } from "../../components/ui/input";
import { Textarea } from "../../components/ui/textarea";
import { cn } from "../../lib/utils";
import { getAvatarUrl } from "../../lib/localProfile";
import { loadReactions, saveReactions, type ReactionsByMessage } from "../../lib/localReactions";
import { Plus, Users, Sparkles, Phone, MoreHorizontal, File, Mic, Video, Send, Loader2, Check, Play, Pause, UserPlus, Trash2, Languages } from "lucide-react";
import TypingIndicator from "../../components/TypingIndicator";
import MessageStatus from "../../components/MessageStatus";

// Custom Hooks
import { useChatMessages, getDirectMember } from "./hooks/useChatMessages";
import { useDirectPresence } from "./hooks/useDirectPresence";
import { useVoiceRecording } from "./hooks/useVoiceRecording";
import { useCall } from "../../components/CallProvider";

type Contact = {
  user_id: string;
  display_name: string;
  email: string;
  status: string;
};

export default function ChatDetailPage() {
  const params = useParams<{ id: string }>();
  const chatId = params.id;
  const router = useRouter();
  const searchParams = useSearchParams();

  const [userId, setUserId] = useState<string>("");
  const [draft, setDraft] = useState("");

  // App state
  const [contactMap, setContactMap] = useState<Record<string, { name: string }>>({});
  const [contacts, setContacts] = useState<Contact[]>([]);
  const [chatList, setChatList] = useState<any[]>([]);
  const [lastMessages, setLastMessages] = useState<Record<string, { text: string; createdAt: number }>>({});
  const [presenceList, setPresenceList] = useState<Record<string, any>>({});

  // Chat state
  const [chatTitle, setChatTitle] = useState<string>(`Chat ${chatId}`);
  const [chatMemberCount, setChatMemberCount] = useState<number>(0);
  const [directPeerId, setDirectPeerId] = useState<string>("");
  const chat = useMemo(() => ({ id: chatId, title: chatTitle }), [chatId, chatTitle]);
  const [reactions, setReactions] = useState<ReactionsByMessage>({});

  // UI states
  const [pendingAttachment, setPendingAttachment] = useState<{ name: string; url: string; type: string } | null>(null);
  const [aiOpen, setAiOpen] = useState(false);
  const [tone, setTone] = useState<"formal" | "friendly" | "short">("friendly");
  const [suggestions, setSuggestions] = useState<string[]>([]);
  const [suggestionsLoading, setSuggestionsLoading] = useState(false);
  const [suggestionsError, setSuggestionsError] = useState<string | null>(null);
  const [summaryData, setSummaryData] = useState<{ summary: string[]; todos: any[] } | null>(null);
  const [summaryLoading, setSummaryLoading] = useState(false);
  const [summaryError, setSummaryError] = useState<string | null>(null);
  const [smartReplies, setSmartReplies] = useState<string[]>([]);
  const [smartRepliesLoading, setSmartRepliesLoading] = useState(false);
  const [translations, setTranslations] = useState<Record<string, string>>({});
  const [translatingMsgId, setTranslatingMsgId] = useState<string | null>(null);
  const [autoTranslate, setAutoTranslate] = useState(false);
  const [autoTranslateTarget, setAutoTranslateTarget] = useState("Russian");

  // Dialogs
  const [createGroupOpen, setCreateGroupOpen] = useState(false);
  const [groupName, setGroupName] = useState("");
  const [groupMembers, setGroupMembers] = useState<Set<string>>(new Set());
  const [isCreatingGroup, setIsCreatingGroup] = useState(false);
  const [createGroupError, setCreateGroupError] = useState<string | null>(null);
  const [groupMembersOpen, setGroupMembersOpen] = useState(false);
  const [addMemberOpen, setAddMemberOpen] = useState(false);
  const [addMemberId, setAddMemberId] = useState("");
  const [isAddingMember, setIsAddingMember] = useState(false);
  const [addMemberError, setAddMemberError] = useState<string | null>(null);
  const [aiSummaryOpen, setAiSummaryOpen] = useState(false);
  const [aiSummaryData, setAiSummaryData] = useState<{ summary: string | string[]; action_items?: string[] } | null>(null);
  const [aiSummaryLoading, setAiSummaryLoading] = useState(false);
  const [aiSummarySaving, setAiSummarySaving] = useState(false);
  const [aiSummarySaved, setAiSummarySaved] = useState(false);
  const [aiSummarySaveError, setAiSummarySaveError] = useState<string | null>(null);
  const [mediaDialogOpen, setMediaDialogOpen] = useState(false);

  // Refs
  const messageListRef = useRef<HTMLDivElement | null>(null);
  const attachmentInputRef = useRef<HTMLInputElement | null>(null);
  const callAutoStartRef = useRef(false);

  // Hooks Hooks Hooks
  const { messages, setMessages, typingUsers, insertSorted, sortMessages } = useChatMessages(chatId, userId);
  const { peerStatus, peerLastSeen } = useDirectPresence(directPeerId);
  const voiceRec = useVoiceRecording();
  const call = useCall();

  // Initial Auth
  useEffect(() => {
    me()
      .then((data) => setUserId(data.user_id))
      .catch(() => {
        clearTokens();
        router.push("/login");
      });
  }, [router]);

  // Load Reactions
  useEffect(() => {
    setReactions(loadReactions(chatId));
  }, [chatId]);

  useEffect(() => {
    if (typeof window === "undefined") return;
    const rawEnabled = localStorage.getItem(`messenger_auto_translate_${chatId}`);
    const rawTarget = localStorage.getItem(`messenger_auto_translate_target_${chatId}`);
    setAutoTranslate(rawEnabled === "1");
    if (rawTarget) setAutoTranslateTarget(rawTarget);
  }, [chatId]);

  useEffect(() => {
    if (typeof window === "undefined") return;
    localStorage.setItem(`messenger_auto_translate_${chatId}`, autoTranslate ? "1" : "0");
    localStorage.setItem(`messenger_auto_translate_target_${chatId}`, autoTranslateTarget);
  }, [chatId, autoTranslate, autoTranslateTarget]);

  // Contacts
  useEffect(() => {
    apiRequest("/api/contacts")
      .then((resp) => resp.json())
      .then((data) => {
        setContacts(data.contacts || []);
        const map: Record<string, { name: string }> = {};
        for (const contact of data.contacts || []) {
          map[contact.user_id] = { name: contact.display_name || contact.email || contact.user_id };
        }
        setContactMap(map);
      })
      .catch(() => {
        setContactMap({});
        setContacts([]);
      });
  }, []);

  const loadChats = () =>
    apiRequest("/api/chats")
      .then((resp) => resp.json())
      .then((data) => {
        setChatList(data.chats || []);
        const found = (data.chats || []).find((c: any) => c.id === chatId);
        if (found) {
          setChatTitle(found.title || `Chat ${chatId.slice(0, 6)}`);
          setChatMemberCount((found.members || []).length);
          if (found.type === "CHAT_TYPE_DIRECT") {
            const peer = getDirectMember(found.members || [], userId);
            if (peer) {
              setChatTitle((prev) => displayName(peer, contactMap) || prev);
              setDirectPeerId(peer);
            }
          }
        }
      })
      .catch(() => undefined);

  // Chat Info
  useEffect(() => {
    loadChats();
  }, [chatId, userId, contactMap]);

  // Smart Previews for sidebar
  useEffect(() => {
    if (chatList.length === 0) return;
    let mounted = true;
    const load = async () => {
      const entries = await Promise.all(
        chatList.map(async (c) => {
          const resp = await apiRequest(`/api/chats/messages?chatId=${c.id}&limit=1`);
          if (!resp.ok) return [c.id, null] as const;
          const data = await resp.json();
          const msg = data.messages?.[0];
          if (!msg) return [c.id, null] as const;
          return [
            c.id,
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
    return () => { mounted = false; };
  }, [chatList]);

  // Handle incoming 'call' URL param
  useEffect(() => {
    if (callAutoStartRef.current) return;
    if (searchParams?.get("call") !== "1") return;
    callAutoStartRef.current = true;
    call.startCall(chatId);
    router.replace(`/chats/${chatId}`);
  }, [searchParams, chatId, router, call]);

  // Scroll to bottom
  useEffect(() => {
    const list = messageListRef.current;
    if (!list) return;
    list.scrollTo({ top: list.scrollHeight, behavior: "smooth" });
  }, [messages.length]);

  const generateSmartReply = async () => {
    if (smartRepliesLoading) return;
    setSmartRepliesLoading(true);
    setSmartReplies([]);
    try {
      const resp = await apiRequest("/api/ai/smart-reply", {
        method: "POST",
        body: JSON.stringify({ chatId, tone: "friendly" })
      });
      if (resp.ok) {
        const data = await resp.json();
        setSmartReplies(data.replies || []);
      }
    } catch { }
    setSmartRepliesLoading(false);
  };

  useEffect(() => {
    if (aiSummaryOpen && !aiSummaryData && !aiSummaryLoading) {
      setAiSummaryLoading(true);
      apiRequest("/api/ai/chat-summary", {
        method: "POST",
        body: JSON.stringify({ chatId })
      })
        .then(res => res.json())
        .then(data => setAiSummaryData(data))
        .catch(() => { })
        .finally(() => setAiSummaryLoading(false));
    }
  }, [aiSummaryOpen, aiSummaryData, aiSummaryLoading, chatId]);

  useEffect(() => {
    if (!aiSummaryOpen) {
      setAiSummarySaving(false);
      setAiSummarySaved(false);
      setAiSummarySaveError(null);
    }
  }, [aiSummaryOpen]);

  useEffect(() => {
    if (!autoTranslate || !userId) return;
    const queue = messages
      .filter((m) =>
        m.userId !== userId &&
        !m.system &&
        Boolean(m.text?.trim()) &&
        !translations[m.id] &&
        !isLegacyMediaCaption(m.text || "")
      )
      .slice(-10);
    if (queue.length === 0) return;

    let cancelled = false;
    const run = async () => {
      for (const msg of queue) {
        if (cancelled) break;
        setTranslatingMsgId(msg.id);
        try {
          const resp = await apiRequest("/api/ai/translate", {
            method: "POST",
            body: JSON.stringify({ text: msg.text, target: autoTranslateTarget }),
          });
          if (!resp.ok) continue;
          const data = await resp.json();
          const translated = String(data.translation || "").trim();
          if (!translated) continue;
          setTranslations((prev) => ({ ...prev, [msg.id]: translated }));
        } catch {
          // ignore translation failures for individual messages
        } finally {
          if (!cancelled) setTranslatingMsgId(null);
        }
      }
    };
    run();
    return () => {
      cancelled = true;
    };
  }, [autoTranslate, autoTranslateTarget, messages, userId]);

  const aiSummaryText = Array.isArray(aiSummaryData?.summary)
    ? aiSummaryData?.summary.join("\n")
    : (aiSummaryData?.summary || "");

  const saveChatSummaryToArchive = async () => {
    if (!aiSummaryText.trim() || aiSummarySaving) return;
    setAiSummarySaving(true);
    setAiSummarySaved(false);
    setAiSummarySaveError(null);
    try {
      const resp = await apiRequest("/api/profile/summaries", {
        method: "POST",
        body: JSON.stringify({
          kind: "chat",
          title: `Chat summary ${new Date().toLocaleString()}`,
          content: aiSummaryText.trim(),
        }),
      });
      if (!resp.ok) throw new Error("Failed to save summary");
      setAiSummarySaved(true);
    } catch (err: any) {
      setAiSummarySaveError(err?.message || "Failed to save summary");
    } finally {
      setAiSummarySaving(false);
    }
  };

  const onPickAttachment = async (file?: File) => {
    if (!file) return;
    voiceRec.setComposerError(null);
    try {
      const formData = new FormData();
      formData.append("file", file);
      const resp = await apiRequest("/api/upload", {
        method: "POST",
        body: formData,
      });
      if (!resp.ok) {
        voiceRec.setComposerError("Failed to upload file");
        return;
      }
      const data = await resp.json() as { media_url: string; filename: string };
      setPendingAttachment({ url: data.media_url, name: data.filename, type: file.type });
      voiceRec.setPendingCircle(null);
      voiceRec.setPendingVoice(null);
      voiceRec.setTranscriptDraft("");
      voiceRec.transcriptCombinedRef.current = "";
      voiceRec.transcriptFinalRef.current = "";
    } catch (err) {
      voiceRec.setComposerError("Failed to upload file");
    } finally {
      if (attachmentInputRef.current) {
        attachmentInputRef.current.value = "";
      }
    }
  };

  const handleSend = async (e: React.FormEvent) => {
    e.preventDefault();
    if (voiceRec.isRecordingCircle) {
      voiceRec.stopCircleRecording();
      return;
    }
    if (voiceRec.isRecordingVoice) {
      voiceRec.stopVoiceRecording();
      return;
    }
    const hasDraft = Boolean(draft.trim());
    const hasAttachment = Boolean(pendingAttachment);
    const hasCircle = Boolean(voiceRec.pendingCircle);
    const hasVoice = Boolean(voiceRec.pendingVoice);
    if (!hasDraft && !hasAttachment && !hasCircle && !hasVoice) return;

    const kind = hasCircle || hasVoice ? "voice" : "text";
    const mediaUrl = voiceRec.pendingCircle?.url || voiceRec.pendingVoice?.url || pendingAttachment?.url || "";
    const text = hasDraft
      ? draft.trim()
      : hasCircle
        ? (voiceRec.pendingCircle?.transcript || "").trim()
        : hasVoice
          ? (voiceRec.pendingVoice?.transcript || "").trim()
          : `Attachment: ${pendingAttachment?.name || "file"}`;

    const clientMessageId = createClientMessageId();
    const optimistic = {
      id: `local-${clientMessageId}`,
      chatId,
      userId,
      text,
      kind: kind === "voice" ? "MESSAGE_KIND_VOICE" : "MESSAGE_KIND_TEXT",
      mediaUrl,
      createdAt: Date.now(),
      clientMessageId,
      read: false,
    };

    setMessages((prev) => insertSorted(prev, optimistic));
    const resp = await apiRequest(`/api/chats/messages?chatId=${chatId}`, {
      method: "POST",
      body: JSON.stringify({ text, kind, mediaUrl, clientMessageId }),
    });

    if (!resp.ok) {
      setMessages((prev) => prev.filter((m) => m.id !== optimistic.id));
      return;
    }
    const data = (await resp.json()) as any;
    setMessages((prev) =>
      sortMessages(
        prev.map((m) =>
          m.clientMessageId === clientMessageId
            ? {
              ...m,
              id: data.id,
              userId: data.senderId,
              createdAt: data.createdAt * 1000,
            }
            : m
        )
      )
    );
    setDraft("");
    setPendingAttachment(null);
    voiceRec.setPendingCircle(null);
    voiceRec.setPendingVoice(null);
    voiceRec.setTranscriptDraft("");
    realtime.send({ type: "typing.stop", chatId });
  };

  const handleTyping = (value: string) => {
    setDraft(value);
    realtime.send({ type: value ? "typing.start" : "typing.stop", chatId });
  };

  const currentChat = chatList.find((c: any) => c.id === chatId);
  const isGroupChat = currentChat?.type === "CHAT_TYPE_GROUP";
  const memberList = (currentChat?.members || []) as Array<{ userId: string; role?: string }>;
  const currentMemberRole = String(memberList.find((m) => m.userId === userId)?.role || "");
  const canManageMembers = /OWNER|ADMIN/.test(currentMemberRole);

  const deleteChat = async () => {
    const ok = window.confirm("Delete this chat? This will remove it from your list.");
    if (!ok) return;
    const resp = await apiRequest(`/api/chats?chatId=${chatId}`, { method: "DELETE" });
    if (!resp.ok) return;
    router.push("/chats");
  };

  const toggleGroupMember = (id: string) => {
    setGroupMembers((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const createGroup = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!groupName.trim() || groupMembers.size === 0) return;
    setIsCreatingGroup(true);
    setCreateGroupError(null);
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
        setCreateGroupOpen(false);
        setGroupName("");
        setGroupMembers(new Set());
        await loadChats();
        router.push(`/chats/${createdChat.id}`);
      }
    } catch (err: any) {
      setCreateGroupError(err?.message || "Failed to create group");
    } finally {
      setIsCreatingGroup(false);
    }
  };

  const addMemberToGroup = async () => {
    if (!addMemberId || !chatId) return;
    setIsAddingMember(true);
    setAddMemberError(null);
    try {
      const resp = await apiRequest("/api/chats/members", {
        method: "POST",
        body: JSON.stringify({ chatId, userId: addMemberId }),
      });
      if (!resp.ok) {
        const data = await resp.json().catch(() => ({}));
        throw new Error(data.message || "Failed to add member");
      }
      setAddMemberOpen(false);
      setAddMemberId("");
      await loadChats();
    } catch (err: any) {
      setAddMemberError(err?.message || "Failed to add member");
    } finally {
      setIsAddingMember(false);
    }
  };

  const removeMemberFromGroup = async (targetUserId: string) => {
    const isSelf = targetUserId === userId;
    const confirmed = window.confirm(isSelf ? "Leave this group?" : "Remove this member from group?");
    if (!confirmed) return;
    try {
      const resp = await apiRequest("/api/chats/members", {
        method: "DELETE",
        body: JSON.stringify({ chatId, userId: targetUserId }),
      });
      if (!resp.ok) {
        const data = await resp.json().catch(() => ({}));
        throw new Error(data.message || "Failed to remove member");
      }
      await loadChats();
      if (isSelf) router.push("/chats");
    } catch (err: any) {
      setAddMemberError(err?.message || "Failed to remove member");
    }
  };

  return (
    <main>
      <AppShell
        leftRail={<LeftRail active="chats" userId={userId || ""} onLogout={() => { clearTokens(); router.push("/login"); }} />}
        secondaryPane={
          <>
            <div className="flex items-center gap-2 border-b border-border p-4 bg-secondary">
              <Input placeholder="Search messages" className="h-9 flex-1 rounded-md border-border bg-background placeholder:text-muted-foreground" />
              <Button size="icon" variant="outline" className="h-9 w-9 shrink-0" onClick={() => setCreateGroupOpen(true)}>
                <Plus className="h-4 w-4" />
              </Button>
            </div>
            <ChatList
              chats={chatList}
              activeChatId={chatId}
              userId={userId}
              contacts={Object.entries(contactMap).map(([user_id, value]) => ({ user_id, display_name: value.name, email: value.name }))}
              presence={presenceList}
              lastMessages={lastMessages}
              onDeleteChat={deleteChat}
            />
          </>
        }
        mainPane={
          chatId === "ai" ? (
            <AIChatPane userId={userId || ""} />
          ) : (
            <div className="flex h-full flex-col relative bg-background">
              {/* Header - Apple Glass style */}
              <div className="sticky top-0 z-20 flex items-center justify-between border-b border-border/50 bg-background/80 backdrop-blur-xl px-4 py-3">
                <div className="flex items-center gap-3">
                  <Avatar className="h-9 w-9 text-xs font-semibold">{getInitials(chat?.title || chatId)}</Avatar>
                  <div className="flex flex-col">
                    <span className="text-[15px] font-semibold text-foreground leading-tight">{chat?.title || "Chat"}</span>
                    {directPeerId ? (
                      <span className="text-[12px] font-medium text-muted-foreground">
                        {peerStatus === "online" ? "Online" : formatPresence({ status: peerStatus, lastSeen: peerLastSeen })}
                      </span>
                    ) : (
                      <span className="text-[12px] font-medium text-muted-foreground">{chatMemberCount} participants</span>
                    )}
                  </div>
                </div>
                <div className="flex items-center gap-1">
                  {isGroupChat && (
                    <Button size="icon" variant="ghost" className="rounded-full text-muted-foreground hover:text-foreground" onClick={() => setGroupMembersOpen(true)}>
                      <Users className="h-5 w-5" />
                    </Button>
                  )}
                  <Button
                    size="icon"
                    variant="ghost"
                    className={cn("rounded-full", autoTranslate ? "text-primary" : "text-muted-foreground hover:text-foreground")}
                    onClick={() => setAutoTranslate((prev) => !prev)}
                    title={autoTranslate ? "Disable auto-translate" : "Enable auto-translate"}
                  >
                    <Languages className="h-5 w-5" />
                  </Button>
                  <Button size="icon" variant="ghost" className="rounded-full text-primary" onClick={() => call.startCall(chatId)} disabled={!!call.callRoomId}>
                    <Phone className="h-5 w-5" />
                  </Button>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button size="icon" variant="ghost" className="rounded-full text-muted-foreground hover:text-foreground">
                        <MoreHorizontal className="h-5 w-5" />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end" className="w-[180px] rounded-xl bg-white dark:bg-[#1C1C1E] z-50 shadow-lg border border-border">
                      <DropdownMenuItem className="gap-2 text-primary focus:text-primary cursor-pointer" onSelect={() => setAiSummaryOpen(true)}>
                        <Sparkles className="h-4 w-4" /> AI Summary
                      </DropdownMenuItem>
                      <DropdownMenuItem className="gap-2 cursor-pointer" onSelect={() => setMediaDialogOpen(true)}>
                        <File className="h-4 w-4" /> Media & Files
                      </DropdownMenuItem>
                      <div className="h-[1px] bg-border my-1" />
                      <DropdownMenuItem className="text-destructive focus:bg-destructive focus:text-destructive-foreground cursor-pointer" onSelect={deleteChat}>
                        Delete Chat
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              </div>

              {/* Messages Area */}
              <div className="flex-1 space-y-2 overflow-y-auto p-4 pb-32 scrollbar-default" ref={messageListRef}>
                {messages.map((msg, idx) => {
                  const prev = messages[idx - 1];
                  const sameAuthor =
                    prev && !prev.system && !msg.system &&
                    prev.userId === msg.userId &&
                    Math.abs(msg.createdAt - prev.createdAt) <= 3 * 60 * 1000;
                  const isOwn = msg.userId === userId;

                  if (msg.system) {
                    return (
                      <div key={msg.id} className="mx-auto my-4 max-w-fit rounded-full px-3 py-1 text-[11px] font-medium text-muted-foreground text-center">
                        {msg.text}
                      </div>
                    );
                  }

                  return (
                    <div
                      key={msg.id}
                      data-message-row
                      className={cn(
                        "flex items-end gap-2 group",
                        isOwn ? "flex-row-reverse" : "flex-row",
                        sameAuthor ? "mt-0.5" : "mt-3"
                      )}
                    >
                      {!isOwn && !sameAuthor ? (
                        <Avatar className="h-7 w-7 text-[9px] mb-1">
                          {getInitials(displayName(msg.userId, contactMap))}
                        </Avatar>
                      ) : (
                        <div className="w-7 shrink-0" />
                      )}

                      {(() => {
                        const isCircle = isVideoCircle(msg);
                        const isVoiceNote = isVoiceNoteMessage(msg);
                        const transcript = getMediaTranscript(msg.text);
                        const showPlainText = Boolean(msg.text?.trim()) && (
                          !msg.mediaUrl || (!isCircle && !isVoiceNote && !isLegacyMediaCaption(msg.text || ""))
                        );
                        const bubbleTone = isOwn
                          ? "bg-primary text-primary-foreground rounded-[18px] rounded-br-[4px]"
                          : "bg-secondary text-foreground rounded-[18px] rounded-bl-[4px]";
                        return (
                          <div
                            className={cn(
                              "relative text-[15px] leading-[1.35] tracking-tight",
                              isCircle
                                ? "max-w-fit p-0 bg-transparent text-foreground"
                                : isVoiceNote
                                  ? "max-w-[300px] p-0 bg-transparent text-foreground"
                                  : cn("max-w-[70%] px-3.5 py-2", bubbleTone)
                            )}
                          >
                            {!sameAuthor && !isOwn && !isCircle && !isVoiceNote && (
                              <div className="mb-0.5 text-[11px] font-semibold text-primary/80">
                                {displayName(msg.userId, contactMap)}
                              </div>
                            )}

                            {msg.mediaUrl && (
                              <div className={cn((isCircle || isVoiceNote) ? "mb-0" : "mb-2 mt-1", !msg.text && "mb-0")}>
                                {isCircle ? (
                                  <CircleVideoPlayer src={msg.mediaUrl} own={isOwn} />
                                ) : isVoiceNote ? (
                                  <VoiceNotePlayer src={msg.mediaUrl} own={isOwn} />
                                ) : isVideo(msg.mediaUrl) ? (
                                  <video src={msg.mediaUrl} controls className="max-h-64 rounded-lg object-contain bg-black/5" />
                                ) : isImage(msg.mediaUrl) ? (
                                  <img src={msg.mediaUrl} alt="media object" className="max-h-64 rounded-lg object-contain border border-border/50" />
                                ) : (
                                  <a href={msg.mediaUrl} download className="flex items-center gap-2 p-2 rounded-lg bg-background/50 text-sm font-medium hover:underline">
                                    <File className="h-4 w-4" /> Download File
                                  </a>
                                )}
                              </div>
                            )}

                            {showPlainText && <div className="whitespace-pre-wrap">{msg.text}</div>}
                            {translations[msg.id] && translations[msg.id] !== msg.text && (
                              <div className={cn(
                                "mt-2 rounded-xl border px-2.5 py-2 text-xs leading-relaxed",
                                isOwn ? "border-primary/20 bg-primary/15 text-primary-foreground/90" : "border-border bg-background/80 text-muted-foreground"
                              )}>
                                <div className="mb-1 text-[10px] font-semibold uppercase tracking-wide opacity-70">Translation</div>
                                <div className="whitespace-pre-wrap">{translations[msg.id]}</div>
                              </div>
                            )}
                            {!isOwn && translatingMsgId === msg.id && (
                              <div className="mt-1 text-[11px] text-muted-foreground">Translating…</div>
                            )}

                            {msg.mediaUrl && transcript && (
                              <div className={cn(
                                "mt-2 rounded-xl border px-2.5 py-2 text-xs leading-relaxed",
                                isOwn ? "border-primary/25 bg-primary/10 text-primary-foreground/90" : "border-border bg-secondary/60 text-muted-foreground"
                              )}>
                                {transcript}
                              </div>
                            )}

                            <div className={cn(
                              "flex items-center justify-end gap-1 mt-1 text-[10px] font-medium",
                              isOwn ? "text-primary-foreground/75" : "text-muted-foreground"
                            )}>
                              {new Date(msg.createdAt).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
                              {isOwn && <MessageStatus sent={true} read={msg.read === true} />}
                            </div>
                          </div>
                        );
                      })()}
                    </div>
                  );
                })}
                <TypingIndicator names={Array.from(typingUsers).map((id) => displayName(id, contactMap))} />
              </div>

              {/* Chat Composer - Grounded, no float */}
              <div className="absolute bottom-0 left-0 right-0 bg-background/95 backdrop-blur-xl border-t border-border/50 p-3 pt-2">
                <div className="mx-auto flex flex-col gap-2 max-w-4xl relative">
                  {/* Status/Pending Box */}
                  {(pendingAttachment || voiceRec.pendingCircle || voiceRec.pendingVoice || voiceRec.isRecordingCircle || voiceRec.isRecordingVoice) && (
                    <div className="rounded-2xl border border-border/70 bg-secondary/55 px-3 py-2">
                      <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
                        {voiceRec.isRecordingCircle && (
                          <>
                            <span className="inline-flex items-center gap-1 text-destructive"><Video className="h-3 w-3" /> Recording circle</span>
                            <span>{formatDuration(voiceRec.recordSeconds)}</span>
                          </>
                        )}
                        {voiceRec.isRecordingVoice && (
                          <>
                            <span className="inline-flex items-center gap-1 text-destructive"><Mic className="h-3 w-3" /> Recording voice</span>
                            <span>{formatDuration(voiceRec.recordSeconds)}</span>
                          </>
                        )}
                        {pendingAttachment && <span>Attached: {pendingAttachment.name}</span>}
                        {voiceRec.pendingVoice && <span>Voice note ready</span>}
                        {voiceRec.pendingCircle && <span>Circle video ready</span>}
                        <Button size="sm" variant="link" className="ml-auto h-auto p-0 text-destructive" onClick={() => {
                          setPendingAttachment(null);
                          voiceRec.stopVoiceRecording();
                          voiceRec.stopCircleRecording();
                          voiceRec.setPendingVoice(null);
                          voiceRec.setPendingCircle(null);
                        }}>Cancel</Button>
                      </div>
                      {(voiceRec.isRecordingVoice || voiceRec.isRecordingCircle) && (
                        <div className="mt-2 flex items-center gap-3">
                          {voiceRec.isRecordingCircle && voiceRec.circlePreviewStream && (
                            <CircleRecordingPreview stream={voiceRec.circlePreviewStream} />
                          )}
                          <RecordingWave />
                        </div>
                      )}
                    </div>
                  )}

                  {smartReplies.length > 0 && (
                    <div className="flex gap-2 overflow-x-auto pb-2 scrollbar-none px-2">
                      {smartReplies.map((r, i) => (
                        <Button
                          key={i}
                          variant="secondary"
                          size="sm"
                          className="rounded-full shrink-0 h-8 text-[13px] bg-primary/10 text-primary hover:bg-primary hover:text-primary-foreground border-none"
                          onClick={() => {
                            setDraft(r);
                            setSmartReplies([]);
                          }}
                        >
                          {r}
                        </Button>
                      ))}
                    </div>
                  )}

                  <form onSubmit={handleSend} className="flex items-end gap-2">
                    <Button type="button" size="icon" variant="ghost" className="h-[38px] w-[38px] rounded-full text-muted-foreground shrink-0 mb-0.5" onClick={() => attachmentInputRef.current?.click()}>
                      <Plus className="h-[22px] w-[22px]" />
                    </Button>
                    <input ref={attachmentInputRef} type="file" className="hidden" onChange={(e) => onPickAttachment(e.target.files?.[0])} />

                    <div className="flex-1 bg-secondary rounded-[20px] border border-border/80 flex items-end overflow-hidden focus-within:ring-2 focus-within:ring-primary/20 transition-shadow">
                      <Textarea
                        className="min-h-[38px] max-h-[120px] flex-1 resize-none border-0 bg-transparent py-2.5 pl-4 pr-3 text-[15px] font-medium leading-tight shadow-none focus-visible:ring-0 scrollbar-hide"
                        placeholder="Message..."
                        rows={1}
                        value={draft}
                        onChange={(e) => {
                          handleTyping(e.target.value);
                          autoGrow(e.currentTarget);
                        }}
                        onKeyDown={(e) => {
                          if (e.key === "Enter" && !e.shiftKey) {
                            e.preventDefault();
                            e.currentTarget.form?.requestSubmit();
                          }
                        }}
                      />

                      {/* Secondary inside-input actions */}
                      <div className="flex items-center pb-1 pr-1 shrink-0">
                        {draft.trim() || pendingAttachment || voiceRec.pendingVoice || voiceRec.pendingCircle ? (
                          <Button size="icon" type="submit" className="h-[30px] w-[30px] rounded-full bg-primary text-primary-foreground shrink-0">
                            <Send className="h-4 w-4 ml-0.5" />
                          </Button>
                        ) : (
                          <>
                            <Button
                              type="button"
                              size="icon"
                              variant="ghost"
                              className="h-[30px] w-[30px] rounded-full text-primary hover:bg-primary/10 mr-0.5"
                              onClick={generateSmartReply}
                              disabled={smartRepliesLoading || messages.length === 0}
                            >
                              <Sparkles className={cn("h-[18px] w-[18px]", smartRepliesLoading && "animate-pulse")} />
                            </Button>
                            <Button type="button" size="icon" variant="ghost" className="h-[30px] w-[30px] rounded-full text-muted-foreground mr-0.5" onClick={voiceRec.startCircleRecording} disabled={voiceRec.isRecordingVoice}>
                              <Video className="h-4 w-4" />
                            </Button>
                            <Button type="button" size="icon" variant="ghost" className="h-[30px] w-[30px] rounded-full text-muted-foreground mr-1" onClick={voiceRec.startVoiceRecording} disabled={voiceRec.isRecordingCircle}>
                              <Mic className="h-[18px] w-[18px]" />
                            </Button>
                          </>
                        )}
                      </div>
                    </div>
                  </form>
                  {voiceRec.composerError && <div className="text-xs text-destructive text-center">{voiceRec.composerError}</div>}
                </div>
              </div>
            </div>
          )
        }
      />

      {/* AI Summary Dialog */}
      <Dialog open={aiSummaryOpen} onOpenChange={setAiSummaryOpen}>
        <DialogContent className="sm:max-w-[425px]">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <Sparkles className="h-5 w-5 text-primary" />
              AI Chat Summary
            </DialogTitle>
          </DialogHeader>
          <div className="py-4 space-y-4">
            {aiSummaryLoading ? (
              <div className="flex animate-pulse flex-col gap-3">
                <div className="h-4 w-3/4 rounded bg-muted"></div>
                <div className="h-4 w-1/2 rounded bg-muted"></div>
                <div className="h-4 w-5/6 rounded bg-muted"></div>
              </div>
            ) : aiSummaryData ? (
              <div className="whitespace-pre-wrap text-sm leading-relaxed text-foreground">
                {aiSummaryText}
              </div>
            ) : (
              <div className="text-sm text-muted-foreground">Failed to generate summary.</div>
            )}
            {aiSummarySaveError && <div className="text-sm text-destructive">{aiSummarySaveError}</div>}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setAiSummaryOpen(false)}>Close</Button>
            <Button onClick={saveChatSummaryToArchive} disabled={!aiSummaryText.trim() || aiSummarySaving || aiSummarySaved}>
              {aiSummarySaving ? (
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              ) : aiSummarySaved ? (
                <Check className="mr-2 h-4 w-4" />
              ) : null}
              {aiSummarySaved ? "Saved" : "Save to Archive"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Media & Files Dialog */}
      <Dialog open={mediaDialogOpen} onOpenChange={setMediaDialogOpen}>
        <DialogContent className="sm:max-w-[500px]">
          <DialogHeader>
            <DialogTitle>Media & Files</DialogTitle>
            <DialogDescription>Content shared in this chat.</DialogDescription>
          </DialogHeader>
          <div className="grid grid-cols-3 gap-2 overflow-y-auto max-h-[300px] p-2">
            {messages.filter(m => m.mediaUrl).map((m) => (
              <div key={m.id} className="aspect-square bg-muted rounded-md overflow-hidden border border-border flex items-center justify-center relative group">
                {isImage(m.mediaUrl || "") ? (
                  <img src={m.mediaUrl} alt="media" className="w-full h-full object-cover" />
                ) : isVideo(m.mediaUrl || "") || isVideoCircle(m) ? (
                  <video src={m.mediaUrl} className="w-full h-full object-cover" />
                ) : (
                  <div className="flex flex-col items-center justify-center text-muted-foreground">
                    <File className="h-8 w-8 mb-2" />
                    <span className="text-[10px] text-center px-1 truncate w-full">{m.text}</span>
                  </div>
                )}
                <a href={m.mediaUrl} download target="_blank" rel="noreferrer" className="absolute inset-0 bg-black/50 opacity-0 group-hover:opacity-100 flex items-center justify-center transition-opacity text-white text-xs font-medium">
                  Open
                </a>
              </div>
            ))}
            {messages.filter(m => m.mediaUrl).length === 0 && (
              <div className="col-span-3 text-center text-sm text-muted-foreground py-8">
                No media or files in this chat.
              </div>
            )}
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={createGroupOpen} onOpenChange={setCreateGroupOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Create Group</DialogTitle>
            <DialogDescription>Select participants and create a group chat.</DialogDescription>
          </DialogHeader>
          <form onSubmit={createGroup} className="space-y-4">
            <Input placeholder="Group name" value={groupName} onChange={(e) => setGroupName(e.target.value)} required />
            <div className="max-h-[280px] space-y-2 overflow-y-auto rounded-xl border border-border p-2">
              {contacts.filter((c) => c.user_id !== userId).map((c) => (
                <label key={c.user_id} className="flex cursor-pointer items-center justify-between rounded-lg px-2 py-1.5 hover:bg-secondary/70">
                  <div className="flex items-center gap-2">
                    <Avatar className="h-7 w-7 text-[10px]" src={getAvatarUrl(c.user_id)}>
                      {(c.display_name || c.email || c.user_id).slice(0, 2).toUpperCase()}
                    </Avatar>
                    <div className="text-sm">{c.display_name || c.email}</div>
                  </div>
                  <input type="checkbox" checked={groupMembers.has(c.user_id)} onChange={() => toggleGroupMember(c.user_id)} />
                </label>
              ))}
            </div>
            {createGroupError && <p className="text-sm text-destructive">{createGroupError}</p>}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setCreateGroupOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={isCreatingGroup || !groupName.trim() || groupMembers.size === 0}>
                {isCreatingGroup ? "Creating..." : "Create group"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={groupMembersOpen} onOpenChange={setGroupMembersOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Group Members</DialogTitle>
            <DialogDescription>{memberList.length} members</DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            {canManageMembers && (
              <Button variant="secondary" className="w-full justify-start" onClick={() => { setAddMemberError(null); setAddMemberOpen(true); }}>
                <UserPlus className="mr-2 h-4 w-4" /> Add member
              </Button>
            )}
            <div className="max-h-[320px] space-y-2 overflow-y-auto rounded-xl border border-border p-2">
              {memberList.map((m) => {
                const isSelf = m.userId === userId;
                const label = displayName(m.userId, contactMap);
                const role = String(m.role || "").replace("MEMBER_ROLE_", "").toLowerCase();
                return (
                  <div key={m.userId} className="flex items-center justify-between rounded-lg px-2 py-1.5 hover:bg-secondary/70">
                    <div className="flex items-center gap-2">
                      <Avatar className="h-7 w-7 text-[10px]" src={getAvatarUrl(m.userId)}>
                        {label.slice(0, 2).toUpperCase()}
                      </Avatar>
                      <div>
                        <div className="text-sm">{label}{isSelf ? " (you)" : ""}</div>
                        {role && <div className="text-[11px] text-muted-foreground">{role}</div>}
                      </div>
                    </div>
                    {(isSelf || canManageMembers) && (
                      <Button
                        size="icon"
                        variant="ghost"
                        className="h-8 w-8 text-destructive hover:text-destructive"
                        onClick={() => removeMemberFromGroup(m.userId)}
                      >
                        <Trash2 className="h-4 w-4" />
                      </Button>
                    )}
                  </div>
                );
              })}
            </div>
            {addMemberError && <p className="text-sm text-destructive">{addMemberError}</p>}
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={addMemberOpen} onOpenChange={setAddMemberOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Add Member</DialogTitle>
            <DialogDescription>Select contact to add into this group.</DialogDescription>
          </DialogHeader>
          <div className="max-h-[320px] space-y-2 overflow-y-auto rounded-xl border border-border p-2">
            {contacts
              .filter((c) => c.user_id !== userId && !memberList.some((m) => m.userId === c.user_id))
              .map((c) => (
                <button
                  key={c.user_id}
                  type="button"
                  className={cn(
                    "flex w-full items-center gap-2 rounded-lg px-2 py-2 text-left hover:bg-secondary/70",
                    addMemberId === c.user_id && "bg-primary/10"
                  )}
                  onClick={() => setAddMemberId(c.user_id)}
                >
                  <Avatar className="h-7 w-7 text-[10px]" src={getAvatarUrl(c.user_id)}>
                    {(c.display_name || c.email || c.user_id).slice(0, 2).toUpperCase()}
                  </Avatar>
                  <div className="text-sm">{c.display_name || c.email}</div>
                </button>
              ))}
          </div>
          {addMemberError && <p className="text-sm text-destructive">{addMemberError}</p>}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setAddMemberOpen(false)}>Cancel</Button>
            <Button onClick={addMemberToGroup} disabled={isAddingMember || !addMemberId}>
              {isAddingMember ? "Adding..." : "Add"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </main>
  );
}

// Helpers
function createClientMessageId() { return `cm-${Date.now()}-${Math.random().toString(36).slice(2)}`; }
function displayName(userId: string, contacts: Record<string, { name: string }>) { return contacts[userId]?.name || userId.slice(0, 8); }
function getInitials(value: string) { return value.trim().split(/\s+/).slice(0, 2).map(p => p[0]).join("").toUpperCase() || "C"; }
function autoGrow(el: HTMLTextAreaElement) { el.style.height = "auto"; el.style.height = `${Math.min(el.scrollHeight, 120)}px`; }
function formatDuration(value: number) { return `${String(Math.floor(value / 60)).padStart(2, "0")}:${String(value % 60).padStart(2, "0")}`; }
function isVideoCircle(msg: any) { return msg.kind === "MESSAGE_KIND_VOICE" && String(msg.mediaUrl || "").startsWith("data:video/"); }
function isVoiceNoteMessage(msg: any) { return msg.kind === "MESSAGE_KIND_VOICE" && !isVideoCircle(msg) && isAudio(String(msg.mediaUrl || "")); }
function isLegacyMediaCaption(text: string) {
  const normalized = text.trim().toLowerCase();
  return normalized === "voice message" || normalized === "video message";
}
function getMediaTranscript(text?: string) {
  const normalized = (text || "").trim();
  if (!normalized || isLegacyMediaCaption(normalized) || normalized.toLowerCase().startsWith("attachment:")) return "";
  return normalized;
}
function isImage(url: string) { return /^data:image\//.test(url) || /\.(png|jpe?g|gif|webp|avif)$/i.test(url); }
function isVideo(url: string) { return /^data:video\//.test(url) || /\.(mp4|mov|mkv|webm)$/i.test(url); }
function isAudio(url: string) { return /^data:audio\//.test(url) || /\.(mp3|wav|ogg|m4a|aac|opus)$/i.test(url); }

function CircleRecordingPreview({ stream }: { stream: MediaStream }) {
  const ref = useRef<HTMLVideoElement | null>(null);
  useEffect(() => {
    if (!ref.current) return;
    ref.current.srcObject = stream;
    void ref.current.play().catch(() => undefined);
  }, [stream]);

  return (
    <div className="relative h-14 w-14 overflow-hidden rounded-full border border-primary/30 bg-black">
      <video ref={ref} muted playsInline className="h-full w-full object-cover" />
      <span className="absolute bottom-1 left-1 h-2 w-2 rounded-full bg-red-500 animate-pulse" />
    </div>
  );
}

function RecordingWave() {
  return (
    <div className="flex h-8 flex-1 items-end gap-[3px] rounded-xl bg-background/70 px-3 py-1">
      {Array.from({ length: 20 }).map((_, i) => (
        <span
          key={i}
          className="w-[3px] rounded-full bg-primary/70"
          style={{
            height: `${8 + ((i * 7) % 18)}px`,
            animation: `wavePulse 900ms ${i * 45}ms ease-in-out infinite`,
          }}
        />
      ))}
      <style jsx>{`
        @keyframes wavePulse {
          0%, 100% { transform: scaleY(0.5); opacity: 0.45; }
          50% { transform: scaleY(1); opacity: 1; }
        }
      `}</style>
    </div>
  );
}

function CircleVideoPlayer({ src, own }: { src: string; own: boolean }) {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const [isPlaying, setIsPlaying] = useState(false);
  const [progress, setProgress] = useState(0);

  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    const sync = () => {
      if (!video.duration || Number.isNaN(video.duration)) {
        setProgress(0);
        return;
      }
      setProgress((video.currentTime / video.duration) * 100);
    };
    const onPlay = () => setIsPlaying(true);
    const onPause = () => setIsPlaying(false);
    const onEnded = () => { setIsPlaying(false); setProgress(0); };
    video.addEventListener("timeupdate", sync);
    video.addEventListener("play", onPlay);
    video.addEventListener("pause", onPause);
    video.addEventListener("ended", onEnded);
    return () => {
      video.removeEventListener("timeupdate", sync);
      video.removeEventListener("play", onPlay);
      video.removeEventListener("pause", onPause);
      video.removeEventListener("ended", onEnded);
    };
  }, []);

  const togglePlayback = () => {
    const video = videoRef.current;
    if (!video) return;
    if (video.paused) {
      void video.play();
    } else {
      video.pause();
    }
  };

  return (
    <div className={cn(
      "relative h-44 w-44 overflow-hidden rounded-full border shadow-lg",
      own ? "border-primary/20 bg-black/90" : "border-border bg-black/90"
    )}>
      <video ref={videoRef} src={src} playsInline className="h-full w-full object-cover" />
      <button
        type="button"
        onClick={togglePlayback}
        className="absolute inset-0 flex items-center justify-center bg-black/15 transition hover:bg-black/25"
      >
        <span className="flex h-10 w-10 items-center justify-center rounded-full bg-black/55 text-white backdrop-blur">
          {isPlaying ? <Pause className="h-5 w-5" /> : <Play className="h-5 w-5 translate-x-[1px]" />}
        </span>
      </button>
      <div className="pointer-events-none absolute bottom-3 left-3 right-3 h-1.5 overflow-hidden rounded-full bg-white/35">
        <div className="h-full rounded-full bg-white" style={{ width: `${progress}%` }} />
      </div>
    </div>
  );
}

function VoiceNotePlayer({ src, own }: { src: string; own: boolean }) {
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const rafRef = useRef<number | null>(null);
  const [isPlaying, setIsPlaying] = useState(false);
  const [duration, setDuration] = useState(0);
  const [position, setPosition] = useState(0);
  const [speed, setSpeed] = useState(1);

  useEffect(() => {
    const audio = audioRef.current;
    if (!audio) return;
    const syncByRaf = () => {
      setPosition(audio.currentTime || 0);
      rafRef.current = window.requestAnimationFrame(syncByRaf);
    };
    const onLoaded = () => setDuration(Number.isFinite(audio.duration) ? audio.duration : 0);
    const onTime = () => setPosition(audio.currentTime || 0);
    const onPlay = () => {
      setIsPlaying(true);
      if (rafRef.current) window.cancelAnimationFrame(rafRef.current);
      rafRef.current = window.requestAnimationFrame(syncByRaf);
    };
    const onPause = () => {
      setIsPlaying(false);
      if (rafRef.current) window.cancelAnimationFrame(rafRef.current);
      rafRef.current = null;
    };
    const onEnd = () => {
      setIsPlaying(false);
      setPosition(0);
      if (rafRef.current) window.cancelAnimationFrame(rafRef.current);
      rafRef.current = null;
    };
    audio.addEventListener("loadedmetadata", onLoaded);
    audio.addEventListener("timeupdate", onTime);
    audio.addEventListener("play", onPlay);
    audio.addEventListener("pause", onPause);
    audio.addEventListener("ended", onEnd);
    return () => {
      audio.removeEventListener("loadedmetadata", onLoaded);
      audio.removeEventListener("timeupdate", onTime);
      audio.removeEventListener("play", onPlay);
      audio.removeEventListener("pause", onPause);
      audio.removeEventListener("ended", onEnd);
      if (rafRef.current) window.cancelAnimationFrame(rafRef.current);
    };
  }, []);

  const togglePlayback = () => {
    const audio = audioRef.current;
    if (!audio) return;
    if (audio.paused) {
      void audio.play();
    } else {
      audio.pause();
    }
  };

  const seek = (next: number) => {
    const audio = audioRef.current;
    if (!audio || !duration) return;
    audio.currentTime = next;
    setPosition(next);
  };

  const toggleSpeed = () => {
    const audio = audioRef.current;
    if (!audio) return;
    const next = speed >= 2 ? 1 : Number((speed + 0.25).toFixed(2));
    audio.playbackRate = next;
    setSpeed(next);
  };

  return (
    <div className={cn(
      "w-[280px] rounded-2xl border px-3 py-2 shadow-sm",
      own ? "border-primary/30 bg-primary/5" : "border-border bg-secondary/75"
    )}>
      <audio ref={audioRef} src={src} preload="metadata" />
      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={togglePlayback}
          className={cn(
            "flex h-8 w-8 shrink-0 items-center justify-center rounded-full",
            own ? "bg-primary text-primary-foreground" : "bg-background text-foreground border border-border"
          )}
        >
          {isPlaying ? <Pause className="h-4 w-4" /> : <Play className="h-4 w-4 translate-x-[1px]" />}
        </button>
        <input
          type="range"
          min={0}
          max={Math.max(duration, 0.01)}
          step={0.01}
          value={Math.min(position, duration || 0)}
          onChange={(e) => seek(Number(e.target.value))}
          className="h-1.5 w-full accent-primary"
        />
        <button
          type="button"
          onClick={toggleSpeed}
          className="h-7 min-w-[40px] rounded-full border border-border bg-background px-2 text-[11px] font-semibold text-muted-foreground"
        >
          {speed}x
        </button>
      </div>
      <div className="mt-1 flex justify-between text-[11px] text-muted-foreground">
        <span>{formatDuration(Math.floor(position))}</span>
        <span>{formatDuration(Math.floor(duration || 0))}</span>
      </div>
    </div>
  );
}
