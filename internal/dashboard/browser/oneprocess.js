// The reporter `make dashboard-browser-one-process` adds after Playwright's own
// list (playwright.config.js). It prints, at the end, how many tests ran and
// how many failed, and what the run did about Chromium as one process closing
// when a second page opens: each worker kept one page for all its tests. Any
// test that still failed on a closed browser is named apart from the rest,
// because that failure is the setting not holding rather than the page.
"use strict";

const closedBrowser = "Target page, context or browser has been closed";

class OneProcessReporter {
  onBegin(config, suite) {
    this.suite = suite;
  }

  printsToStdio() {
    return false;
  }

  onEnd() {
    const ran = [];
    const failed = [];
    const closed = [];
    for (const test of this.suite.allTests()) {
      const results = test.results;
      if (results.length === 0 || test.outcome() === "skipped") {
        continue;
      }
      ran.push(test);
      if (test.outcome() !== "unexpected") {
        continue;
      }
      failed.push(test);
      const last = results[results.length - 1];
      if ((last.errors || []).some((error) => (error.message || "").includes(closedBrowser))) {
        closed.push(test);
      }
    }
    const name = (test) => `[${test.parent.project().name}] ${test.titlePath().slice(3).join(" › ")}`;
    const lines = [
      "",
      `Chromium ran as one process: ${ran.length} tests ran, ${failed.length} failed.`,
      "Chromium as one process closes when a second page opens, so each worker kept one page for all its tests, sent to about:blank with its cookies and storage cleared between them, and a test that failed ended its worker so the next test started a new browser.",
    ];
    if (closed.length > 0) {
      lines.push(`${closed.length} of the failed tests met a closed browser, which means keeping one page did not hold for them and says nothing about the page they test:`);
      for (const test of closed) {
        lines.push(`  ${name(test)}`);
      }
    }
    process.stdout.write(lines.join("\n") + "\n");
  }
}

module.exports = OneProcessReporter;
