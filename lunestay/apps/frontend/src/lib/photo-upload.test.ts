import { describe, expect, it } from "vitest";

import {
  MAX_PHOTO_BYTES,
  MAX_PHOTOS,
  checkPhotoFile,
  planPhotoUpload,
} from "./photo-upload";

/** A stand-in for the File the browser hands us. */
function file(type: string, size: number) {
  return { type, size } as File;
}

describe("checkPhotoFile", () => {
  it("accepts the formats the API accepts", () => {
    for (const type of ["image/jpeg", "image/png", "image/webp"]) {
      expect(checkPhotoFile(file(type, 1024), 0)).toBeNull();
    }
  });

  // The server enforces this on the bytes it reads; this is the courtesy that
  // stops an 11 MB upload crossing a Kenyan mobile connection to be refused.
  it("rejects a file over the size limit", () => {
    expect(checkPhotoFile(file("image/png", MAX_PHOTO_BYTES + 1), 0)).toBe(
      "That photo is larger than 10 MB.",
    );
  });

  it("accepts a file exactly at the limit", () => {
    expect(checkPhotoFile(file("image/jpeg", MAX_PHOTO_BYTES), 0)).toBeNull();
  });

  it("rejects a format the API would refuse", () => {
    expect(checkPhotoFile(file("application/pdf", 1024), 0)).toBe(
      "Photos must be JPEG, PNG or WebP.",
    );
    expect(checkPhotoFile(file("text/html", 1024), 0)).toBe(
      "Photos must be JPEG, PNG or WebP.",
    );
  });

  it("refuses one past the per-listing limit", () => {
    expect(checkPhotoFile(file("image/png", 1024), MAX_PHOTOS - 1)).toBeNull();
    expect(checkPhotoFile(file("image/png", 1024), MAX_PHOTOS)).toBe(
      "A listing can have 20 photos at most.",
    );
  });
});

describe("planPhotoUpload", () => {
  const png = () => file("image/png", 1000);

  it("counts the photos it is about to send, not only the ones already there", () => {
    // Eighteen held and five chosen: two fit, three do not. Checking every
    // file against the original eighteen would send all five and leave the
    // server to refuse three of them.
    const plan = planPhotoUpload([png(), png(), png(), png(), png()], MAX_PHOTOS - 2);

    expect(plan.map((p) => p.problem === null)).toEqual([true, true, false, false, false]);
    expect(plan[2].problem).toContain(`${MAX_PHOTOS} photos at most`);
  });

  it("lets a full set through when there is room for all of it", () => {
    const plan = planPhotoUpload([png(), png(), png()], 0);
    expect(plan.every((p) => p.problem === null)).toBe(true);
  });

  it("does not spend a slot on a file it refuses for another reason", () => {
    // The oversized one is never sent, so it must not push the last photo
    // past the limit.
    const plan = planPhotoUpload(
      [file("image/png", MAX_PHOTO_BYTES + 1), png()],
      MAX_PHOTOS - 1,
    );

    expect(plan[0].problem).toContain("larger than 10 MB");
    expect(plan[1].problem).toBeNull();
  });

  it("refuses everything when the listing is already full", () => {
    const plan = planPhotoUpload([png(), png()], MAX_PHOTOS);
    expect(plan.every((p) => p.problem !== null)).toBe(true);
  });
});
