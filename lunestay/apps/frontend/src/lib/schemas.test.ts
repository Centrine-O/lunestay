import { describe, expect, it } from "vitest";

import { loginSchema, profileSchema, resetSchema, signupSchema } from "./schemas";

describe("signupSchema", () => {
  it("rejects a password under 10 characters", () => {
    const result = signupSchema.safeParse({
      email: "ann@example.com",
      password: "123456789",
      first_name: "Ann",
      last_name: "Mwangi",
    });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.some((i) => i.path[0] === "password")).toBe(true);
    }
  });

  it("rejects a password over 72 bytes, which bcrypt would silently truncate", () => {
    const result = signupSchema.safeParse({
      email: "ann@example.com",
      password: "a".repeat(73),
      first_name: "Ann",
      last_name: "Mwangi",
    });
    expect(result.success).toBe(false);
  });

  it("trims and lowercases the email", () => {
    const result = signupSchema.safeParse({
      email: "  A@B.com ",
      password: "correct horse battery",
      first_name: " Ann ",
      last_name: "Mwangi",
    });
    expect(result.success).toBe(true);
    if (result.success) {
      expect(result.data.email).toBe("a@b.com");
      expect(result.data.first_name).toBe("Ann");
    }
  });

  it("requires both names", () => {
    const result = signupSchema.safeParse({
      email: "ann@example.com",
      password: "correct horse battery",
      first_name: "   ",
      last_name: "Mwangi",
    });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.some((i) => i.path[0] === "first_name")).toBe(true);
    }
  });

  it("rejects something that is not an email", () => {
    const result = signupSchema.safeParse({
      email: "not-an-email",
      password: "correct horse battery",
      first_name: "Ann",
      last_name: "Mwangi",
    });
    expect(result.success).toBe(false);
  });
});

describe("loginSchema", () => {
  it("normalizes the email and accepts any non-empty password", () => {
    const result = loginSchema.safeParse({ email: " ANN@Example.com ", password: "x" });
    expect(result.success).toBe(true);
    if (result.success) expect(result.data.email).toBe("ann@example.com");
  });

  it("rejects an empty password", () => {
    expect(loginSchema.safeParse({ email: "ann@example.com", password: "" }).success).toBe(
      false,
    );
  });
});

describe("resetSchema", () => {
  it("reports a mismatch on the confirm field, where the user can fix it", () => {
    const result = resetSchema.safeParse({
      password: "correct horse battery",
      confirm: "something else entirely",
    });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.some((i) => i.path[0] === "confirm")).toBe(true);
    }
  });

  it("accepts a matching pair", () => {
    expect(
      resetSchema.safeParse({
        password: "correct horse battery",
        confirm: "correct horse battery",
      }).success,
    ).toBe(true);
  });
});

describe("profileSchema", () => {
  it("rejects a bio over 1000 characters", () => {
    const result = profileSchema.safeParse({
      first_name: "Ann",
      last_name: "Mwangi",
      bio: "a".repeat(1001),
      phone: "",
    });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.some((i) => i.path[0] === "bio")).toBe(true);
    }
  });

  it("rejects a phone number that is not one", () => {
    const result = profileSchema.safeParse({
      first_name: "Ann",
      last_name: "Mwangi",
      bio: "",
      phone: "abc",
    });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues.some((i) => i.path[0] === "phone")).toBe(true);
    }
  });

  it("accepts an empty phone, which means the person has not given one", () => {
    expect(
      profileSchema.safeParse({
        first_name: "Ann",
        last_name: "Mwangi",
        bio: "",
        phone: "",
      }).success,
    ).toBe(true);
  });

  it("accepts a Kenyan number with spaces", () => {
    expect(
      profileSchema.safeParse({
        first_name: "Ann",
        last_name: "Mwangi",
        bio: "",
        phone: "+254 712 345678",
      }).success,
    ).toBe(true);
  });
});
