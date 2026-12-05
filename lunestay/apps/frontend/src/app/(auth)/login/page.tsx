import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { ApiError } from "@/lib/api";
import { getCurrentUser, serverFetch } from "@/lib/session";

import { LoginForm } from "./login-form";

export const metadata: Metadata = { title: "Log in · Lunestay" };

/** googleAvailable asks the API whether Google sign-in is configured. */
async function googleAvailable(): Promise<boolean> {
  try {
    const providers = await serverFetch<{ google: boolean }>("/auth/providers");
    return providers.google;
  } catch (error) {
    // A missing providers endpoint should not take the login page down.
    if (error instanceof ApiError) return false;
    throw error;
  }
}

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ next?: string; error?: string; notice?: string }>;
}) {
  if (await getCurrentUser()) redirect("/");

  const params = await searchParams;
  return (
    <LoginForm
      next={params.next}
      errorCode={params.error}
      notice={
        params.notice === "password_reset"
          ? "Password updated. Please log in."
          : undefined
      }
      googleEnabled={await googleAvailable()}
    />
  );
}
