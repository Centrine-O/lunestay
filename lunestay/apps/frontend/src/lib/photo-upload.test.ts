import { describe, expect, it } from "vitest";

import { MAX_PHOTO_BYTES, MAX_PHOTOS, checkPhotoFile } from "./photo-upload";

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
