import { beforeEach, describe, expect, it, vi } from "vitest";

import { createAutosaver } from "./autosave";

type Patch = Record<string, unknown>;

describe("createAutosaver", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  it("coalesces rapid edits into one request", async () => {
    const sent: Patch[] = [];
    const save = vi.fn(async (patch: Patch) => {
      sent.push(patch);
    });
    const autosaver = createAutosaver({ save, delayMs: 800 });

    autosaver.change({ title: "Quiet" });
    autosaver.change({ description: "A calm place." });
    autosaver.change({ beds: 3 });

    await vi.advanceTimersByTimeAsync(800);

    expect(save).toHaveBeenCalledTimes(1);
    expect(sent[0]).toEqual({ title: "Quiet", description: "A calm place.", beds: 3 });
  });

  it("keeps only the latest value for a field", async () => {
    const sent: Patch[] = [];
    const save = vi.fn(async (patch: Patch) => {
      sent.push(patch);
    });
    const autosaver = createAutosaver({ save, delayMs: 800 });

    autosaver.change({ title: "Quiet" });
    autosaver.change({ title: "Quiet garden cottage" });

    await vi.advanceTimersByTimeAsync(800);

    expect(save).toHaveBeenCalledTimes(1);
    expect(sent[0]).toEqual({ title: "Quiet garden cottage" });
  });

  it("waits for a pause before sending", async () => {
    const save = vi.fn(async () => {});
    const autosaver = createAutosaver({ save, delayMs: 800 });

    autosaver.change({ title: "Q" });
    await vi.advanceTimersByTimeAsync(400);
    autosaver.change({ title: "Qu" });
    await vi.advanceTimersByTimeAsync(400);

    // The second keystroke restarted the clock, so nothing has gone yet.
    expect(save).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(400);
    expect(save).toHaveBeenCalledTimes(1);
  });

  it("reports status as it goes", async () => {
    const statuses: string[] = [];
    const save = vi.fn(async () => {});
    const autosaver = createAutosaver({
      save,
      delayMs: 800,
      onStatus: (status) => statuses.push(status),
    });

    expect(autosaver.status()).toBe("idle");
    autosaver.change({ title: "Quiet" });
    await vi.advanceTimersByTimeAsync(800);

    expect(statuses).toEqual(["pending", "saving", "saved"]);
  });

  // A failed save must not throw the edit away: the host typed it, and a
  // dropped connection is not their mistake.
  it("surfaces a failure and keeps the edit", async () => {
    const save = vi
      .fn<(patch: Patch) => Promise<void>>()
      .mockRejectedValueOnce(new Error("offline"))
      .mockResolvedValueOnce(undefined);
    const autosaver = createAutosaver({ save, delayMs: 800 });

    autosaver.change({ title: "Quiet" });
    await vi.advanceTimersByTimeAsync(800);

    expect(autosaver.status()).toBe("error");

    // The next edit carries the failed one along with it.
    autosaver.change({ beds: 3 });
    await vi.advanceTimersByTimeAsync(800);

    expect(save).toHaveBeenCalledTimes(2);
    expect(save.mock.calls[1][0]).toEqual({ title: "Quiet", beds: 3 });
    expect(autosaver.status()).toBe("saved");
  });

  // Two saves overlapping would race: the older response could land last and
  // leave the editor showing a stale listing.
  it("does not start a second save while one is in flight", async () => {
    let release: (() => void) | undefined;
    const save = vi.fn(
      (patch: Patch) =>
        new Promise<void>((resolve) => {
          void patch;
          release = resolve;
        }),
    );
    const autosaver = createAutosaver({ save, delayMs: 800 });

    autosaver.change({ title: "Quiet" });
    await vi.advanceTimersByTimeAsync(800);
    expect(save).toHaveBeenCalledTimes(1);

    autosaver.change({ beds: 3 });
    await vi.advanceTimersByTimeAsync(800);
    expect(save).toHaveBeenCalledTimes(1);

    release?.();
    await vi.advanceTimersByTimeAsync(800);
    expect(save).toHaveBeenCalledTimes(2);
    expect(save.mock.calls[1][0]).toEqual({ beds: 3 });
  });

  // Leaving the page with an edit pending should send it, not lose it.
  it("flushes what is pending on demand", async () => {
    const save = vi.fn(async () => {});
    const autosaver = createAutosaver({ save, delayMs: 800 });

    autosaver.change({ title: "Quiet" });
    await autosaver.flush();

    expect(save).toHaveBeenCalledTimes(1);
  });

  it("flushes nothing when nothing is pending", async () => {
    const save = vi.fn(async () => {});
    const autosaver = createAutosaver({ save, delayMs: 800 });

    await autosaver.flush();
    expect(save).not.toHaveBeenCalled();
  });
});
