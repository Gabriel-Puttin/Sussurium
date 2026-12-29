import type { Metadata, Viewport } from "next";
import { Inter, Sora } from "next/font/google";
import { connection } from "next/server";

import "./globals.css";

// next/font downloads the fonts at build time and serves them from our own
// origin: no runtime request to a third-party CDN (CSP + privacy).
const sora = Sora({ subsets: ["latin"], variable: "--font-sora", display: "swap" });
const inter = Inter({ subsets: ["latin"], variable: "--font-inter", display: "swap" });

export const metadata: Metadata = {
  title: "Sussurium",
  description: "Conversations without identity.",
  referrer: "no-referrer",
  robots: { index: false, follow: false },
};

export const viewport: Viewport = {
  themeColor: "#111019",
  width: "device-width",
  initialScale: 1,
};

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  // The CSP nonce is per request, so every page must render dynamically.
  await connection();

  return (
    <html lang="pt-BR" className={`${sora.variable} ${inter.variable}`}>
      <body>{children}</body>
    </html>
  );
}
