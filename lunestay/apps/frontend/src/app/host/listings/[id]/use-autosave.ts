"use client";

import { useCallback, useEffect, useMemo, useState } from "react";

import { apiFetch, type Listing } from "@/lib/api";
import { createAutosaver, type SaveStatus } from "@/lib/autosave";

/**
 * useAutosave wires the autosaver to a listing's PATCH endpoint.
 *
 * All the behaviour worth testing lives in createAutosaver, which has no React
 * in it — coalescing keystrokes, never overlapping two requests, keeping an
 * edit that failed to send. This is the wiring.
 *
 * `onSaved` must be stable across renders: the autosaver is built once per
 * listing, and rebuilding it would drop whatever patch was pending. A
 * `useState` setter is stable, which is what the editor passes.
 */
export function useAutosave(
  listingId: number,
  onSaved: (listing: Listing) => void,
) {
  const [status, setStatus] = useState<SaveStatus>("idle");

  const autosaver = useMemo(
    () =>
      createAutosaver<Partial<Listing>>({
        save: async (patch) => {
          const updated = await apiFetch<Listing>(`/listings/${listingId}`, {
            method: "PATCH",
            body: JSON.stringify(patch),
          });
          onSaved(updated);
        },
        onStatus: setStatus,
      }),
    // onSaved is required to be stable; see the doc comment.
    [listingId, onSaved],
  );

  useEffect(() => {
    // Leaving with an edit pending should send it, not lose it.
    return () => {
      void autosaver.flush();
    };
  }, [autosaver]);

  const save = useCallback((patch: Partial<Listing>) => autosaver.change(patch), [autosaver]);
  const flush = useCallback(() => autosaver.flush(), [autosaver]);

  return { save, flush, status };
}
