// The page for one document read as the product's specification
// (docs/designs/document-tree-as-the-specification.md, sections 7 and 8), at
// the two window sizes the design names, 1366 by 850 and 390 by 844, on the
// documents sample: internal/dashboard/testdata/fixtures/documents-tree.json
// and the documents under fixtures/documents. Each test but the last runs once
// per size, in the desktop project, which sets the size itself; the phone
// project would only repeat them. The last test, which holds the page's
// passages to the reading's for every fixture document, runs once, in the
// desktop project at its own window size, because the passages do not depend
// on the size.
//
// What an edit would affect, under the editor and in the impact panel, is read
// from the sample's documents and its waiting-overlaps.json.
//
// It holds the page to every criterion of section 7 for the areas the first
// two pieces build, the panels beside a selected passage
// among them, and to section 8's rule that nothing made from real records
// carries the heading "Example, not from your records", which no area now
// does. The list of what waits on the owner is
// drawn from real records, on the documents-waiting and documents-unreadable
// samples, and is held to never carrying that heading; so are the thread
// beside a passage and the editor in place (piece 3), what became of a passage's edits, its delivery, whether it has been checked, and the graph, Changes and
// Conflicts, read from the sample's documents; the thread and the editor's reading of her
// conversation and whose posts to the ask act each test answers itself.
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample } = require("../samples");
const { lostAnswers } = require("../lost-answers");

const sizes = [
  { name: "wide", width: 1366, height: 850, body: 18 },
  { name: "narrow", width: 390, height: 844, body: 16 },
];

const exampleHeading = "Example, not from your records";

// The four panels beside a selected passage, by the action that opens each
// and the area it draws.
const panels = [
  { action: "What an edit would affect", area: "impact", heading: "What an edit to this passage would affect" },
  { action: "What became of its edits", area: "outcome", heading: "What became of the edits to this passage" },
  { action: "Its delivery", area: "delivery", heading: "The delivery of this passage" },
  { action: "How it is checked", area: "verification", heading: "How this passage is checked" },
];

// openDocument opens one document's page, on the documents sample unless
// another is named, and waits for its formatted text. It answers the sample,
// with its address and token.
async function openDocument(page, id, name) {
  const sample = await openSample(page, name || "documents", "/documents/" + id);
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  await expect(page.locator("#page")).toHaveAttribute("data-formatted", "available");
  return sample;
}

// openLines opens the one line about the document to the rest, where it is
// folded.
async function openLines(page) {
  const line = page.locator("#about-switch");
  if (await line.getAttribute("aria-expanded") === "false") {
    await line.click();
  }
  await expect(page.locator("#about-lines")).toBeVisible();
}

// tallOf is how tall an element is drawn, in pixels.
function tallOf(locator) {
  return locator.evaluate((element) => element.getBoundingClientRect().height);
}

// heardIn is a line of the tree as a screen reader is given it: its name and
// the whole sentence, without the short counts.
function heardIn(line) {
  return line.evaluate((element) => {
    const copy = element.cloneNode(true);
    copy.querySelectorAll("[aria-hidden=true]").forEach((hidden) => hidden.remove());
    return copy.textContent.replace(/\s+/g, " ").trim();
  });
}

// inDecember2026 sets the page's clock to a moment in the year of the sample's
// records, before the page opens. The page adds the year to a time in another
// year than its own clock's, so a test that expects such a time in words
// would otherwise pass or fail by the day it runs on.
async function inDecember2026(page) {
  await page.clock.setFixedTime(new Date("2026-12-28T18:00:00Z"));
}

// contrast is the contrast ratio of an element's text against the first
// background behind it that is not transparent.
async function contrast(locator) {
  return locator.evaluate((element) => {
    function rgb(value) {
      const parts = value.match(/[\d.]+/g).map(Number);
      return { r: parts[0], g: parts[1], b: parts[2], a: parts.length > 3 ? parts[3] : 1 };
    }
    function luminance(c) {
      const channel = (v) => {
        const s = v / 255;
        return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
      };
      return 0.2126 * channel(c.r) + 0.7152 * channel(c.g) + 0.0722 * channel(c.b);
    }
    let behind = element;
    let background = rgb(getComputedStyle(behind).backgroundColor);
    while (background.a === 0 && behind.parentElement) {
      behind = behind.parentElement;
      background = rgb(getComputedStyle(behind).backgroundColor);
    }
    const a = luminance(rgb(getComputedStyle(element).color));
    const b = luminance(background);
    return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
  });
}

// routeThread answers the page's readings of the thread beside a passage
// with the thread given, read afresh on each request, so a test can say what
// her conversation holds without a conversation behind the dashboard.
async function routeThread(page, thread) {
  await page.route("**/api/passage-thread?*", async (route) => {
    const asked = new URL(route.request().url());
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({
      document: asked.searchParams.get("document"), passage: asked.searchParams.get("passage"),
      messages: thread.messages, waiting: thread.waiting, answer_on_its_way: thread.answer_on_its_way,
    }) });
  });
}

// readAgain moves the page's clock on until the page has, by itself, asked
// for path again, been answered, and gone on to its next round of readings.
// The page starts a round only once it has dealt with a document reading of
// the round before, so what that reading changed is on the page by then,
// however slow the machine is. The page's clock must have been installed
// before it loaded.
async function readAgain(page, path) {
  const asked = new Set();
  let answered = false;
  let wentOn = false;
  const onRequest = (request) => {
    const at = new URL(request.url()).pathname;
    if (answered && at === "/api/standing") {
      wentOn = true;
    }
    if (at === path) {
      asked.add(request);
    }
  };
  const onFinished = (request) => { answered = answered || asked.has(request); };
  page.on("request", onRequest);
  page.on("requestfinished", onFinished);
  await expect.poll(async () => {
    await page.clock.runFor(1000);
    return wentOn;
  }, { message: "the page reads " + path + " again by itself", intervals: [20], timeout: 20000 }).toBe(true);
  page.off("request", onRequest);
  page.off("requestfinished", onFinished);
}

// box is where an element stands in the window.
async function box(locator) {
  return locator.evaluate((element) => {
    const at = element.getBoundingClientRect();
    return { top: at.top, bottom: at.bottom, left: at.left, right: at.right };
  });
}

function overlap(a, b) {
  return a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
}

// buttonMeetings scrolls a sidebar from top to bottom, and the window at each
// end of it, and says every place where words a person can see lie under the
// sidebar's button, or where the button is out of the window or covered. Words
// are measured where they are drawn, less what a box that scrolls cuts off.
// scrolled is how far the sidebar scrolls by itself.
async function buttonMeetings(page, buttonID, scrollerID) {
  return page.evaluate(([buttonID, scrollerID]) => {
    const button = document.getElementById(buttonID);
    const scroller = document.getElementById(scrollerID);
    const found = new Set();
    let words = 0;
    const cut = (rect, element) => {
      const left = { top: rect.top, bottom: rect.bottom, left: rect.left, right: rect.right };
      for (let at = element; at && at !== document.body; at = at.parentElement) {
        if (getComputedStyle(at).overflowY !== "visible") {
          const by = at.getBoundingClientRect();
          left.top = Math.max(left.top, by.top);
          left.bottom = Math.min(left.bottom, by.bottom);
          left.left = Math.max(left.left, by.left);
          left.right = Math.min(left.right, by.right);
        }
      }
      return left;
    };
    const look = () => {
      const at = button.getBoundingClientRect();
      const where = " with the sidebar at " + Math.round(scroller.scrollTop) + " and the window at " + Math.round(window.scrollY);
      const walker = document.createTreeWalker(document.getElementById(scrollerID === "side" ? "reader" : "page"), NodeFilter.SHOW_TEXT);
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        const holder = node.parentElement;
        if (!node.textContent.trim() || button.contains(holder) || holder.closest(".side-heard, .side-switch") || !holder.checkVisibility()) {
          continue;
        }
        const range = document.createRange();
        range.selectNodeContents(node);
        for (const drawn of range.getClientRects()) {
          words += 1;
          const shown = cut(drawn, holder);
          if (shown.left < at.right && at.left < shown.right && shown.top < at.bottom && at.top < shown.bottom) {
            found.add("“" + node.textContent.trim().slice(0, 40) + "”" + where);
          }
        }
      }
      if (scrollerID === "side") {
        if (at.top < 0 || at.bottom > window.innerHeight || at.right > window.innerWidth) {
          found.add("the button is out of the window" + where);
        } else if (!button.contains(document.elementFromPoint((at.left + at.right) / 2, (at.top + at.bottom) / 2))) {
          found.add("the button is covered" + where);
        }
      }
    };
    const back = window.scrollY;
    for (const to of [0, back, document.documentElement.scrollHeight]) {
      window.scrollTo(0, to);
      for (let top = 0; ; top += 60) {
        scroller.scrollTop = top;
        look();
        if (scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 1) {
          break;
        }
      }
    }
    return { found: Array.from(found), words, scrolled: scroller.scrollHeight - scroller.clientHeight };
  }, [buttonID, scrollerID]);
}

// graphMeetings is every pair of the graph's drawing in which a label's box, or
// the box of its words, meets a node's or another label's.
async function graphMeetings(page) {
  return page.locator("#graph-drawing").evaluate((drawing) => {
    const boxes = Array.from(drawing.children).map((element) => {
      const words = document.createRange();
      words.selectNodeContents(element);
      const drawn = [element.getBoundingClientRect()].concat(Array.from(words.getClientRects()));
      return { label: element.classList.contains("graph-label"), words: element.textContent, drawn };
    });
    if (!boxes.some((box) => box.label)) {
      return ["the graph drew no label"];
    }
    const meets = (a, b) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
    const found = [];
    boxes.forEach((one, at) => boxes.slice(at + 1).forEach((other) => {
      if ((one.label || other.label) && one.drawn.some((a) => other.drawn.some((b) => meets(a, b)))) {
        found.push(one.words + " meets " + other.words);
      }
    }));
    return found;
  });
}

// changedReading is a route answering one document's reading as the sample
// does until change is set, and then with change applied to the reading.
async function changedReading(page, id, holder) {
  await page.route(new RegExp("/api/documents/" + id + "$"), async (route) => {
    const response = await route.fetch();
    const reading = await response.json();
    await route.fulfill({ response, json: holder.change ? holder.change(reading) : reading });
  });
}

// settledOverview answers the overview as a document with nothing unsettled of
// its own: without the contradiction the sample records between it and Sample
// goals, and without that one in the counts.
async function settledOverview(page) {
  await changedReading(page, "overview", { change: (reading) => ({ ...reading, conflicts: [] }) });
  await page.route("**/api/documents", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    body.unmarked = [];
    Object.assign(body.tree.find((line) => line.id === "overview"), { unsettled: 0, unsettled_below: 5 });
    await route.fulfill({ response, json: body });
  });
}

// withThreads is a change to a document's reading that names these passages,
// by address, as having a thread, each with when her latest reply in it was
// recorded, or "" where she has not replied: a question, and her reply if any.
function withThreads(threads) {
  return (reading) => ({ ...reading, threads: Object.entries(threads).map(([address, at]) => (at ? { address, messages: 2, replied_at: at } : { address, messages: 1 })) });
}

// step puts one of the owner's messages at a step, from a moment.
function step(message, name, at, reason) {
  return Object.assign(message, { step: name, step_at: at, step_reason: reason });
}

// keptMessages answers the page as a dashboard that keeps each message sent to
// it does: an ask is taken and is then in the passage's thread, on its way,
// and in the document's reading, whatever is reloaded. It answers what the
// dashboard holds, for a test to change, with each ask posted.
async function keptMessages(page) {
  const held = { messages: [], waiting: false, answer_on_its_way: false, replied: "", posted: [] };
  await routeThread(page, held);
  await changedReading(page, "documents-pass", { change: (reading) => ({ ...reading, threads: held.messages.length === 0 ? [] :
    [{ address: caret, messages: held.messages.length, answer_on_its_way: held.answer_on_its_way, ...(held.replied ? { replied_at: held.replied } : {}) }] }) });
  await page.route("**/api/acts/ask", async (route) => {
    const body = JSON.parse(route.request().postData());
    held.posted.push(body);
    const { edit, change, meaning } = body.passage;
    held.messages.push(step({ from: "you", revision: "16", at: "2026-12-28T18:00:00Z", id: "page-" + held.posted.length,
      ...(edit ? { kind: "edit", text: edit, change, meaning } : { kind: "question", text: body.question, highlight: body.passage.highlight }) }, "on-its-way", "2026-12-28T18:00:00Z"));
    held.answer_on_its_way = true;
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ person: "mason", done: "sent" }) });
  });
  return held;
}

// caret is one passage of documents-pass, by its address.
const caret = "17-the-tree-page/1";
const passageAt = (page, address) => page.locator(`#document-formatted .passage[data-address="${address}"]`);

// widthOf is how wide an element is drawn.
const widthOf = (page, id) => page.locator(id).evaluate((element) => element.getBoundingClientRect().width);

// dragEdge drags a sidebar's edge sideways by a number of pixels.
async function dragEdge(page, id, by) {
  const at = await page.locator(id).boundingBox();
  const y = Math.max(at.y, 0) + 40;
  await page.mouse.move(at.x + at.width / 2, y);
  await page.mouse.down();
  await page.mouse.move(at.x + at.width / 2 + by, y, { steps: 6 });
  await page.mouse.up();
}

// besideText opens a document with a passage chosen, so that both sidebars are
// beside its text, and is the edges that set their widths.
async function besideText(page) {
  await changedReading(page, "documents-pass", { change: withThreads({ [caret]: "" }) });
  await routeThread(page, { messages: [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Why a caret?" }], waiting: false });
  await openDocument(page, "documents-pass");
  await passageAt(page, caret).click();
  await expect(passageAt(page, caret)).toHaveAttribute("data-selected", "true");
  return { tree: page.locator("#tree-width"), side: page.locator("#side-width") };
}

// widths is how wide each sidebar is, and the text between them.
async function widths(page) {
  return { tree: await widthOf(page, "#tree-box"), side: await widthOf(page, "#side"), text: await page.locator("#document").evaluate((element) => {
    const style = getComputedStyle(element);
    return element.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
  }) };
}

// reloaded reloads the page and waits for its document.
async function reloaded(page) {
  await page.reload();
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
}

// actionNames are the eight things the menu for a passage offers, in order.
const actionNames = ["Ask about this", "Suggest an edit", "What it connects to",
  "What an edit would affect", "What became of its edits", "Its delivery", "How it is checked", "Copy link"];

// pick selects a passage by keyboard, which opens nothing beside it.
async function pick(passage) {
  await passage.focus();
  await passage.press("Enter");
  await expect(passage).toHaveAttribute("data-selected", "true");
}

// choose opens the menu from the selected passage's small button and takes
// one action from it.
async function choose(page, action) {
  await page.locator(".passage-actions button").click();
  await page.locator("#passage-menu").getByRole("menuitem", { name: action, exact: true }).click();
}

// hideSide hides the conversation's sidebar by Escape, which puts the
// keyboard back where the sidebar was opened from.
async function hideSide(page) {
  await page.locator("#side-switch").press("Escape");
  await expect(page.locator("#side")).toBeHidden();
}

// neighbours is the passages directly above and below one passage, in
// reading order.
async function neighbours(page, passage) {
  const address = await passage.getAttribute("data-address");
  const all = await page.locator("#document-formatted .passage").evaluateAll((found) => found.map((p) => p.getAttribute("data-address")));
  const at = all.indexOf(address);
  expect(at, "the passage is one of the page's").toBeGreaterThan(0);
  expect(at, "a passage follows it").toBeLessThan(all.length - 1);
  return [all[at - 1], all[at + 1]].map((each) => page.locator(`#document-formatted .passage[data-address="${each}"]`));
}

// stayOnThePage fails where a passage around the one being edited has left
// the page: taken out of it, or hidden.
async function stayOnThePage(around) {
  for (const passage of around) {
    await expect(passage).toHaveCount(1);
    await expect(passage).toBeVisible();
  }
}

// highlightWords highlights words of the formatted text as a keyboard or a
// script would, from the first word given to the end of the last, and waits
// for the button the page puts by the highlight.
async function highlightWords(page, from, to) {
  await page.evaluate(([from, to]) => {
    const view = document.getElementById("document-formatted");
    const walker = document.createTreeWalker(view, NodeFilter.SHOW_TEXT);
    let start = null;
    let end = null;
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      if (!start && node.textContent.indexOf(from) >= 0) {
        start = { node, offset: node.textContent.indexOf(from) };
      }
      if (start && node.textContent.indexOf(to) >= 0) {
        end = { node, offset: node.textContent.indexOf(to) + to.length };
        break;
      }
    }
    window.getSelection().setBaseAndExtent(start.node, start.offset, end.node, end.offset);
  }, [from, to]);
  await expect(page.locator(".highlight-actions")).toHaveCount(1);
}

// dragHighlight highlights words with the mouse, pressed on the first
// letter of the first words given and let go after the last letter of the
// last, and answers the words the browser highlighted.
async function dragHighlight(page, from, to) {
  const points = await page.evaluate(([from, to]) => {
    const view = document.getElementById("document-formatted");
    const walker = document.createTreeWalker(view, NodeFilter.SHOW_TEXT);
    const at = (node, offset) => {
      const range = document.createRange();
      range.setStart(node, offset);
      range.setEnd(node, offset + 1);
      const box = range.getBoundingClientRect();
      return { x: box.left + 1, y: box.top + box.height / 2, right: box.right - 1 };
    };
    let start = null;
    let end = null;
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      if (!start && node.textContent.indexOf(from) >= 0) {
        node.parentElement.scrollIntoView({ block: "start" });
        start = at(node, node.textContent.indexOf(from));
      }
      if (start && node.textContent.indexOf(to) >= 0) {
        end = at(node, node.textContent.indexOf(to) + to.length - 1);
        break;
      }
    }
    return { start, end };
  }, [from, to]);
  await page.mouse.move(points.start.x, points.start.y);
  await page.mouse.down();
  await page.mouse.move(points.end.right, points.end.y, { steps: 8 });
  await page.mouse.up();
  await expect(page.locator(".highlight-actions")).toHaveCount(1);
  return page.evaluate(() => window.getSelection().toString().trim());
}

// rightClickPrevented right-clicks an element, or the first letter of the
// words given in the formatted text, and answers whether the page kept the
// browser's own menu from opening.
async function rightClickPrevented(page, target) {
  await page.evaluate(() => {
    window.contextMenuPrevented = null;
    window.addEventListener("contextmenu", (event) => { window.contextMenuPrevented = event.defaultPrevented; }, { once: true });
  });
  if (typeof target !== "string") {
    await target.click({ button: "right" });
  } else {
    const point = await page.evaluate((words) => {
      const walker = document.createTreeWalker(document.getElementById("document-formatted"), NodeFilter.SHOW_TEXT);
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        const at = node.textContent.indexOf(words);
        if (at >= 0) {
          node.parentElement.scrollIntoView({ block: "center" });
          const range = document.createRange();
          range.setStart(node, at);
          range.setEnd(node, at + 1);
          const box = range.getBoundingClientRect();
          return { x: box.left + box.width / 2, y: box.top + box.height / 2 };
        }
      }
      return null;
    }, target);
    await page.mouse.click(point.x, point.y, { button: "right" });
  }
  return page.evaluate(() => window.contextMenuPrevented);
}

// These are the longest tests the dashboard has: one walks through a dozen
// panels, another reloads the page at every step. Alone they take up to 20
// seconds, and several times that on a busy computer, so each has 90 seconds in
// all rather than Playwright's 30. An expectation keeps its own shorter limit.
test.describe.configure({ timeout: 90000 });

for (const size of sizes) {
  test.describe(`the document page at ${size.width} by ${size.height}`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });
    test.beforeEach(({}, testInfo) => {
      test.skip(testInfo.project.name !== "desktop", "each size is set here, so the desktop project runs both");
    });

    test("the text reads at its size, measure and contrast, with headings in three sizes", async ({ page }) => {
      await openDocument(page, "documents-pass");
      const formatted = page.locator("#document-formatted");
      const body = formatted.locator("p.passage").first();
      const style = await body.evaluate((element) => {
        const computed = getComputedStyle(element);
        return { size: parseFloat(computed.fontSize), line: parseFloat(computed.lineHeight) };
      });
      expect(style.size, "body text size").toBeGreaterThanOrEqual(size.body);
      expect(style.line / style.size, "line height").toBeGreaterThanOrEqual(1.5);
      expect(style.line / style.size, "line height").toBeLessThanOrEqual(1.7);

      if (size.width >= 1280) {
        // The measure, in characters of the text's own font.
        const characters = await formatted.evaluate((element) => {
          const probe = document.createElement("span");
          probe.textContent = "0".repeat(100);
          // The test's own probe, kept on one line; the page sets no style.
          probe.style.whiteSpace = "nowrap";
          probe.style.position = "absolute";
          element.appendChild(probe);
          const one = probe.getBoundingClientRect().width / 100;
          probe.remove();
          return element.getBoundingClientRect().width / one;
        });
        expect(characters, "text column in characters").toBeGreaterThanOrEqual(60);
        expect(characters, "text column in characters").toBeLessThanOrEqual(75);
      }

      expect(await contrast(body), "body text contrast").toBeGreaterThanOrEqual(7);
      expect(await contrast(page.locator("#document-check")), "secondary text contrast").toBeGreaterThanOrEqual(4.5);
      expect(await contrast(page.locator(".tree-counts").first()), "secondary text contrast").toBeGreaterThanOrEqual(4.5);

      const headings = await page.locator("#document-heading, #document-formatted :is(h2, h3)").evaluateAll((all) => all.map((h) => parseFloat(getComputedStyle(h).fontSize)));
      expect(new Set(headings).size, "visibly different heading sizes").toBeGreaterThanOrEqual(3);
      expect(Math.max(...headings) / style.size, "largest heading against the body").toBeGreaterThanOrEqual(1.6);
    });

    test("an agreed passage has a rule in its margin and the word Agreed, and the rest do not", async ({ page }) => {
      await openDocument(page, "sample-goals");
      const agreed = page.locator(".passage-agreed");
      await expect(agreed).toHaveCount(2);
      await expect(agreed.first()).toContainText("Agreed");
      await expect(agreed.first()).toContainText("A neighbour can borrow a tool");
      const rule = await agreed.first().evaluate((element) => {
        const computed = getComputedStyle(element);
        return { width: parseFloat(computed.borderLeftWidth), style: computed.borderLeftStyle };
      });
      expect(rule.width).toBeGreaterThanOrEqual(3);
      expect(rule.style).toBe("solid");
      // A passage outside the Goals section is description, not agreed, even
      // under a heading that says goals.
      await expect(page.locator(".passage", { hasText: "The goals came from three conversations" })).not.toHaveClass(/passage-agreed/);
      await expect(page.locator(".passage", { hasText: "Every goal above is read in plain words" })).not.toHaveClass(/passage-agreed/);
    });

    test("only the selected passage shows its one small button, no passage is named by its address, and Tab and Enter select", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await expect(page.locator(".passage-actions")).toHaveCount(0);
      // No address on screen: a heading and a number after a slash.
      expect(await page.locator("#reader").innerText()).not.toMatch(/[a-z0-9-]+\/\d+\b/);

      // Tab reaches every passage in reading order.
      const order = await page.locator(".passage").evaluateAll((all) => all.map((p) => p.getAttribute("data-address")));
      expect(order.length).toBeGreaterThan(5);
      await page.locator(".passage").first().focus();
      await page.keyboard.press("Tab");
      await expect(page.locator(".passage").nth(1)).toBeFocused();
      await page.keyboard.press("Enter");
      await expect(page.locator(".passage-actions")).toHaveCount(1);
      await expect(page.locator(".passage").nth(1)).toHaveAttribute("data-selected", "true");
      await expect(page.locator(".passage-actions button")).toHaveText(["Actions"]);
      await expect(page.locator("#passage-menu")).toBeHidden();

      // Selecting another moves the one button there.
      await page.locator(".passage", { hasText: "built first" }).click();
      await expect(page.locator(".passage-actions")).toHaveCount(1);
      await expect(page.locator("li.passage", { hasText: "built first" }).locator(".passage-actions")).toHaveCount(1);
      expect(await page.locator("#reader").innerText()).not.toMatch(/[a-z0-9-]+\/\d+\b/);
    });

    test("the tree folds, counts what is unsettled, and says its problems with who fixes each", async ({ page }) => {
      await openDocument(page, "documents-pass");
      if (size.width < 900) {
        await page.getByRole("button", { name: "Show the document tree" }).click();
      }
      const tree = page.locator("#tree");
      await expect(tree.getByRole("link", { name: "One pass over the whole document set" })).toHaveAttribute("aria-current", "page");
      // Dashboard: needs review, one problem of its own, and below it the pass
      // that needs an update, the detail that needs review, and the guide's
      // problem.
      const dashboard = tree.locator(".tree-entry-head", { has: page.getByRole("link", { name: "Dashboard", exact: true }) });
      await expect(dashboard.locator(".tree-counts > span").first()).toHaveText("2 under it, 5 unsettled in all");
      expect(await heardIn(dashboard)).toContain("2 documents directly under it; 5 unsettled here and below");
      await expect(tree).toContainText("Tree problem: It does not link to its child Working on yoyo itself. Who fixes it: This document's owner adds the link.");
      await expect(tree).toContainText("Tree problem: It records no parent, so it is not placed in the document tree. Who fixes it: The Lead Product Manager places it under a parent, or retires it.");
      await expect(tree).toContainText("Not placed in the document tree yet");
      // The branch leading here is open; one off it is closed until asked.
      const brief = tree.locator(".tree-entry-head", { has: page.getByRole("link", { name: "Product brief", exact: true }) });
      const caret = brief.locator("button.tree-caret");
      await expect(caret).toHaveAttribute("aria-expanded", "false");
      await expect(tree.getByRole("link", { name: "Sample goals" })).toBeHidden();
      await caret.click();
      await expect(caret).toHaveAttribute("aria-expanded", "true");
      await expect(tree.getByRole("link", { name: "Sample goals" })).toBeVisible();

      // The document's own problems are said above its text too.
      await openDocument(page, "dashboard");
      await expect(page.locator("#document-problems")).toContainText("It does not link to its child Working on yoyo itself. Who fixes it: This document's owner adds the link.");
      await expect(page.locator("#document-unsettled")).toHaveText("Unsettled in this document: 2. It needs a review; 1 problem with where it sits in the tree.");
    });

    test("the title stands once above the text, one folded line follows it, and the text starts high in the window", async ({ page }) => {
      const long = "One pass over the whole document set: guides under the check, short headers, a built field and one design per subject";
      const holder = { change: null };
      await changedReading(page, "documents-pass", holder);
      for (const title of ["One pass over the whole document set", long]) {
        holder.change = (reading) => ({ ...reading, title });
        if (size.width >= 900) {
          await page.setViewportSize({ width: 1440, height: 900 });
        }
        await openDocument(page, "documents-pass");
        await expect(page).toHaveTitle(title + " — yoyo dashboard");
        const shown = await page.evaluate(() => document.getElementById("page").parentElement.innerText.split("\n"));
        const tree = page.locator("#tree-box");
        const inTree = await tree.isVisible() ? (await tree.innerText()).split("\n") : [];
        const named = (lines) => lines.filter((line) => line.startsWith("One pass over the whole document set")).length;
        expect(named(shown) - named(inTree), "times the title is shown outside the tree").toBe(1);
        const top = await page.locator("#document-formatted > :not([hidden])").first().evaluate((element) => element.getBoundingClientRect().top + window.scrollY);
        if (size.width >= 900) {
          expect(top, "where the text begins").toBeLessThanOrEqual(320);
        }
        await expect(page.locator("#about-lines")).toBeHidden();
      }
      // A link to the heading left out of the text goes to the title.
      await page.evaluate(() => { window.location.hash = "#one-pass-over-the-whole-document-set"; });
      await expect(page.locator("#document-title")).toBeInViewport();
      // A first heading that is not the title is left out too.
      holder.change = (reading) => ({ ...reading, title: "Another name" });
      await page.reload();
      await expect(page.locator("#document-title")).toContainText("Another name");
      await expect(page.locator("#document-formatted h1")).toBeHidden();
      if (size.width >= 900) {
        // The text's measure holds on the narrowest wide screen the design names.
        await page.setViewportSize({ width: 1280, height: 850 });
        const characters = await page.locator("#document-formatted").evaluate((element) => {
          const probe = document.createElement("span");
          probe.textContent = "0".repeat(100);
          probe.style.whiteSpace = "nowrap";
          probe.style.position = "absolute";
          element.appendChild(probe);
          const one = probe.getBoundingClientRect().width / 100;
          probe.remove();
          return element.getBoundingClientRect().width / one;
        });
        expect(characters).toBeGreaterThanOrEqual(60);
      }
    });

    test("the folded line says what is unsettled, the check and the threads, opens by keyboard, and is remembered", async ({ page }) => {
      const holder = { change: withThreads({ "17-the-tree-page/1": "" }) };
      await changedReading(page, "documents-pass", holder);
      await openDocument(page, "documents-pass");
      const line = page.locator("#about-switch");
      await expect(line).toHaveText("Unsettled in this document: 1. Checked against the code: Behind the code Threads: 1 passage.");
      await expect(line.locator(".state-word")).toHaveClass("state-word tone-wrong");
      await expect(line).toHaveAttribute("aria-expanded", "false");
      expect(await tallOf(line)).toBeGreaterThanOrEqual(24);
      await line.focus();
      await page.keyboard.press("Enter");
      await expect(line).toHaveAttribute("aria-expanded", "true");
      await expect(line).toBeFocused();
      for (const each of ["parent", "stage", "check", "passages", "unsettled", "threaded"]) {
        await expect(page.locator("#document-" + each)).toBeVisible();
      }
      await expect(page.locator("#document-threaded-list a")).toHaveCount(1);
      await settledOverview(page);
      await openDocument(page, "overview");
      await expect(page.locator("#about-lines")).toBeVisible();
      await expect(line).toHaveText("Unsettled in this document: nothing. Checked against the code: covers no code Threads: none.");
      await expect(page.locator("#document-unsettled")).toHaveText("Unsettled in this document: nothing.");
      await expect(page.locator("#document-unsettled-list li")).toHaveCount(0);
      await line.click();
      await openDocument(page, "dashboard");
      await expect(page.locator("#about-lines")).toBeHidden();

      await expect(line).toHaveText("Unsettled in this document: 2. Checked against the code: needs review Threads: none.");

      // A document the reading says was never checked says so beside its state,
      // whatever the state is and whether or not it has a time it came due.
      const set = {};
      await page.route("**/api/documents", async (route) => {
        const response = await route.fetch();
        const body = await response.json();
        Object.assign(body.documents.find((listed) => listed.id === "dashboard"), set);
        await route.fulfill({ response, json: body });
      });
      for (const [state, due, never] of [["needs review", undefined, true], ["needs update", "2026-12-06T14:00:00Z", true], ["needs review", undefined, false]]) {
        Object.assign(set, { state, code_state: state, due_since: due, never_checked: never });
        await openDocument(page, "dashboard");
        await expect(line).toHaveText("Unsettled in this document: 2. Checked against the code: " + (state === "needs update" ? "Behind the code" : state) + (never ? " (never checked)" : "") + " Threads: none.");
      }

      // Where the documents reading fails, the line claims nothing it does not know.
      await page.route("**/api/documents", (route) => route.fulfill({ status: 500, contentType: "application/json", body: JSON.stringify({ error: "a made-up failure" }) }));
      await openDocument(page, "overview");
      await expect(line).toHaveText("Unsettled in this document: not known. Checked against the code: not known Threads: none.");
      await openDocument(page, "dashboard");
      await expect(line).toContainText("Unsettled in this document: not known.");
      await expect(page.locator("#document-unsettled-list li")).toHaveCount(1);
    });

    test("a document that covers no code still says so while how much of it is built is in question", async ({ page }) => {
      const why = "How much of it is built has to be read from the code, because nobody has read the code for it yet.";
      await settledOverview(page);
      await page.route("**/api/documents", async (route) => {
        const response = await route.fetch();
        const body = await response.json();
        body.unmarked = [];
        body.documents = body.documents.filter((listed) => listed.id !== "overview").concat({ id: "overview", title: "Overview", state: "needs review", finding: why, mark_question: why });
        Object.assign(body.tree.find((line) => line.id === "overview"), { unsettled: 1 });
        await route.fulfill({ response, json: body });
      });
      await openDocument(page, "overview");
      await openLines(page);
      await expect(page.locator("#about-switch")).toHaveText("Unsettled in this document: 1. Checked against the code: covers no code Threads: none.");
      await expect(page.locator("#document-check")).toHaveText("Checked against the code: it covers no code, so it is not checked against the code.");
      await expect(page.locator("#document-unsettled-list li")).toHaveText([why]);
    });

    test("a document's page says when how much of it is built may be out of date, and why", async ({ page }) => {
      const why = "how much of each document is built is shown as it was last said, because the work recorded as building it could not be read: the tracker is locked";
      const line = page.locator("#document-built-unread");
      await openDocument(page, "dashboard");
      await openLines(page);
      await expect(page.locator("#document-built")).toBeVisible();
      await expect(line).toBeHidden();
      await page.route("**/api/documents", async (route) => {
        const response = await route.fetch();
        await route.fulfill({ response, json: { ...(await response.json()), marks_problem: why } });
      });
      await openDocument(page, "dashboard");
      await openLines(page);
      await expect(page.locator("#document-built")).toBeVisible();
      await expect(line).toHaveText("This may be out of date: " + why + ".");
      await expect(line).toBeVisible();
      // One whose header could not be read has no answer to be out of date, and
      // the goals say what is wanted, so nothing says how much of them is built.
      await openDocument(page, "documents-pass");
      await openLines(page);
      await expect(page.locator("#document-built")).toContainText("could not be read");
      await expect(line).toBeHidden();
      await openDocument(page, "sample-goals");
      await openLines(page);
      await expect(page.locator("#document-built")).toBeHidden();
      await expect(line).toBeHidden();
    });

    test("each unsettled thing is listed with a way to its place, as many as the folded line and the tree count", async ({ page }) => {
      const list = page.locator("#document-unsettled-list");
      // The folded line shows the read model's count for the document, which is
      // what the tree counts at it less what it counts under it, and the list
      // holds as many entries.
      for (const [id, own] of [["documents-pass", 1], ["dashboard", 2], ["sample-goals", 2], ["brief", 1], ["overview", 1]]) {
        await openDocument(page, id);
        await openLines(page);
        await expect(page.locator("#about-switch"), id).toContainText("Unsettled in this document: " + (own === 0 ? "nothing." : own + "."));
        await expect(list.locator("li"), id).toHaveCount(own);
        const counted = await page.evaluate(async (id) => {
          const token = window.localStorage.getItem("yoyo-dashboard-token");
          const { tree } = await (await fetch("/api/documents", { headers: { Authorization: "Bearer " + token } })).json();
          const below = tree.filter((line) => line.parent === id).reduce((sum, line) => sum + line.unsettled_below, 0);
          return tree.find((line) => line.id === id).unsettled_below - below;
        }, id);
        expect(counted, id + ": the tree's own count").toBe(own);
      }

      // A contradiction's passage, the check, an edit's passage, a tree problem.
      await openDocument(page, "documents-pass");
      await list.getByRole("button", { name: "See what was found" }).click();
      await expect(page.locator("#document-check")).toBeFocused();
      await list.getByRole("link", { name: "Open the passage that contradicts Dashboard (part)" }).press("Enter");
      await expect(page.locator('.passage[data-address="17-the-tree-page/1"]')).toBeFocused();
      await expect(page.locator('.passage[data-address="17-the-tree-page/1"]')).toBeInViewport();
      await openDocument(page, "sample-goals");
      await list.getByRole("link", { name: "Open the passage it changed" }).click();
      await expect(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" })).toBeFocused();
      await openDocument(page, "dashboard");
      await list.getByRole("button", { name: "Show it in the tree" }).click();
      const problem = page.locator("#tree").getByRole("button", { name: "Problem: no link to a child" });
      await expect(problem).toBeFocused();
      await expect(problem).toBeInViewport();
      await expect(problem).toHaveAttribute("aria-expanded", "true");
    });

    test("in the tree both counts take no more lines than one, names read whole, and a problem is one line that opens", async ({ page }) => {
      for (const id of ["documents-pass", "dashboard", "brief"]) {
        await openDocument(page, id);
        if (await page.locator("#tree-box").isHidden()) {
          await page.locator("#tree-switch").click();
        }
        const tree = page.locator("#tree");
        for (let closed = tree.locator('button.tree-caret[aria-expanded="false"]'); await closed.count() > 0;) {
          await closed.first().click();
        }
        const heights = await tree.locator(".tree-entry-says:has(.tree-counts)").evaluateAll((all) => all.map((says) => {
          const counts = says.querySelector(".tree-counts > span");
          const name = says.querySelector(".tree-name");
          const words = counts.textContent;
          const tall = (shown) => { counts.textContent = shown; return says.getBoundingClientRect().height; };
          const both = tall(words);
          // The counts are measured without the word for how much is built,
          // which may take one line more.
          const mark = says.querySelector(".state-word");
          if (mark) {
            mark.hidden = true;
          }
          const least = Math.min(...words.split(", ").map(tall));
          const alone = tall(words);
          if (mark) {
            mark.hidden = false;
          }
          return { name: name.textContent, both, least, alone, line: parseFloat(getComputedStyle(says).lineHeight), cut: name.scrollWidth > says.clientWidth };
        }));
        expect(heights.length).toBe(8);
        for (const line of heights) {
          expect(line.alone, id + ": " + line.name).toBeLessThanOrEqual(line.least);
          expect(line.both, id + ": " + line.name + ", with how much is built").toBeLessThanOrEqual(line.least + line.line + 1);
          expect(line.cut, line.name + " reads whole").toBe(false);
        }
        for (const problem of await tree.locator(".tree-short").all()) {
          expect(await tallOf(problem), "one line").toBeLessThan(30);
          expect(await tallOf(problem), "tall enough to tap").toBeGreaterThanOrEqual(24);
          expect(await problem.evaluate((element) => element.scrollWidth <= element.clientWidth), "it is not cut short").toBe(true);
        }
      }
      const short = page.locator("#tree").getByRole("button", { name: "Problem: no parent recorded" });
      const whole = page.locator("#tree .tree-whole", { hasText: "It records no parent, so it is not placed in the document tree. Who fixes it: The Lead Product Manager places it under a parent, or retires it." });
      await expect(whole).toBeHidden();
      await short.click();
      await expect(whole).toBeVisible();
      await expect(short).toHaveAttribute("aria-expanded", "true");
      await page.keyboard.press("Space");
      await expect(whole).toBeHidden();
      await page.keyboard.press("Enter");
      await expect(whole).toBeVisible();
    });

    test("every name in the tree starts to the right of its parent's, in line with the others beside it, wraps under itself, and is in title order", async ({ page }) => {
      // The sample's tree with branches of mixed case added, in an order that
      // is not the titles', one of them with a document under it and one with
      // a title too long for a line, at each level and among the unplaced.
      const long = "A title long enough that it takes several lines in the tree beside the text of a document";
      await page.route("**/api/documents", async (route) => {
        const response = await route.fetch();
        const body = await response.json();
        const like = body.tree.find((line) => line.id === "merge-queue");
        const add = (id, title, parent) => body.tree.push({ ...like, id, title, parent, problems: [], address: "/documents/" + id });
        for (const under of ["dashboard", "documents-pass", ""]) {
          add("a1-" + under, "zebra", under);
          add("a2-" + under, "Apple", under);
          add("a3-" + under, "banana", under);
          add("a4-" + under, "Cherry", under);
          add("a5-" + under, long, under);
          add("a6-" + under, "Below banana", "a3-" + under);
        }
        await route.fulfill({ response, json: body });
      });
      await openDocument(page, "documents-pass");
      if (size.width < 900) {
        await page.getByRole("button", { name: "Show the document tree" }).click();
      }
      const tree = page.locator("#tree");
      for (let closed = tree.locator('button.tree-caret[aria-expanded="false"]'); await closed.count() > 0;) {
        await closed.first().click();
      }
      // Each branch as drawn: where its own name starts, and its children's
      // titles, with where each line of each name starts.
      const branches = await tree.evaluate((list) => {
        const says = (entry) => entry.querySelector(":scope > .tree-entry-head .tree-name") || entry.querySelector(":scope > .tree-entry-head .tree-entry-says");
        const starts = (entry) => {
          const range = document.createRange();
          range.selectNodeContents(says(entry));
          return Array.from(range.getClientRects()).filter((box) => box.width > 0).map((box) => box.left);
        };
        return Array.from(list.querySelectorAll(".tree-entry")).map((entry) => ({
          title: says(entry).textContent,
          left: starts(entry)[0],
          children: Array.from(entry.querySelectorAll(":scope > ul > .tree-entry")).map((child) => ({ title: says(child).textContent, starts: starts(child) })),
        })).filter((branch) => branch.children.length > 0);
      });
      const titles = Object.fromEntries(branches.map((branch) => [branch.title, branch.children.map((child) => child.title)]));
      expect(titles["Yoyodyne"]).toEqual(["Dashboard", "The merge queue"]);
      expect(titles["Dashboard"]).toEqual([long, "Apple", "banana", "Cherry", "One pass over the whole document set", "Working on yoyo itself", "zebra"]);
      expect(titles["One pass over the whole document set"]).toEqual([long, "Apple", "banana", "Cherry", "How the tree page draws a branch", "zebra"]);
      expect(titles["Not placed in the document tree yet"]).toEqual([long, "Apple", "banana", "Cherry", "Product brief", "zebra"]);
      for (const branch of branches) {
        for (const child of branch.children) {
          expect(child.starts[0] - branch.left, `${child.title} starts right of ${branch.title}`).toBeGreaterThanOrEqual(12);
          for (const start of child.starts) {
            expect(Math.abs(start - branch.children[0].starts[0]), `every line of ${child.title} starts with the names beside it`).toBeLessThan(0.5);
          }
        }
      }
      const wrapped = branches.find((branch) => branch.title === "Dashboard").children[0];
      expect(wrapped.starts.length, "the long name wraps").toBeGreaterThan(1);
      expect(await tree.evaluate((list) => list.scrollWidth <= list.clientWidth), "the tree fits its column").toBe(true);
    });

    test("one button hides the tree and its search and brings them back, by keyboard, and the browser remembers which", async ({ page }) => {
      await openDocument(page, "documents-pass");
      const wide = size.width >= 900;
      const button = page.locator("#tree-switch");
      const left = () => page.locator("#document").evaluate((element) => element.getBoundingClientRect().left);
      const holds = async (shown) => {
        await expect(button).toBeVisible();
        await expect(button).toHaveAccessibleName(shown ? "Hide the document tree" : "Show the document tree");
        await expect(page.locator("#tree"))[shown ? "toBeVisible" : "toBeHidden"]();
        await expect(page.locator("#search-words"))[shown ? "toBeVisible" : "toBeHidden"]();
      };
      await expect(button.locator("svg")).toBeVisible();

      // With nothing remembered, shown at computer size and hidden on a phone.
      await holds(wide);
      if (!wide) {
        await button.click();
        await holds(true);
      }
      const beside = await left();

      // Tab reaches it, straight before the search, and it keeps the focus.
      await page.locator("#search-words").focus();
      await page.keyboard.press("Shift+Tab");
      await expect(button).toBeFocused();
      await page.keyboard.press("Enter");
      await holds(false);
      await expect(button).toBeFocused();
      const alone = await left();
      const readerLeft = await page.locator("#reader").evaluate((element) => element.getBoundingClientRect().left);
      expect(Math.abs(alone - readerLeft), "no empty column is left").toBeLessThan(1);
      if (wide) {
        expect(alone, "the text starts further left").toBeLessThan(beside - 100);
        // With a panel open too, the text and the panel share the whole width.
        await page.locator("#open-changes").click();
        await expect(page.locator("#side")).toBeVisible();
        expect(await left()).toBe(alone);
        const boxes = await page.evaluate(() => ["document", "side"].map((id) => document.getElementById(id).getBoundingClientRect()).map((box) => ({ left: box.left, right: box.right, top: box.top })));
        expect(boxes[1].left, "the panel stands beside the text").toBeGreaterThan(boxes[0].right);
        await hideSide(page);
      }

      // Hidden, then shown, each as it was left after a reload, and on
      // another document's page.
      await page.reload();
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await holds(false);
      await openDocument(page, "dashboard");
      await holds(false);
      await button.focus();
      await page.keyboard.press("Space");
      await holds(true);
      await expect(button).toBeFocused();
      expect(await left()).toBe(beside);
      await page.reload();
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await holds(true);
    });

    test("each document says its stage and its check against the code in words", async ({ page }) => {
      // Each of the five stages, as the read model says it, and every stage
      // but merged says the revision is not what the main branch says.
      const notOnMain = " It is not what the main branch says: the text below is what the target branch holds.";
      for (const [id, words] of [
        ["brief", "Stage: draft. A revision the Lead Product Manager wrote on Dec 7, 06:40 PST is a draft: its author is holding it back from sending." + notOnMain + " The target branch holds revision 1."],
        ["dashboard", "Stage: waiting for approval. A revision the architect wrote on Dec 7, 06:52 PST waits for approval." + notOnMain],
        ["sample-goals", "Stage: approved and not landed. Revision 4 is approved and has not landed yet." + notOnMain + " The target branch holds revision 3."],
        ["overview", "Stage: in the merge queue. Revision 2 is approved, passed its checks and review, and waits in the merge queue." + notOnMain],
      ]) {
        await openDocument(page, id);
        await expect(page.locator("#document-stage")).toHaveText(words);
      }
      await openDocument(page, "documents-pass");
      await expect(page.locator("#document-stage")).toHaveText(
        "Stage: merged. The text below is what the target branch holds at commit 8f2c4e1a9b7d, and no revision of it waits to land. The target branch holds revision 16.");
      await expect(page.locator("#document-check")).toHaveText(
        "Behind the code: the last check found the tree page described as unbuilt.");
      await expect(page.locator("#document-passages")).toHaveText(
        "Its passages: select an agreed one and choose How it is checked to see whether it has been.");
      await openDocument(page, "sample-goals");
      await expect(page.locator("#document-check")).toContainText("Checked against the code: it covers no code, so it is not checked against the code.");
      await settledOverview(page);
      await openDocument(page, "overview");
      await expect(page.locator("#document-unsettled")).toHaveText("Unsettled in this document: nothing.");
    });

    test("search finds titles and text across every document in the tree, and passages in this document, named in words", async ({ page }) => {
      await openDocument(page, "documents-pass");
      if (size.width < 900) {
        await page.getByRole("button", { name: "Show the document tree" }).click();
      }
      await page.locator("#search-words").fill("queue");
      await expect(page.locator("#search-results")).toContainText("2 documents in the tree with these words in the title or text");
      await expect(page.locator("#search-results").getByRole("link", { name: "The merge queue (part)" })).toBeVisible();
      await expect(page.locator("#search-results").getByRole("link", { name: "Sample goals (goals)" })).toBeVisible();

      // A word only another document's text holds finds that document, with
      // the passage quoted, and nothing in this one.
      await page.locator("#search-words").fill("borrow");
      await expect(page.locator("#search-results")).toContainText("1 document in the tree with these words in the title or text");
      await expect(page.locator("#search-results")).toContainText("0 passages in this document with them in the text");
      await expect(page.locator("#search-results").getByRole("link", { name: "Sample goals (goals)" })).toBeVisible();
      await expect(page.locator("#search-results .search-quote")).toContainText("A neighbour can borrow a tool for a week");

      await page.locator("#search-words").fill("second step");
      await expect(page.locator("#search-results")).toContainText("1 passage in this document with them in the text");
      const found = page.locator("#search-results .search-passage");
      await expect(found).toHaveText("One pass over the whole document set, under “What a line shows”: “The second step”");
      await found.click();
      await expect(page.locator(".passage", { hasText: "The second step" })).toHaveAttribute("data-selected", "true");
    });

    test("a copied link names the passage by its place, and the page returns to the passage last read", async ({ page }) => {
      await openDocument(page, "documents-pass");
      const passage = page.locator("li.passage", { hasText: "then its size" });
      await passage.click();
      await choose(page, "Copy link");
      await expect(page.locator("#passage-note")).toContainText("may point elsewhere once the text is reworded");
      await expect(page.locator("#passage-note")).toContainText("One pass over the whole document set, under “What a line shows”: “then its size”");
      expect(new URL(page.url()).hash).toBe("#what-a-line-shows/3");

      // Coming back with no link returns to it, and says so with a way back
      // to the top.
      await page.goto(new URL(page.url()).origin + "/documents/documents-pass");
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#document-returned")).toBeVisible();
      await expect(page.locator("#document-returned")).toContainText("You were last reading One pass over the whole document set, under “What a line shows”: “then its size”");
      await expect(page.locator("li.passage", { hasText: "then its size" })).toBeInViewport();
      await page.getByRole("button", { name: "Back to the top" }).click();
      await expect(page.locator("#document-returned")).toBeHidden();
    });

    test("a passage with an identity is linked by it, says when it was reworded, and a link to a removed passage opens at the top", async ({ page }) => {
      // sample-goals' header records identities (docs/designs/passage-identity.md,
      // section 5): the first goal was reworded in revision 3, the one read.
      await openDocument(page, "sample-goals");
      const first = page.locator("li.passage", { hasText: "A neighbour can borrow a tool" });
      const second = page.locator("li.passage", { hasText: "the one who asked first" });
      await expect(first).toHaveAttribute("data-identity", "p1.1");
      await expect(first.locator(".passage-reworded")).toHaveText("Reworded in revision 3");
      await expect(second.locator(".passage-reworded")).toHaveCount(0);
      await first.click();
      await choose(page, "Copy link");
      expect(new URL(page.url()).hash).toBe("#p1.1");
      await expect(page.locator("#passage-note")).toContainText("#p1.1");
      await expect(page.locator("#passage-note")).not.toContainText("may point elsewhere");

      // A link by identity opens the passage wherever it now stands, and the
      // thread is asked for by it.
      let askedIdentity = null;
      await page.route("**/api/passage-thread?*", async (route) => {
        const asked = new URL(route.request().url());
        askedIdentity = asked.searchParams.get("identity");
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({
          document: "sample-goals", passage: asked.searchParams.get("passage"), identity: askedIdentity,
          messages: [{ from: "you", kind: "question", revision: "2", at: "2026-12-27T10:00:00Z", text: "Asked before identities", by_address: true }], waiting: false,
        }) });
      });
      await page.goto(new URL(page.url()).origin + "/documents/sample-goals#p2.1");
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await expect(second).toHaveAttribute("data-selected", "true");
      await choose(page, "Ask about this");
      await expect(page.locator("#thread")).toHaveAttribute("data-state", "ready");
      expect(askedIdentity).toBe("p2.1");
      await expect(page.locator("#thread-receives")).toContainText("Its identity: p2.1");
      await expect(page.locator("#thread-messages li").first()).toContainText("may now point elsewhere");
      await page.keyboard.press("Escape");

      // An identity no passage carries names one that was removed.
      await page.goto(new URL(page.url()).origin + "/documents/sample-goals#p1.4");
      await page.reload();
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#passage-note")).toContainText("The passage this link names, p1.4, was removed from this document");
      await expect(page.locator("[data-selected=true]")).toHaveCount(0);
      expect(await page.evaluate(() => window.scrollY)).toBe(0);
    });

    test("the thread opens with its box wholly in view and focused, newest message last, and closes by keyboard back to the passage", async ({ page }) => {
      await openDocument(page, "documents-pass");
      // A long thread, read from her conversation, scrolls inside its panel.
      const messages = [];
      for (let at = 0; at < 24; at += 1) {
        messages.push(at % 2 === 0
          ? { from: "you", kind: "question", revision: "16", at: "2026-12-27T1" + (at % 10) + ":00:00Z", text: "Question " + at + " about the caret?" }
          : { from: "lead-product-manager", kind: "reply", at: "2026-12-27T1" + (at % 10) + ":01:00Z", text: "Answer " + at + ": the tree uses a caret." });
      }
      await routeThread(page, { messages, waiting: false });
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await passage.focus();
      await page.keyboard.press("Enter");
      await page.keyboard.press("Tab");
      await expect(page.locator(".passage-actions button")).toBeFocused();
      await page.keyboard.press("Enter");
      await expect(page.getByRole("menuitem", { name: "Ask about this" })).toBeFocused();
      await page.keyboard.press("Enter");
      const box = page.locator("#thread-box");
      await expect(page.locator("#thread")).toHaveAttribute("data-state", "ready");
      await expect(box).toBeFocused();
      await expect(box).toBeInViewport({ ratio: 1 });
      await expect(page.locator("#thread-messages li")).toHaveCount(24);
      await expect(page.locator("#thread-messages li").last()).toContainText("Answer 23: the tree uses a caret.");
      await expect(page.locator("#thread-messages li").last()).toContainText("The Lead Product Manager replied");
      await expect(page.locator("#thread-says")).toHaveText("24 messages about this passage, from the Lead Product Manager's conversation, newest last.");
      await expect(page.locator("#side-quote")).toContainText("Every branch opens and closes with a caret.");
      if (size.width < 900) {
        // Below 900 pixels the panel takes the text's place.
        await expect(page.locator("#document")).toBeHidden();
        await expect(page.locator("#side-quote")).toBeInViewport();
      } else {
        await expect(passage).toBeInViewport();
      }
      await expect(page.locator("#thread-receives")).toContainText("Revision: 16");
      await expect(page.locator("#thread-receives")).toContainText("Its address: 17-the-tree-page/1");

      await page.keyboard.press("Escape");
      await expect(page.locator("#side")).toBeHidden();
      await expect(passage).toBeFocused();
      await expect(passage).toBeInViewport();
    });

    test("a question is sent to the Lead Product Manager through the ask act, and the thread says what came of it", async ({ page }) => {
      await openDocument(page, "documents-pass");
      const thread = { messages: [], waiting: false };
      await routeThread(page, thread);
      const posted = [];
      let refuse = true;
      await page.route("**/api/acts/**", async (route) => {
        posted.push({ path: new URL(route.request().url()).pathname, body: JSON.parse(route.request().postData()), bearer: route.request().headers()["authorization"] || "" });
        if (refuse) {
          await route.fulfill({ status: 403, contentType: "application/json", body: JSON.stringify({ error: "this action needs your own dashboard token" }) });
          return;
        }
        thread.messages = [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Why a caret?" }];
        thread.waiting = true;
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ person: "mason", done: "sent your question to the Lead Product Manager's conversation; it decides nothing" }) });
      });
      await pick(page.locator("p.passage", { hasText: "Every branch opens and closes" }));
      await choose(page, "Ask about this");
      await expect(page.locator("#thread")).toHaveAttribute("data-state", "empty");
      await expect(page.locator("#thread-says")).toContainText("Nothing has been said about this passage yet.");

      await page.locator("#thread-box").fill("Why a caret?");
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(page.locator("#thread-kept")).toHaveText("Refused, so nothing was sent: this action needs your own dashboard token");
      await expect(page.locator("#thread-box")).toHaveValue("Why a caret?");

      refuse = false;
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(page.locator("#thread-kept")).toHaveText("Sent as mason: sent your question to the Lead Product Manager's conversation; it decides nothing.");
      await expect(page.locator("#thread-box")).toHaveValue("");
      await expect(page.locator("#thread-box")).toBeFocused();
      await expect(page.locator("#thread-messages li")).toHaveCount(1);
      await expect(page.locator("#thread-messages li").first()).toContainText("You asked");
      await expect(page.locator("#thread-messages li").first()).toContainText("about revision 16");
      await expect(page.locator("#thread-says")).toContainText("Her answer to your last message is still to come");
      expect(posted[1]).toEqual({
        path: "/api/acts/ask",
        body: { passage: { document: "documents-pass", title: "One pass over the whole document set", revision: "16", address: "17-the-tree-page/1",
          heading: "One pass over the whole document set > 17. The tree page", text: "The Design Documents page shows the tree. Every branch opens and closes with a caret." },
          question: "Why a caret?" },
        bearer: posted[0].bearer,
      });
      expect(posted[1].bearer).toMatch(/^Bearer \S+/);
      // The thread is read again while her reply is to come, and shows it.
      thread.messages.push({ from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:02:00Z", text: "A caret is what the tree uses." });
      thread.waiting = false;
      await expect(page.locator("#thread-messages li").last()).toContainText("A caret is what the tree uses.", { timeout: 20000 });
    });

    test("the thread reads as a text message exchange: yours on the right and hers on the left, by colour and by side, also with colour turned off", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await routeThread(page, { messages: [
        { from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Why a caret?" },
        { from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:02:00Z", text: "A caret is what the tree uses for every branch it can open and close." },
      ], waiting: false });
      await pick(page.locator("p.passage", { hasText: "Every branch opens and closes" }));
      await choose(page, "Ask about this");
      await expect(page.locator("#thread")).toHaveAttribute("data-state", "ready");
      const mine = page.locator("#thread-messages li[data-from=you]");
      const hers = page.locator("#thread-messages li[data-from=lead-product-manager]");
      await expect(mine).toContainText("You asked");
      await expect(hers).toContainText("The Lead Product Manager replied");

      // Side, and the edge that carries the rule, tell them apart; colour
      // too, where there is colour.
      const drawn = async () => {
        const list = await page.locator("#thread-messages").evaluate((element) => {
          const box = element.getBoundingClientRect();
          return { left: box.left, right: box.left + element.clientWidth };
        });
        const of = (locator) => locator.evaluate((element) => {
          const box = element.getBoundingClientRect();
          const style = getComputedStyle(element);
          return { left: box.left, right: box.right, background: style.backgroundColor,
            leftRule: parseFloat(style.borderLeftWidth), rightRule: parseFloat(style.borderRightWidth) };
        });
        return { list, mine: await of(mine), hers: await of(hers) };
      };
      const sides = (seen) => {
        expect(Math.abs(seen.mine.right - seen.list.right), "yours ends at the thread's right edge").toBeLessThanOrEqual(2);
        expect(Math.abs(seen.hers.left - seen.list.left), "hers starts at the thread's left edge").toBeLessThanOrEqual(2);
        expect(seen.mine.left - seen.hers.left, "yours starts further right than hers").toBeGreaterThan(20);
        expect(seen.mine.right - seen.hers.right, "yours ends further right than hers").toBeGreaterThan(20);
        expect(seen.mine.rightRule, "yours has its rule down its right edge").toBeGreaterThanOrEqual(3);
        expect(seen.mine.leftRule, "and not down its left").toBeLessThan(2);
        expect(seen.hers.leftRule, "hers has its rule down its left edge").toBeGreaterThanOrEqual(3);
        expect(seen.hers.rightRule, "and not down its right").toBeLessThan(2);
      };
      const seen = await drawn();
      sides(seen);
      expect(seen.mine.background, "yours and hers are in different colours").not.toBe(seen.hers.background);
      expect(await contrast(mine.locator(".thread-said")), "your words' contrast").toBeGreaterThanOrEqual(7);
      expect(await contrast(hers.locator(".thread-said")), "her words' contrast").toBeGreaterThanOrEqual(7);
      expect(await contrast(mine.locator(".thread-who")), "who said it, on yours").toBeGreaterThanOrEqual(4.5);

      // With colour turned off, as forced colours do, side, rule and words
      // still tell them apart.
      await page.emulateMedia({ forcedColors: "active" });
      sides(await drawn());
      await expect(mine).toContainText("You asked");
      await expect(hers).toContainText("The Lead Product Manager replied");
    });

    test("new replies, the marks on passages, and the count of what waits on you appear without a reload", async ({ page }) => {
      await page.clock.install();
      const thread = { messages: [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Why a caret?" }], waiting: false };
      await routeThread(page, thread);
      const reading = {};
      await changedReading(page, "documents-pass", reading);
      let fewer = false;
      await page.route("**/api/standing", async (route) => {
        const response = await route.fetch();
        const standing = await response.json();
        if (fewer) {
          standing.blocked_groups.forEach((group) => {
            if (group.key === "yours") {
              group.entries = group.entries.slice(1);
            }
          });
        }
        await route.fulfill({ response, json: standing });
      });
      let loads = 0;
      page.on("load", () => { loads += 1; });
      await openDocument(page, "documents-pass", "documents-waiting");
      await expect(page.getByRole("button", { name: "What waits on you: 5" })).toBeVisible();
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await pick(passage);
      await passage.evaluate((element) => { element.dataset.drawnFirst = "yes"; });
      await choose(page, "Ask about this");
      await expect(page.locator("#thread-messages li")).toHaveCount(1);
      await expect(page.locator("#thread")).toContainText("This thread updates by itself while it is open");
      await expect(passage.locator(".passage-mark")).toHaveText("Thread: 1 message");

      // Her reply arrives, a passage is marked Agreed and reworded by a new
      // revision of the same text, and one thing stops waiting on you.
      thread.messages = thread.messages.concat([{ from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:02:00Z", text: "A caret is what the tree uses." }]);
      reading.change = (body) => {
        body.commit = "f".repeat(40);
        body.passages.forEach((each) => {
          if (each.address === "17-the-tree-page/1") {
            Object.assign(each, { agreed: true, id: "p9.1", reworded: 17 });
          }
        });
        return body;
      };
      fewer = true;
      await readAgain(page, "/api/standing");
      await expect(page.locator("#thread-messages li")).toHaveCount(2);
      await expect(page.locator("#thread-messages li").last()).toContainText("A caret is what the tree uses.");
      // Below 900 pixels the thread takes the text's place, so the button is
      // read where it stands, hidden or not.
      await expect(page.locator("#open-waiting")).toHaveText("What waits on you: 4");
      await readAgain(page, "/api/documents/documents-pass");
      await expect(passage.locator(".passage-mark")).toHaveText(["Agreed", /^Thread: 2 messages/]);
      await expect(passage).toHaveClass(/passage-agreed/);
      await expect(passage).toHaveAttribute("data-identity", "p9.1");
      await expect(passage.locator(".passage-reworded")).toHaveText("Reworded in revision 17");
      // The passage was marked where it stands, not drawn again, and the
      // page was never reloaded.
      await expect(passage).toHaveAttribute("data-drawn-first", "yes");
      await expect(passage).toHaveAttribute("data-selected", "true");
      await expect(page.locator("#document-moved")).toBeHidden();
      expect(loads, "page loads").toBe(1);
    });

    test("when the document's text changes on the main branch, the page says so and offers the new text, and moves nothing being read", async ({ page }) => {
      await page.clock.install();
      const reading = {};
      await changedReading(page, "documents-pass", reading);
      await openDocument(page, "documents-pass");
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await pick(passage);
      await passage.evaluate((element) => element.scrollIntoView({ block: "center" }));
      await page.waitForTimeout(100);
      const before = { scroll: await page.evaluate(() => window.scrollY), top: await passage.evaluate((element) => element.getBoundingClientRect().top) };

      reading.change = (body) => {
        body.commit = "e".repeat(40);
        body.header = body.header.replace(/^revision: *\d+$/m, "revision: 17");
        body.text = body.text.replace("Every branch opens and closes with a caret.", "Every branch opens and closes with a triangle.");
        return body;
      };
      await readAgain(page, "/api/documents/documents-pass");
      const moved = page.locator("#document-moved");
      await expect(moved).toBeVisible();
      await expect(moved).toContainText("This document has changed on the main branch since this page read it: the target branch now holds revision 17, at commit eeeeeeeeeeee.");
      await expect(moved).toContainText("What you are reading has not moved");
      // Nothing being read moved: the same text, at the same place, still
      // selected.
      expect(await page.evaluate(() => window.scrollY), "the window's scroll").toBe(before.scroll);
      expect(await passage.evaluate((element) => element.getBoundingClientRect().top), "the passage's place").toBe(before.top);
      await expect(passage).toHaveAttribute("data-selected", "true");
      await expect(page.locator("#document-formatted")).not.toContainText("triangle");

      // Keeping on reading puts the line away until the text changes again.
      await moved.getByRole("button", { name: "Keep reading this text" }).click();
      await expect(moved).toBeHidden();
      await readAgain(page, "/api/documents/documents-pass");
      await expect(moved).toBeHidden();
      reading.change = ((earlier) => (body) => {
        const changed = earlier(body);
        changed.text = changed.text.replace("triangle", "triangle, drawn in the margin");
        return changed;
      })(reading.change);
      await readAgain(page, "/api/documents/documents-pass");
      await expect(moved).toBeVisible();

      // Taking it shows the new text, on the same passage.
      await moved.getByRole("button", { name: "Show the new text" }).click();
      await expect(moved).toBeHidden();
      const now = page.locator("p.passage", { hasText: "Every branch opens and closes with a triangle, drawn in the margin." });
      await expect(now).toHaveAttribute("data-selected", "true");
      await expect(now).toBeFocused();
      await expect(now).toBeInViewport();
      await expect(page.locator("#document-formatted")).not.toContainText("with a caret.");
    });

    test("with the thread open, the notice that the text has changed is in view, moves nothing, and covers neither the message box nor Send", async ({ page }) => {
      await page.clock.install();
      const reading = {};
      await changedReading(page, "documents-pass", reading);
      await openDocument(page, "documents-pass");
      await routeThread(page, { messages: [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Why a caret?" }], waiting: false });
      await pick(page.locator("p.passage", { hasText: "Every branch opens and closes" }));
      await choose(page, "Ask about this");
      await expect(page.locator("#thread")).toHaveAttribute("data-state", "ready");
      const message = page.locator("#thread-box");
      const send = page.getByRole("button", { name: "Send", exact: true });
      await message.fill("Half a question");
      const before = await box(message);

      reading.change = (body) => {
        body.text = body.text.replace("closes with a caret.", "closes with a triangle.");
        return body;
      };
      await readAgain(page, "/api/documents/documents-pass");
      const moved = page.locator("#document-moved");
      await expect(moved).toBeInViewport({ ratio: 1 });
      const after = await box(message);
      expect(Math.abs(after.top - before.top), "how far the message box moved").toBeLessThanOrEqual(1);
      const covering = await box(moved);
      expect(overlap(covering, after), "the notice covers the message box").toBe(false);
      expect(overlap(covering, await box(send)), "the notice covers Send").toBe(false);
      await expect(message).toBeFocused();

      await moved.getByRole("button", { name: "Keep reading this text" }).click();
      await expect(moved).toBeHidden();
      await expect(message).toBeFocused();
      await expect(message).toHaveValue("Half a question");
      expect(Math.abs((await box(message)).top - before.top), "how far it moved once the notice went").toBeLessThanOrEqual(1);
    });

    test("the page's own readings leave an opened work item, a half-written reason, and the focus where they are", async ({ page }) => {
      await page.clock.install();
      let change = null;
      await page.route("**/api/standing", async (route) => {
        const response = await route.fetch();
        const standing = await response.json();
        if (change) {
          change(standing);
        }
        await route.fulfill({ response, json: standing });
      });
      await openDocument(page, "documents-pass", "documents-waiting");
      await openLines(page);
      const parent = page.locator("#document-parent a");
      await parent.focus();
      await readAgain(page, "/api/documents/documents-pass");
      await expect(parent).toBeFocused();

      await page.getByRole("button", { name: "What waits on you: 5" }).click();
      const entries = page.locator("#waiting .view-entry");
      await expect(entries).toHaveCount(5);
      const step = page.locator("#waiting .view-entry", { hasText: "signing-key" });
      const item = step.getByRole("button", { name: "Its work item, yoyodyne-ifd.436.1" });
      await item.click();
      await expect(step.locator(".waiting-item")).toHaveAttribute("data-state", "ready");
      await readAgain(page, "/api/standing");
      await expect(item).toHaveAttribute("aria-expanded", "true");
      await expect(item).toBeFocused();
      await expect(step.locator(".waiting-item")).toBeVisible();

      // Another entry goes while a reason is half written, and the entry with
      // the opened work item is itself reworded.
      const sample = page.locator("#waiting .view-entry", { hasText: "document-14.1" });
      await sample.getByRole("button", { name: "Decline", exact: true }).click();
      await sample.locator("textarea").fill("Not yet, because");
      change = (standing) => {
        const yours = standing.blocked_groups.find((group) => group.key === "yours");
        yours.entries = yours.entries.filter((entry) => entry.identity.indexOf("blocked:directive:") !== 0);
        standing.problems.find((problem) => problem.identity.indexOf("blocked:human-gate:signing-key") === 0).entry.label = "a reworded step";
      };
      await readAgain(page, "/api/standing");
      await expect(entries).toHaveCount(4);
      await expect(step).toContainText("a reworded step");
      await expect(item).toHaveAttribute("aria-expanded", "true");
      await expect(step.locator(".waiting-item")).toBeVisible();
      await expect(sample.locator("textarea")).toHaveValue("Not yet, because");
      await expect(sample.locator("textarea")).toBeFocused();

      // Where the entry the focus is in goes, it goes to Close, never to
      // another entry's buttons.
      await item.focus();
      change = (standing) => {
        const yours = standing.blocked_groups.find((group) => group.key === "yours");
        yours.entries = yours.entries.filter((entry) => entry.identity.indexOf("blocked:human-gate:") !== 0);
      };
      await readAgain(page, "/api/standing");
      await expect(step).toHaveCount(0);
      await expect(page.locator("#side-switch")).toBeFocused();
    });

    test("nothing is read while the tab is hidden, an awaited answer included, and reading goes on once it is in view", async ({ page }) => {
      await page.clock.install();
      await openDocument(page, "documents-pass");
      await routeThread(page, { messages: [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Why a caret?" }], waiting: true });
      await pick(page.locator("p.passage", { hasText: "Every branch opens and closes" }));
      await choose(page, "Ask about this");
      await expect(page.locator("#thread-says")).toContainText("this thread is read again every 4 seconds while it is open");
      await readAgain(page, "/api/passage-thread");

      await page.evaluate(() => Object.defineProperty(document, "hidden", { value: true, configurable: true }));
      const asked = [];
      page.on("request", (request) => asked.push(new URL(request.url()).pathname));
      await page.clock.runFor(60000);
      expect(asked.filter((path) => path.indexOf("/api/") === 0), "readings while hidden").toEqual([]);
      await page.evaluate(() => { delete document.hidden; });
      await readAgain(page, "/api/passage-thread");
    });

    test("a reading that fails keeps what was last read and says so, and a refused token is said and can be replaced", async ({ page }) => {
      await page.clock.install();
      const answers = { waiting: null, thread: null, document: null };
      const failing = (which) => async (route) => {
        if (answers[which]) {
          await route.fulfill({ status: answers[which], contentType: "application/json", body: JSON.stringify({ error: "a made-up failure" }) });
        } else {
          await route.fallback();
        }
      };
      await routeThread(page, { messages: [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Why a caret?" }], waiting: false });
      await page.route("**/api/standing", failing("waiting"));
      await page.route("**/api/passage-thread?*", failing("thread"));
      await page.route(/\/api\/documents\/documents-pass$/, failing("document"));
      const sample = await openDocument(page, "documents-pass", "documents-waiting");
      const count = page.locator("#open-waiting");
      await expect(count).toHaveText("What waits on you: 5");
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await pick(passage);
      await choose(page, "Ask about this");
      await expect(page.locator("#thread")).toHaveAttribute("data-state", "ready");

      Object.assign(answers, { waiting: 500, thread: 500, document: 500 });
      await readAgain(page, "/api/documents/documents-pass");
      await expect(count).toHaveText("What waits on you: 5, when last read; the latest reading failed");
      await expect(page.locator("#thread-messages li")).toHaveCount(1);
      await expect(page.locator("#thread-says")).toContainText("1 message about this passage");
      await expect(page.locator("#thread-says")).toContainText("The latest reading of this thread failed (a made-up failure)");
      const behind = page.locator("#document-behind");
      await expect(behind).toContainText("The latest reading of this document failed (a made-up failure), so a change to its text would not show here yet.");
      await expect(behind.getByRole("button")).toHaveCount(0);
      await page.keyboard.press("Escape");
      await count.click();
      await readAgain(page, "/api/standing");
      await expect(page.locator("#waiting .view-entry")).toHaveCount(5);
      await expect(page.locator("#waiting-says")).toContainText("The latest reading of this list failed (a made-up failure), so this is the list as it was last read");

      Object.assign(answers, { waiting: null, thread: null, document: null });
      await readAgain(page, "/api/documents/documents-pass");
      await expect(count).toHaveText("What waits on you: 5");
      await expect(page.locator("#waiting-says")).toHaveText("5 things waiting on you, and on nobody else.");
      await expect(behind).toBeHidden();
      await page.keyboard.press("Escape");

      // The dashboard is started again with a new token: the page says it
      // has stopped, keeps the text, and goes on once it has the new token.
      Object.assign(answers, { waiting: 401, thread: 401, document: 401 });
      await expect.poll(async () => {
        await page.clock.runFor(1000);
        return behind.isVisible();
      }, { intervals: [20], timeout: 20000 }).toBe(true);
      await expect(behind).toContainText("The dashboard no longer accepts the token this page holds");
      await expect(behind).toContainText("this page has stopped updating itself");
      await expect(passage).toBeVisible();
      Object.assign(answers, { waiting: null, thread: null, document: null });
      await behind.getByRole("button", { name: "Enter the new token" }).click();
      await page.locator("#token").fill(sample.token);
      await page.getByRole("button", { name: "Open the document" }).click();
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await expect(behind).toBeHidden();
      await expect(passage).toBeInViewport();
      await expect(page.locator(".passage[data-selected]")).toHaveCount(0);
      await expect(count).toHaveText("What waits on you: 5");
    });

    test("words highlighted by keyboard get a button by them, reached by Tab, whose Ask about this opens the thread with them quoted", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await routeThread(page, { messages: [], waiting: false });
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await passage.focus();
      await highlightWords(page, "opens and", "a caret");
      const bar = page.locator(".highlight-actions");
      await expect(bar).toBeVisible();
      await page.keyboard.press("Tab");
      await expect(bar.getByRole("button", { name: "Actions" })).toBeFocused();
      await page.keyboard.press("Enter");
      await expect(page.getByRole("menuitem", { name: "Ask about this" })).toBeFocused();
      await page.keyboard.press("Enter");
      const box = page.locator("#thread-box");
      await expect(page.locator("#thread")).toHaveAttribute("data-state", "empty");
      await expect(box).toBeFocused();
      await expect(box).toBeInViewport({ ratio: 1 });
      await expect(page.locator("#thread-highlight")).toBeVisible();
      await expect(page.locator("#thread-highlight-words")).toHaveText("“opens and closes with a caret”");
      await expect(page.locator("#thread-highlight-words")).toBeInViewport();
      // The quote is above the box.
      const quoted = await page.locator("#thread-highlight-words").boundingBox();
      const typed = await box.boundingBox();
      expect(quoted.y + quoted.height).toBeLessThanOrEqual(typed.y);
      await expect(page.locator("#side-quote")).toContainText("Every branch opens and closes with a caret.");
      await expect(page.locator("#thread-receives")).toContainText("The words you highlighted, from this passage on: opens and closes with a caret");
      await expect(bar).toHaveCount(0);

      // Asking about the whole passage afterwards carries no highlight.
      await page.keyboard.press("Escape");
      await expect(page.locator("#side")).toBeHidden();
      await choose(page, "Ask about this");
      await expect(page.locator("#thread-highlight")).toBeHidden();
      await expect(page.locator("#thread-receives")).not.toContainText("highlighted");
    });

    test("a right click on a passage opens a menu at the pointer with the eight actions, and the browser's own menu is kept on a link, outside any passage, and with Shift", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await routeThread(page, { messages: [], waiting: false });
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      const menu = page.locator("#passage-menu");
      await passage.scrollIntoViewIfNeeded();
      const at = await passage.boundingBox();
      const point = { x: Math.round(at.x + 40), y: Math.round(at.y + 12) };
      await page.mouse.click(point.x, point.y, { button: "right" });
      await expect(menu).toBeVisible();
      await expect(menu.getByRole("menuitem")).toHaveText(actionNames);
      await expect(passage).toHaveAttribute("data-selected", "true");
      expect(await page.evaluate(() => window.getSelection().toString()), "the click leaves nothing highlighted").toBe("");
      // At the pointer, or as near as keeps all of it in the window.
      const shape = await page.evaluate(() => ({ width: document.documentElement.clientWidth, height: window.innerHeight }));
      const drawn = await menu.boundingBox();
      expect(Math.abs(drawn.x - Math.min(point.x, shape.width - drawn.width - 8)), "how far its left is from the pointer").toBeLessThanOrEqual(1);
      expect(Math.abs(drawn.y - Math.min(point.y, shape.height - drawn.height - 8)), "how far its top is from the pointer").toBeLessThanOrEqual(1);
      await expect(menu).toBeInViewport({ ratio: 1 });
      expect(await contrast(menu.getByRole("menuitem").last()), "the menu's words").toBeGreaterThanOrEqual(4.5);

      // It closes on Escape, with the focus on the passage, and on a press
      // outside it.
      await page.keyboard.press("Escape");
      await expect(menu).toBeHidden();
      await expect(passage).toBeFocused();
      expect(await rightClickPrevented(page, passage), "a passage opens the page's menu").toBe(true);
      await expect(menu).toBeVisible();
      await page.locator("#document-title").click();
      await expect(menu).toBeHidden();

      // In the window's bottom right corner it is still wholly inside.
      await passage.evaluate((element, corner) => element.dispatchEvent(new MouseEvent("contextmenu",
        { clientX: corner.width - 2, clientY: corner.height - 2, bubbles: true, cancelable: true })), shape);
      await expect(menu).toBeInViewport({ ratio: 1 });
      const cornered = await menu.boundingBox();
      expect(Math.abs(cornered.x + cornered.width + 8 - shape.width), "its right edge from the window's").toBeLessThanOrEqual(1);
      expect(Math.abs(cornered.y + cornered.height + 8 - shape.height), "its bottom edge from the window's").toBeLessThanOrEqual(1);
      await page.keyboard.press("Escape");

      // The browser's own menu.
      const link = page.locator("#document-formatted a", { hasText: "the forge" });
      expect(await rightClickPrevented(page, link), "on a link").toBe(false);
      expect(await rightClickPrevented(page, page.locator("#document-formatted h2").first()), "outside any passage").toBe(false);
      await page.keyboard.down("Shift");
      expect(await rightClickPrevented(page, passage), "with Shift held").toBe(false);
      await page.keyboard.up("Shift");
      // A long press on a touch screen is how words are highlighted there.
      const kept = await passage.evaluate((element) =>
        element.dispatchEvent(new PointerEvent("contextmenu", { pointerType: "touch", bubbles: true, cancelable: true })));
      expect(kept, "a long press on a touch screen").toBe(true);
      await expect(menu).toBeHidden();
    });

    test("with words highlighted, the menu's Ask about this carries them, from a right click and from the small button", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await routeThread(page, { messages: [], waiting: false });
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      const quoted = page.locator("#thread-highlight-words");
      await highlightWords(page, "Every branch", "a caret");
      expect(await rightClickPrevented(page, "opens and closes"), "a right click on the highlight").toBe(true);
      await expect(page.locator("#passage-menu").getByRole("menuitem")).toHaveText(actionNames);
      await page.getByRole("menuitem", { name: "Ask about this" }).click();
      await expect(page.locator("#thread-box")).toBeFocused();
      await expect(quoted).toHaveText("“Every branch opens and closes with a caret”");
      await page.keyboard.press("Escape");

      await highlightWords(page, "opens and", "a caret");
      await choose(page, "Ask about this");
      await expect(quoted).toHaveText("“opens and closes with a caret”");
      await page.keyboard.press("Escape");

      // A passage the highlight does not reach is asked about whole, by
      // either way in.
      await highlightWords(page, "built first", "built first");
      await choose(page, "Ask about this");
      await expect(page.locator("#side-quote")).toContainText("Every branch opens");
      await expect(page.locator("#thread-highlight")).toBeHidden();
      await page.keyboard.press("Escape");
      await highlightWords(page, "Every branch", "a caret");
      const other = page.locator("li.passage", { hasText: "built first" });
      expect(await rightClickPrevented(page, other)).toBe(true);
      await page.getByRole("menuitem", { name: "Ask about this" }).click();
      await expect(page.locator("#side-quote")).toContainText("built first");
      await expect(page.locator("#thread-highlight")).toBeHidden();
      await expect(passage).not.toHaveAttribute("data-selected", "true");
    });

    test("the small button opens the same menu, arrow keys move in it, and Escape closes it", async ({ page }) => {
      await openDocument(page, "documents-pass");
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await pick(passage);
      const button = page.locator(".passage-actions button");
      const menu = page.locator("#passage-menu");
      await expect(button).toHaveCount(1);
      await button.press("Enter");
      await expect(button).toHaveAttribute("aria-expanded", "true");
      const items = menu.getByRole("menuitem");
      await expect(items).toHaveText(actionNames);
      await expect(menu).toBeInViewport({ ratio: 1 });
      await expect(items.first()).toBeFocused();
      await page.keyboard.press("ArrowDown");
      await expect(items.nth(1)).toBeFocused();
      await page.keyboard.press("ArrowUp");
      await page.keyboard.press("ArrowUp");
      await expect(items.last()).toBeFocused();
      await page.keyboard.press("ArrowDown");
      await expect(items.first()).toBeFocused();
      await page.keyboard.press("Escape");
      await expect(menu).toBeHidden();
      await expect(button).toBeFocused();
      await expect(button).toHaveAttribute("aria-expanded", "false");
      // Pressed again, the button closes what it opened.
      await button.click();
      await expect(menu).toBeVisible();
      if (size.width >= 900) {
        await button.click({ force: true });
        await expect(menu).toBeHidden();
      }
    });

    test("a passage with a thread says Thread, a left click on it opens the thread, and one on any other passage with the sidebar hidden only selects it", async ({ page }) => {
      const reading = { change: withThreads({ [caret]: "2026-12-27T18:01:00Z" }) };
      await changedReading(page, "documents-pass", reading);
      await routeThread(page, { messages: [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Why a caret?" },
        { from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:01:00Z", text: "It is what the tree uses." }], waiting: false });
      await openDocument(page, "documents-pass");
      const passage = passageAt(page, caret);
      const other = page.locator("li.passage", { hasText: "then its state" });

      // The mark is a word in a box with an edge, on that passage alone.
      const marks = page.locator("#document-formatted .passage-thread-mark");
      await expect(marks).toHaveCount(1);
      await expect(passage.locator(".passage-thread-mark")).toBeVisible();
      await expect(marks).toHaveText("Thread: 2 messages");
      expect(await marks.evaluate((mark) => getComputedStyle(mark).borderTopStyle)).toBe("double");
      expect(await contrast(marks), "the mark's word").toBeGreaterThanOrEqual(4.5);

      await other.click();
      await expect(other).toHaveAttribute("data-selected", "true");
      await expect(page.locator("#side")).toBeHidden();
      await expect(page.locator("#passage-menu")).toBeHidden();
      await expect(page.locator("#document-formatted .passage-actions button")).toHaveCount(1);

      // Dragging over a marked passage highlights and opens no thread.
      expect(await dragHighlight(page, "opens and", "a caret")).toContain("opens and closes");
      await expect(page.locator("#side")).toBeHidden();
      await page.evaluate(() => window.getSelection().removeAllRanges());

      await passage.click();
      await expect(page.locator("#thread")).toBeVisible();
      await expect(page.locator("#thread-messages li")).toHaveCount(2);
      await expect(page.locator("#side-quote")).toHaveText("The Design Documents page shows the tree. Every branch opens and closes with a caret.");

      // A conversation that cannot be read is said, and marks nothing.
      await hideSide(page);
      reading.change = (body) => ({ ...body, threads_unread: ["no permission"] });
      await reloaded(page);
      await expect(marks).toHaveCount(0);
      await expect(page.locator("#document-threads")).toContainText("not all of the Lead Product Manager's conversation could be read: no permission.");
    });

    test("a click never drops or misdirects a message not yet sent, and its words come back with their own passage", async ({ page }) => {
      const reading = {};
      await changedReading(page, "documents-pass", reading);
      await openDocument(page, "documents-pass");
      const first = passageAt(page, caret);
      const other = page.locator("li.passage", { hasText: "then its state" });
      await page.route("**/api/passage-thread?*", async (route) => {
        const asked = new URL(route.request().url()).searchParams.get("passage");
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ document: "documents-pass", passage: asked,
          messages: [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Asked of " + asked }], waiting: false }) });
      });
      await other.evaluate((element) => element.dataset.address).then((address) => { reading.change = withThreads({ [caret]: "", [address]: "" }); });
      await reloaded(page);
      const posted = [];
      await page.route("**/api/acts/ask", async (route) => {
        posted.push(JSON.parse(route.request().postData()));
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ person: "mason", done: "sent" }) });
      });
      const message = page.locator("#thread-box");
      const quoted = page.locator("#thread-highlight-words");
      await highlightWords(page, "opens and", "a caret");
      await page.locator(".highlight-actions button").click();
      await page.getByRole("menuitem", { name: "Ask about this" }).click();
      await expect(quoted).toHaveText("“opens and closes with a caret”");
      await expect(page.locator("#thread-messages li")).toHaveCount(1);

      if (size.width >= 900) {
        // The text is still beside the panel. A click on the same passage
        // leaves the quote and the words as they are.
        await message.fill("Why a caret?");
        await first.click();
        await expect(quoted).toHaveText("“opens and closes with a caret”");
        await expect(message).toHaveValue("Why a caret?");

        // Another passage's thread takes the panel, without the words, and the
        // first one's marker says they are there.
        await other.click();
        await expect(page.locator("#side-quote")).toContainText("then its state");
        await expect(message).toHaveValue("");
        await expect(page.locator("#thread-highlight")).toBeHidden();
        await expect(first.locator(".passage-thread-mark")).toContainText("Words not sent");
        await first.click();
        await expect(message).toHaveValue("Why a caret?");
        await expect(quoted).toHaveText("“opens and closes with a caret”");
      } else {
        await message.fill("Why a caret?");
      }

      // Hidden, the words wait with their own passage and are not in the
      // other one's box.
      await message.press("Escape");
      await other.click();
      await expect(page.locator("#side-quote")).toContainText("then its state");
      await expect(message).toHaveValue("");
      await expect(page.locator("#thread-highlight")).toBeHidden();
      await message.press("Escape");
      await first.click();
      await expect(page.locator("#side-quote")).toContainText("Every branch opens and closes");
      await expect(message).toHaveValue("Why a caret?");
      await expect(quoted).toHaveText("“opens and closes with a caret”");
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(page.locator("#thread-kept")).toHaveText("Sent as mason: sent.");
      expect(posted.map((each) => [each.passage.address, each.passage.highlight, each.question])).toEqual([
        ["17-the-tree-page/1", "opens and closes with a caret", "Why a caret?"]]);
      await expect(message).toHaveValue("");
    });

    test("the conversation's button hides its sidebar and brings back the same thread with an unsent message, by keyboard, and a reload hides it", async ({ page }) => {
      await changedReading(page, "documents-pass", { change: withThreads({ [caret]: "2026-12-27T18:01:00Z" }) });
      await routeThread(page, { messages: [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Why a caret?" }], waiting: false });
      await openDocument(page, "documents-pass");
      const wide = size.width >= 900;
      const button = page.locator("#side-switch");
      const passage = passageAt(page, caret);
      const holds = async (shown) => {
        await expect(button).toBeInViewport({ ratio: 1 });
        await expect(button).toHaveAccessibleName(shown ? "Hide the conversation" : "Show the conversation");
        await expect(page.locator("#side"))[shown ? "toBeVisible" : "toBeHidden"]();
      };
      const ends = () => page.evaluate(() => ["document", "reader"].map((id) => document.getElementById(id).getBoundingClientRect().right));

      // With nothing remembered it is hidden, with no column kept for it, and
      // the button by the right edge, its bar near the icon's right.
      await holds(false);
      let [text, all] = await ends();
      expect(Math.abs(text - all), "no empty column is left").toBeLessThan(1);
      const drawn = await box(button);
      expect(all - drawn.right, "from the right edge").toBeLessThan(2);
      expect(await button.locator("path").evaluate((bar) => bar.getBBox().x)).toBeGreaterThan(10);

      // A click on the marked passage shows it.
      await passage.click();
      await holds(true);
      await expect(page.locator("#thread-messages li")).toHaveCount(1);
      expect(await box(button).then((b) => box(page.locator("#side-heading")).then((h) => overlap(b, h))), "the button is clear of the heading").toBe(false);
      await expect(page.locator("#side").getByRole("button", { name: /^Close/ })).toHaveCount(0);
      await page.locator("#thread-box").fill("Not sent yet");

      // Tab goes from the button into the sidebar, and Enter on it hides it
      // and keeps the keyboard there.
      await button.focus();
      await page.keyboard.press("Enter");
      await holds(false);
      await expect(button).toBeFocused();
      [text, all] = await ends();
      expect(Math.abs(text - all), "the text takes the room").toBeLessThan(1);
      await expect(passage).toBeInViewport();
      await page.keyboard.press("Space");
      await holds(true);
      await expect(button).toBeFocused();
      await expect(page.locator("#side-quote")).toContainText("Every branch opens and closes");
      await expect(page.locator("#thread-box")).toHaveValue("Not sent yet");
      await page.keyboard.press("Tab");
      await expect(page.locator(wide ? "#side-width" : "#side-quote-show")).toBeFocused();

      // Escape inside it hides it and goes back to the passage.
      await page.locator("#thread-box").press("Escape");
      await holds(false);
      await expect(passage).toBeFocused();

      // The menu shows it again, the message with it.
      await choose(page, "Ask about this");
      await holds(true);
      await expect(page.locator("#thread-box")).toHaveValue("Not sent yet");

      // After a reload it is hidden and holds no conversation, however it was
      // left; the next click on the passage brings its own back.
      await reloaded(page);
      await holds(false);
      await expect(page.locator(".passage[data-selected]")).toHaveCount(0);
      await button.click();
      await expect(page.locator("#nothing")).toBeVisible();
      await expect(page.locator("#side-quote")).toBeHidden();
      await button.click();
      await holds(false);
      await passage.click();
      await expect(page.locator("#side-quote")).toContainText("Every branch opens and closes");
      await expect(page.locator("#thread-messages li")).toHaveCount(1);
      await expect(page.locator("#thread-box")).toHaveValue("Not sent yet");
      await openDocument(page, "sample-goals");
      await holds(false);
      await button.click();
      await holds(true);
      await expect(page.locator("#nothing")).toContainText("No conversation is open, because no passage is chosen.");
    });

    test("with no conversation open, Tab keeps the keyboard in the panel or on its button, and Escape closes it", async ({ page }) => {
      await openDocument(page, "sample-goals");
      const button = page.locator("#side-switch");
      await button.click();
      await expect(page.locator("#nothing")).toBeVisible();
      await expect(button).toBeFocused();
      await page.keyboard.press("Tab");
      await expect(page.locator("#side:focus-within, #side-width:focus, #side-switch:focus")).toHaveCount(1);
      if (size.width < 900) {
        // The panel stands in place of the text, so its words take the
        // keyboard, as the first line of Changes does.
        await expect(page.locator("#nothing .note")).toBeFocused();
      }
      await page.keyboard.press("Escape");
      await expect(page.locator("#side")).toBeHidden();
      await expect(button).toBeFocused();
    });

    test("an answer that arrives while the conversation is hidden is said in words on its button until it is shown", async ({ page }) => {
      await page.clock.install();
      const reading = { change: withThreads({ [caret]: "2026-12-27T18:01:00Z" }) };
      await changedReading(page, "documents-pass", reading);
      const thread = { messages: [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Why a caret?" },
        { from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:01:00Z", text: "It is what the tree uses." }], waiting: false };
      await routeThread(page, thread);
      await openDocument(page, "documents-pass");
      const button = page.locator("#side-switch");
      const news = page.locator("#side-news");
      await passageAt(page, caret).click();
      await expect(page.locator("#thread-messages li")).toHaveCount(2);
      await button.click();
      await expect(page.locator("#side")).toBeHidden();
      await readAgain(page, "/api/passage-thread");
      await expect(news).toBeHidden();

      thread.messages = thread.messages.concat([{ from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:05:00Z", text: "And a button would crowd it." }]);
      await readAgain(page, "/api/passage-thread");
      await expect(news).toBeVisible();
      await expect(news).toHaveText("New answer");
      await expect(button).toBeInViewport({ ratio: 1 });
      await expect(button).toHaveAccessibleName("Show the conversation");
      await expect(button).toHaveAccessibleDescription("New answer");
      await expect(page.locator("#side-heard")).toContainText("The Lead Product Manager has answered about");
      await button.click();
      await expect(news).toBeHidden();
      await expect(page.locator("#side-heard")).toHaveText("");
      await expect(page.locator("#thread-messages li").last()).toContainText("And a button would crowd it.");
      await expect(page.locator("#thread-messages li").last()).toBeInViewport();

      // What was seen in the thread is not announced after a reload, though
      // the document's own reading named an earlier answer until then.
      await button.click();
      reading.change = withThreads({ [caret]: "2026-12-27T18:05:00Z" });
      await reloaded(page);
      await expect(news).toBeHidden();

      // After a reload no passage is selected, so a new answer is about a
      // passage, and stays one over another reload.
      thread.messages = thread.messages.concat([{ from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:09:00Z", text: "One more thing." }]);
      reading.change = withThreads({ [caret]: "2026-12-27T18:09:00Z" });
      await readAgain(page, "/api/documents/documents-pass");
      await expect(news).toHaveText("New answer about a passage");
      await reloaded(page);
      await expect(news).toHaveText("New answer about a passage");
      await expect(button).toHaveAccessibleDescription("New answer about a passage");
      await passageAt(page, caret).click();
      await expect(news).toBeHidden();
      await expect(page.locator("#side-quote")).toContainText("Every branch opens and closes");
      await expect(page.locator("#thread-messages li").last()).toContainText("One more thing.");
      await button.click();
      await reloaded(page);
      await expect(news).toBeHidden();

      // An answer that came while the page was closed, then, with one passage
      // selected, one in its own thread as well.
      const other = await page.locator("li.passage", { hasText: "then its state" }).getAttribute("data-address");
      reading.change = withThreads({ [caret]: "2026-12-27T18:09:00Z", [other]: "2026-12-27T18:12:00Z" });
      await reloaded(page);
      await expect(news).toHaveText("New answer about a passage");
      await expect(page.locator("#side-heard")).toContainText("then its state");
      await pick(page.locator("li.passage", { hasText: "then its size" }));
      await expect(news).toHaveText("New answer about another passage");
      reading.change = withThreads({ [caret]: "2026-12-27T18:13:00Z", [other]: "2026-12-27T18:12:00Z" });
      thread.messages = thread.messages.concat([{ from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:13:00Z", text: "And the last." }]);
      await readAgain(page, "/api/documents/documents-pass");
      await expect(page.locator("#side-heard")).toContainText("The Design Documents page shows the tree. Every…");
      await expect(button).toBeInViewport({ ratio: 1 });

      // Showing one thread takes that answer off the button, and the other
      // stays said, by its own passage too, until its own thread is shown.
      await passageAt(page, caret).click();
      await expect(page.locator("#thread-messages li").last()).toContainText("And the last.");
      await expect(news).toHaveText("New answer about another passage");
      await expect(passageAt(page, caret).locator(".passage-thread-mark")).toHaveText("Thread: 5 messages");
      await expect(passageAt(page, other).locator(".passage-thread-mark")).toHaveText("Thread: 2 messages New answer");
      thread.messages = [{ from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:12:00Z", text: "About the state." }];
      await button.click();
      await passageAt(page, other).click();
      await expect(page.locator("#thread-messages li")).toHaveCount(1);
      await expect(news).toBeHidden();
      await button.click();
      await reloaded(page);
      await expect(news).toBeHidden();
    });

    test("answers already there are not announced on a document first opened, and one that is not about what the button brings back is not said to be", async ({ page }) => {
      await page.clock.install();
      const reading = { change: (body) => ({ ...body, threads_unread: ["no permission"] }) };
      await changedReading(page, "documents-pass", reading);
      await openDocument(page, "documents-pass");
      const news = page.locator("#side-news");
      await expect(news).toBeHidden();
      reading.change = withThreads({ [caret]: "2026-12-27T18:01:00Z" });
      await readAgain(page, "/api/documents/documents-pass");
      await expect(passageAt(page, caret).locator(".passage-thread-mark")).toBeVisible();
      await expect(news).toBeHidden();
      await reloaded(page);
      await expect(news).toBeHidden();

      // Nothing has been opened, so the button brings back no passage.
      reading.change = withThreads({ [caret]: "2026-12-27T18:05:00Z" });
      await readAgain(page, "/api/documents/documents-pass");
      await expect(news).toHaveText("New answer about a passage");
      await expect(page.locator("#side-heard")).toContainText("The Design Documents page shows the tree.");
    });

    test("while an older text is kept, a passage with an identity still gets its Thread mark and its new answer, and one without waits for the new text", async ({ page }) => {
      await page.clock.install();
      // The caret passage has an identity and moves one place down in the new
      // text; the passage at its old place there is another one.
      const plain = "17-the-tree-page/2";
      const identified = (body, address) => ({ ...body, passages: body.passages.filter((each) => each.address !== address)
        .map((each) => ({ ...each, id: "" })).concat([{ address, agreed: false, id: "p1.1" }]) });
      const reading = { change: (body) => identified(withThreads({})(body), caret) };
      await changedReading(page, "documents-pass", reading);
      await openDocument(page, "documents-pass");
      const news = page.locator("#side-news");
      const marks = page.locator("#document-formatted .passage-thread-mark");
      await expect(marks).toHaveCount(0);

      reading.change = (body) => identified(withThreads({ [caret]: "2026-12-27T18:07:00Z", [plain]: "2026-12-27T18:05:00Z" })(
        { ...body, text: body.text.replace("The Design Documents page shows the tree.", "A new first passage.\n\nThe Design Documents page shows the tree.") }), plain);
      await readAgain(page, "/api/documents/documents-pass");
      await page.locator("#document-moved").getByRole("button", { name: "Keep reading this text" }).click();
      await expect(marks).toHaveCount(1);
      await expect(passageAt(page, caret).locator(".passage-thread-mark")).toBeVisible();
      await expect(news).toHaveText("New answer about a passage");
      await routeThread(page, { messages: [{ from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:07:00Z", text: "A caret." }], waiting: false });
      await passageAt(page, caret).click();
      await expect(news).toBeHidden();
      await page.locator("#side-switch").click();

      // The answer that could not be placed is said once the new text is shown.
      await reloaded(page);
      await expect(marks).toHaveCount(2);
      await expect(news).toBeVisible();
      await expect(page.locator("#side-heard")).toContainText("A new first passage.");
      await expect(page.locator("#side-heard")).not.toContainText("The Design Documents page shows the tree.");
    });

    test("while an older text is kept, a passage with no identity stops saying an answer is on its way when it arrives, with another panel open", async ({ page }) => {
      await page.clock.install();
      const held = await keptMessages(page);
      // The passage has an identity in neither text, and its place in the new
      // text belongs to another passage, whose own thread is not this one's.
      const reading = { moved: false };
      await changedReading(page, "documents-pass", { change: (body) => ({ ...body,
        passages: body.passages.map((each) => ({ ...each, id: "" })),
        text: reading.moved ? body.text.replace("The Design Documents page shows the tree.", "A new first passage.\n\nThe Design Documents page shows the tree.") : body.text,
        threads: reading.moved ? [{ address: caret }] : [] }) });
      await openDocument(page, "documents-pass");
      const passage = passageAt(page, caret);
      const mark = page.locator("#document-formatted .passage-mark", { hasText: "Answer on its way" });
      const news = page.locator("#side-news");
      reading.moved = true;
      await readAgain(page, "/api/documents/documents-pass");
      await page.locator("#document-moved").getByRole("button", { name: "Keep reading this text" }).click();

      await pick(passage);
      await choose(page, "Ask about this");
      await page.locator("#thread-box").fill("Why a caret?");
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(mark).toHaveCount(1);
      await hideSide(page);
      await choose(page, "What it connects to");
      await hideSide(page);
      await expect(news).toHaveText("Answer on its way");

      // Still to come, the words stay.
      await readAgain(page, "/api/documents/documents-pass");
      await expect(passage.locator(".passage-mark")).toHaveText("Thread: 1 message Answer on its way");
      await expect(news).toHaveText("Answer on its way");

      step(held.messages[0], "answered", "2026-12-28T18:02:00Z");
      held.messages.push({ from: "lead-product-manager", kind: "reply", at: "2026-12-28T18:02:00Z", text: "It is what the tree uses." });
      held.answer_on_its_way = false;
      await readAgain(page, "/api/documents/documents-pass");
      await expect(mark).toHaveCount(0);
      await expect(passage.locator(".passage-mark")).toHaveText("Thread: 2 messages New answer");
      await expect(news).toHaveText(/^New answer/);
      await expect(news).not.toContainText("on its way");
    });

    // What sets the sidebars' widths is checked in short tests, each held to a
    // shorter limit than this file's, so that none grows long again.
    const sidebarLimit = 30000;
    if (size.width < 900) {
      test("no width chosen for a sidebar applies on a phone", async ({ page }) => {
        test.setTimeout(sidebarLimit);
        await changedReading(page, "documents-pass", { change: withThreads({ [caret]: "" }) });
        await routeThread(page, { messages: [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T18:00:00Z", text: "Why a caret?" }], waiting: false });
        await openDocument(page, "documents-pass");
        const tree = page.locator("#tree-width");
        const side = page.locator("#side-width");
        await page.locator("#tree-switch").click();
        const treeWas = await widthOf(page, "#tree-box");
        await passageAt(page, caret).click();
        await expect(passageAt(page, caret)).toHaveAttribute("data-selected", "true");
        const sideWas = await widthOf(page, "#side");
        await page.evaluate(() => {
          window.localStorage.setItem("yoyo-document-tree-width", "250");
          window.localStorage.setItem("yoyo-document-conversation-width", "290");
        });
        await reloaded(page);
        await passageAt(page, caret).click();
        await expect(passageAt(page, caret)).toHaveAttribute("data-selected", "true");
        expect(await widthOf(page, "#side"), "the conversation").toBe(sideWas);
        await expect(side).toBeHidden();
        await page.locator("#side-switch").click();
        expect(await widthOf(page, "#tree-box"), "the tree").toBe(treeWas);
        await expect(tree).toBeHidden();
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), "nothing scrolls sideways").toBe(true);
      });
    } else {
      test("each sidebar's width is changed by dragging and by keyboard, and is remembered", async ({ page }) => {
        test.setTimeout(sidebarLimit);
        const { tree, side } = await besideText(page);
        await expect(tree).toHaveRole("separator");
        await expect(tree).toHaveAccessibleName("Width of the document tree");
        await expect(side).toHaveAccessibleName("Width of the conversation");
        const was = await widths(page);
        expect([was.tree, was.side]).toEqual([304, 320]);

        // By dragging, each on its own, away from its own side of the page.
        await dragEdge(page, "#tree-width", 60);
        await dragEdge(page, "#side-width", -50);
        let now = await widths(page);
        expect([now.tree, now.side]).toEqual([364, 370]);
        expect(await page.evaluate(() => window.getSelection().toString()), "a drag highlights nothing").toBe("");

        // By keyboard, and a screen reader is told.
        await tree.press("ArrowLeft");
        await side.press("ArrowLeft");
        now = await widths(page);
        expect([now.tree, now.side]).toEqual([348, 386]);
        await expect(tree).toHaveAttribute("aria-valuenow", "348");
        await expect(side).toHaveAttribute("aria-valuetext", "386 pixels wide");

        // Kept over a reload, and over hiding and showing.
        await reloaded(page);
        await passageAt(page, caret).click();
        await expect(passageAt(page, caret)).toHaveAttribute("data-selected", "true");
        now = await widths(page);
        expect([now.tree, now.side]).toEqual([348, 386]);
        for (const button of ["#tree-switch", "#side-switch"]) {
          await page.locator(button).click();
          await expect(button === "#tree-switch" ? tree : side).toBeHidden();
          await page.locator(button).click();
        }
        now = await widths(page);
        expect([now.tree, now.side]).toEqual([348, 386]);
      });

      test("each sidebar's width stops at a narrowest and a widest, and the text can still be read beside both", async ({ page }) => {
        test.setTimeout(sidebarLimit);
        await besideText(page);
        // Each stops at a narrowest and a widest, and with both at their widest
        // the text can still be read and nothing runs off the page.
        for (const [edge, id, sign] of [["#tree-width", "#tree-box", 1], ["#side-width", "#side", -1]]) {
          await dragEdge(page, edge, -900 * sign);
          const least = await widthOf(page, id);
          expect(least, id + " at its narrowest").toBeGreaterThanOrEqual(190);
          await page.locator(edge).press("Home");
          expect(await widthOf(page, id)).toBe(least);
          expect(await page.locator(id).evaluate((element) => element.scrollWidth - element.clientWidth), id + " fits its narrowest width").toBeLessThanOrEqual(0);
        }
        for (const [edge, id, sign] of [["#tree-width", "#tree-box", 1], ["#side-width", "#side", -1]]) {
          await dragEdge(page, edge, 1200 * sign);
          const most = await widthOf(page, id);
          await page.locator(edge).press("End");
          expect(await widthOf(page, id)).toBe(most);
          await expect(page.locator(edge)).toHaveAttribute("aria-valuemax", String(most));
        }
        let now = await widths(page);
        expect(now.tree, "the tree at its widest").toBeGreaterThan(268);
        expect(now.side, "the conversation at its widest").toBeGreaterThan(386);
        expect(now.text, "the text's own column").toBeGreaterThanOrEqual(320);
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), "nothing scrolls sideways").toBe(true);

        // A window made smaller takes the room from the sidebars.
        await page.setViewportSize({ width: 920, height: 850 });
        now = await widths(page);
        expect(now.text, "the text in a smaller window").toBeGreaterThan(270);
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), "nothing scrolls sideways").toBe(true);
      });
    }

    for (const scheme of ["light", "dark"]) {
      test(`the lines about the document are set apart from its text, with bold labels, in ${scheme} colours`, async ({ page }) => {
        await page.emulateMedia({ colorScheme: scheme });
        await openDocument(page, "documents-pass");
        const about = page.locator("#document-about");
        const look = (locator) => locator.evaluate((element) => {
          const style = getComputedStyle(element);
          return { family: style.fontFamily, size: parseFloat(style.fontSize), border: parseFloat(style.borderTopWidth), line: style.borderTopStyle,
            padding: parseFloat(style.paddingLeft), below: parseFloat(style.marginBottom), background: style.backgroundColor };
        });
        const body = await look(page.locator("#document-formatted p.passage").first());
        const box = await look(about);
        await openLines(page);
        expect(box.border, "a border of its own").toBeGreaterThanOrEqual(1);
        expect(box.line).toBe("solid");
        expect(box.padding).toBeGreaterThanOrEqual(8);
        expect(box.below).toBeGreaterThanOrEqual(8);
        for (const [id, label] of [["parent", "Part of:"], ["stage", "Stage:"], ["check", "Behind the code:"],
          ["passages", "Its passages:"], ["unsettled", "Unsettled in this document:"]]) {
          const line = page.locator("#document-" + id);
          const drawn = await look(line);
          expect(drawn.family, id + ": its typeface").not.toBe(body.family);
          // 14 pixels beside a text of 18, or of 16 on a narrow window
          // (docs/parts/dashboard-styles.md, The six type sizes).
          expect(drawn.size, id + ": its size").toBe(14);
          expect(drawn.size, id + ": its size against the text's").toBeLessThan(body.size);
          await expect(line.locator("strong"), id).toHaveText(label);
          expect(Number(await line.locator("strong").evaluate((element) => getComputedStyle(element).fontWeight))).toBeGreaterThanOrEqual(700);
          expect(await contrast(line), id + ": contrast").toBeGreaterThanOrEqual(4.5);
          expect(await contrast(line.locator("strong")), id + ": its label's contrast").toBeGreaterThanOrEqual(4.5);
        }
        expect(await contrast(page.locator("#document-parent a")), "the parent's link").toBeGreaterThanOrEqual(4.5);
        // The technical details and the thread's status line keep their look.
        for (const id of ["#document-where", "#thread-says"]) {
          const note = await look(page.locator(id));
          expect(note.family, id).toBe(body.family);
          expect(note.size, id).toBe(16);
          expect(note.border, id).toBe(0);
        }
        // A problem with the document's place is among the lines, and reads.
        await openDocument(page, "dashboard");
        expect(await contrast(page.locator("#document-problems li").first()), "a problem's contrast").toBeGreaterThanOrEqual(4.5);
      });
    }

    test("each document in the tree says how many are directly under it, open or closed, in the Design Documents list's numbers", async ({ page }) => {
      await openDocument(page, "documents-pass");
      if (size.width < 900) {
        await page.getByRole("button", { name: "Show the document tree" }).click();
      }
      const tree = page.locator("#tree");
      const head = (title) => tree.locator(".tree-entry-head", { has: page.getByRole("link", { name: title, exact: true, includeHidden: true }) });
      const said = {
        "Yoyodyne": "2 documents directly under it", "Dashboard": "2 documents directly under it",
        "One pass over the whole document set": "1 document directly under it", "Product brief": "1 document directly under it",
        "How the tree page draws a branch": "", "Working on yoyo itself": "", "The merge queue": "", "Sample goals": "",
      };
      for (const title of Object.keys(said)) {
        await expect(head(title), title).toHaveCount(1);
        const [short, whole] = await head(title).locator(".tree-counts > span").allTextContents();
        if (said[title]) {
          expect(whole, title).toContain(said[title] + "; ");
          expect(short, title).toMatch(new RegExp("^" + parseInt(said[title], 10) + " under it, \\d+ unsettled in all$"));
        } else {
          expect(whole, title).not.toContain("directly under it");
          expect(short, title).toMatch(/^\d+ unsettled$/);
        }
        // The two forms give one number of unsettled things.
        expect(whole.includes("nothing unsettled") ? "0" : /(\d+) unsettled here and below$/.exec(whole)[1], title).toBe(/(\d+) unsettled/.exec(short)[1]);
      }
      // Open, then closed, with the unsettled count wholly in the window
      // beside it and not over it.
      const dashboard = head("Dashboard");
      for (const expanded of ["true", "false"]) {
        await expect(dashboard.locator("button.tree-caret")).toHaveAttribute("aria-expanded", expanded);
        await expect(dashboard.locator(".tree-counts > span").first()).toHaveText("2 under it, 5 unsettled in all");
        await expect(dashboard.locator(".tree-counts > span").first()).toBeInViewport({ ratio: 1 });
        const inside = await dashboard.evaluate((element) => element.scrollWidth <= element.clientWidth);
        expect(inside, "the line fits its column").toBe(true);
        await dashboard.locator("button.tree-caret").click();
      }

      // The Design Documents list says the same of every document.
      await openSample(page, "documents", "/documents");
      const list = page.locator("#documents-tree");
      for (let closed = list.locator('button.tree-caret[aria-expanded="false"]'); await closed.count() > 0;) {
        await closed.first().click();
      }
      for (const title of Object.keys(said)) {
        const entry = list.locator(".document-entry", { has: page.getByRole("link", { name: title, exact: true }) });
        await expect(entry, title).toHaveCount(1);
        await expect(entry.locator(".tree-count"), title).toHaveCount(said[title] ? 1 : 0);
        if (said[title]) {
          await expect(entry.locator(".tree-counts > span"), title).toHaveText([parseInt(said[title], 10) + " under it", said[title]]);
        }
      }
    });

    test("a document with nothing unsettled of its own and something below says both, and the sentence behind a count shows by pointer and by keyboard", async ({ page }) => {
      await settledOverview(page);
      await openDocument(page, "overview");
      await expect(page.locator("#document-unsettled")).toHaveText("Unsettled in this document: nothing.");
      if (size.width < 900) {
        await page.locator("#tree-switch").click();
      }
      const tree = page.locator("#tree");
      const count = tree.locator(".tree-entry-head", { has: page.getByRole("link", { name: "Yoyodyne", exact: true }) }).locator(".tree-counts");
      const whole = count.locator(".tree-heard");
      await expect(count.locator("span").first()).toHaveText("2 under it, 5 unsettled in all");
      const drawn = () => whole.evaluate((element) => element.getBoundingClientRect().height > 10 && getComputedStyle(element).clipPath === "none");
      expect(await drawn(), "until it is asked for").toBe(false);
      await count.hover();
      await expect(whole).toHaveText("you are reading this; 2 documents directly under it; 5 unsettled here and below");
      expect(await drawn(), "by pointer").toBe(true);
      await expect(whole).toBeInViewport({ ratio: 1 });
      await page.mouse.move(0, 0);
      expect(await drawn()).toBe(false);
      await tree.getByRole("link", { name: "Yoyodyne", exact: true }).focus();
      await page.keyboard.press("Tab");
      await expect(count).toBeFocused();
      expect(await drawn(), "by keyboard").toBe(true);

      // Both counts take no more lines than the name does with one of them,
      // measured without the word for how much is built.
      for (let closed = tree.locator('button.tree-caret[aria-expanded="false"]'); await closed.count() > 0;) {
        await closed.first().click();
      }
      const lines = await tree.locator(".tree-entry-says:has(.tree-counts)").evaluateAll((all) => all.map((says) => {
        says.querySelectorAll(".state-word").forEach((mark) => { mark.hidden = true; });
        const few = says.querySelector(".tree-counts > span");
        const words = few.textContent;
        const tall = (shown) => { few.textContent = shown; return says.getBoundingClientRect().height; };
        const [least, both] = [Math.min(...words.split(", ").map(tall)), tall(words)];
        return { name: says.querySelector(".tree-name").textContent, least, both, wide: says.clientWidth };
      }));
      expect(lines.length).toBe(8);
      expect(lines.filter((line) => line.both > line.least), JSON.stringify(lines)).toEqual([]);
    });

    test("a highlight over several passages is quoted whole, sent with the question to the passage it starts in, and her answer appears beside it", async ({ page }) => {
      await openDocument(page, "documents-pass");
      const thread = { messages: [], waiting: false };
      await routeThread(page, thread);
      const posted = [];
      await page.route("**/api/acts/**", async (route) => {
        posted.push({ path: new URL(route.request().url()).pathname, body: JSON.parse(route.request().postData()) });
        thread.messages = [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T21:00:00Z", text: "Why both?", highlight: posted[0].body.passage.highlight }];
        thread.waiting = true;
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ person: "mason", done: "sent your question to the Lead Product Manager's conversation; it decides nothing" }) });
      });
      const words = await dragHighlight(page, "caret.", "built first");
      expect(words).toContain("caret.");
      expect(words).toContain("What a line shows");
      expect(words).toContain("built first");
      await page.getByRole("menuitem", { name: "Ask about this" }).click();
      await expect(page.locator("#thread-box")).toBeFocused();
      await expect(page.locator("#thread-highlight-words")).toHaveText("“" + words + "”");
      await expect(page.locator("#side-quote")).toContainText("Every branch opens and closes with a caret.");

      await page.locator("#thread-box").fill("Why both?");
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(page.locator("#thread-kept")).toHaveText("Sent as mason: sent your question to the Lead Product Manager's conversation; it decides nothing.");
      expect(posted).toEqual([{
        path: "/api/acts/ask",
        body: { passage: { document: "documents-pass", title: "One pass over the whole document set", revision: "16", address: "17-the-tree-page/1",
          heading: "One pass over the whole document set > 17. The tree page", text: "The Design Documents page shows the tree. Every branch opens and closes with a caret.",
          highlight: words },
          question: "Why both?" },
      }]);
      // Sent, the quote is gone from above the box, and the thread shows
      // the question with the words it was about, then her answer.
      await expect(page.locator("#thread-highlight")).toBeHidden();
      await expect(page.locator("#thread-messages li").first()).toContainText("About the words you highlighted: “" + words + "”");
      thread.messages.push({ from: "lead-product-manager", kind: "reply", at: "2026-12-27T21:02:00Z", text: "Both are said on the tree page." });
      thread.waiting = false;
      await expect(page.locator("#thread-messages li").last()).toContainText("Both are said on the tree page.", { timeout: 20000 });
      await expect(page.locator("#thread")).toHaveAttribute("data-for", "17-the-tree-page/1");
    });

    test("an answer in three parts shows each part as it arrives, with a moving indicator from the moment of sending until her whole answer has ended", async ({ page }) => {
      await openDocument(page, "documents-pass");
      const thread = { messages: [], waiting: false };
      await routeThread(page, thread);
      // The ask is held until the test lets it go, so the indicator is seen
      // before her conversation has the message.
      let letGo;
      const held = new Promise((resolve) => { letGo = resolve; });
      await page.route("**/api/acts/ask", async (route) => {
        await held;
        thread.messages = [{ from: "you", kind: "question", revision: "16", at: "2026-12-27T21:18:30Z", text: "Why a caret?" }];
        thread.waiting = true;
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ person: "mason", done: "sent your question to the Lead Product Manager's conversation; it decides nothing" }) });
      });
      await pick(page.locator("p.passage", { hasText: "Every branch opens and closes" }));
      await choose(page, "Ask about this");
      const indicator = page.locator("#thread-answering");
      await expect(page.locator("#thread")).toHaveAttribute("data-state", "empty");
      await expect(indicator).toBeHidden();

      await page.locator("#thread-box").fill("Why a caret?");
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(indicator).toBeVisible();
      await expect(indicator).toContainText("Sending your message to the Lead Product Manager");
      const spinner = indicator.locator(".thread-spinner");
      await expect(spinner).toBeVisible();
      expect(await spinner.evaluate((element) => getComputedStyle(element).animationName)).toBe("thread-spin");

      letGo();
      await expect(page.locator("#thread-messages li")).toHaveCount(1);
      await expect(indicator).toContainText("The Lead Product Manager is answering.");

      // Three parts, with her reading the repository between them; each is
      // shown as it arrives, in order, and the indicator stays on through the
      // last, because her turn has not ended.
      const parts = ["Let me read the tree page's design first.", "The design says the tree uses a caret.", "So a caret it is; nothing waits on you."];
      for (const [index, words] of parts.entries()) {
        thread.messages.push({ from: "lead-product-manager", kind: "reply", at: `2026-12-27T21:18:${34 + index * 8}Z`, text: words });
        await expect(page.locator("#thread-messages li")).toHaveCount(index + 2, { timeout: 10000 });
        await expect(page.locator("#thread-messages li").last()).toContainText(words);
        await expect(indicator).toBeVisible();
        await expect(page.locator("#thread-says")).toContainText("Her answer to your last message is still to come");
      }
      await expect(page.locator("#thread-messages li .thread-said")).toHaveText(["Why a caret?"].concat(parts));

      // Her whole turn ends: the indicator goes, and the thread is no longer
      // said to be waiting.
      thread.waiting = false;
      await expect(indicator).toBeHidden({ timeout: 10000 });
      await expect(page.locator("#thread-says")).toHaveText("4 messages about this passage, from the Lead Product Manager's conversation, newest last.");
    });

    test("a message the dashboard has kept is in the thread after a refresh, with the indicator, until her conversation has answered it", async ({ page }) => {
      await openDocument(page, "documents-pass");
      const sent = { from: "you", kind: "question", revision: "16", at: "2026-12-27T21:18:30Z", text: "Why a caret?",
        id: "page-1", accepted_at: "2026-12-27T21:18:30Z", step: "on-its-way", step_at: "2026-12-27T21:18:30Z" };
      const thread = { messages: [sent], waiting: false };
      await routeThread(page, thread);
      await page.reload();
      await pick(page.locator("p.passage", { hasText: "Every branch opens and closes" }));
      await choose(page, "Ask about this");
      const indicator = page.locator("#thread-answering");
      await expect(page.locator("#thread-messages li .thread-said")).toHaveText(["Why a caret?"]);
      await expect(indicator).toContainText("Your message is on its way to the Lead Product Manager's conversation.");

      // Nothing is pressed from here on: the thread reads itself again.
      sent.step = "being-answered";
      thread.waiting = true;
      await expect(indicator).toContainText("The Lead Product Manager is answering.", { timeout: 10000 });
      thread.messages.push({ from: "lead-product-manager", kind: "reply", at: "2026-12-27T21:19:00Z", text: "It is what the tree uses." });
      sent.step = "answered";
      thread.waiting = false;
      await expect(indicator).toBeHidden({ timeout: 10000 });
      await expect(page.locator("#thread-messages li .thread-said")).toHaveText(["Why a caret?", "It is what the tree uses."]);
    });

    test("a question and an edit sent and then reloaded, before either is recorded, are each still in the thread with their step and its time", async ({ page }) => {
      await inDecember2026(page);
      const held = await keptMessages(page);
      await openDocument(page, "documents-pass");
      const mine = page.locator("#thread-messages li[data-from=you]");
      const says = page.locator("#thread-says");
      await pick(passageAt(page, caret));
      await choose(page, "Ask about this");
      await expect(says).toContainText("Nothing has been said about this passage yet.");
      await page.locator("#thread-box").fill("Why a caret?");
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(mine).toHaveCount(1);
      await reloaded(page);
      await passageAt(page, caret).click();
      await expect(mine).toContainText("Why a caret?");
      await expect(mine.locator(".thread-step")).toHaveText("On its way since 10:00 PST");
      await expect(says).toContainText("1 message about this passage");
      await expect(says).not.toContainText("Nothing has been said");
      expect(await contrast(mine.locator(".state-word")), "the step's word").toBeGreaterThanOrEqual(4.5);
      expect(await contrast(mine.locator(".thread-step")), "the step's time").toBeGreaterThanOrEqual(4.5);

      await hideSide(page);
      held.messages = [];
      held.answer_on_its_way = false;
      await reloaded(page);
      await pick(passageAt(page, caret));
      await choose(page, "Suggest an edit");
      await page.locator(".passage-editor textarea").first().fill("Every branch opens with a button.");
      await page.locator(".passage-editor textarea").nth(1).fill("Buttons are found.");
      await page.getByRole("button", { name: "Submit the edit" }).click();
      await expect(mine).toHaveCount(1);
      await reloaded(page);
      await passageAt(page, caret).click();
      await expect(mine).toContainText("The passage as you would have it: Every branch opens with a button.");
      await expect(mine).toContainText("What you mean by it: Buttons are found.");
      await expect(mine.locator(".thread-step")).toHaveText("On its way since 10:00 PST");
      await expect(says).not.toContainText("Nothing has been said");

      // The other steps, each a word in its own colour with its own time.
      const colours = new Set();
      for (const [name, words] of [["on-its-way", "On its way since 10:03 PST"], ["being-answered", "Being answered since 10:03 PST"], ["answered", "Answered 10:03 PST"],
        ["not-sent", "Not sent 10:03 PST"], ["not-known-if-sent", "Not known if sent 10:03 PST"], ["not-answered", "Not answered 10:03 PST"]]) {
        step(held.messages[0], name, "2026-12-28T18:03:00Z");
        await reloaded(page);
        await passageAt(page, caret).click();
        await expect(mine.locator(".thread-step")).toHaveText(words);
        await expect(says).not.toContainText("Nothing has been said");
        colours.add(await mine.locator(".state-word").evaluate((word) => getComputedStyle(word).color));
      }
      expect(colours.size, "amber, blue, green and red").toBe(4);
    });

    test("Answer on its way is said beside the passage and on the button of a hidden conversation while one is, and goes when it arrives", async ({ page }) => {
      await page.clock.install();
      const held = await keptMessages(page);
      await openDocument(page, "documents-pass");
      const passage = passageAt(page, caret);
      const mark = page.locator("#document-formatted .passage-mark", { hasText: "Answer on its way" });
      const news = page.locator("#side-news");
      const button = page.locator("#side-switch");
      await expect(mark).toHaveCount(0);
      await pick(passage);
      await choose(page, "Ask about this");
      await page.locator("#thread-box").fill("Why a caret?");
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(page.locator("#thread-messages li")).toHaveCount(1);
      await expect(news).toBeHidden();
      await button.click();
      await expect(news).toHaveText("Answer on its way");
      await expect(button).toHaveAccessibleDescription("Answer on its way");
      await expect(button).toBeInViewport({ ratio: 1 });
      await expect(page.locator("#side-heard")).toContainText("An answer is on its way about");
      await expect(mark).toHaveCount(1);
      await expect(passage.locator(".passage-mark")).toHaveText("Thread: 1 message Answer on its way");
      expect(await contrast(mark), "the mark's words").toBeGreaterThanOrEqual(4.5);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), "nothing scrolls sideways").toBe(true);

      // After a reload with the conversation hidden, the document's own reading
      // says so, and is asked for every 10 seconds rather than every 30.
      await reloaded(page);
      await expect(mark).toHaveCount(1);
      await expect(news).toHaveText("Answer on its way");
      let read = 0;
      page.on("request", (request) => { read += new URL(request.url()).pathname === "/api/documents/documents-pass" ? 1 : 0; });
      await page.clock.runFor(10500);
      await expect.poll(() => read, "readings of the document in 10 seconds").toBe(1);

      step(held.messages[0], "answered", "2026-12-28T18:02:00Z");
      held.messages.push({ from: "lead-product-manager", kind: "reply", at: "2026-12-28T18:02:00Z", text: "It is what the tree uses." });
      Object.assign(held, { answer_on_its_way: false, replied: "2026-12-28T18:02:00Z" });
      await readAgain(page, "/api/documents/documents-pass");
      await expect(mark).toHaveCount(0);
      await expect(passage.locator(".passage-mark")).toHaveText("Thread: 2 messages New answer");
      await expect(news).toHaveText("New answer about a passage");
      await passage.click();
      await expect(news).toBeHidden();
      await expect(passage.locator(".passage-mark")).toHaveText("Thread: 2 messages");
    });

    test("a message that failed is still there after a reload with why and what to do next, and its button puts the words back and never over words already written", async ({ page }) => {
      const held = await keptMessages(page);
      const failed = step({ from: "you", kind: "question", revision: "16", at: "2026-12-28T18:00:00Z", id: "page-a", text: "Why a caret?", highlight: "with a caret" },
        "not-sent", "2026-12-28T18:03:00Z", "No dashboard was running to send it for a day.");
      held.messages = [failed];
      await openDocument(page, "documents-pass");
      const mine = page.locator("#thread-messages li[data-from=you]");
      const message = page.locator("#thread-box");
      const kept = page.locator("#thread-kept");
      const back = mine.getByRole("button", { name: "Put these words back in the box" });
      await reloaded(page);
      await passageAt(page, caret).click();
      await expect(mine).toContainText("Why: No dashboard was running to send it for a day.");
      await expect(mine).toContainText("This was not sent. Send it again when you are ready.");
      await expect(page.locator("#thread-answering")).toBeHidden();

      await message.fill("Half a question");
      await back.click();
      await expect(message).toHaveValue("Half a question");
      await expect(page.locator("#thread-highlight")).toBeHidden();
      await expect(kept).toContainText("Words are already in the box, so they were left as they are.");
      await message.fill("");
      await back.click();
      await expect(message).toHaveValue("Why a caret?");
      await expect(message).toBeFocused();
      await expect(message).toBeInViewport({ ratio: 1 });
      await expect(page.locator("#thread-highlight-words")).toHaveText("“with a caret”");
      expect(held.posted, "nothing is sent until Send").toEqual([]);
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(message).toHaveValue("");
      expect([held.posted[0].question, held.posted[0].passage.highlight, held.posted[0].passage.replaces]).toEqual(["Why a caret?", "with a caret", "page-a"]);

      // An edit goes back into its editor, the same way.
      held.messages = [step({ from: "you", kind: "edit", revision: "15", at: "2026-12-28T18:00:00Z", id: "page-b", text: "Every branch opens with a button.", change: "it changes.", meaning: "Buttons are found." },
        "not-known-if-sent", "2026-12-28T18:03:00Z", "the log is missing")];
      await reloaded(page);
      await passageAt(page, caret).click();
      const editBack = mine.getByRole("button", { name: "Put this edit back in the editor" });
      const boxes = page.locator(".passage-editor textarea");
      await expect(mine).toContainText("It is not known whether this reached the Lead Product Manager's conversation. `yoyo chat` shows her conversation. Send it again if it is not there.");
      await hideSide(page);
      await choose(page, "Suggest an edit");
      await boxes.first().fill("An edit of my own.");
      await page.getByRole("button", { name: "Ask about this edit" }).click();
      await editBack.click();
      await expect(kept).toContainText("You already have an edit of this passage that is not sent, so it was left as it is.");
      await expect(boxes.first()).toHaveValue("An edit of my own.");
      await hideSide(page);
      await page.getByRole("button", { name: "Cancel the edit" }).click();
      await choose(page, "Ask about this");
      await editBack.click();
      await expect(boxes.first()).toBeVisible();
      await expect(boxes.first()).toHaveValue("Every branch opens with a button.");
      await expect(boxes.nth(1)).toHaveValue("Buttons are found.");
      await expect(page.locator(".passage-editor .note")).toContainText("It was written against revision 15");
      expect(held.posted).toHaveLength(1);
      await page.getByRole("button", { name: "Submit the edit" }).click();
      await expect.poll(() => held.posted.length).toBe(2);
      expect([held.posted[1].passage.edit, held.posted[1].passage.meaning, held.posted[1].passage.replaces]).toEqual(["Every branch opens with a button.", "Buttons are found.", "page-b"]);
      await expect(kept).toHaveText("Sent as mason: sent.");

      // One that failed on its way to another role is asked again from its edit.
      held.messages = [step({ from: "you", kind: "question", revision: "16", at: "2026-12-28T18:00:00Z", id: "page-c", text: "What is the news of the edit?", to: "architect", to_title: "Architect", to_agent: "architect" },
        "not-known-if-sent", "2026-12-28T18:03:00Z", "the log is missing")];
      await reloaded(page);
      await passageAt(page, caret).click();
      await expect(mine).toContainText("whether this reached the Architect's conversation. `yoyo agent chat architect` shows that conversation.");
      await mine.getByRole("button", { name: "Ask again from What became of its edits" }).click();
      await expect(page.locator("#outcome")).toBeVisible();
    });

    test("between Send and the dashboard's answer the line above the thread says Sending, and with no answer the thread shows whether the message was sent", async ({ page }) => {
      const held = await keptMessages(page);
      await openDocument(page, "documents-pass");
      const says = page.locator("#thread-says");
      await pick(passageAt(page, caret));
      await choose(page, "Ask about this");
      await expect(says).toContainText("Nothing has been said about this passage yet.");
      let letGo;
      const waits = new Promise((resolve) => { letGo = resolve; });
      // The dashboard takes the message and goes away before it answers.
      const gone = async (route) => {
        await waits;
        held.messages = [step({ from: "you", kind: "question", revision: "16", at: "2026-12-28T18:00:00Z", id: "page-a", text: "Why a caret?" }, "on-its-way", "2026-12-28T18:00:00Z")];
        await route.abort();
      };
      await page.route("**/api/acts/ask", gone);
      await page.locator("#thread-box").fill("Why a caret?");
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(says).toHaveText("Sending…");
      letGo();
      // The thread, read again, shows that it arrived, so its words and what
      // was said of them go.
      await expect(page.locator("#thread-messages li")).toHaveCount(1);
      await expect(page.locator("#thread-kept")).toHaveText("");
      await expect(page.locator("#thread-box")).toHaveValue("");
      await expect(says).toContainText("1 message about this passage");
    });

    // The main page's decisions are held to the same in lost-answers.spec.js.
    test("a message about a passage whose answer is lost is said not to be known sent, and its words are kept", async ({ page }) => {
      await routeThread(page, { messages: [], waiting: false });
      await openDocument(page, "documents-pass");
      await pick(passageAt(page, caret));
      await choose(page, "Ask about this");
      const box = page.locator("#thread-box");
      const kept = page.locator("#thread-kept");
      await box.fill("Why a caret?");
      for (const lost of lostAnswers) {
        await page.route("**/api/acts/ask", lost.answer);
        const threadRead = page.waitForResponse("**/api/passage-thread?**");
        await page.getByRole("button", { name: "Send", exact: true }).click();
        await threadRead;
        await expect(kept, lost.name).toHaveText("It is not known whether this was sent. This thread shows it if it was.");
        await expect(box, lost.name).toHaveValue("Why a caret?");
        await page.unroute("**/api/acts/ask");
      }
    });

    test("a decision or a question from the list whose answer is lost is said not to be known taken, and what was written is kept", async ({ page }) => {
      await openDocument(page, "documents-pass", "documents-waiting");
      await page.getByRole("button", { name: "What waits on you: 5" }).click();
      const outcome = page.locator("#waiting-outcome");
      const goals = page.locator("#waiting .view-entry", { hasText: "document-12.1" });
      const acts = [
        { open: "Decline", send: "Decline it", words: "Not yet.", says: "It is not known whether your decision on document-12.1 was recorded." },
        { open: "Ask about it first", send: "Send the question", words: "Why a day ahead?", says: "It is not known whether your question was sent. `yoyo chat` shows the Lead Product Manager's conversation." },
      ];
      for (const act of acts) {
        await goals.getByRole("button", { name: act.open, exact: true }).click();
        await goals.getByRole("textbox").fill(act.words);
        for (const lost of lostAnswers) {
          await page.route("**/api/acts/*", lost.answer);
          const listRead = page.waitForResponse("**/api/standing");
          await goals.getByRole("button", { name: act.send, exact: true }).click();
          await listRead;
          await expect(outcome, lost.name).toContainText(act.says);
          await expect(outcome, lost.name).toContainText(lost.why);
          await expect(outcome, lost.name).not.toContainText(/nothing was|refused/i);
          await expect(goals.getByRole("textbox"), lost.name).toHaveValue(act.words);
          await page.unroute("**/api/acts/*");
        }
      }
    });

    test("what came of a question from one passage's impact panel is not said in another's", async ({ page }) => {
      await openDocument(page, "sample-goals", "documents-waiting");
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "What an edit would affect");
      const question = page.locator("#impact-asks > .view-entry");
      await question.getByRole("button", { name: "Talk it through first" }).click();
      await question.getByRole("textbox").fill("How often does that happen?");
      let held;
      await page.route("**/api/acts/ask", (route) => { held = route; });
      await question.getByRole("button", { name: "Send the question" }).click();
      await expect(page.locator("#impact-kept")).toHaveText("Sending…");
      await hideSide(page);
      await pick(page.locator("#document-formatted .passage").first());
      await choose(page, "What an edit would affect");
      await expect(page.locator("#impact")).toBeVisible();
      await expect.poll(() => Boolean(held)).toBe(true);
      await held.fulfill({ status: 403, json: { error: "the shared token may not ask" } });
      // The result is on the page, in the list of what waits on the owner.
      await expect(page.locator("#waiting-outcome")).toHaveText("Refused, so nothing was done: the shared token may not ask");
      await expect(page.locator("#impact-kept")).toHaveText("");
    });

    test("a question about a passage from the impact panel whose answer is lost points at the passage's thread and is kept", async ({ page }) => {
      await openDocument(page, "sample-goals", "documents-waiting");
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "What an edit would affect");
      const question = page.locator("#impact-asks > .view-entry");
      await question.getByRole("button", { name: "Talk it through first" }).click();
      await question.getByRole("textbox").fill("How often does that happen?");
      for (const lost of lostAnswers) {
        await page.route("**/api/acts/ask", lost.answer);
        const threadRead = page.waitForResponse("**/api/passage-thread?**");
        await question.getByRole("button", { name: "Send the question" }).click();
        await threadRead;
        await expect(page.locator("#impact-kept"), lost.name).toHaveText("It is not known whether this was sent. This passage's thread, which Ask about this opens, shows it if it was. What you wrote is kept here.");
        await expect(question.getByRole("textbox"), lost.name).toHaveValue("How often does that happen?");
        await page.unroute("**/api/acts/ask");
      }
    });

    test("the graph has a list form with the same links, a way to each neighbour, and a way back", async ({ page }) => {
      await openDocument(page, "documents-pass");
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await pick(passage);
      await choose(page, "What it connects to");
      const graph = page.locator("#graph");
      const centre = page.locator("#graph-centre");
      const labels = page.locator("#graph-drawing .graph-label");
      const links = page.locator("#graph-list .graph-link");
      const start = "One pass over the whole document set (design), under “17. The tree page”: “The Design Documents page shows the tree. Every…”";
      await expect(centre).toHaveText("Centred on " + start + ".");
      await expect(page.locator("#graph-start")).toBeHidden();

      // The recorded contradiction, a link from its text, and the document it
      // is in, each with why it is there.
      await expect(labels).toHaveText(["contradicts →", "← supports(suggested)", "is part of →"]);
      await expect(links).toHaveCount(3);
      await expect(links.nth(0)).toContainText(start + " contradicts Dashboard (part), under “Dashboard”: “The local web page that shows what the…”.");
      await expect(links.nth(0)).toContainText("A check of the documents recorded that “Every branch opens and closes with a caret.” contradicts");
      await expect(links.nth(1)).toContainText("(a suggested link). ");
      await expect(links.nth(1)).toContainText("Nothing recorded says how the two are related");

      // Moving to the whole document reaches what its header records.
      await links.nth(2).getByRole("button").click();
      await expect(centre).toHaveText("Centred on One pass over the whole document set (design), the whole document.");
      await expect(centre).toBeFocused();
      const listed = await links.allInnerTexts();
      for (const wanted of [
        "One pass over the whole document set (design), the whole document is part of Dashboard (part), the whole document.",
        "One pass over the whole document set (design), the whole document supports Sample goals (goals), the whole document.",
        "The code in internal/readmodel/documenttree.go implements One pass over the whole document set (design), the whole document.",
        "is checked by The test in internal/readmodel/documenttree_test.go (a suggested link).",
      ]) {
        expect(listed.filter((words) => words.includes(wanted)), wanted).toHaveLength(1);
      }
      expect(await labels.count()).toBe(listed.length);
      await expect(page.locator("#graph-says")).toHaveText(listed.length + " links shown. The text of 3 documents could not be read, so links to or from them may be missing.");
      expect(await graph.innerText(), "no address is shown as a name").not.toMatch(/passage:|document:|code:|[a-z0-9-]+\/\d+\b/);

      await page.locator("#graph-filter").selectOption("implements");
      await expect(links).toHaveCount(1);
      await page.getByRole("button", { name: "Back to the passage it started from" }).click();
      await expect(centre).toHaveText("Centred on " + start + ".");
      await expect(page.locator("#graph-says")).toHaveText(/^No link of this kind is recorded\./);
      await page.locator("#graph-filter").selectOption("");

      // A link leads to the passage's own page in another branch, and the way
      // back is to the same place in the text, where no passage is chosen yet.
      await expect(links.nth(0).getByRole("link", { name: "Read it on its page" })).toHaveAttribute("href", /\/documents\/dashboard#dashboard\/2$/);
      await links.nth(0).getByRole("link", { name: "Read it on its page" }).click();
      await expect(page.locator('.passage[data-selected="true"]')).toContainText("The local web page that shows what the harness is doing.");
      await page.goBack();
      await expect(passage).toBeInViewport();
      await expect(page.locator(".passage[data-selected]")).toHaveCount(0);
      await expect(page.locator("#side")).toBeHidden();
      await pick(passage);
      await choose(page, "What it connects to");
      await expect(centre).toHaveText("Centred on " + start + ".");
      await expect(links).toHaveCount(3);
      await hideSide(page);
      await expect(passage).toBeFocused();
    });

    test("no label in the graph meets a node or another label, at first draw or after moving to any neighbour", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await pick(page.locator("p.passage", { hasText: "Links: the part" }));
      await choose(page, "What it connects to");
      const centre = page.locator("#graph-centre");
      const moves = page.locator("#graph-list .graph-link button");
      await expect(centre).toContainText("Links: the part");
      expect(await graphMeetings(page), "at first draw").toEqual([]);

      // Every neighbour, and every neighbour of the whole document too, which
      // holds links of all six kinds but one.
      const said = new Set();
      async function tryNeighbours(from, reach) {
        await reach();
        const count = await moves.count();
        expect(count, from + " has neighbours").toBeGreaterThan(1);
        for (let at = 0; at < count; at += 1) {
          await expect(moves).toHaveCount(count);
          await moves.nth(at).click();
          await expect(page.locator("#graph")).toHaveAttribute("data-state", "ready");
          expect(await graphMeetings(page), from + ", then " + await centre.innerText()).toEqual([]);
          for (const label of await page.locator("#graph-drawing .graph-label").allInnerTexts()) {
            said.add(label.replace(/[→←]|\(suggested\)/g, "").trim());
          }
          await reach();
        }
      }
      const toStart = async () => {
        if (await page.locator("#graph-start").isVisible()) {
          await page.locator("#graph-start").click();
        }
        await expect(centre).toContainText("Links: the part");
        await expect(page.locator("#graph")).toHaveAttribute("data-state", "ready");
      };
      await tryNeighbours("the passage", toStart);
      await tryNeighbours("the whole document", async () => {
        await toStart();
        await page.locator("#graph-list").getByRole("button", { name: "Move to One pass over the whole document set (design), the whole document" }).click();
        await expect(centre).toContainText("One pass over the whole document set (design), the whole document");
        await expect(page.locator("#graph")).toHaveAttribute("data-state", "ready");
      });
      expect([...said].sort()).toEqual(["contradicts", "implements", "is checked by", "is part of", "supports"]);

      // The check itself fails on a label pushed over a node.
      await page.locator("#graph-drawing .graph-label").first().evaluate((label) => { label.style.marginRight = "-60px"; label.style.marginLeft = "60px"; });
      expect((await graphMeetings(page)).length).toBeGreaterThan(0);
    });

    test("the graph stays clear at any width the sidebar is given, and comes back where it was left", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await pick(page.locator("p.passage", { hasText: "Links: the part" }));
      await choose(page, "What it connects to");
      const graph = page.locator("#graph");
      const centre = page.locator("#graph-centre");
      await expect(graph).toHaveAttribute("data-state", "ready");
      await page.locator("#graph-list").getByRole("button", { name: "Move to One pass over the whole document set (design), the whole document" }).click();
      await expect(centre).toContainText("the whole document");
      await expect(graph).toHaveAttribute("data-state", "ready");
      if (page.viewportSize().width >= 900) {
        const usual = await widthOf(page, "#side");
        for (const key of ["Home", "End"]) {
          await page.locator("#side-width").press(key);
          expect(await graphMeetings(page), key).toEqual([]);
          expect(await page.locator("#graph-drawing").evaluate((drawing) => drawing.scrollWidth - drawing.clientWidth), key).toBeLessThanOrEqual(0);
          if (key === "Home") {
            expect(await widthOf(page, "#side")).toBeLessThan(usual);
          }
        }
      }

      await hideSide(page);
      await page.locator("#side-switch").click();
      await expect(centre).toContainText("the whole document");
      await expect(page.locator("#graph-start")).toBeVisible();
      expect(await graphMeetings(page)).toEqual([]);

      // After a reload no passage is chosen, and the graph opened again is
      // centred on the passage it is opened from.
      await reloaded(page);
      await expect(page.locator("#side")).toBeHidden();
      await pick(page.locator("p.passage", { hasText: "Links: the part" }));
      await choose(page, "What it connects to");
      await expect(graph).toHaveAttribute("data-state", "ready");
      await expect(centre).toContainText("Links: the part");
      await expect(page.locator("#graph-drawing .graph-label").first()).toBeVisible();
    });

    test("a long list of links shows ten and offers the rest, and a graph that could not be read says so", async ({ page }) => {
      const node = (at) => ({ key: "document:d" + at, name: "Document " + at + " (design), the whole document", address: "/documents/d" + at });
      let answer = { status: 200, json: { commit: "8f2c4e1", unread: 0, centre: node(0),
        links: Array.from({ length: 23 }, (_, at) => ({ from: node(at + 1), says: "constrains", to: node(0), suggested: true, why: "Its text links here." })) } };
      await page.route("**/api/passage-links?*", (route) => route.fulfill(answer));
      await openDocument(page, "documents-pass");
      await pick(page.locator("p.passage", { hasText: "Every branch opens and closes" }));
      await choose(page, "What it connects to");
      await expect(page.locator("#graph-says")).toHaveText("23 links, the first 10 shown.");
      await expect(page.locator("#graph-list .graph-link")).toHaveCount(10);
      await page.getByRole("button", { name: "Show all 23 links" }).click();
      await expect(page.locator("#graph-list .graph-link")).toHaveCount(23);
      expect(await graphMeetings(page)).toEqual([]);

      answer = { status: 503, json: { error: "the target branch could not be read" } };
      await page.locator("#graph-list button").first().click();
      await expect(page.locator("#graph-says")).toContainText("could not be read: the target branch could not be read.");
      await expect(page.locator("#graph-start")).toBeVisible();
    });

    test("editing happens in place, with the change in words, what it means and who decides, and the passages around it stay on the page", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await routeThread(page, { messages: [], waiting: false });
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await passage.click();
      const around = await neighbours(page, passage);
      await choose(page, "Suggest an edit");
      const editor = page.locator(".passage-editor");
      await expect(passage).toBeHidden();
      await stayOnThePage(around);
      await expect(page.locator("h2", { hasText: "17. The tree page" })).toBeVisible();
      await expect(page.locator("h3", { hasText: "What a line shows" })).toBeVisible();
      const box = editor.locator("textarea").first();
      await expect(box).toBeFocused();
      await box.fill("The Design Documents page shows the tree. Every branch opens and closes with a button.");
      await stayOnThePage(around);
      await expect(editor.locator(".editor-change")).toHaveText("The change, in words: it takes out “caret.” and puts “button.” in its place.");
      await expect(editor).toContainText("What you mean by it");
      await expect(editor).toContainText("Who decides it");
      await expect(editor).toContainText("A rewording that changes no meaning is the Lead Product Manager's to make");
      await expect(editor).toContainText("Nothing here writes the document");

      // The thread can be opened while editing, and shows the draft she would
      // receive; on a wide window the text and the editor stay beside it.
      await editor.getByRole("button", { name: "Ask about this edit" }).click();
      await expect(page.locator("#thread-box")).toBeFocused();
      await expect(page.locator("#thread-receives")).toContainText("Your draft edit: The Design Documents page shows the tree. Every branch opens and closes with a button.");
      if (size.width >= 900) {
        await stayOnThePage(around);
        await expect(editor).toBeVisible();
      }
      await page.keyboard.press("Escape");
      await expect(box).toBeFocused();
      await stayOnThePage(around);

      await page.keyboard.press("Escape");
      await expect(editor).toHaveCount(0);
      await expect(passage).toBeVisible();
      await expect(passage).toBeFocused();
      // The draft was kept in this browser, and is back on the next edit.
      await choose(page, "Suggest an edit");
      await expect(page.locator(".passage-editor textarea").first()).toHaveValue("The Design Documents page shows the tree. Every branch opens and closes with a button.");
      await expect(page.locator(".passage-editor .note")).toHaveText("Your draft, kept in this browser, is back where you left it.");
    });

    test("submitting an edit sends it to the Lead Product Manager as your own message, with the change and what it means", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await routeThread(page, { messages: [], waiting: false });
      const posted = [];
      await page.route("**/api/acts/**", async (route) => {
        posted.push({ path: new URL(route.request().url()).pathname, body: JSON.parse(route.request().postData()) });
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ person: "mason", done: "sent your edit to the Lead Product Manager's conversation as your own message" }) });
      });
      const sent = [];
      page.on("request", (request) => sent.push(new URL(request.url()).pathname + " " + request.method()));
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await passage.click();
      await choose(page, "Suggest an edit");
      const editor = page.locator(".passage-editor");
      await editor.getByRole("button", { name: "Submit the edit" }).click();
      await expect(editor.locator(".note")).toHaveText("Nothing is changed yet, so there is nothing to submit.");
      await editor.locator("textarea").first().fill("The Design Documents page shows the tree.\nEvery branch opens with a button.");
      await editor.getByLabel("What you mean by it").fill("Buttons are what people look for.");
      await editor.getByRole("button", { name: "Submit the edit" }).click();
      await expect(page.locator("#thread")).toBeVisible();
      await expect(page.locator("#thread-kept")).toHaveText("Sent as mason: sent your edit to the Lead Product Manager's conversation as your own message.");
      await expect(page.locator(".passage-editor")).toHaveCount(0);
      expect(posted).toEqual([{
        path: "/api/acts/ask",
        body: { passage: { document: "documents-pass", title: "One pass over the whole document set", revision: "16", address: "17-the-tree-page/1",
          heading: "One pass over the whole document set > 17. The tree page", text: "The Design Documents page shows the tree. Every branch opens and closes with a caret.",
          edit: "The Design Documents page shows the tree. Every branch opens with a button.",
          change: "it takes out “and closes with a caret.” and puts “with a button.” in its place.",
          meaning: "Buttons are what people look for." } },
      }]);
      // Nothing on the page wrote anything but the ask.
      expect(sent.filter((line) => !line.endsWith(" GET") && line !== "/api/acts/ask POST")).toEqual([]);
      // A submitted edit leaves no draft behind.
      await page.keyboard.press("Escape");
      await choose(page, "Suggest an edit");
      await expect(page.locator(".passage-editor textarea").first()).toHaveValue("The Design Documents page shows the tree. Every branch opens and closes with a caret.");
    });

    test("a draft whose document has a newer revision is kept, and can be compared, reconciled or cancelled", async ({ page }) => {
      await openDocument(page, "documents-pass");
      const key = "yoyo-document-draft:17-the-tree-page/1:documents-pass";
      await page.evaluate((key) => window.localStorage.setItem(key, JSON.stringify({
        text: "Every branch opens with a button.", meaning: "Buttons are easier.", revision: "15",
        before: "Every branch opens and closes with a caret.",
      })), key);
      await page.reload();
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      const drafts = page.locator("#document-drafts");
      await expect(drafts).toBeVisible();
      await expect(drafts).toContainText("was written against revision 15; this document now holds revision 16.");
      await drafts.getByRole("button", { name: "Open it to compare, reconcile or cancel it" }).click();
      const editor = page.locator(".passage-editor");
      await expect(editor).toContainText("written against revision 15. The document now holds revision 16, and this passage reads differently.");
      await expect(editor.getByRole("button", { name: "Compare it with the new text" })).toBeFocused();
      await expect(editor.getByRole("button", { name: "Submit the edit" })).toBeHidden();
      await editor.getByRole("button", { name: "Compare it with the new text" }).click();
      await expect(editor).toContainText("When you wrote your draft, it read: Every branch opens and closes with a caret.");
      await expect(editor).toContainText("It reads now: The Design Documents page shows the tree. Every branch opens and closes with a caret.");
      await expect(editor).toContainText("Your draft: Every branch opens with a button.");
      await editor.getByRole("button", { name: "Reconcile it with the new text" }).click();
      await expect(editor.locator("textarea").first()).toHaveValue("Every branch opens with a button.");
      await expect(editor.getByLabel("What you mean by it")).toHaveValue("Buttons are easier.");
      await expect(editor.getByRole("button", { name: "Submit the edit" })).toBeVisible();
      const reconciled = JSON.parse(await page.evaluate((key) => window.localStorage.getItem(key), key));
      expect(reconciled.revision).toBe("16");
      expect(reconciled.before).toBe("The Design Documents page shows the tree. Every branch opens and closes with a caret.");

      // Cancelled, the draft is gone from this browser.
      await page.evaluate((key) => window.localStorage.setItem(key, JSON.stringify({ text: "x", revision: "15", before: "y" })), key);
      await page.reload();
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await page.locator("#document-drafts").getByRole("button", { name: "Open it to compare, reconcile or cancel it" }).click();
      await page.locator(".passage-editor").getByRole("button", { name: "Cancel the draft" }).click();
      await expect(page.locator(".passage-editor")).toHaveCount(0);
      expect(await page.evaluate((key) => window.localStorage.getItem(key), key)).toBeNull();
    });

    test("Changes lists what landed in the document since you last looked, kept in this browser, and opens each passage in place", async ({ page }) => {
      await inDecember2026(page);
      await openDocument(page, "documents-pass");
      await page.getByRole("button", { name: "Changes since you last looked" }).click();
      const changes = page.locator("#changes");
      const fresh = page.locator("#changes-new > .view-entries > .view-entry");
      await expect(changes).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#side-heading")).toHaveText("Changes since you last looked");
      // Nothing is kept yet, so every change read is listed. The one that
      // changed the header alone is not.
      await expect(page.locator("#changes-since")).toHaveText("This browser keeps no time you last looked at this document, so every change read is listed: 3.");
      await expect(fresh).toHaveCount(3);
      await expect(fresh.locator(".view-when")).toHaveText([/^Landed: Dec 6, 10:30 PST/, /^Landed: Dec 4, 11:10 PST/, /^Landed: Dec 1, 12:00 PST/]);
      await expect(fresh.nth(0)).toContainText("Revision 16, written by the architect");
      await expect(fresh.nth(0)).toContainText("Why, as it was recorded: The tree uses a caret; one step is dropped.");
      await expect(fresh.nth(0).locator(".view-what")).toHaveText([
        "A passage was reworded, under “17. The tree page”.",
        "A passage was added, under “What a line shows”.",
        "A passage was removed, under “What a line shows”.",
      ]);
      await expect(fresh.nth(0)).toContainText("Before: The Design Documents page shows the tree. Every branch opens with a button.");
      await expect(fresh.nth(0)).toContainText("After: The Design Documents page shows the tree. Every branch opens and closes with a caret.");
      await expect(fresh.nth(0)).toContainText("It read: A step no longer taken");
      await expect(fresh.nth(0)).toContainText("It is no longer in the document, so there is no passage to open.");
      await expect(fresh.nth(1).locator(".view-open")).toHaveCount(1);
      await expect(fresh.nth(1)).toContainText("It was removed later, and is no longer in the document");
      await expect(fresh.nth(2)).toContainText("The document first appears here in the history read");
      await expect(changes).not.toContainText("not shown here yet");
      // No passage was selected, so none is quoted, and nothing names a
      // passage by its address.
      await expect(page.locator("#side-quote")).toBeHidden();
      expect(await page.locator("#reader").innerText()).not.toMatch(/[a-z0-9-]+\/\d+\b/);
      if (size.width < 900) {
        await expect(page.locator("#document")).toBeHidden();
      }
      expect(await contrast(changes.locator(".view-line").first()), "entry text contrast").toBeGreaterThanOrEqual(7);
      expect(await contrast(changes.locator(".view-when").first()), "secondary text contrast").toBeGreaterThanOrEqual(4.5);

      // An entry opens the passage it changed, where it stands now.
      const state = page.locator("li.passage", { hasText: "then its state" });
      await fresh.nth(1).locator(".view-open").click();
      await expect(page.locator("#side")).toBeHidden();
      await expect(page.locator("#document")).toBeVisible();
      await expect(state).toHaveAttribute("data-selected", "true");
      await expect(state).toBeFocused();
      await expect(state).toBeInViewport();
      await expect(page.locator("#passage-note")).toContainText("from the Changes list.");

      // Marked as seen, they are earlier changes, over a reload too, and the
      // keyboard stays in the panel.
      await page.getByRole("button", { name: "Changes since you last looked" }).click();
      await page.getByRole("button", { name: "Mark these as seen" }).click();
      await expect(page.locator("#changes-since")).toContainText("as this browser keeps it: nothing has changed since then.");
      await expect(page.locator("#changes-since")).toBeFocused();
      await expect(page.locator("#changes-kept")).toHaveText("Kept in this browser only: nothing was sent.");
      await expect(page.locator("#changes-earlier-summary")).toHaveText("Earlier changes, already seen: 3");
      await expect(page.locator("#changes-seen")).toBeHidden();
      await page.reload();
      await expect(page.locator("#changes-since")).toContainText("nothing has changed since then.");

      // With an earlier change the latest one seen, only what landed after it
      // is new.
      await page.evaluate(() => window.localStorage.setItem("yoyo-document-changes-looked:documents-pass",
        JSON.stringify({ at: "2026-12-05T18:00:00Z", commit: "2c".repeat(20), landed: "2026-12-04T19:10:00Z" })));
      await page.reload();
      await expect(page.locator("#changes-since")).toHaveText("You last looked at Dec 5, 10:00 PST, as this browser keeps it: 1 change landed since then.");
      await expect(fresh.locator(".view-when")).toHaveText([/^New since you last looked: Dec 6/]);
      await expect(page.locator("#changes-earlier-summary")).toHaveText("Earlier changes, already seen: 2");
    });

    test("Changes says when there are more than it shows, when the text has moved on, and when it could not be read", async ({ page }) => {
      const holder = { change: null };
      await changedReading(page, "documents-pass", holder);
      let answer = null;
      await page.route("**/api/document-changes?*", (route) => route.fulfill(answer));
      const reading = (commit, passages) => ({ status: 200, contentType: "application/json", body: JSON.stringify({ commit, earlier: true, landings: [
        { commit: "a".repeat(40), at: "2026-12-06T18:30:00Z", revision: 17, passages },
      ] }) });
      await openDocument(page, "documents-pass");
      const button = page.getByRole("button", { name: "Changes since you last looked" });

      // At most ten changed passages are shown until the rest are asked for.
      answer = reading("8f2c4e1a9b7d3c5e6f708192a3b4c5d6e7f80912", Array.from({ length: 12 }, (_, at) => ({ what: "added", after: "Passage " + at, passage: "17-the-tree-page/1" })));
      await button.click();
      await expect(page.locator("#changes-new .view-change")).toHaveCount(10);
      await expect(page.locator("#changes-since")).toContainText("Only the document's latest 20 landed changes are read, and it has older ones.");
      await page.getByRole("button", { name: "Show all 12 changed passages" }).click();
      await expect(page.locator("#changes-new .view-change")).toHaveCount(12);
      await hideSide(page);

      // Read at a newer text than the one shown, an entry shows that text
      // before it opens its passage.
      holder.change = (body) => ({ ...body, commit: "b".repeat(40), text: body.text.replace("Every branch opens and closes with a caret.", "Every branch folds.") });
      answer = reading("b".repeat(40), [{ what: "reworded", before: "x", after: "y", passage: "17-the-tree-page/1" }]);
      await button.click();
      await expect(page.locator("#changes-since")).toContainText("The text has changed since this page read it, so these are about the new text.");
      await page.getByRole("button", { name: "Show the new text and open the passage" }).click();
      const folds = page.locator("p.passage", { hasText: "Every branch folds." });
      await expect(folds).toHaveAttribute("data-selected", "true");
      await expect(folds).toBeFocused();

      answer = { status: 503, contentType: "application/json", body: JSON.stringify({ error: "git log did not answer" }) };
      await button.click();
      await expect(page.locator("#changes")).toHaveAttribute("data-state", "error");
      await expect(page.locator("#changes-since")).toHaveText("What changed could not be read: git log did not answer. Opening this list again asks again.");
    });

    test("Conflicts lists the recorded contradictions with both passages and what is not known, and says what is not known where the header cannot be read", async ({ page }) => {
      await inDecember2026(page);
      await openDocument(page, "documents-pass");
      await page.getByRole("button", { name: "Conflicts", exact: true }).click();
      const conflicts = page.locator("#conflicts");
      await expect(conflicts.locator("h4")).toHaveText([
        "Agreed passages the product breaks: not known",
        "Documents that disagree: 2",
        "Work based on an older revision, or naming a removed passage: none found",
        "Passages not checked: not known",
      ]);
      await expect(conflicts.locator(".view-entry")).toHaveCount(2);
      const entry = conflicts.locator(".view-entry", { hasText: "Dashboard (part)" });
      await expect(entry).toHaveCount(1);
      await expect(entry).toContainText("This document and Dashboard (part)");
      await expect(entry).toContainText("This document says: “Every branch opens and closes with a caret.”");
      await expect(entry).toContainText("Dashboard (part) says: “The local web page that shows what the harness is doing.”");
      await expect(entry).toContainText("A check of the documents on Dec 7, 06:00 PST read both at commit 8f2c4e1a9b7d");
      await expect(entry).toContainText("Which of the two is meant: the check marks One pass over the whole document set (design) as the one to update");
      await expect(entry).toContainText("Who moves it next: The architect, who owns One pass over the whole document set (design)");
      await expect(conflicts).toContainText("This document's header, which names the evidence for its passages, could not be read, so which of them the product breaks and which are not checked is not known.");
      await expect(entry).toContainText("What the product does about the passage in Dashboard (part): no test, check or review is named against it.");
      await expect(entry).toContainText("Whether a test, check or review is named against the passage in One pass over the whole document set (design): its header could not be read.");
      await expect(conflicts).toContainText("None was found in what could be read. Not everything could be read: the document's header");
      await expect(entry.getByRole("link", { name: "Read the other passage in Dashboard (part)" })).toHaveAttribute("href", /documents\/dashboard#dashboard\/2$/);
      expect(await page.locator("#reader").innerText()).not.toMatch(/[a-z0-9-]+\/\d+\b/);

      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await entry.locator(".view-open").click();
      await expect(page.locator("#side")).toBeHidden();
      await expect(passage).toHaveAttribute("data-selected", "true");
      await expect(passage).toBeFocused();
      await expect(passage).toBeInViewport();

      // The other document shows the same contradiction from its side, and one
      // no check found disagreeing with another says so.
      await openDocument(page, "dashboard");
      await page.getByRole("button", { name: "Conflicts", exact: true }).click();
      await expect(entry).toContainText("This document says: “The local web page that shows what the harness is doing.”");
      await openDocument(page, "brief");
      await page.getByRole("button", { name: "Conflicts", exact: true }).click();
      await expect(conflicts.locator("h4").nth(1)).toHaveText("Documents that disagree: 0");
      await expect(conflicts).toContainText("No check has recorded this document disagreeing with another.");
      await expect(conflicts).toContainText("This document has no agreed passages, and evidence is named only for agreed ones.");
    });

    test("Conflicts says no evidence is named only for the passage that has none, and links to how the other is checked", async ({ page }) => {
      await inDecember2026(page);
      const verification = page.locator("#verification");
      const conflicts = page.locator("#conflicts");
      const none = "What the product does about the passage in Yoyodyne (overview): no test, check or review is named against it.";

      // From the side with evidence, a button opens the panel in place.
      await openDocument(page, "sample-goals");
      await page.getByRole("button", { name: "Conflicts", exact: true }).click();
      const here = conflicts.locator(".view-entry", { hasText: "This document and Yoyodyne (overview)" });
      await expect(here).toContainText(none);
      await expect(here).toContainText("Evidence is named for the passage in Sample goals (goals).");
      await expect(here).toContainText("Its state is Partly met.");
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), "nothing runs off the side").toBeLessThanOrEqual(0);
      await here.getByRole("button", { name: /^See how it is checked/ }).press("Enter");
      await expect(verification).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#side-quote")).toContainText("A neighbour can borrow a tool");
      await expect(page.locator("#verification-state")).toHaveText("This passage: Partly met");
      await expect(page.locator("li.passage[data-selected]")).toContainText("A neighbour can borrow a tool");

      // From the side without, a link opens the other document at the passage
      // with the panel open.
      await openDocument(page, "overview");
      await page.getByRole("button", { name: "Conflicts", exact: true }).click();
      const there = conflicts.locator(".view-entry", { hasText: "This document and Sample goals (goals)" });
      await expect(there).toContainText(none);
      await expect(there).toContainText("Evidence is named for the passage in Sample goals (goals). Its state is Partly met.");
      await there.getByRole("link", { name: "See how the passage in Sample goals (goals) is checked" }).click();
      await expect(page).toHaveURL(/documents\/sample-goals\?panel=verification#p1\.1$/);
      await expect(verification).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#side-quote")).toContainText("A neighbour can borrow a tool");
    });

    test("a conflict across branches of the tree says in words how the two documents are joined, from either side", async ({ page }) => {
      await inDecember2026(page);
      const joined = "Why the two were compared: One pass over the whole document set (design) says in its header that it supports Sample goals (goals).";
      for (const [id, other] of [["documents-pass", "Sample goals (goals)"], ["sample-goals", "One pass over the whole document set (design)"]]) {
        await openDocument(page, id);
        await page.getByRole("button", { name: "Conflicts", exact: true }).click();
        const entry = page.locator("#conflicts .view-entry", { hasText: "This document and " + other });
        await expect(entry).toHaveCount(1);
        await expect(entry).toContainText("This document says: “");
        await expect(entry).toContainText(other + " says: “");
        await expect(entry.getByText(joined, { exact: true })).toBeVisible();
        await expect(entry).toContainText("as the one to update because it says in its header that it supports the other");
        if (id === "documents-pass") {
          await expect(page.locator("#conflicts .view-entry", { hasText: "This document and Dashboard (part)" }))
            .toContainText("Why the two were compared: One pass over the whole document set (design) and Dashboard (part) sit one above the other in the tree.");
        }
      }
    });

    test("a conflict between two product documents says neither is marked and that the Lead Product Manager moves it next", async ({ page }) => {
      const neither = "Which of the two is meant: neither is marked as the one to update, because both are product documents, and nobody has settled it yet.";
      await changedReading(page, "brief", { change: (body) => ({ ...body, conflicts: [{
        here: "A made-up service that lends tools to neighbours", passage: "product-brief/1", other: "Sample goals (goals)", other_address: "/documents/sample-goals#goals/1",
        there: "A neighbour can borrow a tool for a week", commit: "8f2c4e1a9b7d3c5e6f708192a3b4c5d6e7f80912", at: "2026-12-07T14:00:00Z", unmarked: true,
        related: "Product brief (brief) is above Sample goals (goals) in the tree", unknown: [neither], next: "The Lead Product Manager, who owns both." }] }) });
      await openDocument(page, "brief");
      await expect(page.locator("#document-unsettled")).toContainText("1 contradiction with another document");
      await page.getByRole("button", { name: "Conflicts", exact: true }).click();
      const entry = page.locator("#conflicts .view-entry");
      await expect(entry).toHaveCount(1);
      await expect(entry.getByText(neither, { exact: true })).toBeVisible();
      await expect(entry).toContainText("Why the two were compared: Product brief (brief) is above Sample goals (goals) in the tree.");
      await expect(entry).toContainText("Who moves it next: The Lead Product Manager, who owns both.");
      await expect(entry).not.toContainText("the one marked to change");
    });

    test("a conflict with an invariant says what it is and where it is filed, with no link to a page", async ({ page }) => {
      const says = "One owner (invariant) is an active architectural invariant, which has no page of its own here. It is filed at docs/decisions/invariants/one-owner.md.";
      await changedReading(page, "documents-pass", { change: (body) => ({ ...body,
        conflicts: [{ ...body.conflicts[0], other: "One owner (invariant)", other_address: "", other_says: says }] }) });
      await openDocument(page, "documents-pass");
      await page.getByRole("button", { name: "Conflicts", exact: true }).click();
      const entry = page.locator("#conflicts .view-entry");
      await expect(entry).toHaveCount(1);
      await expect(entry.getByText(says, { exact: true })).toBeVisible();
      await expect(entry.getByRole("link")).toHaveCount(0);
    });

    test("Changes and Conflicts open and close by keyboard, with focus back where they were opened from", async ({ page }) => {
      await openDocument(page, "documents-pass");
      for (const name of ["Changes since you last looked", "Conflicts"]) {
        const button = page.getByRole("button", { name, exact: true });
        await button.focus();
        await page.keyboard.press("Enter");
        await expect(page.locator("#side-switch")).toBeFocused();
        await expect(page.locator("#side-switch")).toHaveAccessibleName("Hide the conversation");
        await page.keyboard.press("Tab");
        await page.keyboard.press("Escape");
        await expect(page.locator("#side")).toBeHidden();
        await expect(button).toBeFocused();
      }

      // Opened with a passage selected, the panel quotes it, and closing
      // goes back to it.
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await passage.click();
      await page.getByRole("button", { name: "Changes since you last looked" }).click();
      await expect(page.locator("#side-quote")).toContainText("Every branch opens and closes with a caret.");
      await expect(page.locator("#side-quote")).toBeInViewport();
      await hideSide(page);
      await expect(passage).toBeFocused();
      await expect(passage).toBeInViewport();
    });

    test("Changes keeps the focus inside it while its history is still being read, so Escape closes it", async ({ page }) => {
      let release;
      const held = new Promise((resolve) => { release = resolve; });
      await page.route("**/api/document-changes?*", async (route) => {
        await held;
        await route.continue();
      });
      await openDocument(page, "documents-pass");
      const button = page.getByRole("button", { name: "Changes since you last looked", exact: true });
      const inside = page.locator("#side:focus-within, #side-width:focus");
      for (const read of [false, true]) {
        await button.focus();
        await page.keyboard.press("Enter");
        await expect(page.locator("#changes")).toHaveAttribute("data-state", "loading");
        await page.keyboard.press("Tab");
        await expect(inside).toHaveCount(1);
        if (read) {
          release();
          await expect(page.locator("#changes")).toHaveAttribute("data-state", "ready");
          await expect(inside).toHaveCount(1);
        }
        await page.keyboard.press("Escape");
        await expect(page.locator("#side")).toBeHidden();
        await expect(button).toBeFocused();
      }
    });

    test("Conflicts keeps the focus inside it where no contradiction is recorded, so Escape closes it", async ({ page }) => {
      await openDocument(page, "brief");
      const button = page.getByRole("button", { name: "Conflicts", exact: true });
      await button.focus();
      await page.keyboard.press("Enter");
      await expect(page.locator("#conflicts")).toContainText("Documents that disagree: 0");
      await page.keyboard.press("Tab");
      await expect(page.locator("#side:focus-within, #side-width:focus")).toHaveCount(1);
      await page.keyboard.press("Escape");
      await expect(page.locator("#side")).toBeHidden();
      await expect(button).toBeFocused();
    });

    test("the impact, outcome, delivery and verification panels open and close by keyboard beside the passage they quote", async ({ page }) => {
      await openDocument(page, "documents-pass");
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      for (const panel of panels) {
        await passage.focus();
        await page.keyboard.press("Enter");
        await page.locator(".passage-actions button").press("Enter");
        for (let down = actionNames.indexOf(panel.action); down > 0; down -= 1) {
          await page.keyboard.press("ArrowDown");
        }
        await expect(page.getByRole("menuitem", { name: panel.action, exact: true })).toBeFocused();
        await page.keyboard.press("Enter");
        const area = page.locator("#" + panel.area);
        await expect(area, panel.area).toBeVisible();
        await expect(area).not.toContainText(exampleHeading);
        await expect(page.locator("#side-heading")).toHaveText(panel.heading);
        await expect(page.locator("#side-switch")).toBeFocused();
        await expect(page.locator("#side-quote")).toContainText("Every branch opens and closes with a caret.");
        await expect(page.locator("#side-quote")).toBeInViewport();
        if (size.width < 900) {
          // Below 900 pixels the panel takes the text's place.
          await expect(page.locator("#document")).toBeHidden();
        } else {
          await expect(passage).toBeInViewport();
        }
        expect(await page.locator("#reader").innerText(), panel.area).not.toMatch(/[a-z0-9-]+\/\d+\b/);
        expect(await contrast(area.locator(".view-title, .note").first()), panel.area + " text contrast").toBeGreaterThanOrEqual(7);
        expect(await contrast(area.locator(".view-line, li, .note").first()), panel.area + " secondary text contrast").toBeGreaterThanOrEqual(4.5);
        await page.keyboard.press("Tab");
        await page.keyboard.press("Escape");
        await expect(page.locator("#side")).toBeHidden();
        await expect(passage, panel.area).toBeFocused();
        await expect(passage).toBeInViewport();
        await expect(passage).toHaveAttribute("data-selected", "true");
      }
    });

    // What a change would affect, from the sample's records, in both places it
    // is said: under the editor and in the impact panel.
    const places = [
      ["the editor", "Suggest an edit", ".passage-editor .editor-affects"],
      ["the impact panel", "What an edit would affect", "#impact-affects"],
    ];
    const checksNotKnown = "It is not known whether the running product already does what the new wording says, because no evidence is named for this passage.";
    for (const [place, action, area] of places) {
      test("what an edit would affect is said from real records in " + place + ", in words and never by address", async ({ page }) => {
        // The two agreed goals sit under the line of the brief that leads to them.
        await openDocument(page, "brief");
        await pick(page.locator(".passage", { hasText: "what the service must do" }));
        await choose(page, action);
        const affects = page.locator(area);
        await expect(affects.locator("[data-state=ready]")).toHaveCount(1);
        await expect(affects.locator("p").first()).toHaveText("A change to this passage would affect 2 agreed passages.");
        await expect(affects.locator("li")).toHaveCount(2);
        await expect(affects.locator("li").first()).toHaveText(/^Agreed passage: Sample goals \(goals\), under “Goals”: “\[lend-tools\] A neighbour can borrow a tool for…”\. It sits under this passage, which leads to its document in the tree\.$/);
        await expect(affects).toContainText("No change to this document is waiting to be published, so there is none to compare with admitted work yet.");
        await expect(affects).toContainText(checksNotKnown);
        expect(await affects.innerText()).not.toMatch(/[a-z0-9-]+\/\d+\b/);
        expect(await affects.evaluate((shown) => shown.closest("[data-example]") === null), "it is no example").toBe(true);
        expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), "nothing runs off the side").toBeLessThanOrEqual(0);
        await affects.getByRole("link").first().click();
        await expect(page).toHaveURL(/\/documents\/sample-goals#goals\/1$/);
        await expect(page.locator('.passage[data-selected="true"]')).toContainText("A neighbour can borrow a tool");
      });

      test("work a waiting change overlaps, a list cut at 50, and an answer that could not be read are each said in " + place, async ({ page }) => {
        await openDocument(page, "documents-pass");
        const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
        const affects = page.locator(area);
        const again = async () => {
          await page.keyboard.press("Escape");
          await expect(affects).toBeHidden();
          await choose(page, action);
        };
        await pick(passage);
        await choose(page, action);
        await expect(affects.locator("li")).toHaveText(["Work already admitted: Draw the document tree on the Design Documents page (yoyodyne-ifd.219). " +
          "The change to this document waiting to be published overlaps it: the document names this item."]);
        await expect(affects).toContainText("the new wording says, because the document's header, which names the evidence for its passages, could not be read.");

        let answer = { status: 200, json: { commit: "abc", says: "A change to this passage would affect 57 agreed passages.",
          affects: Array.from({ length: 50 }, (_, at) => ({ name: "Agreed passage: Rule " + (at + 1), why: "It links to the section this passage is in.", address: "/documents/sample-goals#goals/1" })),
          left_out: "The first 50 are listed; 7 agreed passages left out.", notes: [checksNotKnown], waiting: [], changing: { changes: [] } } };
        await page.route("**/api/documents/documents-pass/impact?**", (route) => route.fulfill(answer));
        await again();
        await expect(affects.locator("li")).toHaveCount(50);
        await expect(affects).toContainText("The first 50 are listed; 7 agreed passages left out.");

        answer = { status: 503, json: { error: "the target branch could not be read" } };
        await again();
        await expect(affects).toHaveText("What a change to it would affect could not be read: the target branch could not be read. Opening this again asks again.");
      });
    }

    test("the impact panel shows a waiting question with its reason and what answering unblocks, and takes the answer there", async ({ page }) => {
      const acts = [];
      await page.route("**/api/acts/*", async (route) => {
        const body = route.request().postDataJSON();
        acts.push([new URL(route.request().url()).pathname.split("/").pop(), body]);
        await route.fulfill({ contentType: "application/json", body: JSON.stringify(body.verdict ? { decided: true, person: "mason", done: "declined document-12.1" } : { person: "mason", done: "asked the Lead Product Manager" }) });
      });
      await openDocument(page, "sample-goals", "documents-waiting");
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "What an edit would affect");
      const impact = page.locator("#impact");
      await expect(page.locator("#impact-waiting-says")).toHaveText("2 changes to this passage still waiting. Needing your answer, at the top of this panel: 1.");
      const asks = page.locator("#impact-asks > .view-entry");
      const waiting = page.locator("#impact-waiting > ol > .view-entry");
      await expect(asks).toHaveCount(1);
      await expect(waiting).toHaveCount(1);
      await expect(asks.nth(0).locator(".view-title")).toHaveText("Needs your answer: May a loan be shorter than a week when somebody else is waiting?");
      await expect(asks.nth(0)).toContainText("Why it is yours: it weakens or removes an agreed passage that another agreed passage, or admitted work, depends on.");
      await expect(asks.nth(0)).toContainText("What answering unblocks: The Lead Product Manager can revise the fair queue beside this passage.");
      await expect(asks.nth(0).getByRole("link", { name: "Sample goals (goals), under “Goals”: “[fair-queue] When two neighbours ask for the same…”" })).toBeVisible();
      const work = asks.nth(0).getByRole("button", { name: "Work item details are viewable from the dashboard (yoyodyne-ifd.432.1)", exact: true });
      await expect(work).toBeVisible();
      await expect(work.locator(".item-id")).toHaveText("(yoyodyne-ifd.432.1)");
      expect(await work.evaluate((button) => parseFloat(getComputedStyle(button.querySelector(".item-id")).fontSize) < parseFloat(getComputedStyle(button).fontSize)), "the number is smaller").toBe(true);
      await expect(impact).not.toContainText("Its work item");
      await expect(impact.getByRole("button", { name: /Other changes to it still waiting: 1$/ })).toHaveAttribute("aria-expanded", "true");
      await expect(impact.getByRole("button", { name: /What earlier changes to it said: 3$/ })).toBeVisible();
      await expect(impact.getByRole("button", { name: /^Show all/ })).toHaveCount(0);
      await expect(asks.nth(0)).toContainText("What would follow: The reminder goes out a day sooner.");
      await expect(waiting.nth(0)).toContainText("A change proposed by the architect");
      await expect(waiting.nth(0)).toContainText("Asks you nothing");
      await expect(waiting.nth(0).getByRole("button").filter({ visible: true })).toHaveCount(0);
      await expect(page.locator("#impact-decides")).toContainText("A rewording that changes no meaning is the Lead Product Manager's to make");

      const earlier = page.locator("#impact-earlier > ol > .view-entry");
      await expect(earlier.locator("> .view-title")).toHaveText(["Its role said what it affects", "Made before impact was recorded", "Made before impact was recorded"]);
      await expect(earlier.nth(0)).toContainText("None of the four reasons applies. The one who asked first is still offered it first.");
      await expect(earlier.nth(0)).toContainText("What would follow: Neighbours are told when a tool is due.");
      await expect(earlier.getByRole("button", { name: /^Show all/ }).filter({ visible: true })).toHaveCount(0);

      await expect(impact).not.toContainText(exampleHeading);
      await expect(impact.locator(".example-heading, [data-example]")).toHaveCount(0);
      await expect(impact).not.toHaveAttribute("data-example");
      expect(await impact.innerText()).not.toMatch(/dependent-weakened|before-impact|p\d+\.\d+|[a-z0-9-]+\/\d+\b/);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), "nothing runs off the side").toBeLessThanOrEqual(0);

      await asks.nth(0).getByRole("button", { name: "Talk it through first" }).click();
      await asks.nth(0).getByRole("textbox").fill("How often does that happen?");
      await asks.nth(0).getByRole("button", { name: "Send the question" }).click();
      await expect(page.locator("#impact-kept")).toHaveText("Asked as mason: asked the Lead Product Manager");
      await asks.nth(0).getByRole("button", { name: "Decline" }).click();
      await asks.nth(0).getByRole("textbox").fill("A week is a week.");
      await asks.nth(0).getByRole("button", { name: "Decline it" }).click();
      await expect(page.locator("#impact-kept")).toHaveText("Done as mason: declined document-12.1");
      await expect(asks.nth(0)).toContainText("It is not on the list of what waits on you now");
      await expect(asks.nth(0).getByRole("button", { name: "Approve" })).toHaveCount(0);
      expect(acts.map(([act]) => act)).toEqual(["ask", "decide"]);
      expect(acts[0][1]).toMatchObject({ question: "How often does that happen?", passage: { document: "sample-goals", revision: "3", address: "goals/1", identity: "p1.1" } });
      expect(acts[1][1]).toMatchObject({ kind: "document", id: "document-12.1", verdict: "decline", reason: "A week is a week.", digest: "sha256:0f1e2d3c" });
    });

    test("a question that needs the owner's answer is the first thing under the passage, with its buttons in view, and the notes are under it", async ({ page }) => {
      await openDocument(page, "sample-goals", "documents-waiting");
      const goal = page.locator("li.passage", { hasText: "A neighbour can borrow a tool" });
      await pick(goal);
      await choose(page, "What an edit would affect");
      const question = page.locator("#impact-asks > .view-entry");
      await expect(question.getByRole("button", { name: "Talk it through first" })).toBeVisible();
      await expect(question.locator("p").nth(0)).toHaveText("Needs your answer: May a loan be shorter than a week when somebody else is waiting?");
      await expect(question.locator("p").nth(1)).toContainText("Why it is yours: ");
      await expect(question.locator("p").nth(2)).toContainText("What answering unblocks: ");

      // Nothing drawn stands between the passage and the question.
      const above = await page.evaluate(() => {
        const quote = document.getElementById("side-quote").getBoundingClientRect().bottom;
        const title = document.querySelector("#impact-asks .view-title").getBoundingClientRect().top;
        const between = [];
        const walker = document.createTreeWalker(document.getElementById("side"), NodeFilter.SHOW_TEXT);
        for (let node = walker.nextNode(); node; node = walker.nextNode()) {
          const range = document.createRange();
          range.selectNodeContents(node);
          for (const at of node.textContent.trim() && node.parentElement.checkVisibility() ? range.getClientRects() : []) {
            if (at.top >= quote - 1 && at.bottom <= title + 1) {
              between.push(node.textContent);
            }
          }
        }
        return { between, gap: title - quote };
      });
      expect(above.between).toEqual([]);
      expect(above.gap, "the question stands straight under the passage").toBeLessThan(48);
      expect(above.gap).toBeGreaterThanOrEqual(0);
      expect(await page.locator("#side").evaluate((side) => side.scrollTop), "nothing was scrolled").toBe(0);
      await expect(question.locator(".view-title")).toBeInViewport({ ratio: 1 });
      for (const name of ["Approve", "Decline", "Talk it through first"]) {
        await expect(question.getByRole("button", { name, exact: true }), name).toBeInViewport({ ratio: 1 });
      }

      // Every note the reading holds is still in the panel, under the question,
      // and each that bears on it is named beside it with a way to it.
      const notes = ["The admitted work could not be read.", "One other document names the whole document.", "The text of 2 documents could not be read."];
      const bearing = [{ note: 0, says: "Not read: the admitted work" }, { note: 2, says: "Not read: the text of 2 documents" }];
      const says = [];
      await page.route("**/api/documents/sample-goals/impact?*", async (route) => {
        const response = await route.fetch();
        const impact = await response.json();
        says.push(impact.notes, (impact.bearing || []).map((each) => impact.notes[each.note]));
        await route.fulfill({ response, json: { ...impact, notes: impact.notes.concat(notes), bearing: impact.bearing.concat(bearing.map((each) => ({ ...each, note: each.note + impact.notes.length }))) } });
      });
      await hideSide(page);
      await choose(page, "What an edit would affect");
      await expect(question.locator(".note-way")).toHaveText(["Not read: the text of 3 documents", "The passage as it reads now: partly met", ...bearing.map((each) => each.says)]);
      expect(says[1], "the reading's own notes that bear on the question").toEqual(["The text of 3 documents could not be read, so agreed passages there may be missing.",
        "As it reads now, this passage is partly met. Of 4 pieces of evidence named for this passage, 1 passed, 3 are not checked (its latest result is older than the wording; the check was skipped; no result yet)."]);
      const under = (await box(question)).bottom;
      for (const note of says[0].concat(notes)) {
        const line = page.locator("#impact-affects p", { hasText: note });
        await expect(line).toBeVisible();
        expect((await box(line)).top, note).toBeGreaterThanOrEqual(under);
      }
      for (const line of await question.locator(".note-way").all()) {
        expect(await line.evaluate((button) => {
          const words = document.createRange();
          words.selectNodeContents(button);
          return words.getClientRects().length;
        }), "each is one line").toBe(1);
      }
      const way = question.getByRole("button", { name: bearing[1].says });
      expect((await box(way)).bottom, "named before the buttons").toBeLessThanOrEqual((await box(question.getByRole("button", { name: "Approve" }))).top);
      await way.press("Enter");
      const named = page.locator("#impact-affects p", { hasText: notes[2] });
      await expect(named).toBeFocused();
      await expect(named).toBeInViewport({ ratio: 1 });
    });

    test("a waiting change with a question stands above one with none, whichever was written first, and with no question the panel keeps its order", async ({ page }) => {
      const asks = { write_id: "document-9.1", by: "Lead Product Manager", answers: [], question: { asks: "May it?", because: "it would change what a goal admits or refuses", unblocks: "the rules" } };
      const plain = { by: "architect", answers: [] };
      let waiting = [plain, asks];
      await openDocument(page, "sample-goals");
      await page.route("**/api/documents/sample-goals/impact?*", (route) => route.fulfill({ json: { commit: "abc", says: "None.", affects: [], notes: ["A note."], waiting } }));
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "What an edit would affect");
      const entries = page.locator("#impact-asks > .view-entry, #impact-waiting > ol > .view-entry");
      await expect(entries).toHaveCount(2);
      await expect(entries.nth(0)).toContainText("Needs your answer: May it?");
      await expect(entries.nth(1)).toContainText("Asks you nothing");
      const [first, second] = [await box(entries.nth(0)), await box(entries.nth(1))];
      expect(first.bottom).toBeLessThanOrEqual(second.top);

      waiting = [plain];
      await hideSide(page);
      await choose(page, "What an edit would affect");
      await expect(entries).toHaveCount(1);
      await expect(page.locator("#impact-asks > *")).toHaveCount(0);
      await expect(page.locator("#impact h3")).toHaveText(["What a change to it would affect", /^Changes to it still waiting, and what each asks you: 1$/, "Who decides a change to it", /^What earlier changes to it said/]);
      await expect(page.locator("#impact-waiting-says")).toHaveText("1 change to this passage still waiting.");
    });

    for (const scheme of ["light", "dark"]) {
      test(`neither sidebar's button ever lies over words, in any panel or a long thread, scrolled from top to bottom at its narrowest and its widest, in ${scheme} colours`, async ({ page }) => {
        const wide = size.width >= 900;
        await page.emulateMedia({ colorScheme: scheme });
        // A low window, so that every panel has something to scroll.
        await page.setViewportSize({ width: size.width, height: 420 });
        await routeThread(page, { waiting: false, messages: Array.from({ length: 24 }, (_, at) => (at % 2
          ? { from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:01:00Z", text: "Answer " + at + ": " + "a long answer that fills its line. ".repeat(4) }
          : { from: "you", kind: "question", revision: "3", at: "2026-12-27T18:00:00Z", text: "Question " + at + "?" })) });
        await openDocument(page, "sample-goals", "documents-waiting");
        const button = page.locator("#side-switch");
        const check = async (name) => {
          for (const key of wide ? ["Home", "End"] : [""]) {
            if (key) {
              await page.locator("#side-width").press(key);
            }
            const met = await buttonMeetings(page, "side-switch", "side");
            expect(met.found, name + " " + key).toEqual([]);
            expect(met.words, name + ": words were looked at").toBeGreaterThan(0);
            if (name !== "nothing") {
              expect(met.scrolled, name + " " + key + ": it scrolls").toBeGreaterThan(0);
            }
          }
          // Still scrolled to its foot, the button takes a press.
          await button.click();
          await expect(page.locator("#side")).toBeHidden();
        };
        await button.click();
        await expect(page.locator("#nothing")).toBeVisible();
        await check("nothing");
        for (const [open, area] of [["#open-changes", "changes"], ["#open-conflicts", "conflicts"], ["#open-waiting", "waiting"]]) {
          await page.locator(open).click();
          await expect(page.locator("#" + area)).toBeVisible();
          if (area !== "conflicts") {
            await expect(page.locator("#" + area)).toHaveAttribute("data-state", "ready");
          }
          await check(area);
        }
        await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
        for (const [action, ready] of [["Ask about this", "#thread-messages li"], ["What it connects to", "#graph-list li"], ["What an edit would affect", "#impact-asks li"],
          ["What became of its edits", "#outcome-entries li"], ["Its delivery", "#delivery-groups li"], ["How it is checked", "#verification-entries li"]]) {
          await choose(page, action);
          await expect(page.locator(ready).first()).toBeVisible();
          await check(action);
        }

        // The tree's button stands in a row of its own above the tree.
        const tree = page.locator("#tree-switch");
        if (!wide) {
          await tree.click();
        }
        await expect(page.locator("#tree-box")).toBeVisible();
        for (const key of wide ? ["Home", "End"] : [""]) {
          if (key) {
            await page.locator("#tree-width").press(key);
          }
          const met = await buttonMeetings(page, "tree-switch", "tree-box");
          expect(met.found, "the tree " + key).toEqual([]);
          expect(met.words, "the tree: words were looked at").toBeGreaterThan(0);
        }
      });
    }

    test("the impact panel says a passage with no account has none, and what could not be read", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await pick(page.locator("p.passage", { hasText: "Every branch opens and closes" }));
      await choose(page, "What an edit would affect");
      await expect(page.locator("#impact-waiting-says")).toHaveText("No change to this passage that says what it affects is waiting.");
      await expect(page.locator("#impact-earlier-says")).toHaveText("This passage is not agreed. What a change affects is recorded only for an agreed passage.");
      await expect(page.locator("#impact .view-entry")).toHaveCount(0);
      await hideSide(page);
      await page.route("**/api/documents/documents-pass/*", (route) => route.fulfill({ status: 503, contentType: "application/json", body: JSON.stringify({ error: "a made-up failure" }) }));
      await choose(page, "What an edit would affect");
      await expect(page.locator("#impact-waiting-says")).toHaveText("What the changes still waiting say of it could not be read. Opening this panel again asks again.");
      await expect(page.locator("#impact-earlier-says")).toHaveText("What earlier changes said could not be read: a made-up failure. Opening this panel again asks again.");
    });

    test("each list of the impact panel shows ten rows and then all, and a question that needs an answer is never hidden", async ({ page }) => {
      const answers = (count) => Array.from({ length: count }, (_, at) => ({ name: "A work item whose title could not be read", item: "yoyodyne-a-rather-long-number-" + (at + 1), why: "It holds." }));
      const follows = Array.from({ length: 12 }, (_, at) => "Reminder " + (at + 1) + ".");
      const waitingRows = Array.from({ length: 13 }, (_, at) => ({ by: "architect", answers: [], ...(at === 11 ? { answers: answers(11), question: { asks: "May it?", because: "it would change what a goal admits or refuses", unblocks: "the rules" } } : {}) }));
      await openDocument(page, "sample-goals");
      await page.route("**/api/documents/sample-goals/impact?*", (route) => route.fulfill({ json: { commit: "abc", says: "None.", affects: [], notes: [], waiting: waitingRows, waiting_unread: true } }));
      await page.route("**/api/documents/sample-goals/outcomes?*", (route) => route.fulfill({ json: { commit: "abc", passage: "p1.1", agreed: true, not_read: 7,
        edits: Array.from({ length: 12 }, (_, at) => ({ revision: 20 - at, state: "recorded", impact_state: at ? "before-impact" : "given", ...(at ? {} : { impact: { answers: answers(11), follows } }) })) } }));
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "What an edit would affect");
      const impact = page.locator("#impact");
      const shownIn = (rows) => rows.filter({ visible: true });
      const waiting = impact.locator("#impact-waiting > ol > .view-entry");
      const earlier = impact.locator("#impact-earlier > ol > .view-entry");
      const asks = impact.locator("#impact-asks > .view-entry", { hasText: "Needs your answer: May it?" });

      await expect(page.locator("#impact-waiting-says")).toHaveText("At least 13 changes to this passage still waiting. Needing your answer, at the top of this panel: 1. Not every waiting change could be read. Opening this panel again asks again.");
      await expect(shownIn(waiting), "ten of the twelve that ask nothing").toHaveCount(10);
      await expect(asks).toBeVisible();
      await expect(shownIn(asks.locator("li"))).toHaveCount(10);
      const heading = impact.getByRole("button", { name: /Other changes to it still waiting: at least 12$/ });
      await heading.focus();
      await page.keyboard.press("Enter");
      await expect(heading).toHaveAttribute("aria-expanded", "false");
      await expect(shownIn(waiting)).toHaveCount(0);
      await expect(asks).toBeVisible();
      await heading.press("Enter");
      await expect(shownIn(waiting)).toHaveCount(10);
      await impact.getByRole("button", { name: "Show all 12 waiting changes" }).click();
      await expect(shownIn(waiting)).toHaveCount(12);

      await expect(shownIn(earlier)).toHaveCount(10);
      const lists = earlier.nth(0).locator("ul");
      await expect(shownIn(lists.nth(0).locator("li"))).toHaveCount(10);
      await expect(shownIn(lists.nth(1).locator("li"))).toHaveCount(10);
      await expect(lists.nth(0).getByRole("button").first()).toHaveText("A work item whose title could not be read (yoyodyne-a-rather-long-number-1)");
      await earlier.nth(0).getByRole("button", { name: "Show all 11 answers" }).press("Enter");
      await expect(shownIn(lists.nth(0).locator("li"))).toHaveCount(11);
      await earlier.nth(0).getByRole("button", { name: "Show all 12 things that would follow" }).click();
      await expect(shownIn(lists.nth(1).locator("li"))).toHaveCount(12);
      await impact.getByRole("button", { name: "Show all 12 earlier edits" }).click();
      await expect(shownIn(earlier)).toHaveCount(12);
      await expect(page.locator("#impact-earlier")).toBeFocused();
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), "nothing runs off the side").toBeLessThanOrEqual(0);
      await impact.getByRole("button", { name: /What earlier changes to it said: at least 12$/ }).click();
      await expect(shownIn(earlier)).toHaveCount(0);
    });

    test("the outcome panel shows a passage's recorded outcomes from its document's history, and never the example heading", async ({ page }) => {
      await inDecember2026(page);
      await openDocument(page, "sample-goals");
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "What became of its edits");
      const outcome = page.locator("#outcome");
      await expect(outcome).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#outcome-count")).toHaveText("3 edits to this passage: 1 with an outcome, 1 still open, 1 made before outcomes were kept.");
      await expect(outcome.locator(".state-word")).toHaveText(["Open, with no outcome yet", "Satisfied, with evidence", "Made before outcomes were kept"]);
      const entries = outcome.locator(".view-entry");
      await expect(entries.nth(0)).toContainText(/Who moves it next: the architect\. It has been open for 8 days.*, since Dec 20, \d\d:00 \S+\./);
      await expect(entries.nth(0)).toContainText("Before: [lend-tools] A neighbour can borrow a tool for a week.");
      await expect(entries.nth(1)).toContainText("Evidence, in the role's words: “the loan check passed for a loan of a week”. These words are as the role wrote them, and have not been checked.");
      await expect(entries.nth(1)).toContainText("Why, as it was recorded: a few days was too short");
      await expect(entries.nth(2)).toContainText("Revision 1");
      await expect(outcome).not.toContainText(exampleHeading);
      await expect(outcome).not.toHaveAttribute("data-example");
      await expect(page.locator("#side .example-heading:visible")).toHaveCount(0);
      expect(await contrast(entries.nth(0).locator(".view-title"))).toBeGreaterThanOrEqual(7);
      await hideSide(page);

      await pick(page.locator("li.passage", { hasText: "the one who asked first" }));
      await choose(page, "What became of its edits");
      await expect(outcome.locator(".state-word")).toHaveText(["New work"]);
      await expect(outcome.getByRole("button", { name: "Its work item, yoyodyne-ifd.432.1" })).toBeVisible();
      await hideSide(page);

      await openDocument(page, "documents-pass");
      await pick(page.locator("p.passage", { hasText: "Every branch opens and closes" }));
      await choose(page, "What became of its edits");
      await expect(page.locator("#outcome-count")).toHaveText("This passage is not agreed. What became of an edit is recorded only for an agreed passage.");
    });

    test("the outcome panel says every other outcome in words, what was not read, and a reading that failed", async ({ page }) => {
      const recorded = (revision, outcome, names, more) => Object.assign({ revision, at: "2026-12-01T10:00:00Z", after: "Words.", state: "recorded", outcome, names }, more);
      let status = 200;
      await openDocument(page, "sample-goals");
      await page.route("**/api/documents/sample-goals/outcomes?*", (route) => route.fulfill({ status, contentType: "application/json", body: JSON.stringify(status === 200 ? {
        commit: "8f2c4e1a9b7d3c5e6f708192a3b4c5d6e7f80912", passage: "p1.1", agreed: true, not_read: 7, edits: [
          recorded(9, "existing-work", "yoyodyne-ifd.432.1", { settled_in: 10 }), recorded(8, "replaced", "9"), recorded(7, "replaced", "p2.1"),
          recorded(6, "declined", "the list is never short"), recorded(5, "wording-only", "a spelling"), { revision: 4, at: "2026-12-01T10:00:00Z", after: "Words.", state: "not-recorded" },
        ] } : { error: "a made-up failure" }) }));
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "What became of its edits");
      await expect(page.locator("#outcome-count")).toHaveText("6 edits to this passage: 5 with an outcome, 0 still open, 1 with no outcome recorded. Only the latest 100 commits to this document were read: 7 older ones were not.");
      await expect(page.locator("#outcome .state-word")).toHaveText(["Covered by existing work", "Superseded", "Superseded", "Declined, with a reason", "Wording only", "None recorded"]);
      const entries = page.locator("#outcome-entries .view-entry");
      await expect(entries.nth(0)).toContainText("It was open until revision 10 recorded this.");
      await expect(entries.nth(1)).toContainText("Replaced by revision 9.");
      await expect(entries.nth(2)).toContainText("Replaced by the passage “[fair-queue] When two neighbours");
      await expect(entries.nth(3)).toContainText("Why it was declined: the list is never short");
      await expect(entries.nth(4)).toContainText("no work was made. a spelling");

      status = 500;
      await hideSide(page);
      await choose(page, "What became of its edits");
      await expect(page.locator("#outcome")).toHaveAttribute("data-state", "error");
      await expect(page.locator("#outcome-count")).toContainText("could not be read: a made-up failure");
    });

    test("an open edit is counted above the text, in the tree and in Changes, with who moves it next and for how long", async ({ page }) => {
      await inDecember2026(page);
      await openDocument(page, "sample-goals");
      const open = /1 edit with no outcome yet: 1 that the architect moves next, open for 8 days.*, since Dec 20, \d\d:00 \S+\./;
      await expect(page.locator("#document-unsettled")).toHaveText(new RegExp("Unsettled in this document: .*" + open.source));
      await page.getByRole("button", { name: "Changes since you last looked", exact: true }).click();
      const changes = page.locator("#changes-open");
      await expect(changes).toContainText("Edits with no outcome yet: 1");
      await expect(changes.locator(".view-entry")).toHaveCount(1);
      await expect(changes).toContainText(/Who moves it next: the architect\. It has been open for 8 days/);
      await changes.getByRole("button", { name: /^Open the passage/ }).click();
      await expect(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" })).toBeFocused();
      if (size.width < 900) {
        await page.getByRole("button", { name: "Show the document tree" }).click();
      }
      const line = page.locator("#tree .tree-entry", { has: page.locator('.tree-name[href$="/documents/sample-goals"]') }).last();
      await expect(line.locator(".tree-counts > span").first()).toHaveText("2 unsettled");
      await expect(line.locator(".tree-open .tree-whole")).toBeHidden();
      await line.getByRole("button", { name: "1 open edit" }).click();
      await expect(line.locator(".tree-open .tree-whole")).toBeVisible();
      await expect(line.locator(".tree-open .tree-whole")).toHaveText(open);
    });

    test("asking for news of an open edit sends the document, revision and passage, and says where it went", async ({ page }) => {
      const sent = [];
      await page.route("**/api/acts/ask", async (route) => {
        sent.push(route.request().postDataJSON());
        await route.fulfill({ contentType: "application/json", body: JSON.stringify({ done: "asked the architect for news in its conversation", person: "mason" }) });
      });
      await openDocument(page, "sample-goals");
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "What became of its edits");
      const button = page.getByRole("button", { name: "Ask the architect for news of this edit" });
      await button.click();
      await expect(page.locator("#outcome-entries")).toContainText("Sent as mason: asked the architect for news in its conversation.");
      await expect(button).toBeDisabled();
      expect(sent).toHaveLength(1);
      expect(sent[0].question).toBeUndefined();
      expect(sent[0].passage).toMatchObject({ document: "sample-goals", revision: "3", identity: "p1.1", news_of: 3 });
    });

    test("the verification panel says from real records whether a passage has been checked, and why not", async ({ page }) => {
      await inDecember2026(page);
      await openDocument(page, "sample-goals");
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "Its delivery");
      // The delivery panel's line leads here, for the same passage.
      await page.getByRole("button", { name: "See how it is checked" }).press("Enter");
      const area = page.locator("#verification");
      await expect(area).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#side-quote")).toContainText("A neighbour can borrow a tool");
      await expect(page.locator("#verification-state")).toHaveText("This passage: Partly met");
      await expect(page.locator("#verification-says")).toHaveText("Of 4 pieces of evidence named for this passage, 1 passed, 3 are not checked (its latest result is older than the wording; the check was skipped; no result yet).");
      await expect(page.locator("#verification-entries .state-word")).toHaveText(
        ["Passed", "Not checked: its latest result is older than the wording", "Not checked: the check was skipped", "Not checked: no result yet"]);
      const entries = page.locator("#verification-entries .view-entry");
      await expect(entries.nth(0)).toContainText("loan length. A check of the main branch: make lending-check, for the test TestALoanIsAWeek in it");
      await expect(entries.nth(0)).toContainText("The test TestALoanIsAWeek was passed as part of its check.");
      await expect(entries.nth(0)).toContainText(/Recorded Dec 21, 10:00 P[SD]T, 7 days.* ago, on the main branch, on this machine, at commit 8d8d8d8d8d8d\./);
      await expect(entries.nth(1)).toContainText("It passed, but revision 3 has changed this passage since, so that result does not count.");
      await expect(entries.nth(2)).toContainText("The forge reports it skipped, after one request to run it again: asked.");
      await expect(entries.nth(2)).toContainText("on the main branch, on the forge");
      await expect(entries.nth(2).getByRole("link", { name: "Open this check on the forge" })).toBeVisible();
      await expect(entries.nth(3)).toContainText("A judgment: Whether the notice reads clearly");
      await expect(page.locator("#verification-beside")).toContainText("Revision 2 recorded this passage as already true and gave its evidence in words: “the loan check passed for a loan of a week” Nothing checked that evidence");
      expect((await area.innerText()).match(/\d\d:\d\d(?! P[SD]T)/g)).toBeNull();
      await expect(area).not.toContainText(/verified/i);
      await expect(area).not.toContainText(exampleHeading);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), "nothing runs off the side").toBeLessThanOrEqual(0);
      await hideSide(page);

      await pick(page.locator("li.passage", { hasText: "the one who asked first" }));
      await choose(page, "How it is checked");
      await expect(page.locator("#verification-state")).toHaveText("This passage: Verified");
      await expect(page.locator("#verification-entries .state-word")).toHaveText(["Passed"]);
      await hideSide(page);
      await choose(page, "What an edit would affect");
      await expect(page.locator("#impact-affects")).toContainText("As it reads now, this passage is verified. Of 1 piece of evidence named for this passage, 1 passed.");
      await expect(page.locator("#impact-affects")).not.toContainText("It is not known whether the running product");
      await hideSide(page);
      await choose(page, "Suggest an edit");
      await expect(page.locator(".passage-editor .editor-affects")).toContainText("As it reads now, this passage is verified.");
    });

    test("the owner judges a judgment entry from the verification panel in their own words, and the state is read again", async ({ page }) => {
      await openDocument(page, "sample-goals");
      const posted = [];
      let answer = { status: 409, json: { error: "your judgment was not recorded: revision 4 has changed the passage" } };
      await page.route("**/api/acts/decide", async (route) => {
        posted.push(route.request().postDataJSON());
        await route.fulfill(answer);
      });
      let reads = 0;
      page.on("request", (request) => { reads += /sample-goals\/verification/.test(request.url()) ? 1 : 0; });
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "How it is checked");
      const judging = page.getByRole("group", { name: "Judge reads clearly" });
      const kept = page.locator("#verification-kept");
      await expect(page.locator("#verification-entries").getByRole("group")).toHaveCount(1);
      await judging.getByRole("button", { name: "It does not hold" }).press("Enter");
      const words = judging.getByLabel("Why it does not hold, in your own words");
      await expect(words).toBeFocused();
      await judging.getByRole("button", { name: "Record the judgment" }).click();
      await expect(kept).toHaveText("Nothing was recorded: say in your own words what you found.");
      expect(posted).toEqual([]);

      // A refusal says why and keeps what was written.
      await words.fill("The notice says the wrong day.");
      await judging.getByRole("button", { name: "Record the judgment" }).click();
      await expect(kept).toHaveText("Refused: your judgment was not recorded: revision 4 has changed the passage");
      await expect(words).toHaveValue("The notice says the wrong day.");
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), "nothing runs off the side").toBeLessThanOrEqual(0);

      for (const lost of lostAnswers) {
        await page.route("**/api/acts/decide", lost.answer);
        await judging.getByRole("button", { name: "Record the judgment" }).click();
        await expect(kept, lost.name).toContainText("It is not known whether this was recorded. Opening this panel again shows it if it was. " + lost.why);
        await expect(words, lost.name).toHaveValue("The notice says the wrong day.");
        await page.unroute("**/api/acts/decide", lost.answer);
      }

      // The words begun are there when the panel is drawn again.
      await page.locator("#side-switch").click();
      await choose(page, "How it is checked");
      await expect(words).toHaveValue("The notice says the wrong day.");

      const before = reads;
      answer = { json: { done: "recorded your judgment", decided: true, person: "mason", decision: "sample-goals" } };
      await judging.getByRole("button", { name: "Record the judgment" }).click();
      await expect(kept).toHaveText("Done as mason: recorded your judgment.");
      await expect(kept).toBeFocused();
      await expect.poll(() => reads).toBe(before + 1);
      const judgment = { document: "sample-goals", entry: "reads clearly", changed: 3, holds: false, words: "The notice says the wrong day." };
      expect(posted).toEqual([{ judgment }, { judgment }]);
    });

    test("the verification panel says every state and every reason in words, and calls nothing verified without a passed result", async ({ page }) => {
      await openDocument(page, "sample-goals");
      let answer;
      await page.route("**/api/documents/sample-goals/verification?*", (route) => route.fulfill(answer));
      const reading = (state, evidence, more) => ({ json: Object.assign({ commit: "8f2c4e1a9b7d3c5e6f708192a3b4c5d6e7f80912", passage: "p1.1", agreed: true, standing: { state, says: "Why it is so." }, evidence }, more) });
      const entry = (state, reason) => ({ name: "a name", what: "A check of the main branch: make race", state, reason, says: "What came of it." });
      const reasons = ["no result yet", "its latest result is older than the wording", "the check could not run", "the check was skipped", "a source could not be read", "a read was refused"];
      const area = page.locator("#verification");
      const states = page.locator("#verification-entries .state-word");
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      for (const [state, evidence, said] of [
        ["Verified", [entry("Passed")], ["Passed"]],
        ["Partly met", [entry("Passed"), entry("Failed")], ["Passed", "Failed"]],
        ["Not met", [entry("Failed")], ["Failed"]],
        ["Not checked", [], []],
        ["Not checked", reasons.map((reason) => entry("Not checked", reason)), reasons.map((reason) => "Not checked: " + reason)],
      ]) {
        answer = reading(state, evidence);
        await choose(page, "How it is checked");
        await expect(page.locator("#verification-state")).toHaveText("This passage: " + state);
        await expect(states).toHaveText(said);
        await expect(page.locator("#verification-says")).toHaveText("Why it is so.");
        expect(/verified/i.test(await area.innerText()), state).toBe(state === "Verified");
        for (const word of await area.locator(".state-word").all()) {
          expect(await contrast(word), state).toBeGreaterThanOrEqual(4.5);
        }
        expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), "nothing runs off the side").toBeLessThanOrEqual(0);
        await hideSide(page);
      }

      // A description checked and a possible conflict say what they are, and
      // neither says verified.
      answer = reading("Not checked", [], {
        description: { what: "This document against the code it describes", state: "Checked as a description only", says: "It was checked against the code and found still true.", at: "2026-12-20T18:00:00Z", commit: "abc", of: "the main branch" },
        conflicts: [{ says: "A check of the documents found that this passage may contradict Rules, which says: “A day.”", other: "Rules", address: "/documents/sample-goals#goals/2", at: "2026-12-20T18:00:00Z" }],
      });
      await choose(page, "How it is checked");
      const beside = page.locator("#verification-beside");
      await expect(beside.locator("h3")).toHaveText(["A possible conflict", "The document's own check"]);
      await expect(beside.locator(".state-word")).toHaveText(["Possible conflict", "Checked as a description only"]);
      await expect(beside).toContainText("It does not change the state above.");
      await expect(beside).toContainText("never counts toward the state above.");
      await expect(area).not.toContainText(/verified/i);
      await hideSide(page);

      for (const [next, state, words] of [
        [{ json: { commit: "abc", passage: "p1.1", agreed: false, evidence: [] } }, "empty", "This passage is not agreed. Evidence is named only for an agreed passage."],
        [{ status: 503, json: { error: "git did not answer" } }, "error", "Whether this passage has been checked could not be read: git did not answer. Opening this panel again asks again."],
      ]) {
        answer = next;
        await choose(page, "How it is checked");
        await expect(area).toHaveAttribute("data-state", state);
        await expect(page.locator("#verification-says")).toHaveText(words);
        await expect(area.locator(".state-word")).toHaveCount(0);
        await hideSide(page);
      }
    });

    test("the delivery panel lists a passage's epics, open work and landed changes from records, each saying which side recorded it", async ({ page }) => {
      await inDecember2026(page);
      await openDocument(page, "sample-goals");
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "Its delivery");
      const delivery = page.locator("#delivery");
      await expect(delivery).toHaveAttribute("data-state", "ready");
      await expect(delivery.locator("h3")).toHaveText(["Epics: 1", "Open work: 1", "Landed changes: at least 2", "Work attributed to this goal: 1", "Work naming a passage this document no longer has: 1"]);
      await expect(page.locator("#delivery-says")).toHaveText("Only the newest 1,000 merge commits were read for changes the merge queue's record does not name: 4,704 older ones were not.");
      await expect(page.locator("#delivery-checks")).toHaveText("Whether it has been checked: Partly met Of 4 pieces of evidence named for this passage, 1 passed, 3 are not checked (its latest result is older than the wording; the check was skipped; no result yet). See how it is checked");

      const open = page.locator("#delivery-open .view-entry");
      await expect(open).toContainText("Remind a neighbour the day before a tool is due (yoyodyne-lend.1)");
      await expect(open).toContainText("State: Not finished");
      await expect(open).toContainText("Recorded by the work item, at revision 2.");
      await expect(open).toContainText("Needs attention: Based on an older revision");
      await expect(open).toContainText("This work was last recorded against revision 2, and revision 3 has changed the passage's words since. The development manager moves it next");

      const landed = page.locator("#delivery-landed .view-entry");
      await expect(landed).toHaveCount(2);
      await expect(landed.filter({ hasText: "Lend a tool for a week" })).toContainText("Landed Dec 18, 09:30 PST, as commit 4d4d4d4d4d4d, from the merge queue's record.");
      await expect(landed.filter({ hasText: "Say when a tool is due back" })).toContainText("Landed Dec 21, 11:05 PST, as commit 9e9e9e9e9e9e, from the first line of its merge commit.");
      await expect(page.locator("#delivery-attributed .view-entry")).toContainText("The revision it was admitted against was not recorded.");
      await expect(page.locator("#delivery-removed .view-entry")).toContainText("Needs attention: Serves a removed passage");

      // Every item is named by its title and then its identifier, and every
      // time has its zone.
      const names = await delivery.locator(".waiting-item-open").allInnerTexts();
      expect(names.length).toBe(6);
      for (const name of names) {
        expect(name).toMatch(/^[A-Z][a-z].* \(yoyodyne-[a-z0-9.]+\)$/);
      }
      expect((await delivery.innerText()).match(/\d\d:\d\d(?! P[SD]T)/g)).toBeNull();
      expect(await delivery.innerText()).not.toMatch(/\d{4}-\d{2}-\d{2}/);
      await expect(delivery).not.toContainText(exampleHeading);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), "nothing runs off the side").toBeLessThanOrEqual(0);

      // Its heading folds a list.
      await page.getByRole("button", { name: "Landed changes: at least 2" }).click();
      await expect(landed.first()).toBeHidden();
    });

    test("an epic leads to each passage it serves, at the revision named and as it stands now", async ({ page }) => {
      await inDecember2026(page);
      await openDocument(page, "sample-goals");
      await pick(page.locator("li.passage", { hasText: "When two neighbours ask" }));
      await choose(page, "Its delivery");
      const epic = page.locator("#delivery-epics > .view-entries > .view-entry");
      await expect(epic).toContainText("Neighbours borrow and return tools (yoyodyne-lend)");
      await expect(epic.getByRole("button", { name: /^Open it at revision/ })).toHaveText(["Open it at revision 2", "Open it at revision 2", "Open it at revision 3"]);
      // The list of its passages folds under its heading, and opens again.
      const served = epic.getByRole("button", { name: "Passages its work serves, by each link recorded: 3" });
      const folded = epic.locator("ul > li");
      await expect(folded.filter({ visible: true })).toHaveCount(3);
      await served.click();
      await expect(served).toHaveAttribute("aria-expanded", "false");
      await expect(folded.filter({ visible: true })).toHaveCount(0);
      await served.click();
      await expect(served).toHaveAttribute("aria-expanded", "true");
      await expect(folded.filter({ visible: true })).toHaveCount(3);
      const borrowed = epic.locator("ul > li", { hasText: "A neighbour can borrow" }).first();
      const then = borrowed.getByRole("button", { name: "Open it at revision 2" });
      await then.press("Enter");
      await expect(then).toHaveAttribute("aria-expanded", "true");
      await expect(borrowed.locator(".waiting-item")).toHaveAttribute("data-state", "ready");
      await expect(borrowed.locator(".waiting-item")).toContainText("Revision 2, landed Dec 16, 02:00 PST:");
      await expect(borrowed.locator(".waiting-item")).toContainText("Its words have changed since.");
      await borrowed.getByRole("link", { name: "Open the passage as it stands now" }).click();
      await expect(page.locator("#side")).toBeHidden();
      await expect(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" })).toBeFocused();
      await expect(page.locator("#passage-note")).toContainText("which the epic “Neighbours borrow and return tools” serves.");
    });

    test("a link only the document still records says the work item has ended it, and carries no mark", async ({ page }) => {
      await openDocument(page, "sample-goals");
      await pick(page.locator("li.passage", { hasText: "When two neighbours ask" }));
      await choose(page, "Its delivery");
      const open = page.locator("#delivery-open .view-entry");
      await expect(open).toHaveCount(2);
      const ended = open.filter({ hasText: "Offer a tool first" });
      await expect(ended).toContainText("Recorded by the document only, for its revision 2. The work item has since recorded that it no longer serves this passage.");
      await expect(ended).toContainText("State: Not finished");
      await expect(ended).not.toContainText("Needs attention");
      const served = open.filter({ hasText: "Show who asked for a tool first" });
      await expect(served).toContainText("Recorded by the work item, at revision 2.");
      await expect(served).not.toContainText("no longer serves");
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), "nothing runs off the side").toBeLessThanOrEqual(0);
    });

    test("a delivery says what it left out, what it could not read, and that nothing is linked", async ({ page }) => {
      await openDocument(page, "sample-goals");
      const none = { commit: "8f2c4e1a9b7d3c5e6f708192a3b4c5d6e7f80912", passage: "p1.1", agreed: true, epics: [], open: [], landed: [], closed: [], attributed: [], removed: [], checks: { state: "Not checked", says: "No evidence is named for this passage yet, so nothing has been checked for it." } };
      const rows = Array.from({ length: 12 }, (_, at) => ({ id: "ex-" + at, title: "Lend tool " + at, state: "Being worked on", detail: "In review", says: "Recorded by the work item, at revision 3." }));
      let answer = { json: Object.assign({}, none, { open: rows, left_out: 7, merges_not_read: 4704, commits_not_read: 1, unread: ["the merge commits on the main branch: git was stopped"] }) };
      await page.route("**/api/documents/sample-goals/delivery?*", (route) => route.fulfill(answer));
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      await choose(page, "Its delivery");
      const says = page.locator("#delivery-says");
      await expect(says).toContainText("Only 100 work items are listed: 7 more are linked and not shown.");
      await expect(says).toContainText("Only the latest 100 commits to this document were read for the work it names: 1 older one was not.");
      await expect(says).toContainText("Only the newest 1,000 merge commits were read for changes the merge queue's record does not name: 4,704 older ones were not.");
      await expect(says).toContainText("Not everything could be read: the merge commits on the main branch: git was stopped.");
      await expect(page.getByRole("button", { name: "Open work: at least 12" })).toBeVisible();
      await expect(page.locator("#delivery-open .view-entry:visible")).toHaveCount(10);
      await expect(page.locator("#delivery-open .view-entry").first()).toContainText("State: Being worked on: In review");
      await page.getByRole("button", { name: "Show all 12 items" }).click();
      await expect(page.locator("#delivery-open .view-entry:visible")).toHaveCount(12);

      for (const [next, state, words] of [
        [{ json: none }, "empty", "No work is linked to this passage."],
        [{ json: Object.assign({}, none, { unread: ["the work items: locked"] }) }, "empty", "No work linked to this passage was found in what could be read. Not everything could be read: the work items: locked."],
        [{ json: Object.assign({}, none, { agreed: false }) }, "empty", "This passage is not agreed. Work is linked only to an agreed passage."],
        [{ status: 503, json: { error: "git did not answer" } }, "error", "The delivery of this passage could not be read: git did not answer. Opening this panel again asks again."],
      ]) {
        answer = next;
        await hideSide(page);
        await choose(page, "Its delivery");
        await expect(page.locator("#delivery")).toHaveAttribute("data-state", state);
        await expect(says).toHaveText(words);
      }
    });

    test("a delivery's counts say they are the least there are wherever a limit cut the list, and only there", async ({ page }) => {
      await openDocument(page, "sample-goals");
      const item = (id) => ({ id: id, title: "Lend a tool", state: "Not finished", says: "Recorded by the work item, at revision 3." });
      const full = { commit: "8f2c4e1a9b7d3c5e6f708192a3b4c5d6e7f80912", passage: "p1.1", agreed: true, goal: true,
        epics: [Object.assign(item("ex-epic"), { says: "", passages: [{ document: "sample-goals", passage: "p1.1", name: "A passage", revision: 3, says: "Recorded by the work item, at revision 3." }] })],
        open: Array.from({ length: 100 }, (_, at) => item("ex-" + at)), landed: [], closed: [], attributed: [], removed: [item("ex-gone")], checks: { state: "Not checked", says: "No evidence is named for this passage yet, so nothing has been checked for it." } };
      let answer;
      await page.route("**/api/documents/sample-goals/delivery?*", (route) => route.fulfill({ json: answer }));
      await pick(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" }));
      const epics = "Epics: 1", passages = "Passages its work serves, by each link recorded: 1", removed = "Work naming a passage this document no longer has: 1";
      for (const [gap, open, landed, attributed] of [
        [{ left_out: 7 }, "at least 100", "none found", "none found"],
        [{ merges_not_read: 4704 }, "100", "none found", "0"],
        [{}, "100", "0", "0"],
      ]) {
        answer = Object.assign({}, full, gap);
        await choose(page, "Its delivery");
        await expect(page.locator("#delivery-groups").locator("h3, h4")).toHaveText([epics, passages, "Open work: " + open, "Landed changes: " + landed, "Work attributed to this goal: " + attributed, removed]);
        await hideSide(page);
      }
      answer = Object.assign({}, full, { unread: ["the work items: locked"] });
      await choose(page, "Its delivery");
      await expect(page.locator("#delivery-epics h4")).toHaveText("Passages its work serves, by each link recorded: at least 1");
    });

    test("Conflicts lists work on an older revision and on a removed passage, and opens its passage", async ({ page }) => {
      await openDocument(page, "sample-goals");
      await page.getByRole("button", { name: "Conflicts", exact: true }).click();
      await expect(page.locator("#conflicts h4").nth(2)).toHaveText("Work based on an older revision, or naming a removed passage: 2");
      const flagged = page.locator("#conflicts-flagged .view-entry");
      await expect(flagged).toHaveCount(2);
      const fold = page.locator("#conflicts").getByRole("button", { name: "Work based on an older revision, or naming a removed passage: 2" });
      await fold.click();
      await expect(fold).toHaveAttribute("aria-expanded", "false");
      await expect(flagged.filter({ visible: true })).toHaveCount(0);
      await fold.click();
      await expect(fold).toHaveAttribute("aria-expanded", "true");
      await expect(flagged.filter({ visible: true })).toHaveCount(2);
      const older = flagged.filter({ hasText: "Remind a neighbour" });
      await expect(older).toContainText("last recorded against revision 2, and revision 3 has changed the passage's words since. The development manager moves it next");
      await expect(flagged.filter({ hasText: "Collect tools kept too long" })).toContainText("The Lead Product Manager moves it next, by recording that the work no longer serves the passage, or by closing the item.");
      await expect(flagged.filter({ hasText: "Collect tools kept too long" }).getByRole("button", { name: /^Open the passage/ })).toHaveCount(0);
      await older.getByRole("button", { name: /^Open the passage/ }).click();
      await expect(page.locator("#side")).toBeHidden();
      await expect(page.locator("li.passage", { hasText: "A neighbour can borrow a tool" })).toBeFocused();

      let answer = { json: { commit: "abc", flagged: [] } };
      await page.route("**/api/documents/sample-goals/delivery", (route) => route.fulfill(answer));
      await page.getByRole("button", { name: "Conflicts", exact: true }).click();
      await expect(page.locator("#conflicts h4").nth(2)).toHaveText("Work based on an older revision, or naming a removed passage: 0");
      await expect(page.locator("#conflicts h4").nth(2).getByRole("button")).toHaveCount(0);
      await expect(page.locator("#conflicts")).toContainText("No open work is linked to an older revision of a passage here, or to a passage it no longer has.");
      await hideSide(page);
      answer = { status: 503, json: { error: "the tracker is locked" } };
      await page.getByRole("button", { name: "Conflicts", exact: true }).click();
      await expect(page.locator("#conflicts")).toContainText("The work linked to this document's passages could not be read: the tracker is locked. Opening this list again asks again.");
    });

    test("what waits on you lists only the owner's, each with its reason in words, and where it comes from", async ({ page }) => {
      const sent = [];
      page.on("request", (request) => sent.push(request.url()));
      await openDocument(page, "documents-pass", "documents-waiting");
      const open = page.getByRole("button", { name: "What waits on you: 5" });
      await expect(open).toBeVisible();
      await open.click();
      const area = page.locator("#waiting");
      await expect(area).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#side-heading")).toHaveText("What waits on you");
      await expect(page.locator("#waiting-says")).toHaveText("5 things waiting on you, and on nobody else.");
      const entries = area.locator(".view-entry");
      await expect(entries).toHaveCount(5);
      for (let i = 0; i < 5; i += 1) {
        await expect(entries.nth(i).locator(".view-when")).toContainText("Waits on you: ");
        await expect(entries.nth(i)).toContainText(/Why it is yours: \S/);
      }
      // A role's entry on the line is not on it.
      await expect(page.locator("#reader")).not.toContainText("how long a tool may be kept");

      // Decisions carry approve, decline and ask; a step only a person can
      // take carries none, and says why it is yours, what ends it and the
      // whole command to type.
      await expect(area.locator(".view-entry[data-kind=decision]")).toHaveCount(3);
      for (const decision of await area.locator(".view-entry[data-kind=decision]").all()) {
        for (const act of ["Approve", "Decline", "Ask about it first"]) {
          await expect(decision.getByRole("button", { name: act, exact: true })).toBeVisible();
        }
      }
      const step = area.locator(".view-entry", { hasText: "signing-key" });
      await expect(step).toHaveAttribute("data-kind", "step");
      await expect(step).toContainText("Why it is yours: a step the work item reserves for a person.");
      await expect(step).toContainText("What ends it: take the step and record it.");
      await expect(step).toContainText("Type yoyo gate record signing-key --for yoyodyne-ifd.436.1 --by <you> --did \"<what you did>\": records that you took the step");
      await expect(step).toContainText("nothing on this page takes it, so it has no button.");
      await expect(step.getByRole("button", { name: /^(Approve|Decline|Ask about it first)$/ })).toHaveCount(0);

      // Where each comes from: a passage where its record names one, and
      // otherwise said in words, with its work item where it names one.
      await expect(area.locator(".waiting-from[data-from=passage]")).toHaveCount(3);
      await expect(area.locator(".waiting-from[data-from=none]")).toHaveCount(2);
      for (const none of await area.locator(".waiting-from[data-from=none]").all()) {
        await expect(none).toContainText("It comes from no passage");
      }
      // One whose work item names a passage opens that passage in place of the item.
      const change = area.locator(".view-entry", { hasText: "proposed" }).first();
      await expect(change.locator(".waiting-from")).toContainText("Its work item serves a passage of Sample goals, recorded at revision 2.");
      await expect(change.locator(".waiting-from a")).toHaveText(["Open the passage it serves in Sample goals", "Open Product brief"]);
      expect(await change.locator(".waiting-from a").first().evaluate((a) => new URL(a.href).pathname + new URL(a.href).hash)).toBe("/documents/sample-goals#p2.1");
      await expect(change.locator(".waiting-item-open")).toHaveCount(0);
      await expect(area.locator(".view-entry", { hasText: "directive" }).first()).toContainText("It names no work item either.");
      const goals = area.getByRole("link", { name: "Open the passage it comes from, at the start of “Goals” in Sample goals" });
      const href = new URL(await goals.evaluate((a) => a.href));
      expect(href.pathname + href.hash).toBe("/documents/sample-goals#goals/1");

      // A work item opens under its entry, read from the tracker.
      const item = step.getByRole("button", { name: "Its work item, yoyodyne-ifd.436.1" });
      await expect(item).toHaveAttribute("aria-expanded", "false");
      await item.click();
      await expect(item).toHaveAttribute("aria-expanded", "true");
      await expect(step.locator(".waiting-item")).toHaveAttribute("data-state", "ready");
      await expect(step.locator(".waiting-item .view-title")).toContainText("(yoyodyne-ifd.436.1)");
      await expect(step.locator(".waiting-item")).toContainText("Status: ");

      // No passage is named by its address, and it never carries the example heading.
      expect(await page.locator("#reader").innerText()).not.toMatch(/[a-z0-9-]+\/\d+\b/);
      await expect(area.locator(".example-heading")).toHaveCount(0);
      await expect(area).not.toContainText(exampleHeading);
      await expect(page.locator("#side .example-heading:visible")).toHaveCount(0);
      expect(await contrast(area.locator(".view-title").first()), "entry text contrast").toBeGreaterThanOrEqual(7);
      expect(await contrast(area.locator(".view-line").first()), "secondary text contrast").toBeGreaterThanOrEqual(4.5);
      if (size.width < 900) {
        await expect(page.locator("#document")).toBeHidden();
      }

      // A passage of this document opens in place, selected and focused.
      await area.getByRole("link", { name: /at the start of “17\. The tree page”/ }).click();
      await expect(page.locator("#side")).toBeHidden();
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await expect(passage).toHaveAttribute("data-selected", "true");
      await expect(passage).toBeFocused();
      await expect(passage).toBeInViewport();

      // Nothing was asked of anywhere but the dashboard, and no act was sent.
      const origin = new URL(page.url()).origin;
      expect(sent.filter((url) => new URL(url).origin !== origin)).toEqual([]);
      expect(sent.filter((url) => new URL(url).pathname.indexOf("/api/acts/") >= 0)).toEqual([]);

      // A passage of another document opens on that document's page.
      await page.getByRole("button", { name: "What waits on you: 5" }).click();
      await goals.click();
      await expect(page).toHaveURL(/\/documents\/sample-goals#goals\/1$/);
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await expect(page.locator("li.passage[data-selected=true]")).toContainText("A neighbour can borrow a tool for a week");
    });

    test("an entry of what waits on you leaves its identifier out of its heading, keeps it below to copy, and nothing in the list runs past its edge", async ({ page }) => {
      const long = "amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d";
      const chat = "chat-91253e0e070c17b0663651cc48602122";
      const found = "report-0c3e4f197af5547b8b6e699ec0a056e2";
      const stopped = "run-1b6d9a3e5c7f4082b4d6e8f0a2c4e6b8";
      const handledIn = "run-5e8c1a7d3b9f4620a1c3e5d7f9b1a3c5";
      const [first, second] = ["amendment-3f9a1c2e8b7d4a605c6e7f8091a2b3c4", "amendment-9d8c7b6a5f4e4d3c2b1a0f9e8d7c6b5a"];
      // A question a role asked, a step a report found, and a role's batch of
      // recommendations, beside the sample's own entries, each with its line
      // as the read model words it (ConcernWait.Says, OperatorAction.Says and
      // the batch in amendments.go, internal/readmodel), a step over 160
      // characters cut there.
      const question = { kind: "concern", id: "c4807.1", agent: "product-manager", role: "product-manager", conversation_id: chat, subject: "A billing page for hosted customers" };
      const finding = (key, subject, needs, found_by, recorded_in) => {
        const said = needs.length > 160 ? needs.slice(0, 160).trim() + "…" : needs;
        const command = (needs.match(/`([^`]*)`/) || [])[1];
        return { identity: "blocked:operator-action:" + key + ":", step: command ? { command, does: needs } : { does: needs }, entry: { kind: "operator-action", id: key, label: "person needed",
          ownership: { owner: "operator", remedy: "do what the finding asks", capability: "the step the finding names" },
          operator_action: { key, subject, needs, found_by, recorded_in },
          what: subject + " needs your hand: " + said + " (found by " + found_by + "; recorded in " + recorded_in + ")" } };
      };
      const resume = "yoyo triage resume " + stopped;
      const login = "log in to the forge again, then type `" + resume + "` so the stopped work goes on";
      const loginRecorded = "the handling of " + found + " recorded in " + handledIn + ", over the Developer's report from " + stopped;
      const batch = "decide " + first + " approve; " + second + " decline. The reasons: " + first + " (a change to brief): the page already says this; " + second + " (a change to sample-goals): it would admit work the goals refuse.";
      const batchRecorded = "the pass of architect-amendments at 2026-12-03 10:00 PST, which `yoyo sweeps --task architect-amendments` shows whole";
      const added = [
        { identity: "blocked:concern:" + chat + "/c4807.1:", decision: "concern:product-manager:c4807.1", entry: { kind: "concern", id: chat + "/c4807.1", label: "question waiting for your answer",
          concern: { concern_id: "c4807.1", conversation_id: chat, agent: "product-manager", role: "product-manager", subject: question.subject },
          what: "concern c4807.1, \"" + question.subject + "\", raised by the Lead Product Manager in conversation " + chat + " about work it cannot place: it serves no goal it can find, waits for the operator's answer" } },
        finding("report:" + found, found, login, "the Lead Product Manager, handling the report", loginRecorded),
        finding("amendments:architect-amendments@2026-12-03T18:00:00Z", "the architect's batch of 2 proposed changes", batch, "the architect, arguing the undecided changes proposed to its documents on a recurring pass", batchRecorded),
      ];
      await page.route("**/api/standing", async (route) => {
        const response = await route.fetch();
        const body = await response.json();
        body.operator_decisions.push(question);
        added.forEach(({ identity, decision, step, entry }) => {
          body.problems.push({ identity, entry });
          body.blocked_groups.find((group) => group.key === "yours").entries.push({ identity, decision, step });
        });
        await route.fulfill({ response, json: body });
      });
      await openDocument(page, "documents-pass", "documents-waiting");
      await page.getByRole("button", { name: "What waits on you: 8" }).click();
      const area = page.locator("#waiting");
      const change = area.locator(".view-entry", { hasText: long });
      const heading = change.locator(".view-title");
      await expect(heading).toHaveText("a change to brief is proposed and undecided");
      await expect(heading).toBeInViewport();
      await expect(change.locator(".waiting-ids")).toHaveText("Its identifier: " + long);
      await change.locator(".waiting-ids code").selectText();
      expect(await page.evaluate(() => String(window.getSelection())), "what a copy takes").toBe(long);
      const asked = area.locator(".view-entry", { hasText: "c4807.1" });
      await expect(asked.locator(".view-title")).toHaveText(
        "a question, \"A billing page for hosted customers\", raised by the Lead Product Manager about work it cannot place: it serves no goal it can find, waits for the operator's answer");
      await expect(asked.locator(".waiting-ids")).toHaveText("Its identifier: c4807.1; Its conversation: " + chat);
      // A step's command and a batch's recommendations stand whole and
      // unaltered under a heading that holds no identifier.
      const step = area.locator(".view-entry", { hasText: loginRecorded });
      await expect(step.locator(".view-title")).toHaveText("a report needs your hand: log in to the forge again, then type the command below so the stopped work goes on");
      await expect(step.locator(".waiting-step")).toHaveText("Type " + resume + ": " + login);
      await step.locator(".waiting-step code").click();
      expect(await page.evaluate(() => String(window.getSelection())), "what one click on the command selects").toBe(resume);
      await expect(step).toContainText("Found by the Lead Product Manager, handling the report.");
      await expect(step).toContainText("Recorded in " + loginRecorded + ".");
      const recommended = area.locator(".view-entry", { hasText: "the architect's batch" });
      await expect(recommended.locator(".view-title")).toHaveText("the architect's batch of 2 proposed changes needs your hand: what to do is below, in full");
      await expect(recommended.locator(".waiting-step")).toHaveText("What you can do: " + batch);
      await expect(recommended).toContainText("Recorded in " + batchRecorded + ".");
      // No identifier is listed again where the entry already shows it.
      await expect(step.locator(".waiting-ids")).toHaveCount(0);
      await expect(recommended.locator(".waiting-ids")).toHaveCount(0);
      expect((await step.textContent()).split(found).length - 1, "the report is named once").toBe(1);
      await expect(area.locator(".view-title")).toHaveCount(8);
      for (const title of await area.locator(".view-title").allTextContents()) {
        expect(title).not.toMatch(/-[0-9a-f]{16,}|document-\d+\.\d+|directive-|c\d+\.\d+/);
      }
      const document14 = area.locator(".view-entry", { hasText: "document-14.1" });
      await expect(document14.locator(".view-title")).toHaveText(/^a revision of documents-pass .* written by the Lead Product Manager, waits for the operator's approval/);
      await expect(document14.locator(".waiting-ids code")).toHaveText(["document-14.1", "chat-5d1e0c7a2b9f4e6d8c3a1b0f9e8d7c6b"]);

      // Nothing runs past the list's edge, a long unbroken word in a heading included.
      await heading.evaluate((element) => { element.textContent += " " + "unbroken".repeat(40); });
      const past = await area.evaluate((element) => {
        const edge = element.getBoundingClientRect().right;
        const words = document.createRange();
        return Array.from(element.querySelectorAll("*")).filter((each) => {
          words.selectNodeContents(each);
          return Math.max(each.getBoundingClientRect().right, words.getBoundingClientRect().right) > edge + 0.5;
        }).map((each) => each.className || each.tagName);
      });
      expect(past).toEqual([]);
      expect(await page.locator("#side").evaluate((side) => side.scrollWidth <= side.clientWidth), "the panel does not scroll sideways").toBe(true);
    });

    test("a decision on the list is approved, declined or asked about through the decide act, and a refusal is said", async ({ page }) => {
      await openDocument(page, "documents-pass", "documents-waiting");
      await page.getByRole("button", { name: "What waits on you: 5" }).click();
      const area = page.locator("#waiting");
      await expect(area).toHaveAttribute("data-state", "ready");

      // Without a person's own token the dashboard refuses the act, and the
      // list says so and keeps the decision.
      const sample = area.locator(".view-entry", { hasText: "document-14.1" });
      await sample.getByRole("button", { name: "Approve", exact: true }).click();
      await expect(page.locator("#waiting-outcome")).toContainText("Refused, so nothing was done: ");
      await expect(area.locator(".view-entry")).toHaveCount(5);

      // With the act accepted, each posts what the main page posts.
      const posted = [];
      await page.route("**/api/acts/**", async (route) => {
        const body = JSON.parse(route.request().postData());
        posted.push({ path: new URL(route.request().url()).pathname, body, bearer: route.request().headers()["authorization"] || "" });
        const decided = new URL(route.request().url()).pathname.endsWith("/decide");
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ decided, person: "mason", done: decided ? "it is recorded" : "the question is sent" }) });
      });
      await sample.getByRole("button", { name: "Approve", exact: true }).click();
      await expect(page.locator("#waiting-outcome")).toHaveText("Done as mason: it is recorded");
      expect(posted[0].path).toBe("/api/acts/decide");
      expect(posted[0].body).toEqual({ kind: "document", agent: "product-manager", id: "document-14.1", verdict: "approve", conversation_id: "chat-5d1e0c7a2b9f4e6d8c3a1b0f9e8d7c6b", digest: "sha256:4c5d6e7f" });
      expect(posted[0].bearer).toMatch(/^Bearer \S+/);
      // The decision leaves the list once it is decided here.
      await expect(area.locator(".view-entry")).toHaveCount(4);
      await expect(area).not.toContainText("document-14.1");

      const change = area.locator(".view-entry", { hasText: "proposed" }).first();
      await change.getByRole("button", { name: "Decline", exact: true }).click();
      await expect(change.getByLabel(/Why you decline it \(needed/)).toBeFocused();
      await change.getByLabel(/Why you decline it/).fill("The brief already says who may borrow.");
      await change.getByRole("button", { name: "Decline it" }).click();
      await expect(page.locator("#waiting-outcome")).toHaveText("Done as mason: it is recorded");
      expect(posted[1].body).toEqual({ kind: "amendment", agent: "", id: "amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d", digest: "sha256:7c2b01", verdict: "decline", reason: "The brief already says who may borrow." });

      const goals = area.locator(".view-entry", { hasText: "document-12.1" });
      await goals.getByRole("button", { name: "Ask about it first" }).click();
      await goals.getByLabel(/Your question/).fill("Why a day ahead?");
      await goals.getByRole("button", { name: "Send the question" }).click();
      await expect(page.locator("#waiting-outcome")).toHaveText("Asked as mason: the question is sent");
      expect(posted[2]).toEqual({ path: "/api/acts/ask", body: { kind: "document", agent: "product-manager", id: "document-12.1", question: "Why a day ahead?" }, bearer: posted[0].bearer });
      // Asking decides nothing, so the decision stays.
      await expect(area.locator(".view-entry", { hasText: "document-12.1" })).toHaveCount(1);
    });

    test("what waits on you opens and closes by keyboard, and says in words when nothing waits or it could not be read", async ({ page }) => {
      await openDocument(page, "documents-pass", "documents-waiting");
      const open = page.getByRole("button", { name: "What waits on you: 5" });
      await open.focus();
      await page.keyboard.press("Enter");
      await expect(page.locator("#side-switch")).toBeFocused();
      await page.keyboard.press("Tab");
      await page.keyboard.press("Escape");
      await expect(page.locator("#side")).toBeHidden();
      await expect(open).toBeFocused();

      // Opened with a passage selected, the list quotes it at its top, and
      // closing goes back to it.
      const passage = page.locator("p.passage", { hasText: "Every branch opens and closes" });
      await passage.click();
      await open.click();
      await expect(page.locator("#side-quote")).toContainText("Every branch opens and closes with a caret.");
      await expect(page.locator("#side-quote")).toBeInViewport();
      if (size.width < 900) {
        await expect(page.locator("#document")).toBeHidden();
      }
      await page.keyboard.press("Escape");
      await expect(passage).toBeFocused();
      await expect(passage).toHaveAttribute("data-selected", "true");

      await openDocument(page, "documents-pass", "documents");
      await page.getByRole("button", { name: "What waits on you: nothing" }).click();
      await expect(page.locator("#waiting")).toHaveAttribute("data-state", "empty");
      await expect(page.locator("#waiting-says")).toHaveText("Nothing waits on you.");
      await expect(page.locator("#waiting")).not.toContainText(exampleHeading);

      await openDocument(page, "documents-pass", "documents-unreadable");
      await page.getByRole("button", { name: "What waits on you: could not be read" }).click();
      await expect(page.locator("#waiting")).toHaveAttribute("data-state", "error");
      await expect(page.locator("#waiting-says")).toContainText("What waits on you could not be read: the operator's pause could not be read");
      await expect(page.locator("#waiting")).not.toContainText(exampleHeading);

      // With only the decisions unreadable, the list is read and a decision
      // on it says it is decided from the main page.
      await openDocument(page, "documents-pass", "documents-decisions-unreadable");
      await page.locator("#open-waiting").click();
      await expect(page.locator("#waiting")).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#waiting-says")).toContainText("Your decisions were not fully read: the proposed changes could not be read");
      await expect(page.locator("#waiting")).toContainText("It is a decision, but the decisions could not be read, so it is decided from the main page.");
    });

    test("the graph and its list form are drawn from real records and never carry the example heading", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await pick(page.locator("p.passage", { hasText: "Every branch opens and closes" }));
      await choose(page, "What it connects to");
      const graph = page.locator("#graph");
      await expect(graph).toHaveAttribute("data-state", "ready");
      await expect(graph).not.toContainText(exampleHeading);
      await expect(graph.locator(".example-heading")).toHaveCount(0);
      await expect(graph).not.toHaveAttribute("data-example");
      await expect(page.locator("#side .example-heading:visible")).toHaveCount(0);
    });

    test("Changes and Conflicts are drawn from real records and never carry the example heading", async ({ page }) => {
      await openDocument(page, "documents-pass");
      for (const [name, area, drawn] of [["Changes since you last looked", "#changes", "#changes-new .view-change"], ["Conflicts", "#conflicts", "#conflicts .view-entry"]]) {
        await page.getByRole("button", { name, exact: true }).click();
        await expect(page.locator(drawn).first()).toBeVisible();
        await expect(page.locator(area)).not.toContainText(exampleHeading);
        await expect(page.locator(area + " .example-heading")).toHaveCount(0);
        await expect(page.locator(area)).not.toHaveAttribute("data-example");
        await expect(page.locator("#side .example-heading:visible")).toHaveCount(0);
        await hideSide(page);
      }
    });

    test("the thread and the editor are drawn from real records and never carry the example heading", async ({ page }) => {
      await openDocument(page, "documents-pass");
      await routeThread(page, { messages: [{ from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:02:00Z", text: "A caret is what the tree uses." }], waiting: false });
      await pick(page.locator("p.passage", { hasText: "Every branch opens and closes" }));
      await choose(page, "Ask about this");
      await expect(page.locator("#thread")).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#thread")).not.toContainText(exampleHeading);
      await expect(page.locator("#thread [data-example], #thread .example-heading")).toHaveCount(0);
      await expect(page.locator("#thread")).not.toHaveAttribute("data-example");
      await hideSide(page);
      await choose(page, "Suggest an edit");
      const editor = page.locator(".passage-editor");
      await expect(editor).toBeVisible();
      await expect(editor).not.toContainText(exampleHeading);
      await expect(editor.locator(".example-heading")).toHaveCount(0);
      await expect(editor).not.toHaveAttribute("data-example");
    });

    test("a first reading still under way is said as loading, asked again by itself, and turns into the document without a reload", async ({ page }) => {
      // The dashboard's first reading of the documents is answered as the
      // server answers it while that reading is under way (server.go,
      // refuseReading), for the first two requests to each documents
      // address; after that the sample answers as it always does.
      const refusals = {};
      await page.route(/\/api\/documents(\/[^?]*)?(\?.*)?$/, async (route) => {
        const path = new URL(route.request().url()).pathname;
        refusals[path] = (refusals[path] || 0) + 1;
        if (refusals[path] > 2) {
          await route.continue();
          return;
        }
        await route.fulfill({
          status: 503,
          headers: { "Retry-After": "1" },
          contentType: "application/json; charset=utf-8",
          body: JSON.stringify({ error: "the dashboard's first reading since it started has been under way for 5s and is not finished yet; the page asks again", first_reading_under_way: true }),
        });
      });
      let loads = 0;
      page.on("load", () => { loads += 1; });
      await openSample(page, "documents", "/documents/documents-pass");
      await expect(page.locator("#page")).toHaveAttribute("data-state", "loading");
      await expect(page.locator("#loading-note")).toHaveText("The dashboard has just started, and its first reading of the documents is still being taken. This page asks again by itself every 1 second and shows the document as soon as that reading is done, with no need to reload.");
      await expect(page.locator(".state-error")).toBeHidden();
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready", { timeout: 15000 });
      await expect(page.locator("#document-heading")).toContainText("(design)");
      await expect(page.locator("#tree-note")).toHaveText("");
      expect(loads, "page loads").toBe(1);
      expect(refusals["/api/documents/documents-pass"]).toBeGreaterThan(2);
    });

    test("a reading that really failed is still said as an error, and not asked again", async ({ page }) => {
      let asked = 0;
      await page.route(/\/api\/documents\/documents-pass$/, async (route) => {
        asked += 1;
        await route.fulfill({
          status: 503,
          contentType: "application/json; charset=utf-8",
          body: JSON.stringify({ error: "the state root could not be resolved" }),
        });
      });
      await openSample(page, "documents", "/documents/documents-pass");
      await expect(page.locator("#page")).toHaveAttribute("data-state", "error");
      await expect(page.locator("#problem")).toHaveText("the state root could not be resolved");
      await page.waitForTimeout(4000);
      await expect(page.locator("#page")).toHaveAttribute("data-state", "error");
      expect(asked, "requests for the document").toBe(1);
    });

    test("the side panels' plain notes are in the ordinary text colour and weight, and a list that could not be read is in the problem colour", async ({ page }) => {
      const drawn = (locator) => locator.evaluate((element) => {
        const probe = document.createElement("span");
        probe.style.color = "var(--attention)";
        document.body.appendChild(probe);
        const attention = getComputedStyle(probe).color;
        probe.remove();
        const style = getComputedStyle(element);
        return {
          problemColour: style.color === attention,
          ordinaryColour: style.color === getComputedStyle(document.body).color,
          bold: Number(style.fontWeight) >= 600,
        };
      });
      const plain = { problemColour: false, ordinaryColour: true, bold: false };

      await openDocument(page, "documents-pass", "documents");
      await page.getByRole("button", { name: "What waits on you: nothing" }).click();
      await expect(page.locator("#waiting-says")).toHaveText("Nothing waits on you.");
      expect(await drawn(page.locator("#waiting-says")), "the empty-list line").toEqual(plain);
      const acts = page.locator("#waiting p.note", { hasText: "Approve, Decline and Ask here are your own acts" });
      expect(await drawn(acts), "the note under it").toEqual(plain);
      await hideSide(page);

      await page.getByRole("button", { name: "Changes since you last looked" }).click();
      const changes = page.locator("#changes p.note", { hasText: "These are the changes to this document" });
      await expect(changes).toBeVisible();
      expect(await drawn(changes), "the note in Changes").toEqual(plain);
      await hideSide(page);

      await openDocument(page, "documents-pass", "documents-unreadable");
      await page.getByRole("button", { name: "What waits on you: could not be read" }).click();
      await expect(page.locator("#waiting")).toHaveAttribute("data-state", "error");
      expect(await drawn(page.locator("#waiting-says")), "a list that could not be read").toEqual({ problemColour: true, ordinaryColour: false, bold: true });
    });
  });
}

// The page and the harness agree on every passage: for each fixture document
// these tests open, the passages the page draws, by address and in order, and
// which of them it marks Agreed, are the ones the document reading names, which
// the harness works out by its one rule (internal/artifact/passages.go;
// docs/designs/passage-identity.md, section 1). One fixture holds a fenced code
// block, a table and a nested list, where a Markdown library and a simple
// splitter part ways, and the test checks it still does. Where the two
// disagree the test fails rather than either side winning quietly.
test("the page's passages are the reading's passages, by address and in order, for every fixture document", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop", "the passages do not depend on the window's size");
  for (const id of ["overview", "brief", "sample-goals", "dashboard", "documents-pass"]) {
    const sample = await openDocument(page, id);
    const drawn = await page.locator("#document-formatted .passage").evaluateAll((all) =>
      all.map((p) => ({ address: p.getAttribute("data-address"), agreed: p.classList.contains("passage-agreed") })));
    const response = await page.request.get(new URL("/api/documents/" + id, sample.url).toString(), {
      headers: { Authorization: "Bearer " + sample.token },
    });
    expect(response.ok(), id + ": the document reading answers").toBe(true);
    const reading = await response.json();
    const named = reading.passages.map((p) => ({ address: p.address, agreed: p.agreed }));
    expect(named.length, id + ": the reading names passages").toBeGreaterThan(0);
    expect(drawn, id + ": the page's passages against the reading's").toEqual(named);
    if (id === "documents-pass") {
      await expect(page.locator("#document-formatted > pre"), "a fenced code block").toHaveCount(1);
      await expect(page.locator("#document-formatted > table"), "a table").toHaveCount(1);
      await expect(page.locator("#document-formatted li.passage > ul > li"), "a nested list").not.toHaveCount(0);
    }
    if (id === "sample-goals") {
      expect(named.filter((p) => p.agreed).length, "the goals are agreed").toBe(2);
    }
  }
});
