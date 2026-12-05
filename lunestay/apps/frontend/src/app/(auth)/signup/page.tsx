import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { getCurrentUser } from "@/lib/session";

import { SignupForm } from "./signup-form";

export const metadata: Metadata = { title: "Sign up · Lunestay" };

export default async function SignupPage() {
  // Someone already signed in has nothing to do here.
  if (await getCurrentUser()) redirect("/");
  return <SignupForm />;
}
