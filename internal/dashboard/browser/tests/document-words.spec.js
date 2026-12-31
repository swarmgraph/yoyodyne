// The word beside each agreed passage of a document partly built, what it rests
// on, the counts under the title, and the warning that how much is built may be
// out of date, on the document Reminders of the documents-labels sample
// (internal/dashboard/fixtureserver/labels.go).
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample } = require("../samples");

const words = ["Built", "Planned", "Partly built", "Not known yet"];
const counts = "1 built, 1 partly built, 1 planned, 1 not known yet";
const warning = "May be out of date";

const passageAt = (page, place) => page.locator(`#document-formatted .passage[data-address="decision/${place}"]`);
const wordAt = (page, place) => passageAt(page, place).locator(".passage-word");
const labels = (page) => page.locator("#document-labels > li");
const noSideways = (page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

async function openReminders(page) {
  await page.clock.install();
  await openSample(page, "documents-labels", "/documents/reminders");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await expect(page.locator("#about-lines")).toBeHidden();
}

// laterReading waits for the page to read the document again by itself.
async function laterReading(page) {
  await page.clock.runFor(31000);
}

for (const size of [{ width: 1366, height: 850 }, { width: 390, height: 844 }]) {
  test.describe(`at ${size.width} pixels`, () => {
    test.use({ viewport: size });

    test("each agreed passage has its word beside it, told apart without colour, and the counts are seen with the lines folded", async ({ page }) => {
      await openReminders(page);
      const edges = [];
      for (const [at, says] of words.entries()) {
        const word = wordAt(page, at + 1);
        await expect(word.locator("span").first()).toHaveText(says);
        await expect(passageAt(page, at + 1).locator(".passage-mark").first()).toHaveText("Agreed");
        const place = await word.evaluate((element) => {
          const box = element.getBoundingClientRect();
          const passage = element.closest(".passage").getBoundingClientRect();
          const style = getComputedStyle(element);
          return { edge: ["Top", "Right", "Bottom", "Left"].map((side) => style["border" + side + "Style"] + " " + style["border" + side + "Width"]).join(", "),
            beside: box.top >= passage.top - 1 && box.top < passage.top + 40 && box.left >= passage.left && box.right <= passage.right, tall: box.height };
        });
        expect(place.beside, says + " stands at the start of its passage").toBe(true);
        expect(place.tall, says).toBeGreaterThanOrEqual(24);
        edges.push(place.edge);
      }
      expect(new Set(edges).size, "each word has an edge of its own: " + edges.join(" | ")).toBe(words.length);
      await expect(page.locator('#document-formatted .passage[data-address="how-long/1"] .passage-word')).toHaveCount(0);
      await expect(labels(page).nth(0)).toHaveText("Partly built");
      await expect(labels(page).nth(1)).toHaveText(counts);
      await expect(labels(page).nth(1)).toBeInViewport({ ratio: 1 });
      expect(await noSideways(page)).toBeLessThanOrEqual(0);
    });

    test("a passage with a thread shows both, and what its word rests on is reached from the keyboard and by the pointer", async ({ page }) => {
      await page.route("**/api/documents/reminders", async (route) => {
        const response = await route.fetch();
        await route.fulfill({ response, json: { ...(await response.json()), threads: [{ address: "decision/2", messages: 2 }] } });
      });
      await openReminders(page);
      const passage = passageAt(page, 2);
      const word = wordAt(page, 2);
      const thread = passage.locator(".passage-thread-mark");
      await expect(thread).toBeVisible();
      await expect(thread).toContainText("Thread: 2 messages");
      await expect(word).toBeVisible();
      const sentence = word.locator(".tree-heard");
      await expect(sentence).toHaveText(/^Planned\. This rests on the code as it was read on Dec 7, 2026\.$/);
      const shown = () => sentence.evaluate((element) => element.getBoundingClientRect().width > 20);
      expect(await shown()).toBe(false);
      await passage.focus();
      await page.keyboard.press("Tab");
      await expect(word).toBeFocused();
      expect(await shown(), "from the keyboard").toBe(true);
      expect(await sentence.evaluate((element) => {
        const box = element.getBoundingClientRect();
        const by = element.parentElement.getBoundingClientRect();
        return box.left >= 0 && box.right <= document.documentElement.clientWidth && box.top >= by.bottom - 4 && box.top <= by.bottom + 8;
      }), "right under its word, inside the window").toBe(true);
      expect(await noSideways(page)).toBeLessThanOrEqual(0);
      await word.evaluate((element) => element.blur());
      expect(await shown()).toBe(false);
      await word.hover();
      expect(await shown(), "under the pointer").toBe(true);
      // A later reading leaves both marks, and the keyboard, where they are.
      await word.focus();
      await laterReading(page);
      await expect(word).toBeFocused();
      await expect(thread).toBeVisible();
      await expect(passage.locator(".passage-mark")).toHaveCount(3);
    });

    test("a warning stands beside the label while the work items cannot be read, and goes by itself", async ({ page }) => {
      const why = "the work recorded as building it could not be read: the tracker is locked";
      let locked = true;
      await page.route(/\/api\/documents(\/reminders\/words)?$/, async (route) => {
        const response = await route.fetch();
        const body = await response.json();
        if (locked) {
          body[body.tree ? "marks_problem" : "problem"] = why;
        }
        await route.fulfill({ response, json: body });
      });
      await openReminders(page);
      await expect(labels(page)).toHaveText(["Partly built", counts, warning, "New version on its way: being written"]);
      await expect(page.locator("#about-lines")).toBeHidden();
      await expect(labels(page).nth(2)).toBeInViewport({ ratio: 1 });
      expect(await noSideways(page)).toBeLessThanOrEqual(0);
      await page.locator("#about-switch").click();
      await expect(page.locator("#document-built-unread")).toHaveText("This may be out of date: " + why + ".");
      await page.locator("#about-switch").click();
      await page.evaluate(() => { window.neverReloaded = true; });
      locked = false;
      await laterReading(page);
      await expect(labels(page)).toHaveText(["Partly built", counts, "New version on its way: being written"]);
      await expect(page.locator("#document-built-unread")).toBeHidden();
      expect(await page.evaluate(() => window.neverReloaded)).toBe(true);
    });

    test("words that cannot be read again stay, with the same warning", async ({ page }) => {
      let refused = false;
      await page.route("**/api/documents/reminders/words", (route) => refused
        ? route.fulfill({ status: 500, json: { error: "git could not be run" } }) : route.fallback());
      await openReminders(page);
      await expect(labels(page).nth(1)).toHaveText(counts);
      refused = true;
      await laterReading(page);
      await expect(labels(page).nth(2)).toHaveText(warning);
      await expect(labels(page).nth(1)).toHaveText(counts);
      await expect(wordAt(page, 1)).toBeVisible();
      await expect(page.locator("#document-built-unread")).toContainText("git could not be run");
      refused = false;
      await laterReading(page);
      await expect(labels(page).filter({ hasText: warning })).toHaveCount(0);
    });
  });
}

test("a document that says nothing of how much is built has no warning, and one planned has it", async ({ page }) => {
  await page.route("**/api/documents", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), marks_problem: "the tracker is locked" } });
  });
  for (const [id, warned] of [["lending-goals", 0], ["repairs", 0], ["deposits", 1], ["lending", 1]]) {
    await openSample(page, "documents-labels", "/documents/" + id);
    await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
    await expect(labels(page).filter({ hasText: warning }), id).toHaveCount(warned);
  }
});
