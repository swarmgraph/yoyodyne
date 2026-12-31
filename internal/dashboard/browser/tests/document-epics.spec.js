// The epics a document belongs to and the label Being built now, under a
// document's title, on the documents-epics sample (nameEpicSample in
// internal/dashboard/fixtureserver/labels.go).
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample } = require("../samples");

const going = ["Local services the harness runs for itself", "Working.", "3 of 7 pieces landed."];
const fresh = ["A picture of the lending rules, drawn from the rules themselves", "Working.", "0 of 7 pieces landed, and none has started."];
const over = ["Factory health", "Delivered, integrated: every member's change is on the target branch.", "50 of 50 pieces landed."];
// One nobody has named, whose card is its work item's.
const unnamed = ["A waiting list for each tool, kept in the order asked", "Not started.", "0 of 7 pieces landed."];
const line = ([title, state, landed]) => "Epic: " + title + " " + state + " " + landed;

const lines = (page) => page.locator("#document-epics li");
const label = (page) => page.locator("#document-labels .state-word", { hasText: "Being built now" });

async function open(page, id, title) {
  await openSample(page, "documents-epics", "/documents/" + id);
  await expect(page.locator("#document-title")).toHaveText(title);
  await expect(page.locator("#about-switch")).not.toContainText("Unsettled in this document: not known");
}

const offTheSide = (page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

for (const size of [{ width: 1366, height: 850 }, { width: 390, height: 844 }]) {
  test.describe(`at ${size.width} pixels`, () => {
    test.use({ viewport: size });

    test("a document says each epic it belongs to, with the state and numbers its card shows", async ({ page }) => {
      for (const [id, title, epics] of [
        ["lending", "Lending", [going]], ["reminders", "Reminders", [fresh]], ["notices", "Notices", [over]], ["returns", "Returns", [going, fresh]],
      ]) {
        await open(page, id, title);
        await expect(lines(page)).toHaveText(epics.map(line));
        expect(await offTheSide(page)).toBeLessThanOrEqual(0);
      }
      await openSample(page, "documents-epics", "/");
      for (const [title, state, landed] of [going, fresh, over]) {
        const card = page.locator(".epic-card", { hasText: title });
        await expect(card.locator(".epic-state")).toContainText(state);
        await expect(card.locator(".epic-counts")).toContainText(landed.match(/^\d+ of \d+/)[0]);
      }
    });

    test("an epic nobody has named says it is not started and none of its seven pieces has landed", async ({ page }) => {
      await open(page, "waiting-list", "The waiting list");
      await expect(lines(page)).toHaveText([line(unnamed)]);
      await expect(lines(page).locator(".state-word")).toHaveClass(/tone-plain/);
      expect(await offTheSide(page)).toBeLessThanOrEqual(0);
      await open(page, "donations", "Donations");
      await expect(lines(page)).toHaveText([fresh, unnamed].map(line));
    });

    test("its link opens its own details from the keyboard, and coming back returns to the same place", async ({ page }) => {
      await open(page, "donations", "Donations");
      const link = page.getByRole("link", { name: unnamed[0] });
      await page.evaluate(() => window.scrollBy(0, 60));
      const top = await page.evaluate(() => window.scrollY);
      await link.focus();
      await page.keyboard.press("Enter");
      await expect(page.locator("#card")).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#card")).toBeInViewport();
      await expect(page.locator("#card-heading")).toContainText(unnamed[0]);
      expect(await offTheSide(page)).toBeLessThanOrEqual(0);
      await page.goBack();
      await expect(page.locator("#document-title")).toHaveText("Donations");
      await expect(link).toBeFocused();
      await expect(link).toBeInViewport();
      await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(top);
    });

    test("past two the rest are behind a count, which opens from the keyboard", async ({ page }) => {
      await open(page, "late-fees", "Late fees");
      await expect(lines(page)).toHaveText([going, fresh].map(line));
      const more = page.getByRole("button", { name: "Show all 3 epics" });
      await more.focus();
      await page.keyboard.press("Enter");
      await expect(lines(page)).toHaveText([going, fresh, over].map(line));
      await expect(page.getByRole("link", { name: over[0] })).toBeFocused();
      await expect(page.getByRole("list", { name: "Epics this document belongs to" }).getByRole("listitem")).toHaveCount(3);
      expect(await offTheSide(page)).toBeLessThanOrEqual(0);
    });

    test("the link opens the epic from the keyboard, and coming back returns to the same place", async ({ page }) => {
      await open(page, "late-fees", "Late fees");
      await page.getByRole("button", { name: "Show all 3 epics" }).click();
      const link = page.getByRole("link", { name: over[0] });
      await page.evaluate(() => window.scrollBy(0, 60));
      const top = await page.evaluate(() => window.scrollY);
      await link.focus();
      await page.keyboard.press("Enter");
      const card = page.locator("#epic-yoyodyne-ep2");
      await expect(card).toBeInViewport();
      await expect(card).toBeFocused();
      await page.goBack();
      await expect(page.locator("#document-title")).toHaveText("Late fees");
      await expect(link).toBeFocused();
      await expect(link).toBeInViewport();
      await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(top);
    });
  });
}

test("a document with work under a general heading, or only a mention of it in an epic's item, says nothing about epics", async ({ page }) => {
  for (const [id, title] of [["deposits", "Deposits"], ["repairs", "Repairs"]]) {
    const read = page.waitForResponse((response) => response.url().endsWith("/" + id + "/work"));
    await open(page, id, title);
    await read;
    await expect(page.locator("#document-epics")).toBeHidden();
    await expect(page.locator(".reading")).not.toContainText("Epic");
    await expect(label(page)).toHaveCount(0);
  }
});

test("Being built now stands beside the mark in blue, and goes and comes with the work", async ({ page }) => {
  let built = true;
  await page.route("**/documents/lending/work", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    if (!built) {
      delete body.being_built;
    }
    await route.fulfill({ response, json: body });
  });
  await page.clock.install();
  await open(page, "lending", "Lending");
  await expect(label(page)).toHaveClass(/tone-working/);
  await expect(page.locator("#document-labels .state-word").first()).toHaveText("Built");
  const link = page.locator("#document-epics a");
  await link.focus();
  built = false;
  await page.clock.runFor(11000);
  await expect(label(page)).toHaveCount(0);
  await expect(page.locator("#document-labels .state-word").first()).toHaveText("Built");
  await expect(link).toBeFocused();
  built = true;
  await page.clock.runFor(11000);
  await expect(label(page)).toBeVisible();
  // An epic with another piece started says nothing of this document.
  await open(page, "late-fees", "Late fees");
  await expect(lines(page).first()).toHaveText(line(going));
  await expect(label(page)).toHaveCount(0);
});

test("where the tracker could not be read, or the reading fails, the line says so", async ({ page }) => {
  const problem = "Which epic this document belongs to, and whether it is being built now, could not be read: the tracker is locked.";
  await page.route("**/documents/lending/work", (route) => route.fulfill({ json: { epics: [], problem } }));
  await open(page, "lending", "Lending");
  await expect(page.locator("#document-epics")).toHaveText(problem);
  // An older listing standing in for one that failed keeps its epics, and says so.
  const older = "The epics this document belongs to, and whether it is being built now, are from the tracker's last good listing, taken 2026-12-30 09:00 PST, because the latest listing failed at 2026-12-30 09:20 PST: the tracker is locked.";
  await page.route("**/documents/lending/work", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...await response.json(), problem: older } });
  });
  await open(page, "lending", "Lending");
  await expect(lines(page)).toHaveText([line(going)]);
  await expect(page.locator("#document-epics .note-problem")).toHaveText(older);
  expect(await offTheSide(page)).toBeLessThanOrEqual(0);
  await page.route("**/documents/lending/work", (route) => route.fulfill({ status: 500, json: { error: "a made-up failure" } }));
  await open(page, "lending", "Lending");
  await expect(page.locator("#document-epics")).toHaveText("The epics this document belongs to, and whether it is being built now, could not be read: a made-up failure.");
});
