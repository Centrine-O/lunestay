import { z } from "zod";

/**
 * These mirror the API's rules so a typo is caught before a round trip. The
 * API still validates everything: this is for the person filling the form,
 * not for safety.
 */

/** Passwords are capped at 72 bytes because bcrypt ignores anything past it. */
const MIN_PASSWORD = 10;
const MAX_PASSWORD_BYTES = 72;

const email = z
  .string()
  .trim()
  .toLowerCase()
  .min(1, "Enter your email address.")
  .max(255, "That email address is too long.")
  .email("That doesn't look like an email address.");

const password = z
  .string()
  .min(MIN_PASSWORD, `Use at least ${MIN_PASSWORD} characters.`)
  .refine(
    (value) => new TextEncoder().encode(value).length <= MAX_PASSWORD_BYTES,
    `Use a shorter password — ${MAX_PASSWORD_BYTES} bytes at most.`,
  );

const name = (label: string) =>
  z
    .string()
    .trim()
    .min(1, `Enter your ${label}.`)
    .max(100, "Keep this under 100 characters.");

export const signupSchema = z.object({
  email,
  password,
  first_name: name("first name"),
  last_name: name("last name"),
});
export type SignupValues = z.infer<typeof signupSchema>;

export const loginSchema = z.object({
  email,
  // Deliberately not the full password rules: an existing account may predate
  // them, and telling someone their password is "too short" at the login
  // screen is both unhelpful and a hint.
  password: z.string().min(1, "Enter your password."),
});
export type LoginValues = z.infer<typeof loginSchema>;

export const forgotSchema = z.object({ email });
export type ForgotValues = z.infer<typeof forgotSchema>;

export const resetSchema = z
  .object({ password, confirm: z.string() })
  .refine((values) => values.password === values.confirm, {
    // Reported on confirm, which is the field the person can fix.
    path: ["confirm"],
    message: "These passwords don't match.",
  });
export type ResetValues = z.infer<typeof resetSchema>;

/** phonePattern matches the API's rule. */
const phonePattern = /^\+?[0-9 ]{7,20}$/;

export const profileSchema = z.object({
  first_name: name("first name"),
  last_name: name("last name"),
  bio: z.string().trim().max(1000, "Keep your bio under 1000 characters."),
  phone: z
    .string()
    .trim()
    .refine(
      (value) => value === "" || phonePattern.test(value),
      "That doesn't look like a phone number.",
    ),
});
export type ProfileValues = z.infer<typeof profileSchema>;
