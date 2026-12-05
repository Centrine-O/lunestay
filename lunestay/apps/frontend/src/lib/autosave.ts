/**
 * Autosave, as a plain object with no React in it.
 *
 * The editor is one long page that saves as a host types. The rules that
 * matter are all about time and failure — coalescing keystrokes, never
 * overlapping two requests, keeping an edit that failed to send — and none of
 * them need a DOM to be true. Keeping them here means they can be tested
 * directly, and the hook in the editor is a thin wrapper.
 */

/** What the editor shows about saving. */
export type SaveStatus = "idle" | "pending" | "saving" | "saved" | "error";

export type AutosaveOptions<P extends object> = {
  /** Sends the accumulated patch. Rejecting means it did not arrive. */
  save: (patch: P) => Promise<unknown>;
  /** How long a pause in typing counts as "done typing". */
  delayMs?: number;
  onStatus?: (status: SaveStatus) => void;
};

export type Autosaver<P extends object> = {
  /** Records an edit and restarts the clock. */
  change: (patch: Partial<P>) => void;
  /** Sends whatever is pending now, if anything. */
  flush: () => Promise<void>;
  /** Drops any timer. Pending edits stay pending. */
  cancel: () => void;
  status: () => SaveStatus;
};

export const DEFAULT_AUTOSAVE_DELAY_MS = 800;

export function createAutosaver<P extends object>(options: AutosaveOptions<P>): Autosaver<P> {
  const delayMs = options.delayMs ?? DEFAULT_AUTOSAVE_DELAY_MS;

  let pending: Partial<P> = {};
  let timer: ReturnType<typeof setTimeout> | undefined;
  let inFlight = false;
  let status: SaveStatus = "idle";

  function setStatus(next: SaveStatus) {
    status = next;
    options.onStatus?.(next);
  }

  function hasPending() {
    return Object.keys(pending).length > 0;
  }

  async function send() {
    timer = undefined;

    // One request at a time. Two in flight could land out of order and leave
    // the editor showing an older listing than the host last typed.
    if (inFlight || !hasPending()) return;

    const patch = pending;
    pending = {};
    inFlight = true;
    setStatus("saving");

    try {
      await options.save(patch as P);
      setStatus("saved");
    } catch {
      // The host typed this; a dropped connection is not their mistake. Put
      // it back at the front so the next edit carries it along.
      pending = { ...patch, ...pending };
      setStatus("error");
    } finally {
      inFlight = false;
    }

    // Anything that arrived while we were busy goes next.
    if (hasPending() && timer === undefined) {
      timer = setTimeout(() => void send(), delayMs);
      if (status !== "error") setStatus("pending");
    }
  }

  return {
    change(patch) {
      pending = { ...pending, ...patch };
      if (timer !== undefined) clearTimeout(timer);
      timer = setTimeout(() => void send(), delayMs);
      setStatus("pending");
    },

    async flush() {
      if (timer !== undefined) {
        clearTimeout(timer);
        timer = undefined;
      }
      await send();
    },

    cancel() {
      if (timer !== undefined) {
        clearTimeout(timer);
        timer = undefined;
      }
    },

    status: () => status,
  };
}
