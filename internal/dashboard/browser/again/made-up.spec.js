// Made-up tests that end in each way tests/again.spec.js has to see: on their
// time limit, on a closed page, and with a wrong result. Each tag is one run.
// Every test writes its name to the file that run reads the order back from.
"use strict";

const fs = require("fs");
const { test: base, expect } = require("@playwright/test");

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

function ends(title, body) {
  test(title, async ({}, testInfo) => {
    testInfo.setTimeout(300);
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

for (const which of ["first", "second", "third", "fourth"]) {
  ends(which + " of four @four", forever);
}
test("after the four @four", () => {});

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
