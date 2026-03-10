"use client";

import { type ReactNode } from "react";

type AppShellProps = {
  leftRail: ReactNode;
  secondaryPane?: ReactNode;
  mainPane: ReactNode;
};

export default function AppShell({ leftRail, secondaryPane, mainPane }: AppShellProps) {
  return (
    <div className="flex h-screen w-full overflow-hidden bg-background text-foreground selection:bg-primary/20">
      {/* Sidebar - Strict thin border, solid background */}
      <aside className="z-20 flex w-[68px] shrink-0 flex-col items-center gap-4 border-r border-border bg-secondary py-4 md:w-[72px]">
        {leftRail}
      </aside>

      {/* Secondary List Pane (e.g., Chats List) */}
      {secondaryPane ? (
        <section className="z-10 hidden w-[320px] shrink-0 flex-col border-r border-border bg-background md:flex">
          {secondaryPane}
        </section>
      ) : null}

      {/* Main Content Pane (e.g., Chat Room) */}
      <main className="relative z-10 flex min-h-0 flex-1 flex-col overflow-hidden bg-background">
        {mainPane}
      </main>
    </div>
  );
}
