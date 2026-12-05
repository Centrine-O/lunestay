"use client";

import { useState } from "react";
import { toast } from "sonner";

import { apiFetch, type Amenity, type Listing } from "@/lib/api";
import { Checkbox } from "@/components/ui/checkbox";

/** The order categories are shown in, and what a host reads for each. */
const CATEGORY_LABEL: Record<string, string> = {
  essentials: "Essentials",
  kitchen: "Kitchen",
  bathroom: "Bathroom and laundry",
  outdoor: "Outside",
  safety: "Safety",
};

const CATEGORY_ORDER = ["essentials", "kitchen", "bathroom", "outdoor", "safety"];

export function AmenitiesSection({
  listing,
  amenities,
  onListing,
}: {
  listing: Listing;
  amenities: Amenity[];
  onListing: (listing: Listing) => void;
}) {
  const [saving, setSaving] = useState(false);
  const selected = new Set(listing.amenity_ids);

  const byCategory = new Map<string, Amenity[]>();
  for (const amenity of amenities) {
    const group = byCategory.get(amenity.category) ?? [];
    group.push(amenity);
    byCategory.set(amenity.category, group);
  }
  const categories = [...byCategory.keys()].sort(
    (a, b) => CATEGORY_ORDER.indexOf(a) - CATEGORY_ORDER.indexOf(b),
  );

  async function toggle(id: number) {
    const next = new Set(selected);
    if (next.has(id)) next.delete(id);
    else next.add(id);

    // Show the tick immediately; the request follows.
    onListing({ ...listing, amenity_ids: [...next] });
    setSaving(true);
    try {
      onListing(
        await apiFetch<Listing>(`/listings/${listing.id}/amenities`, {
          method: "PUT",
          body: JSON.stringify({ amenity_ids: [...next] }),
        }),
      );
    } catch {
      toast.error("We couldn't save that. Please try again.");
      onListing({ ...listing, amenity_ids: [...selected] });
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <p className="text-sm text-muted-foreground" aria-live="polite">
        {saving ? "Saving…" : "Tick everything this place has."}
      </p>

      {categories.map((category) => (
        <fieldset key={category} className="flex flex-col gap-2">
          <legend className="mb-1 text-sm font-medium">
            {CATEGORY_LABEL[category] ?? category}
          </legend>
          <div className="grid gap-2 sm:grid-cols-2">
            {(byCategory.get(category) ?? []).map((amenity) => (
              <label key={amenity.id} className="flex items-center gap-2 text-sm">
                <Checkbox
                  checked={selected.has(amenity.id)}
                  onChange={() => toggle(amenity.id)}
                />
                {amenity.name}
              </label>
            ))}
          </div>
        </fieldset>
      ))}
    </div>
  );
}
