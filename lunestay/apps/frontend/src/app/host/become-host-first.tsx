import Link from "next/link";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

/**
 * What someone sees at /host before they are a host.
 *
 * Creating a listing does not quietly make someone a host: that is a step they
 * take on purpose, on their account page. So this points at it rather than
 * doing it for them.
 */
export function BecomeHostFirst({ verified }: { verified: boolean }) {
  return (
    <Card className="mx-auto max-w-lg">
      <CardHeader>
        <CardTitle>Start hosting</CardTitle>
        <CardDescription>
          {verified
            ? "Become a host and you can list your first place."
            : "Verify your email address, then become a host to list your first place."}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <Button asChild>
          <Link href="/account">Go to your account</Link>
        </Button>
      </CardContent>
    </Card>
  );
}
