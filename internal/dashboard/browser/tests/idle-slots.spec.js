// The developer slots standing idle, above the work items, where there are more of
// them than a list first shows: the heading, the rows and Show all give one
// number, and what the ready items wait for is said outside the list, in view
// whether the list is short, whole or folded.
"use strict";

const { expect } = require("@playwright/test");
const { test, openLoaded } = require("../samples");
const { rowsOnLoad, shownRows } = require("../lists");

const says = "12 developer slots are free; each ready item says what it waits for";

async function openIdle(page, items) {
  await page.route("**/api/standing", async (route) => {
    const answer = await route.fetch();
    const body = await answer.json();
    body.developer_slots = Array.from({ length: 12 }, (_, at) => ({ number: at + 1, says: `developer slot ${at + 1} is free and prefers no label` }));
    body.free_slots = { free: 12, says, items: Array.from({ length: items }, (_, at) => ({ work_item_id: `example-${at + 1}`, title: `Example ${at + 1}`, wait_reason: "it changes the same files as other work" })) };
    await route.fulfill({ response: answer, json: body });
  });
  await openLoaded(page, "quiet");
}

test("twelve idle slots are counted as twelve, and what the ready items wait for stays in view", async ({ page }) => {
  await openIdle(page, 11);
  const block = page.locator("#slots-idle-block");
  const rows = page.locator("#slots-idle > li");
  const fold = block.locator("button[aria-expanded]");
  const all = block.locator(".show-all");
  const wait = page.locator("#work-items").getByText(says + ".", { exact: true });

  await expect(fold).toHaveText("Free developer slots (12), and what each prefers");
  // The slots are listed on request; what they wait for is always said.
  await expect(fold).toHaveAttribute("aria-expanded", "false");
  await expect.poll(() => shownRows(rows)).toBe(0);
  await expect(wait).toBeVisible();
  await fold.click();
  await expect(rows).toHaveCount(12);
  await expect(block).not.toContainText("ready item");
  await expect.poll(() => shownRows(rows)).toBe(rowsOnLoad);
  await expect(all).toHaveText("Show all 12");
  await expect(wait).toBeVisible();

  await all.click();
  await expect.poll(() => shownRows(rows)).toBe(12);
  await expect(wait).toBeVisible();
  await fold.click();
  await expect.poll(() => shownRows(rows)).toBe(0);
  await expect(wait).toBeVisible();

  // The items' own reasons are a list of their own, counted as itself.
  const items = page.locator("#slots-wait-items-block");
  await expect(items.locator("button[aria-expanded]")).toHaveText("What each ready item waits for (11)");
  await items.locator("button[aria-expanded]").click();
  await expect.poll(() => shownRows(page.locator("#slots-wait-items > li"))).toBe(rowsOnLoad);
  await expect(items.locator(".show-all")).toHaveText("Show all 11");
});

test("one reason that holds every ready item is the sentence alone", async ({ page }) => {
  await openIdle(page, 0);
  await expect(page.locator("#slots-wait")).toBeVisible();
  await expect(page.locator("#slots-wait-items-block")).toBeHidden();
});
