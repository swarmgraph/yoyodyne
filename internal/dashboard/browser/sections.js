// The main page's sections as sections.json records them, and how a test finds
// the ones the page shows.
"use strict";

const { sections } = require("./sections.json");

// shownHeadings is the heading of every section the main page shows, top to
// bottom: the sections of the ready page, leaving out the pop-ups, which are
// not sections, and any section the page hides.
async function shownHeadings(page) {
  return page.locator("#page > .state-ready > section").evaluateAll((all) =>
    all
      .filter((section) => section.checkVisibility())
      .map((section) => {
        const heading = section.querySelector("h2");
        return heading ? heading.textContent.replace(/\s+/g, " ").trim() : "(a section with no heading: " + section.id + ")";
      }),
  );
}

// sectionNamed is the section of the main page whose heading reads heading.
function sectionNamed(page, heading) {
  return page.locator("#page > .state-ready > section").filter({
    has: page.locator("h2").getByText(heading, { exact: true }),
  });
}

module.exports = { sections, shownHeadings, sectionNamed };
