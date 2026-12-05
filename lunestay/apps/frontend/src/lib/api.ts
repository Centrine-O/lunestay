/**
 * The browser-side API client.
 *
 * Everything the browser touches goes through the frontend's own origin:
 * Next rewrites /api/* to the Go service, so the session cookie stays
 * first-party and no CORS is involved.
 */

/** User mirrors the API's MeResponse. */
export type User = {
  id: number;
  email: string;
  first_name: string;
  last_name: string;
  phone: string | null;
  bio: string | null;
  avatar_url: string | null;
  is_host: boolean;
  email_verified: boolean;
  phone_verified: boolean;
  role: string;
  created_at: string;
};

/** PublicProfile mirrors the API's public profile. */
export type PublicProfile = {
  id: number;
  first_name: string;
  avatar_url: string | null;
  bio: string | null;
  is_host: boolean;
  joined_at: string;
};

/** ListingStatus mirrors the status column. There is no other visibility flag. */
export type ListingStatus = "draft" | "published" | "unpublished";

/** ListingPhoto mirrors the API's PhotoResponse. */
export type ListingPhoto = {
  id: number;
  url: string;
  caption: string | null;
  sort_order: number;
  is_cover: boolean;
};

/**
 * Listing mirrors the API's DetailResponse.
 *
 * Almost every field is nullable, and that is the point: a draft is a listing
 * its host has not finished, and an unanswered field is a different state from
 * one answered with nothing.
 */
export type Listing = {
  id: number;
  status: ListingStatus;
  title: string | null;
  description: string | null;
  property_type: string | null;
  room_type: string | null;
  guest_capacity: number | null;
  bedrooms: number | null;
  beds: number | null;
  bathrooms: number | null;
  price_per_night_cents: number | null;
  cleaning_fee_cents: number | null;
  security_deposit_cents: number | null;
  currency: string;
  location_lat: number | null;
  location_lng: number | null;
  location_address: string | null;
  location_city: string | null;
  location_country: string;
  photos: ListingPhoto[];
  amenity_ids: number[];
  /** What still stands between this listing and being published. */
  missing: Record<string, string>;
  created_at: string;
  updated_at: string;
};

/** ListingSummary is one row of the host's listings page. */
export type ListingSummary = {
  id: number;
  status: ListingStatus;
  title: string | null;
  location_city: string | null;
  cover_photo_url: string | null;
  updated_at: string;
};

/** Amenity is one entry on the fixed, seeded list. */
export type Amenity = {
  id: number;
  name: string;
  category: string;
  icon: string | null;
};

/** The API's error envelope. */
type ErrorEnvelope = {
  error?: {
    code?: string;
    message?: string;
    fields?: Record<string, string>;
  };
};

/**
 * ApiError is every failure the client can see, including ones that never
 * reached the API. Forms switch on `code` and map `fields` onto inputs.
 */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly fields?: Record<string, string>;

  constructor(
    status: number,
    code: string,
    message: string,
    fields?: Record<string, string>,
  ) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

const GENERIC_MESSAGE = "Something went wrong. Please try again.";

/** API_PREFIX is the path Next rewrites to the Go service. */
export const API_PREFIX = "/api/v1";

/**
 * apiFetch calls the API from the browser and returns the parsed body.
 * Every failure, including a non-JSON one from a proxy, arrives as an
 * ApiError so callers never have to guess at the shape of a rejection.
 */
export async function apiFetch<T = unknown>(
  path: string,
  init: RequestInit = {},
): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body !== undefined && !headers.has("content-type")) {
    headers.set("content-type", "application/json");
  }

  let response: Response;
  try {
    response = await fetch(`${API_PREFIX}${path}`, {
      ...init,
      headers,
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError(0, "network_error", "We couldn't reach Lunestay. Check your connection.");
  }

  return handleResponse<T>(response);
}

/** handleResponse turns a Response into a value or an ApiError. */
export async function handleResponse<T>(response: Response): Promise<T> {
  const text = await response.text();

  let parsed: unknown;
  if (text.length > 0) {
    try {
      parsed = JSON.parse(text);
    } catch {
      // A proxy or a crashed upstream answers with HTML, not our envelope.
      throw new ApiError(response.status, "network_error", GENERIC_MESSAGE);
    }
  }

  if (!response.ok) {
    const envelope = parsed as ErrorEnvelope | undefined;
    const error = envelope?.error;
    if (!error?.code) {
      throw new ApiError(response.status, "network_error", GENERIC_MESSAGE);
    }
    throw new ApiError(
      response.status,
      error.code,
      error.message ?? GENERIC_MESSAGE,
      error.fields,
    );
  }

  return parsed as T;
}
