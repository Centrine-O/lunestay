"use client";

import { useRef, useState } from "react";
import { toast } from "sonner";

import { apiFetch, type Listing, type ListingPhoto } from "@/lib/api";
import { PHOTO_ACCEPT, planPhotoUpload } from "@/lib/photo-upload";
import { API_PREFIX } from "@/lib/api";
import { Button } from "@/components/ui/button";

export function PhotosSection({
  listing,
  onListing,
}: {
  listing: Listing;
  onListing: (listing: Listing) => void;
}) {
  const input = useRef<HTMLInputElement>(null);
  const [uploading, setUploading] = useState(false);
  const [dragging, setDragging] = useState<number | null>(null);

  async function addFiles(files: FileList | null) {
    if (!files || files.length === 0) return;

    setUploading(true);
    try {
      // `listing` is the prop this call closed over: it does not change as
      // the loop runs, so the photos added along the way are accumulated here
      // rather than read back off it.
      const added: ListingPhoto[] = [];

      // One at a time: the server assigns sort_order from the count, so two
      // uploads racing would both claim the same position.
      for (const { file, problem } of planPhotoUpload(
        Array.from(files),
        listing.photos.length,
      )) {
        if (problem) {
          toast.error(problem);
          continue;
        }

        const body = new FormData();
        body.append("file", file);
        // Not apiFetch: that sets a JSON content type, and multipart needs the
        // browser to write its own boundary.
        const response = await fetch(`${API_PREFIX}/listings/${listing.id}/photos`, {
          method: "POST",
          body,
          credentials: "same-origin",
        });
        if (!response.ok) {
          toast.error("That photo wasn't accepted. Try a different one.");
          continue;
        }
        added.push((await response.json()) as ListingPhoto);
        onListing({ ...listing, photos: [...listing.photos, ...added] });
      }

      // Re-read, so `missing` and the cover reflect what the server now holds.
      onListing(await apiFetch<Listing>(`/listings/${listing.id}`));
    } finally {
      setUploading(false);
      if (input.current) input.current.value = "";
    }
  }

  async function reorder(ids: number[]) {
    try {
      onListing(
        await apiFetch<Listing>(`/listings/${listing.id}/photos/order`, {
          method: "PATCH",
          body: JSON.stringify({ photo_ids: ids }),
        }),
      );
    } catch {
      toast.error("We couldn't reorder those. Please try again.");
    }
  }

  async function remove(photoID: number) {
    try {
      onListing(
        await apiFetch<Listing>(`/listings/${listing.id}/photos/${photoID}`, {
          method: "DELETE",
        }),
      );
    } catch {
      toast.error("We couldn't remove that photo. Please try again.");
    }
  }

  function dropOn(target: number) {
    if (dragging === null || dragging === target) return;
    const ids = listing.photos.map((p) => p.id);
    const [moved] = ids.splice(dragging, 1);
    ids.splice(target, 0, moved);
    setDragging(null);
    void reorder(ids);
  }

  return (
    <div className="flex flex-col gap-4">
      <p className="text-sm text-muted-foreground">
        The first photo is what guests see first. Drag to reorder.
      </p>

      {listing.photos.length > 0 ? (
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          {listing.photos.map((photo, index) => (
            <li
              key={photo.id}
              draggable
              onDragStart={() => setDragging(index)}
              onDragOver={(e) => e.preventDefault()}
              onDrop={() => dropOn(index)}
              className="group relative aspect-[4/3] overflow-hidden rounded-lg border border-border bg-muted"
            >
              {/* Same-origin, and phase 2 does no image processing, so
                  next/image would need a loader for nothing. */}
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={photo.url}
                alt={photo.caption ?? ""}
                className="h-full w-full object-cover"
              />
              {photo.is_cover ? (
                <span className="absolute left-2 top-2 rounded-full bg-background/90 px-2 py-0.5 text-xs font-medium">
                  Cover
                </span>
              ) : null}
              <button
                type="button"
                onClick={() => remove(photo.id)}
                aria-label="Remove this photo"
                className="absolute right-2 top-2 rounded-full bg-background/90 px-2 py-0.5 text-xs font-medium"
              >
                Remove
              </button>
            </li>
          ))}
        </ul>
      ) : null}

      <div>
        <input
          ref={input}
          type="file"
          accept={PHOTO_ACCEPT}
          multiple
          className="sr-only"
          id={`photos-${listing.id}`}
          onChange={(e) => addFiles(e.target.files)}
        />
        <Button
          type="button"
          variant="outline"
          disabled={uploading}
          onClick={() => input.current?.click()}
        >
          {uploading ? "Uploading…" : "Add photos"}
        </Button>
      </div>
    </div>
  );
}
