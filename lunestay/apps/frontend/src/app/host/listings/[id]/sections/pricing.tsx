"use client";

import { useState } from "react";

import type { Listing } from "@/lib/api";
import { centsToShillings, shillingsToCents } from "@/lib/money";
import { Input } from "@/components/ui/input";

import { Field } from "./field";

/** One money field: shillings in the box, cents on the wire. */
function MoneyField({
  label,
  hint,
  initial,
  allowZero,
  onCents,
}: {
  label: string;
  hint?: string;
  initial: number | null;
  allowZero?: boolean;
  onCents: (cents: number) => void;
}) {
  const [text, setText] = useState(centsToShillings(initial));
  const [problem, setProblem] = useState<string | undefined>();

  function handle(value: string) {
    setText(value);

    if (value.trim() === "") {
      setProblem(undefined);
      return;
    }
    if (allowZero && value.replace(/[,\s]/g, "") === "0") {
      setProblem(undefined);
      onCents(0);
      return;
    }

    const cents = shillingsToCents(value);
    if (cents === null) {
      // Say so, and send nothing: a half-typed number is not an edit yet.
      setProblem("Enter a whole number of shillings, above zero.");
      return;
    }
    setProblem(undefined);
    onCents(cents);
  }

  return (
    <Field label={label} hint={hint}>
      {(id) => (
        <>
          <div className="flex items-center gap-2">
            <span className="text-sm text-muted-foreground">KES</span>
            <Input
              id={id}
              inputMode="numeric"
              value={text}
              aria-invalid={problem !== undefined}
              placeholder="0"
              onChange={(e) => handle(e.target.value)}
            />
          </div>
          {problem ? (
            <p role="alert" className="text-sm text-destructive">
              {problem}
            </p>
          ) : null}
        </>
      )}
    </Field>
  );
}

export function PricingSection({
  listing,
  onChange,
}: {
  listing: Listing;
  onChange: (patch: Partial<Listing>) => void;
}) {
  return (
    <div className="flex flex-col gap-5">
      <MoneyField
        label="Price per night"
        hint="What a guest pays for one night."
        initial={listing.price_per_night_cents}
        onCents={(price_per_night_cents) => onChange({ price_per_night_cents })}
      />
      <MoneyField
        label="Cleaning fee"
        hint="Charged once per stay. Leave at zero if you don't charge one."
        initial={listing.cleaning_fee_cents}
        allowZero
        onCents={(cleaning_fee_cents) => onChange({ cleaning_fee_cents })}
      />
      <MoneyField
        label="Security deposit"
        hint="Held against damage. Leave at zero if you don't take one."
        initial={listing.security_deposit_cents}
        allowZero
        onCents={(security_deposit_cents) => onChange({ security_deposit_cents })}
      />
    </div>
  );
}
