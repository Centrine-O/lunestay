import * as React from "react";

import { cn } from "@/lib/utils";

/**
 * A native select.
 *
 * Deliberately not a Radix listbox: a host on a mid-range Android phone gets
 * their own system picker, which is faster, works without JavaScript having
 * hydrated, and is already accessible.
 */
export function Select({
  className,
  ...props
}: React.SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select
      className={cn(
        "flex h-10 w-full rounded-lg border border-border bg-background px-3 py-2 text-sm",
        "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
        "disabled:cursor-not-allowed disabled:opacity-50",
        "aria-[invalid=true]:border-destructive",
        className,
      )}
      {...props}
    />
  );
}
