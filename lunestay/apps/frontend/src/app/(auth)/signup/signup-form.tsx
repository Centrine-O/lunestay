"use client";

import Link from "next/link";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";

import { apiFetch } from "@/lib/api";
import { applyApiError } from "@/lib/form";
import { signupSchema, type SignupValues } from "@/lib/schemas";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { FieldError, Label } from "@/components/ui/label";

export function SignupForm() {
  const [banner, setBanner] = useState("");
  const [sentTo, setSentTo] = useState<string | null>(null);

  const form = useForm<SignupValues>({
    resolver: zodResolver(signupSchema),
    defaultValues: { email: "", password: "", first_name: "", last_name: "" },
  });
  const { register, handleSubmit, setError, formState } = form;

  async function onSubmit(values: SignupValues) {
    setBanner("");
    try {
      await apiFetch("/auth/signup", {
        method: "POST",
        body: JSON.stringify(values),
      });
      // The API answers the same way whether or not the address was taken,
      // so this screen must not imply an account was created.
      setSentTo(values.email);
    } catch (error) {
      setBanner(applyApiError(error, setError));
    }
  }

  if (sentTo) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>Check your email</CardTitle>
          <CardDescription>
            We sent a link to <span className="font-medium">{sentTo}</span>. Open it to
            finish setting up your account.
          </CardDescription>
        </CardHeader>
        <CardContent className="text-sm text-muted-foreground">
          Nothing arrived? Check your spam folder, or{" "}
          <Link href="/login" className="underline underline-offset-4">
            log in
          </Link>{" "}
          if you already have an account.
        </CardContent>
      </Card>
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Create your account</CardTitle>
        <CardDescription>It takes about a minute.</CardDescription>
      </CardHeader>

      <CardContent>
        <form onSubmit={handleSubmit(onSubmit)} className="flex flex-col gap-4" noValidate>
          {banner ? <Alert variant="destructive">{banner}</Alert> : null}

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="first_name">First name</Label>
              <Input
                id="first_name"
                autoComplete="given-name"
                aria-invalid={!!formState.errors.first_name}
                {...register("first_name")}
              />
              <FieldError message={formState.errors.first_name?.message} />
            </div>

            <div className="flex flex-col gap-1.5">
              <Label htmlFor="last_name">Last name</Label>
              <Input
                id="last_name"
                autoComplete="family-name"
                aria-invalid={!!formState.errors.last_name}
                {...register("last_name")}
              />
              <FieldError message={formState.errors.last_name?.message} />
            </div>
          </div>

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
            <Label htmlFor="password">Password</Label>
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

          <Button type="submit" disabled={formState.isSubmitting}>
            {formState.isSubmitting ? "Creating your account…" : "Create account"}
          </Button>

          <p className="text-sm text-muted-foreground">
            Already have an account?{" "}
            <Link href="/login" className="underline underline-offset-4">
              Log in
            </Link>
          </p>
        </form>
      </CardContent>
    </Card>
  );
}
