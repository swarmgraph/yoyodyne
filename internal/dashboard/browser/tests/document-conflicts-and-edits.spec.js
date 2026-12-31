// On a document's page: the Conflicts view's lists of agreed passages the
// product breaks and passages not checked, the evidence an edit recorded as
// already true names, what the editor says of changes already waiting to the
// passage, what the Changes view says each change set in motion, the document's
// title being shown once, and what the page says of an
// edit submitted from a passage the reader has since left. It runs in the desktop project, at 1366 by
// 850 and at 390 by 844, as document-page.spec.js does, on the documents
// sample. The document is made as long as docs/overview.md, and what the tests
// need of its records is answered here in the shapes the dashboard serves.
"use strict";

const { expect } = require("@playwright/test");
const { test, openSample } = require("../samples");

const sizes = [
  { name: "wide", width: 1366, height: 850 },
  { name: "narrow", width: 390, height: 844 },
];

const id = "sample-goals";
// The passage edited, one above it with a conversation, and what each says.
const queue = "goals/2";
const lend = "goals/1";
const queueSays = "When two neighbours ask for the same tool, the one who asked first is offered it first.";

const passageAt = (page, address) => page.locator(`#document-formatted .passage[data-address="${address}"]`);
const editMark = (page, address) => passageAt(page, address).locator(":scope > .passage-edit-mark");
const threadMark = (page, address) => passageAt(page, address).locator(":scope > .passage-thread-mark:not(.passage-edit-mark)");
const editor = (page) => page.locator(".passage-editor");
const words = (page) => editor(page).locator("textarea").first();
const told = (page) => page.locator("#side-edits .side-edit");
const commit = "8f2c4e1a9b7d3c5e6f708192a3b4c5d6e7f80912";

const filler = Array.from({ length: 40 }, (_, at) => `Paragraph ${at + 1} before the goals. ` +
  "It says something of the shop, of the tools a neighbour can borrow from it, and of how long each may be kept. ".repeat(2)).join("\n\n");

// long makes the document as long as the overview, with its goals after two
// screens of text.
async function long(page) {
  await page.route(new RegExp("/api/documents/" + id + "$"), async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    body.text = body.text.replace("## Goals", "## Before the goals\n\n" + filler + "\n\n## Goals");
    body.threads = [{ address: lend, messages: 2, replied_at: "2026-12-27T18:01:00Z" }];
    await route.fulfill({ response, json: body });
  });
}

async function opened(page) {
  await openSample(page, "documents", "/documents/" + id);
  await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
}

async function choose(page, action) {
  await page.locator(".passage-actions button").click();
  await page.locator("#passage-menu").getByRole("menuitem", { name: action, exact: true }).click();
}

async function pick(page, address) {
  await passageAt(page, address).focus();
  await passageAt(page, address).press("Enter");
  await expect(passageAt(page, address)).toHaveAttribute("data-selected", "true");
}

// begin selects a passage and takes one action from its menu, with the sidebar
// hidden first where its conversation opened in place of the text, on a phone.
async function begin(page, address, action) {
  await pick(page, address);
  if (page.viewportSize().width < 900 && await page.locator("#side").isVisible()) {
    await page.locator("#side-switch").press("Escape");
    await expect(page.locator("#side")).toBeHidden();
  }
  await choose(page, action);
}

const readable = (locator) => locator.evaluate((element) => {
  const canvas = document.createElement("canvas").getContext("2d");
  const [ink, paper] = ["color", "backgroundColor"].map((name) => {
    canvas.fillStyle = getComputedStyle(element)[name];
    canvas.fillRect(0, 0, 1, 1);
    const [r, g, b] = Array.from(canvas.getImageData(0, 0, 1, 1).data).map((v) => (v / 255 <= 0.03928 ? v / 255 / 12.92 : Math.pow((v / 255 + 0.055) / 1.055, 2.4)));
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  });
  return (Math.max(ink, paper) + 0.05) / (Math.min(ink, paper) + 0.05);
});
const nothingOffTheSide = (page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth);

// standing is one passage of either list, as the dashboard serves it.
const failedCheck = { name: "queue order", kind: "check", what: "A check of the main branch: make queue-check", state: "Failed", says: "It failed. The tests it named: TestFirstAsked.",
  at: "2026-12-21T18:00:00Z", commit: "8d".repeat(20), of: "the main branch, on this machine" };
const broken = { passage: "p2.1", heading: "Goals", opens: "[fair-queue] When two neighbours ask for the same…", state: "Not met",
  says: "Of 1 piece of evidence named for this passage, 1 failed.", evidence: [failedCheck],
  unknown: ["Which change broke “queue order”, and whether this passage is what failed in it."], next: "The Lead Product Manager, who admits the work that corrects it." };
const unnamed = (passage, opens) => ({ passage, heading: "Goals", opens, state: "Not checked", says: "No evidence is named for this passage yet, so nothing has been checked for it.",
  evidence: [], unknown: ["What the product does about it: no test, check or review is named against it."], next: "The Lead Product Manager, who owns this document and names the evidence for its passages." });
const waiting = { ...unnamed("p1.1", "[lend-tools] A neighbour can borrow a tool for…"), says: "Of 1 piece of evidence named for this passage, 1 is not checked (the check was skipped).",
  evidence: [{ name: "notice sent", kind: "check", what: "A check of the main branch: notice-sent", state: "Not checked", reason: "the check was skipped", says: "The forge skipped it." }],
  unknown: ["What “notice sent” would show: the check was skipped."], next: "The harness, at the next run of the check “notice sent” names on the main branch." };

for (const size of sizes) {
  test.describe(`conflicts, evidence and submitted edits on a document's page at ${size.width} by ${size.height}`, () => {
    test.use({ viewport: { width: size.width, height: size.height } });
    const wide = size.width >= 900;

    test.beforeEach(async ({ page }) => {
      test.skip(test.info().project.name !== "desktop", "this file sets its own two window sizes, so the desktop project runs them all");
      // A time is written without its year only in the year the page is read in,
      // so the page's clock stays beside the sample's times.
      await page.clock.setFixedTime(new Date("2026-12-28T18:00:00Z"));
      await long(page);
    });

    test("Conflicts lists the passages the product breaks first and the ones not checked last, folded with their count, and each opens its passage", async ({ page }) => {
      const answer = { json: { commit, says: "Of 14 agreed passages here: 1 has evidence that failed, 0 verified, 13 not checked.", broken: [broken],
        not_checked: [waiting, ...Array.from({ length: 12 }, (_, at) => unnamed("before-the-goals/" + (at + 20), "Paragraph " + (at + 20)))],
        contradicted: { "p1.1": { state: "Partly met", says: "Of 4 pieces of evidence named for this passage, 1 passed, 3 are not checked." } } } };
      await page.route(`**/api/documents/${id}/standings`, (route) => route.fulfill(answer));
      await opened(page);
      const conflicts = page.locator("#conflicts");
      const open = () => page.getByRole("button", { name: "Conflicts", exact: true }).click();
      await open();
      await expect(conflicts.locator("h4")).toHaveText(["Agreed passages the product breaks: 1", /^Documents that disagree: [1-9]/,
        "Work based on an older revision, or naming a removed passage: 2", "Passages not checked: 13"]);
      await expect(conflicts).toContainText("Of 14 agreed passages here: 1 has evidence that failed");
      await expect(conflicts).not.toContainText("not listed here yet");

      const first = conflicts.locator("#conflicts-broken li.view-entry").first();
      for (const says of ["An agreed passage the product breaks", "Under “Goals”: “[fair-queue]", "This passage: Not met", "queue order. A check of the main branch: make queue-check", "It failed. The tests it named: TestFirstAsked.",
        "at commit 8d8d8d8d8d8d", "Which change broke “queue order”", "Who moves it next: The Lead Product Manager, who admits the work that corrects it."]) {
        await expect(first).toContainText(says);
      }
      // The two kinds already listed are still there, and a contradiction gives
      // the state of its passage that has evidence.
      await expect(conflicts.locator("#conflicts-flagged .view-entry")).toHaveCount(2);
      const disagree = conflicts.locator(".view-entry", { hasText: "This document and Yoyodyne (overview)" });
      await expect(disagree).toContainText("Evidence is named for the passage in Sample goals (goals). Its state is Partly met. Of 4 pieces of evidence");

      const fold = conflicts.getByRole("button", { name: /Passages not checked: [0-9]+$/ });
      const unchecked = conflicts.locator("#conflicts-unchecked li.view-entry").filter({ visible: true });
      await expect(fold).toHaveAttribute("aria-expanded", "false");
      await expect(unchecked).toHaveCount(0);
      await fold.press("Enter");
      await expect(unchecked).toHaveCount(10);
      for (const says of ["An agreed passage not checked", "This passage: Not checked", "Not checked: the check was skipped", "What “notice sent” would show: the check was skipped.", "Who moves it next: The harness, at the next run"]) {
        await expect(unchecked.first()).toContainText(says);
      }
      await expect(unchecked.nth(1)).toContainText("No evidence is named for this passage yet");
      await expect(unchecked.nth(1)).toContainText("Who moves it next: The Lead Product Manager, who owns this document");
      await conflicts.getByRole("button", { name: "Show all 13 passages" }).click();
      await expect(unchecked).toHaveCount(13);
      expect(await nothingOffTheSide(page), "nothing runs off the side").toBe(true);

      for (const [entry, address] of [[unchecked.first(), lend], [first, queue]]) {
        await entry.getByRole("button", { name: /^Open the passage/ }).press("Enter");
        await expect(page.locator("#side")).toBeHidden();
        await expect(passageAt(page, address)).toHaveAttribute("data-selected", "true");
        await expect(passageAt(page, address)).toBeFocused();
        await expect(passageAt(page, address)).toBeInViewport();
        await open();
        if (await fold.getAttribute("aria-expanded") === "false") {
          await fold.click();
        }
      }

      // A list read at another commit than the text never opens a passage by its
      // place, and one that could not be read says so.
      await page.locator("#side-switch").press("Escape");
      answer.json = { ...answer.json, commit: "b".repeat(40), broken: [], not_checked: [waiting, unnamed("goals/2", "Something else")] };
      await open();
      await fold.click();
      await expect(conflicts.locator("h4").first()).toHaveText("Agreed passages the product breaks: 0");
      await expect(unchecked.nth(0).getByRole("button", { name: /^Open the passage/ })).toHaveCount(1);
      await expect(unchecked.nth(1).getByRole("button")).toHaveCount(0);
      await expect(unchecked.nth(1)).toContainText("this passage has no identity to find it by");
      await page.locator("#side-switch").press("Escape");
      Object.assign(answer, { status: 503, json: { error: "git did not answer" } });
      await open();
      await expect(conflicts.locator("h4").first()).toHaveText("Agreed passages the product breaks: could not be read");
      await expect(conflicts).toContainText("could not be read: git did not answer. Opening this list again asks again.");
      await expect(disagree).toContainText("Its state could not be read.");
    });

    test("Conflicts gives the states the dashboard works out from the document's evidence", async ({ page }) => {
      await opened(page);
      await page.getByRole("button", { name: "Conflicts", exact: true }).click();
      const conflicts = page.locator("#conflicts");
      await expect(conflicts.locator("h4").first()).toHaveText("Agreed passages the product breaks: 0");
      await expect(conflicts.locator("h4").last()).toHaveText("Passages not checked: 0");
      await expect(conflicts).toContainText("Of 2 agreed passages here: 0 have evidence that failed, 1 verified, 1 partly met, with nothing failed and a piece not checked, 0 not checked.");
      await expect(conflicts.locator(".view-entry", { hasText: "This document and Yoyodyne (overview)" })).toContainText("Its state is Partly met.");
    });

    test("an edit recorded as already true names each piece of evidence and leads to what it came to, or gives the role's words", async ({ page }) => {
      const edit = (more) => ({ revision: 3, state: "recorded", outcome: "already-true", after: "A neighbour can borrow a tool for a week", ...more });
      let edits = [edit({ names: "loan length, due notice", evidence: [{ name: "loan length" }, { name: "due notice" }] })];
      await page.route(`**/api/documents/${id}/outcomes?*`, (route) => route.fulfill({ json: { commit, passage: "p1.1", agreed: true, edits } }));
      await opened(page);
      const entry = page.locator("#outcome .view-entry");
      const show = async () => {
        await begin(page, lend, "What became of its edits");
        await expect(entry).toHaveCount(1);
      };
      await show();
      await expect(entry.locator("li")).toHaveText(["loan length", "due notice"]);
      await expect(entry).not.toContainText("checked");
      await entry.getByRole("button", { name: "See what this evidence came to" }).press("Enter");
      await expect(page.locator("#verification")).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#side-quote")).toContainText("A neighbour can borrow a tool");
      await expect(page.locator("#verification-entries")).toContainText("loan length");
      await page.locator("#side-switch").press("Escape");

      edits = [edit({ names: "loan length, old count", evidence: [{ name: "loan length" }, { name: "old count", gone: true }] })];
      await show();
      await expect(entry.locator("li")).toHaveText(["loan length", "old count. This piece of evidence has since been taken out of the document."]);
      await page.locator("#side-switch").press("Escape");

      edits = [edit({ names: "the loan check passed" })];
      await show();
      await expect(entry).toContainText("Evidence, in the role's words: “the loan check passed”. These words are as the role wrote them, and have not been checked.");
      await expect(entry.getByRole("button")).toHaveCount(0);
    });

    // changed answers the Changes list with one change of the passages given, each
    // as [what the change says, what became of it], and counts what is asked.
    async function changed(page, passages, more = {}) {
      const landed = "a1".repeat(20);
      const asked = [];
      await page.route("**/api/document-changes?*", (route) => route.fulfill({ json: { commit, landings: [{ commit: landed, at: "2026-12-20T18:00:00Z", revision: 9, passages: passages.map(([change]) => ({ what: "reworded", before: "x", after: "y", ...change })) }] } }));
      await page.route(`**/api/documents/${id}/change-outcomes`, (route) => {
        asked.push(route.request().url());
        return route.fulfill(more.answer || { json: { commit, landings: { [landed]: passages.map(([, entry]) => entry) }, ...more } });
      });
      await opened(page);
      await page.locator("#open-changes").click();
      await expect(page.locator("#changes")).toHaveAttribute("data-state", "ready");
      return asked;
    }
    const recorded = (outcome, names, more) => ({ agreed: true, edit: { revision: 9, state: "recorded", outcome, names }, ...more });
    const work = (identifier, title, landed) => ({ id: identifier, title, state: "Not finished", says: "", landed });

    test("Changes says under each passage what became of the edit, the work it names and whether that landed, in one request and ten passages at a time", async ({ page }) => {
      const lent = { passage: "p1.1" };
      const passages = [
        [lent, { agreed: true, edit: { revision: 9, state: "recorded", outcome: "open", moves: "architect", opened: "2026-12-20T10:00:00Z" } }],
        [lent, recorded("already-true", "the loan check passed")],
        [lent, recorded("existing-work", "ex-1", { item: work("ex-1", "Lend a tool for a week", [{ commit: "b".repeat(40), at: "2026-12-21T18:30:00Z", says: "" }]) })],
        [lent, recorded("new-work", "ex-2", { item: work("ex-2", "Remind a neighbour the day before " + "a tool is due ".repeat(8)) })],
        [lent, recorded("replaced", "10")],
        [lent, recorded("declined", "too long a loan")],
        [lent, recorded("wording-only")],
        [lent, { agreed: true, edit: { revision: 1, state: "before-outcomes" } }],
        [lent, { agreed: true, edit: { revision: 8, state: "not-recorded" } }],
        [{ passage: "sample-goals/1" }, { agreed: false }],
        [lent, { agreed: true, unread: "the document as the change at 5a5a5a5a5a5a left it: not held" }],
        [{ what: "removed", after: "" }, recorded("declined", "nobody asked for it")],
        [{ what: "removed", after: "" }, recorded("new-work", "ex-2", { item: work("ex-2", "Remind a neighbour") })],
      ];
      const asked = await changed(page, passages, { merges_not_read: 4704 });
      const became = page.locator("#changes-new .view-became");
      await expect(became).toHaveCount(10);
      await page.getByRole("button", { name: "Show all 13 changed passages" }).click();
      await expect(became).toHaveCount(13);
      const says = [
        ["Outcome: Open, with no outcome yet. Who moves it next: the architect."], ["Outcome: Satisfied, with evidence"],
        ["Outcome: Covered by existing work", "Lend a tool for a week (ex-1)", "State: Not finished", "A change for it landed Dec 21, 10:30 PST."],
        ["Outcome: New work", "(ex-2)", "State: Not finished", "No landed change for it was found. 4704 older merge commits were not read."],
        ["Outcome: Superseded. Replaced by revision 10."], ["Outcome: Declined, with a reason"], ["Outcome: Wording only"],
        ["Outcome: Made before outcomes were kept"], ["Outcome: None recorded"], ["This is not an agreed passage, so no outcome is kept for it."],
        ["What became of this edit is not known. This could not be read: the document as the change at 5a5a5a5a5a5a left it: not held."],
        ["Outcome: Declined, with a reason", "Why it was declined: nobody asked for it"], ["Outcome: New work", "Remind a neighbour (ex-2)"],
      ];
      for (const [at, lines] of says.entries()) {
        for (const line of lines) {
          await expect(became.nth(at)).toContainText(line);
        }
      }
      for (const at of [7, 8, 9]) {
        await expect(became.nth(at)).not.toContainText("Open");
        await expect(became.nth(at)).not.toContainText("Satisfied");
      }
      // Only an outcome that names work leads to a delivery, and only where the
      // passage is still there.
      await expect(became.getByRole("button", { name: /^Its delivery: / })).toHaveCount(2);
      await expect(became.last().getByRole("button")).toHaveCount(1);
      expect(asked, "one request for every passage").toHaveLength(1);

      // Every button in the lines is reached by Tab, and nothing runs off the page.
      const buttons = became.locator("button");
      const count = await buttons.count();
      expect(count).toBe(5);
      const reached = new Set();
      await page.locator("#changes-new").focus();
      for (let press = 0; press < 40 && reached.size < count; press += 1) {
        await page.keyboard.press("Tab");
        const at = await buttons.evaluateAll((all) => all.indexOf(document.activeElement));
        if (at >= 0) {
          reached.add(at);
        }
      }
      expect(reached.size, "buttons Tab reaches").toBe(count);
      expect(await nothingOffTheSide(page), "nothing runs off the side").toBe(true);
      expect(await page.locator("#side").evaluate((side) => side.scrollWidth <= side.clientWidth), "nothing runs off the list").toBe(true);

      // The title opens the item's card.
      await page.route("**/api/items/ex-1", (route) => route.fulfill({ json: { id: "ex-1", title: "Lend a tool for a week", status: "open", priority: 2, description: "A week is enough." } }));
      await became.nth(2).getByRole("button", { name: "Lend a tool for a week (ex-1)" }).press("Enter");
      await expect(became.nth(2).locator(".waiting-item")).toContainText("Description: A week is enough.");
    });

    test("Changes names what could not be read of an edit and its work, and still lists the changes", async ({ page }) => {
      const named = [{ passage: "p1.1" }, recorded("new-work", "ex-1", { item: { id: "ex-1", title: "A work item whose title could not be read", state: "State could not be read", detail_key: "unreadable", says: "" } })];
      const more = { items_unread: "the work items: the tracker did not answer", landings_unread: "the merge queue's record of what landed: a made-up failure" };
      await changed(page, [named, [{ passage: "p2.1" }, recorded("wording-only")]], more);
      const became = page.locator("#changes-new .view-became");
      for (const line of ["Outcome: New work", "A work item whose title could not be read (ex-1)",
        "Its title and state are not known, because this could not be read: the work items: the tracker did not answer.",
        "Whether a change for it has landed is not known, because this could not be read: the merge queue's record of what landed: a made-up failure."]) {
        await expect(became.first()).toContainText(line);
      }
      await expect(became.last()).toHaveText("Outcome: Wording only");

      more.answer = { status: 503, json: { error: "git log did not answer" } };
      await page.locator("#side-switch").press("Escape");
      await page.locator("#open-changes").click();
      await expect(page.locator("#changes-new .view-change")).toHaveCount(2);
      await expect(became.first()).toHaveText("What became of this edit is not known. The outcomes could not be read: git log did not answer. Opening this list again asks again.");
    });

    test("Changes leads from an edit to its passage's delivery, and closing that goes back to the entry", async ({ page }) => {
      await opened(page);
      await page.locator("#open-changes").click();
      const entries = page.locator("#changes-new > .view-entries > .view-entry");
      // The sample's own records: one edit open, two settled, one older than outcomes.
      await expect(entries.nth(0).locator(".view-became")).toHaveText(["Outcome: Open, with no outcome yet. Who moves it next: the architect."]);
      await expect(entries.nth(1).locator(".view-became").first()).toHaveText("Outcome: Satisfied, with evidence");
      await expect(entries.nth(2).locator(".view-became")).toHaveText(["Outcome: Made before outcomes were kept"]);
      const offered = entries.nth(1).locator(".view-became").last();
      await expect(offered).toContainText("Offer a tool first to the one who asked first (yoyodyne-ifd.432.1)");
      const button = offered.getByRole("button", { name: /^Its delivery: / });
      const opens = async () => {
        await button.press("Enter");
        await expect(page.locator("#delivery")).toHaveAttribute("data-state", "ready");
        await expect(page.locator("#changes")).toBeHidden();
        await expect(page.locator("#side-quote")).toContainText("When two neighbours ask for the same tool");
        await expect(page.locator("#side-switch")).toHaveAttribute("aria-label", "Close this and go back to Changes");
      };
      for (const close of [() => page.keyboard.press("Escape"), () => page.locator("#side-switch").click()]) {
        await opens();
        await close();
        await expect(page.locator("#delivery")).toBeHidden();
        await expect(page.locator("#changes")).toBeVisible();
        await expect(button).toBeFocused();
        await expect(button).toBeInViewport();
        await expect(page.locator("#side-switch")).toHaveAttribute("aria-label", "Hide the conversation");
      }
      // From there, and from a delivery opened from the passage itself, closing
      // goes to the text.
      await page.keyboard.press("Escape");
      await expect(page.locator("#side")).toBeHidden();
      await expect(passageAt(page, queue)).toBeFocused();
      await choose(page, "Its delivery");
      await page.locator("#side-switch").press("Escape");
      await expect(page.locator("#side")).toBeHidden();
    });

    // submitted opens the editor on one passage, submits an edit, and clicks
    // another passage, whose conversation the sidebar then shows, before the
    // dashboard has answered. It gives what was posted, the conversation the
    // edit joins, and what answers the ask.
    async function submitted(page, edit) {
      const held = { posted: [], messages: [], answer: null };
      await page.route("**/api/passage-thread?*", async (route) => {
        const messages = new URL(route.request().url()).searchParams.get("passage") === queue ? held.messages :
          [{ from: "you", kind: "question", revision: "3", at: "2026-12-27T18:00:00Z", text: "Why a week?" }, { from: "lead-product-manager", kind: "reply", at: "2026-12-27T18:01:00Z", text: "It is long enough." }];
        await route.fulfill({ json: { document: id, passage: "", messages, waiting: false } });
      });
      const asks = [];
      await page.route("**/api/acts/ask", async (route) => {
        held.posted.push(JSON.parse(route.request().postData()).passage);
        await new Promise((answered) => asks.push(async (how) => { await how(route); answered(); }));
      });
      held.answers = async (how) => {
        await expect.poll(() => asks.length).toBeGreaterThan(0);
        await asks.shift()(how);
      };
      held.arrives = () => held.messages.push({ from: "you", kind: "edit", revision: "3", at: new Date().toISOString(), id: "page-" + held.posted.length,
        text: held.posted[held.posted.length - 1].edit, meaning: held.posted[held.posted.length - 1].meaning, change: "x" });
      await opened(page);
      await begin(page, queue, "Suggest an edit");
      await words(page).fill(edit);
      await editor(page).getByLabel("What you mean by it").fill("Fair to all.");
      await editor(page).getByRole("button", { name: "Submit the edit" }).click();
      await expect(editor(page).locator(".note")).toHaveText("Sending…");
      await passageAt(page, lend).click({ position: { x: 30, y: 12 } });
      await expect(page.locator("#thread-messages li")).toHaveCount(2);
      await expect(page.locator("#side-quote")).toContainText("A neighbour can borrow a tool");
      return held;
    }

    // stayed holds the page to the passage clicked: selected, and still the one
    // the sidebar shows.
    async function stayed(page) {
      await expect(page.locator(".passage[data-selected]")).toHaveAttribute("data-address", lend);
      await expect(page.locator("#side-quote")).toContainText("A neighbour can borrow a tool");
      await expect(page.locator("#thread-messages li")).toHaveCount(2);
      expect(await nothingOffTheSide(page), "nothing runs off the side").toBe(true);
    }

    async function toText(page) {
      if (!wide) {
        await page.locator("#side-switch").click();
        await expect(page.locator("#side")).toBeHidden();
      }
    }

    test("an edit refused after the reader went to another passage is said there, marked, and opens with its words and the reason", async ({ page }) => {
      const held = await submitted(page, "The one who asked first gets it.");
      await held.answers((route) => route.fulfill({ status: 403, json: { error: "your token has no grant to own intent" } }));
      await expect(told(page)).toHaveCount(1);
      await expect(told(page)).toContainText("Your edit of the passage under “Goals”, “[fair-queue] When two neighbours");
      await expect(told(page)).toContainText("was not submitted. Refused, so nothing was sent: your token has no grant to own intent");
      await expect(told(page)).toBeInViewport();
      await stayed(page);
      await toText(page);
      await expect(editMark(page, queue)).toHaveText("Your edit: not submitted");
      await expect(threadMark(page, queue)).toHaveCount(0);

      // The line leads to the passage, and its mark opens the edit.
      await told(page).getByRole("button", { name: "Go to the passage" }).click();
      await expect(told(page)).toHaveCount(0);
      await expect(passageAt(page, queue)).toHaveAttribute("data-selected", "true");
      await expect(passageAt(page, queue)).toBeInViewport();
      await editMark(page, queue).press("Enter");
      await expect(words(page)).toHaveValue("The one who asked first gets it.");
      await expect(words(page)).toBeFocused();
      await expect(editor(page).locator(".note")).toContainText("Refused, so nothing was sent: your token has no grant to own intent");
      expect(held.posted).toHaveLength(1);
    });

    test("an edit whose answer was lost is said to be not known, is sent once, and settles when its thread shows it", async ({ page }) => {
      const held = await submitted(page, "The one who asked first gets it.");
      await held.answers((route) => route.abort());
      await expect(told(page)).toContainText("It is not known whether your edit of the passage under “Goals”, “[fair-queue]");
      await expect(told(page)).toContainText("The passage's thread shows it if it was.");
      await stayed(page);
      await toText(page);
      await expect(editMark(page, queue)).toHaveText("Your edit: not known if sent");

      // It had arrived. Submitting again reads the thread first, and nothing is
      // sent twice.
      await editMark(page, queue).click();
      await expect(words(page)).toHaveValue("The one who asked first gets it.");
      await expect(editor(page).locator(".note")).toContainText("It is not known whether this was sent.");
      held.arrives();
      const submit = editor(page).getByRole("button", { name: "Submit the edit" });
      await words(page).fill("The one who asked first gets it, always.");
      await submit.click();
      await expect(editor(page).locator(".note")).toHaveText("Your edit had arrived, and is in the passage's thread. What you have written since is kept in this browser, and is not submitted.");
      await expect(submit).toHaveText("Submit the edit");
      await expect(submit).not.toHaveAttribute("aria-disabled");
      expect(held.posted).toHaveLength(1);
      await editor(page).getByRole("button", { name: "Cancel the edit" }).click();
      await expect(editor(page)).toHaveCount(0);
      await expect(editMark(page, queue)).toHaveCount(0);
      expect(held.posted).toHaveLength(1);
    });

    test("an edit whose answer was lost and that never arrived is not sent again by itself, over a reload too", async ({ page }) => {
      const held = await submitted(page, "The one who asked first gets it.");
      await held.answers((route) => route.abort());
      await expect(told(page)).toHaveCount(1);
      await page.reload();
      await expect(editMark(page, queue)).toHaveText("Your edit: not known if sent");
      expect(held.posted).toHaveLength(1);
      await editMark(page, queue).press("Enter");
      await editor(page).getByRole("button", { name: "Submit the edit" }).click();
      await expect.poll(() => held.posted.length).toBe(2);
      await held.answers((route) => route.fulfill({ status: 403, json: { error: "no grant" } }));
      await expect(editor(page).locator(".note")).toContainText("It is still not known whether an earlier sending of it arrived.");
    });

    test("an edit submitted again after a lost answer is sent when its thread has been read, though the reader has gone to another passage", async ({ page }) => {
      const held = await submitted(page, "The one who asked first gets it.");
      await held.answers((route) => route.abort());
      await expect(told(page)).toHaveCount(1);
      const again = async (answer) => {
        let go;
        const until = new Promise((done) => { go = done; });
        await page.route("**/api/passage-thread?*", async (route) => {
          if (new URL(route.request().url()).searchParams.get("passage") !== queue) {
            await route.fallback();
            return;
          }
          await until;
          await answer(route);
        });
        await toText(page);
        await editMark(page, queue).click();
        const submit = editor(page).getByRole("button", { name: "Submit the edit" });
        await submit.click();
        await expect(submit).toHaveText("Submit the edit (sending…)");
        await expect(submit).toHaveAttribute("aria-disabled", "true");
        await passageAt(page, lend).click({ position: { x: 30, y: 12 } });
        await expect(editor(page)).toHaveCount(0);
        go();
      };
      // The thread cannot be read, so nothing is sent, and that is said.
      await again((route) => route.fulfill({ status: 503, json: { error: "a made-up failure" } }));
      await expect(told(page)).toContainText("was not sent again, because it is not known whether your edit arrived");
      await stayed(page);
      expect(held.posted).toHaveLength(1);
      // It can be, and the edit is not in it.
      await again((route) => route.fulfill({ json: { document: id, passage: "", messages: [], waiting: false } }));
      await expect.poll(() => held.posted.length).toBe(2);
      await held.answers((route) => route.fulfill({ status: 403, json: { error: "no grant" } }));
      await expect(told(page)).toContainText("was not submitted. Refused, so nothing was sent: no grant.");
      await stayed(page);
    });

    test("an edit taken after the reader went to another passage is said there, and its mark goes, with words written since kept", async ({ page }) => {
      const held = await submitted(page, "The one who asked first gets it.");
      await toText(page);
      await expect(editMark(page, queue)).toHaveText("Your edit: sending…");
      held.arrives();
      await held.answers((route) => route.fulfill({ json: { person: "mason", done: "sent" } }));
      await expect(told(page)).toContainText("Your edit of the passage under “Goals”, “[fair-queue] When two neighbours");
      await expect(told(page)).toContainText("was submitted. Sent as mason: sent.");
      await expect(editMark(page, queue)).toHaveCount(0);
      if (wide) {
        await stayed(page);
      }
      await told(page).getByRole("button", { name: "Close" }).click();
      await expect(told(page)).toHaveCount(0);

      // Words written while it was being sent are an edit of their own.
      if (wide) {
        await page.locator("#side-switch").press("Escape");
      }
      await begin(page, queue, "Suggest an edit");
      await words(page).fill("Whoever asked first gets it.");
      await editor(page).getByRole("button", { name: "Submit the edit" }).click();
      await words(page).fill("Whoever asked first gets it, always.");
      held.arrives();
      await held.answers((route) => route.fulfill({ json: { person: "mason", done: "sent" } }));
      await expect(editor(page).locator(".note")).toContainText("What you have written since is kept in this browser, and is not submitted.");
      await words(page).press("Escape");
      await expect(editMark(page, queue)).toHaveText("Your edit: not submitted");
      await editMark(page, queue).click();
      await expect(words(page)).toHaveValue("Whoever asked first gets it, always.");
      expect(held.posted).toHaveLength(2);
    });

    test("a passage with an edit not submitted carries its mark over a reload, beside its conversation's, in both colour schemes and by keyboard", async ({ page }) => {
      await opened(page);
      await expect(threadMark(page, lend)).toHaveText("Thread: 2 messages");
      for (const address of [lend, queue]) {
        await begin(page, address, "Suggest an edit");
        await words(page).fill("An edit of " + address);
        await words(page).press("Escape");
      }
      await page.reload();
      const put = (locator) => locator.evaluate((element) => {
        const at = element.getBoundingClientRect();
        return { top: at.top + window.scrollY, bottom: at.bottom + window.scrollY, left: at.left, right: at.right };
      });
      for (const address of [lend, queue]) {
        await expect(editMark(page, address)).toHaveText("Your edit: not submitted");
        const mark = await put(editMark(page, address));
        expect(mark.right, "the mark fits the text's column").toBeLessThanOrEqual((await put(page.locator("#document"))).right);
        expect(mark.bottom - mark.top, "a finger can press it").toBeGreaterThanOrEqual(24);
      }
      expect((await put(editMark(page, lend))).top, "it is under the conversation's marker").toBeGreaterThanOrEqual((await put(threadMark(page, lend))).bottom);
      expect((await put(editMark(page, queue))).top, "it is apart from the next passage's").toBeGreaterThanOrEqual((await put(editMark(page, lend))).bottom);
      expect(await nothingOffTheSide(page), "nothing runs off the side").toBe(true);
      for (const colorScheme of ["light", "dark"]) {
        await page.emulateMedia({ colorScheme });
        expect(await readable(editMark(page, queue)), "the mark's words, " + colorScheme).toBeGreaterThanOrEqual(4.5);
      }
      await editMark(page, queue).focus();
      await page.keyboard.press("Enter");
      await expect(words(page)).toHaveValue("An edit of " + queue);
      await editor(page).getByRole("button", { name: "Cancel the edit" }).click();
      await expect(editMark(page, queue)).toHaveCount(0);
      await expect(passageAt(page, queue)).toContainText(queueSays);
    });

    test("words put back as they were leave no draft: no mark, and no notice once the document has a later revision", async ({ page }) => {
      const kept = () => page.evaluate(() => Object.keys(window.localStorage).filter((key) => key.startsWith("yoyo-document-draft:")));
      let revision = 3;
      await page.route(new RegExp("/api/documents/" + id + "$"), async (route) => {
        const response = await route.fetch();
        const body = await response.json();
        body.header = body.header.replace(/^revision: *\d+$/m, "revision: " + revision);
        await route.fulfill({ response, json: body });
      });
      await opened(page);
      await begin(page, queue, "Suggest an edit");
      const was = await words(page).inputValue();
      const meaning = editor(page).getByLabel("What you mean by it");
      await words(page).fill("The one who asked first gets it.");
      await meaning.fill("Fair to all.");
      expect(await kept()).toHaveLength(1);
      await words(page).fill(was);
      expect(await kept(), "what is meant is still said").toHaveLength(1);
      await meaning.fill("");
      expect(await kept()).toEqual([]);
      await words(page).press("Escape");
      await expect(editor(page)).toHaveCount(0);
      await expect(editMark(page, queue)).toHaveCount(0);

      // A record that changes nothing may already be in the browser.
      await page.evaluate(([key, text]) => window.localStorage.setItem(key, JSON.stringify({ address: "goals/2", before: text, text, meaning: "", revision: "3" })),
        ["yoyo-document-draft:" + queue + ":" + id, was]);
      revision = 4;
      await page.reload();
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await expect(page.locator("#document-drafts")).toBeHidden();
      await expect(page.locator(".passage-edit-mark")).toHaveCount(0);

      // An edit that changes something is still said, and can be cancelled.
      await begin(page, queue, "Suggest an edit");
      await words(page).fill("The one who asked first gets it.");
      await words(page).press("Escape");
      revision = 5;
      await page.reload();
      const drafts = page.locator("#document-drafts");
      await expect(drafts).toContainText("was written against revision 4; this document now holds revision 5.");
      await drafts.getByRole("button", { name: "Open it to compare, reconcile or cancel it" }).click();
      await editor(page).getByRole("button", { name: "Cancel the draft" }).click();
      await expect(editMark(page, queue)).toHaveCount(0);
      expect(await kept()).toEqual([]);
      await page.reload();
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await expect(drafts).toBeHidden();
    });

    test("words put back while an edit is being sent are not said to be kept if it is refused, and the edit stays marked if its answer is lost", async ({ page }) => {
      const answers = [];
      await page.route("**/api/acts/ask", (route) => new Promise((answered) => answers.push(async (how) => { await how(route); answered(); })));
      await opened(page);
      const sendAndPutBack = async () => {
        await begin(page, queue, "Suggest an edit");
        const was = await words(page).inputValue();
        await words(page).fill("The one who asked first gets it.");
        await editor(page).getByRole("button", { name: "Submit the edit" }).click();
        await expect.poll(() => answers.length).toBe(1);
        await words(page).fill(was);
      };
      const note = editor(page).locator(".note");
      await sendAndPutBack();
      await answers.shift()((route) => route.fulfill({ status: 403, json: { error: "no grant" } }));
      await expect(note).toHaveText("Refused, so nothing was sent: no grant.");
      await words(page).press("Escape");
      await expect(editMark(page, queue)).toHaveCount(0);

      await sendAndPutBack();
      await answers.shift()((route) => route.abort());
      await expect(note).toContainText("It is not known whether this was sent.");
      await words(page).press("Escape");
      await page.reload();
      await expect(editMark(page, queue)).toHaveText("Your edit: not known if sent");
    });

    test("the editor names each change already waiting to the passage, opens it whole, and still submits", async ({ page }) => {
      const sent = [];
      await page.route("**/api/acts/ask", async (route) => {
        sent.push(route.request().postDataJSON());
        await route.fulfill({ json: { done: "sent your edit", person: "mason", decided: false, decision: id + "#" + lend } });
      });
      await opened(page);
      await begin(page, lend, "Suggest an edit");
      const changing = editor(page).locator(".editor-changing");
      await expect(changing.locator("p").first()).toHaveText("2 changes to this passage already waiting. You can still submit yours: the Lead Product Manager is told what waits, and keeps one where the two ask for the same thing.");
      const entries = changing.locator("ul > li");
      await expect(entries).toHaveCount(2);
      await expect(entries.nth(0)).toContainText(/A revision written by the Lead Product Manager, Dec 2[78], \d+:\d\d \S+/);
      await expect(entries.nth(0)).toContainText("It would read: [lend-tools] A neighbour can borrow a tool for three days and is told when it is due back.");
      await expect(entries.nth(1)).toContainText("A change proposed by the architect, ");
      await expect(entries.nth(1)).toContainText("It asks: Say that a loan can be renewed once.");

      // Opened in place, by keyboard, with its reason and all of its text.
      const open = entries.nth(0).getByRole("button", { name: "Open the whole change" });
      await expect(entries.nth(0).locator("pre")).toBeHidden();
      await open.focus();
      await page.keyboard.press("Enter");
      await expect(entries.nth(0)).toContainText("Why: Two neighbours asked for a shorter loan.");
      await expect(entries.nth(0)).toContainText("The section “Goals” as it would read:");
      await expect(entries.nth(0).locator("pre")).toContainText("[fair-queue] When two neighbours ask");
      const close = entries.nth(0).getByRole("button", { name: "Close the whole change" });
      await expect(close).toHaveAttribute("aria-expanded", "true");
      expect((await close.boundingBox()).height).toBeGreaterThanOrEqual(24);
      expect(await nothingOffTheSide(page)).toBe(true);

      await words(page).fill("A neighbour can borrow a tool for ten days.");
      await editor(page).getByRole("button", { name: "Submit the edit" }).click();
      await expect.poll(() => sent.length).toBe(1);
      expect(sent[0].passage.edit).toBe("A neighbour can borrow a tool for ten days.");
    });

    test("the list of changes already waiting folds by its heading, and shows ten rows of a longer one", async ({ page }) => {
      let unread;
      await page.route("**/api/documents/" + id + "/impact?*", async (route) => {
        const response = await route.fetch();
        const changes = Array.from({ length: 12 }, (_, at) => ({ id: "document-" + (at + 1) + ".1", by: "Lead Product Manager", at: "2026-12-27T18:00:00Z", words: "Words " + (at + 1) + "." }));
        await route.fulfill({ response, json: { ...await response.json(), changing: { changes, unread } } });
      });
      await opened(page);
      await begin(page, queue, "Suggest an edit");
      const rows = editor(page).locator(".editor-changing li:visible");
      const heading = editor(page).getByRole("heading", { name: "Changes to it already waiting" }).getByRole("button");
      const all = editor(page).getByRole("button", { name: "Show all 12 changes" });
      await expect(heading).toHaveText("Changes to it already waiting: 12");
      await expect(heading).toHaveAttribute("aria-expanded", "true");
      await expect(rows).toHaveCount(10);

      await heading.focus();
      await page.keyboard.press("Enter");
      await expect(heading).toHaveAttribute("aria-expanded", "false");
      await expect(rows).toHaveCount(0);
      await expect(all).toBeHidden();
      await page.keyboard.press("Enter");
      await expect(rows).toHaveCount(10);

      await all.click();
      await expect(rows).toHaveCount(12);
      await expect(rows.last()).toContainText("It would read: Words 12.");
      await expect(all).toBeHidden();
      expect(await nothingOffTheSide(page)).toBe(true);
      await expect(editor(page).getByRole("button", { name: "Submit the edit" })).toBeEnabled();

      // Where some could not be read, the count says it may lack some.
      unread = "the proposals are locked";
      await words(page).press("Escape");
      await begin(page, queue, "Suggest an edit");
      await expect(heading).toHaveText("Changes to it already waiting: at least 12");
    });

    test("the editor says when nothing waits, when only some could be read, and when nothing could, and takes the edit each time", async ({ page }) => {
      let impact;
      await page.route("**/api/documents/" + id + "/impact?*", async (route) => {
        const response = await route.fetch();
        await (impact === null ? route.fulfill({ status: 503, json: { error: "the branch is gone" } }) : route.fulfill({ response, json: { ...await response.json(), changing: impact } }));
      });
      await opened(page);
      const changing = editor(page).locator(".editor-changing");
      for (const [given, says] of [
        [{ changes: [] }, ["No change to this passage is waiting."]],
        [{ changes: [], unplaced: 1 }, ["No change to this passage is waiting.", "1 proposed change to this document does not say which passage it is to."]],
        [{ changes: [], unread: "the proposals are locked" }, ["Not every change waiting to this document could be read, so there may be one to this passage: the proposals are locked. You can still submit yours."]],
        [{ changes: [{ id: "document-1.1", by: "Lead Product Manager", removes: true }], unread: "the proposals are locked" },
          [/^At least 1 change to this passage already waiting\./, "A revision written by the Lead Product Manager, at a time that was not recorded", "It would take this passage out.",
            "Not every change waiting to this document could be read, so there may be more: the proposals are locked. You can still submit yours."]],
        [null, ["Whether a change to this passage is already waiting could not be read. You can still submit yours."]],
      ]) {
        impact = given;
        await begin(page, queue, "Suggest an edit");
        await expect(changing.locator("p:visible")).toHaveText(says);
        await expect(editor(page).getByRole("button", { name: "Submit the edit" })).toBeEnabled();
        await words(page).press("Escape");
        await expect(editor(page)).toHaveCount(0);
      }
    });

    test("the document's title is shown once, and a link to the heading left out goes to the top", async ({ page }) => {
      let text = (was) => was;
      await page.route(new RegExp("/api/documents/" + id + "$"), async (route) => {
        const response = await route.fetch();
        const body = await response.json();
        body.text = text(body.text.replace("## Goals", "## Before the goals\n\n" + filler + "\n\n## Goals"));
        await route.fulfill({ response, json: body });
      });
      const heading = page.locator("#document-heading");
      const inText = page.locator("#document-formatted h1");
      const linked = "\n\nBack to [the opening](#lending-in-full).\n";
      for (const [name, change, shown] of [
        ["a heading that differs from the title", (was) => was.replace("# Sample goals", "# Lending in full") + linked, []],
        ["a heading the same as the title", (was) => was, []],
        ["no first heading", (was) => was.replace("# Sample goals\n", ""), []],
        ["text before the heading", (was) => "Read this first.\n\n" + was, ["Sample goals"]],
      ]) {
        text = change;
        await opened(page);
        await expect(heading, name).toBeVisible();
        await expect(heading, name).toContainText("Sample goals");
        await expect(page.locator("#document-formatted h1:visible"), name).toHaveText(shown);
        await expect(page.locator("#document-formatted"), name).toContainText("These goals are sample text");
      }

      // The heading left out keeps its address, which leads to the title.
      text = (was) => was.replace("# Sample goals", "# Lending in full") + linked;
      await opened(page);
      const link = page.locator("#document-formatted").getByRole("link", { name: "the opening" });
      await link.scrollIntoViewIfNeeded();
      await expect(heading).not.toBeInViewport();
      await link.click();
      await expect(heading).toBeInViewport();
      await expect(inText).toBeHidden();
      await page.goto(page.url().replace(/#.*$/, "") + "?again#lending-in-full");
      await expect(page.locator("#page")).toHaveAttribute("data-state", "ready");
      await expect(heading).toBeInViewport();
      // The text itself is as the file has it.
      await page.getByRole("button", { name: "Raw", exact: true }).click();
      await expect(page.locator("#document-text")).toContainText("# Lending in full");
    });
  });
}
