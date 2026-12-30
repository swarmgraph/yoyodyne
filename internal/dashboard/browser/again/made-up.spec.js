// Made-up tests that end in each way tests/again.spec.js has to see: on their
// time limit, on a closed page, with a wrong result, and with a browser that
// hangs while closing. Each tag is one run.
// Every test writes its name to the file that run reads the order back from.
"use strict";

const fs = require("fs");
const childProcess = require("child_process");
const { test: base, chromium, expect } = require("@playwright/test");

const second = Boolean(process.env.DASHBOARD_BROWSER_AGAIN);
const forever = () => new Promise(() => {});

const test = base.extend({
  // Hangs as it is taken down, the first time only.
  stuck: async ({}, use) => {
    await use();
    if (!second) {
      await forever();
    }
  },
});

test.beforeEach(({}, testInfo) => {
  fs.appendFileSync(process.env.AGAIN_ORDER, testInfo.title.replace(/ @.*/, "") + "\n");
});

// A test with a short limit to run out of. The second time it has a long one,
// so that one meant to pass then does on a busy computer too.
function ends(title, body) {
  test(title, async ({}, testInfo) => {
    testInfo.setTimeout(second ? 15000 : 300);
    await body();
  });
}

ends("over its limit @busy", async () => second || forever());
test("page closed @busy", async ({ page }) => {
  if (!second) {
    await page.close();
  }
  await page.title();
});
test("after them @busy", () => {});

test("over its limit in teardown @teardown", async ({ stuck }) => {});

test("page closed under a check @cut", async ({ page }) => {
  if (!second) {
    setTimeout(() => page.close(), 200);
    await expect(page.locator("#missing")).toBeVisible({ timeout: 60000 });
  }
});
test("check cut off by the limit @cut", async ({ page }, testInfo) => {
  if (!second) {
    testInfo.setTimeout(3000);
    await expect(page.locator("#missing")).toBeVisible({ timeout: 60000 });
  }
});
test("title check cut off by the limit @cut", async ({ page }, testInfo) => {
  if (!second) {
    testInfo.setTimeout(3000);
    await expect(page, "the page has its title").toHaveTitle("missing", { timeout: 60000 });
  }
});

ends("over its limit twice @twice", forever);
ends("wrong the second time @twice", async () => (second ? expect(1).toBe(2) : forever()));

test("wrong @wrong", () => expect(1).toBe(2));
ends("wrong and over its limit @wrong", async () => {
  expect.soft(1).toBe(2);
  await forever();
});
test("gave up looking @wrong", async ({ page }) => {
  await expect(page.locator("#missing")).toBeVisible({ timeout: 200 });
});
test("gave up on the title @wrong", async ({ page }) => {
  await expect(page, "the page has its title").toHaveTitle("missing", { timeout: 200 });
});
test("gave up clicking @wrong", async ({ page }) => {
  await page.locator("#missing").click({ timeout: 200 });
});

for (let n = 1; n <= 21; n++) {
  // Twenty of them carry both tags, and the last only the one for too many.
  ends("late " + n + (n <= 20 ? " @twenty @toomany" : " @toomany"), async () => second || forever());
}
test("after them all @toomany", () => {});

ends("late and then passes @several", async () => second || forever());
ends("late both times @several", forever);
ends("late and then passes too @several", async () => second || forever());

ends("late beside a wrong one @mixed", async () => second || forever());
test("wrong beside a late one @mixed", () => expect(1).toBe(2));

// Stops every process of the Chromium this worker started last, so that it
// hangs when it is asked to close, and writes down which it was.
let started;
const spawn = childProcess.spawn;
childProcess.spawn = (...args) => {
  const child = spawn(...args);
  started = child.pid;
  return child;
};
function freeze() {
  process.kill(-started, "SIGSTOP");
  fs.writeFileSync(process.env.AGAIN_FROZEN, String(started));
}

// The browser Playwright gives the tests. It is stopped once they have
// finished, because the page has to close first.
const frozen = test.extend({
  freezes: [async ({ browser }, use) => {
    await use();
    freeze();
  }, { scope: "worker" }],
});
frozen("its browser hangs on closing @hangs", async ({ freezes, page }) => {
  await page.title();
});

// A browser still open when the worker ends, which Playwright closes under the
// tests' own time limit and reports as an error that belongs to no test.
async function leavesOneHanging({}, testInfo) {
  testInfo.setTimeout(30000);
  await chromium.launch(process.env.DASHBOARD_BROWSER_AGAIN_ONE_PROCESS === "1" ? { args: ["--single-process"] } : {});
  freeze();
}
test("leaves a hanging browser @left", leavesOneHanging);
test("leaves a hanging browser beside a wrong one @leftwrong", leavesOneHanging);
test("wrong beside a hanging browser @leftwrong", () => expect(1).toBe(2));

// Errors that belong to no test and are not a slow close: a worker's fixture
// that is slow to come down, and one that fails, beside a hanging browser.
const slowFixture = test.extend({
  slow: [async ({}, use) => {
    await use();
    await forever();
  }, { scope: "worker" }],
});
slowFixture("a slow fixture @slowfixture", ({ slow }) => {});
const brokenFixture = test.extend({
  broken: [async ({}, use) => {
    await use();
    throw new Error("the fixture broke");
  }, { scope: "worker" }],
});
brokenFixture("a broken fixture and a hanging browser @brokenfixture", ({ broken }, testInfo) => leavesOneHanging({}, testInfo));

base.describe("a shared setup", () => {
  base.beforeAll(async ({}, testInfo) => {
    if (!second) {
      testInfo.setTimeout(300);
      await forever();
    }
  });
  base("first to need it @setup", () => {});
  base("never reached @setup", () => {});
});
