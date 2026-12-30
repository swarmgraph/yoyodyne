// That a test which ended on its time limit or lost its page is run once more
// by itself, and nothing else is (../again.js, ../count.js). Each check here
// runs the made-up tests of ../again with Playwright, as the Makefile runs the
// real ones, and reads what that run printed, its exit and the order its tests
// ran in. They open no dashboard page, so one window is enough.
"use strict";

const { spawnSync } = require("child_process");
const fs = require("fs");
const path = require("path");
const { test, expect } = require("@playwright/test");

test.beforeEach(({}, testInfo) => {
  test.skip(testInfo.project.name !== "desktop", "no page of the dashboard is opened, so the desktop project runs them");
  test.setTimeout(180000);
});

// run runs the made-up tests carrying one tag, with any further settings and
// arguments given.
function run(tag, more, args = []) {
  const folder = test.info().outputPath("run");
  fs.mkdirSync(folder, { recursive: true });
  const order = path.join(folder, "order.txt");
  const env = {
    ...process.env,
    DASHBOARD_BROWSER_OUTPUT: folder,
    DASHBOARD_BROWSER_COUNT: path.join(folder, "count.txt"),
    AGAIN_ORDER: order,
    DASHBOARD_BROWSER_AGAIN_ONE_PROCESS: process.env.DASHBOARD_BROWSER_ONE_PROCESS || "",
    DASHBOARD_BROWSER_ONE_PROCESS: "",
    // Set where this file is itself being run again.
    DASHBOARD_BROWSER_AGAIN: "",
    ...more,
  };
  const ended = spawnSync(process.execPath, [require.resolve("@playwright/test/cli"), "test", "--config", path.join(__dirname, "..", "again"), "--grep", tag, ...args], { env, encoding: "utf8" });
  const said = (ended.stdout + ended.stderr).replace(/\u001b\[[0-9;]*m/g, "");
  const lines = said.trim().split("\n");
  return {
    said,
    passed: ended.status === 0,
    order: fs.existsSync(order) ? fs.readFileSync(order, "utf8").trim().split("\n") : [],
    // The last lines, without where each test is in its file.
    last: (count) => lines.slice(-count).map((line) => line.replace(/made-up\.spec\.js:\d+ /, "").replace(/ @\w+/, "")),
  };
}

test("a test over its limit and one whose page closed run again alone and pass the check", () => {
  const ran = run("@busy");
  expect(ran.passed, ran.said).toBe(true);
  // The test after the ones that ended badly still ran, and the second runs
  // came after it, one each.
  expect(ran.order).toEqual(["over its limit", "page closed", "after them", "over its limit", "page closed"]);
  expect(ran.said).toContain("Running 2 tests using 1 worker");
  expect(ran.said).toContain("dashboard browser tests: 3 tests ran: 1 passed, 0 marked as expected to fail and still failing, 0 failed, 2 passed only when tried again");
  expect(ran.said).not.toContain("the dashboard browser check failed");
  expect(ran.last(2)).toEqual([
    "run again: [desktop] over its limit, because it ended on its own time limit; it passed the second time",
    "run again: [desktop] page closed, because its page, context or browser closed; it passed the second time",
  ]);
});

test("a test over its limit while it is taken down is run again", () => {
  // Taking a test down has the whole run's limit, not one the test sets.
  const ran = run("@teardown", {}, ["--timeout=1000"]);
  expect(ran.passed, ran.said).toBe(true);
  expect(ran.said).toContain('Tearing down "stuck" exceeded the test timeout of 1000ms');
  expect(ran.last(1)).toEqual(["run again: [desktop] over its limit in teardown, because it ended on its own time limit; it passed the second time"]);
});

test("a check on the page cut off by a closed page or the test's limit is run again", () => {
  const ran = run("@cut");
  expect(ran.passed, ran.said).toBe(true);
  expect(ran.last(3)).toEqual([
    "run again: [desktop] page closed under a check, because its page, context or browser closed; it passed the second time",
    "run again: [desktop] check cut off by the limit, because it ended on its own time limit; it passed the second time",
    "run again: [desktop] title check cut off by the limit, because it ended on its own time limit; it passed the second time",
  ]);
});

test("a test that ends badly again, for any reason, fails the check", () => {
  const ran = run("@twice");
  expect(ran.passed, ran.said).toBe(false);
  expect(ran.order).toHaveLength(4);
  expect(ran.last(2)).toEqual([
    "run again: [desktop] over its limit twice, because it ended on its own time limit; it ended on its time limit the second time too, so the check fails",
    "run again: [desktop] wrong the second time, because it ended on its own time limit; it failed the second time too, so the check fails",
  ]);
});

test("a wrong result, one with a time limit beside it, and a check that gave up looking are not run again", () => {
  const ran = run("@wrong");
  expect(ran.passed, ran.said).toBe(false);
  expect(ran.order).toEqual(["wrong", "wrong and over its limit", "gave up looking", "gave up on the title", "gave up clicking"]);
  expect(ran.said).not.toContain("again:");
  expect(ran.said).toContain("5 failed");
});

test("four tests over their limit fail the check with none run again, and the rest still run", () => {
  const ran = run("@four");
  expect(ran.passed, ran.said).toBe(false);
  const four = ["first of four", "second of four", "third of four", "fourth of four"];
  expect(ran.order).toEqual([...four, "after the four"]);
  expect(ran.last(5)).toEqual([
    "the dashboard browser check failed: 4 tests ended on a time limit or lost the page, and at most 3 are run again, so none was",
    ...four.map((title) => "not run again: [desktop] " + title + ", because it ended on its own time limit"),
  ]);
});

test("a second run does not pass a check in which other tests never ran", () => {
  const ran = run("@setup");
  expect(ran.passed, ran.said).toBe(false);
  expect(ran.said).toContain("the dashboard browser check failed: 1 test never ran");
});

test("the developer's one-process run runs nothing again", () => {
  const ran = run("@twice", { DASHBOARD_BROWSER_ONE_PROCESS: "1" });
  expect(ran.passed, ran.said).toBe(false);
  expect(ran.order).toEqual(["over its limit twice", "wrong the second time"]);
  expect(ran.said).not.toContain("again:");
});
