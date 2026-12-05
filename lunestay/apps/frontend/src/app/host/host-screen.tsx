"use client";

import Link from "next/link";
import { useState } from "react";
import { toast } from "sonner";

import { apiFetch, type Listing, type ListingStatus, type ListingSummary } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

/** The words a host reads, per status. */
const STATUS_LABEL: Record<ListingStatus, string> = {
  draft: "Draft",
  published: "Published",
  unpublished: "Not listed",
};

const STATUS_STYLE: Record<ListingStatus, string> = {
  draft: "bg-muted text-muted-foreground",
  published: "bg-emerald-100 text-emerald-900 dark:bg-emerald-950 dark:text-emerald-100",
  unpublished: "bg-amber-100 text-amber-900 dark:bg-amber-950 dark:text-amber-100",
};

export function HostScreen({ listings }: { listings: ListingSummary[] }) {
  const [creating, setCreating] = useState(false);

  async function createListing() {
    setCreating(true);
    try {
      // The draft row exists on the server before the host types anything,
      // so there is nothing to lose by closing the tab.
      const listing = await apiFetch<Listing>("/listings", { method: "POST" });
      window.location.assign(`/host/listings/${listing.id}`);
    } catch {
      toast.error("We couldn't start a new listing. Please try again.");
      setCreating(false);
    }
  }

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex flex-col gap-1">
          <h1 className="text-3xl font-semibold tracking-tight">Your places</h1>
          <p className="text-muted-foreground">
            {listings.length === 0
              ? "You haven't listed anywhere yet."
              : `${listings.length} ${listings.length === 1 ? "place" : "places"}.`}
          </p>
        </div>
        <Button onClick={createListing} disabled={creating}>
          {creating ? "Starting…" : "List a place"}
        </Button>
      </div>

      {listings.length === 0 ? (
        <Card>
          <CardHeader>
            <CardTitle>Your first listing</CardTitle>
            <CardDescription>
              Start with whatever you know. Nothing is visible to guests until you publish it,
              and your work is saved as you go.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <Button onClick={createListing} disabled={creating}>
              {creating ? "Starting…" : "List a place"}
            </Button>
          </CardContent>
        </Card>
      ) : (
        <ul className="flex flex-col gap-3">
          {listings.map((listing) => (
            <li key={listing.id}>
              <Link
                href={`/host/listings/${listing.id}`}
                className="flex items-center gap-4 rounded-xl border border-border p-3 transition-colors hover:bg-muted/50"
              >
                <div className="h-16 w-24 shrink-0 overflow-hidden rounded-lg bg-muted">
                  {listing.cover_photo_url ? (
                    // The API serves these from our own origin, and phase 2
                    // does no image processing at all; next/image would need a
                    // loader for a path that is already local.
                    // eslint-disable-next-line @next/next/no-img-element
                    <img
                      src={listing.cover_photo_url}
                      alt=""
                      className="h-full w-full object-cover"
                    />
                  ) : null}
                </div>
                <div className="flex min-w-0 flex-col gap-1">
                  <span className="truncate font-medium">
                    {listing.title ?? "Untitled listing"}
                  </span>
                  <span className="text-sm text-muted-foreground">
                    {listing.location_city ?? "No location yet"}
                  </span>
                </div>
                <span
                  className={`ml-auto shrink-0 rounded-full px-3 py-1 text-xs font-medium ${STATUS_STYLE[listing.status]}`}
                >
                  {STATUS_LABEL[listing.status]}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
