"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";

import { ApiError, apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

type State = "working" | "expired" | "failed";

export function VerifyEmail({ token }: { token: string }) {
  const [state, setState] = useState<State>(token ? "working" : "expired");

  // React runs effects twice in development. The token is single-use, so a
  // second POST would report the first one's success as "invalid link".
  const attempted = useRef(false);

  useEffect(() => {
    if (!token || attempted.current) return;
    attempted.current = true;

    void (async () => {
      try {
        await apiFetch("/auth/verify-email", {
          method: "POST",
          body: JSON.stringify({ token }),
        });
        // A full navigation, not router.replace: the header lives in the root
        // layout, which is shared with this page and would keep its
        // signed-out render across a client-side navigation.
        window.location.assign("/");
      } catch (error) {
        if (error instanceof ApiError && error.code === "invalid_token") {
          setState("expired");
        } else {
          setState("failed");
        }
      }
    })();
  }, [token]);

  if (state === "working") {
    return (
      <Card>
        <CardHeader>
          <CardTitle>Verifying your email…</CardTitle>
          <CardDescription>This only takes a moment.</CardDescription>
        </CardHeader>
      </Card>
    );
  }

  if (state === "failed") {
    return (
      <Card>
        <CardHeader>
          <CardTitle>That didn&apos;t work</CardTitle>
          <CardDescription>
            Something went wrong on our side. Please try the link again shortly.
          </CardDescription>
        </CardHeader>
      </Card>
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>This link has expired</CardTitle>
        <CardDescription>
          Verification links work once and last 24 hours. Log in and we&apos;ll send you a
          fresh one.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <Button asChild>
          <Link href="/login">Log in</Link>
        </Button>
      </CardContent>
    </Card>
  );
}
