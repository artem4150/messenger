"use client";
import { useEffect, useRef } from "react";
import Link from "next/link";
import gsap from "gsap";
import { ArrowRight, MessageCircle, Phone, Lock, ChevronRight } from "lucide-react";

export default function Home() {
  const rootRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!rootRef.current) return;
    const tl = gsap.timeline({ defaults: { ease: "power3.out", duration: 0.8 } });

    tl.fromTo("[data-fade-up]",
      { autoAlpha: 0, y: 40 },
      { autoAlpha: 1, y: 0, stagger: 0.15 }
    );
  }, []);

  return (
    <main
      className="relative min-h-screen bg-background text-foreground selection:bg-primary/20"
      ref={rootRef}
    >
      {/* Strict Apple Header */}
      <header className="absolute inset-x-0 top-0 z-50 flex h-14 items-center justify-between px-4 sm:px-8">
        <div className="flex items-center gap-2">
          {/* Minimalist Logo */}
          <div className="flex h-8 w-8 items-center justify-center rounded-[8px] bg-foreground text-background">
            <span className="text-sm font-bold tracking-tight">M</span>
          </div>
          <span className="text-[17px] font-semibold tracking-tight">Messenger</span>
        </div>

        <div className="flex items-center gap-6">
          <Link href="/login" className="text-[14px] font-medium text-muted-foreground hover:text-foreground transition-colors">
            Войти
          </Link>
          <Link href="/register">
            <button className="h-8 rounded-full bg-primary px-4 text-[13px] font-semibold text-primary-foreground transition-transform hover:scale-105 active:scale-95">
              Начать
            </button>
          </Link>
        </div>
      </header>

      {/* Hero Section - Centered layout with massive typography */}
      <section className="flex min-h-screen flex-col items-center justify-center px-6 pt-20 text-center">
        <div className="mx-auto max-w-4xl">

          <h1
            data-fade-up
            className="mb-4 text-[56px] font-bold leading-[1.05] tracking-[-0.03em] sm:text-[80px] md:text-[96px] lg:text-[112px]"
          >
            Общение.
            <br />
            <span className="text-muted-foreground">На новом уровне.</span>
          </h1>

          <p
            data-fade-up
            className="mx-auto mb-10 max-w-2xl text-[19px] leading-relaxed tracking-tight text-muted-foreground sm:text-[21px] md:text-[24px]"
          >
            Чистый, непрерывный опыт общения. Чат в реальном времени, кристально чистые звонки
            и умный AI-ассистент — всё это в одном элегантно простом интерфейсе.
          </p>

          <div data-fade-up className="flex flex-col items-center justify-center gap-4 sm:flex-row">
            <Link href="/register">
              <button className="flex h-14 min-w-[200px] items-center justify-center gap-2 rounded-full bg-primary px-8 text-[17px] font-semibold tracking-tight text-white transition-all hover:bg-primary/90 active:scale-[0.98]">
                Начать общение
              </button>
            </Link>
            <Link href="/login">
              <button className="flex h-14 min-w-[200px] items-center justify-center gap-2 rounded-full bg-secondary px-8 text-[17px] font-medium tracking-tight text-secondary-foreground transition-all hover:bg-secondary/80 active:scale-[0.98]">
                Войти <ChevronRight className="h-4 w-4 text-muted-foreground" />
              </button>
            </Link>
          </div>
        </div>

        {/* Minimal Features Grid - Clean monochrome styling */}
        <div className="mx-auto mt-32 grid w-full max-w-5xl grid-cols-1 gap-x-8 gap-y-16 md:grid-cols-3">
          {[
            {
              icon: <MessageCircle className="h-8 w-8" />,
              title: "Мгновенная синхронизация",
              desc: "Ощутите нулевую задержку. Сообщения, отчеты о прочтении и статусы набора текста синхронизируются мгновенно.",
            },
            {
              icon: <Lock className="h-8 w-8" />,
              title: "Безопасное шифрование",
              desc: "Ваши разговоры защищены передовыми протоколами шифрования. Полная конфиденциальность по умолчанию.",
            },
            {
              icon: <Phone className="h-8 w-8" />,
              title: "Высокое качество звука",
              desc: "Высококачественные звонки WebRTC гарантируют, что вы услышите каждую деталь, идеально четко, каждый раз.",
            },
          ].map((feature, i) => (
            <div key={i} data-fade-up className="flex flex-col items-center text-center">
              <div className="mb-6 text-foreground">{feature.icon}</div>
              <h3 className="mb-3 text-[19px] font-semibold tracking-tight text-foreground">{feature.title}</h3>
              <p className="text-[15px] leading-relaxed text-muted-foreground">{feature.desc}</p>
            </div>
          ))}
        </div>

        {/* Deep scrolling spacer */}
        <div className="h-32"></div>
      </section>
    </main>
  );
}
