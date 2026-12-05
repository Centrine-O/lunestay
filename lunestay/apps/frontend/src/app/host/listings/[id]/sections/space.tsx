"use client";

import type { Listing } from "@/lib/api";

import { Counter } from "./field";

export function SpaceSection({
  listing,
  onChange,
}: {
  listing: Listing;
  onChange: (patch: Partial<Listing>) => void;
}) {
  return (
    <div className="flex flex-col">
      <Counter
        label="Guests"
        value={listing.guest_capacity}
        min={1}
        max={50}
        onChange={(guest_capacity) => onChange({ guest_capacity })}
      />
      <Counter
        label="Bedrooms"
        value={listing.bedrooms}
        min={0}
        max={50}
        onChange={(bedrooms) => onChange({ bedrooms })}
      />
      <Counter
        label="Beds"
        value={listing.beds}
        min={1}
        max={50}
        onChange={(beds) => onChange({ beds })}
      />
      <Counter
        label="Bathrooms"
        value={listing.bathrooms}
        min={0.5}
        max={50}
        step={0.5}
        onChange={(bathrooms) => onChange({ bathrooms })}
      />
    </div>
  );
}
