/**
 * safeNext keeps a post-login redirect on this site.
 *
 * The browser, not this function, decides what a string resolves to, and it is
 * more forgiving than it looks: Chrome normalises a backslash to a slash in an
 * http(s) URL, so "/\evil.example" navigates to http://evil.example. Anything
 * that parses as having a scheme or a host is refused, and so is anything that
 * begins with two separators in any combination.
 *
 * This mirrors the API's own guard on the Google sign-in `next` parameter;
 * the two must agree, because the same value is handed to both.
 */
export function safeNext(next: string | undefined | null): string {
  if (!next || !next.startsWith("/")) return "/";
  if (next.startsWith("//") || next.startsWith("/\\")) return "/";

  // A base is required to parse a relative path. If the result points
  // anywhere but that base's origin, it is not a path on this site.
  try {
    const base = "http://lunestay.invalid";
    const url = new URL(next, base);
    if (url.origin !== base) return "/";
  } catch {
    return "/";
  }
  return next;
}
