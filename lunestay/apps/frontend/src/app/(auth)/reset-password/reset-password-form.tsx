"use client";

import Link from "next/link";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";

import { ApiError, apiFetch } from "@/lib/api";
import { applyApiError } from "@/lib/form";
import { resetSchema, type ResetValues } from "@/lib/schemas";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { FieldError, Label } from "@/components/ui/label";

export function ResetPasswordForm({ token }: { token: string }) {
  const [banner, setBanner] = useState("");
  const [expired, setExpired] = useState(!token);

  const form = useForm<ResetValues>({
    resolver: zodResolver(resetSchema),
    defaultValues: { password: "", confirm: "" },
  });
  const { register, handleSubmit, setError, formState } = form;

  async function onSubmit(values: ResetValues) {
    setBanner("");
    try {
      await apiFetch("/auth/reset-password", {
        method: "POST",
        body: JSON.stringify({ token, password: values.password }),
      });
      // The reset signs out every session, including any on this device, so
      // the server-rendered header has to be rebuilt by a full page load. The
      // notice travels in the URL because the toast would not survive it.
      window.location.assign("/login?notice=password_reset");
    } catch (error) {
      if (error instanceof ApiError && error.code === "invalid_token") {
        setExpired(true);
        return;
      }
      setBanner(applyApiError(error, setError));
    }
  }

  if (expired) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>This link has expired</CardTitle>
          <CardDescription>
            Reset links work once and last an hour. Ask for a new one and we&apos;ll send
            it straight away.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Button asChild>
            <Link href="/forgot-password">Send a new link</Link>
          </Button>
        </CardContent>
      </Card>
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Choose a new password</CardTitle>
        <CardDescription>
          Setting a new password signs you out everywhere else.
        </CardDescription>
      </CardHeader>

      <CardContent>
        <form onSubmit={handleSubmit(onSubmit)} className="flex flex-col gap-4" noValidate>
          {banner ? <Alert variant="destructive">{banner}</Alert> : null}

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="password">New password</Label>
            <Input
              id="password"
              type="password"
              autoComplete="new-password"
              aria-invalid={!!formState.errors.password}
              {...register("password")}
            />
            <FieldError message={formState.errors.password?.message} />
            <p className="text-sm text-muted-foreground">At least 10 characters.</p>
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="confirm">Confirm new password</Label>
            <Input
              id="confirm"
              type="password"
              autoComplete="new-password"
              aria-invalid={!!formState.errors.confirm}
              {...register("confirm")}
            />
            <FieldError message={formState.errors.confirm?.message} />
          </div>

          <Button type="submit" disabled={formState.isSubmitting}>
            {formState.isSubmitting ? "Saving…" : "Save new password"}
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
