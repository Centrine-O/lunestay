import { expect, type Page } from "@playwright/test";

/**
 * Helpers shared by the journeys.
 *
 * Everything here drives the real stack: the inbox is a real mail server and
 * the sign-up is a real account. Nothing is stubbed, so a pass means a person
 * could actually do this.
 */

/**
 * The inbox API. Mailpit serves these endpoints, and so does the project's
 * own cmd/devmail, so these tests run on a machine with Docker and on one
 * without.
 */
export const MAIL_API = process.env.MAIL_API_URL ?? "http://localhost:8025";

export type InboxMessage = { ID: string; Subject: string };

/**
 * header scopes a lookup to the site header. The home page's hero links to
 * /login too, so an unscoped "Log in" link matches twice there.
 */
export function header(page: Page) {
  return page.getByRole("banner");
}

/** uniqueEmail keeps runs from colliding with each other's accounts. */
export function uniqueEmail(): string {
  return `e2e-${Date.now()}-${Math.floor(Math.random() * 10_000)}@example.com`;
}

/** waitForMail polls the inbox until a message for the address arrives. */
export async function waitForMail(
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
export async function linkFromMail(page: Page, id: string, path: string): Promise<string> {
  const response = await page.request.get(`${MAIL_API}/api/v1/message/${id}`);
  expect(response.ok()).toBeTruthy();

  const body = (await response.json()) as { HTML?: string; Text?: string };
  const source = `${body.HTML ?? ""}\n${body.Text ?? ""}`;
  const match = source.match(new RegExp(`https?://[^"'\\s<]*${path}\\?token=[A-Za-z0-9_-]+`));
  if (!match) throw new Error(`no ${path} link in message ${id}`);
  return match[0];
}

/**
 * signUpAndVerify creates a verified account and leaves the browser signed in
 * as it. Verifying is what signs a new person in, as in the auth journey.
 */
/**
 * signUpAndVerify makes a fresh, verified account.
 *
 * There is a budget: the API allows five signups an hour from one address
 * (signupLimit in internal/auth/handlers.go) and every runner is one address.
 * The suite spends four of those, so a fifth test that signs up turns the e2e
 * job red - and the failure looks like a broken signup page, not a limit.
 * Share an account between tests before adding another signup, and locally
 * flush Redis between runs rather than waiting the hour out.
 */
export async function signUpAndVerify(
  page: Page,
  { firstName = "Ann", lastName = "Mwangi" } = {},
): Promise<{ email: string; password: string }> {
  const email = uniqueEmail();
  const password = "correct horse battery";

  await page.goto("/signup");
  await page.getByLabel("First name").fill(firstName);
  await page.getByLabel("Last name").fill(lastName);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByText("Check your email")).toBeVisible();

  const message = await waitForMail(page, email);
  await page.goto(await linkFromMail(page, message.ID, "/verify-email"));
  await expect(page.getByRole("button", { name: "Account menu" })).toBeVisible();

  return { email, password };
}

/** becomeHost turns the signed-in account into a host. */
export async function becomeHost(page: Page): Promise<void> {
  await page.goto("/account");
  await page.getByRole("button", { name: "Become a host" }).click();
  await expect(page.getByText("You're a host", { exact: true })).toBeVisible();
}
