"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { toast } from "sonner";

import { apiFetch, type User } from "@/lib/api";
import { applyApiError } from "@/lib/form";
import { profileSchema, type ProfileValues } from "@/lib/schemas";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input, Textarea } from "@/components/ui/input";
import { FieldError, Label } from "@/components/ui/label";

export function ProfileForm({ user }: { user: User }) {
  const router = useRouter();
  const [banner, setBanner] = useState("");

  const form = useForm<ProfileValues>({
    resolver: zodResolver(profileSchema),
    defaultValues: {
      first_name: user.first_name,
      last_name: user.last_name,
      bio: user.bio ?? "",
      phone: user.phone ?? "",
    },
  });
  const { register, handleSubmit, setError, reset, formState } = form;

  async function onSubmit(values: ProfileValues) {
    setBanner("");
    try {
      const updated = await apiFetch<User>("/me", {
        method: "PATCH",
        body: JSON.stringify(values),
      });
      // Re-seed the form from the server's answer, so what is on screen is
      // what was actually stored.
      reset({
        first_name: updated.first_name,
        last_name: updated.last_name,
        bio: updated.bio ?? "",
        phone: updated.phone ?? "",
      });
      toast.success("Saved");
      router.refresh();
    } catch (error) {
      setBanner(applyApiError(error, setError));
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Profile</CardTitle>
        <CardDescription>
          Your first name, photo and bio are shown to other people. Your email and
          phone number are not.
        </CardDescription>
      </CardHeader>

      <CardContent>
        <form onSubmit={handleSubmit(onSubmit)} className="flex flex-col gap-4" noValidate>
          {banner ? <Alert variant="destructive">{banner}</Alert> : null}

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="first_name">First name</Label>
              <Input
                id="first_name"
                autoComplete="given-name"
                aria-invalid={!!formState.errors.first_name}
                {...register("first_name")}
              />
              <FieldError message={formState.errors.first_name?.message} />
            </div>

            <div className="flex flex-col gap-1.5">
              <Label htmlFor="last_name">Last name</Label>
              <Input
                id="last_name"
                autoComplete="family-name"
                aria-invalid={!!formState.errors.last_name}
                {...register("last_name")}
              />
              <FieldError message={formState.errors.last_name?.message} />
            </div>
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="phone">Phone</Label>
            <Input
              id="phone"
              type="tel"
              autoComplete="tel"
              placeholder="+254 712 345678"
              aria-invalid={!!formState.errors.phone}
              {...register("phone")}
            />
            <FieldError message={formState.errors.phone?.message} />
            <p className="text-sm text-muted-foreground">
              We&apos;ll confirm this by SMS when you first book.
            </p>
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="bio">Bio</Label>
            <Textarea
              id="bio"
              rows={4}
              aria-invalid={!!formState.errors.bio}
              {...register("bio")}
            />
            <FieldError message={formState.errors.bio?.message} />
          </div>

          <div>
            <Button type="submit" disabled={formState.isSubmitting || !formState.isDirty}>
              {formState.isSubmitting ? "Saving…" : "Save changes"}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}
