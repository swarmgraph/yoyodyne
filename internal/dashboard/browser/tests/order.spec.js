// The section order check (docs/designs/dashboard-design.md, under "Browser
// tests"). On the busy sample, the main page's section headings appear in the
// order sections.json lists, at both window sizes. The file records today's
// order, so this check passes on today's page; the change that reorders the
// page changes the file.
"use strict";

const { test, expect } = require("@playwright/test");
const { openLoaded } = require("../samples");
const { sections, shownHeadings } = require("../sections");

test("the main page's sections are in the order sections.json lists", async ({ page }) => {
  await openLoaded(page, "busy");

  const shown = await shownHeadings(page);
  const expected = sections.filter((section) => !section.optional || shown.includes(section.heading)).map((section) => section.heading);
  expect(shown, "the headings of the sections the page shows, top to bottom").toEqual(expected);
});
