// What the check does about a browser that takes too long to close once its
// tests have finished, which says nothing about the page. Playwright 1.56.1
// meets one in two ways. Where it closes the browser it gave the tests, it
// kills it after 30 seconds and says nothing, so watchClosing has the worker
// say so. Where a browser is still open once the worker's fixtures are down, it
// gives the close the tests' own time limit, kills the browser as the worker
// ends, and reports an error that belongs to no test, which slowClose
// recognises. count.js reads both.
// docs/guides/running-the-dashboards-browser-tests.md says what a person sees.
"use strict";

const { chromium } = require("@playwright/test");

// How long Playwright waits for a browser to close before killing it, and how
// much longer a worker waits for a killed one to be gone.
const patience = 30000;
const afterKill = 15000;

// What a worker prints for a browser Playwright had to kill.
const killedLine = "a browser had not closed after " + patience / 1000 + " seconds, so it was killed";

// The whole of what Playwright says when closing the browsers still open ran
// out of time, before its list of the worker's tests. A slow fixture is named
// in the same sentence ("exceeded while tearing down ..."), and is not a slow
// close.
const ranOut = /^(Error: )?Worker teardown timeout of \d+ms exceeded\.\s*(Failed worker ran |$)/;

// slowClose says whether an error that belongs to no test is only a browser
// that took too long to close.
function slowClose(error) {
  const message = String((error && (error.message || error.value)) || "").replace(/\u001b\[[0-9;]*m/g, "");
  return ranOut.test(message);
}

// watchClosing has every browser launched in this process say when it had to be
// killed. playwright.config.js calls it, because every worker reads that file
// before its first browser starts, whichever `test` a file uses. It also stops
// waiting for a killed browser that never says it is gone, which Playwright
// would wait for without end.
function watchClosing() {
  const launch = chromium.launch;
  chromium.launch = async function (...args) {
    const browser = await launch.apply(this, args);
    const close = browser.close;
    browser.close = async function (...options) {
      const started = Date.now();
      let timer;
      const givenUp = new Promise((resolve) => {
        timer = setTimeout(resolve, patience + afterKill);
      });
      try {
        await Promise.race([close.apply(this, options), givenUp]);
      } finally {
        clearTimeout(timer);
        if (Date.now() - started >= patience) {
          console.log(killedLine);
        }
      }
    };
    return browser;
  };
}

module.exports = { killedLine, slowClose, watchClosing };
