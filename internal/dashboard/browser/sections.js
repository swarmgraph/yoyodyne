// The main page's sections as sections.json records them, and how a test finds
// the ones the page shows.
"use strict";

const { sections } = require("./sections.json");

// shownHeadings is the heading of every section the main page shows, top to
// bottom: the sections of the ready page, leaving out the pop-ups, which are
// not sections, and any section the page hides. A heading that carries a
// count beside its name, as Waiting on you does, holds the name in an element
// of class heading-name, and the name alone is what is read.
async function shownHeadings(page) {
  return page.locator("#page > .state-ready > section").evaluateAll((all) =>
    all
      .filter((section) => section.checkVisibility())
      .map((section) => {
        const heading = section.querySelector("h2");
        if (!heading) {
          return "(a section with no heading: " + section.id + ")";
        }
        const name = heading.querySelector(".heading-name") || heading;
        return name.textContent.replace(/\s+/g, " ").trim();
      }),
  );
}

// sectionNamed is the section of the main page whose heading's name reads
// heading.
function sectionNamed(page, heading) {
  return page.locator("#page > .state-ready > section").filter({
    has: page.locator("h2").getByText(heading, { exact: true }),
  });
}

module.exports = { sections, shownHeadings, sectionNamed };
