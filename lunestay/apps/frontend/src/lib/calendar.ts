/**
 * The month grid, as data.
 *
 * A calendar is about days, not instants. Everything here works in whole
 * local days and formats them as `YYYY-MM-DD`, which is what the API takes:
 * a date that went through a timezone would block the wrong day for a host in
 * Nairobi, and phase 4 would inherit the bug as a booking off by one.
 */

export type CalendarDay = {
  /** `YYYY-MM-DD`. */
  date: string;
  dayOfMonth: number;
  blocked: boolean;
  /** Past days are shown, so the month reads as a month, but cannot be toggled. */
  past: boolean;
};

export type CalendarMonth = {
  year: number;
  month: number;
  label: string;
  /** Empty cells before the 1st, under a Monday-first week. */
  leadingBlanks: number;
  days: CalendarDay[];
};

const MONTH_NAMES = [
  "January", "February", "March", "April", "May", "June",
  "July", "August", "September", "October", "November", "December",
];

/** toISODate formats a local date, with no timezone conversion. */
export function toISODate(date: Date): string {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

/** daysInMonth, with month 1-based. */
export function daysInMonth(year: number, month: number): number {
  return new Date(year, month, 0).getDate();
}

/** buildMonth lays out one month for the grid. */
export function buildMonth(
  year: number,
  month: number,
  { blocked, today }: { blocked: Set<string>; today: Date },
): CalendarMonth {
  const total = daysInMonth(year, month);
  const todayISO = toISODate(today);

  // getDay() is Sunday-first; the grid is Monday-first, which is how a week
  // is read in Kenya.
  const firstWeekday = new Date(year, month - 1, 1).getDay();
  const leadingBlanks = (firstWeekday + 6) % 7;

  const days: CalendarDay[] = [];
  for (let dayOfMonth = 1; dayOfMonth <= total; dayOfMonth += 1) {
    const date = toISODate(new Date(year, month - 1, dayOfMonth));
    days.push({
      date,
      dayOfMonth,
      blocked: blocked.has(date),
      // String comparison is safe for this format, and avoids building a
      // second Date just to compare it.
      past: date < todayISO,
    });
  }

  return {
    year,
    month,
    label: `${MONTH_NAMES[month - 1]} ${year}`,
    leadingBlanks,
    days,
  };
}

/** monthRange is what to ask the API for, both ends included. */
export function monthRange(year: number, month: number): { from: string; to: string } {
  return {
    from: toISODate(new Date(year, month - 1, 1)),
    to: toISODate(new Date(year, month - 1, daysInMonth(year, month))),
  };
}

export function nextMonth(year: number, month: number): { year: number; month: number } {
  return month === 12 ? { year: year + 1, month: 1 } : { year, month: month + 1 };
}

export function previousMonth(year: number, month: number): { year: number; month: number } {
  return month === 1 ? { year: year - 1, month: 12 } : { year, month: month - 1 };
}
