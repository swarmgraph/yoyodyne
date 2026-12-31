// The filter on the documents (assets/document-filter.js), in the tree beside a
// document and on the Design Documents list, on the documents-labels sample
// (internal/dashboard/fixtureserver/labels.go). There the overview holds every
// document but two: Late fees sits under Returns, and Deposits under The
// waiting list.
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample } = require("../samples");

const reading = "lending";
const places = [
  { name: "beside a document", path: "/documents/" + reading, names: "#tree .tree-name:visible", quiet: "#tree .tree-quiet .tree-name:visible", key: "yoyo-document-tree-filter", here: ["Lending"] },
  { name: "on the list", path: "/documents", names: "#documents-tree .document-name", quiet: "#documents-tree .tree-quiet > .tree-line .document-name", key: "yoyo-documents-list-filter", here: [] },
];

async function open(page, place, query) {
  await openSample(page, "documents-labels", place.path + (query || ""));
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  if (place.here.length > 0 && await page.locator("#tree").isHidden()) {
    await page.locator("#tree-switch").click();
  }
  await expect(page.locator("#document-filter-says")).not.toHaveText("");
}

async function choose(page, ...choices) {
  if (await page.locator("#document-filter-menu").isHidden()) {
    await page.locator("#document-filter").click();
  }
  for (const choice of choices) {
    await page.locator("#document-filter-menu").getByRole("checkbox", { name: choice }).click();
  }
  await page.keyboard.press("Escape");
}

const says = (page) => page.locator("#document-filter-says");
const sorted = (page, where) => expect.poll(async () => (await page.locator(where).allInnerTexts()).sort());

// shows holds the tree to the matches, the parents kept in quieter text, and,
// beside a document, the one being read.
async function shows(page, place, matches, parents) {
  const quiet = [...new Set(parents.concat(place.here.filter((title) => !matches.includes(title))))];
  await sorted(page, place.quiet).toEqual(quiet.slice().sort());
  await sorted(page, place.names).toEqual(matches.concat(quiet).sort());
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
}

const top = "The tool library";

for (const place of places) {
  test.describe(place.name, () => {
    test("each choice, and two together, show their matches, the parents and the counts", async ({ page }) => {
      await open(page, place);
      await expect(says(page)).toHaveText("Every document: 11.");
      await page.locator("#document-filter").click();
      await expect(page.locator("#document-filter-menu .check")).toHaveText(
        ["Planned2", "Partly built2", "Built3", "Not stated1", "Disagrees with another document3", "Behind the code2"]);
      await page.keyboard.press("Escape");
      const untold = ". 1 more could not be told, because its header could not be read.";
      for (const [choices, line, matches, parents] of [
        [["Planned"], "Planned: 2 of 11" + untold, ["The waiting list", "Deposits", "Donations"], [top]],
        [["Partly built"], "Partly built: 2 of 11" + untold, ["Reminders", "Late fees", "Donations"], [top, "Returns"]],
        [[/^Built/], "Built: 3 of 11" + untold, ["Lending", "Returns", "Notices", "Donations"], [top]],
        [["Not stated"], "Not stated: 1 of 11" + untold, ["Repairs", "Donations"], [top]],
        [["Disagrees"], "Disagrees with another document: 3 of 11" + untold, ["The waiting list", "Returns", "Late fees", "Donations"], [top]],
        [["Behind the code"], "Behind the code: 2 of 11" + untold, ["Notices", "Late fees", "Donations"], [top, "Returns"]],
        [["Planned", "Partly built"], "Planned or Partly built: 4 of 11" + untold, ["The waiting list", "Deposits", "Reminders", "Late fees", "Donations"], [top, "Returns"]],
        [["Partly built", "Behind the code"], "Partly built, and Behind the code: 1 of 11" + untold, ["Late fees", "Donations"], [top, "Returns"]],
      ]) {
        await choose(page, ...choices);
        await expect(says(page)).toHaveText(line);
        await shows(page, place, matches, parents);
        await page.getByRole("button", { name: "Clear the filter" }).click();
        await expect(says(page)).toHaveText("Every document: 11.");
      }
    });

    test("nothing matching is said, clearing puts the folding back, and a reload and a link show the same", async ({ page }) => {
      await open(page, place);
      const tree = page.locator(place.here.length > 0 ? "#tree" : "#documents-tree");
      // The reader opens one branch and leaves the other closed.
      const carets = () => tree.locator("button.tree-caret:visible").evaluateAll((all) => all.map((caret) => [caret.getAttribute("aria-label").replace(/^(Open|Close) /, ""), caret.getAttribute("aria-expanded")]));
      await tree.getByRole("button", { name: /Returns$/ }).click();
      const folded = await carets();
      expect(folded.map((each) => each[1]).sort()).toEqual(["false", "true", "true"]);

      await choose(page, "Not stated", "Behind the code");
      await expect(says(page)).toHaveText("Not stated, and Behind the code: 0 of 11. No document matches. 1 could not be told, because its header could not be read.");
      await shows(page, place, ["Donations"], [top]);
      await expect(page.getByRole("button", { name: "Clear the filter" })).toBeVisible();
      await page.getByRole("button", { name: "Clear the filter" }).click();
      await expect(says(page)).toHaveText("Every document: 11.");
      expect(await carets()).toEqual(folded);

      // A branch closed while the filter is on is not closed once it is cleared.
      await choose(page, "Partly built");
      await tree.getByRole("button", { name: /Returns$/ }).click();
      await expect(tree.getByRole("link", { name: "Late fees", exact: true })).toBeHidden();
      await page.getByRole("button", { name: "Clear the filter" }).click();
      await expect.poll(carets).toEqual(folded);

      await choose(page, "Partly built", "Disagrees");
      const line = "Partly built, and Disagrees with another document: 1 of 11. 1 more could not be told, because its header could not be read.";
      await expect(says(page)).toHaveText(line);
      const link = page.url();
      expect(link).toContain("show=partly-built,disagrees");
      await page.reload();
      await expect(says(page)).toHaveText(line);
      // Kept in this browser for this place alone, whatever the address says.
      await open(page, place);
      await expect(says(page)).toHaveText(line);
      const other = places.find((each) => each !== place);
      await open(page, other);
      await expect(says(page)).toHaveText("Every document: 11.");
      // A browser that never chose anything shows what the link names.
      await page.evaluate((key) => window.localStorage.removeItem(key), place.key);
      await open(page, place, new URL(link).search);
      await expect(says(page)).toHaveText(line);
      await shows(page, place, ["Late fees", "Donations"], [top, "Returns"]);
    });

    test("it works from the keyboard and for a screen reader", async ({ page }) => {
      await open(page, place);
      const button = page.getByRole("button", { name: "Filter", exact: true });
      await button.focus();
      await page.keyboard.press("Enter");
      await expect(button).toHaveAttribute("aria-expanded", "true");
      await expect(page.getByRole("group", { name: "Which documents to show" })).toBeVisible();
      const box = page.getByRole("checkbox", { name: "Behind the code" });
      for (let presses = 0; presses < 12 && !(await box.evaluate((element) => element === document.activeElement)); presses += 1) {
        await page.keyboard.press("Tab");
      }
      await page.keyboard.press("Space");
      await expect(box).toBeChecked();
      await expect(box).toBeFocused();
      await expect(page.getByRole("status").filter({ hasText: "Behind the code: 2 of 11." })).toBeVisible();
      const menu = await page.locator("#document-filter-menu").boundingBox();
      expect(menu.x).toBeGreaterThanOrEqual(0);
      expect(menu.x + menu.width).toBeLessThanOrEqual(page.viewportSize().width);
      await page.keyboard.press("Escape");
      await expect(page.locator("#document-filter-menu")).toBeHidden();
      await expect(page.locator("#document-filter")).toBeFocused();
      await page.keyboard.press("Tab");
      await page.keyboard.press("Enter");
      await expect(says(page)).toHaveText("Every document: 11.");
    });

    test("the names of the documents that could not be told open from the line, by keyboard, and nothing is said where every header is read", async ({ page }) => {
      await open(page, place, "?show=behind");
      const opens = page.locator("#document-filter-says").getByRole("button", { name: "1 more could not be told, because its header could not be read." });
      const link = page.locator("#document-filter-untold").getByRole("link", { name: "Donations", exact: true });
      await expect(link).toBeHidden();
      await opens.focus();
      await page.keyboard.press("Enter");
      await expect(opens).toHaveAttribute("aria-expanded", "true");
      await page.keyboard.press("Tab");
      await expect(link).toBeFocused();
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
      await page.keyboard.press("Enter");
      await expect(page.locator("#document-title")).toHaveText("Donations");
      expect(page.url()).toContain("show=behind");

      await page.route("**/api/document-filter*", async (route) => {
        const response = await route.fetch();
        const body = await response.json();
        delete body.untold;
        delete body.untold_says;
        await route.fulfill({ response, json: body });
      });
      await open(page, place, "?show=behind");
      await expect(says(page)).toHaveText("Behind the code: 2 of 11.");
      await expect(page.locator("#document-filter-untold")).toBeHidden();
    });

    test("where the filter cannot be read it says so and hides nothing", async ({ page }) => {
      await page.route("**/api/document-filter*", (route) => route.fulfill({ status: 500, contentType: "application/json", body: JSON.stringify({ error: "a made-up failure" }) }));
      await open(page, place, "?show=planned");
      await expect(says(page)).toHaveText("The filter could not be read (a made-up failure), so nothing is hidden.");
      await expect(page.locator(place.quiet)).toHaveCount(0);
      await expect(page.locator(place.names).filter({ hasText: "Notices" })).toBeVisible();
    });
  });
}

test("opening a match, and then one outside the filter through a link, keeps the filter and marks the open document", async ({ page }) => {
  const [place] = places;
  await open(page, place);
  await choose(page, "Planned");
  await page.locator("#tree").getByRole("link", { name: "The waiting list", exact: true }).click();
  await expect(page.locator("#document-title")).toHaveText("The waiting list");
  await expect(says(page)).toContainText("Planned: 2 of 11");
  await expect(page.locator("#tree")).not.toContainText("Does not match the filter");
  if (await page.locator("#about-lines").isHidden()) {
    await page.locator("#about-switch").click();
  }
  await page.locator("#document-disagrees-list").getByRole("link", { name: "Lending (design)" }).click();
  await expect(page.locator("#document-title")).toHaveText("Lending");
  await expect(says(page)).toContainText("Planned: 2 of 11");
  if (await page.locator("#tree").isHidden()) {
    await page.locator("#tree-switch").click();
  }
  const here = page.locator('#tree .tree-entry-head[data-here="true"]');
  await expect(here.getByRole("link", { name: "Lending", exact: true })).toBeVisible();
  await expect(here).toContainText("Does not match the filter");
});

test("search beside a document and the filter both hold", async ({ page }) => {
  const [place] = places;
  await open(page, place);
  const found = page.locator("#search-results .search-list a");
  await page.locator("#search-words").fill("lent for a month");
  await expect(found).toHaveText(["Late fees (part)", "Returns (part)", "The waiting list (design)"]);
  await choose(page, "Planned");
  await expect(found).toHaveText(["The waiting list (design)"]);
  await expect(page.locator("#search-results .search-count").first()).toContainText("and shown by the filter");
  await choose(page, "Behind the code");
  await expect(found).toHaveCount(0);
  await page.getByRole("button", { name: "Clear the filter" }).click();
  await expect(found).toHaveCount(3);
});

test("the list's own choices and the filter both hold", async ({ page }) => {
  await open(page, places[1]);
  await page.locator("#documents-filter").selectOption("needs update");
  await choose(page, /^Built/);
  await shows(page, places[1], ["Returns", "Notices"], [top]);
});
