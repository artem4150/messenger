"use client";

import React, { createContext, useContext, useState, useRef, useEffect, useCallback, type ReactNode } from "react";
import { realtime } from "../lib/realtime";
import { useAudioTones } from "../chats/[id]/hooks/useAudioTones";
import { apiRequest, me } from "../lib/auth";
import { Button } from "./ui/button";
import { Phone, PhoneOff, Mic, MicOff, Maximize2, Minimize2, FileText, Check, Loader2 } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription, DialogFooter } from "./ui/dialog";

type IncomingCall = { roomId: string; fromUserId: string; sdp?: string; chatId: string };

type CallContextValue = {
    callRoomId: string | null;
    activeChatId: string | null;
    participants: string[];
    incomingCall: IncomingCall | null;
    callError: string | null;
    muted: boolean;
    isCalling: boolean;
    callMinimized: boolean;
    callConnected: boolean;
    callDuration: number;
    remoteStreams: Record<string, MediaStream>;
    summaryRoomId: string | null;
    summaryNotes: string;
    summaryOpen: boolean;
    setCallMinimized: (min: boolean) => void;
    setSummaryOpen: (op: boolean) => void;
    setIncomingCall: (call: IncomingCall | null) => void;
    startCall: (chatId: string) => void;
    acceptCall: () => void;
    declineCall: () => void;
    leaveCall: () => void;
    toggleMute: () => void;
};

const CallContext = createContext<CallContextValue | null>(null);

export function useCall() {
    const ctx = useContext(CallContext);
    if (!ctx) throw new Error("useCall must be used within CallProvider");
    return ctx;
}

export function CallProvider({ children }: { children: ReactNode }) {
    const [userId, setUserId] = useState<string>("");
    const [activeChatId, setActiveChatId] = useState<string | null>(null);
    const [callRoomId, setCallRoomId] = useState<string | null>(null);
    const [participants, setParticipants] = useState<string[]>([]);
    const [incomingCall, setIncomingCall] = useState<IncomingCall | null>(null);
    const [callError, setCallError] = useState<string | null>(null);
    const [muted, setMuted] = useState(false);
    const [isCalling, setIsCalling] = useState(false);
    const [isInitiator, setIsInitiator] = useState(false);
    const [callMinimized, setCallMinimized] = useState(false);
    const [callStartedAt, setCallStartedAt] = useState<number | null>(null);
    const [callDuration, setCallDuration] = useState(0);
    const [callConnected, setCallConnected] = useState(false);
    const [remoteStreams, setRemoteStreams] = useState<Record<string, MediaStream>>({});

    const [summaryRoomId, setSummaryRoomId] = useState<string | null>(null);
    const [summaryNotes, setSummaryNotes] = useState("");
    const [summaryOpen, setSummaryOpen] = useState(false);
    const [summaryContent, setSummaryContent] = useState<string | null>(null);
    const [isSummarizing, setIsSummarizing] = useState(false);
    const [isSavingSummary, setIsSavingSummary] = useState(false);
    const [saveSuccess, setSaveSuccess] = useState(false);

    const localStreamRef = useRef<MediaStream | null>(null);
    const peersRef = useRef<Map<string, RTCPeerConnection>>(new Map());
    const callRoomRef = useRef<string | null>(null);
    const activeChatIdRef = useRef<string | null>(null);
    const callSpeechRef = useRef<any>(null);
    const callTranscriptRef = useRef("");

    const { startTone, stopTone, playNotification } = useAudioTones();

    useEffect(() => {
        me().then(d => setUserId(d.user_id)).catch(() => { });
    }, []);

    const stopCallSpeechRecognition = useCallback(() => {
        if (!callSpeechRef.current) return;
        try {
            callSpeechRef.current.onend = null;
            callSpeechRef.current.stop();
        } catch { } finally { callSpeechRef.current = null; }
    }, []);

    const cleanupCall = useCallback(() => {
        stopTone();
        peersRef.current.forEach((pc) => pc.close());
        peersRef.current.clear();
        if (localStreamRef.current) {
            localStreamRef.current.getTracks().forEach((track) => track.stop());
            localStreamRef.current = null;
        }
        setRemoteStreams({});
        setCallRoomId(null);
        callRoomRef.current = null;
        setActiveChatId(null);
        activeChatIdRef.current = null;
        setParticipants([]);
        setIsCalling(false);
        setIsInitiator(false);
        setCallConnected(false);
        stopCallSpeechRecognition();
    }, [stopTone, stopCallSpeechRecognition]);

    useEffect(() => {
        if (incomingCall) { startTone("incoming"); return; }
        if (isCalling && !callConnected) { startTone("outgoing"); return; }
        stopTone();
    }, [incomingCall, isCalling, callConnected, startTone, stopTone]);

    useEffect(() => {
        if (callConnected && !callStartedAt) setCallStartedAt(Date.now());
        if (!callRoomId && !isCalling) { setCallStartedAt(null); setCallDuration(0); setCallMinimized(false); }
    }, [callRoomId, isCalling, callConnected, callStartedAt]);

    useEffect(() => {
        if (!callStartedAt) return;
        const timer = window.setInterval(() => setCallDuration(Math.floor((Date.now() - callStartedAt) / 1000)), 1000);
        return () => window.clearInterval(timer);
    }, [callStartedAt]);

    useEffect(() => {
        const peerCount = participants.filter((id) => id && id !== userId).length;
        setCallConnected(peerCount > 0);
    }, [participants, userId]);

    useEffect(() => { return () => cleanupCall(); }, [cleanupCall]);

    const ensureLocalStream = async () => {
        if (localStreamRef.current) return localStreamRef.current;
        try {
            const stream = await navigator.mediaDevices.getUserMedia({ audio: true, video: false });
            localStreamRef.current = stream;
            return stream;
        } catch (err) {
            setCallError("Microphone permission denied");
            throw err;
        }
    };

    const createPeerConnection = async (peerId: string) => {
        if (peersRef.current.has(peerId)) return peersRef.current.get(peerId)!;
        const pc = new RTCPeerConnection({ iceServers: [{ urls: "stun:stun.l.google.com:19302" }] });
        const stream = await ensureLocalStream();
        stream.getTracks().forEach((track) => pc.addTrack(track, stream));

        pc.onicecandidate = (event) => {
            const roomId = callRoomRef.current;
            if (event.candidate && roomId) {
                realtime.send({ type: "call.ice", roomId, toUserId: peerId, candidate: JSON.stringify(event.candidate) });
            }
        };

        pc.ontrack = (event) => {
            const [stream] = event.streams;
            if (stream) {
                setCallConnected(true);
                setRemoteStreams((prev) => ({ ...prev, [peerId]: stream }));
            }
        };

        peersRef.current.set(peerId, pc);
        return pc;
    };

    const connectToParticipants = async (list: string[], roomId: string) => {
        if (!userId) return;
        for (const peerId of list) {
            if (peerId === userId) continue;
            if (peersRef.current.has(peerId)) continue;
            if (!isInitiator) continue;
            const pc = await createPeerConnection(peerId);
            const offer = await pc.createOffer();
            await pc.setLocalDescription(offer);
            realtime.send({ type: "call.offer", roomId, toUserId: peerId, sdp: offer.sdp });
        }
    };

    const handleOffer = async (fromUserId: string, roomId: string, sdp: string) => {
        try {
            setCallRoomId(roomId); callRoomRef.current = roomId;
            const pc = await createPeerConnection(fromUserId);
            await pc.setRemoteDescription({ type: "offer", sdp });
            const answer = await pc.createAnswer();
            await pc.setLocalDescription(answer);
            realtime.send({ type: "call.answer", roomId, toUserId: fromUserId, sdp: answer.sdp });
            setCallConnected(true);
        } catch (err) { setCallError("Failed to handle offer"); }
    };

    const handleAnswer = async (fromUserId: string, sdp: string) => {
        const pc = peersRef.current.get(fromUserId);
        if (!pc) return;
        await pc.setRemoteDescription({ type: "answer", sdp });
    };

    const handleIce = async (fromUserId: string, candidate: string) => {
        const pc = peersRef.current.get(fromUserId);
        if (!pc) return;
        try { await pc.addIceCandidate(JSON.parse(candidate)); } catch { }
    };

    const startCallSpeechRecognition = () => {
        stopCallSpeechRecognition();
        const Ctor = (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition;
        if (!Ctor) return;

        const speech: any = new Ctor();
        speech.lang = "ru-RU"; speech.interimResults = true; speech.continuous = true;
        callTranscriptRef.current = "";

        let localFinal = "";
        speech.onresult = (event: any) => {
            let interim = "";
            for (let i = event.resultIndex; i < event.results.length; i += 1) {
                const chunk = event.results[i][0]?.transcript || "";
                if (event.results[i].isFinal) localFinal = `${localFinal} ${chunk}`.trim();
                else interim = `${interim} ${chunk}`.trim();
            }
            callTranscriptRef.current = `${localFinal} ${interim}`.trim();
        };

        speech.onerror = () => undefined;
        speech.onend = () => { if (callRoomRef.current) try { speech.start(); } catch { } };
        try { speech.start(); callSpeechRef.current = speech; } catch { }
    };

    const startCall = (chatIdToCall: string) => {
        setCallError(null); setIsCalling(true); setIsInitiator(true);
        setActiveChatId(chatIdToCall); activeChatIdRef.current = chatIdToCall;
        ensureLocalStream().catch(() => undefined);
        realtime.send({ type: "call.create", chatId: chatIdToCall });
        startCallSpeechRecognition();
    };

    const acceptCall = async () => {
        if (!incomingCall) return;
        setCallError(null); setIsCalling(true); setIsInitiator(false);
        setActiveChatId(incomingCall.chatId); activeChatIdRef.current = incomingCall.chatId;
        await ensureLocalStream().catch(() => undefined);
        realtime.send({ type: "call.join", roomId: incomingCall.roomId });

        setCallRoomId(incomingCall.roomId); callRoomRef.current = incomingCall.roomId;
        startCallSpeechRecognition();

        if (incomingCall.sdp) await handleOffer(incomingCall.fromUserId, incomingCall.roomId, incomingCall.sdp);
        setIncomingCall(null);
    };

    const declineCall = () => {
        if (incomingCall) realtime.send({ type: "call.cancel", roomId: incomingCall.roomId, chatId: incomingCall.chatId });
        setIncomingCall(null);
    };

    const leaveCall = () => {
        if (callRoomId) {
            if (!callConnected) realtime.send({ type: "call.cancel", roomId: callRoomId, chatId: activeChatIdRef.current || "" });
            realtime.send({ type: "call.leave", roomId: callRoomId });

            const fullTranscript = callTranscriptRef.current.trim();
            setSummaryNotes(fullTranscript);
            setSummaryRoomId(callRoomId);
            setSummaryContent(null);
            setSaveSuccess(false);
            setSummaryOpen(true);
        }
        cleanupCall();
    };

    const handleGenerateSummary = async () => {
        setIsSummarizing(true);
        setSummaryContent(null);
        try {
            const notes = summaryNotes || callTranscriptRef.current.trim();
            if (!notes) {
                setSummaryContent("Недостаточно данных для конспекта. Добавьте речь в транскрипт и повторите.");
                return;
            }

            const resp = await apiRequest("/api/ai/call-summary", {
                method: "POST",
                body: JSON.stringify({ notes, language: "auto" }),
            });
            if (!resp.ok) throw new Error("Failed to generate summary");

            const data = await resp.json();
            const summaryText = Array.isArray(data.summary) ? data.summary.join("\n") : String(data.summary || "");
            const finalSummary = summaryText.trim() || "Не удалось сгенерировать конспект.";
            setSummaryContent(finalSummary);

            if (summaryRoomId) {
                await apiRequest("/api/call/summary", {
                    method: "POST",
                    body: JSON.stringify({
                        roomId: summaryRoomId,
                        summary: [finalSummary],
                        todos: [],
                    }),
                }).catch(() => undefined);
            }
        } catch (err) {
            console.error("Summary failed:", err);
            setSummaryContent("Не удалось сгенерировать конспект.");
        } finally {
            setIsSummarizing(false);
        }
    };

    const handleSaveToProfile = async () => {
        if (!summaryContent) return;
        setIsSavingSummary(true);
        try {
            const resp = await apiRequest("/api/profile/summaries", {
                method: "POST",
                body: JSON.stringify({
                    kind: "call",
                    title: `Call summary ${new Date().toLocaleString()}`,
                    content: summaryContent
                }),
            });
            if (!resp.ok) throw new Error("Failed to save summary");
            setSaveSuccess(true);
            setTimeout(() => setSummaryOpen(false), 2000);
        } catch (err) {
            console.error("Save summary failed:", err);
        } finally {
            setIsSavingSummary(false);
        }
    };

    useEffect(() => {
        if (!summaryOpen || !summaryRoomId || summaryContent) return;
        apiRequest(`/api/call/summary?roomId=${encodeURIComponent(summaryRoomId)}`)
            .then((resp) => {
                if (!resp.ok) return null;
                return resp.json();
            })
            .then((data) => {
                if (!data) return;
                const text = Array.isArray(data.summary) ? data.summary.join("\n") : "";
                if (text.trim()) setSummaryContent(text.trim());
            })
            .catch(() => undefined);
    }, [summaryOpen, summaryRoomId, summaryContent]);

    const toggleMute = () => {
        const stream = localStreamRef.current;
        if (!stream) return;
        stream.getAudioTracks().forEach((track) => track.enabled = muted);
        setMuted((prev) => !prev);
    };

    useEffect(() => {
        if (!userId) return;
        const unsub = realtime.subscribe((event) => {
            if (event.type === "call.participants") {
                const roomId = event.roomId as string;
                const list = (event.participants as string[]) || [];
                if (list.includes(userId)) {
                    setParticipants(list);
                    // If call was connected (i.e someone else was in it) and now it's just us, end the call
                    if (callConnected && list.length <= 1) {
                        const notes = callTranscriptRef.current.trim();
                        setSummaryRoomId(roomId);
                        setSummaryNotes(notes);
                        setSummaryContent(null);
                        setSaveSuccess(false);
                        setSummaryOpen(true);
                        setCallError("Call ended"); playNotification(); realtime.send({ type: "call.leave", roomId }); cleanupCall();
                    } else {
                        setCallRoomId(roomId); callRoomRef.current = roomId;
                        if (isCalling && isInitiator) connectToParticipants(list, roomId);
                    }
                }
            }
            if (event.type === "call.created") {
                const roomId = event.roomId as string;
                if (roomId && !callRoomRef.current) { setCallRoomId(roomId); callRoomRef.current = roomId; }
            }
            if (event.type === "call.offer") {
                const roomId = event.roomId as string; const fromUserId = event.fromUserId as string; const sdp = event.sdp as string;
                if (!callRoomId && !isCalling) { setIncomingCall({ roomId, fromUserId, sdp, chatId: event.chatId as string || "" }); return; }
                handleOffer(fromUserId, roomId, sdp);
            }
            if (event.type === "call.invite") {
                const roomId = event.roomId as string; const fromUserId = event.fromUserId as string;
                if (!callRoomId && !isCalling) setIncomingCall({ roomId, fromUserId, chatId: event.chatId as string || "" });
            }
            if (event.type === "call.canceled") {
                const roomId = event.roomId as string;
                setIncomingCall((prev) => { if (prev && prev.roomId === roomId) { setCallError("Call canceled"); playNotification(); return null; } return prev; });
                if (roomId && (roomId === callRoomRef.current || roomId === callRoomId)) {
                    setCallError("Call canceled"); playNotification(); realtime.send({ type: "call.leave", roomId }); cleanupCall();
                }
            }
            if (event.type === "call.ended") {
                const roomId = event.roomId as string;
                if (incomingCall && incomingCall.roomId === roomId) { setIncomingCall(null); setCallError("Call ended"); playNotification(); return; }
                if (roomId && (roomId === callRoomRef.current || roomId === callRoomId)) {
                    const notes = callTranscriptRef.current.trim();
                    setSummaryRoomId(roomId);
                    setSummaryNotes(notes);
                    setSummaryContent(null);
                    setSaveSuccess(false);
                    setSummaryOpen(true);
                    setCallError("Call ended"); playNotification(); realtime.send({ type: "call.leave", roomId }); cleanupCall();
                }
            }
            if (event.type === "call.answer") { handleAnswer(event.fromUserId as string, event.sdp as string); setCallConnected(true); }
            if (event.type === "call.ice") handleIce(event.fromUserId as string, event.candidate as string);
        });
        return () => unsub();
    }, [userId, callRoomId, isCalling, isInitiator, incomingCall, callConnected, playNotification, cleanupCall]);

    const value: CallContextValue = {
        callRoomId, activeChatId, participants, incomingCall, callError, muted, isCalling, callMinimized, callConnected, callDuration, remoteStreams,
        summaryRoomId, summaryNotes, summaryOpen, setCallMinimized, setSummaryOpen, setIncomingCall, startCall, acceptCall, declineCall, leaveCall, toggleMute
    };

    const formatDuration = (s: number) => `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`;

    return (
        <CallContext.Provider value={value}>
            {children}

            {/* RENDER REMOTE AUDIOS HIDDEN */}
            {Object.entries(remoteStreams).map(([peerId, stream]) => (
                <audio key={peerId} autoPlay playsInline ref={(el) => { if (el) el.srcObject = stream }} className="hidden" />
            ))}

            {/* INCOMING CALL OVERLAY */}
            {incomingCall && !isCalling && (
                <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60 backdrop-blur-md animate-in fade-in duration-200">
                    <div className="bg-background border border-border rounded-xl shadow-2xl p-6 w-80 text-center animate-in zoom-in-95 duration-200">
                        <div className="w-16 h-16 bg-primary/20 text-primary rounded-full flex items-center justify-center mx-auto mb-4 animate-bounce">
                            <Phone className="w-8 h-8" />
                        </div>
                        <h3 className="text-xl font-bold mb-1">Incoming Call</h3>
                        <p className="text-muted-foreground text-sm mb-6">User {incomingCall.fromUserId.slice(0, 8)} is calling...</p>
                        <div className="flex gap-4 justify-center">
                            <Button size="lg" variant="destructive" className="rounded-full w-14 h-14 p-0 shadow-lg" onClick={declineCall}>
                                <PhoneOff className="w-6 h-6" />
                            </Button>
                            <Button size="lg" className="bg-emerald-500 hover:bg-emerald-600 rounded-full w-14 h-14 p-0 shadow-lg" onClick={acceptCall}>
                                <Phone className="w-6 h-6" />
                            </Button>
                        </div>
                    </div>
                </div>
            )}

            {/* ACTIVE CALL BAR (Global) */}
            {(isCalling || callRoomId) && !incomingCall && (
                <div className={`fixed right-4 z-[90] transition-all duration-300 ${callMinimized ? 'bottom-4' : 'top-4'}`}>
                    <div className="bg-background/90 backdrop-blur-xl border border-primary/30 rounded-2xl shadow-2xl overflow-hidden shadow-primary/10 w-64">
                        <div className="p-4 flex flex-col items-center">
                            {!callMinimized && (
                                <div className="w-full flex justify-between items-start mb-2">
                                    <span className="text-xs font-semibold text-primary uppercase tracking-wider">{callConnected ? 'In Call' : 'Calling...'}</span>
                                    <button onClick={() => setCallMinimized(true)} className="text-muted-foreground hover:text-foreground p-1">
                                        <Minimize2 className="w-4 h-4" />
                                    </button>
                                </div>
                            )}
                            {callMinimized ? (
                                <div className="flex items-center gap-3 w-full justify-between">
                                    <div className="flex items-center gap-2">
                                        <div className="w-8 h-8 bg-primary/20 text-primary rounded-full flex items-center justify-center">
                                            <Phone className="w-4 h-4" />
                                        </div>
                                        <div className="flex flex-col">
                                            <span className={`text-xs font-bold ${callConnected ? 'text-primary' : 'text-muted-foreground animate-pulse'}`}>
                                                {callConnected ? formatDuration(callDuration) : 'Calling...'}
                                            </span>
                                        </div>
                                    </div>
                                    <div className="flex items-center gap-1">
                                        <Button variant="ghost" size="icon" className="rounded-full w-8 h-8" onClick={() => setCallMinimized(false)}>
                                            <Maximize2 className="w-4 h-4" />
                                        </Button>
                                        <Button variant="destructive" size="icon" className="rounded-full w-8 h-8" onClick={leaveCall}>
                                            <PhoneOff className="w-4 h-4" />
                                        </Button>
                                    </div>
                                </div>
                            ) : (
                                <>
                                    <div className="w-16 h-16 bg-primary/20 text-primary rounded-full flex items-center justify-center mb-2">
                                        <Phone className="w-8 h-8" />
                                    </div>
                                    <h3 className="font-bold mb-1">Audio Call</h3>
                                    <p className={`text-sm font-medium ${callConnected ? 'text-primary' : 'text-muted-foreground animate-pulse'}`}>
                                        {callConnected ? formatDuration(callDuration) : 'Connecting...'}
                                    </p>

                                    <div className="flex gap-4 mt-4 w-full justify-center">
                                        <Button variant={muted ? "destructive" : "secondary"} size="icon" className="rounded-full w-10 h-10" onClick={toggleMute}>
                                            {muted ? <MicOff className="w-5 h-5" /> : <Mic className="w-5 h-5" />}
                                        </Button>
                                        <Button
                                            variant="secondary"
                                            size="icon"
                                            className="rounded-full w-10 h-10"
                                            disabled={!callConnected}
                                            onClick={() => {
                                                const notes = callTranscriptRef.current.trim();
                                                setSummaryNotes(notes);
                                                setSummaryRoomId(callRoomRef.current);
                                                setSummaryContent(null);
                                                setSaveSuccess(false);
                                                setSummaryOpen(true);
                                            }}
                                        >
                                            <FileText className="w-5 h-5 text-primary" />
                                        </Button>
                                        <Button variant="destructive" size="icon" className="rounded-full w-10 h-10" onClick={leaveCall}>
                                            <PhoneOff className="w-5 h-5" />
                                        </Button>
                                    </div>
                                </>
                            )}
                        </div>
                    </div>
                </div>
            )}

            {/* SUMMARY DIALOG */}
            <Dialog open={summaryOpen} onOpenChange={setSummaryOpen}>
                <DialogContent className="sm:max-w-[500px] border-primary/20 backdrop-blur-xl bg-background/95">
                    <DialogHeader>
                        <DialogTitle className="flex items-center gap-2">
                            <FileText className="w-5 h-5 text-primary" />
                            AI-конспект звонка
                        </DialogTitle>
                        <DialogDescription>
                            Создайте краткое содержание вашего разговора с помощью AI
                        </DialogDescription>
                    </DialogHeader>

                    <div className="py-4 max-h-[400px] overflow-y-auto">
                        {!summaryContent ? (
                            <div className="flex flex-col items-center justify-center py-10 text-center gap-4">
                                <div className="p-4 bg-primary/10 rounded-full">
                                    <FileText className="w-10 h-10 text-primary opacity-50" />
                                </div>
                                <div className="space-y-1">
                                    <p className="text-sm font-medium">Транскрипт готов</p>
                                    <p className="text-xs text-muted-foreground">Нажмите кнопку ниже, чтобы создать конспект</p>
                                </div>
                                <Button
                                    onClick={handleGenerateSummary}
                                    disabled={isSummarizing}
                                    className="mt-2"
                                >
                                    {isSummarizing && <Loader2 className="w-4 h-4 mr-2 animate-spin" />}
                                    Сгенерировать конспект
                                </Button>
                            </div>
                        ) : (
                            <div className="prose prose-sm dark:prose-invert max-w-none">
                                <div className="p-4 bg-muted/30 rounded-lg border border-border/50 whitespace-pre-wrap text-sm leading-relaxed">
                                    {summaryContent}
                                </div>
                            </div>
                        )}
                    </div>

                    <DialogFooter className="flex sm:justify-between items-center sm:gap-0 gap-4 mt-4">
                        <Button variant="outline" onClick={() => setSummaryOpen(false)}>
                            Закрыть
                        </Button>
                        {summaryContent && (
                            <Button
                                onClick={handleSaveToProfile}
                                disabled={isSavingSummary || saveSuccess}
                                className={saveSuccess ? "bg-emerald-500 hover:bg-emerald-600" : ""}
                            >
                                {isSavingSummary ? (
                                    <Loader2 className="w-4 h-4 mr-2 animate-spin" />
                                ) : saveSuccess ? (
                                    <Check className="w-4 h-4 mr-2" />
                                ) : (
                                    <FileText className="w-4 h-4 mr-2" />
                                )}
                                {saveSuccess ? "Сохранено" : "Сохранить в архив"}
                            </Button>
                        )}
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </CallContext.Provider>
    );
}

