// Check 4 of docs/designs/dashboard-browser-tests.md: how much each list shows
// on load. On the long sample, at both window sizes, no list lists.js names
// shows more than rowsOnLoad rows when the page loads. Where a list holds
// more, a button reads "Show all N", N being how many it holds in all, and
// pressing it shows every row.
"use strict";

const { test, expect } = require("@playwright/test");
const { openLoaded } = require("../samples");
const { lists, rowsOnLoad, shownRows } = require("../lists");
const { failsToday, marksNameTests, designPass } = require("../marks");

// The lists today's page fails this check on, each with why: each holds more
// than rowsOnLoad entries in the long sample. The lists that hold fewer pass.
const fix = "; " + designPass + " shows at most 10 rows on load, with a Show all button for the rest";
const everyRow = { reason: "today's page shows every row of this list on load, with no Show all button" + fix };
const detailsGroup = { reason: "today's page folds this group of the Blocked list closed with a details element, which opens to every row at once, with no Show all button" + fix };
const marks = {
  "Summary: Landed": everyRow,
  "Summary: In progress": everyRow,
  "Summary: Blocked": everyRow,
  "Running now": everyRow,
  "Blocked: Waiting on you": detailsGroup,
  "Blocked: Waiting on the Lead Product Manager": detailsGroup,
  "Blocked: Waiting on the architect": detailsGroup,
  "Blocked: Waiting on the development manager": detailsGroup,
  "Problems: Degraded": everyRow,
  "Program managers": everyRow,
  "Merge queue for main": { reason: "today's page shows every change in the merge queue on load, the handed back ones among those waiting, with no Show all button" + fix },
  "MCP calls by tool": everyRow,
};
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
