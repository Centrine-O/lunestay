import type { Metadata } from "next";
import { notFound, redirect } from "next/navigation";

import { ApiError, type Listing } from "@/lib/api";
import { getCurrentUser, serverFetch } from "@/lib/session";

import { CalendarScreen } from "./calendar-screen";

export const metadata: Metadata = { title: "Availability · Lunestay" };

export default async function ListingCalendarPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;

  const user = await getCurrentUser();
  if (!user) {
    redirect(`/login?next=/host/listings/${encodeURIComponent(id)}/calendar`);
  }
  if (!user.is_host) redirect("/host");

  let listing: Listing;
  try {
    listing = await serverFetch<Listing>(`/listings/${encodeURIComponent(id)}`);
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) notFound();
    throw error;
  }

  return <CalendarScreen listing={listing} />;
}
