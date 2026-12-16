// The check of how many rows each list shows on load
// (docs/designs/dashboard-design.md, under "Browser tests"). On the long
// sample, at both window sizes, no list lists.js names shows more than
// rowsOnLoad rows when the page loads. Where a list holds more, a button reads
// "Show all N", N being how many it holds in all, and pressing it shows every
// row.
"use strict";

const { test, expect } = require("@playwright/test");
const { openLoaded } = require("../samples");
const { lists, rowsOnLoad, shownRows } = require("../lists");
const { failsToday, marksNameTests } = require("../marks");

// The lists today's page fails this check on, each with why. The design pass
// shows at most 10 rows of every list on load, with a Show all button for the
// rest, so none fails it now.
const marks = {};
marksNameTests(marks, lists.map((list) => list.name));

for (const list of lists) {
  test(`${list.name} shows at most ${rowsOnLoad} rows on load`, async ({ page }) => {
    failsToday(marks, list.name);
    await openLoaded(page, "long");
    const { region, rows } = list.find(page);
    await expect(rows.first(), `the long sample shows ${list.name}`).toBeAttached();

    const shown = await shownRows(rows);
    expect(shown, `${list.name}: rows shown when the page loads`).toBeLessThanOrEqual(rowsOnLoad);
    if (list.holds <= rowsOnLoad) {
      expect(shown, `${list.name}: rows shown when the page loads, every one it holds`).toBe(list.holds);
      return;
    }
    const all = region.getByRole("button", { name: new RegExp(`^show all ${list.holds}\\b`, "i") });
    await expect(all, `${list.name}: the button that shows all ${list.holds}`).toHaveCount(1);
    await all.click();
    await expect.poll(() => shownRows(rows), `${list.name}: rows shown once all are shown`).toBe(list.holds);
  });
}
