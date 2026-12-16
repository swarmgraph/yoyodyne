// A Playwright reporter that says how many browser tests ran and how each
// ended, in all and on each sample a test opened, and fails the run when no
// test ran or the browser did not start. A check that ran no browser test
// checked nothing, so it must never be read as a pass, and a reader of the
// check's output, kept in the run's event log, should not have to count the
// list reporter's lines to know what ran.
//
// The Makefile names a file in DASHBOARD_BROWSER_COUNT, and this reporter
// writes the number of tests that ran there when the run ends. The Makefile
// refuses a run that exits zero without writing it, or that wrote zero, so a
// run in which this reporter never ended cannot pass either.
"use strict";

const fs = require("fs");

// The line a run that checked nothing prints, before its cause.
const failed = "the dashboard browser check failed: ";

// The line the developer's one-process run prints where Chromium would not
// start that way, which says nothing against the change
// (docs/designs/dashboard-design.md, under "Browser tests", a developer's own
// run).
const noOneProcess = "the dashboard browser run could not start Chromium as one process: ";

// What Playwright says when Chromium would not start, and when it went away
// under a test, as opposed to a check the page failed.
const notStarted = [/browserType\.launch/, /Failed to launch/];
const browserGone = [...notStarted, /Target page, context or browser has been closed/, /Browser closed/];

// The developer's one-process run (`make dashboard-browser-one-process`), where
// Chromium not starting or closing is no failure of the change; the harness's
// run never sets this.
const oneProcess = process.env.DASHBOARD_BROWSER_ONE_PROCESS === "1";

class CountReporter {
  constructor() {
    // Each test's last attempt, by its id: Playwright reports every attempt of
    // a test that is tried again, and only the last says how it ended.
    this.last = new Map();
    this.setupError = "";
  }

  printsToStdio() {
    return true;
  }

  onError(error) {
    if (!this.setupError) {
      this.setupError = firstLine(error && (error.message || error.value));
    }
  }

  onTestEnd(test, result) {
    this.last.set(test.id, { test, result });
  }

  // tally reads each test's last attempt: how it ended, whether it was marked
  // as expected to fail, the samples it opened, and why the browser went away
  // where it did.
  tally() {
    this.tests = [];
    this.browserError = "";
    this.launchError = "";
    for (const { test, result } of this.last.values()) {
      const samples = new Set();
      for (const annotation of [...(test.annotations || []), ...(result.annotations || [])]) {
        if (annotation.type === "sample" && annotation.description) {
          samples.add(annotation.description);
        }
      }
      let closed = false;
      for (const error of result.errors || []) {
        const message = error.message || error.value || "";
        if (browserGone.some((pattern) => pattern.test(message))) {
          closed = true;
          this.browserError = this.browserError || firstLine(message);
        }
        if (!this.launchError && notStarted.some((pattern) => pattern.test(message))) {
          this.launchError = firstLine(message);
        }
      }
      this.tests.push({ outcome: test.outcome(), marked: test.expectedStatus === "failed", closed, samples: [...samples] });
    }
  }

  onEnd(result) {
    this.tally();
    const ran = this.tests.filter((test) => test.outcome !== "skipped");
    console.log("");
    console.log("dashboard browser tests: " + describe(this.tests));
    const samples = [...new Set(this.tests.flatMap((test) => test.samples))].sort();
    for (const sample of samples) {
      console.log("  on the " + sample + " sample: " + describe(this.tests.filter((test) => test.samples.includes(sample))));
    }
    // A test that ended before it opened a sample, such as one whose browser
    // did not start, is counted on no sample above, so it is counted here.
    const opened = this.tests.filter((test) => test.samples.length === 0 && test.outcome !== "skipped");
    if (opened.length > 0) {
      console.log("  before opening any sample: " + describe(opened));
    }
    const count = process.env.DASHBOARD_BROWSER_COUNT;
    if (count) {
      fs.writeFileSync(count, String(ran.length) + "\n");
    }
    // A test marked as expected to fail would count a browser that went away
    // under it as the failure it expects, so a browser that did not start
    // fails the run even where every test ended as expected. In the
    // developer's one-process run Chromium not starting or closing says
    // nothing against the change: it is said in its own words, oneprocess.js
    // names the tests a closed browser failed, and only a run in which no test
    // ran is failed here.
    const causes = [];
    if (ran.length === 0) {
      causes.push("no browser test ran, so nothing was checked" + (this.setupError ? " (" + this.setupError + ")" : ""));
    }
    if (oneProcess) {
      if (this.launchError) {
        console.log(noOneProcess + this.launchError);
      }
    } else if (this.browserError) {
      causes.push("the browser did not start, or closed under a test: " + this.browserError);
    }
    for (const cause of causes) {
      console.log(failed + cause);
    }
    if (causes.length > 0 && result.status === "passed") {
      return { status: "failed" };
    }
    return undefined;
  }
}

// describe says how many tests ran and how they ended, in plain words.
function describe(tests) {
  const count = (keep) => tests.filter(keep).length;
  const ran = count((test) => test.outcome !== "skipped");
  const parts = [
    count((test) => test.outcome === "expected" && !test.marked) + " passed",
    count((test) => test.outcome === "expected" && test.marked) + " marked as expected to fail and still failing",
    count((test) => test.outcome === "unexpected") + " failed",
  ];
  const closed = count((test) => test.outcome === "unexpected" && test.closed);
  if (closed) {
    parts[2] += " (" + closed + " of them because the browser did not start or closed)";
  }
  const flaky = count((test) => test.outcome === "flaky");
  if (flaky) {
    parts.push(flaky + " passed only when tried again");
  }
  const skipped = count((test) => test.outcome === "skipped");
  if (skipped) {
    parts.push(skipped + " skipped");
  }
  return ran + (ran === 1 ? " test ran: " : " tests ran: ") + parts.join(", ");
}

function firstLine(text) {
  return String(text || "")
    .replace(/\u001b\[[0-9;]*m/g, "")
    .split("\n")
    .map((line) => line.trim())
    .find((line) => line) || "";
}

module.exports = CountReporter;
