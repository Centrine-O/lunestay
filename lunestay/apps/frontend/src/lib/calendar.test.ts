import { describe, expect, it } from "vitest";

import { buildMonth, monthRange, nextMonth, previousMonth, toISODate } from "./calendar";

describe("buildMonth", () => {
  // March 2027 starts on a Monday and has 31 days.
  it("lays the month out under a Monday-first week", () => {
    const month = buildMonth(2027, 3, { blocked: new Set(), today: new Date("2027-03-15") });

    expect(month.label).toBe("March 2027");
    expect(month.days).toHaveLength(31);
    expect(month.leadingBlanks).toBe(0);
    expect(month.days[0].date).toBe("2027-03-01");
    expect(month.days[30].date).toBe("2027-03-31");
  });

  // August 2027 starts on a Sunday, which is six blanks from Monday.
  it("pads the first week so days land under the right weekday", () => {
    const month = buildMonth(2027, 8, { blocked: new Set(), today: new Date("2027-08-01") });
    expect(month.leadingBlanks).toBe(6);
  });

  it("marks the dates that are blocked", () => {
    const month = buildMonth(2027, 3, {
      blocked: new Set(["2027-03-14", "2027-03-15"]),
      today: new Date("2027-03-01"),
    });

    expect(month.days[13].blocked).toBe(true);
    expect(month.days[14].blocked).toBe(true);
    expect(month.days[15].blocked).toBe(false);
  });

  // A host cannot un-rent yesterday. Past days are shown, so the month still
  // reads as a month, but they cannot be toggled.
  it("marks past days as not selectable", () => {
    const month = buildMonth(2027, 3, { blocked: new Set(), today: new Date("2027-03-10") });

    expect(month.days[8].past).toBe(true);
    expect(month.days[9].past).toBe(false);
    expect(month.days[10].past).toBe(false);
  });

  it("handles a leap day", () => {
    const month = buildMonth(2028, 2, { blocked: new Set(), today: new Date("2028-02-01") });
    expect(month.days).toHaveLength(29);
    expect(month.days[28].date).toBe("2028-02-29");
  });
});

describe("monthRange", () => {
  it("spans the whole month, both ends included", () => {
    expect(monthRange(2027, 3)).toEqual({ from: "2027-03-01", to: "2027-03-31" });
    expect(monthRange(2028, 2)).toEqual({ from: "2028-02-01", to: "2028-02-29" });
  });
});

describe("month stepping", () => {
  it("rolls over the year", () => {
    expect(nextMonth(2027, 12)).toEqual({ year: 2028, month: 1 });
    expect(previousMonth(2027, 1)).toEqual({ year: 2026, month: 12 });
  });

  it("steps within a year", () => {
    expect(nextMonth(2027, 3)).toEqual({ year: 2027, month: 4 });
    expect(previousMonth(2027, 3)).toEqual({ year: 2027, month: 2 });
  });
});

describe("toISODate", () => {
  // The API takes plain days. A timezone offset here would block the wrong
  // date for a host in Nairobi, which is UTC+3.
  it("formats a local date without shifting it", () => {
    expect(toISODate(new Date(2027, 2, 14))).toBe("2027-03-14");
    expect(toISODate(new Date(2027, 0, 1))).toBe("2027-01-01");
  });
});
