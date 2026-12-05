"use client";

import { useState } from "react";

import type { Listing } from "@/lib/api";
import { Input, Textarea } from "@/components/ui/input";
import { Select } from "@/components/ui/select";

import { Field } from "./field";

/** The vocabularies the API accepts. Phase 3 filters search on these. */
const PROPERTY_TYPES = [
  { value: "house", label: "House" },
  { value: "apartment", label: "Apartment" },
  { value: "cottage", label: "Cottage" },
  { value: "villa", label: "Villa" },
  { value: "guesthouse", label: "Guest house" },
  { value: "bungalow", label: "Bungalow" },
  { value: "studio", label: "Studio" },
  { value: "room", label: "Room" },
];

const ROOM_TYPES = [
  { value: "entire_place", label: "The whole place" },
  { value: "private_room", label: "A private room" },
  { value: "shared_room", label: "A shared room" },
];

export function BasicsSection({
  listing,
  onChange,
}: {
  listing: Listing;
  onChange: (patch: Partial<Listing>) => void;
}) {
  // Text fields are uncontrolled against the server copy: re-rendering from
  // every autosave response would fight the cursor while someone types.
  const [title, setTitle] = useState(listing.title ?? "");
  const [description, setDescription] = useState(listing.description ?? "");

  return (
    <div className="flex flex-col gap-5">
      <Field label="Title" hint="A short line a guest reads first.">
        {(id) => (
          <Input
            id={id}
            value={title}
            maxLength={150}
            placeholder="Quiet garden cottage in Karen"
            onChange={(e) => {
              setTitle(e.target.value);
              onChange({ title: e.target.value });
            }}
          />
        )}
      </Field>

      <Field label="Description" hint="What is it like to stay here?">
        {(id) => (
          <Textarea
            id={id}
            value={description}
            maxLength={5000}
            rows={6}
            placeholder="A calm place to work and sleep, ten minutes from the shops."
            onChange={(e) => {
              setDescription(e.target.value);
              onChange({ description: e.target.value });
            }}
          />
        )}
      </Field>

      <div className="grid gap-5 sm:grid-cols-2">
        <Field label="Property type">
          {(id) => (
            <Select
              id={id}
              value={listing.property_type ?? ""}
              onChange={(e) => onChange({ property_type: e.target.value })}
            >
              <option value="" disabled>
                Choose one
              </option>
              {PROPERTY_TYPES.map((type) => (
                <option key={type.value} value={type.value}>
                  {type.label}
                </option>
              ))}
            </Select>
          )}
        </Field>

        <Field label="What guests get">
          {(id) => (
            <Select
              id={id}
              value={listing.room_type ?? ""}
              onChange={(e) => onChange({ room_type: e.target.value })}
            >
              <option value="" disabled>
                Choose one
              </option>
              {ROOM_TYPES.map((type) => (
                <option key={type.value} value={type.value}>
                  {type.label}
                </option>
              ))}
            </Select>
          )}
        </Field>
      </div>
    </div>
  );
}
