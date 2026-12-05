import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { getPublicProfile } from "@/lib/session";
import { formatJoined, initialsOf } from "@/lib/utils";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  const profile = await getPublicProfile(id);
  return { title: profile ? `${profile.first_name} · Lunestay` : "Not found · Lunestay" };
}

export default async function PublicProfilePage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const profile = await getPublicProfile(id);
  // A suspended account 404s too, so it is indistinguishable from one that
  // never existed.
  if (!profile) notFound();

  return (
    <article className="flex flex-col gap-6">
      <header className="flex items-center gap-4">
        <Avatar className="size-16">
          {profile.avatar_url ? <AvatarImage src={profile.avatar_url} alt="" /> : null}
          <AvatarFallback className="text-lg">
            {initialsOf(profile.first_name)}
          </AvatarFallback>
        </Avatar>

        <div className="flex flex-col gap-1">
          <div className="flex items-center gap-2">
            <h1 className="text-2xl font-semibold tracking-tight">{profile.first_name}</h1>
            {profile.is_host ? (
              <span className="rounded-full bg-muted px-2.5 py-0.5 text-xs font-medium">
                Host
              </span>
            ) : null}
          </div>
          <p className="text-sm text-muted-foreground">
            Joined {formatJoined(profile.joined_at)}
          </p>
        </div>
      </header>

      {profile.bio ? (
        <p className="max-w-prose whitespace-pre-line">{profile.bio}</p>
      ) : (
        <p className="text-muted-foreground">
          {profile.first_name} hasn&apos;t written a bio yet.
        </p>
      )}
    </article>
  );
}
