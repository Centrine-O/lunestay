import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError, apiFetch } from "./api";

afterEach(() => {
  vi.unstubAllGlobals();
});

/** jsonResponse builds a fetch Response the way the API would send one. */
function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
}

describe("apiFetch", () => {
  it("returns the parsed body on success", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse(200, { id: 1, email: "ann@example.com" })),
    );

    await expect(apiFetch("/me")).resolves.toEqual({
      id: 1,
      email: "ann@example.com",
    });
  });

  it("calls the API under /api/v1 and sends same-origin credentials", async () => {
    const fetchMock = vi.fn(async () => jsonResponse(200, {}));
    vi.stubGlobal("fetch", fetchMock);

    await apiFetch("/auth/providers");

    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("/api/v1/auth/providers");
    expect(init.credentials).toBe("same-origin");
  });

  it("throws an ApiError carrying the envelope's code and fields", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse(400, {
          error: {
            code: "validation_failed",
            message: "Some fields need attention.",
            fields: { email: "required" },
          },
        }),
      ),
    );

    const error = await apiFetch("/auth/signup", { method: "POST" }).catch(
      (caught: unknown) => caught,
    );

    expect(error).toBeInstanceOf(ApiError);
    const apiError = error as ApiError;
    expect(apiError.status).toBe(400);
    expect(apiError.code).toBe("validation_failed");
    expect(apiError.fields?.email).toBe("required");
  });

  // A proxy or crashed upstream answers with HTML, not our envelope. That
  // must still surface as an ApiError rather than a JSON parse crash.
  it("reports a non-JSON failure as network_error", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response("<html>502 Bad Gateway</html>", {
            status: 502,
            headers: { "content-type": "text/html" },
          }),
      ),
    );

    const error = await apiFetch("/me").catch((caught: unknown) => caught);

    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).code).toBe("network_error");
    expect((error as ApiError).status).toBe(502);
  });

  it("reports a failed connection as network_error", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new TypeError("Failed to fetch");
      }),
    );

    const error = await apiFetch("/me").catch((caught: unknown) => caught);

    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).code).toBe("network_error");
  });

  it("returns undefined for a 204 with no body", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(null, { status: 204 })));

    await expect(apiFetch("/auth/logout", { method: "POST" })).resolves.toBeUndefined();
  });

  it("sends a JSON content type when given a body", async () => {
    const fetchMock = vi.fn(async () => jsonResponse(200, {}));
    vi.stubGlobal("fetch", fetchMock);

    await apiFetch("/auth/login", {
      method: "POST",
      body: JSON.stringify({ email: "ann@example.com" }),
    });

    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(new Headers(init.headers).get("content-type")).toBe("application/json");
  });
});
