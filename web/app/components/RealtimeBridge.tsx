"use client";

import { useEffect } from "react";
import { usePathname, useRouter } from "next/navigation";
import { realtime } from "../lib/realtime";

export default function RealtimeBridge() {
  const router = useRouter();
  const pathname = usePathname();

  useEffect(() => {
    realtime.connect();
    const unsub = realtime.subscribe((event) => {
      if (event.type === "call.invite") {
        const roomId = event.roomId as string;
        const chatId = event.chatId as string;
        const fromUserId = event.fromUserId as string;
        if (!roomId || !chatId) return;
        if (!pathname?.startsWith(`/chats/${chatId}`)) {
          if (typeof window !== "undefined") {
            window.sessionStorage.setItem("pendingCall", JSON.stringify({ roomId, chatId, fromUserId }));
          }
          router.push(`/chats/${chatId}?incoming=1`);
        }
      }
      if (event.type === "call.canceled" || event.type === "call.ended") {
        if (typeof window === "undefined") return;
        const roomId = event.roomId as string;
        const raw = window.sessionStorage.getItem("pendingCall");
        if (!raw) return;
        try {
          const pending = JSON.parse(raw) as { roomId: string };
          if (pending.roomId === roomId) {
            window.sessionStorage.removeItem("pendingCall");
          }
        } catch {
          return;
        }
      }
    });
    return () => unsub();
  }, [pathname, router]);

  return null;
}
