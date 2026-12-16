// The folding check (docs/designs/dashboard-design.md, under "Browser tests"):
// every list folds the same way. On the long sample, at both window sizes,
// every list lists.js names has exactly one control to fold it, a button in its
// heading carrying aria-expanded. Pressing it hides the list's rows and sets
// aria-expanded to false; pressing it again shows them and sets it to true. No
// pop-up opens.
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
    const open = await shownRows(rows);
    expect(open, `${list.name}: rows shown while it is open`).toBeGreaterThan(0);

    await control.click();
    await expect(control).toHaveAttribute("aria-expanded", "false");
    expect(await shownRows(rows), `${list.name}: rows shown once it is folded`).toBe(0);
    await expect(page.locator("[role=dialog]:visible"), "a pop-up opened by the control that folds the list").toHaveCount(0);

    await control.click();
    await expect(control).toHaveAttribute("aria-expanded", "true");
    expect(await shownRows(rows), `${list.name}: rows shown once it is open again`).toBe(open);
    await expect(page.locator("[role=dialog]:visible"), "a pop-up opened by the control that folds the list").toHaveCount(0);
    expect(page.context().pages(), "a window opened by the control that folds the list").toHaveLength(1);
  });
}
