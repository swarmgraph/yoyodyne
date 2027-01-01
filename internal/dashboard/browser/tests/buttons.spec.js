// The dashboard's buttons, and everything else that can be tapped, as rules 10
// to 12 of docs/parts/dashboard-styles.md set them, on every page and in both
// windows: a panel has at most one solid button and one given no style is quiet;
// every button has a hover, a pressed and a focus look its words can be read in,
// in both colour schemes; and at 390 pixels wide nothing to tap is under 24
// pixels tall. Then what a button does while its act is being sent, on a
// document's page and in the main page's decisions window; the names of work
// items; a button that stays chosen; and the room between a label and its box.
"use strict";

const { test, expect } = require("@playwright/test");
const { openSample, openLoaded } = require("../samples");

const goal = "A neighbour can borrow a tool";

async function ready(page, sample, path) {
  await openSample(page, sample, path);
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
}

// beside opens a panel beside the sample goal's passage.
async function beside(page, action, area, sample) {
  await ready(page, sample || "documents", "/documents/sample-goals");
  const passage = page.locator("li.passage", { hasText: goal });
  await passage.focus();
  await passage.press("Enter");
  await page.locator(".passage-actions button").click();
  await page.locator("#passage-menu").getByRole("menuitem", { name: action, exact: true }).click();
  await expect(page.locator(area)).toBeVisible();
}

async function openDecisions(page) {
  await openLoaded(page, "documents-waiting");
  await page.getByRole("button", { name: "Read each decision whole and decide, one at a time" }).click();
  await expect(page.locator("#decide").getByRole("button", { name: "Approve", exact: true })).toBeVisible();
}

async function openList(page) {
  await ready(page, "documents-waiting", "/documents/documents-pass");
  await page.locator("#open-waiting").click();
  await expect(page.locator("#waiting")).toHaveAttribute("data-state", "ready");
}

// Every page and panel, with what opens it and how many solid buttons it shows.
// Each question on a list of them is a panel of its own.
const places = [
  { name: "the token form", solid: 1, open: async (page) => {
    await page.route("**/api/**", (route) => route.fulfill({ status: 401, json: { error: "no" } }));
    await openSample(page, "quiet");
    await expect(page.locator("#signin")).toBeVisible();
  } },
  { name: "the main page", solid: 0, open: (page) => openLoaded(page, "long") },
  { name: "the busy main page", solid: 0, open: (page) => openLoaded(page, "busy") },
  { name: "the epic cards", solid: 0, open: (page) => openLoaded(page, "epics") },
  { name: "a work item's card", solid: 0, open: async (page) => {
    await openLoaded(page, "busy");
    await page.locator("#work-items-rows .item-open").first().click();
    await expect(page.locator("#card")).toHaveAttribute("data-state", "ready");
  } },
  { name: "the decisions window", solid: 1, open: async (page) => {
    await openDecisions(page);
    await page.locator("#decide").getByRole("button", { name: "Decline", exact: true }).click();
    await expect(page.locator("#decide-reason")).toBeVisible();
  } },
  { name: "the work items with their filter open", solid: 0, open: async (page) => {
    await openLoaded(page, "work-items");
    await page.locator("#work-items-filter").click();
    await page.locator("#work-items-menu .tree-caret").first().click();
  } },
  { name: "the backlog page", solid: 0, open: (page) => ready(page, "documents", "/backlog") },
  { name: "the delivery page", solid: 0, open: (page) => ready(page, "documents", "/delivery") },
  // With a role checked and one of its arrows chosen, so Clear, Back, Next and
  // Reset are on.
  { name: "the Workflow page", solid: 0, open: async (page) => {
    await ready(page, "documents", "/workflow");
    await page.locator("#workflow-roles input").nth(1).check();
    await page.locator("#workflow-list button").first().click();
  } },
  { name: "the Design Documents page", solid: 0, open: (page) => ready(page, "documents", "/documents") },
  { name: "a document's page with its tree and search", solid: 0, open: async (page) => {
    await ready(page, "documents", "/documents/documents-pass");
    if (await page.locator("#tree-box").isHidden()) {
      await page.locator("#tree-switch").click();
    }
    await page.locator("#search-words").fill("tree");
    await expect(page.locator("#search-results button").first()).toBeVisible();
  } },
  { name: "a passage's menu", solid: 0, open: async (page) => {
    await ready(page, "documents", "/documents/sample-goals");
    const passage = page.locator("li.passage", { hasText: goal });
    await passage.focus();
    await passage.press("Enter");
    await page.locator(".passage-actions button").click();
    await expect(page.locator("#passage-menu")).toBeVisible();
  } },
  { name: "the button by highlighted words", solid: 0, open: async (page) => {
    await ready(page, "documents", "/documents/sample-goals");
    await page.locator("li.passage", { hasText: goal }).evaluate((passage, words) => {
      const text = document.createTreeWalker(passage, NodeFilter.SHOW_TEXT);
      while (text.nextNode() && !text.currentNode.data.includes(words)) { /* the passage's own words */ }
      const from = text.currentNode.data.indexOf(words);
      window.getSelection().setBaseAndExtent(text.currentNode, from, text.currentNode, from + words.length);
    }, goal);
    await expect(page.locator(".highlight-actions button")).toBeVisible();
  } },
  { name: "the editor", solid: 1, open: async (page) => {
    await beside(page, "Suggest an edit", ".passage-editor");
    await expect(page.locator(".editor-affects [data-state=ready]")).toHaveCount(1);
  } },
  { name: "the thread", solid: 1, open: (page) => beside(page, "Ask about this", "#thread") },
  { name: "the graph", solid: 0, open: async (page) => {
    await beside(page, "What it connects to", "#graph");
    await expect(page.locator("#graph-list .graph-link").first()).toBeVisible();
  } },
  { name: "the impact panel", solid: 1, open: async (page) => {
    await beside(page, "What an edit would affect", "#impact", "documents-waiting");
    await expect(page.locator("#impact-asks").getByRole("button", { name: "Approve" })).toBeVisible();
    await expect(page.locator("#impact-earlier .view-entry").first()).toBeVisible();
    await page.locator("#impact-asks").getByRole("button", { name: "Talk it through first" }).click();
  } },
  { name: "what became of a passage's edits", solid: 0, open: async (page) => {
    await beside(page, "What became of its edits", "#outcome");
    await expect(page.locator("#outcome")).toHaveAttribute("data-state", "ready");
  } },
  { name: "the delivery panel", solid: 0, open: async (page) => {
    await beside(page, "Its delivery", "#delivery");
    await expect(page.locator("#delivery")).toHaveAttribute("data-state", "ready");
  } },
  { name: "the verification panel", solid: 0, open: async (page) => {
    await beside(page, "How it is checked", "#verification");
    await expect(page.locator("#verification")).toHaveAttribute("data-state", "ready");
  } },
  { name: "what changed", solid: 0, open: async (page) => {
    await ready(page, "documents", "/documents/sample-goals");
    await page.locator("#open-changes").click();
    await expect(page.locator("#changes")).toHaveAttribute("data-state", "ready");
    await expect(page.locator("#changes").getByRole("button", { name: /^Its delivery: / })).toBeVisible();
  } },
  { name: "the conflicts view", solid: 0, open: async (page) => {
    const standing = { passage: "p1.1", heading: "Goals", opens: goal, says: "Made up.", evidence: [], unknown: ["Made up."], next: "The architect." };
    await page.route("**/api/documents/sample-goals/standings", (route) => route.fulfill({ json: { commit: "a".repeat(40), says: "Made up.",
      broken: [{ ...standing, state: "Not met" }], not_checked: [{ ...standing, state: "Not checked" }], contradicted: {} } }));
    await ready(page, "documents", "/documents/sample-goals");
    await page.locator("#open-conflicts").click();
    await page.getByRole("button", { name: /Passages not checked: 1$/ }).click();
    await expect(page.locator("#conflicts-unchecked").getByRole("button", { name: /^Open the passage/ })).toBeVisible();
  } },
  { name: "what came of an edit left behind", solid: 0, open: async (page) => {
    // The refusal is held until the editor has closed: one that came sooner
    // would be said in the editor instead.
    let refuse;
    const left = new Promise((done) => { refuse = done; });
    await page.route("**/api/acts/ask", async (route) => {
      await left;
      await route.fulfill({ status: 403, json: { error: "a made-up refusal" } });
    });
    await beside(page, "Suggest an edit", ".passage-editor");
    await page.locator(".passage-editor textarea").first().fill("Another way to say it.");
    await page.getByRole("button", { name: "Submit the edit" }).click();
    await page.locator(".passage-editor textarea").first().press("Escape");
    await expect(page.locator(".passage-editor")).toHaveCount(0);
    refuse();
    await expect(page.locator("#side-edits .side-edit")).toBeVisible();
    await expect(page.locator(".passage-edit-mark")).toBeVisible();
  } },
  { name: "what waits on you", solid: 1, open: openList },
];

// solidIn is how many solid buttons each panel shows that shows any, by the
// words of each.
async function solidIn(page) {
  return page.evaluate(() => {
    const probe = document.body.appendChild(document.createElement("span"));
    probe.style.background = "var(--accent)";
    const accent = getComputedStyle(probe).backgroundColor;
    probe.remove();
    const panels = new Map();
    for (const button of document.querySelectorAll("button")) {
      if (button.checkVisibility() && getComputedStyle(button).backgroundColor === accent) {
        const panel = button.closest(".waiting-decide, .passage-editor, .popup, section, article") || document.body;
        panels.set(panel, [...(panels.get(panel) || []), button.textContent]);
      }
    }
    return [...panels.values()];
  });
}

for (const place of places) {
  test(`${place.name}: at most one button in a panel is solid`, async ({ page }) => {
    await place.open(page);
    await page.mouse.move(0, 0);
    const solid = await solidIn(page);
    for (const panel of solid) {
      expect(panel, "the solid buttons of one panel").toHaveLength(1);
      expect(panel[0]).toMatch(/^(Open the dashboard|Approve|Submit the edit|Send)$/);
    }
    expect(solid.length > 0, "a panel with an act to take shows its button solid: " + solid).toBe(place.solid > 0);
  });
}

test("a button given no style is quiet, and only one marked as the panel's act is solid", async ({ page }) => {
  await openLoaded(page, "quiet");
  const drawn = await page.evaluate(() => {
    const look = (tag, className) => {
      const made = document.querySelector("#work-items").appendChild(document.createElement(tag));
      made.className = className;
      made.textContent = "New";
      const { backgroundColor, color, borderTopColor, borderTopStyle } = getComputedStyle(made);
      made.remove();
      return { backgroundColor, color, borderTopColor, borderTopStyle };
    };
    const token = (name) => {
      const probe = document.body.appendChild(document.createElement("span"));
      probe.style.color = "var(" + name + ")";
      const colour = getComputedStyle(probe).color;
      probe.remove();
      return colour;
    };
    return { plain: look("button", ""), main: look("button", "main-button"), panel: token("--panel"), ink: token("--accent-ink"), edge: token("--rule-strong"), accent: token("--accent") };
  });
  expect(drawn.plain).toEqual({ backgroundColor: drawn.panel, color: drawn.ink, borderTopColor: drawn.edge, borderTopStyle: "solid" });
  expect(drawn.main.backgroundColor).toBe(drawn.accent);
});

// looksOf reads how each element the selector finds is drawn at rest, under the
// pointer, pressed, and with the keyboard on it. The browser is told the state
// (its developer tools' own way), so nothing is clicked.
const states = { rest: [], hover: ["hover"], pressed: ["hover", "active"], focus: ["focus", "focus-visible"] };

async function looksOf(page, marks) {
  const client = await page.context().newCDPSession(page);
  await client.send("DOM.enable");
  await client.send("CSS.enable");
  const { root } = await client.send("DOM.getDocument");
  const { nodeIds } = await client.send("DOM.querySelectorAll", { nodeId: root.nodeId, selector: marks });
  const read = {};
  for (const [state, forcedPseudoClasses] of Object.entries(states)) {
    for (const nodeId of nodeIds) {
      await client.send("CSS.forcePseudoState", { nodeId, forcedPseudoClasses });
    }
    read[state] = await page.locator(marks).evaluateAll((all) => {
      const rgb = (value) => value.match(/[\d.]+/g).map(Number);
      const luminance = (value) => {
        const [r, g, b] = rgb(value).map((v) => (v / 255 <= 0.03928 ? v / 255 / 12.92 : Math.pow((v / 255 + 0.055) / 1.055, 2.4)));
        return 0.2126 * r + 0.7152 * g + 0.0722 * b;
      };
      return all.map((element) => {
        const style = getComputedStyle(element);
        let behind = element;
        while (rgb(getComputedStyle(behind).backgroundColor)[3] === 0 && behind.parentElement) {
          behind = behind.parentElement;
        }
        const lights = [luminance(style.color), luminance(getComputedStyle(behind).backgroundColor)].sort((a, b) => b - a);
        return {
          named: (element.className || element.id || "plain") + ": " + element.textContent.trim().slice(0, 40),
          contrast: (lights[0] + 0.05) / (lights[1] + 0.05),
          outline: style.outlineStyle === "solid" ? parseFloat(style.outlineWidth) : 0,
          line: style.textDecorationLine, weight: style.fontWeight, edge: style.borderTopColor,
          look: [style.color, style.backgroundColor, style.borderTopColor, style.borderTopStyle, style.boxShadow, style.textDecorationLine, style.textDecorationColor, style.textDecorationThickness].join("; "),
        };
      });
    });
  }
  await client.detach();
  return read;
}

// holdLooks holds every look to the rule, for each element alike.
function holdLooks(read) {
  expect(read.rest.length, "buttons read").toBeGreaterThan(0);
  read.rest.forEach((rest, at) => {
    for (const state of Object.keys(states)) {
      expect(read[state][at].contrast, `${rest.named}, ${state}`).toBeGreaterThanOrEqual(4.5);
    }
    expect(read.hover[at].look, rest.named + ", under the pointer").not.toBe(rest.look);
    expect(read.pressed[at].look, rest.named + ", pressed").not.toBe(rest.look);
    expect(read.pressed[at].look, rest.named + ", pressed and only under the pointer").not.toBe(read.hover[at].look);
    expect(read.focus[at].outline, rest.named + ", with the keyboard on it").toBeGreaterThanOrEqual(2);
  });
}

for (const scheme of ["light", "dark"]) {
  for (const place of places) {
    test(`${place.name}: every button shows the pointer, a press and the keyboard, and can be read, in ${scheme} colours`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await place.open(page);
      await page.mouse.move(0, 0);
      // One button of each kind: the same classes, at rest, on the same colours.
      await page.evaluate(() => {
        const seen = new Set();
        for (const button of document.querySelectorAll("button")) {
          const style = getComputedStyle(button);
          const kind = [button.className, button.parentElement.className, button.getAttribute("aria-pressed"), style.color, style.backgroundColor].join("|");
          if (button.checkVisibility() && !button.disabled && !seen.has(kind)) {
            seen.add(kind);
            button.setAttribute("data-looked-at", "");
          }
        }
      });
      if (await page.locator("[data-looked-at]").count() === 0) {
        expect(await page.locator("button:visible").count(), "a page with no button at all").toBe(0);
        return;
      }
      holdLooks(await looksOf(page, "[data-looked-at]"));
    });
  }

  test(`the summary's chosen period can be read, and is told from the other without colour, in ${scheme} colours`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await openLoaded(page, "busy");
    const chosen = (name) => expect(page.getByRole("button", { name, exact: true })).toHaveAttribute("aria-pressed", "true");
    await chosen("Today");
    const read = await looksOf(page, ".summary-periods button");
    holdLooks(read);
    expect(read.rest.map(({ weight, line }) => [weight, line])).toEqual([["600", "underline"], ["400", "none"]]);
    await page.getByRole("button", { name: "Last 7 days", exact: true }).click();
    await chosen("Last 7 days");
    await page.mouse.move(0, 0);
    const other = await looksOf(page, ".summary-periods button");
    expect(other.rest.map(({ weight, line }) => [weight, line])).toEqual([["400", "none"], ["600", "underline"]]);
    // A document's view switch has the one look for a chosen button.
    await ready(page, "documents", "/documents/documents-pass");
    const views = await looksOf(page, ".document-view-switch button");
    expect(views.rest.map((each) => each.look)).toEqual(read.rest.map((each) => each.look));
  });

  test(`the outline of the box to suggest an edit in does not touch its label, in ${scheme} colours`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await beside(page, "Suggest an edit", ".passage-editor");
    const boxes = page.locator(".passage-editor textarea");
    await expect(boxes).toHaveCount(2);
    for (const box of await boxes.all()) {
      await box.focus();
      const room = await box.evaluate((area) => {
        const words = document.createRange();
        words.selectNodeContents(area.parentElement.firstChild);
        const style = getComputedStyle(area);
        const reach = parseFloat(style.outlineWidth) + parseFloat(style.outlineOffset);
        return { reach, clear: area.getBoundingClientRect().top - reach - words.getBoundingClientRect().bottom };
      });
      expect(room.reach, "the outline is drawn").toBe(5);
      expect(room.clear, "pixels between the outline and the label's words").toBeGreaterThanOrEqual(0);
    }
  });
}

for (const place of places) {
  test(`${place.name}: at 390 pixels wide, everything to tap is at least 24 pixels tall, with its words the size they were`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await place.open(page);
    // Every folded part is opened, so what is in it is measured too.
    await page.evaluate(() => document.querySelectorAll("details").forEach((each) => { each.open = true; }));
    const measured = () => page.evaluate(() => [...document.querySelectorAll("a[href], button, select, summary, input, textarea")].map((element) => {
      // A box to tick is tapped anywhere on the label it is in.
      const target = element.type === "checkbox" ? element.closest("label") || element : element;
      return {
        named: element.tagName + " " + (element.className || element.id) + ": " + (target.textContent || element.id).trim().slice(0, 40),
        shown: element.checkVisibility(), tall: target.getBoundingClientRect().height, size: getComputedStyle(element).fontSize,
      };
    }));
    const phone = await measured();
    const shown = phone.filter((each) => each.shown);
    expect(shown.length, "things to tap").toBeGreaterThan(0);
    expect(shown.filter((each) => each.tall < 23.99).map((each) => `${each.named} is ${each.tall}`)).toEqual([]);
    await page.setViewportSize({ width: 700, height: 844 });
    expect((await measured()).map((each) => each.size), "the size of the words").toEqual(phone.map((each) => each.size));
  });
}

test("in the impact panel a work item's name is text that opens it, and Approve is the one solid button of a question", async ({ page }) => {
  await beside(page, "What an edit would affect", "#impact", "documents-waiting");
  const question = page.locator("#impact-asks > .view-entry");
  await expect(question.getByRole("button", { name: "Approve" })).toBeVisible();
  const name = question.getByRole("button", { name: "Work item details are viewable from the dashboard (yoyodyne-ifd.432.1)", exact: true });
  await expectText(name);
  expect(await solidIn(page)).toEqual([["Approve"]]);
  for (const other of ["Decline", "Talk it through first"]) {
    expect(await question.getByRole("button", { name: other, exact: true }).evaluate((button) => getComputedStyle(button).borderTopStyle), other).toBe("solid");
  }
});

// expectText holds a work item's name to the look of an item's title: underlined
// text with no box, no larger than the text it stands in.
async function expectText(name) {
  await expect(name).toHaveClass(/item-open/);
  const drawn = await name.evaluate((button) => {
    const style = getComputedStyle(button);
    return { behind: style.backgroundColor, edge: style.borderTopWidth, line: style.textDecorationLine, size: parseFloat(style.fontSize), around: parseFloat(getComputedStyle(button.parentElement).fontSize) };
  });
  expect(drawn).toMatchObject({ behind: "rgba(0, 0, 0, 0)", edge: "0px", line: "underline" });
  expect(drawn.size).toBeLessThanOrEqual(drawn.around);
}

test("in the delivery panel every work item's name is text that opens it, and no button is solid", async ({ page }) => {
  await beside(page, "Its delivery", "#delivery");
  await expect(page.locator("#delivery")).toHaveAttribute("data-state", "ready");
  const names = page.locator("#delivery .waiting-item-open");
  await expect(names.first()).toBeVisible();
  for (const name of await names.all()) {
    await expectText(name);
  }
  await expect(page.locator("#delivery").getByRole("button", { name: /^Open it at revision/ }).first()).toBeVisible();
  expect(await solidIn(page)).toEqual([]);
});

// Holding an act's answer back shows what the page says while it is being sent.
// answers takes each act posted, for the test to answer.
async function holdActs(page) {
  const held = [];
  await page.route("**/api/acts/*", (route) => { held.push(route); });
  return held;
}

const off = (button) => expect(button).toHaveAttribute("aria-disabled", "true");
const on = (button) => expect(button).not.toHaveAttribute("aria-disabled");

// looksOff is whether a button is drawn as off, which no button that can be
// pressed is.
async function looksOff(button) {
  return button.evaluate((element) => {
    const style = getComputedStyle(element);
    return style.borderTopStyle === "dashed" && style.cursor === "not-allowed";
  });
}

for (const where of [
  { name: "the list of what waits on you", open: openList, in: (page) => page.locator("#waiting .view-entry", { hasText: "document-12.1" }), ask: "Ask about it first",
    said: (panel) => panel.locator(".decide-outcome") },
  { name: "the impact panel", open: (page) => beside(page, "What an edit would affect", "#impact", "documents-waiting"), in: (page) => page.locator("#impact-asks > .view-entry"), ask: "Talk it through first",
    said: (panel) => panel.locator(".decide-outcome") },
  { name: "the main page's decisions window", open: openDecisions, in: (page) => page.locator("#decide"), ask: "Ask first",
    said: (panel) => panel.locator("#decide-outcome") },
]) {
  test(`${where.name}: while an act is being sent its buttons are off and say so, a double click sends one, and a failure brings them back with its reason`, async ({ page }) => {
    const held = await holdActs(page);
    await where.open(page);
    const panel = where.in(page);
    const act = (name) => panel.getByRole("button", { name, exact: true });
    await act(where.ask).click();
    const box = panel.getByRole("textbox");
    await box.fill("Why a day ahead?");
    await act("Send the question").dblclick();
    const sending = act("Send the question (sending…)");
    await expect(sending).toBeFocused();
    for (const button of [sending, act("Approve"), act("Decline"), act(where.ask)]) {
      await off(button);
      expect(await looksOff(button)).toBe(true);
    }
    // Pressing any of them again, by keyboard too, does nothing.
    await sending.press("Enter");
    await act("Approve").dispatchEvent("click");
    await expect.poll(() => held.length).toBe(1);

    await held[0].fulfill({ status: 403, json: { error: "the shared token may not ask" } });
    await expect(where.said(panel)).toBeVisible();
    await expect(where.said(panel)).toContainText("the shared token may not ask");
    for (const name of ["Send the question", "Approve", "Decline", where.ask]) {
      await on(act(name));
      expect(await looksOff(act(name))).toBe(false);
    }
    await expect(act("Send the question")).toBeFocused();
    await expect(box).toHaveValue("Why a day ahead?");
    expect(held, "one request for the double click").toHaveLength(1);

    // An answer that is lost brings them back too, and so does a decision's.
    await act("Send the question").press("Enter");
    await expect.poll(() => held.length).toBe(2);
    await expect(where.said(panel)).not.toContainText("the shared token may not ask");
    await held[1].abort();
    await expect(where.said(panel)).toContainText("It is not known whether");
    await on(act("Send the question"));
    await expect(act("Send the question")).toBeFocused();
    await expect(box).toHaveValue("Why a day ahead?");

    await act("Approve").dblclick();
    await off(act("Approve (sending…)"));
    await off(act("Send the question"));
    await expect.poll(() => held.length).toBe(3);
    await held[2].fulfill({ status: 409, json: { error: "it changed since you read it" } });
    await expect(where.said(panel)).toContainText("it changed since you read it");
    await on(act("Approve"));
    await expect(act("Approve")).toBeFocused();
    await expect(box).toHaveValue("Why a day ahead?");

    // Once it is taken, the focus is still in the panel it was in.
    await act("Send the question").press("Enter");
    await expect.poll(() => held.length).toBe(4);
    await held[3].fulfill({ json: { person: "mason", done: "asked" } });
    await expect(page.getByText("Asked as mason: asked").filter({ visible: true }).first()).toBeVisible();
    await expect(act(where.ask)).toBeVisible();
    await expect(box).toHaveCount(0);
    expect(await page.evaluate(() => Boolean(document.activeElement.closest("#side, #decide")))).toBe(true);
    await act("Approve").press("Enter");
    await expect.poll(() => held.length).toBe(5);
    await held[4].fulfill({ json: { decided: true, person: "mason", done: "approved" } });
    await expect(page.getByText("Done as mason: approved").filter({ visible: true }).first()).toBeVisible();
    await expect.poll(() => page.evaluate(() => Boolean(document.activeElement.closest(".side-box, #decide")))).toBe(true);
    expect(await page.evaluate(() => document.activeElement.textContent), "never on another decision's Approve").not.toBe("Approve");
  });
}

test("an edit, an ask for news and a judgment say that they are being sent, once each, and keep the focus", async ({ page }) => {
  const held = await holdActs(page);
  await beside(page, "What became of its edits", "#outcome");
  const news = page.locator("#outcome").getByRole("button", { name: /^Ask the architect for news of this edit/ });
  await news.dblclick();
  await expect(news).toHaveText("Ask the architect for news of this edit (sending…)");
  await expect(news).toBeFocused();
  await expect.poll(() => held.length).toBe(1);
  await held[0].fulfill({ status: 403, json: { error: "not yours to ask" } });
  await expect(page.locator("#outcome")).toContainText("not yours to ask");
  await on(news);
  await expect(news).toBeFocused();
  expect(held).toHaveLength(1);

  await beside(page, "Suggest an edit", ".passage-editor");
  const editor = page.locator(".passage-editor");
  await editor.getByRole("textbox").first().fill("A neighbour can borrow a tool for a month.");
  const submit = editor.getByRole("button", { name: /^Submit the edit/ });
  await submit.dblclick();
  await expect(submit).toHaveText("Submit the edit (sending…)");
  await expect.poll(() => held.length).toBe(2);
  await held[1].fulfill({ status: 403, json: { error: "not yours to edit" } });
  await expect(editor).toContainText("not yours to edit");
  await on(submit);
  await expect(submit).toBeFocused();
  await expect(editor.getByRole("textbox").first()).toHaveValue("A neighbour can borrow a tool for a month.");
  expect(held).toHaveLength(2);

  await beside(page, "How it is checked", "#verification");
  const judging = page.getByRole("group", { name: "Judge reads clearly", exact: true });
  await judging.getByRole("button", { name: "It holds", exact: true }).click();
  await judging.getByRole("textbox").fill("The notice names the day.");
  const record = judging.getByRole("button", { name: /^Record the judgment/ });
  await record.dblclick();
  await expect(record).toHaveText("Record the judgment (sending…)");
  await expect(record).toBeFocused();
  await off(judging.getByRole("button", { name: "It does not hold", exact: true }));
  await expect.poll(() => held.length).toBe(3);
  await held[2].fulfill({ status: 403, json: { error: "not yours to judge" } });
  await expect(judging).toContainText("not yours to judge");
  await on(record);
  await on(judging.getByRole("button", { name: "It does not hold", exact: true }));
  await expect(record).toBeFocused();
  await expect(judging.getByRole("textbox")).toHaveValue("The notice names the day.");
  expect(held).toHaveLength(3);
});

test("the main page's decisions window: an act still being sent on one decision leaves the next one's buttons working, and is still shown on its own", async ({ page }) => {
  const held = await holdActs(page);
  await openLoaded(page, "documents-waiting");
  const decide = page.locator("#decide");
  const act = (name) => decide.getByRole("button", { name, exact: true });
  const said = decide.locator("#decide-outcome");
  const openOn = (id) => page.locator(`[data-decide$="${id}"]`).first().click();
  const close = async () => { await page.locator("#decide-close").click(); await expect(decide).toBeHidden(); };

  await openOn("document-12.1");
  await act("Approve").click();
  await off(act("Approve (sending…)"));
  await expect.poll(() => held.length).toBe(1);
  await close();

  // Another decision, opened before the answer, shows nothing being sent.
  await openOn("document-14.1");
  for (const name of ["Approve", "Decline", "Ask first", "Next"]) {
    await on(act(name));
    expect(await looksOff(act(name)), name).toBe(false);
  }
  await expect(said).toBeHidden();
  await act("Ask first").click();
  await decide.getByRole("textbox").fill("Which section changed?");
  await close();

  // The first one still does.
  await openOn("document-12.1");
  await off(act("Approve (sending…)"));
  await off(act("Decline"));
  await expect(said).toHaveText("Sending…");
  await close();

  // Its answer changes nothing in the window open on the other, and is said
  // when the first is opened again.
  await openOn("document-14.1");
  await expect(decide.getByRole("textbox"), "what was begun on it is still there").toHaveValue("Which section changed?");
  await held[0].fulfill({ status: 409, json: { error: "the document was revised since" } });
  await expect.poll(() => page.evaluate(() => performance.getEntriesByType("resource").filter((each) => each.name.includes("/api/acts/")).length)).toBe(1);
  await expect(decide.getByRole("textbox")).toHaveValue("Which section changed?");
  await expect(said).toBeHidden();
  await on(act("Send the question"));
  await close();
  await openOn("document-12.1");
  await expect(said).toHaveText("Refused: the document was revised since");
  await on(act("Approve"));
  expect(held, "one act was sent").toHaveLength(1);
});
