import { useState, useRef, useEffect, useCallback } from "react";
import { realtime } from "../../../lib/realtime";

export function useAudioTones() {
    const audioCtxRef = useRef<AudioContext | null>(null);
    const toneTimerRef = useRef<number | null>(null);
    const toneModeRef = useRef<"incoming" | "outgoing" | null>(null);

    const playBeep = (ctx: AudioContext, frequency: number, duration = 0.4) => {
        const osc = ctx.createOscillator();
        const gain = ctx.createGain();
        gain.gain.value = 0.12;
        osc.frequency.value = frequency;
        osc.type = "sine";
        osc.connect(gain);
        gain.connect(ctx.destination);
        osc.start();
        osc.stop(ctx.currentTime + duration);
    };

    const startTone = useCallback((mode: "incoming" | "outgoing") => {
        if (toneModeRef.current === mode) return;
        stopTone();
        toneModeRef.current = mode;
        const ctx = audioCtxRef.current ?? new AudioContext();
        audioCtxRef.current = ctx;
        ctx.resume().catch(() => undefined);
        const frequency = mode === "incoming" ? 520 : 440;
        playBeep(ctx, frequency);
        toneTimerRef.current = window.setInterval(() => {
            playBeep(ctx, frequency);
        }, 900);
    }, []);

    const stopTone = useCallback(() => {
        if (toneTimerRef.current) {
            window.clearInterval(toneTimerRef.current);
            toneTimerRef.current = null;
        }
        toneModeRef.current = null;
    }, []);

    const playNotification = useCallback((frequency = 320) => {
        const ctx = audioCtxRef.current ?? new AudioContext();
        audioCtxRef.current = ctx;
        ctx.resume().catch(() => undefined);
        playBeep(ctx, frequency, 0.2);
    }, []);

    // Cleanup on unmount
    useEffect(() => {
        return () => {
            if (toneTimerRef.current) {
                window.clearInterval(toneTimerRef.current);
            }
            if (audioCtxRef.current?.state !== "closed") {
                audioCtxRef.current?.close().catch(() => undefined);
            }
        };
    }, []);

    return { startTone, stopTone, playNotification };
}
