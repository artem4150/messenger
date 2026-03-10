import { useState, useEffect } from "react";
import { fetchPresence, type PresenceEntry } from "../../../lib/presence";
import { realtime } from "../../../lib/realtime";

export function useDirectPresence(directPeerId: string) {
    const [peerStatus, setPeerStatus] = useState<"online" | "offline">("offline");
    const [peerLastSeen, setPeerLastSeen] = useState<number | undefined>(undefined);

    useEffect(() => {
        if (!directPeerId || directPeerId === "ai") return;
        let mounted = true;

        const load = async () => {
            const data = await fetchPresence([directPeerId]);
            if (mounted) {
                const entry = data[directPeerId];
                setPeerStatus(entry?.status || "offline");
                setPeerLastSeen(entry?.lastSeen);
            }
        };

        load();
        const timer = window.setInterval(load, 15000);

        const unsub = realtime.subscribe((event) => {
            if (event.type === "presence.update" && event.userId === directPeerId) {
                setPeerStatus(event.status as "online" | "offline");
            }
        });

        return () => {
            mounted = false;
            window.clearInterval(timer);
            unsub();
        };
    }, [directPeerId]);

    return { peerStatus, peerLastSeen };
}
