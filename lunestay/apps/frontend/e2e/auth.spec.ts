import { expect, test } from "@playwright/test";

import { header, linkFromMail, uniqueEmail, waitForMail } from "./helpers";

test("a person can sign up, verify their email, log out and log back in", async ({ page }) => {
  const email = uniqueEmail();
  const password = "correct horse battery";

  await test.step("sign up", async () => {
    await page.goto("/signup");
    await page.getByLabel("First name").fill("Ann");
    await page.getByLabel("Last name").fill("Mwangi");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Password").fill(password);
    await page.getByRole("button", { name: "Create account" }).click();

    // Signup never logs anyone in; it only promises an email.
    await expect(page.getByText("Check your email")).toBeVisible();
    await expect(page.getByText(email)).toBeVisible();
  });

  await test.step("open the verification link", async () => {
    const message = await waitForMail(page, email);
    expect(message.Subject).toContain("Verify");

    const link = await linkFromMail(page, message.ID, "/verify-email");
    await page.goto(link);

    // Verifying signs the person in, so the header shows the account menu.
    await expect(page.getByRole("button", { name: "Account menu" })).toBeVisible();
    await expect(header(page).getByRole("link", { name: "Log in" })).toHaveCount(0);
  });

  await test.step("the verify banner is gone", async () => {
    await expect(page.getByText("Please verify your email.")).toHaveCount(0);
  });

  await test.step("log out", async () => {
    await page.getByRole("button", { name: "Account menu" }).click();
    await page.getByRole("menuitem", { name: "Log out" }).click();

    await expect(header(page).getByRole("link", { name: "Log in" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Account menu" })).toHaveCount(0);
  });

  await test.step("log back in", async () => {
    await page.goto("/login");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Password").fill(password);
    await page.getByRole("button", { name: "Log in", exact: true }).click();

    await expect(page.getByRole("button", { name: "Account menu" })).toBeVisible();
  });

  await test.step("edit the profile and become a host", async () => {
    await page.goto("/account");
    await page.getByLabel("Bio").fill("Host in Nairobi.");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(page.getByText("Saved")).toBeVisible();

    await page.getByRole("button", { name: "Become a host" }).click();
    await expect(page.getByText("You're a host", { exact: true })).toBeVisible();
  });
});

test("a forgotten password can be reset", async ({ page }) => {
  const email = uniqueEmail();
  const password = "correct horse battery";
  const newPassword = "an entirely new password";

  await page.goto("/signup");
  await page.getByLabel("First name").fill("Ben");
  await page.getByLabel("Last name").fill("Otieno");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByText("Check your email")).toBeVisible();

  const verification = await waitForMail(page, email);
  await page.goto(await linkFromMail(page, verification.ID, "/verify-email"));
  await expect(page.getByRole("button", { name: "Account menu" })).toBeVisible();

  await test.step("ask for a reset link", async () => {
    await page.goto("/forgot-password");
    await page.getByLabel("Email").fill(email);
    await page.getByRole("button", { name: "Send reset link" }).click();
    // Worded so it reveals nothing about whether the address is registered.
    await expect(page.getByText("If an account exists")).toBeVisible();
  });

  await test.step("set a new password", async () => {
    const reset = await waitForMail(page, email);
    expect(reset.Subject).toContain("Reset");

    await page.goto(await linkFromMail(page, reset.ID, "/reset-password"));
    await page.getByLabel("New password", { exact: true }).fill(newPassword);
    await page.getByLabel("Confirm new password").fill(newPassword);
    await page.getByRole("button", { name: "Save new password" }).click();

    // A reset signs out every session, so the header is signed out again.
    await expect(page).toHaveURL(/\/login/);
    await expect(header(page).getByRole("link", { name: "Log in" })).toBeVisible();
    await expect(page.getByText("Password updated. Please log in.")).toBeVisible();
  });

  await test.step("the old password no longer works", async () => {
    await page.goto("/login");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Password").fill(password);
    await page.getByRole("button", { name: "Log in", exact: true }).click();
    await expect(page.getByRole("main").getByRole("alert")).toContainText(
      "don't match an account",
    );
  });

  await test.step("the new password works", async () => {
    await page.getByLabel("Password").fill(newPassword);
    await page.getByRole("button", { name: "Log in", exact: true }).click();
    await expect(page.getByRole("button", { name: "Account menu" })).toBeVisible();
  });
});
