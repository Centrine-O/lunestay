import { NextResponse, type NextRequest } from "next/server";

import { SESSION_COOKIE } from "@/lib/session";

/**
 * Headers that claim to say who the client is. Next proxies /api/* through to
 * the Go service and passes request headers along verbatim — it does not add
 * one of these itself, and it does not replace one the caller supplied. So a
 * browser can send `X-Forwarded-For: 1.2.3.4` and, in any deployment that
 * trusts this hop, choose which rate-limit bucket it lands in. Stripping them
 * here means a client-supplied value never survives the proxy: the API then
 * either sees a value a real reverse proxy in front of us wrote, or none.
 */
const CLIENT_ADDRESS_HEADERS = ["x-forwarded-for", "x-real-ip", "forwarded"];

/** stripSpoofableHeaders removes those headers from the proxied request. */
function stripSpoofableHeaders(request: NextRequest): NextResponse {
  const headers = new Headers(request.headers);
  for (const name of CLIENT_ADDRESS_HEADERS) headers.delete(name);
  return NextResponse.next({ request: { headers } });
}

/**
 * Sends signed-out visitors to the login page instead of letting them load an
 * account screen that would only fail, and sanitises what the API is told
 * about where a request came from.
 *
 * The redirect is a convenience, not a security control: it checks only that
 * a cookie is present, never whether it is valid. Every real check lives in
 * the API.
 */
export function proxy(request: NextRequest) {
  if (request.nextUrl.pathname.startsWith("/api/")) {
    return stripSpoofableHeaders(request);
  }

  if (request.cookies.has(SESSION_COOKIE)) {
    return NextResponse.next();
  }

  const login = new URL("/login", request.url);
  login.searchParams.set("next", request.nextUrl.pathname);
  return NextResponse.redirect(login);
}

export const config = {
  matcher: ["/account", "/host/:path*", "/host", "/api/:path*"],
};
