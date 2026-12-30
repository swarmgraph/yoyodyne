// The configuration tests/again.spec.js runs the made-up tests in this folder
// with: the browser tests' own, so what is checked is what a real run does,
// with this folder's tests and without the sample data server they do not open.
"use strict";

const real = require("../playwright.config.js");

// Inside a developer run's sandbox Chromium starts only as one process, which
// the real configuration takes as the run in which nothing is run again. So
// this one is asked for that Chromium by a name of its own.
const oneProcess = process.env.DASHBOARD_BROWSER_AGAIN_ONE_PROCESS === "1"
  ? { launchOptions: { args: ["--single-process"] }, _optionContextReuseMode: "when-possible" }
  : {};

module.exports = {
  ...real,
  testDir: __dirname,
  globalSetup: undefined,
  // One worker, so the order the tests ran in can be read back.
  workers: 1,
  projects: [{ name: "desktop" }],
  use: { ...real.use, ...oneProcess },
};
