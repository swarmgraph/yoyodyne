// The section order check (docs/designs/dashboard-design.md, under "Browser
// tests"). On the busy and the long samples, the main page's section headings
// appear in the order sections.json lists, at both window sizes. The file records today's
// order, so this check passes on today's page; the change that reorders the
// page changes the file.
"use strict";

const { test, expect } = require("@playwright/test");
const { openLoaded } = require("../samples");
const { sections, shownHeadings } = require("../sections");

// The long sample is checked as well, because it is the one that shows every
// optional section, so a section only it carries is held to its place too.
for (const sample of ["busy", "long"]) {
  test(`the main page's sections are in the order sections.json lists, on the ${sample} sample`, async ({ page }) => {
    await openLoaded(page, sample);

    const shown = await shownHeadings(page);
    const expected = sections.filter((section) => !section.optional || shown.includes(section.heading)).map((section) => section.heading);
    expect(shown, "the headings of the sections the page shows, top to bottom").toEqual(expected);
    if (sample === "long") {
      expect(shown, "the long sample shows every section sections.json lists").toEqual(sections.map((section) => section.heading));
    }
  });
}
