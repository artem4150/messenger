"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { useEffect, useRef, useState } from "react";
import { LogOut, MessageCircle, Phone, Users, Settings, FileText } from "lucide-react";
import { cn } from "../lib/utils";
import { Avatar } from "./ui/avatar";
import { getAvatarUrl, setAvatarUrl } from "../lib/localProfile";
import { ThemeToggle } from "./ThemeToggle";

type LeftRailProps = {
  active: "chats" | "contacts" | "calls" | "profile" | "ai" | "summaries";
  onLogout: () => void;
  userId?: string;
};

type RailItemProps = {
  href?: string;
  active?: boolean;
  label: string;
  icon: ReactNode;
  onClick?: () => void;
};

function RailItem({ href, active, label, icon, onClick }: RailItemProps) {
  const className = cn(
    "relative flex h-11 w-11 flex-col items-center justify-center rounded-[10px] transition-colors",
    active
      ? "bg-primary/10 text-primary"
      : "text-muted-foreground hover:bg-black/5 hover:text-foreground dark:hover:bg-white/10"
  );

  const inner = (
    <button
      className={className}
      onClick={onClick}
      title={label}
    >
      {icon}
    </button>
  );

  return (
    <div className="flex flex-col items-center">
      {href ? <Link href={href}>{inner}</Link> : inner}
    </div>
  );
}

export default function LeftRail({ active, onLogout, userId }: LeftRailProps) {
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [avatarUrl, setAvatar] = useState("");

  useEffect(() => {
    if (!userId) return;
    setAvatar(getAvatarUrl(userId));
  }, [userId]);

  const uploadAvatar = async (file?: File) => {
    if (!file || !userId) return;
    const reader = new FileReader();
    reader.onload = () => {
      const value = String(reader.result || "");
      setAvatarUrl(userId, value);
      setAvatar(value);
    };
    reader.readAsDataURL(file);
  };

  return (
    <>
      {/* Brand Icon or Avatar */}
      <button
        type="button"
        className="mb-6 outline-none transition-transform active:scale-95"
        onClick={() => fileRef.current?.click()}
        title="Change profile picture"
      >
        <Avatar className="h-10 w-10 text-[11px] font-medium" src={avatarUrl}>
          {(userId || "ME").slice(0, 2).toUpperCase()}
        </Avatar>
      </button>

      <input
        ref={fileRef}
        type="file"
        accept="image/*"
        className="hidden"
        onChange={(e) => uploadAvatar(e.target.files?.[0])}
      />

      {/* Main Navigation */}
      <nav className="flex flex-col gap-2">
        <RailItem href="/chats" active={active === "chats"} label="Chats" icon={<MessageCircle className="h-6 w-6" strokeWidth={active ? 2.5 : 2} />} />
        <RailItem href="/calls" active={active === "calls"} label="Calls" icon={<Phone className="h-6 w-6" strokeWidth={active ? 2.5 : 2} />} />
        <RailItem href="/contacts" active={active === "contacts"} label="People" icon={<Users className="h-6 w-6" strokeWidth={active ? 2.5 : 2} />} />
        <RailItem href="/summaries" active={active === "summaries"} label="Summaries" icon={<FileText className="h-6 w-6" strokeWidth={active ? 2.5 : 2} />} />
      </nav>

      {/* Bottom Actions */}
      <div className="mt-auto flex flex-col items-center gap-2">
        <RailItem href="/profile" active={active === "profile"} label="Profile" icon={<Settings className="h-6 w-6" strokeWidth={active ? 2.5 : 2} />} />
        <ThemeToggle />
        <div className="my-1 h-[1px] w-8 bg-border hover:bg-border" /> {/* Separator */}
        <RailItem label="Logout" icon={<LogOut className="h-5 w-5 ml-1" />} onClick={onLogout} />
      </div>
    </>
  );
}
