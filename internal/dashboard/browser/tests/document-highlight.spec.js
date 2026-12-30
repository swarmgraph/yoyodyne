// Words highlighted in a document's text: the actions menu that opens by them,
// the small button that opens it again, and what each entry does with the words.
// It runs in the desktop project, at 1366 by 850 and at 390 by 844, as
// document-page.spec.js does, on the documents sample's design made as long as
// docs/overview.md. The conversation is answered here.
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample } = require("../samples");

const actionNames = ["Ask about this", "Suggest an edit", "What it connects to",
  "What an edit would affect", "What became of its edits", "Its delivery", "How it is checked", "Copy link"];
const caret = "17-the-tree-page/1";
const reading = "/api/documents/documents-pass";
const filler = (from, times) => Array.from({ length: 20 }, (_, at) => `Paragraph ${from + at} of the shop. ` +
  "It says something of the shop, of the tools a neighbour can borrow from it, and of how long each may be kept. ".repeat(times || 2)).join("\n\n");

const menu = (page) => page.locator("#passage-menu");
const items = (page) => menu(page).getByRole("menuitem");
const about = (page) => page.locator(".passage-menu-about");
const button = (page) => page.locator(".highlight-actions button");
const chosen = (page) => page.locator(".passage[data-selected]");
const passageAt = (page, address) => page.locator(`#document-formatted .passage[data-address="${address}"]`);

// highlighted is the words highlighted, without the page's own marks and buttons
// among them.
const highlighted = (page) => page.evaluate(() => {
  const own = Array.from(document.querySelectorAll("#document-formatted :is(.passage-mark, .passage-actions, .highlight-actions)")).filter((element) => !element.hidden);
  own.forEach((element) => { element.hidden = true; });
  const words = window.getSelection().toString().trim();
  own.forEach((element) => { element.hidden = false; });
  return words;
});

// opened opens the long document, with held.change applied to each reading.
async function opened(page, held) {
  await page.route(new RegExp(reading + "$"), async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    body.text = body.text.replace("## 17. The tree page", "## Before the tree\n\n" + filler(1) + "\n\n## 17. The tree page") + "\n\n## After the tree\n\n" + filler(21, 4);
    await route.fulfill({ response, json: held && held.change ? held.change(body) : body });
  });
  await page.route("**/api/passage-thread?*", (route) => route.fulfill({ json: { document: "documents-pass",
    passage: new URL(route.request().url()).searchParams.get("passage"), messages: [], waiting: false } }));
  await openSample(page, "documents", "/documents/documents-pass");
  await expect(page.locator("#page")).toHaveAttribute("data-formatted", "available");
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
  // How often the menu opened is counted as it happens.
  await page.evaluate(() => {
    window.menuOpened = 0;
    new MutationObserver(() => { window.menuOpened += document.getElementById("passage-menu").hidden ? 0 : 1; })
      .observe(document.getElementById("passage-menu"), { attributes: true, attributeFilter: ["hidden"] });
  });
}

// spot is where a letter of the text is drawn: the first of the words, or the
// last with end. block scrolls its line to that part of the window first.
async function spot(page, words, end, block) {
  return page.evaluate(([words, end, block]) => {
    const walker = document.createTreeWalker(document.getElementById("document-formatted"), NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const at = node.data.indexOf(words);
      if (at >= 0) {
        const range = document.createRange();
        range.setStart(node, end ? at + words.length - 1 : at);
        range.setEnd(node, end ? at + words.length : at + 1);
        if (block !== undefined) {
          window.scrollBy(0, range.getBoundingClientRect().top - block);
        }
        const box = range.getBoundingClientRect();
        return { x: end ? box.right - 1 : box.left + 1, y: box.top + box.height / 2 };
      }
    }
    throw new Error("no text says " + words);
  }, [words, end, block]);
}

// drag highlights from the first words to the last with the mouse, and leaves
// the button held where held is set.
async function drag(page, from, to, block, held) {
  const start = await spot(page, from, false, block === undefined ? 300 : block);
  const end = await spot(page, to, true);
  await page.mouse.move(start.x, start.y);
  await page.mouse.down();
  await page.mouse.move(end.x, end.y, { steps: 8 });
  if (!held) {
    await page.mouse.up();
  }
}

// byScript highlights as the keyboard does, with no pointer.
async function byScript(page, from, to) {
  await page.evaluate(([from, to]) => {
    const walker = document.createTreeWalker(document.getElementById("document-formatted"), NodeFilter.SHOW_TEXT);
    let start = null;
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      if (!start && node.data.includes(from)) {
        start = [node, node.data.indexOf(from)];
      }
      if (start && node.data.includes(to)) {
        node.parentElement.scrollIntoView({ block: "center" });
        window.getSelection().setBaseAndExtent(start[0], start[1], node, node.data.indexOf(to) + to.length);
        return;
      }
    }
  }, [from, to]);
}

// clear is that an element is wholly in the window and lies over none of the
// highlighted words.
async function clear(page, element) {
  await expect(element).toBeVisible();
  expect(await element.evaluate((shown) => {
    const box = shown.getBoundingClientRect();
    // Only the document's own text is measured: the button stands in the page
    // among the highlighted passages, so the whole range takes in its box too.
    const range = window.getSelection().getRangeAt(0);
    const lines = [];
    const walker = document.createTreeWalker(document.getElementById("document-formatted"), NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      if (range.intersectsNode(node) && !node.parentElement.closest(".highlight-actions, .passage-actions")) {
        const part = document.createRange();
        part.setStart(node, node === range.startContainer ? range.startOffset : 0);
        part.setEnd(node, node === range.endContainer ? range.endOffset : node.length);
        lines.push(...part.getClientRects());
      }
    }
    const over = lines.filter((line) => line.width > 0 &&
      line.left < box.right - 1 && line.right > box.left + 1 && line.top < box.bottom - 1 && line.bottom > box.top + 1);
    return { over: over.length, inside: box.left >= 0 && box.top >= 0 && box.right <= document.documentElement.clientWidth && box.bottom <= window.innerHeight };
  })).toEqual({ over: 0, inside: true });
}

// places is where every block of the text drawn stands on the page. The heading
// that repeats the title is left out of the text, so it stands nowhere.
const places = (page) => page.evaluate(() => Array.from(document.querySelectorAll("#document-formatted > :not(.highlight-actions, [hidden]), #document-formatted li"))
  .map((element) => { const box = element.getBoundingClientRect(); return [box.left + window.scrollX, box.top + window.scrollY, box.width, box.height].map(Math.round).join(); }));

const sizes = [
  { width: 1366, height: 850 },
  { width: 390, height: 844 },
];

for (const size of sizes) {
  test.describe(`highlighted words at ${size.width} by ${size.height}`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });
    test.beforeEach(async () => {
      test.skip(test.info().project.name !== "desktop", "this file sets its own two window sizes, so the desktop project runs them all");
    });

    test("a drag, a double click and a triple click each open the menu once, when they are finished, and move no text", async ({ page }) => {
      // The page's clock stands still but where runFor moves it, so how fast the
      // machine is never decides which click still belongs to the one before.
      await page.clock.install();
      await opened(page);
      await page.clock.pauseAt(await page.evaluate(() => Date.now() + 10000));
      const before = await places(page);
      await drag(page, "Every branch", "a caret", 300, true);
      await page.clock.runFor(700);
      await expect(menu(page)).toBeHidden();
      await expect(button(page)).toHaveCount(0);
      await page.mouse.up();
      await page.clock.runFor(700);
      await clear(page, menu(page));
      await expect(items(page)).toHaveText(actionNames);
      await expect(about(page)).toHaveText("“The Design Documents page shows the tree. Every…”");
      await expect(button(page)).toBeHidden();
      expect(await places(page)).toEqual(before);
      expect(await page.evaluate(() => window.menuOpened)).toBe(1);

      for (const [clicks, words] of [[2, "branch"], [3, "The Design Documents page shows the tree. Every branch opens and closes with a caret."]]) {
        await page.keyboard.press("Escape");
        await page.evaluate(() => { window.getSelection().removeAllRanges(); });
        await expect(button(page)).toHaveCount(0);
        await page.evaluate(() => { window.menuOpened = 0; });
        const at = await spot(page, "branch opens", false, 300);
        await page.mouse.move(at.x + 4, at.y);
        for (let click = 1; click <= clicks; click += 1) {
          await page.mouse.down({ clickCount: click });
          await page.mouse.up({ clickCount: click });
          if (click < clicks) {
            await page.clock.runFor(150);
            await expect(menu(page), "between clicks").toBeHidden();
          }
        }
        await page.clock.runFor(700);
        await clear(page, menu(page));
        expect(await highlighted(page)).toBe(words);
        expect(await page.evaluate(() => window.menuOpened), clicks + " clicks").toBe(1);
        expect(await places(page)).toEqual(before);
        await expect(chosen(page), "highlighting selects no passage").toHaveCount(0);
      }
    });

    test("the menu covers none of the words at the top, the bottom and the right edge of the window, nor a highlight most of it tall, and scrolls with them", async ({ page }) => {
      await opened(page);
      for (const [from, to, block] of [["Every branch", "a caret", 40], ["Every branch", "a caret", size.height - 70], ["Paragraph 21", "Paragraph 22", 60],
        ["Paragraph 11", "Paragraph 14", 60]]) {
        await drag(page, from, to, block);
        await clear(page, menu(page));
        await page.keyboard.press("Escape");
        await clear(page, button(page));
        expect(await page.evaluate(() => window.getSelection().toString()), "the button's own word is not among the words copied").not.toContain("Actions");
        // A press on words still highlighted would pick them up to move them.
        await page.evaluate(() => window.getSelection().removeAllRanges());
      }
      // The end of a line, beside the window's right edge on a phone.
      const edge = await page.evaluate(() => {
        const element = document.querySelector("#document-formatted p.passage:last-of-type");
        window.scrollBy(0, element.getBoundingClientRect().top - 300);
        const range = document.createRange();
        range.selectNodeContents(element.firstChild);
        const longest = Array.from(range.getClientRects()).reduce((most, line) => line.right > most.right ? line : most);
        return { x: longest.right - 1, y: longest.top + longest.height / 2 };
      });
      await page.mouse.move(edge.x - 60, edge.y);
      await page.mouse.down();
      await page.mouse.move(edge.x, edge.y, { steps: 4 });
      await page.mouse.up();
      await clear(page, menu(page));

      const apart = () => page.evaluate(() => document.getElementById("passage-menu").getBoundingClientRect().top - window.getSelection().getRangeAt(0).getBoundingClientRect().top);
      const was = await apart();
      await page.evaluate(() => window.scrollBy(0, 90));
      expect(Math.abs(await apart() - was)).toBeLessThanOrEqual(1);
    });

    test("the words can be copied with the menu open, Escape and a click elsewhere close it, the button opens it again, and clearing the highlight takes both", async ({ page }) => {
      await opened(page);
      await page.evaluate(() => document.addEventListener("copy", () => { window.copied = window.getSelection().toString(); }));
      const focus = () => page.evaluate(() => document.activeElement.getAttribute("data-address"));
      await drag(page, "Every branch", "a caret");
      await expect(menu(page)).toBeVisible();
      expect(await focus(), "the keyboard stays in the text").toBe(caret);
      await page.keyboard.press("ControlOrMeta+c");
      expect(await page.evaluate(() => window.copied || window.getSelection().toString())).toBe("Every branch opens and closes with a caret");
      await expect(menu(page)).toBeVisible();

      await page.keyboard.press("Escape");
      await expect(menu(page)).toBeHidden();
      await expect(button(page)).toBeVisible();
      expect(await highlighted(page)).toBe("Every branch opens and closes with a caret");
      await button(page).click();
      await expect(menu(page)).toBeVisible();
      await expect(button(page)).toBeHidden();

      // Tab goes into it, and Escape from there back to the button.
      await page.keyboard.press("Tab");
      await expect(items(page).first()).toBeFocused();
      await page.keyboard.press("ArrowDown");
      await expect(items(page).nth(1)).toBeFocused();
      await page.keyboard.press("Escape");
      await expect(button(page)).toBeFocused();
      expect(await highlighted(page)).toBe("Every branch opens and closes with a caret");
      await button(page).click();

      // A press that keeps the highlight closes only the menu.
      await page.locator("#document-title").dispatchEvent("pointerdown");
      await page.locator("#document-title").dispatchEvent("pointerup");
      await expect(menu(page)).toBeHidden();
      await expect(button(page)).toBeVisible();
      await button(page).click();
      const other = await spot(page, "Paragraph 20");
      await page.mouse.click(other.x + 60, other.y);
      await expect(menu(page)).toBeHidden();
      await expect(button(page)).toHaveCount(0);
      await expect(page.locator("#side"), "it chose nothing in the menu").toBeHidden();

      await drag(page, "Every branch", "a caret");
      await expect(menu(page)).toBeVisible();
      await page.evaluate(() => window.getSelection().removeAllRanges());
      await expect(menu(page)).toBeHidden();
      await expect(button(page)).toHaveCount(0);
    });

    test("a second highlight in another passage moves the menu there and names it, and a right click on the words opens the same menu", async ({ page }) => {
      await opened(page);
      await drag(page, "Every branch", "a caret");
      await expect(about(page)).toContainText("The Design Documents page");
      const first = await menu(page).boundingBox();
      await drag(page, "Paragraph 20", "20 of the shop", 500);
      await expect(about(page)).toHaveText("“Paragraph 20 of the shop. It says something…”");
      expect((await menu(page).boundingBox()).y).not.toBe(first.y);
      await clear(page, menu(page));
      await page.keyboard.press("Escape");
      const on = await spot(page, "20 of the shop");
      await page.mouse.click(on.x, on.y, { button: "right" });
      await expect(menu(page)).toBeVisible();
      await expect(items(page)).toHaveText(actionNames);
      await expect(about(page)).toHaveText("“Paragraph 20 of the shop. It says something…”");
      await clear(page, menu(page));
      expect(await highlighted(page)).toBe("Paragraph 20 of the shop");
      await expect(chosen(page)).toHaveCount(0);
    });

    test("a highlight over three passages is asked about whole, with words already typed kept and the quote before it replaced", async ({ page }) => {
      await opened(page);
      const quoted = page.locator("#thread-highlight-words");
      await drag(page, "Every branch", "a caret");
      await items(page).first().click();
      await expect(quoted).toHaveText("“Every branch opens and closes with a caret”");
      await page.locator("#thread-box").fill("Why both?");
      await page.locator("#side-switch").click();
      await drag(page, "with a caret", "then its size");
      await expect(about(page)).toHaveText("“The Design Documents page shows the tree. Every…”");
      const words = await highlighted(page);
      for (const each of ["with a caret.", "What a line shows", "built first", "then its state", "then its size"]) {
        expect(words).toContain(each);
      }
      await items(page).first().click();
      await expect(page.locator("#thread-box")).toBeFocused();
      await expect(page.locator("#thread-box")).toHaveValue("Why both?");
      await expect(quoted).toHaveText("“" + words + "”");
      await expect(chosen(page)).toHaveAttribute("data-address", caret);

      // Too many words to send are said to be, by how many, and are kept.
      await page.locator("#side-switch").click();
      await byScript(page, "Paragraph 21", "Paragraph 40 of the shop");
      await button(page).click();
      await items(page).first().click();
      const long = (await highlighted(page)).length;
      expect(long).toBeGreaterThan(8192);
      await expect(page.locator(".highlight-actions p")).toHaveText("The words you highlighted are " + long.toLocaleString("en-US") + " letters long, " +
        (long - 8192).toLocaleString("en-US") + " more than one question can carry. Highlight fewer and ask again.");
      await expect(page.locator(".highlight-actions p")).toBeInViewport({ ratio: 1 });
      expect((await highlighted(page)).length).toBe(long);
      await expect(page.locator("#side")).toBeHidden();
    });

    test("Suggest an edit opens with the words selected, and an edit already begun is opened as it was left", async ({ page }) => {
      await opened(page);
      await drag(page, "Every branch", "a caret");
      await items(page).nth(1).click();
      const editor = page.locator(".passage-editor textarea").first();
      await expect(editor).toBeFocused();
      expect(await editor.evaluate((box) => box.value.slice(box.selectionStart, box.selectionEnd))).toBe("Every branch opens and closes with a caret");
      await editor.fill("The page shows the tree. Every branch folds.");
      await page.waitForTimeout(300);
      await expect(button(page), "nothing is offered in the editor").toHaveCount(0);
      await editor.evaluate((box) => box.setSelectionRange(0, 8));
      await page.waitForTimeout(300);
      await expect(button(page)).toHaveCount(0);
      await expect(menu(page)).toBeHidden();
      await editor.press("Escape");
      await drag(page, "Every branch", "a caret");
      await items(page).nth(1).click();
      await expect(editor).toHaveValue("The page shows the tree. Every branch folds.");

      // The mark of the edit stands among the words and is none of them.
      await editor.press("Escape");
      await expect(passageAt(page, caret).locator(".passage-edit-mark")).toHaveText("Your edit: not submitted");
      await byScript(page, "Every branch", "After the tree");
      await button(page).click();
      await items(page).first().click();
      const quoted = page.locator("#thread-highlight-words");
      await expect(quoted).toContainText("Every branch");
      await expect(quoted).toContainText("After the tree");
      await expect(quoted).not.toContainText("Your edit:");
    });

    test("in a heading and in a code block only Ask about this is offered, and it asks beside the passage above", async ({ page }) => {
      await opened(page);
      for (const [from, to, quote, above] of [["a line shows", "a line shows", "a line shows", caret], ["yoyo document", "document due", "yoyo document due", "what-a-line-shows/5"]]) {
        await drag(page, from, to);
        await expect(items(page)).toHaveText(["Ask about this"]);
        await expect(about(page)).toContainText("These words are in no passage.");
        await clear(page, menu(page));
        await items(page).first().click();
        await expect(page.locator("#thread-highlight-words")).toHaveText("“" + quote + "”");
        await expect(page.locator("#thread-box")).toBeFocused();
        await expect(chosen(page)).toHaveAttribute("data-address", above);
        await page.locator("#side-switch").click();
      }
      // Three clicks on a heading take in none of the passage under it.
      const at = await spot(page, "After the tree", false, 300);
      await page.mouse.click(at.x + 4, at.y, { clickCount: 3 });
      await expect(items(page)).toHaveText(["Ask about this"]);
    });

    test("highlighting leaves the chosen passage and the thread as they were, and choosing an entry changes them", async ({ page }) => {
      test.skip(size.width < 900, "on a phone the thread stands in place of the text");
      await page.clock.install();
      await opened(page);
      await passageAt(page, caret).click();
      await page.locator(".passage-actions button").click();
      await items(page).first().click();
      const quote = page.locator("#side-quote");
      await expect(quote).toContainText("Every branch");
      const same = async () => {
        await page.waitForTimeout(400);
        await expect(chosen(page)).toHaveAttribute("data-address", caret);
        await expect(quote).toContainText("Every branch");
      };
      await drag(page, "then its state", "then its state");
      await same();
      await page.keyboard.press("Escape");
      await page.evaluate(() => window.getSelection().removeAllRanges());
      const at = await spot(page, "its size");
      // The page's clock is held, so a slow machine cannot part the two clicks.
      await page.clock.pauseAt(await page.evaluate(() => Date.now() + 10000));
      await page.mouse.dblclick(at.x + 40, at.y);
      await page.clock.runFor(700);
      await page.clock.resume();
      await expect(about(page)).toHaveText("“then its size”");
      await same();
      await items(page).last().click();
      await expect(chosen(page)).toHaveAttribute("data-address", "what-a-line-shows/3");
      await expect(quote).toHaveText("then its size");
      await expect(page.locator("#passage-note")).toContainText("then its size");

      // Words highlighted in the conversation offer nothing.
      await page.evaluate(() => window.getSelection().selectAllChildren(document.getElementById("side-passage")));
      await page.waitForTimeout(300);
      await expect(button(page)).toHaveCount(0);
      await expect(menu(page)).toBeHidden();
    });

    test("words highlighted by keyboard or by touch get the button, which Tab reaches, and the menu does not open by itself", async ({ page }) => {
      await opened(page);
      const before = await places(page);
      await passageAt(page, caret).focus();
      await byScript(page, "Every branch", "a");
      for (let letter = 0; letter < 3; letter += 1) {
        await page.keyboard.press("Shift+ArrowRight");
      }
      await clear(page, button(page));
      await page.waitForTimeout(600);
      await expect(menu(page)).toBeHidden();
      await page.keyboard.press("Tab");
      await expect(button(page)).toBeFocused();
      await page.keyboard.press("Enter");
      await expect(items(page).first()).toBeFocused();
      await page.keyboard.press("Tab");
      await expect(menu(page)).toBeHidden();
      // Tab goes on into the text from there, and not round to the button.
      expect(await page.evaluate(() => document.activeElement.closest("#document-formatted, .highlight-actions") !== null)).toBe(true);
      await expect(button(page)).not.toBeFocused();
      expect(await places(page)).toEqual(before);

      // A long press ends the press by itself when words are highlighted.
      await page.evaluate(() => window.getSelection().removeAllRanges());
      const touch = (kind) => passageAt(page, caret).dispatchEvent(kind, { pointerType: "touch", bubbles: true });
      await touch("pointerdown");
      await byScript(page, "Every branch", "a caret");
      await page.waitForTimeout(300);
      await expect(button(page)).toHaveCount(0);
      await touch("pointercancel");
      await clear(page, button(page));
      await page.waitForTimeout(600);
      await expect(menu(page)).toBeHidden();
      await button(page).click();
      await clear(page, menu(page));
    });

    test("a new reading of the page keeps the highlight and the menu", async ({ page }) => {
      await page.clock.install();
      const held = {};
      await opened(page, held);
      await drag(page, "Every branch", "a caret");
      await expect(menu(page)).toBeVisible();
      for (const change of [(body) => ({ ...body, threads: [{ address: caret, messages: 2 }], passages: body.passages.map((each) => ({ ...each, agreed: true })) }),
        (body) => ({ ...body, text: body.text + "\n\nOne more paragraph." })]) {
        held.change = change;
        let read = false;
        const heard = (request) => { read = read || new URL(request.url()).pathname === reading; };
        page.on("requestfinished", heard);
        await expect.poll(async () => { await page.clock.runFor(1000); return read; }, { intervals: [20], timeout: 20000 }).toBe(true);
        page.off("requestfinished", heard);
        await page.clock.runFor(1000);
        expect(await highlighted(page)).toContain("Every branch opens and closes with a caret");
        await expect(menu(page)).toBeVisible();
      }
      await expect(passageAt(page, caret).locator(".passage-thread-mark")).toHaveCount(1);
      await expect(page.locator("#document-moved")).toBeVisible();
      await clear(page, menu(page));
      await items(page).first().click();
      await expect(page.locator("#thread-highlight-words")).toHaveText("“Every branch opens and closes with a caret”");
    });
  });
}
