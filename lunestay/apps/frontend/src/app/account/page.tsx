import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { getCurrentUser } from "@/lib/session";

import { AccountScreen } from "./account-screen";

export const metadata: Metadata = { title: "Your account · Lunestay" };

export default async function AccountPage() {
  const user = await getCurrentUser();
  // The proxy redirect only checks that a cookie exists; this is the check
  // that matters on the page itself.
  if (!user) redirect("/login?next=/account");

  return <AccountScreen user={user} />;
}
