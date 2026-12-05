import { expect, test, type Page } from "@playwright/test";

/**
 * The inbox API. Mailpit serves these endpoints, and so does the project's
 * own cmd/devmail, so this test runs on a machine with Docker and on one
 * without.
 */
const MAIL_API = process.env.MAIL_API_URL ?? "http://localhost:8025";

type InboxMessage = { ID: string; Subject: string };

/**
 * header scopes a lookup to the site header. The home page's hero links to
 * /login too, so an unscoped "Log in" link matches twice there.
 */
function header(page: Page) {
  return page.getByRole("banner");
}

/** uniqueEmail keeps runs from colliding with each other's accounts. */
function uniqueEmail(): string {
  return `e2e-${Date.now()}-${Math.floor(Math.random() * 10_000)}@example.com`;
}

/** waitForMail polls the inbox until a message for the address arrives. */
async function waitForMail(
  page: Page,
  email: string,
  timeoutMs = 15_000,
): Promise<InboxMessage> {
  const deadline = Date.now() + timeoutMs;

  while (Date.now() < deadline) {
    const response = await page.request.get(
      `${MAIL_API}/api/v1/search?query=${encodeURIComponent(`to:${email}`)}`,
    );
    if (response.ok()) {
      const body = (await response.json()) as { messages?: InboxMessage[] };
      if (body.messages?.length) return body.messages[0];
    }
    await page.waitForTimeout(500);
  }
  throw new Error(`no mail arrived for ${email} within ${timeoutMs}ms`);
}

/** linkFromMail pulls the verification or reset URL out of a message. */
async function linkFromMail(page: Page, id: string, path: string): Promise<string> {
  const response = await page.request.get(`${MAIL_API}/api/v1/message/${id}`);
  expect(response.ok()).toBeTruthy();

  const body = (await response.json()) as { HTML?: string; Text?: string };
  const source = `${body.HTML ?? ""}\n${body.Text ?? ""}`;
  const match = source.match(new RegExp(`https?://[^"'\\s<]*${path}\\?token=[A-Za-z0-9_-]+`));
  if (!match) throw new Error(`no ${path} link in message ${id}`);
  return match[0];
}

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
