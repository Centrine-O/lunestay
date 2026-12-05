import { NextResponse, type NextRequest } from "next/server";

import { SESSION_COOKIE } from "@/lib/session";

/**
 * Sends signed-out visitors to the login page instead of letting them load an
 * account screen that would only fail.
 *
 * This is a convenience, not a security control: it checks only that a cookie
 * is present, never whether it is valid. Every real check lives in the API.
 */
export function proxy(request: NextRequest) {
  if (request.cookies.has(SESSION_COOKIE)) {
    return NextResponse.next();
  }

  const login = new URL("/login", request.url);
  login.searchParams.set("next", request.nextUrl.pathname);
  return NextResponse.redirect(login);
}

export const config = {
  matcher: ["/account"],
};
