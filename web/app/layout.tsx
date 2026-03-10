import type { ReactNode } from "react";
import { Inter } from "next/font/google";
import "./globals.css";
import { ThemeProvider } from "./components/ThemeProvider";
import { CallProvider } from "./components/CallProvider";

const inter = Inter({ subsets: ["latin"] });

export const metadata = {
  title: "Messenger",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en" suppressHydrationWarning>
      <body className={`${inter.className} min-h-screen bg-background antialiased selection:bg-primary/20`}>
        <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
          <CallProvider>
            {children}
          </CallProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
