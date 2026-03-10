"use client";

import Link from "next/link";
import { MoreHorizontal, Sparkles } from "lucide-react";
import { Avatar } from "./ui/avatar";
import { Badge } from "./ui/badge";
import { Button } from "./ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "./ui/dropdown-menu";
import { cn } from "../lib/utils";
import { getAvatarUrl } from "../lib/localProfile";

type Contact = {
  user_id: string;
  display_name: string;
  email: string;
};

type ChatListProps = {
  chats: any[];
  activeChatId?: string;
  userId?: string | null;
  contacts: Contact[];
  presence: Record<string, "online" | "offline">;
  lastMessages: Record<string, { text: string; createdAt: number }>;
  onDeleteChat?: (chatId: string) => void;
};

import { motion } from "framer-motion";

export default function ChatList({
  chats,
  activeChatId,
  userId,
  contacts,
  presence,
  lastMessages,
  onDeleteChat,
}: ChatListProps) {
  return (
    <div className="flex flex-col h-full bg-secondary dark:bg-[#1C1C1E]">
      <div className="h-14 flex items-center px-4 border-b border-border/50 bg-secondary/80 backdrop-blur-md sticky top-0 z-10">
        <h2 className="text-[17px] font-semibold tracking-tight">Messages</h2>
      </div>

      <div className="flex-1 overflow-y-auto overflow-x-hidden p-2 space-y-[2px] scrollbar-hide">
        {/* ── AI Chat Pinned ── */}
        <Link
          href="/chats/ai"
          className={cn(
            "group relative flex items-center gap-3 rounded-[8px] px-3 py-2 outline-none transition-colors",
            activeChatId === "ai"
              ? "bg-primary text-primary-foreground"
              : "hover:bg-black/5 dark:hover:bg-white/10"
          )}
        >
          <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-primary shadow-sm">
            <Sparkles className="h-5 w-5 text-primary-foreground" />
          </div>

          <div className="min-w-0 flex-1 border-b border-border/40 pb-2 pt-1 group-last:border-none">
            <div className="flex items-center justify-between">
              <span className={cn(
                "truncate text-[15px] font-semibold tracking-tight",
                activeChatId === "ai" ? "text-primary-foreground" : "text-foreground"
              )}>
                AI Assistant
              </span>
            </div>
            <div className="flex items-center justify-between mt-0.5">
              <span className={cn(
                "truncate text-[13px]",
                activeChatId === "ai" ? "text-primary-foreground/80" : "text-muted-foreground"
              )}>
                Personal helper
              </span>
            </div>
          </div>
        </Link>

        {chats.map((chat) => {
          const isActive = activeChatId === chat.id;
          const directPeer = getDirectMember(chat.members || [], userId || "");
          const preview = lastMessages[chat.id];
          const unread = chat.unread_count || 0;
          const isOnline = presence[directPeer] === "online";
          const title =
            chat.type === "CHAT_TYPE_DIRECT"
              ? displayName(directPeer, contacts)
              : chat.title || `Chat ${chat.id.slice(0, 6)}`;

          return (
            <Link
              key={chat.id}
              href={`/chats/${chat.id}`}
              className={cn(
                "group relative flex items-center gap-3 rounded-[8px] px-3 outline-none transition-colors",
                isActive
                  ? "bg-primary text-primary-foreground"
                  : "hover:bg-black/5 dark:hover:bg-white/10"
              )}
            >
              <div className="relative py-2 shrink-0">
                <Avatar className="h-10 w-10 text-[11px] font-medium" src={getAvatarUrl(directPeer || "")}>
                  {getInitials(title || chat.id)}
                </Avatar>
                {chat.type === "CHAT_TYPE_DIRECT" && (
                  <span className={cn(
                    "absolute bottom-2 right-0 h-3 w-3 rounded-full border-2 transition-colors",
                    isActive ? "border-primary" : "border-secondary dark:border-[#1C1C1E]",
                    isOnline ? "bg-emerald-500" : "bg-muted-foreground/30"
                  )} />
                )}
              </div>

              <div className={cn(
                "min-w-0 flex-1 py-3",
                !isActive && "border-b border-border/40 group-last:border-none"
              )}>
                <div className="flex items-baseline justify-between gap-2">
                  <span className={cn(
                    "truncate text-[15px] tracking-tight",
                    isActive ? "font-semibold text-primary-foreground" : (unread > 0 ? "font-bold text-foreground" : "font-semibold text-foreground")
                  )}>
                    {title}
                  </span>
                  <span className={cn(
                    "text-[12px]",
                    isActive ? "text-primary-foreground/80" : (unread > 0 ? "font-semibold text-primary" : "text-muted-foreground")
                  )}>
                    {preview ? formatTime(preview.createdAt) : ""}
                  </span>
                </div>

                <div className="mt-[2px] flex items-center justify-between gap-2">
                  <span className={cn(
                    "truncate text-[14px] leading-tight",
                    isActive
                      ? "text-primary-foreground/90"
                      : (unread > 0 ? "font-medium text-foreground" : "text-muted-foreground")
                  )}>
                    {preview?.text || "No messages yet"}
                  </span>

                  {unread > 0 && !isActive && (
                    <Badge className="h-[18px] min-w-[18px] shrink-0 justify-center rounded-full border-none bg-primary px-1 text-[11px] font-bold text-primary-foreground">
                      {unread}
                    </Badge>
                  )}
                  {unread > 0 && isActive && (
                    <span className="h-2 w-2 rounded-full bg-primary-foreground shrink-0" />
                  )}
                </div>
              </div>

              {onDeleteChat && (
                <div className="absolute right-2 opacity-0 transition-opacity group-hover:opacity-100">
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button
                        size="icon"
                        variant="ghost"
                        className={cn(
                          "h-8 w-8 rounded-full",
                          isActive ? "text-primary-foreground hover:bg-white/20 hover:text-white" : "hover:bg-black/10 dark:hover:bg-white/20"
                        )}
                        onClick={(e) => {
                          e.preventDefault();
                          e.stopPropagation();
                        }}
                      >
                        <MoreHorizontal className="h-4 w-4" />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end" className="w-[160px] rounded-xl p-1">
                      <DropdownMenuItem
                        className="rounded-lg text-destructive focus:bg-destructive focus:text-destructive-foreground cursor-pointer"
                        onClick={(e) => {
                          e.preventDefault();
                          e.stopPropagation();
                          onDeleteChat(chat.id);
                        }}
                      >
                        Delete Chat
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              )}
            </Link>
          );
        })}
      </div>
    </div>
  );
}

function getDirectMember(members: any[], userId: string): string {
  for (const member of members) {
    if (member.userId && member.userId !== userId) {
      return member.userId as string;
    }
  }
  return "";
}

function displayName(userId: string, contacts: Contact[]): string {
  if (!userId) return "Unknown";
  const found = contacts.find((c) => c.user_id === userId);
  if (found) return found.display_name || found.email || userId.slice(0, 8);
  return userId.slice(0, 8);
}

function getInitials(value: string): string {
  const trimmed = value.trim();
  if (!trimmed) return "C";
  const parts = trimmed.split(/\s+/);
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return `${parts[0][0] || ""}${parts[1][0] || ""}`.toUpperCase();
}

function formatTime(ts: number): string {
  const date = new Date(ts);
  return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}
