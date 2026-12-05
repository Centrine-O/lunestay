
import type { Metadata } from "next";
import { redirect } from "next/navigation";

import type { ListingSummary } from "@/lib/api";
import { getCurrentUser, serverFetch } from "@/lib/session";

import { BecomeHostFirst } from "./become-host-first";
import { HostScreen } from "./host-screen";

export const metadata: Metadata = { title: "Your places · Lunestay" };

export default async function HostPage() {
  const user = await getCurrentUser();
  // The proxy redirect only checks that a cookie exists; this is the check
  // that matters on the page itself.
  if (!user) redirect("/login?next=/host");

  // Hosting is a deliberate step taken on the account page. Someone who has
  // not taken it gets told where it is, not a 403 from an API call.
  if (!user.is_host) return <BecomeHostFirst verified={user.email_verified} />;

  const { listings } = await serverFetch<{ listings: ListingSummary[] }>("/listings");
  return <HostScreen listings={listings} />;
}
