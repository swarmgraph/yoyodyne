// The dashboard's browser tests: Playwright Test driving Chromium with no
// window, against the real page served by the sample data server
// (internal/dashboard/fixtureserver). The "Browser tests" section of
// docs/designs/dashboard-design.md is the design, and
// docs/guides/running-the-dashboards-browser-tests.md says how to run them.
"use strict";

const fs = require("fs");
const os = require("os");
const path = require("path");
const { defineConfig } = require("@playwright/test");
const { watchClosing } = require("./close");

watchClosing();

// Nothing the tests write lands in the checkout. The harness names a folder of
// its own for what a check writes, and anywhere else a new temporary folder is
// made. The configuration is read again in every worker process, so the folder
// chosen the first time is handed on in the environment rather than made again.
if (!process.env.DASHBOARD_BROWSER_OUTPUT) {
  process.env.DASHBOARD_BROWSER_OUTPUT = process.env.YOYODYNE_TEST_SCRATCH
    ? path.join(process.env.YOYODYNE_TEST_SCRATCH, "dashboard-browser")
    : fs.mkdtempSync(path.join(os.tmpdir(), "dashboard-browser-"));
}
const output = process.env.DASHBOARD_BROWSER_OUTPUT;

// The readiness test (tests/ready.spec.js) runs in the desktop window alone;
// the phone window runs every other check.
const readiness = /@ready/;

// Chromium will not start normally inside a developer run's sandbox, but
// started as one process it does, so `make dashboard-browser-one-process` sets
// DASHBOARD_BROWSER_ONE_PROCESS to 1 and Chromium is launched that way. That
// run is the developer's own evidence only: the harness's run outside the
// sandbox, which never sets it, decides a change.
//
// Chromium as one process closes as soon as a second page opens in the same
// browser, and Playwright opens a new page for every test, so without more
// than the option every other test would fail on the closed browser. In that
// run each worker therefore keeps one page for all its tests: Playwright's
// context reuse, the mode its own editor integration uses, sends the page to
// about:blank and clears its cookies and storage between tests rather than
// opening another. A test that fails still ends its worker, and the next test
// gets a new browser. The one-process reporter says at the end how many tests
// ran and that the page was kept, and names any test that still met a closed
// browser, which would mean this setting stopped doing its job.
const oneProcess = process.env.DASHBOARD_BROWSER_ONE_PROCESS === "1";
const launchOptions = oneProcess ? { args: ["--single-process"] } : {};

module.exports = defineConfig({
  testDir: "./tests",
  outputDir: path.join(output, "results"),
  globalSetup: require.resolve("./setup.js"),
  forbidOnly: true,
  // Playwright's own retry runs a test again at once, among the others, and
  // whatever it failed on. count.js runs again, by themselves at the end, only
  // the tests that ended on their time limit or lost their page. No maxFailures
  // is set, so one failure never leaves the rest unrun.
  retries: 0,
  // count.js runs those tests again, says how many tests ran, in all and on
  // each sample, and fails a run in which none ran or the browser did not start; the one-process run
  // adds its own reporter after it (oneprocess.js).
  reporter: oneProcess
    ? [["list"], [require.resolve("./count.js")], [require.resolve("./oneprocess.js")]]
    : [["list"], [require.resolve("./count.js")]],
  use: {
    browserName: "chromium",
    headless: true,
    screenshot: "only-on-failure",
    trace: "off",
    launchOptions,
    // The page writes times in the reader's zone, so every test reads them in
    // this one wherever the machine is. It is set here and not in one test,
    // because a test with a zone of its own gets a new page, which closes a
    // browser running as one process.
    timezoneId: "America/Los_Angeles",
    // Playwright's own name for the setting, which it does not document.
    ...(oneProcess ? { _optionContextReuseMode: "when-possible" } : {}),
  },
  projects: [
    {
      name: "desktop",
      use: { viewport: { width: 1440, height: 900 } },
    },
    {
      name: "phone",
      grepInvert: readiness,
      use: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 3 },
    },
  ],
});
