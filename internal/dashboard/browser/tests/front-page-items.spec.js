// The view of every work item in its place on the main page
// (docs/designs/every-work-item-and-its-state.md, under "What becomes of each
// section of the front page"): the line above it, what the sections it replaced
// showed, the reader's place while the page redraws, and what the browser
// keeps. work-items.spec.js holds the view's own rows, filter, search and
// orders. A test alters what a sample answers, to bring in a second reading.
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample, openLoaded } = require("../samples");

const rows = (page) => page.locator("#work-items-rows > .work-item");
const row = (page, id) => page.locator(`.work-item[data-item="${id}"]`);
const says = (page) => page.locator("#work-items-says");
const cardValue = (page, label) => page.locator("#card-fields > .card-field").filter({ has: page.locator("dt", { hasText: new RegExp("^" + label + "$") }) }).locator("dd");

// openChanging opens a sample whose standing, work items and item cards pass
// through edits, which a test may replace at any time. next moves the page's
// clock until both readings have been asked for again and drawn.
async function openChanging(page, sample, edits) {
  await page.clock.install();
  await page.route(/\/api\/(standing|work-items|items\/[^/]+)(\?.*)?$/, async (route) => {
    const name = new URL(route.request().url()).pathname.split("/api/")[1].split("/")[0];
    const answer = await route.fetch();
    const body = await answer.json();
    if (edits[name] && answer.ok()) {
      edits[name](body);
    }
    await route.fulfill({ response: answer, json: body });
  });
  await openLoaded(page, sample);
  return async function next() {
    const both = Promise.all(["standing", "work-items"].map((name) => page.waitForResponse((answer) => new URL(answer.url()).pathname.endsWith("/api/" + name))));
    await page.clock.runFor(31000);
    await both;
  };
}

// named makes one of the sample's rows about a work item the standing names.
function named(body, detail, id, title) {
  const item = body.items.find((each) => each.detail === detail);
  if (item) {
    Object.assign(item, { id, title });
  }
}

test("the sections the view replaces are gone, and links to them and the old address lead to it", async ({ page }) => {
  await openLoaded(page, "busy");
  for (const gone of ["#live", "#paused", "#pipeline"]) {
    await expect(page.locator(gone)).toHaveCount(0);
  }
  for (const heading of ["Running now", "Waiting", "Where the work stands"]) {
    await expect(page.locator("#page h2").getByText(heading, { exact: true })).toHaveCount(0);
  }
  for (const old of ["/#live", "/#paused", "/#pipeline", "/work-items"]) {
    await openSample(page, "busy", "/backlog");
    await openLoadedAt(page, old);
    // The sections above it have filled by now, and it is still what is shown.
    const top = await page.locator("#work-items").evaluate((section) => section.getBoundingClientRect().top);
    expect(Math.abs(top), old).toBeLessThan(2);
  }
  expect(new URL(page.url()).hash).toBe("#work-items");
  // A role's turn, once in Running now, is no work item and has its own section.
  await expect(page.locator("#roles .fold")).toHaveText("Turns in flight (1)");
  await expect(page.locator("#roles")).toContainText("270 recorded turns");
});

async function openLoadedAt(page, address) {
  await page.goto(new URL(address, page.url()).toString());
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await expect(page.locator("#page > .state-ready > section[data-state=loading]:visible")).toHaveCount(0);
}

test("with no developer working the page says so, and counts what is under way elsewhere and what GitHub has answered about apart", async ({ page }) => {
  const elsewhere = "No developer is working right now; 1 piece is at GitHub's checks, 1 is answered by GitHub's checks and next for the harness to take up and 1 is landing";
  await openChanging(page, "work-items", { standing: (body) => {
    body.no_developer_says = elsewhere;
    body.running_says = "none of 3 developer slots taken";
  } });
  const line = page.locator("#under-way");
  await expect(line).toHaveText(elsewhere + ". None of 3 developer slots taken.");
  const [above, below] = [await line.boundingBox(), await page.locator("#work-items-table").boundingBox()];
  expect(above.y + above.height).toBeLessThanOrEqual(below.y);
});

test("the slots taken are always counted, and the reason the harness chooses nothing is on the same line", async ({ page }) => {
  const edits = {};
  const next = await openChanging(page, "busy", edits);
  const line = page.locator("#under-way");
  await expect(line).toHaveText("3 of 3 developer slots taken: 1 developing, 1 in review, 1 landing.");
  edits.standing = (body) => {
    body.not_startable = body.not_startable.map((item) => ({ ...item, kind: "stalled", reason: "the intake hold is on, so nothing new is chosen" }));
  };
  await next();
  await expect(line).toHaveText("3 of 3 developer slots taken: 1 developing, 1 in review, 1 landing. The harness is choosing nothing: the intake hold is on, so nothing new is chosen.");
});

test("an item that needs the operator is in Waiting on you whatever the filter hides", async ({ page }) => {
  const id = "yoyodyne-ifd.436.1";
  await openChanging(page, "busy", { "work-items": (body) => named(body, "needs-decision", id, "Sign the release") });
  const waits = await page.locator("#yours-list").innerText();
  expect(waits).toContain("load the release signing key into the keychain");
  await expect(row(page, id)).toHaveCount(1);

  await page.locator("#work-items-filter").click();
  await page.locator("#filter-everything").click();
  for (const box of await page.locator("#work-items-menu .work-items-choice input").all()) {
    await box.uncheck();
  }
  await page.locator("#show-p0").uncheck();
  await page.keyboard.press("Escape");
  await expect(rows(page)).toHaveCount(0);
  await expect(page.locator("#work-items-none")).toContainText("No row to show. The filter hides every work item: held back, ready, being worked on, stopped, approved, merged and closed, with everything at P0.");
  await expect(page.locator("#yours-list > *").first()).toBeVisible();
  expect(await page.locator("#yours-list").innerText()).toBe(waits);
  await expect(page.locator("#yours-link")).toHaveText("Waiting on you: 2");
});

test("a run's cost, slot, model and newest result are on its item's card, which stays up to date while open", async ({ page }) => {
  const id = "yoyodyne-ifd.141.3";
  const run = (body) => body.running.find((each) => each.work_item_id === id);
  const edits = {
    "work-items": (body) => named(body, "developing", id, "Dashboard 3 of 3"),
    standing: (body) => Object.assign(run(body), { evidence: "the page's own tests passed", evidence_at: body.observed_at }),
  };
  const next = await openChanging(page, "busy", edits);
  await row(page, id).getByRole("button").first().click();
  const card = cardValue(page, "Run");
  await expect(card).toContainText("developing, 12 minutes elapsed, $3.41 so far, in developer slot 1, which prefers the reliability label");
  await expect(card).toContainText("claude-opus-5");
  await expect(card).toContainText("newest result: the page's own tests passed");

  const before = edits.standing;
  edits.standing = (body) => {
    before(body);
    body.observed_at = new Date(Date.parse(body.observed_at) + 120000).toISOString();
    Object.assign(run(body), { cost_usd: 4.75, phase: "reviewing", stage: "reviewing", elapsed: 849000000000 });
  };
  await page.locator("#card-close").focus();
  await next();
  await expect(card).toContainText("14 minutes elapsed, $4.75 so far");
  await expect(card).toContainText("in review");
  await expect(card).not.toContainText("$3.41");
  await expect(page.locator("#card")).toBeVisible();
  await expect(page.locator("#card-close")).toBeFocused();
});

test("the header counts the problems and goes to them, and says when they could not be read", async ({ page }) => {
  const edits = {};
  const next = await openChanging(page, "busy", edits);
  const link = page.locator("#problems-link");
  // Five of the sample's problems; the others wait on a decision, and have a
  // section of their own.
  await expect(link).toHaveText("Problems: 5");
  await link.click();
  await expect(page.locator("#factory-heading")).toBeInViewport();

  edits.standing = (body) => { body.problems = []; body.problems_problem = "the watch log could not be read"; };
  await next();
  await expect(link).toHaveText("Problems: could not be read");
  edits.standing = (body) => { body.problems = []; };
  await next();
  await expect(link).toHaveText("Problems: 0");
  await link.click();
  await expect(page.locator("#empty-sections")).toBeInViewport();
});

test("a new reading moves nothing under the reader: a menu open, a search typed, the page scrolled", async ({ page }) => {
  const edits = {};
  const next = await openChanging(page, "work-items", edits);
  await page.locator("#work-items-search").fill("example item");
  await page.locator("#work-items-filter").click();
  await page.locator("#details-worked-on").click();
  await page.locator("#show-worked-on-paused").focus();
  await page.evaluate(() => document.getElementById("work-items-search").scrollIntoView({ block: "center" }));
  const search = () => page.locator("#work-items-search").evaluate((box) => box.getBoundingClientRect().top);
  const [at, scrolled] = [await search(), await page.evaluate(() => window.scrollY)];
  expect(scrolled, "the page is scrolled").toBeGreaterThan(0);

  // A line comes in above the view, and rows change within it.
  edits.standing = (body) => {
    body.running_problem = "the recorded runs could not be read ".repeat(12);
  };
  edits["work-items"] = (body) => { body.items = body.items.filter((item) => item.detail !== "in-review"); };
  await next();
  await expect(page.locator("#work-items-problems")).toBeVisible();
  await expect(rows(page).filter({ hasText: ", In review" })).toHaveCount(0);
  await expect(page.locator("#work-items-menu")).toBeVisible();
  await expect(page.locator("#details-worked-on")).toHaveAttribute("aria-expanded", "true");
  await expect(page.locator("#show-worked-on-paused")).toBeFocused();
  await expect(page.locator("#work-items-search")).toHaveValue("example item");
  expect(Math.abs(await search() - at), "the search box moved on the screen").toBeLessThan(2);
});

test("a filter that is not at its first setting is said above the rows after a reload, and a search is forgotten", async ({ page }) => {
  await openLoaded(page, "work-items");
  await page.locator("#work-items-filter").click();
  await page.locator("#show-stopped").uncheck();
  await page.keyboard.press("Escape");
  await page.locator("#work-items-search").fill("example");
  await page.reload();
  await expect(page.locator("#work-items-search")).toHaveValue("");
  await expect(says(page)).toContainText("The filter is not at its first setting. Back to the first setting 13 items of 192.");
  const back = page.locator("#work-items-first");
  const [line, first] = [await says(page).boundingBox(), await page.locator("#work-items-table").boundingBox()];
  expect(line.y + line.height).toBeLessThanOrEqual(first.y);
  await back.click();
  await expect(rows(page)).toHaveCount(18);
  await expect(says(page)).not.toContainText("first setting");
  await expect(page.locator("#work-items-filter")).toBeFocused();
});

test("an item named as the one another comes after opens its own card", async ({ page }) => {
  await openChanging(page, "busy", { "work-items": (body) => {
    const item = body.items.find((each) => each.detail === "in-review");
    if (item) {
      item.after = { says: "Comes after", id: "yoyodyne-ifd.141.3", title: "Dashboard 3 of 3" };
    }
  } });
  await page.locator("#work-items-rows .work-item-next").getByRole("button", { name: "Dashboard 3 of 3" }).click();
  await expect(page.locator("#card")).toHaveAttribute("data-state", "ready");
  await expect(page.locator("#card-note")).toContainText("yoyodyne-ifd.141.3");
});

test("a reason worded anew between two readings leaves the same items shown", async ({ page }) => {
  let count = 6;
  const reason = () => `${count} pull requests are open and the limit is ${count}`;
  const next = await openChanging(page, "work-items", {
    "work-items": (body) => {
      // The state's own words change with the reading, and its rows' reasons.
      const detail = body.states.flatMap((state) => state.details).find((each) => each.key === "no-slot");
      detail.name = "Held for " + reason();
      body.items.filter((item) => item.detail === "no-slot").forEach((item) => { item.says = reason(); });
    },
    standing: (body) => {
      body.developer_slots = [{ number: 1, says: "developer slot 1 is free and prefers no label" }];
      body.free_slots = { free: 1, says: "1 developer slot is free; " + reason(), items: [1, 2].map((at) => ({ work_item_id: "example-" + at, title: "Example " + at, wait_reason: reason() })) };
    },
  });
  await page.locator("#work-items-filter").click();
  await page.locator("#details-ready").click();
  await page.locator("#show-ready-no-slot").check();
  await page.keyboard.press("Escape");
  await page.locator("#slots-wait-items-head button").click();
  const drawn = () => rows(page).evaluateAll((all) => all.map((each) => each.getAttribute("data-item")));
  const before = await drawn();
  await expect(rows(page).filter({ hasText: "6 pull requests are open" }).first()).toBeVisible();

  count = 7;
  await next();
  await expect(rows(page).filter({ hasText: "7 pull requests are open" }).first()).toBeVisible();
  await expect(rows(page).filter({ hasText: "6 pull requests are open" })).toHaveCount(0);
  expect(await drawn()).toEqual(before);
  await expect(page.locator("#slots-wait-items > li").filter({ visible: true })).toHaveText([/^Example 1.*7 pull requests/, /^Example 2.*7 pull requests/]);
});
