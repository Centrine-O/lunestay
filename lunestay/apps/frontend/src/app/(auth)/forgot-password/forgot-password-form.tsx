"use client";

import Link from "next/link";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";

import { apiFetch } from "@/lib/api";
import { applyApiError } from "@/lib/form";
import { forgotSchema, type ForgotValues } from "@/lib/schemas";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { FieldError, Label } from "@/components/ui/label";

export function ForgotPasswordForm() {
  const [banner, setBanner] = useState("");
  const [done, setDone] = useState(false);

  const form = useForm<ForgotValues>({
    resolver: zodResolver(forgotSchema),
    defaultValues: { email: "" },
  });
  const { register, handleSubmit, setError, formState } = form;

  async function onSubmit(values: ForgotValues) {
    setBanner("");
    try {
      await apiFetch("/auth/forgot-password", {
        method: "POST",
        body: JSON.stringify(values),
      });
      setDone(true);
    } catch (error) {
      setBanner(applyApiError(error, setError));
    }
  }

  if (done) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>Check your email</CardTitle>
          {/* Worded so it reveals nothing about whether the address is registered. */}
          <CardDescription>
            If an account exists for that address, we&apos;ve sent a link to reset its
            password. The link lasts an hour.
          </CardDescription>
        </CardHeader>
      </Card>
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Forgot your password?</CardTitle>
        <CardDescription>
          Give us your email address and we&apos;ll send you a link to set a new one.
        </CardDescription>
      </CardHeader>

      <CardContent>
        <form onSubmit={handleSubmit(onSubmit)} className="flex flex-col gap-4" noValidate>
          {banner ? <Alert variant="destructive">{banner}</Alert> : null}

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

          <Button type="submit" disabled={formState.isSubmitting}>
            {formState.isSubmitting ? "Sending…" : "Send reset link"}
          </Button>

          <p className="text-sm text-muted-foreground">
            Remembered it?{" "}
            <Link href="/login" className="underline underline-offset-4">
              Log in
            </Link>
          </p>
        </form>
      </CardContent>
    </Card>
  );
}
