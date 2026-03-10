"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Calendar, Clock, FileText, Loader2 } from "lucide-react";
import AppShell from "../components/AppShell";
import LeftRail from "../components/LeftRail";
import { apiRequest, clearTokens, me } from "../lib/auth";

type UserSummary = {
  id: string;
  kind: string;
  title: string;
  content: string;
  created_at: number;
};

function normalizeMojibake(value: string) {
  if (!value) return value;
  const suspicious = /[ÐÑ][\u0080-\u00BF]/.test(value) || value.includes("Р");
  if (!suspicious || typeof TextDecoder === "undefined") return value;
  try {
    const bytes = new Uint8Array(Array.from(value).map((ch) => ch.charCodeAt(0) & 0xff));
    const decoded = new TextDecoder("windows-1251").decode(bytes);
    return decoded || value;
  } catch {
    return value;
  }
}

export default function SummariesPage() {
  const router = useRouter();
  const [userId, setUserId] = useState("");
  const [summaries, setSummaries] = useState<UserSummary[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    me()
      .then((data) => setUserId(data.user_id))
      .catch(() => {
        clearTokens();
        router.push("/login");
      });
  }, [router]);

  useEffect(() => {
    let mounted = true;
    setLoading(true);
    apiRequest("/api/profile/summaries")
      .then((res) => res.json())
      .then((data) => {
        if (!mounted) return;
        if (Array.isArray(data)) setSummaries(data);
        else setSummaries([]);
      })
      .catch(() => {
        if (mounted) setSummaries([]);
      })
      .finally(() => {
        if (mounted) setLoading(false);
      });
    return () => {
      mounted = false;
    };
  }, []);

  return (
    <main>
      <AppShell
        leftRail={<LeftRail active="summaries" userId={userId} onLogout={() => { clearTokens(); router.push("/login"); }} />}
        secondaryPane={<></>}
        mainPane={
          <div className="h-full overflow-y-auto px-6 py-8">
            <div className="mx-auto max-w-3xl space-y-5">
              <div className="flex items-center gap-3">
                <FileText className="h-6 w-6 text-primary" />
                <h1 className="text-2xl font-bold text-slate-800 dark:text-white">Archive</h1>
              </div>

              {loading ? (
                <div className="flex justify-center py-14">
                  <Loader2 className="h-6 w-6 animate-spin text-primary/50" />
                </div>
              ) : summaries.length === 0 ? (
                <div className="rounded-2xl border-2 border-dashed border-slate-200 px-6 py-12 text-center dark:border-white/10">
                  <div className="mx-auto mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-slate-100 dark:bg-white/10">
                    <FileText className="h-6 w-6 text-slate-400" />
                  </div>
                  <p className="text-sm text-slate-500 dark:text-white/50">No saved summaries yet.</p>
                </div>
              ) : (
                <div className="grid gap-3">
                  {summaries.map((s) => (
                    <div
                      key={s.id}
                      className="rounded-2xl border border-slate-200 bg-white/70 p-4 shadow-sm dark:border-white/10 dark:bg-white/5"
                    >
                      <div className="mb-2 flex items-start justify-between gap-3">
                        <div>
                          <h2 className="line-clamp-1 font-semibold text-slate-800 dark:text-white">{normalizeMojibake(s.title)}</h2>
                          <div className="mt-1 flex items-center gap-3 text-[11px] text-slate-500 dark:text-white/40">
                            <span className="flex items-center gap-1">
                              <Calendar className="h-3 w-3" />
                              {new Date(s.created_at * 1000).toLocaleDateString()}
                            </span>
                            <span className="flex items-center gap-1">
                              <Clock className="h-3 w-3" />
                              {new Date(s.created_at * 1000).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
                            </span>
                          </div>
                        </div>
                        <span className="rounded-md bg-primary/10 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-primary">
                          {s.kind}
                        </span>
                      </div>
                      <p className="whitespace-pre-wrap text-sm text-slate-600 dark:text-white/70">{normalizeMojibake(s.content)}</p>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        }
      />
    </main>
  );
}
