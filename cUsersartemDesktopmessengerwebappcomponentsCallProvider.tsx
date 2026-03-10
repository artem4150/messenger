"use client";

import React, { createContext, useContext, useState, useRef, useEffect, useCallback, type ReactNode } from "react";
import { realtime } from "../lib/realtime";
import { useAudioTones } from "../chats/[id]/hooks/useAudioTones";
import { me } from "../lib/auth";
import { Button } from "./ui/button";
import { Phone, PhoneOff, Mic, MicOff, Maximize2, Minimize2 } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from "./ui/dialog";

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

  const localStreamRef = useRef<MediaStream | null>(null);
  const peersRef = useRef<Map<string, RTCPeerConnection>>(new Map());
  const callRoomRef = useRef<string | null>(null);
  const activeChatIdRef = useRef<string | null>(null);
  const callSpeechRef = useRef<any>(null);
  const callTranscriptRef = useRef("");

  const { startTone, stopTone, playNotification } = useAudioTones();

  useEffect(() => {
    me().then(d => setUserId(d.user_id)).catch(() => {});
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
    try { await pc.addIceCandidate(JSON.parse(candidate)); } catch {}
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
            if (event.results[i].isFinal) localFinal = \`\${localFinal} \${chunk}\`.trim();
            else interim = \`\${interim} \${chunk}\`.trim();
        }
        callTranscriptRef.current = \`\${localFinal} \${interim}\`.trim();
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
        setSummaryRoomId(callRoomId);
        const fullTranscript = callTranscriptRef.current.trim();
        if (fullTranscript) setSummaryNotes(fullTranscript);
        setSummaryOpen(true);
    }
    cleanupCall();
  };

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
                setCallRoomId(roomId); callRoomRef.current = roomId; setParticipants(list);
                if (isCalling && isInitiator) connectToParticipants(list, roomId);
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
                setCallError("Call ended"); playNotification(); realtime.send({ type: "call.leave", roomId }); cleanupCall();
            }
        }
        if (event.type === "call.answer") { handleAnswer(event.fromUserId as string, event.sdp as string); setCallConnected(true); }
        if (event.type === "call.ice") handleIce(event.fromUserId as string, event.candidate as string);
    });
    return () => unsub();
  }, [userId, callRoomId, isCalling, isInitiator, incomingCall, playNotification, cleanupCall]);

  const value: CallContextValue = {
    callRoomId, activeChatId, participants, incomingCall, callError, muted, isCalling, callMinimized, callConnected, callDuration, remoteStreams,
    summaryRoomId, summaryNotes, summaryOpen, setCallMinimized, setSummaryOpen, setIncomingCall, startCall, acceptCall, declineCall, leaveCall, toggleMute
  };

  const formatDuration = (s: number) => \`\${String(Math.floor(s / 60)).padStart(2, "0")}:\${String(s % 60).padStart(2, "0")}\`;

  return (
    <CallContext.Provider value={value}>
      {children}

      {/* RENDER REMOTE AUDIOS HIDDEN */}
      {Object.entries(remoteStreams).map(([peerId, stream]) => (
        <audio key={peerId} autoPlay playsInline ref={(el) => { if (el) el.srcObject = stream }} className="hidden" />
      ))}

      {/* INCOMING CALL OVERLAY */}
      {incomingCall && !isCalling && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm animate-in fade-in duration-200">
           <div className="bg-background border border-border rounded-xl shadow-2xl p-6 w-80 text-center animate-in zoom-in-95 duration-200">
             <div className="w-16 h-16 bg-primary/20 text-primary rounded-full flex items-center justify-center mx-auto mb-4 animate-bounce">
                <Phone className="w-8 h-8" />
             </div>
             <h3 className="text-xl font-bold mb-1">Incoming Call</h3>
             <p className="text-muted-foreground text-sm mb-6">User {incomingCall.fromUserId.slice(0,8)} is calling...</p>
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
        <div className={\`fixed right-4 z-50 transition-all duration-300 \${callMinimized ? 'bottom-4' : 'top-4 w-72'}\`}>
           <div className="bg-background/90 backdrop-blur-xl border border-primary/30 rounded-2xl shadow-2xl overflow-hidden shadow-primary/10">
              <div className="p-4 flex flex-col items-center">
                 {!callMinimized && (
                   <div className="w-full flex justify-between items-start mb-2">
                     <span className="text-xs font-semibold text-primary uppercase tracking-wider">{callConnected ? 'In Call' : 'Calling...'}</span>
                     <button onClick={() => setCallMinimized(true)} className="text-muted-foreground hover:text-foreground">
                        <Minimize2 className="w-4 h-4" />
                     </button>
                   </div>
                 )}
                 <div className="w-16 h-16 bg-primary/20 text-primary rounded-full flex items-center justify-center mb-2">
                   <Phone className="w-8 h-8" />
                 </div>
                 {!callMinimized && <h3 className="font-bold mb-1">Audio Call</h3>}
                 <p className={\`text-sm font-medium \${callConnected ? 'text-primary' : 'text-muted-foreground animate-pulse'}\`}>
                    {callConnected ? formatDuration(callDuration) : 'Connecting...'}
                 </p>
                 
                 <div className="flex gap-4 mt-4 w-full justify-center">
                    <Button variant={muted ? "destructive" : "secondary"} size="icon" className="rounded-full w-10 h-10" onClick={toggleMute}>
                       {muted ? <MicOff className="w-5 h-5"/> : <Mic className="w-5 h-5"/>}
                    </Button>
                    <Button variant="destructive" size="icon" className="rounded-full w-10 h-10" onClick={leaveCall}>
                       <PhoneOff className="w-5 h-5"/>
                    </Button>
                    {callMinimized && (
                      <Button variant="ghost" size="icon" className="rounded-full w-10 h-10" onClick={() => setCallMinimized(false)}>
                         <Maximize2 className="w-5 h-5"/>
                      </Button>
                    )}
                 </div>
              </div>
           </div>
        </div>
      )}
    </CallContext.Provider>
  );
}
