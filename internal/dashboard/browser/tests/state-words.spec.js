// State words, the left edges of cards, the type sizes and the small labels, as
// docs/parts/dashboard-styles.md sets them, on every page that shows a state, in
// both windows and both colour schemes: a state word has the one shape and one
// of the five colours; a card's edge has the colour of its state word, is
// double only where the card waits on the operator, and dotted only where it
// waits on anything else; nothing is under 13 pixels; and a label is in ordinary
// letters. styles_test.go reads the style file for the same names.
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample, openLoaded } = require("../samples");

const cardsOf = ".card, .held, .epic-card, .document-entry";

async function ready(page, sample, path) {
  await openSample(page, sample, path);
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
}

// Each place a state word is drawn, with what opens it.
const places = [
  { name: "the main page", open: async (page) => {
    await openLoaded(page, "long");
    // Every folded list is opened, so its cards are drawn and measured too.
    for (const fold of await page.locator("button.fold[aria-expanded=false]").all()) {
      if (await fold.isVisible()) {
        await fold.click();
      }
    }
  } },
  { name: "the busy main page", open: (page) => openLoaded(page, "busy") },
  { name: "the epic cards", open: (page) => openLoaded(page, "epics") },
  { name: "a work item's card", open: async (page) => {
    await openLoaded(page, "busy");
    await page.locator("#cards .card-title .item-open").first().click();
    await expect(page.locator("#card")).toHaveAttribute("data-state", "ready");
  } },
  { name: "the work items page", open: (page) => ready(page, "work-items", "/work-items") },
  { name: "the Design Documents page", open: async (page) => {
    await ready(page, "documents", "/documents");
    await page.locator("#documents-filter").selectOption("either");
  } },
  { name: "a document's page", open: async (page) => {
    await ready(page, "documents", "/documents/sample-goals");
    await expect(page.locator("#document-formatted .state-word").first()).toBeVisible();
  } },
];

// drawn is every visible state word and card, the smallest text, and the
// labels, with the page's five colours to hold them to.
async function drawn(page) {
  return page.evaluate((cardSelector) => {
    const probe = document.body.appendChild(document.createElement("span"));
    const colours = {};
    for (const tone of ["plain", "working", "waiting", "wrong", "landed"]) {
      probe.className = "state-word tone-" + tone;
      const style = getComputedStyle(probe);
      colours[style.color + " on " + style.backgroundColor] = tone;
    }
    probe.remove();
    const visible = (selector) => [...document.querySelectorAll(selector)].filter((element) => element.checkVisibility() && element.getClientRects().length > 0);
    const words = visible(".state-word").map((element) => {
      const style = getComputedStyle(element);
      return {
        says: element.textContent,
        shape: [style.fontFamily, style.fontSize, style.fontWeight, style.textTransform, style.letterSpacing, style.borderTopLeftRadius,
          ...["Top", "Right", "Bottom", "Left"].map((side) => style["border" + side + "Width"] + " " + style["border" + side + "Style"])].join("; "),
        colour: colours[style.color + " on " + style.backgroundColor] || "none of the five",
        edged: [style.borderTopColor, style.borderLeftColor].every((colour) => colour === style.color),
        inside: element.getBoundingClientRect().right <= element.parentElement.getBoundingClientRect().right + 1,
      };
    });
    const cards = visible(cardSelector).map((element) => {
      const style = getComputedStyle(element);
      // How much of a document is built says nothing good or bad, so the
      // word after it is the one the edge repeats.
      const word = element.querySelector(".state-word:not(.document-built)");
      return {
        says: element.innerText.replace(/\s+/g, " ").slice(0, 400), word: word && word.textContent,
        words: [...element.querySelectorAll(".state-word")].map((each) => each.textContent),
        yours: element.closest("#yours") !== null,
        edge: style.borderLeftStyle, colour: style.borderLeftColor, wordColour: word && getComputedStyle(word).color,
      };
    });
    let smallest = { size: Infinity };
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const element = walker.currentNode.parentElement;
      if (walker.currentNode.data.trim() && element.checkVisibility()) {
        const size = parseFloat(getComputedStyle(element).fontSize);
        if (size < smallest.size) {
          smallest = { size, says: walker.currentNode.data.trim().slice(0, 60) };
        }
      }
    }
    const spaced = visible("body *").filter((element) => {
      const style = getComputedStyle(element);
      return style.textTransform === "uppercase" || style.letterSpacing !== "normal";
    }).map((element) => element.className || element.tagName);
    return { family: getComputedStyle(document.body).fontFamily, words, cards, smallest, spaced };
  }, cardsOf);
}

for (const scheme of ["light", "dark"]) {
  for (const place of places) {
    test(`every state word on ${place.name} has one shape, and its card's edge agrees with it, in ${scheme} colours`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await place.open(page);
      const { family, words, cards, smallest, spaced } = await drawn(page);
      expect(words.length, "state words shown").toBeGreaterThan(0);
      const shape = [family, "13px", "600", "none", "normal", "4px", ...Array(4).fill("1px solid")].join("; ");
      for (const word of words) {
        expect(word.says.trim(), "a state word says its state").not.toBe("");
        expect(word, word.says).toMatchObject({ shape, edged: true, inside: true });
        expect(word.colour, word.says).not.toBe("none of the five");
      }
      for (const card of cards) {
        if (card.word) {
          expect(card.colour, card.says).toBe(card.wordColour);
        }
        const yours = card.yours || /, yours$|^Waiting on you\.$/.test(card.word || "");
        expect(card.edge === "double", "a double edge is the operator's: " + card.says).toBe(yours);
        if (!yours) {
          const waits = /wait|not yet handled|^blocked|held until|kept by your answer/i.test(card.word || "") || /, waiting not being worked on/.test(card.says) || card.words.includes("held until epic mode ends");
          expect(card.edge, card.says).toBe(waits ? "dotted" : "solid");
        }
      }
      expect(smallest.size, "the smallest text, " + smallest.says).toBeGreaterThanOrEqual(13);
      expect(spaced, "in capitals or spaced letters").toEqual([]);
    });
  }

  test(`the panels beside a passage colour each state by what it says, in ${scheme} colours`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await ready(page, "documents", "/documents/sample-goals");
    const passage = page.locator("li.passage", { hasText: "A neighbour can borrow a tool" });
    await passage.focus();
    await passage.press("Enter");
    const choose = async (name) => {
      await page.locator(".passage-actions button").click();
      await page.locator("#passage-menu").getByRole("menuitem", { name, exact: true }).click();
    };
    const states = async (part) => (await drawn(page)).words.filter((word) => part.includes(word.says)).map((word) => word.colour);
    await choose("What became of its edits");
    await expect(page.locator("#outcome")).toHaveAttribute("data-state", "ready");
    expect(await states(["Open, with no outcome yet", "Satisfied, with evidence", "Made before outcomes were kept"])).toEqual(["waiting", "landed", "plain"]);
  });
}

// What a blocked program manager waits on is in its entries rather than its
// word, which is "blocked" whoever it waits on: red and double where that is
// the operator alone, red and dotted where it is somebody else too, and amber
// and dotted where nothing is the operator's.
const managers = [
  { agent: "access-pgm", waitsOn: "the operator alone", colour: "wrong", edge: "double" },
  { agent: "release-pgm", waitsOn: "the operator and the architect", colour: "wrong", edge: "dotted" },
  { agent: "writing-pgm", waitsOn: "the architect alone", colour: "waiting", edge: "dotted" },
];
for (const scheme of ["light", "dark"]) {
  test(`a blocked program manager is coloured and edged by who it waits on, in ${scheme} colours`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.route("**/api/standing", async (route) => {
      const response = await route.fetch();
      const instances = managers.map(({ agent }) => require(`../../testdata/fixtures/report-${agent}.json`).instance);
      await route.fulfill({ response, json: Object.assign(await response.json(), { program_managers: instances }) });
    });
    await openLoaded(page, "quiet");
    for (const { agent, waitsOn, colour, edge } of managers) {
      const { words, cards } = await drawn(page);
      const card = cards.find((each) => each.says.includes(agent));
      expect(card, waitsOn).toMatchObject({ word: "blocked", edge, colour: card.wordColour });
      const row = page.locator("#managers .manager", { hasText: agent });
      await expect(row.locator(".state-word"), waitsOn).toHaveClass("state-word tone-" + colour);
      expect(words.filter((word) => word.says === "blocked").map((word) => word.colour)).toEqual(managers.map((each) => each.colour));
      await row.locator(`[data-report="${agent}"]`).click();
      await expect(page.locator("#report")).toHaveAttribute("data-state", "ready");
      const status = page.locator("#report .manager-line .state-word");
      await expect(status).toHaveText("blocked");
      await expect(status, "the report card, waiting on " + waitsOn).toHaveClass("state-word tone-" + colour);
      await page.keyboard.press("Escape");
      await expect(page.locator("#report")).toBeHidden();
    }
  });
}

// Work in the delivery panel is coloured as the work items page colours it, and
// a flag on it is amber. A state word that takes more than one line has one
// whole box round all of them, wherever the panel puts it.
for (const [width, height] of [[1366, 850], [390, 844]]) {
  test(`a long state word in the delivery panel keeps one whole box, at ${width} pixels wide`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await ready(page, "documents", "/documents/sample-goals");
    await page.route("**/api/documents/sample-goals/delivery?*", async (route) => {
      const body = await (await route.fetch()).json();
      Object.assign(body.open[0], { state: "Being worked on", state_key: "worked-on", detail: "Paused for something outside it", detail_key: "paused" });
      await route.fulfill({ json: body });
    });
    const passage = page.locator("li.passage", { hasText: "A neighbour can borrow a tool" });
    await passage.focus();
    await passage.press("Enter");
    await page.locator(".passage-actions button").click();
    await page.locator("#passage-menu").getByRole("menuitem", { name: "Its delivery", exact: true }).click();
    await expect(page.locator("#delivery")).toHaveAttribute("data-state", "ready");
    await expect(page.locator("#delivery-open .state-word")).toHaveClass([/tone-waiting/, /tone-waiting/]);
    const word = page.locator("#delivery-open .state-word", { hasText: "Based on an older revision" });
    await word.scrollIntoViewIfNeeded();
    const box = () => word.evaluate((element) => {
      const edge = element.getBoundingClientRect();
      const range = document.createRange();
      range.selectNodeContents(element);
      const text = [...range.getClientRects()];
      const style = getComputedStyle(element);
      return {
        boxes: element.getClientRects().length,
        lines: new Set(text.map((line) => Math.round(line.top))).size,
        inside: text.every((line) => line.left >= edge.left && line.right <= edge.right && line.top >= edge.top - 1 && line.bottom <= edge.bottom + 1),
        fits: element.scrollWidth <= element.clientWidth && edge.right <= element.parentElement.getBoundingClientRect().right + 1,
        edges: [...new Set(["Top", "Right", "Bottom", "Left"].map((side) => style["border" + side + "Width"] + " " + style["border" + side + "Style"]))],
        corners: [...new Set(["TopLeft", "TopRight", "BottomLeft", "BottomRight"].map((corner) => style["border" + corner + "Radius"]))],
      };
    });
    const whole = { boxes: 1, inside: true, fits: true, edges: ["1px solid"], corners: ["4px"] };
    expect(await box(), "as the panel draws it").toMatchObject(whole);
    // Its line is made too narrow for the words, so the box has to hold more
    // than one line however wide the panel is.
    await word.evaluate((element) => { element.parentElement.style.width = "7rem"; });
    const wrapped = await box();
    expect(wrapped, "over more than one line").toMatchObject(whole);
    expect(wrapped.lines).toBeGreaterThan(1);
  });
}

test("the main page shows all three edges, and Who acts next fits on one line", async ({ page }) => {
  await places[0].open(page);
  const { cards } = await drawn(page);
  expect([...new Set(cards.map((card) => card.edge))].sort()).toEqual(["dotted", "double", "solid"]);
  const labels = page.locator(".held .figure-row dt:visible", { hasText: "Who acts next" });
  await expect(labels.first()).toBeVisible();
  const lines = await labels.evaluateAll((all) => all.map((label) => {
    const words = document.createRange();
    words.selectNodeContents(label);
    return new Set([...words.getClientRects()].map((line) => Math.round(line.top))).size;
  }));
  expect(new Set(lines), "lines each takes").toEqual(new Set([1]));
});
