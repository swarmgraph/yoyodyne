// The open epics as cards (docs/designs/dashboard-design.md, under "Rules for
// the page": epic cards may sit side by side, what an epic card shows, and an
// epic's history is folded). On the epics sample, in both windows: an epic
// with work running, one with everything done and a long history, and one
// waiting on the operator; on the goal sample, a factory in goal mode, which
// shows no cards. The cards sit side by side in the desktop window and in one
// column in the phone window.
"use strict";

const { test, expect } = require("@playwright/test");
const { openLoaded } = require("../samples");
const { sectionNamed } = require("../sections");
const { rowsOnLoad, shownRows } = require("../lists");

function card(page, id) {
  return page.locator(`#epic-cards > article[data-epic="${id}"]`);
}

test("an epic with work running shows how far it is and the members running now", async ({ page }) => {
  await openLoaded(page, "epics");
  const working = card(page, "yoyodyne-ep1");
  await expect(working.locator("h3")).toHaveText("Local services the harness runs for itself yoyodyne-ep1");
  await expect(working.locator(".epic-state")).toHaveText("Working.");
  const bar = working.locator("progress.epic-bar");
  await expect(bar).toHaveAttribute("max", "7");
  await expect(bar).toHaveAttribute("value", "3");
  await expect(working.locator(".epic-counts")).toHaveText("3 of 7 done, 2 running, 1 ready, 1 waiting");
  const running = working.locator('[data-list="epic-yoyodyne-ep1-running"]');
  await expect(running.locator("h4 button")).toHaveText("Running now: 2");
  await expect(running.locator("li .epic-row-title")).toHaveText([
    "Serve the one dashboard on a socket file in the services folder",
    "Keep the token out of every session",
  ]);
  await expect(working.locator(".epic-cost")).toHaveText("Cost: $41.20 in provider reported cost; no limit is set.");
});

test("an epic with everything done is a short card whose long history is folded until opened", async ({ page }) => {
  await openLoaded(page, "epics");
  const done = card(page, "yoyodyne-ep2");
  await expect(done.locator(".epic-all-done")).toHaveText("Everything in it is done: 50 of 50 members.");
  await expect(done.locator("progress")).toHaveCount(0);
  await expect(done.locator('[data-list$="-running"]')).toHaveCount(0);

  const control = done.locator(".epic-history-head button[aria-expanded]");
  await expect(control).toHaveCount(1);
  await expect(control).toHaveAttribute("aria-expanded", "false");
  await expect(control).toHaveText("History: 20 taken out, 3 joined without you, 44 counted done, 1 left after delivery");
  const landed = done.locator('[data-list="epic-yoyodyne-ep2-landed"]');
  expect(await shownRows(landed.locator("ul > li")), "rows of the history shown when the page loads").toBe(0);

  // Opened, every list in it shows at most ten rows before its Show all.
  await control.click();
  await expect(control).toHaveAttribute("aria-expanded", "true");
  for (const [key, holds] of [["taken-out", 20], ["joined", 3], ["landed", 44], ["feedback", 1]]) {
    const list = done.locator(`[data-list="epic-yoyodyne-ep2-${key}"]`);
    expect(await shownRows(list.locator("ul > li")), `the ${key} list's rows once the history is open`).toBe(Math.min(holds, rowsOnLoad));
  }
  await landed.getByRole("button", { name: "Show all 44" }).click();
  await expect.poll(() => shownRows(landed.locator("ul > li")), "the landed list once all are shown").toBe(44);
  await expect(landed.locator("ul > li").first()).toContainText("Report on the health of piece 1 of the factory (yoyodyne-ep2.1) is done");

  await control.click();
  await expect(control).toHaveAttribute("aria-expanded", "false");
  expect(await shownRows(landed.locator("ul > li")), "rows of the history once it is folded again").toBe(0);
});

test("an epic held by the operator says so in words and lists his waits first", async ({ page }) => {
  await openLoaded(page, "epics");
  const held = card(page, "yoyodyne-ep3");
  await expect(held.locator(".epic-state")).toHaveText("Waiting on you.");
  await expect(held.locator("h4 button")).toHaveText(["Waiting on the operator: 2", "Waiting on the architect: 1"]);
  await expect(held.locator('[data-list="epic-yoyodyne-ep3-waits-operator"] li')).toHaveCount(2);
  await expect(held.locator(".epic-cost")).toHaveText("Cost: $18.50 in provider reported cost, of a limit of $20.00.");
});

test("Open epics sits straight after Waiting on you, one card for each open epic in the read model's order", async ({ page }) => {
  await openLoaded(page, "epics");
  const section = sectionNamed(page, "Open epics");
  await expect(section).toBeVisible();
  await expect(section.locator("h2")).toHaveText("Open epics: 3");
  const ids = await page.locator("#page > .state-ready > section:visible").evaluateAll((all) => all.map((each) => each.id));
  expect(ids.slice(0, 2)).toEqual(["yours", "epics"]);
  await expect(page.locator("#epic-cards > article")).toHaveCount(3);
  expect(await page.locator("#epic-cards > article").evaluateAll((all) => all.map((each) => each.dataset.epic))).toEqual(["yoyodyne-ep1", "yoyodyne-ep2", "yoyodyne-ep3"]);
  // The header keeps the mode and names no epic.
  await expect(page.locator("#factory-mode-says")).toHaveText("Mode: epic mode; only work in the epics you named starts");
  await expect(page.locator("body > header")).not.toContainText("yoyodyne-ep1");
});

test("in goal mode there are no cards", async ({ page }) => {
  await openLoaded(page, "goal");
  await expect(page.locator("#factory-mode-says")).toHaveText("Mode: goal mode; epic mode is off, so the factory works the whole backlog in priority order");
  await expect(page.locator("#epics")).toBeHidden();
  await expect(page.locator(".epic-card")).toHaveCount(0);
});

test("the cards sit side by side in a wide window and in one column on a phone", async ({ page }) => {
  await openLoaded(page, "epics");
  const boxes = await page.locator("#epic-cards > article").evaluateAll((all) =>
    all.map((each) => {
      const box = each.getBoundingClientRect();
      const probe = document.createElement("span");
      probe.textContent = "0".repeat(10);
      // Out of the card's grid, so it is as wide as its text and no wider.
      probe.style.position = "absolute";
      each.appendChild(probe);
      const ch = probe.getBoundingClientRect().width / 10;
      probe.remove();
      return { left: box.left, right: box.right, top: box.top, bottom: box.bottom, width: box.width, ch };
    }),
  );
  if (test.info().project.name === "phone") {
    for (let at = 1; at < boxes.length; at++) {
      expect(Math.round(boxes[at].left), `card ${at + 1} starts where the first does`).toBe(Math.round(boxes[0].left));
      expect(boxes[at].top, `card ${at + 1} sits below card ${at}`).toBeGreaterThanOrEqual(boxes[at - 1].bottom);
    }
    return;
  }
  // In the desktop window they sit side by side, at most three to a row,
  // reading left to right and then down, each at least about 45 and at most
  // about 75 characters wide, each as tall as what it holds.
  expect(Math.round(boxes[1].top), "the second card sits beside the first").toBe(Math.round(boxes[0].top));
  const rows = [];
  for (const box of boxes) {
    const row = rows.find((each) => Math.round(each[0].top) === Math.round(box.top));
    if (row) {
      expect(box.left, "a card sits to the right of the one before it in its row").toBeGreaterThanOrEqual(row[row.length - 1].right);
      row.push(box);
    } else {
      if (rows.length > 0) {
        expect(box.top, "a new row starts below the row before it").toBeGreaterThan(rows[rows.length - 1][0].top);
      }
      rows.push([box]);
    }
  }
  for (const row of rows) {
    expect(row.length, "cards in one row").toBeLessThanOrEqual(3);
  }
  for (const [at, box] of boxes.entries()) {
    expect(box.width / box.ch, `card ${at + 1}'s width in characters`).toBeGreaterThanOrEqual(44);
    expect(box.width / box.ch, `card ${at + 1}'s width in characters`).toBeLessThanOrEqual(80);
  }
  const heights = new Set(rows[0].map((box) => Math.round(box.bottom - box.top)));
  expect(heights.size, "cards in one row keep their own heights").toBeGreaterThan(1);
});
