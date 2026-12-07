import path from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { becomeHost, signUpAndVerify } from "./helpers";

// Playwright loads these as CommonJS, so __dirname is the spec's own folder.
const FIXTURES = path.join(__dirname, "fixtures");

/**
 * openSection clicks one of the editor's sections open.
 *
 * At the desktop viewport the editor shows a sticky list of sections beside
 * the open one; the phone accordion is display:none, so these names match
 * once.
 */
async function openSection(page: Page, name: string) {
  // The nav button's name also carries "N still needed" while a section is
  // outstanding, so match its start rather than the whole thing.
  await page
    .getByRole("navigation")
    .getByRole("button", { name: new RegExp(`^${name}`) })
    .click();
  await expect(page.getByRole("heading", { name, level: 2 })).toBeVisible();
}

/**
 * The editor renders both layouts at once — a panel for the desktop and an
 * accordion for the phone — and the open section's fields exist in both. Only
 * the desktop copy is on screen at this viewport, so every lookup inside a
 * section is scoped to what is visible; an unscoped one matches twice and
 * fails Playwright's strict mode.
 */
const onScreen = { visible: true } as const;

/** field finds a form control by its label, in the layout that is on screen. */
function field(page: Page, name: string) {
  return page.getByLabel(name).filter(onScreen);
}

/** control finds a button inside a section, in the layout that is on screen. */
function control(page: Page, name: string) {
  return page.getByRole("button", { name }).filter(onScreen);
}

/** note finds text inside a section, in the layout that is on screen. */
function note(page: Page, text: string | RegExp) {
  return page.getByText(text).filter(onScreen);
}

/** saved waits for the autosave indicator to settle. */
async function saved(page: Page) {
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
}

test("a host can take a place from draft to published and manage its calendar", async ({
  page,
}) => {
  test.slow();

  await test.step("sign up, verify and become a host", async () => {
    await signUpAndVerify(page, { firstName: "Wanjiru", lastName: "Kimani" });
    await becomeHost(page);
  });

  await test.step("start a listing", async () => {
    await page.goto("/host");
    await expect(page.getByRole("heading", { name: "Your places" })).toBeVisible();
    await page.getByRole("button", { name: "List a place" }).first().click();

    // A draft row exists on the server before anything is typed.
    await expect(page).toHaveURL(/\/host\/listings\/\d+$/);
    await expect(page.getByText("Draft — only you can see this")).toBeVisible();
  });

  await test.step("the basics", async () => {
    await openSection(page, "Basics");
    await field(page, "Title").fill("Quiet garden cottage in Karen");
    await field(page, "Description").fill(
      "A calm place to work and sleep, ten minutes from the shops.",
    );
    await field(page, "Property type").selectOption("cottage");
    await field(page, "What guests get").selectOption("entire_place");
    await saved(page);
  });

  await test.step("the space", async () => {
    await openSection(page, "The space");
    // Each listing starts with nothing answered, so one tap sets the minimum.
    await control(page, "More guests").click();
    await control(page, "More bedrooms").click();
    await control(page, "More beds").click();
    await saved(page);
  });

  await test.step("the location", async () => {
    await openSection(page, "Location");
    await expect(note(page, "No pin yet.")).toBeVisible();

    // Clicking the map drops the pin; no geocoder is involved. The click is
    // offset from the centre, which is where the draggable marker sits — a
    // marker swallows the click that would otherwise reach the map.
    await page
      .getByRole("application", { name: /^Map\./ })
      .filter(onScreen)
      .click({ position: { x: 120, y: 60 } });
    await expect(note(page, /^Pin at /)).toBeVisible();

    await field(page, "Street address").fill("12 Marula Lane");
    await field(page, "Town or city").fill("Nairobi");
    await saved(page);
  });

  await test.step("a photo", async () => {
    await openSection(page, "Photos");
    await page
      .locator('input[type="file"]')
      .first()
      .setInputFiles(path.join(FIXTURES, "room.png"));

    await expect(note(page, "Cover")).toBeVisible();
  });

  await test.step("amenities", async () => {
    await openSection(page, "Amenities");
    await field(page, "WiFi").check();

    // "Saving…" going away proves nothing — it can be read before the request
    // has even started. A reload is what proves the tick was stored.
    await page.reload();
    await openSection(page, "Amenities");
    await expect(field(page, "WiFi")).toBeChecked();
  });

  await test.step("a price", async () => {
    await openSection(page, "Pricing");
    await field(page, "Price per night").fill("4500");
    await saved(page);
  });

  await test.step("publish", async () => {
    await page.getByRole("button", { name: "Publish", exact: true }).click();
    await expect(page.getByText("Published — guests can find this")).toBeVisible();
  });

  await test.step("the host's list shows it as published", async () => {
    await page.goto("/host");
    const row = page.getByRole("link", { name: /Quiet garden cottage in Karen/ });
    await expect(row).toBeVisible();
    await expect(row).toContainText("Published");
  });

  await test.step("block two dates, and find them still blocked after a reload", async () => {
    await page.getByRole("link", { name: /Quiet garden cottage in Karen/ }).click();
    await page.getByRole("link", { name: "Manage availability" }).click();
    await expect(page.getByRole("heading", { name: "Availability" })).toBeVisible();

    // Next month, so every day is in the future and selectable whatever the
    // date the suite runs on.
    await page.getByRole("button", { name: "Next month" }).click();

    // Resolve both dates to names before clicking either. Blocking the first
    // one takes it out of the "available" set, so an index into that set would
    // point at a different day by the time the second click happens.
    const days = page.getByRole("button", { name: /\d{4}-\d{2}-\d{2}, available$/ });
    const firstDate = (await days.nth(9).getAttribute("aria-label"))!.split(",")[0];
    const secondDate = (await days.nth(10).getAttribute("aria-label"))!.split(",")[0];

    await page.getByRole("button", { name: `${firstDate}, available` }).click();
    await page.getByRole("button", { name: `${secondDate}, available` }).click();
    await expect(page.getByRole("button", { name: `${firstDate}, blocked` })).toBeVisible();
    await expect(page.getByRole("button", { name: `${secondDate}, blocked` })).toBeVisible();

    await page.reload();
    await page.getByRole("button", { name: "Next month" }).click();
    await expect(page.getByRole("button", { name: `${firstDate}, blocked` })).toBeVisible();
    await expect(page.getByRole("button", { name: `${secondDate}, blocked` })).toBeVisible();
  });
});

test("publishing an empty draft says exactly what is missing", async ({ page }) => {
  await signUpAndVerify(page, { firstName: "Otieno", lastName: "Were" });
  await becomeHost(page);

  await page.goto("/host");
  await page.getByRole("button", { name: "List a place" }).first().click();
  await expect(page).toHaveURL(/\/host\/listings\/\d+$/);

  await page.getByRole("button", { name: "Publish", exact: true }).click();

  // The gate is the server's, and its answer is shown field by field.
  const blockers = page.getByRole("alert", { name: "What this place still needs" });
  await expect(blockers).toContainText("A few things first:");
  await expect(blockers).toContainText("Give your place a title.");
  await expect(blockers).toContainText("Add at least one photo.");
  await expect(blockers).toContainText("Set a price per night.");

  // Each line goes to the section that answers it.
  await blockers.getByRole("button", { name: "Give your place a title." }).click();
  await expect(page.getByRole("heading", { name: "Basics", level: 2 })).toBeVisible();

  await expect(page.getByText("Draft — only you can see this")).toBeVisible();
});
