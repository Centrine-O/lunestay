import "server-only";

import { cookies } from "next/headers";

import { ApiError, handleResponse, type PublicProfile, type User } from "./api";

/** SESSION_COOKIE is the only cookie the browser holds. */
export const SESSION_COOKIE = "lunestay_session";

/**
 * API_INTERNAL_URL is where the Go service actually listens. Server
 * components talk to it directly instead of going back out through the
 * browser-facing origin.
 */
const apiInternalURL = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
const appBaseURL = process.env.APP_BASE_URL ?? "http://localhost:3000";

/**
 * serverFetch calls the API from a server component, forwarding the visitor's
 * session cookie so the API sees the same person the browser would.
 *
 * It sends Origin as the app's own origin because the API refuses
 * state-changing requests from anywhere else.
 */
export async function serverFetch<T = unknown>(
  path: string,
  init: RequestInit = {},
): Promise<T> {
  const store = await cookies();
  const session = store.get(SESSION_COOKIE);

  const headers = new Headers(init.headers);
  headers.set("origin", appBaseURL);
  if (session) {
    headers.set("cookie", `${SESSION_COOKIE}=${session.value}`);
  }
  if (init.body !== undefined && !headers.has("content-type")) {
    headers.set("content-type", "application/json");
  }

  let response: Response;
  try {
    response = await fetch(`${apiInternalURL}/api/v1${path}`, {
      ...init,
      headers,
      cache: "no-store",
    });
  } catch {
    throw new ApiError(0, "network_error", "We couldn't reach Lunestay.");
  }

  return handleResponse<T>(response);
}

/**
 * getCurrentUser returns the signed-in user, or null when nobody is signed
 * in. A missing or stale cookie is an ordinary state, not an error.
 */
export async function getCurrentUser(): Promise<User | null> {
  const store = await cookies();
  if (!store.get(SESSION_COOKIE)) {
    return null;
  }

  try {
    return await serverFetch<User>("/me");
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return null;
    }
    // A broken API should not blank the page; render as a signed-out visitor.
    return null;
  }
}

/** getPublicProfile returns a visitor-facing profile, or null if there is none. */
export async function getPublicProfile(id: string): Promise<PublicProfile | null> {
  try {
    return await serverFetch<PublicProfile>(`/users/${encodeURIComponent(id)}`);
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      return null;
    }
    throw error;
  }
}
