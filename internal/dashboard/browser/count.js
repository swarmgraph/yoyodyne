// A Playwright reporter that says how many browser tests ran and how each
// ended, in all and on each sample a test opened, and fails the run when no
// test ran or the browser did not start. A check that ran no browser test
// checked nothing, so it must never be read as a pass, and a reader of the
// check's output, kept in the run's event log, should not have to count the
// list reporter's lines to know what ran.
//
// Before it counts, it has the tests that ended on their time limit or lost
// their page run once more (again.js), and its last lines name each of them. In
// that second run it only writes down how each test ended, for the first run's
// reporter to count.
//
// A browser that took too long to close after its tests had finished (close.js)
// fails nothing by itself, and is said in the last lines. Every other error that
// belongs to no test fails the run.
//
// The Makefile names a file in DASHBOARD_BROWSER_COUNT, and this reporter
// writes the number of tests that ran there when the run ends. The Makefile
// refuses a run that exits zero without writing it, or that wrote zero, so a
// run in which this reporter never ended cannot pass either.
"use strict";

const fs = require("fs");
const again = require("./again");
const { killedLine, slowClose } = require("./close");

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
    // The first error that belongs to no test and is not a slow close.
    this.setupError = "";
    // How many browsers took too long to close, and whether Playwright
    // reported any of them as an error.
    this.slowCloses = 0;
    this.slowCloseError = false;
    // How each test run again ended the second time, by its id.
    this.second = {};
  }

  onBegin(config, suite) {
    this.config = config;
    this.suite = suite;
  }

  printsToStdio() {
    return true;
  }

  onError(error) {
    if (slowClose(error)) {
      this.slowCloses++;
      this.slowCloseError = true;
    } else if (!this.setupError) {
      this.setupError = firstLine(error && (error.message || error.value)) || "an error with no message";
    }
  }

  // A worker says here that Playwright killed a browser that would not close.
  onStdOut(chunk) {
    this.slowCloses += String(chunk).split("\n").filter((line) => line === killedLine).length;
  }

  onTestEnd(test, result) {
    this.last.set(test.id, { test, result });
  }

  // toRunAgain lists the tests that failed on their time limit or a closed
  // page, with why.
  toRunAgain() {
    const found = [];
    for (const { test, result } of this.last.values()) {
      const why = test.outcome() === "unexpected" ? again.why(result) : "";
      if (why) {
        found.push({ id: test.id, name: name(test), why });
      }
    }
    return found;
  }

  // neverRan counts the tests Playwright left out without the test asking to
  // be, as it does the rest of a file whose shared setup failed. Running the
  // one that failed again says nothing about those.
  neverRan() {
    const tests = this.suite ? this.suite.allTests() : [];
    return tests.filter((test) => test.expectedStatus !== "skipped" && test.results.every((result) => result.status === "skipped")).length;
  }

  // tally reads each test's last attempt: how it ended, whether it was marked
  // as expected to fail, the samples it opened, and why the browser went away
  // where it did.
  tally() {
    this.tests = [];
    this.browserError = "";
    this.launchError = "";
    for (const { test, result } of this.last.values()) {
      const outcome = this.second[test.id] === "passed" ? "flaky" : test.outcome();
      const samples = new Set();
      for (const annotation of [...(test.annotations || []), ...(result.annotations || [])]) {
        if (annotation.type === "sample" && annotation.description) {
          samples.add(annotation.description);
        }
      }
      let closed = false;
      for (const error of outcome === "flaky" ? [] : result.errors || []) {
        const message = error.message || error.value || "";
        if (browserGone.some((pattern) => pattern.test(message))) {
          closed = true;
          this.browserError = this.browserError || firstLine(message);
        }
        if (!this.launchError && notStarted.some((pattern) => pattern.test(message))) {
          this.launchError = firstLine(message);
        }
      }
      this.tests.push({ outcome, marked: test.expectedStatus === "failed", closed, samples: [...samples] });
    }
  }

  async onEnd(result) {
    const second = process.env[again.secondRun];
    if (second) {
      fs.writeFileSync(second, JSON.stringify(Object.fromEntries([...this.last].map(([id, { result }]) => [id, result.status]))));
      return undefined;
    }
    const interrupted = result.status !== "passed" && result.status !== "failed";
    const chosen = oneProcess || interrupted ? [] : this.toRunAgain();
    const tooMany = chosen.length > again.most;
    if (chosen.length > 0 && !tooMany) {
      console.log("");
      console.log("running again, one at a time, " + tests(chosen.length) + " that ended on a time limit or lost the page:");
      this.second = await again.runAgain(this.config, chosen.map((test) => test.id));
    }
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
    if (tooMany) {
      causes.push(tests(chosen.length) + " ended on a time limit or lost the page, and at most " + again.most + " are run again, so none was");
    }
    const neverRan = this.neverRan();
    if ((chosen.length > 0 || this.slowCloseError) && neverRan > 0) {
      causes.push(tests(neverRan) + " never ran, because what they share with a test that failed did");
    }
    for (const cause of causes) {
      console.log(failed + cause);
    }
    // Last, whatever the result, so a test that needed a second run is seen.
    for (const test of chosen) {
      console.log((tooMany ? "not run again: " : "run again: ") + test.name + ", because " + test.why + (tooMany ? "" : "; " + this.secondEnding(test.id)));
    }
    if (this.slowCloses > 0) {
      const one = this.slowCloses === 1;
      console.log("slow to close: " + this.slowCloses + (one ? " browser" : " browsers") + " took too long to close after the tests in " + (one ? "it had finished, and was" : "them had finished, and were") + " stopped; that alone does not fail the check");
    }
    if (causes.length > 0) {
      return result.status === "passed" ? { status: "failed" } : undefined;
    }
    // A failure Playwright reports outside any test, such as in the setup,
    // still fails the run, as does any test left failing.
    if ((chosen.length > 0 || this.slowCloseError) && result.status === "failed" && !this.setupError && !this.tests.some((test) => test.outcome === "unexpected")) {
      return { status: "passed" };
    }
    return undefined;
  }

  // secondEnding says how a test ended the second time it ran.
  secondEnding(id) {
    const status = this.second[id];
    if (status === "passed") {
      return "it passed the second time";
    }
    if (status === "timedOut") {
      return "it ended on its time limit the second time too, so the check fails";
    }
    return (status && status !== "skipped" ? "it failed the second time too" : "it did not run the second time") + ", so the check fails";
  }
}

function tests(count) {
  return count + (count === 1 ? " test" : " tests");
}

// name says which test, as Playwright's own list does.
function name(test) {
  const [, project, file, ...titles] = test.titlePath();
  return "[" + project + "] " + file + ":" + test.location.line + " " + titles.join(" › ");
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
