"use client";

import { useRouter } from "next/navigation";
import Link from "next/link";
import { useState } from "react";
import { toast } from "sonner";

import { ApiError, apiFetch, type Listing } from "@/lib/api";
import { Button } from "@/components/ui/button";

import { SECTIONS, type SectionID } from "./sections";

const STATUS_LABEL: Record<Listing["status"], string> = {
  draft: "Draft — only you can see this",
  published: "Published — guests can find this",
  unpublished: "Unpublished — hidden from guests",
};

/** sectionFor finds where a host goes to answer one of the gate's fields. */
function sectionFor(field: string): SectionID | null {
  return SECTIONS.find((section) => section.answers.includes(field))?.id ?? null;
}

/**
 * The bar that changes a listing's visibility, and deletes a draft.
 *
 * A refused publish is the interesting case: the API answers 422 with the
 * fields that are still missing, and each one is shown as a link to the
 * section that answers it, so a host never has to hunt.
 */
export function PublishBar({
  listing,
  onListing,
  onGoTo,
  flush,
}: {
  listing: Listing;
  onListing: (listing: Listing) => void;
  onGoTo: (section: SectionID) => void;
  /** Sends any edit still waiting on the autosave timer. */
  flush: () => Promise<void>;
}) {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [blockers, setBlockers] = useState<Record<string, string> | null>(null);
  const [confirming, setConfirming] = useState(false);

  async function setStatus(action: "publish" | "unpublish") {
    setBusy(true);
    setBlockers(null);
    try {
      // A host who types a title and reaches straight for Publish should not
      // be told the title is missing: send what is still on the timer first.
      await flush();
      const updated = await apiFetch<Listing>(`/listings/${listing.id}/${action}`, {
        method: "POST",
      });
      onListing(updated);
      toast.success(action === "publish" ? "Your place is live." : "Your place is hidden from guests.");
    } catch (error) {
      if (error instanceof ApiError && error.code === "incomplete") {
        setBlockers(error.fields ?? {});
        return;
      }
      toast.error(
        error instanceof ApiError ? error.message : "Something went wrong. Please try again.",
      );
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    setBusy(true);
    try {
      await apiFetch(`/listings/${listing.id}`, { method: "DELETE" });
      toast.success("Draft deleted.");
      router.push("/host");
    } catch (error) {
      setBusy(false);
      toast.error(
        error instanceof ApiError ? error.message : "Something went wrong. Please try again.",
      );
    }
  }

  return (
    <div className="flex flex-col gap-4 rounded-xl border border-border p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-1">
          <p className="font-medium">{STATUS_LABEL[listing.status]}</p>
          <Link
            href={`/host/listings/${listing.id}/calendar`}
            className="text-sm text-muted-foreground underline underline-offset-4"
          >
            Manage availability
          </Link>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {listing.status === "published" ? (
            <Button variant="outline" disabled={busy} onClick={() => setStatus("unpublish")}>
              Unpublish
            </Button>
          ) : (
            <Button disabled={busy} onClick={() => setStatus("publish")}>
              {listing.status === "unpublished" ? "Republish" : "Publish"}
            </Button>
          )}

          {/* Only a draft can be deleted: once a place has been published it
              may carry history a host should not be able to erase. */}
          {listing.status === "draft" ? (
            <Button variant="ghost" disabled={busy} onClick={() => setConfirming(true)}>
              Delete
            </Button>
          ) : null}
        </div>
      </div>

      {blockers !== null ? (
        <div
          role="alert"
          aria-label="What this place still needs"
          className="flex flex-col gap-2 rounded-lg border border-amber-300 bg-amber-50 p-4 text-sm"
        >
          <p className="font-medium text-amber-900">
            {Object.keys(blockers).length === 0
              ? "This place isn't ready to publish yet."
              : "A few things first:"}
          </p>
          <ul className="flex flex-col gap-1">
            {Object.entries(blockers).map(([field, message]) => {
              const section = sectionFor(field);
              return (
                <li key={field}>
                  {section ? (
                    <button
                      type="button"
                      onClick={() => onGoTo(section)}
                      className="text-left text-amber-900 underline underline-offset-4"
                    >
                      {message}
                    </button>
                  ) : (
                    <span className="text-amber-900">{message}</span>
                  )}
                </li>
              );
            })}
          </ul>
        </div>
      ) : null}

      {confirming ? (
        <div
          role="alertdialog"
          aria-label="Delete this draft"
          className="flex flex-col gap-3 rounded-lg border border-border bg-muted/40 p-4 text-sm"
        >
          <p>
            Delete <strong>{listing.title ?? "this untitled draft"}</strong>? This can&apos;t be
            undone.
          </p>
          <div className="flex gap-2">
            <Button variant="destructive" disabled={busy} onClick={remove}>
              Delete draft
            </Button>
            <Button variant="outline" disabled={busy} onClick={() => setConfirming(false)}>
              Keep it
            </Button>
          </div>
        </div>
      ) : null}
    </div>
  );
}
