// The Design Documents page's tree (docs/designs/documents-pass.md, decision
// 17), on the documents sample, whose reading is
// internal/dashboard/testdata/fixtures/documents-tree.json: the summary of how
// much needs work, branches that open and close with a caret and start closed
// below level 1, each line its labels first and then its size, the filters
// and the switch, and each document's name linking to the dashboard's own page
// for that document, which a click with Cmd, Ctrl or the middle button is not
// taken from.
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample } = require("../samples");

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
    "3 documents need work: 1 found wrong and 2 to review. 2 of them can be worked now (14,839 bytes), and 1 is held until epic mode ends because no open epic covers it (40,211 bytes); each is released when the operator runs");
  await expect(page.locator("#documents-summary")).toContainText("or when an epic covering its code is named or extended");
  // Each branch's count says how many of its documents are held.
  await expect(line(page, "Dashboard").locator(".tree-count")).toHaveText(
    "2 under it2 documents directly under it; 3 here and below need work, of which 1 is held until epic mode ends.");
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

test("a contradiction between two product documents is quoted on both lines, each from its side, and marks neither", async ({ page }) => {
  await page.route(/\/api\/documents$/, async (route) => {
    const response = await route.fetch();
    const reading = await response.json();
    await route.fulfill({ response, json: { ...reading, unmarked: [{ lower: "sample-goals", upper: "brief", lower_passage: "For one person.", upper_passage: "For teams.",
      commit: "8f2c4e1a9b7d3c5e6f708192a3b4c5d6e7f80912", at: "2026-12-07T14:00:00Z", unmarked: true }] } });
  });
  await openTree(page);
  await line(page, "Product brief").locator("button.tree-caret").click();
  const after = " (read at 8f2c4e1a9b7d). Neither is marked as needing an update, because both are product documents; the Lead Product Manager, who owns both, moves it next.";
  await expect(line(page, "Product brief").locator(".document-contradiction")).toHaveText(
    "Contradicts sample-goals: this document says “For teams.”, where sample-goals says “For one person.”" + after);
  await expect(line(page, "Sample goals").locator(".document-contradiction")).toHaveText(
    "Contradicts brief: this document says “For one person.”, where brief says “For teams.”" + after);
  await expect(line(page, "Product brief").locator(".state-word")).toHaveText(["New version on its way: being written"]);
  await expect(page.locator("#documents-summary")).not.toContainText("contradict");
});

test("each line shows its labels first, then whether it is held, then its size against its limit", async ({ page }) => {
  await openTree(page);
  await line(page, "Dashboard").locator("button.tree-caret").click();

  const design = line(page, "One pass over the whole document set");
  const first = await design.locator(".document-entry > p").first().innerText();
  expect(first.indexOf("Partly built"), "how much is built is shown first").toBe(0);
  expect(first.indexOf("Disagrees with another document"), "a disagreement follows").toBeGreaterThan(0);
  expect(first.indexOf("Behind the code"), "being behind the code comes last").toBeGreaterThan(first.indexOf("Disagrees with another document"));
  expect(first.indexOf("held until epic mode ends"), "a document outside the open epics says it waits").toBeGreaterThan(0);
  await expect(design.locator(".document-held")).toContainText("`yoyo document update documents-pass`, or when an epic covering its code is named or extended");
  await expect(line(page, "How the tree page draws a branch").locator(".document-held")).toHaveCount(0);
  await expect(design.locator(".document-size")).toHaveText("40,211 of the 61,440 bytes a level 2 document may hold below its header.");
  await expect(line(page, "Working on yoyo itself").locator(".document-size")).toContainText("it is over its limit");
  await expect(line(page, "Working on yoyo itself").locator(".document-check")).toHaveText("It covers no code, so it is not checked against the code.");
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
  await expect(line(page, "Dashboard").locator(".document-check")).toContainText("Checked against the code: needs review.");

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

// The page for one document links to its parent near the top, above both
// views, and the link opens the parent in this same page; the overview, which
// has no parent, says so in words instead.
test("the page for one document links to its parent, and the overview says it has none", async ({ page }) => {
  await openSample(page, "documents", "/documents/documents-pass");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await page.locator("#about-switch").click();
  const parent = page.locator("#document-parent");
  await expect(parent).toHaveText("Part of: Dashboard");
  await expect(parent).toHaveAttribute("data-parent", "linked");
  const link = parent.getByRole("link", { name: "Dashboard", exact: true });
  await expect(link).toHaveAttribute("href", "/documents/dashboard");
  expect(await link.getAttribute("target")).toBeNull();
  // It is there whichever view is showing.
  await page.locator("#view-raw").click();
  await expect(link).toBeVisible();

  // Following it opens the part description in this same viewer, and it in
  // turn links to the overview.
  await link.click();
  await page.waitForURL((url) => url.pathname === "/documents/dashboard");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await expect(page.locator("#document-title")).toHaveText("Dashboard");
  const overview = parent.getByRole("link", { name: "Yoyodyne", exact: true });
  await expect(overview).toHaveAttribute("href", "/documents/overview");

  await overview.click();
  await page.waitForURL((url) => url.pathname === "/documents/overview");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await expect(parent).toHaveText("This is the overview, the top of the document tree, so it has no parent.");
  await expect(parent).toHaveAttribute("data-parent", "none");
  await expect(parent.getByRole("link")).toHaveCount(0);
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

// The page for one document opens on the formatted text where the build
// carries the Markdown library, and on the text as written, saying the
// formatted view is not available, where it does not
// (docs/designs/documents-pass-what-is-shown.md, Formatted and Raw). The
// library is a pinned file the harness brings in once its record is on main,
// so which of the two this build is decides which half below runs; the page
// says which it is in data-formatted, and each half holds it to everything
// that build must do.
test("the page for one document switches between the formatted text and the text as written", async ({ page }) => {
  await page.addInitScript(() => {
    window.violations = [];
    document.addEventListener("securitypolicyviolation", (event) => window.violations.push(event.violatedDirective));
  });
  await openSample(page, "documents", "/documents/documents-pass");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  const formattedButton = page.locator("#view-formatted");
  const rawButton = page.locator("#view-raw");
  const raw = page.locator("#document-text");
  const formatted = page.locator("#document-formatted");

  if ((await page.locator("#page").getAttribute("data-formatted")) !== "available") {
    // Without the library the page shows the text as written and says why.
    await expect(page.locator("#page")).toHaveAttribute("data-formatted", "unavailable");
    await expect(page.locator("#document-view-note")).toHaveText(
      "The formatted view is not available: the Markdown library is not in this build, so the text is shown as it is written.");
    await expect(formattedButton).toBeDisabled();
    await expect(rawButton).toHaveAttribute("aria-pressed", "true");
    await expect(page.locator("#page")).toHaveAttribute("data-view", "raw");
    await expect(raw).toBeVisible();
    await expect(raw).toContainText("<script>window.injected = true;</script>");
    await expect(formatted).toBeHidden();
    await expect(page.locator("#document-text-heading")).toHaveText("Text, as it is written");
    expect(await page.evaluate(() => window.injected)).toBeUndefined();
    expect(await page.evaluate(() => window.violations)).toEqual([]);
    return;
  }

  // Formatted is what the page opens on.
  await expect(page.locator("#page")).toHaveAttribute("data-view", "formatted");
  await expect(formattedButton).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("#document-text-heading")).toHaveText("Text, formatted");
  await expect(formatted).toBeVisible();
  await expect(raw).toBeHidden();
  await expect(page.locator("#document-view-note")).toBeHidden();

  // Headings, lists, tables, code and links.
  await expect(formatted.getByRole("heading", { level: 2, name: "17. The tree page" })).toBeVisible();
  await expect(formatted.getByRole("heading", { level: 3, name: "What a line shows" })).toBeVisible();
  // The first entry holds a nested list, so the top level is counted apart
  // from the entries nested under it.
  await expect(formatted.locator(":scope > ul > li")).toHaveText([/^built first/, "then its state", "then its size"]);
  await expect(formatted.locator(":scope > ul > li > ul > li")).toHaveText([/^its id and its kind/]);
  await expect(formatted.locator(":scope > ul > li > ul > li > ul > li")).toHaveText(["each in its own words"]);
  await expect(formatted.locator("ol > li")).toHaveText(["The first step", "The second step"]);
  await expect(formatted.locator("table th")).toHaveText(["Column", "What it says"]);
  await expect(formatted.locator("table td").first()).toHaveText("Built");
  await expect(formatted.locator("pre code")).toHaveText("yoyo document due");
  await expect(formatted.locator("p code")).toHaveText("needs review");
  await expect(formatted.locator("strong")).toHaveText("bold");

  // HTML in the text is shown as text and never run.
  await expect(formatted).toContainText("<script>window.injected = true;</script>");
  expect(await page.evaluate(() => window.injected)).toBeUndefined();

  // A relative link to a document in the tree leads to its page, keeping the
  // heading it names; an ordinary link, so Cmd or Ctrl opens a tab of its own.
  const part = formatted.getByRole("link", { name: "the part", exact: true });
  await expect(part).toHaveAttribute("href", "/documents/dashboard#rules-that-must-hold");
  expect(await part.getAttribute("target")).toBeNull();
  await expect(formatted.getByRole("link", { name: "the checks guide", exact: true })).toHaveAttribute("href", "/documents/running-the-checks");
  // A path that is no document in the tree, and a script link, are text.
  for (const words of ["a file that is no document", "a design that is not in the tree", "a script link"]) {
    await expect(formatted.getByRole("link", { name: words })).toHaveCount(0);
    await expect(formatted).toContainText(words);
  }
  // A link out of the dashboard opens a tab of its own.
  const forge = formatted.getByRole("link", { name: "the forge", exact: true });
  await expect(forge).toHaveAttribute("target", "_blank");
  await expect(forge).toHaveAttribute("rel", "noopener");
  await expect(formatted.getByRole("link", { name: "back to the tree page section" })).toHaveAttribute("href", "#17-the-tree-page");

  // The switch changes to the text as written and keeps it in the address,
  // so a reload opens the same view.
  await rawButton.click();
  await expect(page.locator("#page")).toHaveAttribute("data-view", "raw");
  await expect(rawButton).toHaveAttribute("aria-pressed", "true");
  await expect(raw).toBeVisible();
  await expect(formatted).toBeHidden();
  await expect(raw).toContainText("[the part](../parts/dashboard.md#rules-that-must-hold)");
  expect(new URL(page.url()).search).toBe("?view=raw");
  await page.reload();
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await expect(page.locator("#page")).toHaveAttribute("data-view", "raw");
  await expect(raw).toBeVisible();

  // And back.
  await formattedButton.click();
  await expect(page.locator("#page")).toHaveAttribute("data-view", "formatted");
  await expect(formatted).toBeVisible();
  expect(new URL(page.url()).search).toBe("");
  expect(await page.evaluate(() => window.violations)).toEqual([]);
});
