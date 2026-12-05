"use client";

import dynamic from "next/dynamic";
import { useCallback, useState } from "react";

import type { Listing } from "@/lib/api";
import { Input } from "@/components/ui/input";

import { Field } from "./field";

// Leaflet touches `window` at import time, so it cannot be server-rendered.
const MapPin = dynamic(() => import("./map-pin").then((m) => m.MapPin), {
  ssr: false,
  loading: () => (
    <div className="h-72 w-full animate-pulse rounded-lg border border-border bg-muted" />
  ),
});

export function LocationSection({
  listing,
  onChange,
}: {
  listing: Listing;
  onChange: (patch: Partial<Listing>) => void;
}) {
  const [address, setAddress] = useState(listing.location_address ?? "");
  const [city, setCity] = useState(listing.location_city ?? "");

  // Stable, so the map is never rebuilt mid-drag.
  const move = useCallback(
    (lat: number, lng: number) => onChange({ location_lat: lat, location_lng: lng }),
    [onChange],
  );

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-2">
        <p className="text-sm text-muted-foreground">
          Drag the pin to where your place is, or tap the map.
        </p>
        <MapPin lat={listing.location_lat} lng={listing.location_lng} onMove={move} />
        <p className="text-sm text-muted-foreground">
          {listing.location_lat !== null && listing.location_lng !== null
            ? `Pin at ${listing.location_lat.toFixed(5)}, ${listing.location_lng.toFixed(5)}`
            : "No pin yet."}
        </p>
      </div>

      <Field label="Street address" hint="Guests see this only after they book.">
        {(id) => (
          <Input
            id={id}
            value={address}
            placeholder="12 Marula Lane"
            onChange={(e) => {
              setAddress(e.target.value);
              onChange({ location_address: e.target.value });
            }}
          />
        )}
      </Field>

      <Field label="Town or city">
        {(id) => (
          <Input
            id={id}
            value={city}
            placeholder="Nairobi"
            onChange={(e) => {
              setCity(e.target.value);
              onChange({ location_city: e.target.value });
            }}
          />
        )}
      </Field>

      <p className="text-sm text-muted-foreground">
        Lunestay lists places in {listing.location_country}.
      </p>
    </div>
  );
}
