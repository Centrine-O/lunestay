import { describe, expect, it } from "vitest";

import { centsToShillings, readMoneyField, shillingsToCents } from "./money";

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

describe("readMoneyField", () => {
  // Emptying an optional fee has to mean something. Sending nothing left the
  // field looking blank and saved while the old amount was still stored, so a
  // host who removed their cleaning fee found it back after a reload.
  it("reads an emptied optional field as zero", () => {
    expect(readMoneyField("", { allowZero: true })).toEqual({ cents: 0 });
    expect(readMoneyField("   ", { allowZero: true })).toEqual({ cents: 0 });
  });

  // A required amount has no zero to fall back to, and the publish gate is
  // what tells the host it is missing.
  it("reads an emptied required field as nothing to send", () => {
    expect(readMoneyField("", { allowZero: false })).toEqual({});
  });

  it("reads a typed amount as cents", () => {
    expect(readMoneyField("4500", { allowZero: false })).toEqual({ cents: 450000 });
    expect(readMoneyField("4,500", { allowZero: true })).toEqual({ cents: 450000 });
  });

  it("reads an explicit zero as zero where zero is allowed", () => {
    expect(readMoneyField("0", { allowZero: true })).toEqual({ cents: 0 });
  });

  // A half-typed or impossible number is said out loud and sent nowhere.
  it("reports what cannot be an amount", () => {
    expect(readMoneyField("4.5", { allowZero: true }).problem).toBeTruthy();
    expect(readMoneyField("-2", { allowZero: true }).problem).toBeTruthy();
    expect(readMoneyField("0", { allowZero: false }).problem).toBeTruthy();
    expect(readMoneyField("abc", { allowZero: false }).cents).toBeUndefined();
  });
});
