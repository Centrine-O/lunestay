"use client";

import Link from "next/link";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";

import { apiFetch } from "@/lib/api";
import { applyApiError, messageForCode } from "@/lib/form";
import { loginSchema, type LoginValues } from "@/lib/schemas";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { FieldError, Label } from "@/components/ui/label";

/** safeNext keeps the post-login redirect on this site. */
function safeNext(next: string | undefined): string {
  if (!next || !next.startsWith("/") || next.startsWith("//")) return "/";
  return next;
}

export function LoginForm({
  next,
  errorCode,
  notice,
  googleEnabled,
}: {
  next?: string;
  errorCode?: string;
  /** A neutral message from wherever the person came from, e.g. a reset. */
  notice?: string;
  googleEnabled: boolean;
}) {
  const [banner, setBanner] = useState(messageForCode(errorCode));

  const form = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: "", password: "" },
  });
  const { register, handleSubmit, setError, formState } = form;

  const destination = safeNext(next);

  async function onSubmit(values: LoginValues) {
    setBanner("");
    try {
      await apiFetch("/auth/login", { method: "POST", body: JSON.stringify(values) });
      // The header is server-rendered in the root layout from the cookie, and
      // a client-side navigation reuses that layout's signed-out render. Only
      // a full load re-renders it with the session.
      window.location.assign(destination);
    } catch (error) {
      setBanner(applyApiError(error, setError));
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Log in</CardTitle>
        <CardDescription>Welcome back.</CardDescription>
      </CardHeader>

      <CardContent className="flex flex-col gap-4">
        {banner ? <Alert variant="destructive">{banner}</Alert> : null}
        {!banner && notice ? <Alert>{notice}</Alert> : null}

        {googleEnabled ? (
          <>
            <Button asChild variant="outline">
              <a href={`/api/v1/auth/google/start?next=${encodeURIComponent(destination)}`}>
                Continue with Google
              </a>
            </Button>
            <div className="flex items-center gap-3 text-sm text-muted-foreground">
              <span className="h-px flex-1 bg-border" />
              or
              <span className="h-px flex-1 bg-border" />
            </div>
          </>
        ) : null}

        <form onSubmit={handleSubmit(onSubmit)} className="flex flex-col gap-4" noValidate>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="email">Email</Label>
            <Input
              id="email"
              type="email"
              autoComplete="email"
              aria-invalid={!!formState.errors.email}
              {...register("email")}
            />
            <FieldError message={formState.errors.email?.message} />
          </div>

          <div className="flex flex-col gap-1.5">
            <div className="flex items-center justify-between">
              <Label htmlFor="password">Password</Label>
              <Link
                href="/forgot-password"
                className="text-sm text-muted-foreground underline underline-offset-4"
              >
                Forgot it?
              </Link>
            </div>
            <Input
              id="password"
              type="password"
              autoComplete="current-password"
              aria-invalid={!!formState.errors.password}
              {...register("password")}
            />
            <FieldError message={formState.errors.password?.message} />
          </div>

          <Button type="submit" disabled={formState.isSubmitting}>
            {formState.isSubmitting ? "Logging in…" : "Log in"}
          </Button>

          <p className="text-sm text-muted-foreground">
            New here?{" "}
            <Link href="/signup" className="underline underline-offset-4">
              Create an account
            </Link>
          </p>
        </form>
      </CardContent>
    </Card>
  );
}
