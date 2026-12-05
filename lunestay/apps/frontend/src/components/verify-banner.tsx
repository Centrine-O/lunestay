"use client";

import { useState } from "react";
import { toast } from "sonner";

import { ApiError, apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";

/**
 * Shown on every page until the address is proven. Verification is what
 * stands between an account and hosting, so it is worth the interruption.
 */
export function VerifyBanner({ email }: { email: string }) {
  const [sending, setSending] = useState(false);
  const [sent, setSent] = useState(false);

  async function resend() {
    setSending(true);
    try {
      await apiFetch("/auth/resend-verification", { method: "POST" });
      setSent(true);
      toast.success(`We've sent a new link to ${email}.`);
    } catch (error) {
      if (error instanceof ApiError && error.code === "rate_limited") {
        toast.error("You've asked for a few of those already. Please try again later.");
      } else {
        toast.error("We couldn't send that link. Please try again.");
      }
    } finally {
      setSending(false);
    }
  }

  return (
    <div className="border-b border-border bg-muted">
      <div className="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 px-4 py-3">
        <p className="text-sm">
          Please verify your email. We sent a link to{" "}
          <span className="font-medium">{email}</span>.
        </p>
        <Button size="sm" variant="outline" onClick={resend} disabled={sending || sent}>
          {sent ? "Link sent" : sending ? "Sending…" : "Resend link"}
        </Button>
      </div>
    </div>
  );
}
