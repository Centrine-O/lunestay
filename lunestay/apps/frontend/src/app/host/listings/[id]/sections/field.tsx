"use client";

import { useId, type ReactNode } from "react";

import { Label } from "@/components/ui/label";

/** Field pairs a label with a control and an optional hint. */
export function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: (id: string) => ReactNode;
}) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      {children(id)}
      {hint ? <p className="text-sm text-muted-foreground">{hint}</p> : null}
    </div>
  );
}

/**
 * Counter is the plus/minus control the numeric fields use.
 *
 * A stepper rather than a number input: on a phone it is two taps, and it
 * cannot produce "4e2" the way a free-text number field can.
 */
export function Counter({
  label,
  value,
  min,
  max,
  onChange,
}: {
  label: string;
  value: number | null;
  min: number;
  max: number;
  onChange: (value: number) => void;
}) {
  const current = value ?? min;
  return (
    <div className="flex items-center justify-between border-b border-border py-3 last:border-b-0">
      <span className="text-sm">{label}</span>
      <span className="flex items-center gap-4">
        <button
          type="button"
          aria-label={`Fewer ${label.toLowerCase()}`}
          disabled={current <= min}
          onClick={() => onChange(current - 1)}
          className="flex h-8 w-8 items-center justify-center rounded-full border border-border disabled:opacity-40"
        >
          −
        </button>
        <span aria-live="polite" className="min-w-6 text-center text-sm font-medium">
          {value ?? "—"}
        </span>
        <button
          type="button"
          aria-label={`More ${label.toLowerCase()}`}
          disabled={current >= max}
          onClick={() => onChange(current + 1)}
          className="flex h-8 w-8 items-center justify-center rounded-full border border-border disabled:opacity-40"
        >
          +
        </button>
      </span>
    </div>
  );
}
