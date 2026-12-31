// A role's question answered under Waiting on you, with no command to type
// (docs/designs/every-work-item-and-its-state.md, "Answering a decision on its
// item"), and what the decisions window keeps of any decision: the words typed
// and the line saying what was done.
//
// Each test about a question starts the questions sample of its own, whose two
// questions wait in a real conversation in a folder of its own, so a test reads
// the conversation's record for what the role is told.
"use strict";

const { spawn } = require("child_process");
const fs = require("fs");
const path = require("path");
const readline = require("readline");
const { expect } = require("@playwright/test");
const { test: base, openLoaded, tokenKey } = require("../samples");

const checkout = path.resolve(__dirname, "..", "..", "..", "..");

const test = base.extend({
  questions: async ({ page }, use, testInfo) => {
    testInfo.annotations.push({ type: "sample", description: "questions" });
    // It stops when its standard input closes, so it ends with this process
    // however the test does.
    const server = spawn(path.join(process.env.DASHBOARD_BROWSER_OUTPUT, "questions-sample"), [], {
      stdio: ["pipe", "pipe", "inherit"],
      env: { ...process.env, YOYO_QUESTIONS_SAMPLE: path.join(checkout, "internal", "dashboard", "testdata", "fixtures") },
    });
    const ended = new Promise((resolve) => server.once("exit", resolve));
    const served = await new Promise((resolve, reject) => {
      server.once("error", reject);
      server.once("exit", () => reject(new Error("the questions sample ended before it said where it is served")));
      readline.createInterface({ input: server.stdout }).once("line", (line) => resolve(JSON.parse(line)));
    });
    await page.clock.install();
    await use({
      served,
      // openAs opens the page holding a token, and the decisions window on it.
      openAs: async (token) => {
        await page.goto(served.url);
        await page.evaluate(([key, value]) => window.localStorage.setItem(key, value), [tokenKey, token]);
        await page.reload();
        await openDecisions(page);
      },
      // answers is every answer the role's conversation holds.
      answers: () => {
        const folder = path.join(served.state, "projects", "yoyodyne", "state", "conversations");
        const log = fs.readdirSync(folder).find((name) => name.endsWith(".events.jsonl"));
        return fs.readFileSync(path.join(folder, log), "utf8").trim().split("\n").map((line) => JSON.parse(line))
          .filter((event) => event.type === "concern.answered")
          .map((event) => ({ id: event.payload.id, answer: event.payload.answer, on: event.payload.given_on }));
      },
      // told is what the role's next turn is given.
      told: () => JSON.parse(fs.readFileSync(path.join(served.state, "projects", "yoyodyne", "state", "conversations", "product-manager.json"), "utf8")).pending_tracker_results || "",
    });
    server.stdin.end();
    await ended;
  },
});

const decide = (page) => page.locator("#decide");
const act = (page, name) => decide(page).getByRole("button", { name, exact: true });
const outcome = (page) => page.locator("#decide-outcome");
const words = (page) => page.locator("#decide-answer");
const sends = (page) => page.locator("#decide-sends");

async function openDecisions(page) {
  await page.getByRole("button", { name: "Read each decision whole and decide, one at a time" }).click();
  await expect(page.locator("#decide-fields")).toBeVisible();
}

// newReading has the page read the standing again on its own clock.
async function newReading(page) {
  const read = page.waitForResponse((response) => response.url().endsWith("/api/standing"));
  await page.clock.runFor(11000);
  await (await read).finished();
  await page.clock.runFor(100);
}

test("a question is shown whole and answered by a choice, and the role's conversation holds the answer", async ({ page, questions }) => {
  await questions.openAs(questions.served.owner);
  const fields = page.locator("#decide-fields");
  for (const said of [
    "Should the goals admit hosted billing, or is it out of scope?", "Lead Product Manager", "A billing page for hosted customers", "yoyodyne-bill",
    "Whether the Lead Product Manager goes on to propose", "an answer starts no turn",
  ]) {
    await expect(fields).toContainText(said);
  }
  await expect(fields.locator(".card-field", { hasText: "Waiting since" })).not.toContainText("not recorded");
  await expect(decide(page)).not.toContainText("yoyo chat");
  await expect(act(page, "Approve")).toHaveCount(0);

  await act(page, "Send this answer").click();
  await expect(outcome(page)).toHaveText("Choose an answer, or write your own. Nothing was sent.");
  expect(questions.answers()).toEqual([]);

  await page.getByLabel("2. Leave it out of scope").check();
  await expect(sends(page)).toHaveText("This sends answer 2: “Leave it out of scope”.");
  await act(page, "Send this answer").click();
  await expect(outcome(page)).toContainText("Done as mason: answered the Lead Product Manager's question about A billing page for hosted customers (c1.1): Leave it out of scope");
  await expect(outcome(page)).toContainText("is told your answer at its next turn. An answer starts no turn by itself");
  await expect(outcome(page)).toBeFocused();
  await expect(fields, "the question answered stays until the reader leaves it").toContainText("hosted billing");
  await expect(act(page, "Send this answer")).toHaveCount(0);
  expect(questions.answers()).toEqual([{ id: "c1.1", answer: "Leave it out of scope", on: "the dashboard" }]);
  expect(questions.told()).toContain("The operator chose option 2:");

  await page.locator("#decide-close").click();
  await newReading(page);
  await openDecisions(page);
  await expect(fields).toContainText("Who would read a reminder sent by text message?");
  await expect(act(page, "Next")).toHaveCount(0);
  await expect(outcome(page)).toBeHidden();
});

test("a question is answered in his own words, a number typed alone chooses, and the last answer's line stays beside nothing else waiting", async ({ page, questions }) => {
  await questions.openAs(questions.served.owner);
  await words(page).fill("3");
  await expect(page.getByLabel("In my own words")).toBeChecked();
  await expect(sends(page)).toHaveText("You typed only the number 3, so this sends answer 3: “Ask again after the first release”.");
  await words(page).fill("3 weeks after the release");
  await expect(sends(page)).toHaveText("This sends your own words.");
  await words(page).fill("3");
  await act(page, "Send this answer").click();
  await expect(outcome(page)).toContainText("(c1.1): Ask again after the first release");

  await act(page, "Next").click();
  await expect(page.locator("#decide-fields")).toContainText("Who would read a reminder");
  await expect(page.getByRole("radio"), "it offers no answers").toHaveCount(0);
  await words(page).fill("Borrowers without the page.\nNobody else.");
  await act(page, "Send this answer").click();
  for (const reading of [false, true]) {
    if (reading) {
      await newReading(page);
    }
    await expect(outcome(page)).toContainText("(c1.2): Borrowers without the page.");
    await expect(outcome(page)).toContainText("This is recorded.");
    await expect(page.locator("#decide-note")).toContainText("Nothing else waits on your decision");
    expect(await page.evaluate(() => Boolean(document.activeElement.closest("#decide")))).toBe(true);
  }
  expect(questions.answers()).toEqual([
    { id: "c1.1", answer: "Ask again after the first release", on: "the dashboard" },
    { id: "c1.2", answer: "Borrowers without the page.\nNobody else.", on: "the dashboard" },
  ]);
  expect(questions.told()).toContain("The operator answered in their own words:");
});

test("a question answered elsewhere while it is open is said to be, sends nothing, and keeps the words", async ({ page, questions }) => {
  // The dashboard builds a reading every ten seconds; this has the next one
  // the page asks for hold what the conversation holds already.
  await page.route("**/api/standing", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    const answered = questions.answers().map((each) => each.id);
    await route.fulfill({ response, json: Object.assign(body, { operator_decisions: body.operator_decisions.filter((each) => !answered.includes(each.id)) }) });
  });
  await questions.openAs(questions.served.owner);
  await words(page).fill("It is out of scope for now.");
  const headers = { Authorization: "Bearer " + questions.served.owner };
  const waiting = (await (await page.request.get(questions.served.url + "api/standing", { headers })).json()).operator_decisions[0];
  const elsewhere = await page.request.post(questions.served.url + "api/acts/decide", {
    headers, data: { kind: "concern", agent: waiting.agent, id: waiting.id, conversation_id: waiting.conversation_id, digest: waiting.digest, answer: "1" },
  });
  expect(elsewhere.status()).toBe(200);

  // Pressed before the page has read again, the dashboard refuses it.
  await act(page, "Send this answer").click();
  await expect(outcome(page)).toContainText("Refused: that is no longer waiting");
  await expect(words(page)).toHaveValue("It is out of scope for now.");

  await newReading(page);
  await expect(page.locator("#decide-moved")).toContainText("already decided or answered elsewhere");
  await expect(act(page, "Send this answer")).toHaveAttribute("aria-disabled", "true");
  await act(page, "Send this answer").dispatchEvent("click");
  await newReading(page);
  await expect(words(page)).toHaveValue("It is out of scope for now.");
  expect(questions.answers()).toEqual([{ id: "c1.1", answer: "Add a goal for hosted billing", on: "the dashboard" }]);
});

test("a failed answer says why and keeps the words, a reload included, and a double press reaches the role once", async ({ page, questions }) => {
  const held = [];
  let through = false;
  await page.route("**/api/acts/decide", async (route) => {
    held.push(route);
    if (through) {
      await route.continue();
    }
  });
  await questions.openAs(questions.served.owner);
  await words(page).fill("Leave it, and say so in the non-goals.");
  await act(page, "Send this answer").dblclick();
  const sending = act(page, "Send this answer (sending…)");
  await expect(sending).toHaveAttribute("aria-disabled", "true");
  await expect(words(page)).toHaveAttribute("readonly", "");
  await expect.poll(() => held.length).toBe(1);
  await held[0].fulfill({ status: 409, json: { error: "your answer was not sent: the Lead Product Manager's conversation is taking a turn right now; send it again once it has ended" } });
  await expect(outcome(page)).toContainText("send it again once it has ended");
  await expect(words(page)).toHaveValue("Leave it, and say so in the non-goals.");

  await act(page, "Send this answer").click();
  await expect.poll(() => held.length).toBe(2);
  await held[1].abort();
  await expect(outcome(page)).toContainText("It is not known whether your answer to c1.1 was recorded.");

  await page.reload();
  await openDecisions(page);
  await expect(words(page)).toHaveValue("Leave it, and say so in the non-goals.");
  await expect(page.getByLabel("In my own words")).toBeChecked();
  through = true;
  await act(page, "Send this answer").dblclick();
  await expect(outcome(page)).toContainText("Done as mason: answered");
  expect(held).toHaveLength(3);
  expect(questions.answers()).toHaveLength(1);
  expect(await page.evaluate(() => Object.keys(window.localStorage).filter((key) => key.startsWith("yoyo-decision-draft:"))), "the words go once they are taken").toEqual([]);
});

test("a new reading leaves the question open with its words, its choice and the focus, and a question reworded keeps the words", async ({ page, questions }) => {
  let reworded = false;
  await page.route("**/api/standing", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    if (reworded) {
      Object.assign(body.operator_decisions[0], { question: "Should hosted billing wait for the first release?", digest: "sha256:reworded" });
    }
    await route.fulfill({ response, json: body });
  });
  await questions.openAs(questions.served.owner);
  await words(page).fill("Not before the release.");
  await words(page).evaluate((box) => box.setSelectionRange(4, 4));
  await newReading(page);
  await expect(words(page)).toBeFocused();
  await expect(words(page)).toHaveValue("Not before the release.");
  await expect(page.locator("#decide-moved")).toBeHidden();

  reworded = true;
  await newReading(page);
  await expect(page.locator("#decide-fields")).toContainText("Should hosted billing wait for the first release?");
  await expect(page.locator("#decide-moved")).toContainText("The text changed while you had it open");
  await expect(words(page)).toHaveValue("Not before the release.");
  await expect(words(page)).toBeFocused();
  expect(await words(page).evaluate((box) => box.selectionStart)).toBe(4);
  expect(questions.answers()).toEqual([]);
  // The conversation holds other text than the page now shows, so it refuses.
  await act(page, "Send this answer").click();
  await expect(outcome(page)).toContainText("now reads differently from the text this page showed");
  expect(questions.answers()).toEqual([]);
});

test("a session that may not answer is shown the question, its choices and what is needed, and no button to press", async ({ page, questions }) => {
  for (const token of [questions.served.token, questions.served.colleague]) {
    await questions.openAs(token);
    await expect(page.locator("#decide-fields")).toContainText("Should the goals admit hosted billing");
    await expect(page.locator("#decide-actions")).toContainText("Leave it out of scope");
    await expect(page.locator("#decide-actions")).toContainText("you need your own dashboard token and permission to decide what this product is for");
    await expect(page.locator("#decide-switch-token")).toBeVisible();
    for (const name of ["Send this answer", "Ask first"]) {
      await expect(act(page, name)).toHaveCount(0);
    }
    await expect(words(page)).toHaveCount(0);
  }
  expect(questions.answers()).toEqual([]);
});

test("a question is answered by the keyboard alone, asked about first, and fits the window", async ({ page, questions }) => {
  await questions.openAs(questions.served.owner);
  await act(page, "Ask first").focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#decide-question")).toBeFocused();
  await page.keyboard.type("Which customers asked?");
  await page.keyboard.press("Tab");
  await page.keyboard.press("Enter");
  await expect(outcome(page)).toContainText("Asked as mason: asked the Lead Product Manager");
  expect(questions.answers()).toEqual([]);

  const fits = () => page.evaluate(() => document.querySelector("#decide .popup-card").scrollWidth <= document.querySelector("#decide .popup-card").clientWidth
    && document.documentElement.scrollWidth <= document.documentElement.clientWidth);
  expect(await fits()).toBe(true);
  for (const choice of await page.locator(".decide-choice").all()) {
    expect((await choice.boundingBox()).height, "each choice is large enough for a thumb").toBeGreaterThanOrEqual(44);
  }
  await page.getByLabel("1. Add a goal for hosted billing").focus();
  await page.keyboard.press("Space");
  await page.keyboard.press("ArrowDown");
  await expect(page.getByLabel("2. Leave it out of scope")).toBeChecked();
  await page.keyboard.press("Tab");
  await expect(words(page)).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(act(page, "Send this answer")).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(outcome(page)).toContainText("Leave it out of scope");
  await expect(outcome(page)).toBeFocused();
  expect(await fits()).toBe(true);
  expect(questions.answers()).toHaveLength(1);
});

// The other two kinds, on the sample that holds them.
const kinds = [
  { kind: "document", what: "approving the last document", press: async (page) => { await act(page, "Approve").click(); }, done: "approved document" },
  { kind: "amendment", what: "declining the last proposed change", done: "declined the proposed change", press: async (page) => {
    await act(page, "Decline").click();
    await page.locator("#decide-reason").fill("The goal already says this.");
    await act(page, "Decline it").click();
  } },
];

for (const each of kinds) {
  test(`${each.what} leaves the line saying so beside nothing else waiting, through a new reading, until the window closes`, async ({ page }) => {
    let decided = false;
    await page.route("**/api/standing", async (route) => {
      const response = await route.fetch();
      const body = await response.json();
      const last = body.operator_decisions.filter((decision) => decision.kind === each.kind).slice(0, 1);
      await route.fulfill({ response, json: Object.assign(body, { operator_decisions: decided ? [] : last }) });
    });
    await page.route("**/api/acts/decide", (route) => {
      decided = true;
      return route.fulfill({ json: { decided: true, person: "mason", done: each.done + " " + route.request().postDataJSON().id } });
    });
    await page.clock.install();
    await openLoaded(page, "documents-waiting");
    await openDecisions(page);
    await each.press(page);
    for (const reading of [false, true]) {
      if (reading) {
        await newReading(page);
      }
      await expect(page.locator("#decide-empty")).toBeVisible();
      await expect(outcome(page)).toContainText("Done as mason: " + each.done);
      await expect(outcome(page)).toContainText("This is recorded.");
      await expect(outcome(page)).toHaveAttribute("role", "status");
      await expect(outcome(page)).toBeFocused();
    }
    await page.locator("#decide-close").click();
    await expect(outcome(page)).toBeHidden();
  });

  test(`the words typed about a waiting ${each.kind} are kept through a failure and a reload`, async ({ page }) => {
    await page.route("**/api/standing", async (route) => {
      const response = await route.fetch();
      const body = await response.json();
      await route.fulfill({ response, json: Object.assign(body, { operator_decisions: body.operator_decisions.filter((decision) => decision.kind === each.kind) }) });
    });
    await page.route("**/api/acts/decide", (route) => route.fulfill({ status: 409, json: { error: "nothing was decided: the record is being written" } }));
    await openLoaded(page, "documents-waiting");
    await openDecisions(page);
    await act(page, "Decline").click();
    await page.locator("#decide-reason").fill("Not until the section on returns is settled.");
    await act(page, "Decline it").click();
    await expect(outcome(page)).toContainText("the record is being written");
    await page.reload();
    await openDecisions(page);
    await expect(page.locator("#decide-reason")).toHaveValue("Not until the section on returns is settled.");
  });
}
