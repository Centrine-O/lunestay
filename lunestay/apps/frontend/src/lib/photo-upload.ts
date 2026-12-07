/**
 * The limits the API enforces, repeated here as a courtesy.
 *
 * These checks are not the control: the server sniffs the bytes and counts
 * what it reads, because a browser's `File.type` comes from the file name and
 * a client can send whatever it likes. The point of checking here is to spare
 * a host on a mobile connection from uploading eleven megabytes to be told no.
 */

export const MAX_PHOTO_BYTES = 10 * 1024 * 1024;
export const MAX_PHOTOS = 20;

const ACCEPTED = new Set(["image/jpeg", "image/png", "image/webp"]);

/** The `accept` attribute for the file input. */
export const PHOTO_ACCEPT = "image/jpeg,image/png,image/webp";

/**
 * checkPhotoFile returns a message to show, or null when the file is fine.
 *
 * `alreadyHave` is how many photos the listing holds, so the twenty-first is
 * refused before it is sent rather than after.
 */
/** One chosen file and what is wrong with it, or null when nothing is. */
export type PhotoPlan = { file: File; problem: string | null };

/**
 * planPhotoUpload decides a whole selection at once, counting the photos it
 * is about to send as it goes.
 *
 * Checking each file against the count the listing started with is what goes
 * wrong otherwise: a listing holding eighteen and a host choosing five would
 * pass all five, send all five, and leave the server to refuse three with a
 * message about the upload rather than about the limit. A file refused for
 * its size or format costs no slot, because it is never sent.
 */
export function planPhotoUpload(files: File[], alreadyHave: number): PhotoPlan[] {
  let willHave = alreadyHave;
  return files.map((file) => {
    const problem = checkPhotoFile(file, willHave);
    if (problem === null) willHave += 1;
    return { file, problem };
  });
}

export function checkPhotoFile(file: File, alreadyHave: number): string | null {
  if (alreadyHave >= MAX_PHOTOS) {
    return `A listing can have ${MAX_PHOTOS} photos at most.`;
  }
  if (!ACCEPTED.has(file.type)) {
    return "Photos must be JPEG, PNG or WebP.";
  }
  if (file.size > MAX_PHOTO_BYTES) {
    return "That photo is larger than 10 MB.";
  }
  return null;
}
