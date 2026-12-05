import type { Metadata } from "next";
import { notFound, redirect } from "next/navigation";

import { ApiError, type Amenity, type Listing } from "@/lib/api";
import { getCurrentUser, serverFetch } from "@/lib/session";

import { ListingEditor } from "./editor";

export const metadata: Metadata = { title: "Edit listing · Lunestay" };

export default async function ListingEditorPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;

  const user = await getCurrentUser();
  if (!user) redirect(`/login?next=/host/listings/${encodeURIComponent(id)}`);
  if (!user.is_host) redirect("/host");

  let listing: Listing;
  try {
    listing = await serverFetch<Listing>(`/listings/${encodeURIComponent(id)}`);
  } catch (error) {
    // The API answers 404 for a listing that is not there and for one that
    // belongs to someone else, which is the same answer a visitor should get.
    if (error instanceof ApiError && error.status === 404) notFound();
    throw error;
  }

  const { amenities } = await serverFetch<{ amenities: Amenity[] }>("/amenities");

  return <ListingEditor listing={listing} amenities={amenities} />;
}
