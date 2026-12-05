/**
 * KES, in two shapes.
 *
 * The database and the API carry integer cents, because Paystack charges in
 * the currency's smallest unit and integers cannot drift the way decimals can.
 * Hosts think in whole shillings. These two functions are the only place the
 * difference lives.
 */

/** A whole number, optionally with the separators people type. */
const WHOLE_NUMBER = /^\d+$/;

/**
 * shillingsToCents reads what a host typed. It returns null for anything that
 * is not a usable amount, so a caller never has to guess whether 0 means
 * "free" or "they haven't finished typing".
 */
export function shillingsToCents(value: string): number | null {
  // Commas and spaces are how people write thousands; they are not an error.
  const cleaned = value.replace(/[,\s]/g, "");
  if (!WHOLE_NUMBER.test(cleaned)) return null;

  const shillings = Number(cleaned);
  if (!Number.isSafeInteger(shillings) || shillings <= 0) return null;

  return shillings * 100;
}

/**
 * centsToShillings formats an amount for an input or a price.
 *
 * An absent amount renders as an empty string rather than "0": a field a host
 * has not reached should look like a question, not like an answer of zero.
 */
export function centsToShillings(cents: number | null | undefined): string {
  if (cents === null || cents === undefined) return "";
  return Math.round(cents / 100).toLocaleString("en-KE");
}

/** formatKES renders an amount the way it is shown to a person. */
export function formatKES(cents: number | null | undefined): string {
  if (cents === null || cents === undefined) return "";
  return `KES ${centsToShillings(cents)}`;
}
