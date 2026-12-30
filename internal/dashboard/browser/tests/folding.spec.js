// The folding check (docs/designs/dashboard-design.md, under "Browser tests"):
// every list folds the same way. On the long sample, at both window sizes,
// every list lists.js names has exactly one control to fold it, a button in its
// heading carrying aria-expanded. Pressing it hides the list's rows and sets
// aria-expanded to false; pressing it again shows them and sets it to true. No
// pop-up opens. And each reading the page takes by itself leaves the rows of
// every group of the Blocked list on the page as it draws them again.
"use strict";

const { test, expect } = require("@playwright/test");
const { openLoaded } = require("../samples");
const { lists, shownRows } = require("../lists");
const { failsToday, marksNameTests } = require("../marks");

// The lists today's page fails this check on, each with why. The design pass
// gave every list one button in its heading carrying aria-expanded, so none
// fails it now.
const marks = {};
marksNameTests(marks, lists.map((list) => list.name));

for (const list of lists) {
  test(`${list.name} folds with the one button in its heading`, async ({ page }) => {
    failsToday(marks, list.name);
    await openLoaded(page, "long");
    const { heading, rows } = list.find(page);
    await expect(rows.first(), `the long sample shows ${list.name}`).toBeAttached();

    const control = heading.locator("button[aria-expanded]");
    await expect(control, `${list.name}: buttons in its heading carrying aria-expanded`).toHaveCount(1);
    // A list that opens closed is opened first, so pressing it then folds it.
    if ((await control.getAttribute("aria-expanded")) === "false") {
      await control.click();
    }
    await expect(control).toHaveAttribute("aria-expanded", "true");
    // Playwright finds the rows and counts them in two steps, and the page can
    // draw its next reading between them, which leaves the rows found off the
    // page. So each count is taken again until it is the number looked for.
    let open = 0;
    await expect.poll(async () => { open = await shownRows(rows); return open; }, `${list.name}: rows shown while it is open`).toBeGreaterThan(0);

    await control.click();
    await expect(control).toHaveAttribute("aria-expanded", "false");
    await expect.poll(() => shownRows(rows), `${list.name}: rows shown once it is folded`).toBe(0);
    await expect(page.locator("[role=dialog]:visible"), "a pop-up opened by the control that folds the list").toHaveCount(0);

    await control.click();
    await expect(control).toHaveAttribute("aria-expanded", "true");
    await expect.poll(() => shownRows(rows), `${list.name}: rows shown once it is open again`).toBe(open);
    await expect(page.locator("[role=dialog]:visible"), "a pop-up opened by the control that folds the list").toHaveCount(0);
    expect(page.context().pages(), "a window opened by the control that folds the list").toHaveLength(1);
  });
}

test("the Blocked list keeps its rows while the page draws a new reading", async ({ page }) => {
  await page.clock.install();
  let answers = 0;
  page.on("response", (response) => { answers += new URL(response.url()).pathname === "/api/standing" ? 1 : 0; });
  await openLoaded(page, "long");
  // Each group is opened, which is what the page has to keep as well.
  for (const group of ["product-manager", "architect", "development-manager"]) {
    const { heading, rows } = lists.find((list) => list.group === group).find(page);
    const control = heading.locator("button[aria-expanded]");
    if ((await control.getAttribute("aria-expanded")) === "false") {
      await control.click();
    }
    await expect.poll(() => shownRows(rows), group).toBe(10);
  }
  // An observer is told of a change once the script that made it has ended and
  // before the browser draws, so it counts the rows in every state of the list
  // a person could be shown.
  await page.evaluate(() => {
    const seen = { redraws: 0, least: Infinity };
    window.seenRows = seen;
    new MutationObserver(() => {
      seen.redraws += 1;
      for (const group of ["product-manager", "architect", "development-manager"]) {
        const rows = [...document.querySelectorAll(`#waiting-groups [data-blocked-group="${group}"] > .held-list > li`)];
        seen.least = Math.min(seen.least, rows.filter((row) => row.checkVisibility() && row.getBoundingClientRect().height > 0).length);
      }
    }).observe(document.getElementById("waiting"), { childList: true, subtree: true, attributes: true });
  });
  const before = answers;
  await expect.poll(async () => { await page.clock.runFor(5000); return answers - before; }, { intervals: [50], timeout: 20000 }).toBeGreaterThanOrEqual(5);
  const seen = await page.evaluate(() => window.seenRows);
  expect(seen.redraws, "times the list was drawn again").toBeGreaterThanOrEqual(3);
  expect(seen.least, "the fewest rows any group showed").toBe(10);
});
