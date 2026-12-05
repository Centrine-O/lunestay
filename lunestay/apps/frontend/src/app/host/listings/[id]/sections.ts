import type { Listing } from "@/lib/api";

/**
 * The six sections of the editor, and which of the API's `missing` keys each
 * one answers.
 *
 * The API decides what is missing; this only decides where a host goes to fix
 * it. Keeping the mapping in one place is what lets a failed publish link
 * straight to the section that needs attention.
 */
export type SectionID = "basics" | "space" | "location" | "photos" | "amenities" | "pricing";

export type SectionSpec = {
  id: SectionID;
  title: string;
  /** Fields from the API's `missing` map that this section is where you fix. */
  answers: string[];
};

export const SECTIONS: SectionSpec[] = [
  { id: "basics", title: "Basics", answers: ["title", "description", "property_type", "room_type"] },
  { id: "space", title: "The space", answers: ["guest_capacity"] },
  { id: "location", title: "Location", answers: ["location_lat", "location_address"] },
  { id: "photos", title: "Photos", answers: ["photos"] },
  { id: "amenities", title: "Amenities", answers: [] },
  { id: "pricing", title: "Pricing", answers: ["price_per_night_cents"] },
];

/** missingIn returns the outstanding items a section is responsible for. */
export function missingIn(section: SectionSpec, missing: Record<string, string>): string[] {
  return section.answers.filter((field) => field in missing).map((field) => missing[field]);
}

/**
 * summarise is the one line a collapsed section shows on a phone — what has
 * been answered, so the page reads as a checklist rather than a wall.
 */
export function summarise(id: SectionID, listing: Listing): string {
  switch (id) {
    case "basics":
      return listing.title ?? "Not started";
    case "space": {
      const parts: string[] = [];
      if (listing.guest_capacity) parts.push(`${listing.guest_capacity} guests`);
      if (listing.bedrooms !== null) parts.push(`${listing.bedrooms} bd`);
      if (listing.beds) parts.push(`${listing.beds} beds`);
      return parts.length > 0 ? parts.join(", ") : "Not started";
    }
    case "location":
      return listing.location_city ?? listing.location_address ?? "Not started";
    case "photos":
      return listing.photos.length > 0
        ? `${listing.photos.length} ${listing.photos.length === 1 ? "photo" : "photos"}`
        : "None yet";
    case "amenities":
      return listing.amenity_ids.length > 0
        ? `${listing.amenity_ids.length} selected`
        : "None selected";
    case "pricing":
      return listing.price_per_night_cents === null
        ? "Not set"
        : `KES ${Math.round(listing.price_per_night_cents / 100).toLocaleString("en-KE")} / night`;
  }
}
