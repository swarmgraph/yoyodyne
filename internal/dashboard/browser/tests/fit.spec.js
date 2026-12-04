// Check 5 of docs/designs/dashboard-browser-tests.md: nothing runs off the
// page. On the long sample, at both window sizes, the page does not scroll
// sideways, and no element a person can see has its right edge more than one
// pixel past the window's right edge. There is one test for the page, one for
// its header, and one for each section sections.json lists, so a failure
// names the section it found.
"use strict";

const { test, expect } = require("@playwright/test");
const { openLoaded } = require("../samples");
const { sections, sectionNamed } = require("../sections");
const { failsToday, marksNameTests, designPass } = require("../marks");

// The parts of the page today's page fails this check on, each with why, in
// both windows. Every other section fits in both.
const runningNow = "on today's page a run's stage label in Running now (.phase) never wraps, so the long sample's longest stage stretches the grid of cards past the window's right edge; " + designPass + " sets lists in one column that fits the window";
const marks = {
  "the page": { reason: "today's page scrolls sideways: " + runningNow },
  "Running now": { reason: runningNow },
};
marksNameTests(marks, ["the page", "the header", ...sections.map((section) => section.heading)]);

// pastTheEdge names the first few elements under root that a person can see
// past the window's right edge. Part of an element that something around it
// clips, such as a box that scrolls on its own, is not seen, so an element
// counts only as far as the boxes around it let it show.
async function pastTheEdge(root, width) {
  return root.evaluate((top, edge) => {
    const seen = (element) => {
      let right = element.getBoundingClientRect().right;
      for (let around = element.parentElement; around; around = around.parentElement) {
        const style = getComputedStyle(around);
        if (style.overflowX !== "visible") {
          right = Math.min(right, around.getBoundingClientRect().right);
        }
      }
      return right;
    };
    const name = (element) => {
      const what = element.tagName.toLowerCase() + (element.id ? "#" + element.id : "") + (typeof element.className === "string" && element.className ? "." + element.className.trim().split(/\s+/).join(".") : "");
      const text = (element.textContent || "").replace(/\s+/g, " ").trim().slice(0, 60);
      return what + (text ? ` "${text}"` : "");
    };
    const found = [];
    for (const element of [top, ...top.querySelectorAll("*")]) {
      const box = element.getBoundingClientRect();
      if (box.width === 0 || box.height === 0 || !element.checkVisibility({ visibilityProperty: true })) {
        continue;
      }
      const right = seen(element);
      if (right > edge + 1) {
        found.push(`${name(element)} reaches ${Math.round(right)}px`);
        if (found.length === 5) {
          break;
        }
      }
    }
    return found;
  }, width);
}

test("the page does not scroll sideways", async ({ page }) => {
  failsToday(marks, "the page");
  await openLoaded(page, "long");
  const width = page.viewportSize().width;
  const wide = await page.evaluate(() => document.documentElement.scrollWidth);
  expect(wide, `the page's width, in a window ${width} pixels wide`).toBeLessThanOrEqual(width);
});

test("nothing in the page's header runs off the page", async ({ page }) => {
  failsToday(marks, "the header");
  await openLoaded(page, "long");
  const width = page.viewportSize().width;
  expect(await pastTheEdge(page.locator("body > header"), width), `past the right edge of a window ${width} pixels wide`).toEqual([]);
});

for (const section of sections) {
  test(`nothing in the section ${section.heading} runs off the page`, async ({ page }) => {
    failsToday(marks, section.heading);
    await openLoaded(page, "long");
    const found = sectionNamed(page, section.heading);
    await expect(found, `the long sample shows the section ${section.heading}`).toBeVisible();
    const width = page.viewportSize().width;
    expect(await pastTheEdge(found, width), `past the right edge of a window ${width} pixels wide`).toEqual([]);
  });
}
