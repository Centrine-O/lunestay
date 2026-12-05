import { describe, expect, it } from "vitest";

import { centsToShillings, shillingsToCents } from "./money";

describe("shillingsToCents", () => {
  it("converts whole shillings", () => {
    expect(shillingsToCents("1500")).toBe(150000);
  });

  it("accepts the thousands separators people actually type", () => {
    expect(shillingsToCents("1,500")).toBe(150000);
    expect(shillingsToCents(" 12 000 ")).toBe(1200000);
  });

  // Zero is an unfinished form, not a free night. The API refuses it too.
  it("rejects zero and negatives", () => {
    expect(shillingsToCents("0")).toBeNull();
    expect(shillingsToCents("-5")).toBeNull();
  });

  it("rejects what isn't a number", () => {
    expect(shillingsToCents("")).toBeNull();
    expect(shillingsToCents("abc")).toBeNull();
    expect(shillingsToCents("1.5.0")).toBeNull();
  });

  // KES is entered whole. Cents exist in the database because Paystack wants
  // them, not because a host should type them.
  it("rejects decimals", () => {
    expect(shillingsToCents("12.5")).toBeNull();
  });
});

describe("centsToShillings", () => {
  it("formats with thousands separators", () => {
    expect(centsToShillings(150000)).toBe("1,500");
    expect(centsToShillings(100)).toBe("1");
  });

  // An unanswered price is not zero: the field shows empty, so the host sees
  // a question rather than an answer they did not give.
  it("renders an absent amount as nothing at all", () => {
    expect(centsToShillings(null)).toBe("");
    expect(centsToShillings(undefined)).toBe("");
  });

  it("renders a real zero as zero", () => {
    expect(centsToShillings(0)).toBe("0");
  });
});
