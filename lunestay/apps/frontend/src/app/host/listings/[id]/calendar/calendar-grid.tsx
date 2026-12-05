"use client";

import { buildMonth } from "@/lib/calendar";

const WEEKDAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

/**
 * One month, as a grid of days a host can tap to block and unblock.
 *
 * It renders what it is given and reports taps; loading and saving live in the
 * page. Past days are shown but not selectable — a host cannot un-rent
 * yesterday.
 */
export function CalendarGrid({
  year,
  month,
  blocked,
  today,
  busy,
  onToggle,
}: {
  year: number;
  month: number;
  blocked: Set<string>;
  today: Date;
  busy?: boolean;
  onToggle: (date: string, nowBlocked: boolean) => void;
}) {
  const grid = buildMonth(year, month, { blocked, today });

  return (
    <div className="flex flex-col gap-3">
      <div className="grid grid-cols-7 gap-1 text-center text-xs text-muted-foreground">
        {WEEKDAYS.map((day) => (
          <span key={day}>{day}</span>
        ))}
      </div>

      <div className="grid grid-cols-7 gap-1">
        {Array.from({ length: grid.leadingBlanks }, (_, i) => (
          <span key={`blank-${i}`} aria-hidden="true" />
        ))}

        {grid.days.map((day) => (
          <button
            key={day.date}
            type="button"
            disabled={day.past || busy}
            aria-pressed={day.blocked}
            aria-label={`${day.date}${day.blocked ? ", blocked" : ", available"}`}
            onClick={() => onToggle(day.date, !day.blocked)}
            className={[
              "flex aspect-square items-center justify-center rounded-lg border text-sm transition-colors",
              day.past
                ? "cursor-not-allowed border-transparent text-muted-foreground/40"
                : day.blocked
                  ? "border-transparent bg-foreground text-background line-through"
                  : "border-border hover:bg-muted",
            ].join(" ")}
          >
            {day.dayOfMonth}
          </button>
        ))}
      </div>
    </div>
  );
}
