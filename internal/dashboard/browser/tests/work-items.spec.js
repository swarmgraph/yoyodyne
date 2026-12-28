// The work items page (docs/designs/every-work-item-and-its-state.md), on the
// work-items sample, which has an item in every detail of every state
// (internal/dashboard/fixtureserver/workitems.go): what each row says, what the
// filter hides at first and says it hides, the filter by keyboard and the
// choice the browser keeps, a search over hidden items, and a list that is out
// of date. work-items-old is the same list from a listing that has since failed.
"use strict";

const { test, expect } = require("@playwright/test");
const { openSample, openLoaded } = require("../samples");

const says = (page) => page.locator("#work-items-says");
const rows = (page) => page.locator("#work-items-rows > tr");
const row = (page, words) => rows(page).filter({ hasText: words });

async function openItems(page, name) {
  await openSample(page, name || "work-items", "/work-items");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
}

// press moves the keyboard to a control in the menu and presses a key on it.
async function press(page, id, key) {
  await page.locator(id).focus();
  await page.keyboard.press(key);
}

async function noSidewaysScroll(page) {
  const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(over, "the page scrolls sideways").toBeLessThanOrEqual(0);
}

test("the main page's header opens the work items, and a row opens its card", async ({ page }) => {
  await openLoaded(page, "work-items");
  await page.getByRole("link", { name: "Every work item", exact: true }).click();
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  const opener = rows(page).first().getByRole("link").first();
  const id = (await opener.getAttribute("href")).split("=")[1];
  await opener.click();
  await expect(page.locator("#card")).toBeVisible();
  await expect(page.locator("#card-heading")).toContainText(id);
  expect(new URL(page.url()).hash, "the card is not opened again by a reload").toBe("");
});

test("the first setting hides not started, merged and closed work, and says so", async ({ page }) => {
  await openItems(page);
  // 8 being worked on, 5 stopped, 3 approved, and the one that cannot be read.
  await expect(rows(page)).toHaveCount(17);
  await expect(says(page)).toHaveText("17 items of 191. The filter hides 174: held back, ready, merged and closed.");
  await expect(row(page, "Cannot be read")).toContainText("the record of its latest run is not JSON");
  await noSidewaysScroll(page);
});

test("each row says its state, step, since when and what moves it, and no state's number", async ({ page }) => {
  await openItems(page);
  await page.locator("#work-items-filter").click();
  await page.locator("#filter-everything").click();
  await page.locator("#work-items-filter").click();
  await expect(says(page)).toContainText("The filter hides none.");
  while (await page.locator("#work-items-next").isVisible()) {
    await page.locator("#work-items-next").click();
  }
  await expect(rows(page)).toHaveCount(191);

  const steps = [
    ["Example item 1, Parked", 1, "Step 1 of 5"], ["Same files".toLowerCase(), 2, "Step 2 of 5"], [", In review", 3, "Step 3 of 5"],
    [", In the merge queue", 4, "Step 4 of 5"], [", Merged, with", 5, "Step 5 of 5"], [", Cannot be met", 3, "Stopped at step 3 of 5"],
    [", Decided", 4, "Stopped at step 4 of 5"], [", Covered", 3, "Held at step 3 of 5"], [", Needs a decision", 0, "Stopped, step not known"],
    [", Cannot be read", 0, "Step not known"],
  ];
  for (const [words, filled, step] of steps) {
    const one = row(page, words).first();
    await expect(one.locator(".work-item-bars .filled"), words).toHaveCount(filled);
    await expect(one.locator(".work-item-bars > i"), words).toHaveCount(filled ? 5 : 0);
    await expect(one.getByText(step, { exact: true }), words).toBeVisible();
  }
  await expect(page.locator(".work-item-bars:not([aria-hidden=true])")).toHaveCount(0);
  const closed = row(page, "Retired, or done");
  await expect(closed.locator(".work-item-bars")).toHaveCount(0);
  await expect(closed).not.toContainText("tep ");

  await expect(row(page, ", Cannot be read")).toContainText("since: not recorded");
  await expect(row(page, ", Cannot be read")).toContainText(/filed .* P[SD]T/);
  await expect(row(page, ", In review")).toContainText(/since .* P[SD]T/);
  await expect(row(page, ", Comes after another item")).toContainText("Comes after: Example item 1, Parked");
  await expect(row(page, "<b>filters</b>"), "a title is text").toHaveCount(1);

  // A state's number belongs to the filter and the diagram.
  const words = await page.locator("#work-items-rows .state-word").allInnerTexts();
  expect(words.filter((word) => /\d/.test(word))).toEqual([]);
  const names = await page.locator("#work-items-menu .work-items-choice label > span:nth-of-type(1)").allTextContents();
  const texts = await rows(page).allInnerTexts();
  for (const name of names.filter((each) => /^\d/.test(each))) {
    expect(texts.some((text) => text.includes(name)), "a row carries " + name).toBe(false);
  }
  await noSidewaysScroll(page);
});

test("a hundred rows are drawn at a time, in priority order", async ({ page }) => {
  await openItems(page);
  await page.locator("#work-items-filter").click();
  await page.locator("#show-ready").check();
  await expect(rows(page)).toHaveCount(100);
  await expect(page.locator("#work-items-next")).toHaveText("Show 41 more of 41");
  await page.keyboard.press("Escape");
  await page.locator("#work-items-next").click();
  await expect(rows(page)).toHaveCount(141);
  await expect(rows(page).nth(100).getByRole("link").first()).toBeFocused();
  const priorities = await page.locator(".work-item-title").evaluateAll((all) => all.map((each) => Number(each.textContent[1])));
  expect(priorities).toEqual([...priorities].sort());
});

test("the filter works by keyboard, counts add up, and the browser keeps the choice", async ({ page }) => {
  await openItems(page);
  await press(page, "#work-items-filter", "Enter");
  await expect(page.locator("#work-items-menu")).toBeVisible();
  const drawn = await page.locator("#work-items-menu").boundingBox();
  expect(drawn.x, "the menu starts inside the window").toBeGreaterThanOrEqual(0);
  const counts = await page.locator(".work-items-choice .work-items-count").allTextContents();
  expect(counts.reduce((sum, count) => sum + Number(count), 0)).toBe(191);

  // The next control after the button is the menu's first checkbox.
  await page.keyboard.press("Tab");
  await expect(page.locator("#show-held-back")).toBeFocused();
  await press(page, "#show-stopped", "Space");
  await expect(page.locator("#show-stopped")).toBeFocused();
  await expect(page.locator("#show-stopped")).not.toBeChecked();
  await expect(rows(page)).toHaveCount(12);
  await expect(says(page)).toContainText("held back, ready, stopped, merged and closed");

  await press(page, "#details-worked-on", "Enter");
  await expect(page.locator("#details-worked-on")).toHaveAttribute("aria-expanded", "true");
  await press(page, "#show-worked-on-paused", "Space");
  await expect(rows(page)).toHaveCount(11);
  await press(page, "#show-p0", "Space");
  await expect(says(page)).toContainText("with everything at P0");
  await expect(rows(page).filter({ hasText: /^P0/ })).toHaveCount(0);
  const kept = await rows(page).count();
  await page.keyboard.press("Escape");
  await expect(page.locator("#work-items-menu")).toBeHidden();
  await expect(page.locator("#work-items-filter")).toBeFocused();
  await expect(page.locator("#work-items-filter")).toHaveText("Filter (changed)");

  await page.reload();
  await expect(rows(page)).toHaveCount(kept);
  await press(page, "#work-items-filter", "Enter");
  await expect(page.locator("#show-stopped")).not.toBeChecked();
  await press(page, "#filter-first", "Enter");
  await expect(rows(page)).toHaveCount(17);
  await expect(page.locator("#work-items-filter")).toHaveText("Filter");
});

test("a search that matches only hidden items says so and offers to show them", async ({ page }) => {
  await openItems(page);
  await page.locator("#work-items-search").fill("merged, with");
  await expect(rows(page)).toHaveCount(0);
  await expect(says(page)).toHaveText("0 items matching “merged, with”. 40 items match and are hidden by the filter: merged. Show those too");
  await expect(page.locator("#work-items-empty")).toHaveText("The filter hides every item that matches.");
  await page.getByRole("button", { name: "Show those too" }).click();
  await expect(rows(page)).toHaveCount(40);

  await page.locator("#work-items-search").fill("no such thing");
  await expect(page.locator("#work-items-empty")).toHaveText("No work item matches.");
  // The offer lasts as long as the search, and changes no choice.
  await page.locator("#work-items-search").fill("");
  await expect(rows(page)).toHaveCount(17);
  await expect(page.locator("#work-items-filter")).toHaveText("Filter");
});

test("the finished items are asked for only when wanted, and once", async ({ page }) => {
  const asked = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (url.pathname.endsWith("/api/work-items")) {
      asked.push(url.search);
    }
  });
  await openItems(page);
  expect(asked).toEqual([""]);
  await page.locator("#work-items-search").fill("merged");
  await expect(says(page)).toContainText("hidden by the filter: merged");
  await page.locator("#work-items-search").fill("retired");
  await expect(says(page)).toContainText("hidden by the filter: closed");
  expect(asked.filter((query) => query === "?finished=1")).toHaveLength(1);
});

test("a list the tracker has not renewed stays, marked out of date with its time", async ({ page }) => {
  await openItems(page, "work-items-old");
  await expect(rows(page)).toHaveCount(17);
  await expect(page.locator("#work-items-stale")).toBeVisible();
  await expect(page.locator("#work-items-stale")).toContainText(/Out of date: this is the list as it was read at .* P[SD]T, .* ago\. No newer one could be read: the tracker is locked/);
});

test("a dashboard that stops answering leaves the list, marked out of date", async ({ page }) => {
  await page.clock.install();
  await openItems(page);
  await expect(page.locator("#work-items-stale")).toBeHidden();
  await page.route("**/api/work-items*", (route) => route.abort());
  await page.clock.runFor(31000);
  await expect(page.locator("#work-items-stale")).toContainText("the dashboard could not be reached");
  await expect(rows(page)).toHaveCount(17);
});

test("what the states mean is one press away, with the five steps", async ({ page }) => {
  await openItems(page);
  await press(page, "#explain", "Enter");
  const states = page.locator("#states");
  await expect(states).toBeVisible();
  await expect(states).toContainText("A step is not a share of the work done.");
  for (const step of ["Step 1: Held back", "Step 2: Ready", "Step 3: Being worked on", "Step 4: Approved", "Step 5: Merged"]) {
    await expect(states.getByText(step, { exact: true })).toHaveCount(1);
  }
  await expect(states.locator("dd")).toHaveCount(5 + 33);
  await page.keyboard.press("Escape");
  await expect(states).toBeHidden();
  await expect(page.locator("#explain")).toBeFocused();
});
