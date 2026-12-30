// That a test which ended on its time limit or lost its page is run once more
// by itself, and nothing else is (../again.js), and that a browser slow to close
// fails nothing by itself (../close.js). ../count.js decides both. Each check
// here runs the made-up tests of ../again with Playwright, as the Makefile runs
// the real ones, and reads what that run printed, its exit and the order its
// tests ran in. They open no dashboard page, so one window is enough.
"use strict";

const { spawnSync } = require("child_process");
const fs = require("fs");
const path = require("path");
const { test, expect } = require("@playwright/test");

test.beforeEach(({}, testInfo) => {
  test.skip(testInfo.project.name !== "desktop", "no page of the dashboard is opened, so the desktop project runs them");
  test.setTimeout(300000);
});

// run runs the made-up tests carrying one tag, with any further settings and
// arguments given.
function run(tag, more, args = []) {
  const folder = test.info().outputPath("run");
  fs.mkdirSync(folder, { recursive: true });
  const order = path.join(folder, "order.txt");
  const frozen = path.join(folder, "frozen.txt");
  const env = {
    ...process.env,
    DASHBOARD_BROWSER_OUTPUT: folder,
    DASHBOARD_BROWSER_COUNT: path.join(folder, "count.txt"),
    AGAIN_ORDER: order,
    AGAIN_FROZEN: frozen,
    DASHBOARD_BROWSER_AGAIN_ONE_PROCESS: process.env.DASHBOARD_BROWSER_ONE_PROCESS || "",
    DASHBOARD_BROWSER_ONE_PROCESS: "",
    // Set where this file is itself being run again.
    DASHBOARD_BROWSER_AGAIN: "",
    ...more,
  };
  const ended = spawnSync(process.execPath, [require.resolve("@playwright/test/cli"), "test", "--config", path.join(__dirname, "..", "again"), "--grep", tag + "\\b", ...args], { env, encoding: "utf8" });
  const said = (ended.stdout + ended.stderr).replace(/\u001b\[[0-9;]*m/g, "");
  const lines = said.trim().split("\n");
  return {
    said,
    passed: ended.status === 0,
    order: fs.existsSync(order) ? fs.readFileSync(order, "utf8").trim().split("\n") : [],
    // The process group of the browser a test froze, or 0.
    frozen: fs.existsSync(frozen) ? Number(fs.readFileSync(frozen, "utf8")) : 0,
    // The line about browsers slow to close, where the run ended on one. A
    // real one can be slow on a busy computer, so the other last lines are read
    // without it.
    slow: lines[lines.length - 1].startsWith("slow to close: ") ? lines[lines.length - 1] : "",
    // The last lines, without where each test is in its file.
    last: (count) => lines.filter((line) => !line.startsWith("slow to close: ")).slice(-count).map((line) => line.replace(/made-up\.spec\.js:\d+ /, "").replace(/( @\w+)+/, "")),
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

const late = (count) => Array.from({ length: count }, (_, n) => "late " + (n + 1));

test("twenty tests over their limit each run once more alone and pass the check", () => {
  const ran = run("@twenty");
  expect(ran.passed, ran.said).toBe(true);
  expect(ran.order).toEqual([...late(20), ...late(20)]);
  expect(ran.said).toContain("Running 20 tests using 1 worker\n");
  expect(ran.last(20)).toEqual(late(20).map((title) => "run again: [desktop] " + title + ", because it ended on its own time limit; it passed the second time"));
});

test("twenty-one tests over their limit fail the check with none run again, and the rest still run", () => {
  const ran = run("@toomany");
  expect(ran.passed, ran.said).toBe(false);
  expect(ran.order).toEqual([...late(21), "after them all"]);
  expect(ran.last(22)).toEqual([
    "the dashboard browser check failed: 21 tests ended on a time limit or lost the page, and at most 20 are run again, so none was",
    ...late(21).map((title) => "not run again: [desktop] " + title + ", because it ended on its own time limit"),
  ]);
});

test("one of several that ends badly again fails the check", () => {
  const ran = run("@several");
  expect(ran.passed, ran.said).toBe(false);
  expect(ran.last(3)).toEqual([
    "run again: [desktop] late and then passes, because it ended on its own time limit; it passed the second time",
    "run again: [desktop] late both times, because it ended on its own time limit; it ended on its time limit the second time too, so the check fails",
    "run again: [desktop] late and then passes too, because it ended on its own time limit; it passed the second time",
  ]);
});

test("a wrong result among tests that pass when run again fails the check", () => {
  const ran = run("@mixed");
  expect(ran.passed, ran.said).toBe(false);
  expect(ran.order).toEqual(["late beside a wrong one", "wrong beside a late one", "late beside a wrong one"]);
  expect(ran.said).toContain("2 tests ran: 0 passed, 0 marked as expected to fail and still failing, 1 failed, 1 passed only when tried again");
});

const slowToClose = "slow to close: 1 browser took too long to close after the tests in it had finished, and was stopped; that alone does not fail the check";

// The error Playwright reports under no test for a browser it could not close.
const noTestsError = "Worker teardown timeout of 2000ms exceeded.";

// expectGone holds that no process of the browser a run froze is left.
async function expectGone(ran) {
  expect(ran.frozen).toBeGreaterThan(1);
  await expect.poll(() => {
    try {
      process.kill(-ran.frozen, 0);
      return "running";
    } catch (error) {
      return error.code;
    }
  }).toBe("ESRCH");
}

test("a browser that hangs on closing after its test passed is stopped, said, and fails nothing", async () => {
  // Playwright kills this one after 30 seconds of its own.
  const ran = run("@hangs");
  expect(ran.passed, ran.said).toBe(true);
  expect(ran.said).toContain("dashboard browser tests: 1 test ran: 1 passed");
  expect(ran.slow).toBe(slowToClose);
  await expectGone(ran);
});

test("a browser too slow to close that Playwright reports under no test is stopped, said, and fails nothing", async () => {
  const ran = run("@left", {}, ["--timeout=2000"]);
  expect(ran.said).toContain(noTestsError);
  expect(ran.passed, ran.said).toBe(true);
  expect(ran.slow).toBe(slowToClose);
  await expectGone(ran);
});

test("a failed test beside a browser slow to close fails the check", async () => {
  const ran = run("@leftwrong", {}, ["--timeout=2000"]);
  expect(ran.passed, ran.said).toBe(false);
  expect(ran.said).toContain("2 tests ran: 1 passed, 0 marked as expected to fail and still failing, 1 failed");
  expect(ran.slow).toBe(slowToClose);
  await expectGone(ran);
});

test("an error that belongs to no test and is not a slow close fails the check", () => {
  const slow = run("@slowfixture", {}, ["--timeout=1000"]);
  expect(slow.passed, slow.said).toBe(false);
  expect(slow.said).toContain('Worker teardown timeout of 1000ms exceeded while tearing down "slow".');
  expect(slow.said).toContain("1 test ran: 1 passed");
  expect(slow.said).not.toContain("slow to close:");

  const broken = run("@brokenfixture", {}, ["--timeout=2000"]);
  expect(broken.passed, broken.said).toBe(false);
  expect(broken.said).toContain("the fixture broke");
  expect(broken.said).toContain(noTestsError);
  expect(broken.said).toContain("1 test ran: 1 passed");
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
