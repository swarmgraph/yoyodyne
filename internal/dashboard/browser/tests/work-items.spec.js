// Every work item on the main page (docs/designs/every-work-item-and-its-state.md), on the
// work-items sample, which has an item in every detail of every state
// (internal/dashboard/fixtureserver/workitems.go): what each row says, what the
// filter hides at first and says it hides, the filter by keyboard and the
// choice the browser keeps, a search over hidden items, the three orders and
// the reader's place when a reading moves rows, a list that is out of date, and
// the documents being published below it. work-items-old is the same list from a listing that has since failed.
"use strict";

const { expect } = require("@playwright/test");
const { test, openLoaded, openSample } = require("../samples");

const says = (page) => page.locator("#work-items-says");
const rows = (page) => page.locator("#work-items-rows > tr");
const row = (page, words) => rows(page).filter({ hasText: words });

async function openItems(page, name) {
  await openLoaded(page, name || "work-items");
  await expect(page.locator("#work-items")).toHaveAttribute("data-state", "ready");
}

// press moves the keyboard to a control in the menu and presses a key on it.
async function press(page, id, key) {
  await page.locator(id).focus();
  await page.keyboard.press(key);
}

async function noSidewaysScroll(page) {
  const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(over, "the page scrolls sideways").toBeLessThanOrEqual(0);
}

test("the header's link goes to the work items, and a row opens its card", async ({ page }) => {
  await openItems(page);
  await page.getByRole("link", { name: "Every work item", exact: true }).click();
  await expect(page.locator("#work-items-heading")).toBeInViewport();
  const opener = rows(page).first().getByRole("button").first();
  const id = await rows(page).first().getAttribute("data-item");
  await opener.click();
  await expect(page.locator("#card")).toBeVisible();
  await expect(page.locator("#card-note")).toContainText(id);
  await page.keyboard.press("Escape");
  await expect(opener).toBeFocused();
});

test("the first setting hides not started, merged and closed work, and says so", async ({ page }) => {
  await openItems(page);
  // 9 being worked on, 5 stopped, 3 approved, and the one that cannot be read.
  await expect(rows(page)).toHaveCount(18);
  await expect(says(page)).toHaveText("18 items of 192. The filter hides 174: held back, ready, merged and closed.");
  await expect(row(page, "Cannot be read")).toContainText("the record of its latest run is not JSON");
  await noSidewaysScroll(page);
});

test("each row says its state, step, since when and what moves it, and no state's number", async ({ page }) => {
  await openItems(page);
  await page.locator("#work-items-filter").click();
  await page.locator("#filter-everything").click();
  await page.locator("#work-items-filter").click();
  await expect(says(page)).toContainText("The filter hides none.");
  while (await page.locator("#work-items-next").isVisible()) {
    await page.locator("#work-items-next").click();
  }
  await expect(rows(page)).toHaveCount(192);

  const steps = [
    ["Example item 1, Parked", 1, "Step 1 of 5"], ["Same files".toLowerCase(), 2, "Step 2 of 5"], [", In review", 3, "Step 3 of 5"],
    [", In the merge queue", 4, "Step 4 of 5"], [", Merged, with", 5, "Step 5 of 5"], [", Cannot be met", 3, "Stopped at step 3 of 5"],
    [", Decided", 4, "Stopped at step 4 of 5"], [", Covered", 3, "Held at step 3 of 5"], [", Needs a decision", 3, "Stopped at step 3 of 5"], [", Marked as taken by hand", 0, "Step not known"],
    [", Cannot be read", 0, "Step not known"],
  ];
  for (const [words, filled, step] of steps) {
    const one = row(page, words).first();
    await expect(one.locator(".work-item-bars .filled"), words).toHaveCount(filled);
    await expect(one.locator(".work-item-bars > i"), words).toHaveCount(filled ? 5 : 0);
    await expect(one.getByText(step, { exact: true }), words).toBeVisible();
  }
  await expect(page.locator(".work-item-bars:not([aria-hidden=true])")).toHaveCount(0);
  const closed = row(page, "Retired, or done");
  await expect(closed.locator(".work-item-bars")).toHaveCount(0);
  await expect(closed).not.toContainText("tep ");

  await expect(row(page, ", Cannot be read")).toContainText("since: not recorded");
  await expect(row(page, ", Cannot be read")).toContainText(/filed .* P[SD]T/);
  await expect(row(page, ", In review")).toContainText(/since .* P[SD]T/);
  await expect(row(page, ", Comes after another item")).toContainText("Comes after: Example item 1, Parked");
  await expect(row(page, "<b>filters</b>"), "a title is text").toHaveCount(1);

  // A state's number belongs to the filter and the diagram.
  const words = await page.locator("#work-items-rows .state-word").allInnerTexts();
  expect(words.filter((word) => /\d/.test(word))).toEqual([]);
  const names = await page.locator("#work-items-menu .work-items-choice label > span:nth-of-type(1)").allTextContents();
  const texts = await rows(page).allInnerTexts();
  for (const name of names.filter((each) => /^\d/.test(each))) {
    expect(texts.some((text) => text.includes(name)), "a row carries " + name).toBe(false);
  }
  await noSidewaysScroll(page);
});

test("an item that needs a decision says who decides and the question, and its card the rest", async ({ page }) => {
  await openItems(page);
  const asks = "The reviewer did not approve the change. Should the developer answer the findings, or should the item start over?";
  const one = row(page, ", Needs a decision");
  await expect(one.locator(".work-item-next p").first()).toHaveText("The development manager decides");
  await expect(one.getByText(asks, { exact: true })).toBeVisible();
  const hand = row(page, ", Marked as taken by hand");
  await expect(hand).toContainText("marked in progress under the name Ada");
  await expect(hand).not.toContainText(/stopped/i);
  await noSidewaysScroll(page);

  await one.getByRole("button").first().click();
  const card = page.locator("#card-fields");
  const value = (label) => card.locator(".card-field").filter({ has: page.locator("dt", { hasText: new RegExp("^" + label + "$") }) }).locator("dd");
  await expect(value("State")).toHaveText("Stopped");
  await expect(value("In that state")).toHaveText("Needs a decision");
  await expect(value("Decision")).toHaveText("The development manager decides: " + asks);
  await expect(value("What happened")).toContainText("the list loses its order when it is read again");
  await expect(value("Choices").getByRole("listitem")).toHaveText([
    "Carry on with the same run: The developer goes on from the change the run kept.", "Run the item again: A new run starts the item."]);
  await expect(value("Waiting since")).toHaveText(/P[SD]T$/);
  await expect(card.getByRole("button"), "a role's decision offers no act").toHaveCount(0);
  await noSidewaysScroll(page);
});

test("a hundred rows are drawn at a time, in priority order", async ({ page }) => {
  await openItems(page);
  await page.locator("#work-items-filter").click();
  await page.locator("#show-ready").check();
  await expect(rows(page)).toHaveCount(100);
  await expect(page.locator("#work-items-next")).toHaveText("Show 42 more of 42");
  await page.keyboard.press("Escape");
  await page.locator("#work-items-next").click();
  await expect(rows(page)).toHaveCount(142);
  await expect(rows(page).nth(100).getByRole("button").first()).toBeFocused();
  const priorities = await page.locator(".work-item-title").evaluateAll((all) => all.map((each) => Number(each.textContent[1])));
  expect(priorities).toEqual([...priorities].sort());
});

test("the filter works by keyboard, counts add up, and the browser keeps the choice", async ({ page }) => {
  await openItems(page);
  await press(page, "#work-items-filter", "Enter");
  await expect(page.locator("#work-items-menu")).toBeVisible();
  const drawn = await page.locator("#work-items-menu").boundingBox();
  expect(drawn.x, "the menu starts inside the window").toBeGreaterThanOrEqual(0);
  const counts = await page.locator(".work-items-choice .work-items-count").allTextContents();
  expect(counts.reduce((sum, count) => sum + Number(count), 0)).toBe(192);

  // The next control after the button is the menu's first checkbox.
  await page.keyboard.press("Tab");
  await expect(page.locator("#show-held-back")).toBeFocused();
  await press(page, "#show-stopped", "Space");
  await expect(page.locator("#show-stopped")).toBeFocused();
  await expect(page.locator("#show-stopped")).not.toBeChecked();
  await expect(rows(page)).toHaveCount(13);
  await expect(says(page)).toContainText("held back, ready, stopped, merged and closed");

  await press(page, "#details-worked-on", "Enter");
  await expect(page.locator("#details-worked-on")).toHaveAttribute("aria-expanded", "true");
  await press(page, "#show-worked-on-paused", "Space");
  await expect(rows(page)).toHaveCount(12);
  await press(page, "#show-p0", "Space");
  await expect(says(page)).toContainText("with everything at P0");
  await expect(rows(page).filter({ hasText: /^P0/ })).toHaveCount(0);
  const kept = await rows(page).count();
  await page.keyboard.press("Escape");
  await expect(page.locator("#work-items-menu")).toBeHidden();
  await expect(page.locator("#work-items-filter")).toBeFocused();
  await expect(page.locator("#work-items-filter")).toHaveText("Filter (changed)");

  await page.reload();
  await expect(rows(page)).toHaveCount(kept);
  await press(page, "#work-items-filter", "Enter");
  await expect(page.locator("#show-stopped")).not.toBeChecked();
  await press(page, "#filter-first", "Enter");
  await expect(rows(page)).toHaveCount(18);
  await expect(page.locator("#work-items-filter")).toHaveText("Filter");
});

test("a search that matches only hidden items says so and offers to show them", async ({ page }) => {
  await openItems(page);
  await page.locator("#work-items-search").fill("merged, with");
  await expect(rows(page)).toHaveCount(0);
  await expect(says(page)).toHaveText("0 items matching “merged, with”. 40 items match and are hidden by the filter: merged. Show those too");
  await expect(page.locator("#work-items-none")).toHaveText("No row to show. The filter hides every item that matches: merged.");
  await page.getByRole("button", { name: "Show those too" }).click();
  await expect(rows(page)).toHaveCount(40);

  await page.locator("#work-items-search").fill("no such thing");
  await expect(page.locator("#work-items-none")).toHaveText("No row to show. No work item’s title or identifier matches “no such thing”.");
  // The offer lasts as long as the search, and changes no choice.
  await page.locator("#work-items-search").fill("");
  await expect(rows(page)).toHaveCount(18);
  await expect(page.locator("#work-items-filter")).toHaveText("Filter");
});

const order = (page) => page.locator("#work-items-order");
const sort = (page) => page.getByLabel("Sort by");
const headings = (page) => page.locator("#work-items-rows h3");
const items = (page) => page.locator("#work-items-rows > .work-item");
const drawnIds = (page) => items(page).evaluateAll((all) => all.map((each) => each.getAttribute("data-item")));

// change puts the dashboard's answers through a test's own function, so a test
// can bring in a reading of its choosing.
async function change(page, by) {
  await page.route("**/api/work-items*", async (route) => {
    const answer = await route.fetch();
    const body = await answer.json();
    by(body, new URL(route.request().url()).searchParams.get("finished") === "1");
    await route.fulfill({ response: answer, json: body });
  });
}

// atFirst is the rows of an answer the first setting of the filter shows.
function atFirst(body) {
  const shown = new Set(body.states.flatMap((state) => state.details).filter((detail) => !detail.hidden).map((detail) => detail.key));
  return body.items.filter((item) => shown.has(item.detail));
}

const byPriority = (a, b) => a.priority - b.priority || a.order - b.order;
const byTime = (a, b) => !a.since - !b.since || (a.since ? Date.parse(a.since) - Date.parse(b.since) : 0) || byPriority(a, b);

test("each order draws the filtered and searched rows its own way, and names itself", async ({ page }) => {
  let sent;
  await change(page, (body) => {
    // Times that follow neither the priority nor the backlog, some the same.
    body.items.forEach((item, at) => {
      if (item.since) {
        item.since = new Date(Date.parse(body.observed_at) - ((at * 7) % 5 + 1) * 3600000).toISOString();
      }
    });
    sent = body;
  });
  await openItems(page);
  await expect(sort(page).locator("option")).toHaveText(["Priority", "State", "Time in state"]);
  await expect(order(page)).toHaveAttribute("role", "status");
  await page.locator("#work-items-filter").click();
  await page.locator("#show-p1").uncheck();
  await page.keyboard.press("Escape");
  await page.locator("#work-items-search").fill("example item");

  const states = sent.states.map((state) => state.key);
  const passing = atFirst(sent).filter((item) => item.priority !== 1 && /example item/i.test(item.title));
  const byState = (a, b) => states.indexOf(a.state) - states.indexOf(b.state) || byPriority(a, b);
  const seen = [];
  for (const [value, words, compare] of [
    ["priority", "In priority order.", byPriority],
    ["state", "In order of state, and by priority within each.", byState],
    ["time", "Longest in their state first.", byTime],
    ["priority", "In priority order.", byPriority],
  ]) {
    if (value !== "priority" || seen.length > 0) {
      await sort(page).selectOption(value);
    }
    await expect(order(page)).toHaveText(words);
    const ids = await drawnIds(page);
    expect(ids, value).toEqual([...passing].sort(compare).map((item) => item.id));
    seen.push(ids.join());
  }
  expect(new Set(seen).size, "the sample tells the three orders apart").toBe(3);
  await expect(headings(page)).toHaveCount(0);
});

test("state order follows the page's list of states, and each heading counts every row", async ({ page }) => {
  await openItems(page);
  await sort(page).selectOption("state");
  await page.locator("#work-items-filter").click();
  await page.locator("#filter-everything").click();
  await expect(says(page)).toContainText("The filter hides none.");
  // The menu's own list is the page's list of states, with their counts.
  const listed = await page.locator("#work-items-menu .work-items-choice label").evaluateAll((all) => all.map((each) => {
    const [name, count] = [...each.querySelectorAll("span")].map((span) => span.textContent);
    return name.replace(/^\d+\. /, "") + ": " + count + (count === "1" ? " item" : " items");
  }));
  await page.keyboard.press("Escape");
  await expect(items(page)).toHaveCount(100);
  const first = await headings(page).allTextContents();
  expect(first, "a heading counts the rows not drawn yet").toEqual(listed.slice(0, first.length));
  expect(first.length).toBeLessThan(listed.length);
  await noSidewaysScroll(page);

  await page.locator("#work-items-next").click();
  await expect(items(page).nth(100).getByRole("button").first()).toBeFocused();
  await expect(items(page)).toHaveCount(192);
  await expect(headings(page)).toHaveText(listed);
  // The rows under each heading are its own, by priority.
  const groups = await page.locator("#work-items-rows").evaluate((body) => {
    const found = [];
    for (const each of body.children) {
      if (each.matches(".work-items-heading")) {
        found.push({ name: each.textContent.split(":")[0], states: [], priorities: [] });
      } else {
        found.at(-1).states.push(each.querySelector(".state-word").textContent);
        found.at(-1).priorities.push(Number(each.querySelector(".work-item-title").textContent[1]));
      }
    }
    return found;
  });
  for (const group of groups) {
    expect(new Set(group.states), group.name).toEqual(new Set([group.name]));
    expect(group.priorities, group.name).toEqual([...group.priorities].sort());
  }

  // Another order starts again from the first hundred rows.
  await sort(page).selectOption("time");
  await expect(items(page)).toHaveCount(100);
});

test("time order puts the longest first, and items with no recorded time last under their words", async ({ page }) => {
  let sent;
  await change(page, (body) => {
    // One more with no time, filed before everything: its filing is not used.
    const other = body.items.find((item) => item.state === "stopped");
    delete other.since;
    other.filed = "2020-01-01T00:00:00Z";
    sent = body;
  });
  await openItems(page);
  await sort(page).selectOption("time");
  await expect(headings(page)).toHaveText(["Time in state not recorded: 2 items"]);
  expect(await drawnIds(page)).toEqual(atFirst(sent).sort(byTime).map((item) => item.id));
  const under = page.locator("#work-items-rows > .work-items-heading ~ .work-item");
  await expect(under).toHaveCount(2);
  await expect(under.first()).toContainText("since: not recorded");
  await expect(under.last()).toContainText("since: not recorded");
  await expect(rows(page).last()).toContainText("since: not recorded");
});

test("the order works by keyboard and is kept, and one the page does not know is read as priority", async ({ page }) => {
  await openItems(page);
  await sort(page).focus();
  await page.keyboard.press("s");
  await expect(sort(page)).toHaveValue("state");
  await expect(sort(page)).toBeFocused();
  await expect(order(page)).toHaveText("In order of state, and by priority within each.");
  await page.reload();
  await expect(sort(page)).toHaveValue("state");
  await expect(headings(page).nth(1)).toHaveText("Being worked on: 9 items");
  await expect(order(page)).toHaveText("In order of state, and by priority within each.");

  for (const unknown of ["constructor", "scheduler"]) {
    await page.evaluate((value) => window.localStorage.setItem("yoyo-work-items-sort", value), unknown);
    await page.reload();
    await expect(items(page)).toHaveCount(18);
    await expect(sort(page)).toHaveValue("priority");
    await expect(order(page)).toHaveText("In priority order.");
    await expect(headings(page)).toHaveCount(0);
  }
});

test("a heading says its merged rows are still being read, or could not be", async ({ page }) => {
  await page.clock.install();
  let answer = "wait";
  const waiting = [];
  await page.route("**/api/work-items?finished=1", (route) => {
    if (answer === "wait") {
      waiting.push(route);
      return undefined;
    }
    return answer === "fail" ? route.fulfill({ status: 503, json: { error: "the tracker is locked" } }) : route.continue();
  });
  await openItems(page);
  await sort(page).selectOption("state");
  await page.locator("#work-items-filter").click();
  await page.locator("#show-merged").check();
  await expect(headings(page).last()).toHaveText("Merged: still being read");
  await expect(headings(page).nth(1)).toHaveText("Being worked on: 9 items");
  await sort(page).selectOption("time");
  await expect(headings(page)).toHaveText(["Time in state not recorded: the merged and closed items are still being read"]);
  await sort(page).selectOption("state");

  // With nothing else to show, the heading stands and nothing says none match.
  await page.locator("#work-items-search").fill("merged, with");
  await expect(headings(page)).toHaveText(["Merged: still being read"]);
  await expect(headings(page)).toBeVisible();
  await expect(page.locator("#work-items-none")).toBeHidden();

  // It stands too where the rows above it are exactly the hundred drawn.
  await page.locator("#work-items-search").fill("");
  await change(page, (body) => { body.items = body.items.filter((item) => item.state === "ready").slice(0, 100); });
  await page.locator("#show-ready").check();
  await page.keyboard.press("Escape");
  await page.clock.runFor(31000);
  await expect(items(page)).toHaveCount(100);
  await expect(headings(page)).toHaveText(["Ready, not started: 100 items", "Merged: still being read"]);
  await page.unroute("**/api/work-items*");
  await page.locator("#work-items-search").fill("merged, with");

  answer = "fail";
  await expect.poll(() => waiting.length).toBe(1);
  await waiting[0].fulfill({ status: 503, json: { error: "the tracker is locked" } });
  await expect(headings(page)).toHaveText(["Merged: could not be read"]);
  await expect(says(page)).toContainText("the tracker is locked");

  answer = "send";
  await page.clock.runFor(31000);
  await expect(headings(page)).toHaveText(["Merged: 40 items"]);
  await expect(items(page)).toHaveCount(40);
});

test("merged rows read once and then not again say so, until they are read again", async ({ page }) => {
  await page.clock.install();
  let failing = false;
  await page.route("**/api/work-items?finished=1", (route) => failing
    ? route.fulfill({ status: 503, json: { error: "the tracker is locked" } }) : route.continue());
  await openItems(page);
  await sort(page).selectOption("state");
  await page.locator("#work-items-filter").click();
  await page.locator("#show-merged").check();
  await page.keyboard.press("Escape");
  await expect(headings(page).last()).toHaveText("Merged: 40 items");
  await expect(says(page)).not.toContainText("could not be read");

  // They are asked for again only once five minutes have passed.
  failing = true;
  await page.clock.runFor(5 * 60000 + 31000);
  await expect(headings(page).last()).toHaveText("Merged: newer ones could not be read");
  await expect(headings(page).nth(1), "a state whose rows were read keeps its number").toHaveText("Being worked on: 9 items");
  await expect(says(page)).toContainText(/The merged and closed items are as they were read at .* P[SD]T, because newer ones could not be read: the tracker is locked\./);
  await expect(items(page), "the rows already read stay").toHaveCount(58);
  await sort(page).selectOption("time");
  await expect(headings(page)).toHaveText(["Time in state not recorded: newer merged and closed items could not be read"]);
  await sort(page).selectOption("state");

  failing = false;
  await page.clock.runFor(31000);
  await expect(headings(page).last()).toHaveText("Merged: 40 items");
  await expect(says(page)).not.toContainText("could not be read");
});

test("a reading that moves rows leaves the row at the top and the focus where they were", async ({ page }) => {
  await page.clock.install();
  let edit = () => {};
  await change(page, (body) => edit(body));
  await openItems(page);
  await page.locator("#work-items-filter").click();
  await page.locator("#show-ready").check();
  await page.keyboard.press("Escape");
  await page.locator("#work-items-next").click();
  await expect(items(page)).toHaveCount(142);

  // topRow is the first row any of which is in the window, and where it is.
  const topRow = () => items(page).evaluateAll((all) => {
    const found = all.find((each) => each.getBoundingClientRect().bottom > 0);
    return { id: found.getAttribute("data-item"), at: found.getBoundingClientRect().top };
  });
  const placeOf = (id) => page.locator(`.work-item[data-item="${id}"]`).evaluate((each) => each.getBoundingClientRect().top);
  const focusedRow = () => page.evaluate(() => {
    const within = document.activeElement.closest(".work-item");
    return within && within.getAttribute("data-item");
  });
  const read = async (by) => {
    edit = by;
    const came = page.waitForResponse("**/api/work-items");
    await page.clock.runFor(31000);
    await came;
  };
  const drawn = (words) => expect(row(page, words)).toHaveCount(1);

  const ids = await drawnIds(page);
  await page.locator(`.work-item[data-item="${ids[62]}"] button`).first().focus();
  await page.locator(`.work-item[data-item="${ids[60]}"]`).evaluate((each) => window.scrollBy(0, each.getBoundingClientRect().top + 10));
  const before = await topRow();
  expect(before.id).toBe(ids[60]);

  // Rows above it leave, and others from below come in above it.
  await read((body) => {
    body.items = body.items.filter((item) => !ids.slice(3, 10).includes(item.id));
    body.items.filter((item) => ids.slice(120, 140).includes(item.id)).forEach((item) => { item.priority = 0; item.order = -1; });
    body.items.find((item) => item.id === ids[110]).title = "The second reading";
  });
  await drawn("The second reading");
  let now = await topRow();
  expect(now.id).toBe(before.id);
  expect(Math.abs(now.at - before.at)).toBeLessThan(1);
  expect(await focusedRow()).toBe(ids[62]);
  expect((await drawnIds(page)).indexOf(before.id)).not.toBe(60);

  // The top row and the focused one go: the next of each takes its place.
  await read((body) => {
    body.items = body.items.filter((item) => ![ids[60], ids[62]].includes(item.id));
    body.items.find((item) => item.id === ids[110]).title = "The third reading";
  });
  await drawn("The third reading");
  now = await topRow();
  expect(now.id).toBe(ids[61]);
  expect(Math.abs(now.at - before.at)).toBeLessThan(1);
  expect(await focusedRow()).toBe(ids[63]);

  // Moved past the rows drawn, the top row is still drawn, and still there.
  await sort(page).selectOption("time");
  await expect(items(page)).toHaveCount(100);
  const timed = await drawnIds(page);
  await page.locator(`.work-item[data-item="${timed[50]}"] button`).first().focus();
  await page.locator(`.work-item[data-item="${timed[50]}"]`).evaluate((each) => window.scrollBy(0, each.getBoundingClientRect().top + 10));
  const held = await placeOf(timed[50]);
  await read((body) => {
    const dated = body.items.filter((item) => ids.includes(item.id)).sort(byTime);
    dated.find((item) => item.id === timed[50]).since = dated[110].since;
  });
  await expect(items(page)).not.toHaveCount(100);
  expect((await drawnIds(page)).indexOf(timed[50])).toBeGreaterThanOrEqual(100);
  expect(Math.abs(await placeOf(timed[50]) - held)).toBeLessThan(1);
  expect(await focusedRow()).toBe(timed[50]);

  // A reading that fails puts a notice above the rows, and moves none of them.
  await page.route("**/api/work-items*", (route) => route.abort());
  await page.clock.runFor(31000);
  await expect(page.locator("#work-items-stale")).toContainText("the dashboard could not be reached");
  expect(Math.abs(await placeOf(timed[50]) - held)).toBeLessThan(1);
});

test("the order stands beside the filter and is large enough to tap", async ({ page }) => {
  await openItems(page);
  const chooser = await sort(page).boundingBox();
  const filter = await page.locator("#work-items-filter").boundingBox();
  expect(chooser.height).toBeGreaterThanOrEqual(24);
  expect(Math.abs(chooser.y + chooser.height - filter.y - filter.height), "on one line with the filter").toBeLessThan(2);
  for (const value of ["state", "time"]) {
    await sort(page).selectOption(value);
    await expect(headings(page).first()).toBeVisible();
    await noSidewaysScroll(page);
  }
});

test("the finished items are asked for only when wanted, and once", async ({ page }) => {
  const asked = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (url.pathname.endsWith("/api/work-items")) {
      asked.push(url.search);
    }
  });
  await openItems(page);
  expect(asked).toEqual([""]);
  await page.locator("#work-items-search").fill("merged");
  await expect(says(page)).toContainText("hidden by the filter: merged");
  await page.locator("#work-items-search").fill("retired");
  await expect(says(page)).toContainText("hidden by the filter: closed");
  expect(asked.filter((query) => query === "?finished=1")).toHaveLength(1);
});

test("a list the tracker has not renewed stays, marked out of date with its time", async ({ page }) => {
  await openItems(page, "work-items-old");
  await expect(rows(page)).toHaveCount(18);
  await expect(page.locator("#work-items-stale")).toBeVisible();
  await expect(page.locator("#work-items-stale")).toContainText(/Out of date: this is the list as it was read at .* P[SD]T, .* ago\. No newer one could be read: the tracker is locked/);
});

test("a dashboard that stops answering leaves the list, marked out of date", async ({ page }) => {
  await page.clock.install();
  await openItems(page);
  await expect(page.locator("#work-items-stale")).toBeHidden();
  await page.route("**/api/work-items*", (route) => route.abort());
  await page.clock.runFor(31000);
  await expect(page.locator("#work-items-stale")).toContainText("the dashboard could not be reached");
  await expect(rows(page)).toHaveCount(18);
});

test("what the states mean is one press away, with the five steps and every move", async ({ page }) => {
  let listed;
  await change(page, (body) => { listed = body; });
  await openItems(page);
  await press(page, "#explain", "Enter");
  const states = page.locator("#states");
  await expect(states).toBeVisible();
  await expect(states).toContainText("A step is not a share of the work done.");
  for (const step of ["Step 1: Held back", "Step 2: Ready", "Step 3: Being worked on", "Step 4: Approved", "Step 5: Merged"]) {
    await expect(states.getByText(step, { exact: true })).toHaveCount(1);
  }
  const words = await states.locator("dd").allTextContents();
  const said = (list) => list.map((one) => one.says);
  expect(words).toEqual([...said(listed.steps), ...said(listed.states.flatMap((state) => state.details)), ...said(listed.moves)]);
  expect(listed.moves.length).toBeGreaterThan(40);
  for (const word of words) {
    expect(word.trim(), "every state, detail and move has its sentence").not.toBe("");
  }
  await page.keyboard.press("Escape");
  await expect(states).toBeHidden();
  await expect(page.locator("#explain")).toBeFocused();
});

test("what the states mean, opened before the first reading, is filled when it comes and then left alone", async ({ page }) => {
  await page.clock.install();
  let letThrough;
  const held = new Promise((resolve) => { letThrough = resolve; });
  let answers = 0;
  await page.route("**/api/work-items*", async (route) => {
    await held;
    const answer = await route.fetch();
    await route.fulfill({ response: answer });
    answers++;
  });
  await openSample(page, "work-items");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await press(page, "#explain", "Enter");
  const states = page.locator("#states");
  await expect(states).toContainText("The list of states appears once the work items have been read.");
  await expect(states.getByRole("img")).toHaveCount(0);

  letThrough();
  await expect(states.getByRole("img")).toBeVisible();
  await expect(states).not.toContainText("The list of states appears once");
  await expect(states.getByText("Step 1: Held back", { exact: true })).toBeVisible();
  await expect(states.getByRole("heading", { name: "How items move" })).toHaveCount(1);

  // Later readings do not draw it again under the reader.
  const picture = await states.getByRole("img").elementHandle();
  for (let reading = 0; reading < 2; reading++) {
    // The second is asked for only once the first has been drawn.
    const before = answers;
    await page.clock.runFor(61 * 1000);
    await expect.poll(() => answers).toBeGreaterThan(before);
  }
  await expect(page.locator("#work-items")).toHaveAttribute("data-state", "ready");
  expect(await picture.evaluate((img) => img.isConnected), "the window was drawn again while open").toBe(true);
  await expect(states).toBeVisible();
});

for (const colorScheme of ["light", "dark"]) {
  test(`the picture of the states is drawn at its own size in the ${colorScheme} colours`, async ({ page }, info) => {
    await page.emulateMedia({ colorScheme });
    await openItems(page);
    await press(page, "#explain", "Enter");
    const box = page.locator("#states .states-picture");
    const picture = box.getByRole("img");
    await expect(picture).toBeVisible();
    await expect(picture).toHaveAccessibleName(/The lists below say the same in words/);
    await expect.poll(() => picture.evaluate((img) => img.complete && img.naturalWidth)).toBe(1000);
    expect((await picture.boundingBox()).width, "its words are not shrunk to fit the window").toBe(1000);
    const widest = await page.locator("#states p, #states dl").evaluateAll((all) => Math.max(...all.map((one) => one.getBoundingClientRect().width)));
    expect(widest, "its words keep to a line that is easy to read").toBeLessThanOrEqual(46 * 16);
    // Only the picture's own box scrolls sideways, and by keyboard too.
    await noSidewaysScroll(page);
    expect(await page.locator("#states").evaluate((dialog) => dialog.scrollWidth - dialog.clientWidth)).toBeLessThanOrEqual(0);
    const hidden = await box.evaluate((one) => one.scrollWidth - one.clientWidth);
    if (info.project.name === "phone") {
      expect(hidden).toBeGreaterThan(0);
      await box.focus();
      await page.keyboard.press("ArrowRight");
      await expect.poll(() => box.evaluate((one) => one.scrollLeft)).toBeGreaterThan(0);
    } else {
      expect(hidden).toBe(0);
    }
  });
}

test("a run's row says when the run entered its phase in local time, and one with no such record says so", async ({ page }) => {
  // The page adds the year to a time in another year than its clock's, so the
  // clock is held on a day in the row's own year.
  await page.clock.setFixedTime(new Date("2026-12-28T18:00:00Z"));
  await change(page, (body) => {
    const of = (detail) => body.items.find((item) => item.detail === detail);
    of("in-review").since = "2026-07-28T18:05:00Z";
    delete of("developing").since;
  });
  await openItems(page);
  await expect(row(page, ", In review").locator(".work-item-since")).toContainText("since Jul 28, 11:05 PDT");
  const old = row(page, ", Being developed").locator(".work-item-since");
  await expect(old).toContainText("since: not recorded");
  await expect(old, "another time is named as what it is").toContainText(/filed .* P[SD]T/);
});

const publishing = (page) => page.locator("#publishing");
const documents = (page) => page.locator("#publishing-list > li");
const foot = (page) => page.locator("#empty-sections");

test("the documents being published are listed below the items, each with its step, since when and its page", async ({ page }) => {
  await openItems(page);
  await expect(publishing(page).getByRole("heading", { level: 2 })).toHaveText("Documents being published");
  await expect(publishing(page).locator(".fold")).toHaveText("Being published now (3)");
  await expect(documents(page)).toHaveCount(3);
  await expect(foot(page)).not.toContainText("Documents being published");
  const below = await page.evaluate(() => document.getElementById("publishing").getBoundingClientRect().top - document.getElementById("work-items").getBoundingClientRect().bottom);
  expect(below, "the list is below the items").toBeGreaterThanOrEqual(0);
  // They are no rows of the view, and no count of it holds them.
  await expect(says(page)).toContainText("of 192.");
  await expect(row(page, "Example new guide")).toHaveCount(0);

  const [revised, added, waiting] = [documents(page).nth(0), documents(page).nth(1), documents(page).nth(2)];
  await expect(revised).toContainText("In review");
  await expect(revised).toContainText(/since .* P[SD]T/);
  await expect(revised.getByRole("link")).toHaveText("Example <b>design</b>");
  await expect(added).toContainText("Example new guide (not on the main branch yet)");
  await expect(added).toContainText("In the merge queue: waiting for its turn");
  await expect(added.getByRole("link")).toHaveCount(0);
  await expect(waiting).toContainText("since: not recorded");
  // Each with a run in flight says what the run has cost, or why that is unknown.
  await expect(revised.getByRole("listitem")).toHaveText(["25 minutes elapsed, $1.25 so far", /^run run-example-1, started .* P[SD]T$/, "claude-code · claude-opus-5 · account default"]);
  await expect(waiting).toContainText("5 minutes elapsed, cost unknown (no priced invocation is recorded for it yet)");
  await expect(added.getByRole("listitem")).toHaveCount(0);
  await noSidewaysScroll(page);

  await publishing(page).locator(".fold").press("Enter");
  await expect(documents(page).first()).toBeHidden();
  await publishing(page).locator(".fold").press("Enter");
  await revised.getByRole("link").click();
  await expect(page).toHaveURL(/\/documents\/example-design$/);
});

test("with no document being published the list is named on one line at the foot", async ({ page }) => {
  await change(page, (body) => { body.publishing = []; });
  await openItems(page);
  await expect(publishing(page)).toBeHidden();
  await expect(foot(page)).toContainText(/^Nothing to show in: .*Documents being published/);
});

test("a list of documents that may be missing some keeps its place and says why", async ({ page }) => {
  await change(page, (body) => {
    body.publishing = [];
    body.publishing_problem = "the merge queue could not be read";
  });
  await openItems(page);
  await expect(publishing(page)).toContainText("This list may be missing some: the merge queue could not be read");
  await expect(publishing(page)).toContainText("No document was being published, as far as could be read.");
  await expect(foot(page)).not.toContainText("Documents being published");
});

test("a long list of documents shows ten until all are asked for", async ({ page }) => {
  await change(page, (body) => {
    body.publishing = Array.from({ length: 12 }, (_, at) => ({ run_id: "run-" + at, title: "Document " + at, no_page: "not on the main branch yet", step: "In review" }));
  });
  await openItems(page);
  await expect(documents(page).filter({ visible: true })).toHaveCount(10);
  await publishing(page).getByRole("button", { name: "Show all 12" }).click();
  await expect(documents(page).filter({ visible: true })).toHaveCount(12);
});
