// The one line at the foot of the main page that names the sections with
// nothing in them (docs/parts/dashboard-styles.md, rule 17), at both window
// sizes: which sections it names and which keep their place, a section leaving
// and returning without the page being reloaded, and what a screen reader and
// the keyboard meet when one does. The quiet sample has nothing in any section
// and the busy one something in every section; a test that needs a section to
// change alters what the sample's standing answers and lets the page ask again.
"use strict";

const { expect } = require("@playwright/test");
const { test, openLoaded } = require("../samples");
const { sections, shownHeadings, sectionNamed } = require("../sections");

const allEmpty = ["Documents being published", "Roles at work", "Waiting on a decision", "Problems", "Spend", "What finished", "Program managers"];

const line = (page) => page.locator("#empty-sections");
const says = (headings) => "Nothing to show in: " + headings.join(", ") + ".";
const noManagers = (standing) => Object.assign(standing, { program_managers: [], role_availability: [] });

// openChanging opens a sample whose readings a test can change. change alters
// one reading from the next ask on, given what the sample answers, or fails
// the ask where it is given "unreachable"; and then the page's clock is moved
// until that ask is sent, and the ask is waited for.
async function openChanging(page, sample) {
  const changes = {};
  await page.clock.install();
  await page.route(/\/api\/(standing|spend|throughput)$/, async (route) => {
    const change = changes[new URL(route.request().url()).pathname.slice("/api/".length)];
    if (change === "unreachable") {
      await route.abort();
      return;
    }
    const response = await route.fetch();
    if (!change) {
      await route.fulfill({ response });
      return;
    }
    await route.fulfill({ response, json: change(await response.json()) });
  });
  await openLoaded(page, sample);
  return async function change(reading, to) {
    changes[reading] = to;
    let next = null;
    const sent = page.waitForEvent("request", (request) => new URL(request.url()).pathname === "/api/" + reading)
      .then((request) => { next = request; });
    sent.catch(() => {});
    // The page sets its next ask only once the last is answered, and waits
    // longer after a failed one, so the clock moves until the ask is sent.
    while (!next) {
      await page.clock.runFor(5000);
    }
    await next.response();
  };
}

test("sections with nothing in them are named on one line at the foot, and none is shown above it", async ({ page }) => {
  await openLoaded(page, "quiet");
  await expect(line(page)).toBeVisible();
  await expect(line(page)).toHaveText(says(allEmpty));
  expect(await shownHeadings(page)).toEqual(["Waiting on you", "Summary", "Work items"]);
  await expect(sectionNamed(page, "Waiting on you")).toContainText("Nothing waits on you.");

  const lineTop = (await line(page).boundingBox()).y;
  const last = await sectionNamed(page, "Work items").boundingBox();
  expect(lineTop, "the line's top, under the last section").toBeGreaterThanOrEqual(last.y + last.height);
  const width = page.viewportSize().width;
  expect(await page.evaluate(() => document.documentElement.scrollWidth), "the page's width").toBeLessThanOrEqual(width);
});

test("the line is not shown where every section has something in it", async ({ page }) => {
  await openLoaded(page, "busy");
  await expect(line(page)).toBeHidden();
  await expect(line(page)).toHaveText("");
});

test("Open epics is named while epic mode is on with no epic open, and not named in goal mode", async ({ page }) => {
  const change = await openChanging(page, "goal");
  await expect(line(page)).toHaveText(says(allEmpty));
  await change("standing", (standing) => Object.assign(standing, { epics: Object.assign(standing.epics, { mode: "epic", open: [] }) }));
  await expect(line(page)).toHaveText(says(["Open epics", ...allEmpty]));
  await expect(sectionNamed(page, "Open epics")).toBeHidden();
  await change("standing", null);
  await expect(line(page)).toHaveText(says(allEmpty));
});

test("a section that could not be read keeps its place with its message and is not named", async ({ page }) => {
  const change = await openChanging(page, "quiet");
  await change("standing", (standing) => Object.assign(standing, {
    problems_problem: "the watch log could not be read",
    needs_human_problem: "the recorded directives could not be read",
  }));
  await expect(sectionNamed(page, "Problems")).toContainText("Could not be read: the watch log could not be read");
  await expect(sectionNamed(page, "Waiting on a decision")).toContainText("Could not be read: the recorded directives could not be read");
  const yours = sectionNamed(page, "Waiting on you");
  await expect(yours).toContainText("Could not be read: the recorded directives could not be read");
  await expect(yours.getByText("Nothing waits on you.")).toBeHidden();
  await expect(line(page)).toHaveText(says(allEmpty.filter((heading) => heading !== "Problems" && heading !== "Waiting on a decision")));
});

test("a section whose reading is out of date keeps its place, says so, and is not named", async ({ page }) => {
  const change = await openChanging(page, "quiet");
  await change("standing", "unreachable");
  await expect(line(page)).toHaveText(says(["Documents being published", "Spend", "What finished"]));
  for (const heading of allEmpty.filter((each) => !["Documents being published", "Spend", "What finished"].includes(each))) {
    await expect(sectionNamed(page, heading), heading).toContainText("is out of date, so it may not be so now.");
  }
  const yours = sectionNamed(page, "Waiting on you");
  await expect(yours).toContainText("That reading is out of date, so something may wait on you now.");
  await expect(yours).not.toContainText("Nothing waits on you.");

  // Read again, they join the line again.
  await change("standing", null);
  await expect(line(page)).toHaveText(says(allEmpty));
  await expect(yours).toContainText("Nothing waits on you.");
});

test("a section returns to its place when it has something to show, and joins the line when it empties", async ({ page }) => {
  const change = await openChanging(page, "busy");
  const inOrder = async () => {
    const shown = await shownHeadings(page);
    expect(shown).toEqual(sections.map((section) => section.heading).filter((heading) => shown.includes(heading)));
    return shown;
  };
  const before = await inOrder();
  expect(before).toContain("Problems");

  await change("standing", (standing) => noManagers(Object.assign(standing, { problems: [] })));
  await expect(line(page)).toHaveText(says(["Problems", "Program managers"]));
  expect(await inOrder()).toEqual(before.filter((heading) => heading !== "Problems" && heading !== "Program managers"));

  await change("standing", noManagers);
  await expect(line(page)).toHaveText(says(["Program managers"]));
  expect(await inOrder()).toEqual(before.filter((heading) => heading !== "Program managers"));

  await change("standing", null);
  await expect(line(page)).toBeHidden();
  expect(await inOrder()).toEqual(before);
});

test("a screen reader is told the line when it changes, and not on every reading", async ({ page }) => {
  const change = await openChanging(page, "busy");
  const status = page.getByRole("status").filter({ has: line(page) });
  await change("standing", noManagers);
  await expect(status).toHaveText(says(["Program managers"]));

  // A screen reader is told what is written into the status, so a reading that
  // changes nothing writes nothing.
  await page.evaluate(() => {
    window.written = 0;
    new MutationObserver((changes) => { window.written += changes.length; })
      .observe(document.getElementById("empty-sections"), { childList: true, characterData: true, subtree: true });
  });
  const redrawn = await page.locator("#roles .card").first().elementHandle();
  await change("standing", noManagers);
  await expect.poll(() => redrawn.evaluate((card) => card.isConnected), "the page was drawn again").toBe(false);
  expect(await page.evaluate(() => window.written)).toBe(0);
});

test("keyboard focus goes to the line when its section leaves, and to the section when the line does", async ({ page }) => {
  const change = await openChanging(page, "busy");
  await page.locator("#managers button.manager-report").first().focus();
  await change("standing", noManagers);
  await expect(line(page)).toBeFocused();

  await change("standing", null);
  await expect(line(page)).toBeHidden();
  await expect(page.locator("#managers-heading")).toBeFocused();
});

test("keyboard focus stays on its control when another section leaves and returns", async ({ page }) => {
  const change = await openChanging(page, "busy");
  const control = page.locator("#factory button[data-fold]").first();
  await control.focus();
  await change("standing", noManagers);
  await expect(sectionNamed(page, "Program managers")).toBeHidden();
  await expect(control).toBeFocused();
  await change("standing", null);
  await expect(sectionNamed(page, "Program managers")).toBeVisible();
  await expect(control).toBeFocused();
});

test("closing a pop-up whose section has left puts the keyboard on the line", async ({ page }) => {
  const change = await openChanging(page, "busy");
  await page.locator("#managers button.manager-report").first().click();
  await expect(page.locator("#report")).toBeVisible();
  await change("standing", noManagers);
  await expect(line(page)).toHaveText(says(["Program managers"]));
  await page.keyboard.press("Escape");
  await expect(page.locator("#report")).toBeHidden();
  await expect(line(page)).toBeFocused();
});
