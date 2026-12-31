// The labels under a document's title, the short word beside its name in the
// tree, and the same labels on the Design Documents page, on the
// documents-labels sample (internal/dashboard/fixtureserver/labels.go), which
// holds a document in every state a label can have.
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample } = require("../samples");

const planned = ["Planned, not built yet", "plain"];
const partly = ["Partly built", "waiting"];
const built = ["Built", "landed"];
const disagrees = ["Disagrees with another document", "waiting"];
const behind = ["Behind the code", "wrong"];
const onItsWay = (step) => ["New version on its way: " + step, "working"];
const yours = ["New version for you to approve", "wrong"];

// Each document's title, its labels in order, its word in the tree, and, for
// one partly built with agreed passages, how many have each word.
const documents = {
  "lending-goals": ["Lending goals", [yours], ""],
  "lending": ["Lending", [built, onItsWay("in the merge queue")], "Built"],
  "reminders": ["Reminders", [partly, onItsWay("being written")], "Partly", "1 built, 1 partly built, 1 planned, 1 not known yet"],
  "waiting-list": ["The waiting list", [planned, disagrees], "Planned"],
  "deposits": ["Deposits", [planned], "Planned"],
  "repairs": ["Repairs", [["Not stated", "plain"]], "Not stated"],
  "returns": ["Returns", [built, disagrees, onItsWay("in review")], "Built"],
  "notices": ["Notices", [built, behind, onItsWay("approved and not landed")], "Built"],
  "late-fees": ["Late fees", [partly, disagrees, behind], "Partly"],
  "donations": ["Donations", [["How much is built could not be read", "wrong"]], "Not read"],
};

const movedSays = "The code it plans to change has moved since this was written.";

// The page adds the year to a date in another year than its own clock's, so the
// clock is set to the year of the sample's records before any page opens.
test.beforeEach(async ({ page }) => {
  await page.clock.setFixedTime(new Date("2026-12-28T18:00:00Z"));
});

const openPassage = "Open the section it is about, “How long”";
const foundOn = " Found Dec 5, 10:30 PST.";
const planFound = "Found wrong with the plan: A reminder is planned by post." + foundOn + " " + openPassage;
const partFound = "Behind the code: A late fee is described as a flat sum." + foundOn + " Open where the part it is about begins: it runs from “How long” to “What is owed”";
const behindFound = "Behind the code: A reminder is described as sent by post." + foundOn + " " + openPassage;

async function openDocument(page, id) {
  await openSample(page, "documents-labels", "/documents/" + id);
  await expect(page.locator("#document-heading")).toContainText(documents[id][0]);
  await expect(page.locator("#about-switch")).not.toContainText("Unsettled in this document: not known");
}

// boxes is each state word in a place, as its words and its colour.
function boxes(place) {
  return place.locator(".state-word").evaluateAll((all) => all.map((word) => [word.textContent, word.className.match(/tone-(\w+)/)[1]]));
}

// openBranches opens every closed branch of a tree, so every document is drawn.
async function openBranches(tree) {
  const closed = tree.locator('button.tree-caret[aria-expanded="false"]:visible');
  while (await closed.count() > 0) {
    await closed.first().click();
  }
}

async function openLines(page) {
  if (await page.locator("#about-switch").getAttribute("aria-expanded") === "false") {
    await page.locator("#about-switch").click();
  }
}

for (const size of [{ width: 1366, height: 850 }, { width: 390, height: 844 }]) {
  test.describe(`at ${size.width} pixels`, () => {
    test.use({ viewport: size });

    test("every document has its labels under its title with everything folded, and nothing runs off the side", async ({ page }) => {
      for (const [id, [, labels, , counts]] of Object.entries(documents)) {
        await openDocument(page, id);
        await expect(page.locator("#about-lines"), id).toBeHidden();
        const line = page.locator("#document-labels");
        await expect(line.locator("li"), id).toHaveCount(labels.length + (counts ? 1 : 0));
        expect(await boxes(line), id).toEqual(labels);
        if (labels.length === 0) {
          await expect(line, id).toBeHidden();
          continue;
        }
        // Read out in order as one list, straight after the title.
        await expect(line, id).toMatchAriaSnapshot("- list \"How much is built, and where it stands\":\n" + labels.map(([says]) => says === yours[0] ? `  - listitem:\n    - button "${says}"` : `  - listitem: "${says}"`)
          .flatMap((item, at) => at === 0 && counts ? [item, `  - listitem: "${counts}"`] : [item]).join("\n"));
        expect(await line.evaluate((element) => element.previousElementSibling.id), id).toBe("document-heading");
        for (const box of await line.locator(".state-word").all()) {
          await expect(box, id).toBeInViewport({ ratio: 1 });
          expect(await box.evaluate((element) => element.getClientRects().length), id + ": a label is one whole box").toBe(1);
        }
        expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), id).toBeLessThanOrEqual(0);
      }
    });

    test("the Design Documents page shows the same labels", async ({ page }) => {
      await openSample(page, "documents-labels", "/documents");
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await openBranches(page.locator("#documents-tree"));
      for (const [title, labels] of Object.values(documents)) {
        const entry = page.locator(".document-entry").filter({ has: page.getByRole("link", { name: title, exact: true }) });
        await expect(entry, title).toHaveCount(1);
        expect(await boxes(entry), title).toEqual(labels);
      }
      const plan = page.locator(".document-entry").filter({ has: page.getByRole("link", { name: "The waiting list", exact: true }) });
      await expect(plan).toContainText(movedSays);
      await expect(plan).toContainText(planFound);
      const refused = page.locator(".document-entry").filter({ has: page.getByRole("link", { name: "Donations", exact: true }) });
      await expect(refused).toContainText("its header says \"half done\", which is none of the values it may hold");
      await expect(refused).toContainText("Where it stands against the code is not known, because its header could not be read.");
      await expect(plan).not.toContainText(/checked against the code|last check/i);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
    });
  });
}

test("the tree says how much of each is built in one word, with the whole phrase behind it", async ({ page }) => {
  await openDocument(page, "lending");
  const tree = page.locator("#tree");
  if (await tree.isHidden()) {
    await page.locator("#tree-switch").click();
  }
  await openBranches(tree);
  for (const [title, labels, short] of Object.values(documents)) {
    const says = tree.locator(".tree-entry-says").filter({ has: page.getByRole("link", { name: title, exact: true }) });
    await expect(says, title).toHaveCount(1);
    const word = says.locator(".state-word");
    await expect(word, title).toHaveCount(short ? 1 : 0);
    if (!short) {
      continue;
    }
    await expect(word, title).toHaveClass(new RegExp("tone-" + labels[0][1]));
    if (short === labels[0][0]) {
      await expect(word, title).toHaveText(short);
      continue;
    }
    await expect(word.locator("span").first(), title).toHaveText(short);
    await expect(word.locator("span").first(), title).toHaveAttribute("aria-hidden", "true");
    const whole = word.locator(".tree-heard");
    await expect(whole, title).toHaveText(labels[0][0]);
    const shown = () => whole.evaluate((element) => element.getBoundingClientRect().width > 20);
    expect(await shown(), title).toBe(false);
    await word.hover();
    expect(await shown(), title + ": under the pointer").toBe(true);
    await page.mouse.move(0, 0);
    expect(await shown(), title).toBe(false);
    await says.getByRole("link").focus();
    await page.keyboard.press("Tab");
    await expect(word, title).toBeFocused();
    expect(await shown(), title + ": from the keyboard").toBe(true);
  }
});

test("a planned document names what it disagrees with, and says nothing about being checked against the code", async ({ page }) => {
  await openDocument(page, "waiting-list");
  await expect(page.locator("#about-switch")).not.toContainText("Checked against the code");
  await openLines(page);
  await expect(page.locator("#document-built")).toHaveText("How much is built: Planned, not built yet. " + movedSays);
  await expect(page.locator("#document-unsettled-list li").first()).toContainText("Found wrong with the plan; 1 contradiction with another document.");
  await expect(page.locator("#document-check")).toHaveText(planFound);
  const row = page.locator("#document-disagrees-list li");
  await expect(row).toHaveText("Lending (design) says “A tool is lent for a week.”, where this document says “A tool is lent for a month.”");
  await expect(row.getByRole("link", { name: "Lending (design)" })).toHaveAttribute("href", /\/documents\/lending#/);
  const about = page.locator("#document-about");
  expect(await about.innerText()).not.toMatch(/checked against the code|its check|never checked|behind/i);
});

test("a disagreement and being behind the code are told apart, alone and together", async ({ page }) => {
  for (const [id, disagreement, check] of [
    ["returns", true, "Checked against the code: it covers no code"],
    ["notices", false, behindFound],
    ["late-fees", true, partFound],
  ]) {
    await openDocument(page, id);
    await openLines(page);
    await expect(page.locator("#document-disagrees-list li"), id).toHaveCount(disagreement ? 1 : 0);
    await expect(page.locator("#document-disagrees"), id).toBeVisible({ visible: disagreement });
    await expect(page.locator("#document-check"), id).toContainText(check);
    await expect(page.locator("#document-check"), id).not.toContainText("lent for");
  }
});

test("a partly built document says what is missing, or points to its own text, and a mark that cannot be read says why", async ({ page }) => {
  for (const [id, says] of [
    ["reminders", "How much is built: Partly built. Nobody can ask for a reminder by post yet."],
    ["late-fees", "How much is built: Partly built. The document's own text says which parts are built."],
    ["repairs", "How much is built: Not stated. Its header does not say how much of it is built."],
    ["donations", "How much is built: How much is built could not be read. The reason: its header says \"half done\", which is none of the values it may hold."],
  ]) {
    await openDocument(page, id);
    await openLines(page);
    await expect(page.locator("#document-built"), id).toHaveText(says);
  }
  await expect(page.locator("#document-check")).toHaveText("Checked against the code: not known, because its header could not be read.");
});

test("a planned document a check found untrue gives the reason, the date and the passage, and says where no reason was recorded", async ({ page }) => {
  for (const [id, says] of [["waiting-list", planFound], ["deposits", "Found wrong with the plan: The check that found this recorded no reason." + foundOn]]) {
    await openDocument(page, id);
    await openLines(page);
    await expect(page.locator("#document-check"), id).toHaveText(says);
    expect(await page.locator("#document-about").innerText(), id).not.toMatch(/checked against the code|its check|never checked|behind|needs? (an )?update/i);
  }
  await openDocument(page, "waiting-list");
  await openLines(page);
  await page.locator("#document-check").getByRole("link", { name: openPassage }).click();
  await expect(page).toHaveURL(/\/documents\/waiting-list#how-long$/);
  await expect(page.locator('#document-formatted [data-anchor="how-long"]')).toBeInViewport();
});

test("a document behind the code has one wording for it, folded and open, on both pages", async ({ page }) => {
  await openDocument(page, "notices");
  const whole = () => page.locator("#page").innerText();
  await expect(page.locator("#about-switch")).toContainText("Behind the code");
  expect(await whole()).not.toMatch(/needs? (an )?update/i);
  await openLines(page);
  await expect(page.locator("#document-check")).toHaveText(behindFound);
  await expect(page.locator("#document-unsettled")).toHaveText("Unsettled in this document: 1. Behind the code.");
  await expect(page.locator("#document-unsettled-list li").first()).toContainText("Behind the code.");
  expect(await whole()).not.toMatch(/needs? (an )?update/i);
  await openSample(page, "documents-labels", "/documents");
  const entry = page.locator(".document-entry").filter({ has: page.getByRole("link", { name: "Notices", exact: true }) });
  await expect(entry.locator(".document-check")).toHaveText(behindFound);
  expect(await whole()).not.toMatch(/needs? (an )?update/i);
});

test("a new version he has to approve opens the place where he does it, from both pages", async ({ page }) => {
  await openSample(page, "documents-waiting", "/documents/documents-pass");
  await page.locator("#document-labels").getByRole("button", { name: "New version for you to approve" }).click();
  await expect(page.locator("#waiting")).toBeVisible();
  await expect(page.locator("#waiting-entries").getByRole("button", { name: /^Approve/ }).first()).toBeVisible();
  await openSample(page, "documents-waiting", "/documents");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await openBranches(page.locator("#documents-tree"));
  const goals = page.getByRole("link", { name: "New version for you to approve" }).first();
  await page.goto(new URL(await goals.getAttribute("href"), page.url()).toString());
  await expect(page.locator("#waiting")).toBeVisible();
  await expect(page.locator("#waiting-entries").getByRole("button", { name: /^Approve/ }).first()).toBeVisible();
});
