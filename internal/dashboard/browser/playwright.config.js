// The dashboard's browser tests: Playwright Test driving Chromium with no
// window, against the real page served by the sample data server
// (internal/dashboard/fixtureserver). docs/designs/dashboard-browser-tests.md
// is the design, and docs/developing-yoyo.md says how to run them.
"use strict";

const fs = require("fs");
const os = require("os");
const path = require("path");
const { defineConfig } = require("@playwright/test");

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
const launchOptions = process.env.DASHBOARD_BROWSER_ONE_PROCESS === "1" ? { args: ["--single-process"] } : {};

module.exports = defineConfig({
  testDir: "./tests",
  outputDir: path.join(output, "results"),
  globalSetup: require.resolve("./setup.js"),
  forbidOnly: true,
  retries: 0,
  reporter: [["list"]],
  use: {
    browserName: "chromium",
    headless: true,
    screenshot: "only-on-failure",
    trace: "off",
    launchOptions,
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
