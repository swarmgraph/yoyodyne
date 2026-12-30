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

// Each document's title, its labels in order, and its word in the tree.
const documents = {
  "lending-goals": ["Lending goals", [], ""],
  "lending": ["Lending", [built], "Built"],
  "reminders": ["Reminders", [partly], "Partly"],
  "waiting-list": ["The waiting list", [planned, disagrees], "Planned"],
  "repairs": ["Repairs", [["Not stated", "plain"]], "Not stated"],
  "returns": ["Returns", [built, disagrees], "Built"],
  "notices": ["Notices", [built, behind], "Built"],
  "late-fees": ["Late fees", [partly, disagrees, behind], "Partly"],
  "donations": ["Donations", [["How much is built could not be read", "wrong"]], "Not read"],
};

const movedSays = "The code it plans to change has moved since this was written.";

const planFound = "This was found wrong with the plan by the check after the landing of 8f2c4e1a9b7d: a reminder is planned by post.";

async function openDocument(page, id) {
  await openSample(page, "documents-labels", "/documents/" + id);
  await expect(page.locator("#document-heading")).toContainText(documents[id][0]);
  await expect(page.locator("#about-switch")).not.toContainText("Unsettled in this document: not known");
}

// boxes is each state word in a place, as its words and its colour.
function boxes(place) {
  return place.locator(".state-word").evaluateAll((all) => all.map((word) => [word.textContent, word.className.match(/tone-(\w+)/)[1]]));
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
      for (const [id, [, labels]] of Object.entries(documents)) {
        await openDocument(page, id);
        await expect(page.locator("#about-lines"), id).toBeHidden();
        const line = page.locator("#document-labels");
        await expect(line.locator("li"), id).toHaveCount(labels.length);
        expect(await boxes(line), id).toEqual(labels);
        if (labels.length === 0) {
          await expect(line, id).toBeHidden();
          continue;
        }
        // Read out in order as one list, straight after the title.
        await expect(line, id).toMatchAriaSnapshot("- list \"How much is built, and where it stands\":\n" + labels.map(([says]) => "  - listitem: " + says).join("\n"));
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
      for (const [title, labels] of Object.values(documents)) {
        const entry = page.locator(".document-entry").filter({ has: page.getByRole("link", { name: title, exact: true }) });
        expect(await boxes(entry), title).toEqual(labels);
      }
      const plan = page.locator(".document-entry").filter({ has: page.getByRole("link", { name: "The waiting list", exact: true }) });
      await expect(plan).toContainText(movedSays);
      await expect(plan).toContainText("It needs an update. " + planFound);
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
  await expect(page.locator("#document-unsettled-list li").first()).toContainText("It needs an update. " + planFound.replace(/\.$/, "; 1 contradiction with another document."));
  const row = page.locator("#document-disagrees-list li");
  await expect(row).toHaveText("Lending (design) says “A tool is lent for a week.”, where this document says “A tool is lent for a month.”");
  await expect(row.getByRole("link", { name: "Lending (design)" })).toHaveAttribute("href", /\/documents\/lending#/);
  const about = page.locator("#document-about");
  expect(await about.innerText()).not.toMatch(/checked against the code|its check|never checked|behind/i);
});

test("a disagreement and being behind the code are told apart, alone and together", async ({ page }) => {
  for (const [id, disagreement, check] of [
    ["returns", true, "Checked against the code: it covers no code"],
    ["notices", false, "Checked against the code: needs update, because the last check found the reminder described as sent by post."],
    ["late-fees", true, "Checked against the code: needs update, because the last check found the reminder described as sent by post."],
  ]) {
    await openDocument(page, id);
    await openLines(page);
    await expect(page.locator("#document-disagrees-list li"), id).toHaveCount(disagreement ? 1 : 0);
    await expect(page.locator("#document-disagrees"), id).toBeVisible({ visible: disagreement });
    await expect(page.locator("#document-check"), id).toContainText(check);
    await expect(page.locator("#document-check"), id).not.toContainText("lent for");
  }
});

test("a partly built document points to its own text, and a mark that cannot be read says why", async ({ page }) => {
  for (const [id, says] of [
    ["reminders", "How much is built: Partly built. The document's own text says which parts are built."],
    ["repairs", "How much is built: Not stated. Its header does not say how much of it is built."],
    ["donations", "How much is built: How much is built could not be read. The reason: its header says \"half done\", which is none of the values it may hold."],
  ]) {
    await openDocument(page, id);
    await openLines(page);
    await expect(page.locator("#document-built"), id).toHaveText(says);
  }
  await expect(page.locator("#document-check")).toHaveText("Checked against the code: not known, because its header could not be read.");
});
