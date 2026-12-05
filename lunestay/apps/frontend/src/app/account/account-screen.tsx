"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { ApiError, apiFetch, type User } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

import { ProfileForm } from "./profile-form";

export function AccountScreen({ user }: { user: User }) {
  const router = useRouter();
  const [isHost, setIsHost] = useState(user.is_host);
  const [becomingHost, setBecomingHost] = useState(false);

  async function becomeHost() {
    setBecomingHost(true);
    try {
      const updated = await apiFetch<User>("/me/become-host", { method: "POST" });
      setIsHost(updated.is_host);
      toast.success("You're a host. Listing your first place comes next.");
      router.refresh();
    } catch (error) {
      if (error instanceof ApiError && error.code === "email_not_verified") {
        toast.error("Please verify your email address first.");
      } else {
        toast.error("That didn't work. Please try again.");
      }
    } finally {
      setBecomingHost(false);
    }
  }

  async function logOut() {
    try {
      await apiFetch("/auth/logout", { method: "POST" });
      // A full load, so the server re-renders the header without the cookie.
      window.location.assign("/");
    } catch {
      toast.error("We couldn't log you out. Please try again.");
    }
  }

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-1">
        <h1 className="text-3xl font-semibold tracking-tight">Your account</h1>
        <p className="text-muted-foreground">
          Signed in as <span className="font-medium">{user.email}</span>
          {" · "}
          <Link href={`/users/${user.id}`} className="underline underline-offset-4">
            View public profile
          </Link>
        </p>
      </div>

      <ProfileForm user={user} />

      <Card>
        <CardHeader>
          <CardTitle>Hosting</CardTitle>
          <CardDescription>
            {isHost
              ? "You can list places on Lunestay."
              : "Hosts list their places for guests to book."}
          </CardDescription>
        </CardHeader>
        <CardContent>
          {isHost ? (
            <span className="inline-flex items-center rounded-full bg-muted px-3 py-1 text-sm font-medium">
              You&apos;re a host
            </span>
          ) : user.email_verified ? (
            <Button onClick={becomeHost} disabled={becomingHost}>
              {becomingHost ? "Setting you up…" : "Become a host"}
            </Button>
          ) : (
            <div className="flex flex-col gap-2">
              <Button disabled>Become a host</Button>
              <p className="text-sm text-muted-foreground">
                Verify your email address first — use the banner at the top of the page.
              </p>
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Session</CardTitle>
          <CardDescription>Log out of Lunestay on this device.</CardDescription>
        </CardHeader>
        <CardContent>
          <Button variant="outline" onClick={logOut}>
            Log out
          </Button>
        </CardContent>
      </Card>
    </div>
  );
}
