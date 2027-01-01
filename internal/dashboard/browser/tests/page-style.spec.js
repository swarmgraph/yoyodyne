// How the dashboard's pages draw five things alike, in both windows: the main
// page's work items, readable in the light and the dark colours; Waiting
// on a decision with its content under its heading, as every section has it;
// links on the page for one document, and the boxes a person writes in there,
// in the light and the dark colours; and the time each page was read, written
// the one way docs/designs/dashboard-design.md ("Rules for the page") sets.
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample, openLoaded } = require("../samples");

// token is the colour one of the stylesheet's own names stands for now.
async function token(page, name) {
  return page.evaluate((named) => {
    const probe = document.createElement("span");
    probe.style.color = "var(" + named + ")";
    document.body.appendChild(probe);
    const colour = getComputedStyle(probe).color;
    probe.remove();
    return colour;
  }, name);
}

// looks is how each visible element the locator finds is drawn, with the
// contrast of its text against the first background behind it.
async function looks(locator) {
  return locator.evaluateAll((all) => {
    const rgb = (value) => value.match(/[\d.]+/g).map(Number);
    const luminance = (value) => {
      const [r, g, b] = rgb(value).map((v) => (v / 255 <= 0.03928 ? v / 255 / 12.92 : Math.pow((v / 255 + 0.055) / 1.055, 2.4)));
      return 0.2126 * r + 0.7152 * g + 0.0722 * b;
    };
    return all.filter((element) => element.checkVisibility()).map((element) => {
      const style = getComputedStyle(element);
      let behind = element;
      while (rgb(getComputedStyle(behind).backgroundColor)[3] === 0 && behind.parentElement) {
        behind = behind.parentElement;
      }
      const lights = [luminance(style.color), luminance(getComputedStyle(behind).backgroundColor)].sort((a, b) => b - a);
      return {
        words: (element.textContent || element.id).trim().slice(0, 60),
        colour: style.color, background: style.backgroundColor, line: style.textDecorationLine,
        contrast: (lights[0] + 0.05) / (lights[1] + 0.05),
        size: style.fontSize, weight: style.fontWeight, radius: style.borderTopLeftRadius,
        padding: [style.paddingTop, style.paddingLeft],
        border: [style.borderTopStyle, style.borderTopWidth, style.borderTopColor],
        inside: element.getBoundingClientRect().right <= element.parentElement.getBoundingClientRect().right + 1,
      };
    });
  });
}

async function openDocument(page, id, sample) {
  await openSample(page, sample || "documents", "/documents/" + id);
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await expect(page.locator("#page")).toHaveAttribute("data-formatted", "available");
}

// choose selects the passage holding words and takes one action on it.
async function choose(page, words, action) {
  const passage = page.locator("#document-formatted .passage", { hasText: words }).first();
  await passage.focus();
  await passage.press("Enter");
  await page.locator(".passage-actions button").click();
  await page.locator("#passage-menu").getByRole("menuitem", { name: action, exact: true }).click();
}

test("Waiting on a decision shows its content under its heading, in the colour other sections use", async ({ page }) => {
  await openLoaded(page, "long");
  await expect(page.locator("#waiting")).toHaveAttribute("data-state", "ready");
  const drawn = (id) => page.locator(id).evaluate((section) => {
    const box = (element) => element.getBoundingClientRect();
    const [head, content] = [box(section.querySelector(".panel-head")), box(section.querySelector(".section-ready"))];
    return { colour: getComputedStyle(section).color, under: content.top >= head.bottom, left: content.left - head.left, width: content.width - head.width };
  });
  const waiting = await drawn("#waiting");
  expect(waiting.under, "the content starts below the heading").toBe(true);
  expect(Math.abs(waiting.left), "the content starts where the heading does").toBeLessThanOrEqual(1);
  expect(Math.abs(waiting.width), "the content has the section's whole width").toBeLessThanOrEqual(1);
  expect(waiting).toEqual(await drawn("#factory"));
  expect(waiting.colour).toBe(await token(page, "--ink"));
});

test("the line that says a page is reading is grey, with its mark beside its words", async ({ page }) => {
  await page.route("**/api/standing", () => {});
  await openSample(page, "quiet");
  const line = page.locator("#page > .state-loading > .reading-line");
  await expect(line).toBeVisible();
  expect(await line.evaluate((element) => {
    const style = getComputedStyle(element);
    return [style.display, style.alignItems, style.columnGap, style.color];
  })).toEqual(["flex", "center", "8px", await token(page, "--muted")]);
});

for (const scheme of ["light", "dark"]) {
  test(`every link on a document's page is the dashboard's blue and underlined, in ${scheme} colours`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await openDocument(page, "documents-pass");
    const blue = await token(page, "--accent-ink");
    // linksIn holds every link shown in one part of the page to the rule.
    const linksIn = async (part) => {
      await expect(page.locator(part + " a[href]:visible").first(), part + " shows a link").toBeVisible();
      for (const link of await looks(page.locator(part + " a[href]"))) {
        const named = part + ": " + link.words;
        expect(link.colour, named).toBe(blue);
        expect(link.line, named).toContain("underline");
        expect(link.contrast, named).toBeGreaterThanOrEqual(4.5);
      }
    };
    if (await page.locator("#tree-box").isHidden()) {
      await page.locator("#tree-switch").click();
    }
    await page.locator("#about-switch").click();
    await page.locator("#search-words").fill("tree");
    for (const part of ["header", "#tree", "#search-results", "#document-about", "#document-formatted"]) {
      await linksIn(part);
    }
    // A link in the selected passage stands on that passage's tint.
    const passage = page.locator("#document-formatted .passage", { hasText: "Links:" });
    await passage.focus();
    await passage.press("Enter");
    await expect(passage).toHaveAttribute("data-selected", "true");
    await linksIn("#document-formatted .passage[data-selected=true]");
    await page.locator("#open-conflicts").click();
    await linksIn("#conflicts");
    await page.locator("#side-switch").press("Escape");
    await page.locator("#open-waiting").click();
    await linksIn("#waiting");
  });

  test(`the work items, the documents and the roles read well in ${scheme} colours, with nothing told by colour alone`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await openLoaded(page, "busy");
    await page.locator("#work-items-filter").click();
    const faint = (await looks(page.locator("#work-items *, #publishing *, #roles *"))).filter((each) => each.words && each.contrast < 4.5);
    expect(faint).toEqual([]);
    // Every row says its state and detail in words, and a step's bars repeat a
    // step that is written.
    const untold = await page.locator(".work-item").evaluateAll((all) => all.filter((row) => {
      const words = (part) => (row.querySelector(part) || { textContent: "" }).textContent.trim();
      return !words(".state-word") || !words(".work-item-detail") || (row.querySelector(".work-item-bars") && !/step \d/i.test(words(".work-item-step")));
    }).length);
    expect(untold).toBe(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize().width);
  });

  test(`each writing box on a document's page has the dashboard's own style and ordinary text, in ${scheme} colours`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await openDocument(page, "documents-pass", "documents-waiting");
    const [ink, panel, rule] = [await token(page, "--ink"), await token(page, "--panel"), await token(page, "--rule-strong")];
    // boxesIn holds the boxes in one part to the style, and what is typed in
    // them to the size and weight of the ordinary text there.
    const boxesIn = async (part, count, text) => {
      await expect(page.locator(part + " textarea:visible")).toHaveCount(count);
      for (const box of await looks(page.locator(part + " textarea"))) {
        expect(box, part).toMatchObject({
          colour: ink, background: panel, border: ["solid", "1px", rule], radius: "6px", padding: ["8px", "11.2px"],
          size: text.size, weight: text.weight, inside: true,
        });
        expect(box.contrast, part).toBeGreaterThanOrEqual(4.5);
      }
    };
    const [reading] = await looks(page.locator("#document-formatted p.passage").first());
    expect(reading.weight).toBe("400");

    await choose(page, "Every branch opens and closes", "Suggest an edit");
    await boxesIn(".passage-editor", 2, reading);
    await page.locator(".passage-editor").getByRole("button", { name: "Ask about this edit" }).click();
    await expect(page.locator("#thread")).toBeVisible();
    const [beside] = await looks(page.locator("#side"));
    expect(beside).toMatchObject({ size: "16px", weight: "400" });
    await boxesIn("#thread-form", 1, beside);
    await page.locator("#side-switch").press("Escape");
    await page.locator("#open-waiting").click();
    await page.locator("#waiting .view-entry").getByRole("button", { name: "Decline", exact: true }).first().click();
    await boxesIn("#waiting", 1, beside);
  });
}

for (const { name, path, api, reading } of [
  { name: "Design Documents", path: "/documents", api: "documents" },
  { name: "Backlog", path: "/backlog", api: "backlog", reading: { items: [] } },
  // The dashboard's machine is in another zone than the reader, whose zone the
  // time is said in.
  { name: "Delivery", path: "/delivery", api: "delivery", reading: { zone: "America/New_York", days: [], weeks: [], sources: [] } },
  { name: "Workflow", path: "/workflow", api: "workflow" },
]) {
  test(`the ${name} page says when it was read in the reader's zone, named, with no seconds`, async ({ page }) => {
    await page.clock.setFixedTime(new Date("2026-12-28T18:06:00Z"));
    let observed = "2026-12-28T18:05:09Z";
    await page.route("**/api/" + api, async (route) => {
      const body = reading || await (await route.fetch()).json();
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ ...body, observed_at: observed }) });
    });
    await openSample(page, "documents", path);
    await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
    await expect(page.locator("#observed-at")).toHaveText("10:05 PST");
    observed = "2026-12-28T00:05:09Z";
    await page.reload();
    await expect(page.locator("#observed-at")).toHaveText("Dec 27, 16:05 PST");
  });
}
