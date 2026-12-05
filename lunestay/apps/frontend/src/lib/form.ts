import type { FieldValues, Path, UseFormSetError } from "react-hook-form";

import { ApiError } from "./api";

/**
 * applyApiError puts the API's per-field messages onto the matching inputs
 * and returns whatever is left over for a banner.
 *
 * The API is the authority on validity, so its wording wins over the local
 * schema's whenever the two disagree.
 */
export function applyApiError<T extends FieldValues>(
  error: unknown,
  setError: UseFormSetError<T>,
): string {
  if (!(error instanceof ApiError)) {
    return "Something went wrong. Please try again.";
  }

  if (error.fields) {
    let matched = false;
    for (const [field, message] of Object.entries(error.fields)) {
      setError(field as Path<T>, { type: "server", message });
      matched = true;
    }
    if (matched) return "";
  }

  return error.message;
}

/** errorMessages turns the API's codes into something worth reading. */
export const errorMessages: Record<string, string> = {
  oauth_state: "That sign-in attempt expired. Please try again.",
  google_denied: "The Google sign-in was cancelled.",
  google_exchange: "We couldn't complete the Google sign-in. Please try again.",
  google_email_unverified:
    "Google hasn't verified that email address, so we can't use it to sign in.",
  google_disabled: "Google sign-in isn't available right now.",
  account_suspended: "This account has been suspended. Please contact support.",
  invalid_credentials: "That email and password don't match an account.",
  rate_limited: "Too many attempts. Please wait a little and try again.",
  internal_error: "Something went wrong on our side. Please try again.",
};

/** messageForCode reads a ?error= code from a redirect. */
export function messageForCode(code: string | undefined): string {
  if (!code) return "";
  return errorMessages[code] ?? "Something went wrong. Please try again.";
}
