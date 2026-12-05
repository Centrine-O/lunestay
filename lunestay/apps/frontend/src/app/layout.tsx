import type { Metadata } from "next";
import { Geist, Geist_Mono } from "next/font/google";
import { Toaster } from "sonner";

import { SiteHeader } from "@/components/site-header";
import { VerifyBanner } from "@/components/verify-banner";
import { getCurrentUser } from "@/lib/session";

import "./globals.css";

const geistSans = Geist({ variable: "--font-geist-sans", subsets: ["latin"] });
const geistMono = Geist_Mono({ variable: "--font-geist-mono", subsets: ["latin"] });

export const metadata: Metadata = {
  title: "Lunestay",
  description: "Find a place to stay in Kenya, or host your own.",
};

export default async function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const user = await getCurrentUser();

  return (
    <html lang="en">
      <body className={`${geistSans.variable} ${geistMono.variable} font-sans antialiased`}>
        <SiteHeader user={user} />
        {user && !user.email_verified ? <VerifyBanner email={user.email} /> : null}
        <main className="mx-auto max-w-5xl px-4 py-10">{children}</main>
        <Toaster position="top-center" richColors />
      </body>
    </html>
  );
}
