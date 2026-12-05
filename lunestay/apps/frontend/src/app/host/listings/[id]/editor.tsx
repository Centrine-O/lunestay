"use client";

import Link from "next/link";
import { useState, type ReactNode } from "react";

import type { Amenity, Listing } from "@/lib/api";
import type { SaveStatus } from "@/lib/autosave";

import { PublishBar } from "./publish-bar";
import { missingIn, SECTIONS, summarise, type SectionID } from "./sections";
import { useAutosave } from "./use-autosave";
import { AmenitiesSection } from "./sections/amenities";
import { BasicsSection } from "./sections/basics";
import { LocationSection } from "./sections/location";
import { PhotosSection } from "./sections/photos";
import { PricingSection } from "./sections/pricing";
import { SpaceSection } from "./sections/space";

const SAVE_LABEL: Record<SaveStatus, string> = {
  idle: "",
  pending: "Saving…",
  saving: "Saving…",
  saved: "Saved",
  error: "Not saved — we'll try again",
};

export function ListingEditor({
  listing: initial,
  amenities,
}: {
  listing: Listing;
  amenities: Amenity[];
}) {
  const [listing, setListing] = useState(initial);
  const [open, setOpen] = useState<SectionID>("basics");
  const { save, flush, status } = useAutosave(listing.id, setListing);

  /**
   * An edit updates the local copy at once and queues the patch. The server's
   * reply replaces the whole listing, which is how `missing` and the section
   * indicators stay in step with the gate without a second request.
   */
  function change(patch: Partial<Listing>) {
    setListing((current) => ({ ...current, ...patch }));
    save(patch);
  }

  const body: Record<SectionID, ReactNode> = {
    basics: <BasicsSection listing={listing} onChange={change} />,
    space: <SpaceSection listing={listing} onChange={change} />,
    location: <LocationSection listing={listing} onChange={change} />,
    photos: <PhotosSection listing={listing} onListing={setListing} />,
    amenities: (
      <AmenitiesSection listing={listing} amenities={amenities} onListing={setListing} />
    ),
    pricing: <PricingSection listing={listing} onChange={change} />,
  };

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-1">
          <Link href="/host" className="text-sm text-muted-foreground underline underline-offset-4">
            ← Your places
          </Link>
          <h1 className="text-2xl font-semibold tracking-tight">
            {listing.title ?? "Untitled listing"}
          </h1>
        </div>
        <p aria-live="polite" className="text-sm text-muted-foreground">
          {SAVE_LABEL[status]}
        </p>
      </header>

      <div className="flex flex-col gap-6 md:flex-row md:items-start">
        {/* Desktop: a sticky list of sections. Hidden on a phone, where the
            sections themselves carry their own headings. */}
        <nav className="hidden w-48 shrink-0 md:sticky md:top-6 md:block">
          <ul className="flex flex-col gap-1">
            {SECTIONS.map((section) => {
              const outstanding = missingIn(section, listing.missing).length;
              return (
                <li key={section.id}>
                  <button
                    type="button"
                    onClick={() => setOpen(section.id)}
                    aria-current={open === section.id ? "true" : undefined}
                    className={`flex w-full items-center justify-between rounded-lg px-3 py-2 text-left text-sm ${
                      open === section.id ? "bg-muted font-medium" : "hover:bg-muted/50"
                    }`}
                  >
                    {section.title}
                    {outstanding > 0 ? (
                      <span
                        aria-label={`${outstanding} still needed`}
                        className="ml-2 h-1.5 w-1.5 rounded-full bg-amber-500"
                      />
                    ) : null}
                  </button>
                </li>
              );
            })}
          </ul>
        </nav>

        <div className="min-w-0 flex-1">
          {/* Desktop: just the open section. */}
          <div className="hidden md:block">
            <SectionPanel listing={listing} id={open}>
              {body[open]}
            </SectionPanel>
          </div>

          {/* Phone: every section as a row that says where it stands, opening
              one at a time. The page doubles as the list of what is left. */}
          <div className="flex flex-col gap-2 md:hidden">
            {SECTIONS.map((section) => {
              const outstanding = missingIn(section, listing.missing);
              const isOpen = open === section.id;
              return (
                <div key={section.id} className="rounded-xl border border-border">
                  <button
                    type="button"
                    aria-expanded={isOpen}
                    onClick={() => setOpen(isOpen ? ("" as SectionID) : section.id)}
                    className="flex w-full items-center justify-between gap-3 px-4 py-3 text-left"
                  >
                    <span className="font-medium">{section.title}</span>
                    <span
                      className={`truncate text-sm ${
                        outstanding.length > 0 ? "text-amber-600" : "text-muted-foreground"
                      }`}
                    >
                      {outstanding.length > 0 ? "Needed" : summarise(section.id, listing)}
                    </span>
                  </button>
                  {isOpen ? <div className="border-t border-border p-4">{body[section.id]}</div> : null}
                </div>
              );
            })}
          </div>
        </div>
      </div>

      <PublishBar listing={listing} onListing={setListing} onGoTo={setOpen} flush={flush} />
    </div>
  );
}

function SectionPanel({
  id,
  listing,
  children,
}: {
  id: SectionID;
  listing: Listing;
  children: ReactNode;
}) {
  const section = SECTIONS.find((s) => s.id === id);
  if (!section) return null;
  const outstanding = missingIn(section, listing.missing);

  return (
    <section className="rounded-xl border border-border p-6">
      <div className="mb-5 flex flex-col gap-1">
        <h2 className="text-lg font-semibold">{section.title}</h2>
        {outstanding.length > 0 ? (
          <ul className="flex flex-col gap-0.5 text-sm text-amber-600">
            {outstanding.map((message) => (
              <li key={message}>{message}</li>
            ))}
          </ul>
        ) : (
          <p className="text-sm text-muted-foreground">{summarise(section.id, listing)}</p>
        )}
      </div>
      {children}
    </section>
  );
}

