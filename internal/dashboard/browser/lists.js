// The lists the main page draws as rows, as the checks for folding and for
// how much a list shows on load (docs/designs/dashboard-design.md, under
// "Browser tests") find them on the long sample. Each
// is one test, so a failure names the list it found.
//
// A list is found by three parts of the page:
//
//   - its region: the part of the page the list and its controls sit in;
//   - its heading: where the one control that folds it belongs;
//   - its rows: one element for each entry.
//
// holds is how many entries the long sample gives the list
// (internal/dashboard/fixtureserver/long.go), which is how many rows it must
// show once every row is shown. A change that moves a list, gives it a heading
// of its own, or changes how long the long sample makes it changes it here.
"use strict";

// The most rows a list shows when the page loads, one constant so the design
// pass over the page (docs/designs/dashboard-design.md, under "Rules for the
// page") can change
// it in one place.
const rowsOnLoad = 10;

// summaryAnswer is the lines under one of the summary's answers, found by the
// answer's heading.
function summaryAnswer(term, holds) {
  return {
    name: "Summary: " + term,
    holds,
    find(page) {
      const region = page.locator("#summary-answers .answer").filter({
        has: page.locator("dt").getByText(term, { exact: true }),
      });
      return { region, heading: region.locator("dt"), rows: region.locator(".answer-lines > li") };
    },
  };
}

// panelList is a list the page's shell holds under its id, in a block of its
// own with its heading and its Show all line.
function panelList(name, id, holds) {
  return {
    name,
    holds,
    find(page) {
      const region = page.locator("#" + id + "-block");
      return { region, heading: page.locator("#" + id + "-head"), rows: page.locator("#" + id + " > li") };
    },
  };
}

// problemKind is one kind of problem in the Problems section.
function problemKind(name, kind, holds) {
  return {
    name: "Problems: " + name,
    holds,
    find(page) {
      const region = page.locator("#factory-kinds .problem-kind-" + kind);
      return { region, heading: region.locator(":scope > .problem-kind-heading"), rows: region.locator(":scope > .held-list > li") };
    },
  };
}

// blockedGroup is one group of the Blocked list, by whom it waits on: the
// operator's in the section Waiting on you, every other in Waiting on a
// decision.
function blockedGroup(name, group, holds) {
  return {
    name,
    group,
    holds,
    find(page) {
      const region = page.locator(`#yours-list [data-blocked-group="${group}"], #waiting-groups [data-blocked-group="${group}"]`);
      return { region, heading: region.locator(":scope > .problem-kind-heading"), rows: region.locator(":scope > .held-list > li") };
    },
  };
}

// heldEntry is the rows under the first entry of a section's list whose
// entry carries a list of its own: a merge queue's changes, the MCP calls'
// tools.
function heldEntry(name, list, holds) {
  return {
    name,
    holds,
    find(page) {
      const region = page.locator("#" + list + " > li").first();
      return { region, heading: region.locator(":scope > .held-title"), rows: region.locator(":scope > .held-list > li") };
    },
  };
}

// epicList is one list on an open epic's card, by the key the page gives it.
// The lists inside an epic's history are not here: the history opens closed,
// so its lists are checked by tests/epics.spec.js instead.
function epicList(name, key, holds) {
  return {
    name: "Open epics: " + name,
    holds,
    find(page) {
      const region = page.locator(`#epic-cards [data-list="${key}"]`);
      return { region, heading: region.locator(":scope > h4"), rows: region.locator(":scope > ul > li") };
    },
  };
}

const lists = [
  summaryAnswer("Landed", 50),
  summaryAnswer("In progress", 160),
  summaryAnswer("Blocked", 10),
  summaryAnswer("Ended without landing", 1),
  panelList("Usage readings", "usage-limits", 2),
  panelList("Unhandled reports", "unhandled-reports", 4),
  panelList("Documents being published", "publishing-list", 50),
  panelList("Roles at work", "turns", 50),
  problemKind("Stalled", "stalled", 4),
  blockedGroup("Waiting on you", "yours", 50),
  epicList("running now", "epic-yoyodyne-ep1-running", 2),
  epicList("waiting on the operator", "epic-yoyodyne-ep3-waits-operator", 2),
  blockedGroup("Waiting on the Lead Product Manager", "product-manager", 50),
  blockedGroup("Waiting on the architect", "architect", 50),
  blockedGroup("Waiting on the development manager", "development-manager", 50),
  problemKind("Slowed", "degraded", 14),
  panelList("Program managers", "managers-list", 50),
  panelList("Items the operator raised on purpose", "raised-items", 50),
  heldEntry("Merge queue for main", "queues-list", 63),
  heldEntry("MCP calls by tool", "mcp-list", 51),
  heldEntry("Intake queries", "intake-list", 50),
];

// shownRows counts the rows a person can see: laid out, with a size, and not
// hidden by the hidden attribute, a closed details element, or the stylesheet.
async function shownRows(rows) {
  return rows.evaluateAll((all) =>
    all.filter((row) => {
      const box = row.getBoundingClientRect();
      return row.checkVisibility({ visibilityProperty: true, opacityProperty: true }) && box.width > 0 && box.height > 0;
    }).length,
  );
}

module.exports = { lists, rowsOnLoad, shownRows };
