"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { useTheme } from "next-themes";
import {
    User, Mail, Shield, Palette, Info, Camera, Check, Loader2, Moon, Sun, Monitor,
    Sparkles, ChevronRight
} from "lucide-react";
import AppShell from "../components/AppShell";
import LeftRail from "../components/LeftRail";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { Avatar } from "../components/ui/avatar";
import { me, clearTokens, apiRequest } from "../lib/auth";
import { getAvatarUrl, setAvatarUrl } from "../lib/localProfile";
import { cn } from "../lib/utils";

function Section({ title, icon, children }: { title: string; icon: React.ReactNode; children: React.ReactNode }) {
    return (
        <div className="rounded-[24px] bg-white/60 backdrop-blur-xl p-6 shadow-sm ring-1 ring-white/40 transition-colors dark:bg-white/5 dark:ring-white/10">
            <div className="mb-5 flex items-center gap-2.5 text-[13px] font-bold uppercase tracking-widest text-slate-500 dark:text-white/40">
                {icon}
                {title}
            </div>
            {children}
        </div>
    );
}

export default function ProfilePage() {
    const router = useRouter();
    const { theme, setTheme } = useTheme();
    const fileRef = useRef<HTMLInputElement | null>(null);

    const [userId, setUserId] = useState("");
    const [email, setEmail] = useState("");
    const [displayName, setDisplayName] = useState("");
    const [avatarUrl, setAvatar] = useState("");
    const [editName, setEditName] = useState("");
    const [nameSaved, setNameSaved] = useState(false);
    const [oldPassword, setOldPassword] = useState("");
    const [newPassword, setNewPassword] = useState("");
    const [confirmPassword, setConfirmPassword] = useState("");
    const [pwdStatus, setPwdStatus] = useState<"idle" | "saving" | "ok" | "error">("idle");
    const [pwdError, setPwdError] = useState("");

    useEffect(() => {
        me()
            .then((data) => {
                setUserId(data.user_id);
                setAvatar(getAvatarUrl(data.user_id));
                const stored = localStorage.getItem("messenger_display_name") || "";
                setDisplayName(stored);
                setEditName(stored);
                const storedEmail = localStorage.getItem("messenger_email") || "";
                setEmail(storedEmail);
            })
            .catch(() => router.push("/login"));
    }, [router]);

    const uploadAvatar = (file?: File) => {
        if (!file || !userId) return;
        const reader = new FileReader();
        reader.onload = () => {
            const v = String(reader.result || "");
            setAvatarUrl(userId, v);
            setAvatar(v);
        };
        reader.readAsDataURL(file);
    };

    const saveName = () => {
        if (!editName.trim()) return;
        localStorage.setItem("messenger_display_name", editName.trim());
        setDisplayName(editName.trim());
        setNameSaved(true);
        setTimeout(() => setNameSaved(false), 2000);
    };

    const changePassword = async () => {
        setPwdError("");
        if (newPassword.length < 8) {
            setPwdError("Пароль должен быть минимум 8 символов");
            return;
        }
        if (newPassword !== confirmPassword) {
            setPwdError("Пароли не совпадают");
            return;
        }
        setPwdStatus("saving");
        try {
            const resp = await apiRequest("/api/profile/password", {
                method: "POST",
                body: JSON.stringify({ old_password: oldPassword, new_password: newPassword }),
            });
            if (!resp.ok) {
                const data = await resp.json().catch(() => ({}));
                throw new Error(data.message || "Ошибка смены пароля");
            }
            setPwdStatus("ok");
            setOldPassword("");
            setNewPassword("");
            setConfirmPassword("");
            setTimeout(() => setPwdStatus("idle"), 2000);
        } catch (err: unknown) {
            setPwdStatus("error");
            setPwdError(err instanceof Error ? err.message : "Ошибка");
        }
    };

    const themes = [
        { key: "light", label: "Светлая", icon: <Sun className="h-4 w-4" /> },
        { key: "dark", label: "Тёмная", icon: <Moon className="h-4 w-4" /> },
        { key: "system", label: "Системная", icon: <Monitor className="h-4 w-4" /> },
    ];

    return (
        <main>
            <AppShell
                leftRail={
                    <LeftRail
                        active="profile"
                        userId={userId}
                        onLogout={() => { clearTokens(); router.push("/login"); }}
                    />
                }
                secondaryPane={<></>}
                mainPane={
                    <div className="h-full overflow-y-auto bg-transparent scrollbar-hide">
                        <div className="mx-auto max-w-2xl px-6 py-10 pb-32">
                            <div className="mb-8 flex items-center gap-3">
                                <User className="h-7 w-7 text-primary" />
                                <h1 className="text-2xl font-bold text-slate-800 dark:text-white">Профиль</h1>
                            </div>

                            <div className="flex flex-col gap-6">
                                <Section title="Личные данные" icon={<User className="h-4 w-4" />}>
                                    <div className="flex flex-col items-center gap-6 sm:flex-row sm:items-start">
                                        <div className="relative group">
                                            <button type="button" className="rounded-full shadow-lg" onClick={() => fileRef.current?.click()}>
                                                <Avatar className="h-24 w-24 text-3xl font-bold ring-4 ring-white/60 dark:ring-transparent" src={avatarUrl}>
                                                    {(displayName || userId || "ME").slice(0, 2).toUpperCase()}
                                                </Avatar>
                                                <div className="absolute inset-0 flex items-center justify-center rounded-full bg-black/40 opacity-0 transition-opacity group-hover:opacity-100">
                                                    <Camera className="h-6 w-6 text-white" />
                                                </div>
                                            </button>
                                            <input ref={fileRef} type="file" accept="image/*" className="hidden" onChange={(e) => uploadAvatar(e.target.files?.[0])} />
                                        </div>
                                        <div className="flex-1 space-y-4">
                                            <div>
                                                <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-slate-400 dark:text-white/30">
                                                    Имя
                                                </label>
                                                <div className="flex gap-2">
                                                    <Input
                                                        value={editName}
                                                        onChange={(e) => setEditName(e.target.value)}
                                                        placeholder="Ваше имя"
                                                        className="flex-1 rounded-[14px] border border-white/40 bg-white/50 dark:border-white/10 dark:bg-black/20 dark:text-white focus-visible:ring-primary/20"
                                                    />
                                                    <Button
                                                        onClick={saveName}
                                                        size="sm"
                                                        className={cn(
                                                            "gap-1.5 px-4 transition-all",
                                                            nameSaved
                                                                ? "bg-emerald-500 hover:bg-emerald-600"
                                                                : "bg-indigo-500 hover:bg-indigo-600"
                                                        )}
                                                    >
                                                        {nameSaved ? <Check className="h-4 w-4" /> : null}
                                                        {nameSaved ? "Сохранено" : "Сохранить"}
                                                    </Button>
                                                </div>
                                            </div>
                                            <div>
                                                <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-slate-400 dark:text-white/30">
                                                    Email
                                                </label>
                                                <div className="flex items-center gap-3 rounded-[14px] border border-white/40 bg-white/50 px-4 py-2.5 text-[15px] font-medium text-slate-600 dark:border-white/10 dark:bg-black/20 dark:text-white/60">
                                                    <Mail className="h-4 w-4 opacity-70" />
                                                    {email || "—"}
                                                </div>
                                            </div>
                                        </div>
                                    </div>
                                </Section>

                                <Section title="Безопасность" icon={<Shield className="h-4 w-4" />}>
                                    <div className="space-y-3">
                                        <Input
                                            type="password"
                                            placeholder="Текущий пароль"
                                            value={oldPassword}
                                            onChange={(e) => setOldPassword(e.target.value)}
                                            className="rounded-[14px] border border-white/40 bg-white/50 dark:border-white/10 dark:bg-black/20 dark:text-white focus-visible:ring-primary/20"
                                        />
                                        <Input
                                            type="password"
                                            placeholder="Новый пароль (мин. 8 символов)"
                                            value={newPassword}
                                            onChange={(e) => setNewPassword(e.target.value)}
                                            className="rounded-[14px] border border-white/40 bg-white/50 dark:border-white/10 dark:bg-black/20 dark:text-white focus-visible:ring-primary/20"
                                        />
                                        <Input
                                            type="password"
                                            placeholder="Повторите новый пароль"
                                            value={confirmPassword}
                                            onChange={(e) => setConfirmPassword(e.target.value)}
                                            className="rounded-[14px] border border-white/40 bg-white/50 dark:border-white/10 dark:bg-black/20 dark:text-white focus-visible:ring-primary/20"
                                        />
                                        {pwdError && <p className="text-sm font-medium text-red-500">{pwdError}</p>}
                                        <Button
                                            onClick={changePassword}
                                            disabled={pwdStatus === "saving"}
                                            className={cn(
                                                "gap-2",
                                                pwdStatus === "ok"
                                                    ? "bg-emerald-500 hover:bg-emerald-600"
                                                    : "bg-primary hover:bg-primary/90"
                                            )}
                                        >
                                            {pwdStatus === "saving" && <Loader2 className="h-4 w-4 animate-spin" />}
                                            {pwdStatus === "ok" && <Check className="h-4 w-4" />}
                                            {pwdStatus === "ok" ? "Пароль изменён" : "Сменить пароль"}
                                        </Button>
                                    </div>
                                </Section>

                                <Section title="Оформление" icon={<Palette className="h-4 w-4" />}>
                                    <div className="flex gap-3">
                                        {themes.map((t) => (
                                            <button
                                                key={t.key}
                                                onClick={() => setTheme(t.key)}
                                                className={cn(
                                                    "flex flex-1 flex-col items-center gap-2 rounded-[16px] border px-4 py-4 text-[14px] font-semibold transition-all hover:-translate-y-0.5 hover:shadow-md",
                                                    theme === t.key
                                                        ? "border-primary/50 bg-primary/10 text-primary shadow-sm dark:bg-primary/20 dark:text-primary-foreground"
                                                        : "border-white/40 bg-white/40 text-slate-500 hover:bg-white/60 dark:border-white/10 dark:bg-black/20 dark:text-white/50 dark:hover:bg-white/5"
                                                )}
                                            >
                                                {t.icon}
                                                {t.label}
                                            </button>
                                        ))}
                                    </div>
                                </Section>

                                <Section title="AI-возможности" icon={<Sparkles className="h-4 w-4" />}>
                                    <div className="space-y-3">
                                        <button
                                            onClick={() => router.push("/ai")}
                                            className="flex w-full items-center justify-between rounded-xl border border-slate-200 bg-secondary/50 px-4 py-3.5 text-left transition-all hover:shadow-md dark:border-white/10 dark:bg-secondary/20"
                                        >
                                            <div className="flex items-center gap-3">
                                                <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-primary/10 dark:bg-primary/20">
                                                    <Sparkles className="h-5 w-5 text-primary" />
                                                </div>
                                                <div>
                                                    <div className="font-semibold text-slate-800 dark:text-white">AI Ассистент</div>
                                                    <div className="text-xs text-slate-500 dark:text-white/40">Персональный чат с AI</div>
                                                </div>
                                            </div>
                                            <ChevronRight className="h-5 w-5 text-slate-400 dark:text-white/30" />
                                        </button>
                                    </div>
                                </Section>

                                <Section title="О приложении" icon={<Info className="h-4 w-4" />}>
                                    <div className="space-y-2 text-sm text-slate-500 dark:text-white/40">
                                        <div className="flex justify-between">
                                            <span>Версия</span>
                                            <span className="font-mono text-slate-700 dark:text-white/60">1.0.0</span>
                                        </div>
                                        <div className="flex justify-between">
                                            <span>Движок AI</span>
                                            <span className="font-mono text-slate-700 dark:text-white/60">LLaMA 3.3 70B</span>
                                        </div>
                                        <div className="flex justify-between">
                                            <span>Платформа</span>
                                            <span className="font-mono text-slate-700 dark:text-white/60">Next.js + Go</span>
                                        </div>
                                    </div>
                                </Section>
                            </div>
                        </div>
                    </div>
                }
            />
        </main>
    );
}
