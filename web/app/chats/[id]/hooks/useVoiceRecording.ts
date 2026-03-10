import { useState, useRef, useEffect } from "react";
import { realtime } from "../../../lib/realtime";

export function useVoiceRecording() {
    const [isRecordingCircle, setIsRecordingCircle] = useState(false);
    const [isRecordingVoice, setIsRecordingVoice] = useState(false);
    const [recordSeconds, setRecordSeconds] = useState(0);
    const [transcriptDraft, setTranscriptDraft] = useState("");
    const [composerError, setComposerError] = useState<string | null>(null);
    const [circlePreviewStream, setCirclePreviewStream] = useState<MediaStream | null>(null);

    const [pendingCircle, setPendingCircle] = useState<{ name: string; url: string; transcript: string } | null>(null);
    const [pendingVoice, setPendingVoice] = useState<{ name: string; url: string; transcript: string } | null>(null);

    const circleRecorderRef = useRef<MediaRecorder | null>(null);
    const voiceRecorderRef = useRef<MediaRecorder | null>(null);
    const circleStreamRef = useRef<MediaStream | null>(null);
    const voiceStreamRef = useRef<MediaStream | null>(null);
    const speechRef = useRef<any>(null); // SpeechRecognition
    const transcriptFinalRef = useRef("");
    const transcriptCombinedRef = useRef("");
    const recordTimerRef = useRef<number | null>(null);

    const blobToDataUrl = (blob: Blob) =>
        new Promise<string>((resolve, reject) => {
            const reader = new FileReader();
            reader.onload = () => resolve(String(reader.result || ""));
            reader.onerror = () => reject(new Error("read blob failed"));
            reader.readAsDataURL(blob);
        });

    const stopStream = (streamRef: { current: MediaStream | null }) => {
        if (!streamRef.current) return;
        streamRef.current.getTracks().forEach((track) => track.stop());
        streamRef.current = null;
    };

    const startRecordTimer = () => {
        setRecordSeconds(0);
        if (recordTimerRef.current) window.clearInterval(recordTimerRef.current);
        recordTimerRef.current = window.setInterval(() => {
            setRecordSeconds((prev) => prev + 1);
        }, 1000);
    };

    const stopRecordTimer = () => {
        if (recordTimerRef.current) window.clearInterval(recordTimerRef.current);
        recordTimerRef.current = null;
        setRecordSeconds(0);
    };

    const stopSpeechRecognition = () => {
        if (!speechRef.current) return;
        try {
            speechRef.current.stop();
        } catch {
            // ignore
        } finally {
            speechRef.current = null;
        }
    };

    const startSpeechRecognition = () => {
        const Ctor = (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition;
        if (!Ctor) return;

        const speech = new Ctor();
        speech.lang = "ru-RU";
        speech.interimResults = true;
        speech.continuous = true;
        transcriptFinalRef.current = "";
        transcriptCombinedRef.current = "";
        setTranscriptDraft("");

        speech.onresult = (event: any) => {
            let interim = "";
            for (let i = event.resultIndex; i < event.results.length; i += 1) {
                const chunk = event.results[i][0]?.transcript || "";
                if (event.results[i].isFinal) {
                    transcriptFinalRef.current = `${transcriptFinalRef.current} ${chunk}`.trim();
                } else {
                    interim = `${interim} ${chunk}`.trim();
                }
            }
            transcriptCombinedRef.current = `${transcriptFinalRef.current} ${interim}`.trim();
            setTranscriptDraft(transcriptCombinedRef.current);
        };
        speech.onerror = () => undefined;
        speech.start();
        speechRef.current = speech;
    };

    const startCircleRecording = async () => {
        if (isRecordingVoice || isRecordingCircle) return;
        setComposerError(null);
        if (typeof MediaRecorder === "undefined") {
            setComposerError("Запись не поддерживается в этом браузере");
            return;
        }
        try {
            const stream = await navigator.mediaDevices.getUserMedia({
                video: { facingMode: "user", width: { ideal: 480 }, height: { ideal: 480 } },
                audio: true,
            });
            circleStreamRef.current = stream;
            setCirclePreviewStream(stream);
            const chunks: BlobPart[] = [];
            const recorder = new MediaRecorder(stream, { mimeType: "video/webm" });
            circleRecorderRef.current = recorder;

            recorder.ondataavailable = (event) => {
                if (event.data.size > 0) chunks.push(event.data);
            };
            recorder.onstop = async () => {
                stopSpeechRecognition();
                stopStream(circleStreamRef);
                if (chunks.length === 0) return;
                const blob = new Blob(chunks, { type: "video/webm" });
                const url = await blobToDataUrl(blob);
                setPendingCircle({
                    name: `circle-${Date.now()}.webm`,
                    url,
                    transcript: (transcriptFinalRef.current || transcriptCombinedRef.current).trim(),
                });
                setPendingVoice(null);
                setCirclePreviewStream(null);
            };

            startSpeechRecognition();
            recorder.start();
            setIsRecordingCircle(true);
            startRecordTimer();
        } catch {
            setComposerError("Не удалось начать запись кружка");
            stopStream(circleStreamRef);
            setCirclePreviewStream(null);
        }
    };

    const stopCircleRecording = (silent = false) => {
        if (!circleRecorderRef.current) return;
        const recorder = circleRecorderRef.current;
        circleRecorderRef.current = null;
        if (recorder.state !== "inactive") recorder.stop();
        stopSpeechRecognition();
        stopRecordTimer();
        setIsRecordingCircle(false);
        setCirclePreviewStream(null);
        if (!silent) setComposerError(null);
    };

    const startVoiceRecording = async () => {
        if (isRecordingCircle || isRecordingVoice) return;
        setComposerError(null);
        if (typeof MediaRecorder === "undefined") {
            setComposerError("Запись не поддерживается в этом браузере");
            return;
        }
        try {
            const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
            voiceStreamRef.current = stream;
            const chunks: BlobPart[] = [];
            const recorder = new MediaRecorder(stream, { mimeType: "audio/webm" });
            voiceRecorderRef.current = recorder;

            recorder.ondataavailable = (event) => {
                if (event.data.size > 0) chunks.push(event.data);
            };
            recorder.onstop = async () => {
                stopSpeechRecognition();
                stopStream(voiceStreamRef);
                if (chunks.length === 0) return;
                const blob = new Blob(chunks, { type: "audio/webm" });
                const url = await blobToDataUrl(blob);
                setPendingVoice({
                    name: `voice-${Date.now()}.webm`,
                    url,
                    transcript: (transcriptFinalRef.current || transcriptCombinedRef.current).trim(),
                });
                setPendingCircle(null);
            };

            startSpeechRecognition();
            recorder.start();
            setIsRecordingVoice(true);
            startRecordTimer();
        } catch {
            setComposerError("Не удалось начать запись голосового");
            stopStream(voiceStreamRef);
            stopSpeechRecognition();
        }
    };

    const stopVoiceRecording = (silent = false) => {
        if (!voiceRecorderRef.current) return;
        const recorder = voiceRecorderRef.current;
        voiceRecorderRef.current = null;
        if (recorder.state !== "inactive") recorder.stop();
        stopSpeechRecognition();
        stopRecordTimer();
        setIsRecordingVoice(false);
        if (!silent) setComposerError(null);
    };

    // Cleanup
    useEffect(() => {
        return () => {
            stopCircleRecording(true);
            stopVoiceRecording(true);
            stopRecordTimer();
        };
    }, []);

    return {
        isRecordingCircle,
        isRecordingVoice,
        recordSeconds,
        transcriptDraft,
        composerError,
        pendingCircle,
        pendingVoice,
        circlePreviewStream,
        setComposerError,
        setPendingCircle,
        setPendingVoice,
        setTranscriptDraft,
        transcriptCombinedRef,
        transcriptFinalRef,
        startCircleRecording,
        stopCircleRecording,
        startVoiceRecording,
        stopVoiceRecording,
    };
}
