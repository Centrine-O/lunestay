import { describe, expect, it } from "vitest";

import { safeNext } from "./url";

describe("safeNext", () => {
  it("keeps an ordinary in-site path", () => {
    expect(safeNext("/account")).toBe("/account");
    expect(safeNext("/users/42?tab=reviews")).toBe("/users/42?tab=reviews");
  });

  it("falls back home when there is nothing to go back to", () => {
    expect(safeNext(undefined)).toBe("/");
    expect(safeNext("")).toBe("/");
  });

  it("refuses to send anyone to another site", () => {
    // Each of these is a path to a *different* origin once a browser is done
    // with it, which is how a login page becomes a phishing redirect.
    for (const hostile of [
      "//evil.example",
      "/\\evil.example", // Chrome normalises the backslash to a slash
      "/\\/evil.example",
      "https://evil.example",
      "http://evil.example",
      "evil.example",
    ]) {
      expect(safeNext(hostile), `safeNext(${JSON.stringify(hostile)})`).toBe("/");
    }
  });
});
