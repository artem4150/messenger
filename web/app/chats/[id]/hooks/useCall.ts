import { useState, useRef, useEffect, useCallback } from "react";
import { realtime } from "../../../lib/realtime";
import { useAudioTones } from "./useAudioTones";

export function useCall(chatId: string, userId: string) {
    const [callRoomId, setCallRoomId] = useState<string | null>(null);
    const [participants, setParticipants] = useState<string[]>([]);
    const [incomingCall, setIncomingCall] = useState<{ roomId: string; fromUserId: string; sdp?: string } | null>(null);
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
    const callSpeechRef = useRef<any>(null);
    const callTranscriptRef = useRef("");

    const { startTone, stopTone, playNotification } = useAudioTones();

    const stopCallSpeechRecognition = useCallback(() => {
        if (!callSpeechRef.current) return;
        try {
            callSpeechRef.current.onend = null;
            callSpeechRef.current.stop();
        } catch {
            // ignore
        } finally {
            callSpeechRef.current = null;
        }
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
        setParticipants([]);
        setIsCalling(false);
        setIsInitiator(false);
        setCallConnected(false);
        stopCallSpeechRecognition();
    }, [stopTone, stopCallSpeechRecognition]);

    // Audio tone management based on call state
    useEffect(() => {
        if (incomingCall) {
            startTone("incoming");
            return;
        }
        if (isCalling && !callConnected) {
            startTone("outgoing");
            return;
        }
        stopTone();
    }, [incomingCall, isCalling, callConnected, startTone, stopTone]);

    // Call duration timer
    useEffect(() => {
        if (callConnected && !callStartedAt) {
            setCallStartedAt(Date.now());
        }
        if (!callRoomId && !isCalling) {
            setCallStartedAt(null);
            setCallDuration(0);
            setCallMinimized(false);
        }
    }, [callRoomId, isCalling, callConnected, callStartedAt]);

    useEffect(() => {
        if (!callStartedAt) return;
        const timer = window.setInterval(() => {
            setCallDuration(Math.floor((Date.now() - callStartedAt) / 1000));
        }, 1000);
        return () => window.clearInterval(timer);
    }, [callStartedAt]);

    useEffect(() => {
        const peerCount = participants.filter((id) => id && id !== userId).length;
        setCallConnected(peerCount > 0);
    }, [participants, userId]);

    useEffect(() => {
        return () => cleanupCall();
    }, [cleanupCall]);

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
        if (peersRef.current.has(peerId)) {
            return peersRef.current.get(peerId)!;
        }
        const pc = new RTCPeerConnection({
            iceServers: [{ urls: "stun:stun.l.google.com:19302" }],
        });
        const stream = await ensureLocalStream();
        stream.getTracks().forEach((track) => pc.addTrack(track, stream));

        pc.onicecandidate = (event) => {
            const roomId = callRoomRef.current;
            if (event.candidate && roomId) {
                realtime.send({
                    type: "call.ice",
                    roomId,
                    toUserId: peerId,
                    candidate: JSON.stringify(event.candidate),
                });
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

            realtime.send({
                type: "call.offer",
                roomId,
                toUserId: peerId,
                sdp: offer.sdp,
            });
        }
    };

    const handleOffer = async (fromUserId: string, roomId: string, sdp: string) => {
        try {
            setCallRoomId(roomId);
            callRoomRef.current = roomId;
            const pc = await createPeerConnection(fromUserId);
            await pc.setRemoteDescription({ type: "offer", sdp });
            const answer = await pc.createAnswer();
            await pc.setLocalDescription(answer);
            realtime.send({
                type: "call.answer",
                roomId,
                toUserId: fromUserId,
                sdp: answer.sdp,
            });
            setCallConnected(true);
        } catch (err) {
            setCallError("Failed to handle offer");
        }
    };

    const handleAnswer = async (fromUserId: string, sdp: string) => {
        const pc = peersRef.current.get(fromUserId);
        if (!pc) return;
        await pc.setRemoteDescription({ type: "answer", sdp });
    };

    const handleIce = async (fromUserId: string, candidate: string) => {
        const pc = peersRef.current.get(fromUserId);
        if (!pc) return;
        try {
            await pc.addIceCandidate(JSON.parse(candidate));
        } catch {
            // ignore
        }
    };

    const startCallSpeechRecognition = () => {
        stopCallSpeechRecognition();
        const Ctor = (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition;
        if (!Ctor) return;

        const speech: any = new Ctor();
        speech.lang = "ru-RU";
        speech.interimResults = true;
        speech.continuous = true;
        callTranscriptRef.current = "";

        let localFinal = "";
        speech.onresult = (event: any) => {
            let interim = "";
            for (let i = event.resultIndex; i < event.results.length; i += 1) {
                const chunk = event.results[i][0]?.transcript || "";
                if (event.results[i].isFinal) {
                    localFinal = `${localFinal} ${chunk}`.trim();
                } else {
                    interim = `${interim} ${chunk}`.trim();
                }
            }
            callTranscriptRef.current = `${localFinal} ${interim}`.trim();
        };

        speech.onerror = () => undefined;
        speech.onend = () => {
            if (callRoomRef.current) {
                try { speech.start(); } catch { }
            }
        };
        try {
            speech.start();
            callSpeechRef.current = speech;
        } catch { }
    };

    const startCall = () => {
        setCallError(null);
        setIsCalling(true);
        setIsInitiator(true);
        ensureLocalStream().catch(() => undefined);
        realtime.send({ type: "call.create", chatId });
        startCallSpeechRecognition();
    };

    const acceptCall = async () => {
        if (!incomingCall) return;
        setCallError(null);
        setIsCalling(true);
        setIsInitiator(false);
        await ensureLocalStream().catch(() => undefined);
        realtime.send({ type: "call.join", roomId: incomingCall.roomId });

        setCallRoomId(incomingCall.roomId);
        callRoomRef.current = incomingCall.roomId;
        startCallSpeechRecognition();

        if (incomingCall.sdp) {
            await handleOffer(incomingCall.fromUserId, incomingCall.roomId, incomingCall.sdp);
        }
        setIncomingCall(null);
    };

    const declineCall = () => {
        if (incomingCall) {
            realtime.send({ type: "call.cancel", roomId: incomingCall.roomId, chatId });
        }
        setIncomingCall(null);
    };

    const leaveCall = () => {
        if (callRoomId) {
            if (!callConnected) {
                realtime.send({ type: "call.cancel", roomId: callRoomId, chatId });
            }
            realtime.send({ type: "call.leave", roomId: callRoomId });
            setSummaryRoomId(callRoomId);

            const fullTranscript = callTranscriptRef.current.trim();
            if (fullTranscript) {
                setSummaryNotes(fullTranscript);
            }
            setSummaryOpen(true);
        }
        cleanupCall();
    };

    const toggleMute = () => {
        const stream = localStreamRef.current;
        if (!stream) return;
        stream.getAudioTracks().forEach((track) => {
            track.enabled = muted;
        });
        setMuted((prev) => !prev);
    };

    // Realtime event subscriptions
    useEffect(() => {
        if (!chatId || !userId || chatId === "ai") return;

        const unsub = realtime.subscribe((event) => {
            if (event.type === "call.participants") {
                const roomId = event.roomId as string;
                const list = (event.participants as string[]) || [];
                if (list.includes(userId)) {
                    setCallRoomId(roomId);
                    callRoomRef.current = roomId;
                    setParticipants(list);
                    if (isCalling && isInitiator) {
                        connectToParticipants(list, roomId);
                    }
                }
            }

            if (event.type === "call.created") {
                const roomId = event.roomId as string;
                if (roomId && !callRoomRef.current) {
                    setCallRoomId(roomId);
                    callRoomRef.current = roomId;
                }
            }

            if (event.type === "call.offer") {
                const roomId = event.roomId as string;
                const fromUserId = event.fromUserId as string;
                const sdp = event.sdp as string;
                if (!callRoomId && !isCalling) {
                    setIncomingCall({ roomId, fromUserId, sdp });
                    return;
                }
                handleOffer(fromUserId, roomId, sdp);
            }

            if (event.type === "call.invite") {
                const roomId = event.roomId as string;
                const fromUserId = event.fromUserId as string;
                if (!callRoomId && !isCalling) {
                    setIncomingCall({ roomId, fromUserId });
                }
            }

            if (event.type === "call.canceled") {
                const roomId = event.roomId as string;
                setIncomingCall((prev) => {
                    if (prev && prev.roomId === roomId) {
                        setCallError("Call canceled");
                        playNotification();
                        return null;
                    }
                    return prev;
                });
                if (roomId && (roomId === callRoomRef.current || roomId === callRoomId)) {
                    setCallError("Call canceled");
                    playNotification();
                    realtime.send({ type: "call.leave", roomId });
                    cleanupCall();
                }
            }

            if (event.type === "call.ended") {
                const roomId = event.roomId as string;
                if (incomingCall && incomingCall.roomId === roomId) {
                    setIncomingCall(null);
                    setCallError("Call ended");
                    playNotification();
                    return;
                }
                if (roomId && (roomId === callRoomRef.current || roomId === callRoomId)) {
                    setCallError("Call ended");
                    playNotification();
                    realtime.send({ type: "call.leave", roomId });
                    cleanupCall();
                }
            }

            if (event.type === "call.answer") {
                handleAnswer(event.fromUserId as string, event.sdp as string);
                setCallConnected(true);
            }

            if (event.type === "call.ice") {
                handleIce(event.fromUserId as string, event.candidate as string);
            }
        });

        return () => unsub();
    }, [chatId, userId, callRoomId, isCalling, isInitiator, incomingCall, playNotification, cleanupCall]);

    return {
        callRoomId,
        participants,
        incomingCall,
        callError,
        muted,
        isCalling,
        callMinimized,
        callConnected,
        callDuration,
        remoteStreams,
        summaryRoomId,
        summaryNotes,
        summaryOpen,
        setCallMinimized,
        setSummaryOpen,
        setIncomingCall,
        startCall,
        acceptCall,
        declineCall,
        leaveCall,
        toggleMute
    };
}
