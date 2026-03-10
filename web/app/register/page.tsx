"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import gsap from "gsap";
import { register } from "../lib/auth";
import { Loader2, ArrowLeft, Check } from "lucide-react";

export default function RegisterPage() {
  const router = useRouter();
  const cardRef = useRef<HTMLDivElement | null>(null);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [success, setSuccess] = useState(false);

  useEffect(() => {
    if (!cardRef.current) return;
    gsap.fromTo(cardRef.current, { autoAlpha: 0, y: 24, scale: 0.97 }, { autoAlpha: 1, y: 0, scale: 1, duration: 0.5, ease: "power3.out" });
  }, []);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    if (!displayName.trim()) {
      setError("Введите имя");
      return;
    }
    if (!email.trim() || !email.includes("@")) {
      setError("Введите корректный email");
      return;
    }
    if (password.length < 6) {
      setError("Пароль должен быть минимум 6 символов");
      return;
    }

    setLoading(true);
    try {
      await register(email, password, displayName);
      setSuccess(true);
      setTimeout(() => router.push("/login"), 1500);
    } catch {
      setError("Ошибка регистрации. Возможно, email уже занят.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <main className="flex min-h-screen items-center justify-center bg-background px-4">
      <div ref={cardRef} className="w-full max-w-[360px]">

        <Link
          href="/"
          className="group mb-8 inline-flex items-center gap-1.5 text-[15px] font-medium text-primary transition-colors"
        >
          <ArrowLeft className="h-4 w-4 transition-transform group-hover:-translate-x-0.5" />
          Back to Home
        </Link>

        <div>
          {success ? (
            <div className="flex flex-col items-center gap-4 py-8 text-center text-foreground">
              <div className="flex h-16 w-16 items-center justify-center rounded-full bg-emerald-500/20 text-emerald-500">
                <Check className="h-8 w-8" />
              </div>
              <div>
                <h2 className="text-[24px] font-bold tracking-tight">Account Created</h2>
                <p className="mt-2 text-[15px] text-muted-foreground">Redirecting to sign in...</p>
              </div>
            </div>
          ) : (
            <>
              <h1 className="mb-2 text-[32px] font-bold tracking-tight text-foreground">
                Sign Up
              </h1>
              <p className="mb-8 text-[15px] text-muted-foreground">
                Create a new account to start messaging.
              </p>

              <form onSubmit={handleSubmit} className="space-y-4">
                <div className="space-y-2">
                  <label className="text-[13px] font-medium text-foreground">Display Name</label>
                  <input
                    value={displayName}
                    onChange={(e) => setDisplayName(e.target.value)}
                    className="w-full rounded-[10px] border-0 bg-secondary px-4 py-3 text-[15px] text-foreground placeholder:text-muted-foreground outline-none ring-1 ring-inset ring-border transition-all focus:ring-2 focus:ring-inset focus:ring-primary"
                    placeholder="Your name"
                    required
                  />
                </div>

                <div className="space-y-2">
                  <label className="text-[13px] font-medium text-foreground">Email</label>
                  <input
                    type="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    className="w-full rounded-[10px] border-0 bg-secondary px-4 py-3 text-[15px] text-foreground placeholder:text-muted-foreground outline-none ring-1 ring-inset ring-border transition-all focus:ring-2 focus:ring-inset focus:ring-primary"
                    placeholder="name@example.com"
                    required
                  />
                </div>

                <div className="space-y-2">
                  <label className="text-[13px] font-medium text-foreground">Password</label>
                  <input
                    type="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    className="w-full rounded-[10px] border-0 bg-secondary px-4 py-3 text-[15px] text-foreground placeholder:text-muted-foreground outline-none ring-1 ring-inset ring-border transition-all focus:ring-2 focus:ring-inset focus:ring-primary"
                    placeholder="Min. 6 characters"
                    required
                  />
                </div>

                {error && (
                  <p className="text-[13px] font-medium text-destructive">{error}</p>
                )}

                <button
                  type="submit"
                  disabled={loading}
                  className="mt-6 flex w-full items-center justify-center gap-2 rounded-full bg-primary py-3 text-[15px] font-semibold text-primary-foreground transition-all hover:bg-primary/90 active:scale-[0.98] disabled:opacity-50 disabled:active:scale-100"
                >
                  {loading && <Loader2 className="h-4 w-4 animate-spin" />}
                  {loading ? "Creating account..." : "Sign Up"}
                </button>
              </form>

              <p className="mt-8 text-center text-[15px] text-muted-foreground">
                Already have an account?{" "}
                <Link className="font-medium text-primary hover:underline hover:underline-offset-4" href="/login">
                  Sign In
                </Link>
              </p>
            </>
          )}
        </div>
      </div>
    </main>
  );
}
