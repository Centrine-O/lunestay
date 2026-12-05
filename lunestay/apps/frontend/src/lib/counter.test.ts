import { describe, expect, it } from "vitest";

import { stepDown, stepUp } from "./counter";

describe("the counter's steps", () => {
  // An unanswered counter shows a dash. The first tap should answer it with
  // the smallest real answer, not with one more than that: a host with one
  // guest had to press + then − to say so.
  it("answers an unanswered counter with its minimum", () => {
    expect(stepUp(null, { min: 1, max: 50, step: 1 })).toBe(1);
    expect(stepUp(null, { min: 0, max: 50, step: 1 })).toBe(0);
  });

  it("steps up and down from an answer", () => {
    expect(stepUp(3, { min: 1, max: 50, step: 1 })).toBe(4);
    expect(stepDown(3, { min: 1, max: 50, step: 1 })).toBe(2);
  });

  it("stops at the ends", () => {
    expect(stepUp(50, { min: 1, max: 50, step: 1 })).toBe(50);
    expect(stepDown(1, { min: 1, max: 50, step: 1 })).toBe(1);
  });

  // Half-bathrooms are real, and the API takes them.
  it("counts bathrooms in halves", () => {
    expect(stepUp(1, { min: 0.5, max: 50, step: 0.5 })).toBe(1.5);
    expect(stepDown(1.5, { min: 0.5, max: 50, step: 0.5 })).toBe(1);
    expect(stepUp(null, { min: 0.5, max: 50, step: 0.5 })).toBe(0.5);
    // Floating point must not turn 2.9 into 2.9000000000000004.
    expect(stepUp(2.5, { min: 0.5, max: 50, step: 0.5 })).toBe(3);
  });

  // A counter that is already below its minimum is being told to come up to it.
  it("brings a value below the minimum up to it", () => {
    expect(stepDown(null, { min: 1, max: 50, step: 1 })).toBe(1);
  });
});
