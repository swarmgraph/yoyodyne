// The Design Documents page's tree (docs/designs/documents-pass.md, decision
// 17), on the documents sample, whose reading is
// internal/dashboard/testdata/fixtures/documents-tree.json: the summary of how
// much needs work, branches that open and close with a caret and start closed
// below level 1, each line built first and then state and size, the filters
// and the switch, and each document's name linking to the dashboard's own page
// for that document, which a click with Cmd, Ctrl or the middle button is not
// taken from.
"use strict";

const { test, expect } = require("@playwright/test");
const { openSample } = require("../samples");

// line is the tree line for the document titled title.
function line(page, title) {
  return page.locator(".tree-line").filter({ has: page.getByRole("link", { name: title, exact: true }) });
}

async function openTree(page) {
  await openSample(page, "documents", "/documents");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
}

test("the page sums up what needs work and draws the tree closed below level 1", async ({ page }) => {
  await openTree(page);

  // Held documents are counted apart from what can be worked now, each count
  // with its size, and the summary says how a held one is released.
  await expect(page.locator("#documents-summary")).toContainText(
    "3 documents need work: 1 an update and 2 a review. 2 of them can be worked now (14,839 bytes), and 1 is held until epic mode ends because no open epic covers it (40,211 bytes); each is released when the operator runs");
  await expect(page.locator("#documents-summary")).toContainText("or when an epic covering its code is named or extended");
  // Each branch's count says how many of its documents are held.
  await expect(line(page, "Dashboard").locator(".tree-count")).toHaveText(
    "2 documents directly under it; 3 here and below need work, of which 1 is held until epic mode ends.");
  // Level 0 and level 1 are shown; level 2 waits behind its branch's caret.
  await expect(page.getByRole("link", { name: "Yoyodyne", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Dashboard", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "The merge queue", exact: true })).toBeVisible();
  await expect(page.getByText("Not placed in the document tree yet")).toBeVisible();
  await expect(page.getByRole("link", { name: "Product brief", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "One pass over the whole document set", exact: true })).toHaveCount(0);

  const caret = line(page, "Dashboard").locator("button.tree-caret");
  await expect(caret).toHaveAttribute("aria-expanded", "false");
  await caret.click();
  await expect(caret).toHaveAttribute("aria-expanded", "true");
  await expect(page.getByRole("link", { name: "One pass over the whole document set", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Working on yoyo itself", exact: true })).toBeVisible();
  // A branch opened stays a branch of its own: what is under it is still closed.
  await expect(page.getByRole("link", { name: "How the tree page draws a branch", exact: true })).toHaveCount(0);

  await caret.click();
  await expect(caret).toHaveAttribute("aria-expanded", "false");
  await expect(page.getByRole("link", { name: "One pass over the whole document set", exact: true })).toHaveCount(0);
});

test("each line shows built first, then its state, then its size against its limit", async ({ page }) => {
  await openTree(page);
  await line(page, "Dashboard").locator("button.tree-caret").click();

  const design = line(page, "One pass over the whole document set");
  const first = await design.locator(".document-entry > p").first().innerText();
  expect(first.indexOf("[partly built]"), "built is shown first").toBe(0);
  expect(first.indexOf("needs update"), "the state follows built").toBeGreaterThan(first.indexOf("[partly built]"));
  expect(first.indexOf("held until epic mode ends"), "a document outside the open epics says it waits").toBeGreaterThan(0);
  await expect(design.locator(".document-held")).toContainText("`yoyo document update documents-pass`, or when an epic covering its code is named or extended");
  await expect(line(page, "How the tree page draws a branch").locator(".document-held")).toHaveCount(0);
  await expect(design.locator(".document-size")).toHaveText("40,211 of the 61,440 bytes a level 2 document may hold below its header.");
  await expect(line(page, "Working on yoyo itself").locator(".document-size")).toContainText("it is over its limit");
  await expect(line(page, "Working on yoyo itself").locator(".document-state")).toHaveText("covers no code");
  // The Compare and Open links the line had before the tree are still there.
  await expect(design.getByRole("link", { name: "Compare the changes since" })).toBeVisible();
  await expect(design.getByRole("link", { name: "Open in VS Code" })).toBeVisible();
});

test("the filters and the switch show only the documents asked for", async ({ page }) => {
  await openTree(page);
  const filter = page.locator("#documents-filter");
  const names = () => page.locator(".document-name");

  await filter.selectOption("needs update");
  await expect(page.getByRole("link", { name: "One pass over the whole document set", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "The merge queue", exact: true })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Product brief", exact: true })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "How the tree page draws a branch", exact: true })).toHaveCount(0);

  await filter.selectOption("needs review");
  await expect(page.getByRole("link", { name: "How the tree page draws a branch", exact: true })).toBeVisible();
  await expect(line(page, "Dashboard").locator(".document-state").first()).toHaveText("needs review");

  await filter.selectOption("either");
  await expect(page.getByRole("link", { name: "One pass over the whole document set", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "How the tree page draws a branch", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "The merge queue", exact: true })).toHaveCount(0);

  // Only what can be worked now: the design outside the open epics is drawn
  // only as the branch its workable child hangs from, and nothing current is.
  await page.locator("#documents-workable").check();
  await expect(page.getByRole("link", { name: "How the tree page draws a branch", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Dashboard", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Working on yoyo itself", exact: true })).toHaveCount(0);

  await filter.selectOption("all");
  await page.locator("#documents-workable").uncheck();
  await expect(names()).toHaveCount(4);
});

test("a document's name links to its own page, which shows that one document", async ({ page }) => {
  await openTree(page);
  await line(page, "Dashboard").locator("button.tree-caret").click();
  const name = page.getByRole("link", { name: "One pass over the whole document set", exact: true });
  await expect(name).toHaveAttribute("href", "/documents/documents-pass");
  await expect(name).toHaveAttribute("target", "_blank");

  // A click with Cmd, Ctrl or the middle button is left to the browser:
  // nothing the page put on the link or its line cancels it. The listener
  // below runs after every one the page put there, notes whether any of them
  // cancelled the click, and then cancels it itself so no tab opens here.
  const cancelled = await name.evaluate((link) => {
    const seen = [];
    const note = (event) => {
      seen.push(event.type + (event.ctrlKey ? "+ctrl" : "") + (event.metaKey ? "+meta" : "") + ":" + event.defaultPrevented);
      event.preventDefault();
    };
    document.addEventListener("click", note);
    document.addEventListener("auxclick", note);
    const options = { bubbles: true, cancelable: true, view: window };
    link.dispatchEvent(new MouseEvent("click", { ...options, metaKey: true }));
    link.dispatchEvent(new MouseEvent("click", { ...options, ctrlKey: true }));
    link.dispatchEvent(new MouseEvent("auxclick", { ...options, button: 1 }));
    document.removeEventListener("click", note);
    document.removeEventListener("auxclick", note);
    return seen;
  });
  expect(cancelled).toEqual(["click+meta:false", "click+ctrl:false", "auxclick:false"]);

  // The address the link points at shows that one document by itself.
  const address = await name.getAttribute("href");
  await openSample(page, "documents", address);
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await expect(page.locator("#document-title")).toHaveText("One pass over the whole document set");
  await expect(page.locator("#document-where")).toContainText("docs/designs/documents-pass.md");
  await expect(page.locator("#document-where")).toContainText("commit 8f2c4e1a9b7d");
  await expect(page.locator("#document-header")).toContainText("id: documents-pass");
  await expect(page.locator("#document-text")).toContainText("## 17. The tree page");
  await expect(page.locator("#document-text")).toContainText("Every branch opens and closes with a caret.");
});

test("an id that names no document gets the answer for a path the dashboard does not serve", async ({ page }) => {
  await openSample(page, "documents", "/documents/nobody-wrote-this");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "error");
  await expect(page.locator("#problem")).toHaveText("nothing is served at that path");
});

test("a click with Cmd or Ctrl on a name opens the document in a tab of its own", async ({ page, context }, testInfo) => {
  // Chromium started as one process closes when a second page opens
  // (playwright.config.js), so this runs only where it is not started so.
  test.skip(process.env.DASHBOARD_BROWSER_ONE_PROCESS === "1", "Chromium as one process cannot open a second tab");
  test.skip(testInfo.project.name !== "desktop", "a tab of its own is a desktop window's");
  await openTree(page);
  await line(page, "Dashboard").locator("button.tree-caret").click();
  const opened = context.waitForEvent("page");
  await page.getByRole("link", { name: "One pass over the whole document set", exact: true }).click({ modifiers: ["ControlOrMeta"] });
  const tab = await opened;
  // A tab opened from a link starts at about:blank and then goes to the
  // link's address, so the test waits for that address rather than the first
  // page the tab loads.
  await tab.waitForURL((url) => url.pathname === "/documents/documents-pass");
  expect(new URL(tab.url()).pathname).toBe("/documents/documents-pass");
  expect(new URL(page.url()).pathname, "the tree page stays where it was").toBe("/documents");
  await expect(tab.locator("#document-title")).toHaveText("One pass over the whole document set");
});
