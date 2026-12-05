/**
 * The arithmetic behind the plus/minus counters in the listing editor.
 *
 * It lives here rather than in the component because the interesting parts —
 * what the first tap means, and how halves behave — are worth a test, and
 * this project's test runner has no DOM.
 */

export type CounterBounds = { min: number; max: number; step: number };

/**
 * stepUp answers an unanswered counter with its minimum, and otherwise adds
 * one step. The first tap on a fresh draft should say "1 guest", not "2".
 */
export function stepUp(value: number | null, { min, max, step }: CounterBounds): number {
  if (value === null) return min;
  return round(Math.min(max, value + step), step);
}

/** stepDown is the same in reverse, and never goes below the minimum. */
export function stepDown(value: number | null, { min, max, step }: CounterBounds): number {
  if (value === null) return min;
  return round(Math.max(min, Math.min(max, value - step)), step);
}

/**
 * round keeps halves exact. 2.5 + 0.5 is 3 in arithmetic and
 * 3.0000000000000004 in binary floating point, and the second one would reach
 * the database.
 */
function round(value: number, step: number): number {
  const places = step < 1 ? 1 : 0;
  return Number(value.toFixed(places));
}
