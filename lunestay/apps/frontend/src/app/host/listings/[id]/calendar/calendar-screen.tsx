"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { toast } from "sonner";

import { apiFetch, type Listing } from "@/lib/api";
import { monthRange, nextMonth, previousMonth } from "@/lib/calendar";
import { Button } from "@/components/ui/button";

import { CalendarGrid } from "./calendar-grid";

export function CalendarScreen({ listing }: { listing: Listing }) {
  const today = new Date();
  const [{ year, month }, setMonth] = useState({
    year: today.getFullYear(),
    month: today.getMonth() + 1,
  });
  const [blocked, setBlocked] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);

  // Each month is loaded as it is opened. `stale` drops the answer to a month
  // the host has already paged away from, which would otherwise arrive last
  // and overwrite the month on screen.
  useEffect(() => {
    let stale = false;
    const { from, to } = monthRange(year, month);

    apiFetch<{ dates: string[] }>(
      `/listings/${listing.id}/blocked-dates?from=${from}&to=${to}`,
    )
      .then(({ dates }) => {
        if (!stale) setBlocked(new Set(dates));
      })
      .catch(() => {
        if (!stale) toast.error("We couldn't load this month. Please try again.");
      });

    return () => {
      stale = true;
    };
  }, [listing.id, year, month]);

  async function toggle(date: string, nowBlocked: boolean) {
    // Show the change at once; the request follows. A tap that waits for the
    // network feels broken on a slow connection.
    setBlocked((current) => {
      const next = new Set(current);
      if (nowBlocked) next.add(date);
      else next.delete(date);
      return next;
    });

    setBusy(true);
    try {
      await apiFetch(`/listings/${listing.id}/blocked-dates`, {
        method: "PUT",
        body: JSON.stringify(
          nowBlocked ? { block: [date] } : { unblock: [date] },
        ),
      });
    } catch {
      toast.error("We couldn't save that. Please try again.");
      // Put it back the way it was, rather than leaving a lie on screen.
      setBlocked((current) => {
        const next = new Set(current);
        if (nowBlocked) next.delete(date);
        else next.add(date);
        return next;
      });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto flex max-w-xl flex-col gap-6">
      <div className="flex flex-col gap-1">
        <Link
          href={`/host/listings/${listing.id}`}
          className="text-sm text-muted-foreground underline underline-offset-4"
        >
          ← {listing.title ?? "Untitled listing"}
        </Link>
        <h1 className="text-2xl font-semibold tracking-tight">Availability</h1>
        <p className="text-muted-foreground">
          Tap a date to block it. Blocked dates can&apos;t be booked.
        </p>
      </div>

      <div className="flex items-center justify-between">
        <Button
          variant="outline"
          onClick={() => setMonth(previousMonth(year, month))}
          aria-label="Previous month"
        >
          ←
        </Button>
        <span className="font-medium">
          {new Date(year, month - 1, 1).toLocaleDateString("en-KE", {
            month: "long",
            year: "numeric",
          })}
        </span>
        <Button
          variant="outline"
          onClick={() => setMonth(nextMonth(year, month))}
          aria-label="Next month"
        >
          →
        </Button>
      </div>

      <CalendarGrid
        year={year}
        month={month}
        blocked={blocked}
        today={today}
        busy={busy}
        onToggle={toggle}
      />
    </div>
  );
}
