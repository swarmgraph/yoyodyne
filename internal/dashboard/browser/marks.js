// How a check marks a test that today's page fails as expected to fail
// (docs/designs/dashboard-design.md, under "Browser tests", where no test is
// marked as expected to fail on main). Each spec keeps its own marks beside its
// tests, so the marks are the plain record of what the page still gets wrong. A
// marked test passes while the page still has the problem and fails as soon as
// the page no longer does, so the change that cures it has to remove its mark.
"use strict";

const { test } = require("@playwright/test");

// failsToday marks the running test as expected to fail when marks names it,
// in the windows its mark names or in both where it names none. A mark is
// { reason, windows }, where windows lists "desktop", "phone", or both.
function failsToday(marks, name) {
  const mark = marks[name];
  if (!mark) {
    return;
  }
  const window = test.info().project.name;
  if (mark.windows && !mark.windows.includes(window)) {
    return;
  }
  test.fail(true, mark.reason);
}

// marksNameTests refuses, when a spec loads, a mark naming no test of that
// spec, so a list or section renamed in lists.js or sections.json cannot leave
// its mark behind, and the marks stay a true record.
function marksNameTests(marks, names) {
  for (const name of Object.keys(marks)) {
    if (!names.includes(name)) {
      throw new Error(`a mark names ${JSON.stringify(name)}, which no test here checks; rename or remove the mark`);
    }
  }
}

// The design pass over the page names the fix for each problem these checks
// find; a mark's reason points there.
const designPass = "the dashboard design pass (yoyodyne-9515.2, docs/designs/dashboard-design.md)";

module.exports = { failsToday, marksNameTests, designPass };
