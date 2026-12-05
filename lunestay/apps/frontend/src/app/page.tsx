import Link from "next/link";

import { Button } from "@/components/ui/button";
import { getCurrentUser } from "@/lib/session";

export default async function Home() {
  const user = await getCurrentUser();

  return (
    <div className="flex flex-col gap-10">
      <section className="flex flex-col gap-4">
        <h1 className="text-4xl font-semibold tracking-tight text-balance">
          {user ? `Welcome back, ${user.first_name}.` : "Stay somewhere worth remembering."}
        </h1>
        <p className="max-w-prose text-muted-foreground">
          Lunestay is a place to find somewhere to stay across Kenya — and to host
          your own. Searching, booking and payments arrive in the phases ahead;
          for now you can create an account and set up your profile.
        </p>

        <div className="flex flex-wrap gap-3">
          {user ? (
            <Button asChild>
              <Link href="/account">Go to your account</Link>
            </Button>
          ) : (
            <>
              <Button asChild>
                <Link href="/signup">Create an account</Link>
              </Button>
              <Button asChild variant="outline">
                <Link href="/login">Log in</Link>
              </Button>
            </>
          )}
        </div>
      </section>

      <section className="grid gap-4 sm:grid-cols-3">
        {[
          { title: "Browse", body: "Search by place and dates. Coming in phase 3." },
          { title: "Book", body: "Pay in KES with M-Pesa or a card. Coming in phase 4." },
          { title: "Host", body: "List your place and manage its calendar. Coming in phase 2." },
        ].map((item) => (
          <div key={item.title} className="rounded-xl border border-border p-5">
            <h2 className="font-medium">{item.title}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{item.body}</p>
          </div>
        ))}
      </section>
    </div>
  );
}
