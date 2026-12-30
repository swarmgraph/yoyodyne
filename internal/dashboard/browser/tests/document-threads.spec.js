// The conversations beside the passages of a document's page: which thread the
// sidebar shows as passages are clicked, the marker beside a passage that has
// one, the links to them near the top, and the words he has written and not sent.
// It runs in the desktop project, at 1366 by 850 and at 390 by 844, as
// document-page.spec.js does, on the documents sample. The document is made as
// long as docs/overview.md, so the passages with threads are below the first
// screen, and the conversation and the ask act are answered here.
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample } = require("../samples");

const sizes = [
  { name: "wide", width: 1366, height: 850 },
  { name: "narrow", width: 390, height: 844 },
];

// Passages of documents-pass, by address: a paragraph, and two lines of a list,
// one directly under the other.
const caret = "17-the-tree-page/1";
const state = "what-a-line-shows/2";
const size3 = "what-a-line-shows/3";

const passageAt = (page, address) => page.locator(`#document-formatted .passage[data-address="${address}"]`);
const markerOf = (page, address) => passageAt(page, address).locator(":scope > .passage-thread-mark");
const side = (page) => page.locator("#side");
const box = (page) => page.locator("#thread-box");
const said = (page) => page.locator("#thread-messages li .thread-said");
const reading = "/api/documents/documents-pass";

const asked = (words, at, more) => ({ from: "you", kind: "question", revision: "16", at: at || "2026-12-27T18:00:00Z", text: words, ...more });
const answered = (words, at) => ({ from: "lead-product-manager", kind: "reply", at: at || "2026-12-27T18:01:00Z", text: words });

// filler is about as many words as docs/overview.md, in paragraphs.
const filler = Array.from({ length: 40 }, (_, at) => `Paragraph ${at + 1} before the tree. ` +
  "It says something of the shop, of the tools a neighbour can borrow from it, and of how long each may be kept. ".repeat(2)).join("\n\n");

// conversation answers the page as a dashboard would whose conversation holds
// these threads, by passage: the document's reading, a passage's thread, and an
// ask, which joins its passage's thread.
async function conversation(page, threads) {
  const held = { threads: threads || {}, posted: [], ask: "taken" };
  await page.route(new RegExp(reading + "$"), async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    body.text = body.text.replace("## 17. The tree page", "## Before the tree\n\n" + filler + "\n\n## 17. The tree page");
    body.threads = Object.entries(held.threads).filter(([, messages]) => messages.length > 0).map(([address, messages]) => {
      const replies = messages.filter((each) => each.from !== "you");
      return { address, messages: messages.length, replied_at: replies.length ? replies[replies.length - 1].at : undefined,
        no_reply_yet: messages[messages.length - 1].from === "you" };
    });
    await route.fulfill({ response, json: body });
  });
  await page.route("**/api/passage-thread?*", async (route) => {
    const address = new URL(route.request().url()).searchParams.get("passage");
    const messages = held.threads[address] || [];
    await route.fulfill({ json: { document: "documents-pass", passage: address, messages, waiting: false,
      no_reply_yet: messages.length > 0 && messages[messages.length - 1].from === "you" } });
  });
  await page.route("**/api/acts/ask", async (route) => {
    const body = JSON.parse(route.request().postData());
    held.posted.push(body);
    if (held.ask !== "lost") {
      const address = body.passage.address;
      held.threads[address] = (held.threads[address] || []).concat([asked(body.question, new Date().toISOString(), { id: "page-" + held.posted.length, highlight: body.passage.highlight })]);
    }
    if (held.ask === "taken") {
      await route.fulfill({ json: { person: "mason", done: "sent" } });
    } else {
      await route.abort();
    }
  });
  return held;
}

async function opened(page) {
  await openSample(page, "documents", "/documents/documents-pass");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
}

async function reloaded(page) {
  await page.reload();
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
}

// toText hides the sidebar where it stands in place of the text, on a phone.
async function toText(page) {
  if (page.viewportSize().width < 900 && await side(page).isVisible()) {
    await page.locator("#side-switch").click();
    await expect(side(page)).toBeHidden();
  }
}

// clicked clicks a passage's own words, as a person who has the text in view, and
// waits for it to be selected, which the page does once no second click comes.
async function clicked(page, address) {
  await toText(page);
  await passageAt(page, address).click({ position: { x: 30, y: 12 } });
  await expect(passageAt(page, address)).toHaveAttribute("data-selected", "true");
}

// chosen holds the page to one passage: the only one highlighted, and the one
// the sidebar names and quotes.
async function chosen(page, address, quote) {
  const highlighted = page.locator(".passage[data-selected]");
  await expect(highlighted).toHaveCount(1);
  await expect(highlighted).toHaveAttribute("data-address", address);
  await expect(page.locator("#thread")).toBeVisible();
  await expect(page.locator("#side-quote")).toContainText(quote);
}

// readAgain moves the page's clock on until it has read the document again.
async function readAgain(page) {
  let read = false;
  const heard = (request) => { read = read || new URL(request.url()).pathname === reading; };
  page.on("requestfinished", heard);
  await expect.poll(async () => {
    await page.clock.runFor(1000);
    return read;
  }, { intervals: [20], timeout: 20000 }).toBe(true);
  page.off("requestfinished", heard);
}

// put is where an element stands on the page, whatever is scrolled.
const put = (locator) => locator.evaluate((element) => {
  const at = element.getBoundingClientRect();
  return { top: at.top + window.scrollY, bottom: at.bottom + window.scrollY, left: at.left, right: at.right };
});
const wordsOf = (locator) => locator.evaluate((element) => {
  const range = document.createRange();
  range.selectNodeContents(element.firstChild);
  const at = range.getBoundingClientRect();
  return { top: at.top + window.scrollY, bottom: at.bottom + window.scrollY, left: at.left, right: at.right };
});

for (const size of sizes) {
  test.describe(`the conversations beside a document's passages at ${size.width} by ${size.height}`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });

    test.beforeEach(async () => {
      test.skip(test.info().project.name !== "desktop", "this file sets its own two window sizes, so the desktop project runs them all");
    });

    test("the sidebar shows the thread of the passage clicked and no other, and says so where it has none", async ({ page }) => {
      await conversation(page, { [caret]: [asked("Why a caret?"), answered("It is what the tree uses.")], [state]: [asked("Which state?")] });
      await opened(page);
      expect((await put(passageAt(page, caret))).top, "the marked passage is below the first screen").toBeGreaterThan(size.height * 2);
      await expect(side(page)).toBeHidden();

      await clicked(page, caret);
      await chosen(page, caret, "Every branch opens and closes");
      await expect(said(page)).toHaveText(["Why a caret?", "It is what the tree uses."]);

      // One with no thread takes the old thread away, by the menu on a phone,
      // where the text is not beside the sidebar and a click leaves it hidden.
      await clicked(page, size3);
      if (size.width < 900) {
        await expect(side(page)).toBeHidden();
        await page.locator(".passage-actions button").click();
        await page.getByRole("menuitem", { name: "Ask about this", exact: true }).click();
      }
      await chosen(page, size3, "then its size");
      await expect(page.locator("#thread-says")).toContainText("Nothing has been said about this passage yet.");
      await expect(said(page)).toHaveCount(0);
      await expect(box(page)).toHaveValue("");

      await clicked(page, state);
      await chosen(page, state, "then its state");
      await expect(said(page)).toHaveText(["Which state?"]);

      await clicked(page, caret);
      await chosen(page, caret, "Every branch opens and closes");
      await expect(said(page)).toHaveText(["Why a caret?", "It is what the tree uses."]);
    });

    test("a reload shows no thread and highlights no passage, and the next click shows that passage's own", async ({ page }) => {
      await conversation(page, { [caret]: [asked("Why a caret?")], [state]: [asked("Which state?")] });
      await opened(page);
      await clicked(page, caret);
      await expect(said(page)).toHaveText(["Why a caret?"]);
      await clicked(page, state);
      await expect(said(page)).toHaveText(["Which state?"]);
      await reloaded(page);
      await expect(side(page)).toBeHidden();
      await expect(page.locator(".passage[data-selected]")).toHaveCount(0);
      await expect(passageAt(page, state), "the reader's place is kept").toBeInViewport();
      await clicked(page, caret);
      await chosen(page, caret, "Every branch opens and closes");
      await expect(said(page)).toHaveText(["Why a caret?"]);
    });

    test("a thread's marker is at the right of its passage and level with it, or at the right under it on a phone, and can be read in both colour schemes", async ({ page }) => {
      await conversation(page, { [caret]: [asked("Why a caret?")], [state]: [asked("Which state?")], [size3]: [asked("How large?"), answered("Not large.")] });
      await opened(page);
      await expect(page.locator("#document-formatted .passage-thread-mark")).toHaveCount(3);
      await expect(markerOf(page, caret)).toHaveText("Thread: 1 message No reply yet");
      await expect(markerOf(page, size3)).toHaveText("Thread: 2 messages");
      const wide = size.width >= 900;
      const placed = async () => {
        for (const address of [caret, state, size3]) {
          const mark = await put(markerOf(page, address));
          const words = await wordsOf(passageAt(page, address));
          const column = await put(page.locator("#document"));
          expect(mark.right, address + " fits the text's column").toBeLessThanOrEqual(column.right);
          expect(column.right - mark.right, address + " is at the right").toBeLessThan(wide ? 170 : 40);
          if (wide) {
            expect(mark.left, address + " is in the margin").toBeGreaterThan(words.right);
            expect(Math.abs(mark.top - words.top), address + " is level").toBeLessThan(12);
          } else {
            expect(mark.top, address + " is under the words").toBeGreaterThanOrEqual(words.bottom - 1);
            expect(mark.top - words.bottom, address + " is directly under them").toBeLessThan(16);
            expect(mark.bottom - mark.top, address + " can be pressed by a finger").toBeGreaterThanOrEqual(24);
          }
        }
        const upper = await put(markerOf(page, state));
        expect(upper.bottom, "two markers beside each other stay apart").toBeLessThanOrEqual((await put(markerOf(page, size3))).top);
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), "nothing scrolls sideways").toBe(true);
      };
      await placed();
      for (const colorScheme of ["light", "dark"]) {
        await page.emulateMedia({ colorScheme });
        const [ink, paper] = await markerOf(page, caret).evaluate((element) => {
          const canvas = document.createElement("canvas").getContext("2d");
          return ["color", "backgroundColor"].map((name) => {
            canvas.fillStyle = getComputedStyle(element)[name];
            canvas.fillRect(0, 0, 1, 1);
            const [r, g, b] = Array.from(canvas.getImageData(0, 0, 1, 1).data).map((v) => (v / 255 <= 0.03928 ? v / 255 / 12.92 : Math.pow((v / 255 + 0.055) / 1.055, 2.4)));
            return 0.2126 * r + 0.7152 * g + 0.0722 * b;
          });
        });
        expect((Math.max(ink, paper) + 0.05) / (Math.min(ink, paper) + 0.05), "the marker's words, " + colorScheme).toBeGreaterThanOrEqual(4.5);
      }

      // Pressing it does what a click on the passage does.
      await markerOf(page, state).click();
      await chosen(page, state, "then its state");
      await expect(said(page)).toHaveText(["Which state?"]);
      if (wide) {
        await expect(markerOf(page, state)).toBeVisible();
      }
    });

    test("words not sent stay with their passage, and are kept in this browser over a reload until they are sent or cleared", async ({ page }) => {
      const held = await conversation(page, { [state]: [asked("Which state?")] });
      await opened(page);
      await clicked(page, state);
      await box(page).fill("And who sets it?");
      if (size.width >= 900) {
        await clicked(page, caret);
        await chosen(page, caret, "Every branch opens and closes");
        await expect(box(page)).toHaveValue("");
        await clicked(page, state);
        await expect(box(page)).toHaveValue("And who sets it?");
      }

      await reloaded(page);
      await expect(markerOf(page, state)).toHaveText("Thread: 1 message No reply yet Words not sent");
      await expect(page.locator("#about-switch")).toContainText("Not sent: 1 passage.");
      await expect(page.locator("#document-unsent")).toHaveText("Not sent: 1 passage has a message you wrote that was not sent, or may not have been.");
      await clicked(page, state);
      await expect(box(page)).toHaveValue("And who sets it?");
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(said(page)).toHaveText(["Which state?", "And who sets it?"]);
      await expect(box(page)).toHaveValue("");
      await reloaded(page);
      await expect(markerOf(page, state)).toHaveText("Thread: 2 messages No reply yet");
      await expect(page.locator("#document-unsent")).toBeHidden();

      // On a passage with no thread they have a marker of their own, and clearing
      // them takes it away.
      await clicked(page, caret);
      await page.locator(".passage-actions button").click();
      await page.getByRole("menuitem", { name: "Ask about this", exact: true }).click();
      await box(page).fill("Half a thought");
      await reloaded(page);
      await expect(markerOf(page, caret)).toHaveText("Words not sent");
      await clicked(page, caret);
      await expect(box(page)).toHaveValue("Half a thought");
      await box(page).fill("");
      await reloaded(page);
      await expect(markerOf(page, caret)).toHaveCount(0);
      expect(held.posted).toHaveLength(1);
    });

    test("a message whose sending was cut off keeps its words over a reload, and is in the thread once however it is sent again", async ({ page }) => {
      const held = await conversation(page, { [state]: [asked("Which state?")] });
      const line = "It is not known whether this was sent. This thread shows it if it was.";
      await opened(page);
      const send = async (words) => {
        await box(page).fill(words);
        await page.getByRole("button", { name: "Send", exact: true }).click();
      };

      // It did not arrive: the words, the line and the marker stay.
      held.ask = "lost";
      await clicked(page, state);
      await send("And who sets it?");
      await expect(page.locator("#thread-kept")).toHaveText(line);
      await reloaded(page);
      await expect(markerOf(page, state)).toContainText("Not known if sent");
      await clicked(page, state);
      await expect(box(page)).toHaveValue("And who sets it?");
      await expect(page.locator("#thread-kept")).toHaveText(line);
      await expect(said(page)).toHaveText(["Which state?"]);
      held.ask = "taken";
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(said(page)).toHaveText(["Which state?", "And who sets it?"]);
      await expect(box(page)).toHaveValue("");
      expect(held.posted).toHaveLength(2);

      // It arrived, and only the answer was lost, with the page reloaded before
      // the thread was read: the thread shows it once, and the rest goes.
      held.ask = "arrived, answer lost";
      let cut = true;
      await page.route("**/api/passage-thread?*", (route) => (cut ? route.abort() : route.fallback()));
      await send("What sets the size?");
      await expect(page.locator("#thread-kept")).toHaveText(line);
      await expect(box(page)).toHaveValue("What sets the size?");
      await reloaded(page);
      await expect(markerOf(page, state)).toContainText("Not known if sent");
      cut = false;
      await clicked(page, state);
      await expect(said(page)).toHaveText(["Which state?", "And who sets it?", "What sets the size?"]);
      await expect(box(page)).toHaveValue("");
      await expect(page.locator("#thread-kept")).toHaveText("");
      await expect(markerOf(page, state)).toHaveText("Thread: 3 messages No reply yet");
      expect(held.posted).toHaveLength(3);

      // Sent again before the page has heard that it arrived, it is not sent twice.
      cut = true;
      await send("And its colour?");
      await expect(page.locator("#thread-kept")).toHaveText(line);
      cut = false;
      await page.getByRole("button", { name: "Send", exact: true }).click();
      await expect(said(page)).toHaveCount(4);
      await expect(box(page)).toHaveValue("");
      expect(held.posted).toHaveLength(4);
    });

    test("what came of a message is said only in its own passage's thread, however many are being sent", async ({ page }) => {
      await conversation(page, { [caret]: [asked("Why a caret?")], [state]: [asked("Which state?")] });
      // Each ask waits until the test answers it, by the words asked.
      const waits = {};
      await page.route("**/api/acts/ask", (route) => { waits[JSON.parse(route.request().postData()).question] = route; });
      await opened(page);
      const line = page.locator("#thread-kept");
      const says = page.locator("#thread-says");
      const send = async (words) => {
        await box(page).fill(words);
        await page.getByRole("button", { name: "Send", exact: true }).click();
        await expect.poll(() => Boolean(waits[words])).toBe(true);
      };
      const lost = "It is not known whether this was sent. This thread shows it if it was.";

      for (const [words, answer, marked, told] of [
        ["Refused one", (route) => route.fulfill({ status: 403, json: { error: "the shared token may not ask" } }), "Words not sent", "Refused, so nothing was sent: the shared token may not ask"],
        ["Lost one", (route) => route.abort(), "Not known if sent", lost],
      ]) {
        await clicked(page, caret);
        await send(words);
        await clicked(page, state);
        await expect(says).toContainText("1 message about this passage");
        await answer(waits[words]);
        await expect(markerOf(page, caret)).toContainText(marked);
        await chosen(page, state, "then its state");
        await expect(line).toHaveText("");
        await expect(box(page)).toHaveValue("");
        await expect(said(page)).toHaveText(["Which state?"]);
        await clicked(page, caret);
        await expect(line).toHaveText(told);
        await expect(box(page)).toHaveValue(words);
        // It is still said after a reload, until the words are cleared.
        await reloaded(page);
        await clicked(page, caret);
        await expect(line).toHaveText(told);
        await box(page).fill("");
        await expect(line).toHaveText("");
      }

      // Two at once: the first one's answer leaves the second still being sent,
      // and what the second passage's thread says is its own.
      await send("First");
      await clicked(page, state);
      await send("Second");
      await waits.First.fulfill({ status: 403, json: { error: "the shared token may not ask" } });
      await expect(markerOf(page, caret)).toContainText("Words not sent");
      await expect(says).toHaveText("Sending…");
      await expect(line).toHaveText("");
      await waits.Second.abort();
      await expect(line).toHaveText(lost);
      await clicked(page, caret);
      await expect(line).toHaveText("Refused, so nothing was sent: the shared token may not ask");
      await clicked(page, state);
      await expect(line).toHaveText(lost);
      await expect(box(page)).toHaveValue("Second");
    });

    test("a late answer is announced and marked, and shown only with its own passage", async ({ page }) => {
      await page.clock.install();
      const held = await conversation(page, { [caret]: [asked("Why a caret?")], [state]: [asked("Which state?")] });
      await opened(page);
      await clicked(page, caret);
      await expect(said(page)).toHaveCount(1);
      await clicked(page, state);
      await expect(said(page)).toHaveText(["Which state?"]);
      held.threads[caret].push(answered("It is what the tree uses.", "2026-12-28T18:00:00Z"));
      await readAgain(page);
      await expect(page.locator("#side-news")).toHaveText("New answer about another passage");
      await expect(page.locator("#side-heard")).toContainText("has answered about");
      await chosen(page, state, "then its state");
      await expect(said(page)).toHaveText(["Which state?"]);
      await toText(page);
      await expect(markerOf(page, caret)).toHaveText("Thread: 2 messages New answer");
      await expect(markerOf(page, state)).toHaveText("Thread: 1 message No reply yet");
      await clicked(page, caret);
      await expect(said(page)).toHaveText(["Why a caret?", "It is what the tree uses."]);
      await expect(page.locator("#side-news")).toBeHidden();
      await toText(page);
      await expect(markerOf(page, caret)).toHaveText("Thread: 2 messages");
    });

    test("the sidebar names the passage by its heading and its words, and pressing them brings it into view", async ({ page }) => {
      await conversation(page, { [caret]: [asked("Why a caret?")] });
      await opened(page);
      await clicked(page, caret);
      await expect(page.locator("#side-passage")).toHaveText("The passage under “17. The tree page”. Press its words to see it in the text.");
      const quote = page.locator("#side-quote").getByRole("button");
      await expect(quote).toHaveText("The Design Documents page shows the tree. Every branch opens and closes with a caret.");
      await page.evaluate(() => window.scrollTo(0, 0));
      if (size.width >= 900) {
        await expect(passageAt(page, caret)).not.toBeInViewport();
      }
      await quote.press("Enter");
      await expect(passageAt(page, caret)).toBeInViewport({ ratio: 1 });
      await expect(passageAt(page, caret)).toBeFocused();
      await expect(page.locator(".passage[data-selected]")).toHaveAttribute("data-address", caret);
    });

    test("near the top the page counts the passages with a thread and links to each, and says where there is none", async ({ page }) => {
      const held = await conversation(page, {});
      await opened(page);
      const count = page.locator("#document-threaded");
      const links = page.locator("#document-threaded-list a");
      const folded = page.locator("#about-switch");
      await expect(folded).toContainText("Threads: none.");
      await expect(count).toBeHidden();
      await folded.click();
      await expect(count).toHaveText("Threads: no passage has a thread yet.");
      await expect(links).toHaveCount(0);

      held.threads = { [state]: [asked("Which state?")] };
      await reloaded(page);
      await expect(count).toHaveText("Threads: 1 passage has a thread.");
      await expect(links).toHaveText(["Under “What a line shows”: “then its state”"]);

      held.threads[caret] = [asked("Why a caret?"), answered("It is what the tree uses.")];
      await reloaded(page);
      await expect(count).toHaveText("Threads: 2 passages have a thread.");
      await expect(links).toHaveCount(2);
      await expect(folded).toContainText("Threads: 2 passages.");
      await expect(links.nth(0)).toContainText("Under “17. The tree page”");
      expect((await put(folded)).top, "it is on the first screen").toBeLessThan(size.height);
      await links.nth(1).press("Enter");
      await chosen(page, state, "then its state");
      await expect(said(page)).toHaveText(["Which state?"]);
      await toText(page);
      await expect(passageAt(page, state)).toBeInViewport();
    });

    test("with the sidebar hidden, a passage with no thread leaves it hidden and one with a thread opens it, by keyboard too", async ({ page }) => {
      await conversation(page, { [caret]: [asked("Why a caret?")] });
      await opened(page);
      await clicked(page, size3);
      await expect(passageAt(page, size3)).toHaveAttribute("data-selected", "true");
      await expect(side(page)).toBeHidden();
      await clicked(page, caret);
      await chosen(page, caret, "Every branch opens and closes");

      await box(page).press("Escape");
      await expect(side(page)).toBeHidden();
      await expect(passageAt(page, caret)).toBeFocused();
      await passageAt(page, state).press("Enter");
      await expect(passageAt(page, state)).toHaveAttribute("data-selected", "true");
      await expect(side(page)).toBeHidden();
      await passageAt(page, caret).press("Enter");
      await chosen(page, caret, "Every branch opens and closes");
      await box(page).press("Escape");
      await passageAt(page, state).press("Enter");
      // The marker is reached by Tab from its passage, and pressed.
      await passageAt(page, caret).focus();
      await page.keyboard.press("Tab");
      await expect(markerOf(page, caret)).toBeFocused();
      await page.keyboard.press("Enter");
      await chosen(page, caret, "Every branch opens and closes");
      await expect(said(page)).toHaveText(["Why a caret?"]);
    });

    test("with the sidebar open, selecting words and following a link in a passage still do only that", async ({ page }) => {
      await conversation(page, { [caret]: [asked("Why a caret?")] });
      await opened(page);
      await clicked(page, caret);
      await toText(page);
      const words = await passageAt(page, state).evaluate((element) => {
        element.scrollIntoView({ block: "center" });
        const range = document.createRange();
        range.selectNodeContents(element.firstChild);
        const at = range.getBoundingClientRect();
        return { left: at.left, right: at.right, y: (at.top + at.bottom) / 2 };
      });
      await page.mouse.move(words.left + 1, words.y);
      await page.mouse.down();
      await page.mouse.move(words.right - 2, words.y, { steps: 5 });
      await page.mouse.up();
      expect(await page.evaluate(() => window.getSelection().toString())).toContain("then its");
      await expect(page.locator(".passage[data-selected]")).toHaveAttribute("data-address", caret);
      await page.evaluate(() => window.getSelection().removeAllRanges());
      await page.locator("#document-formatted .passage", { hasText: "Links: the part" }).getByRole("link", { name: "the part" }).click();
      await expect(page).toHaveURL(/\/documents\/dashboard/);
    });
  });
}
