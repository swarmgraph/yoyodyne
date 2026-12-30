// Which browser tests are run once more, and the running of them. A test that
// ended on its own overall time limit, or because its page, context or browser
// closed, says more about how busy the computer was than about the page, so
// count.js runs it again by itself once the others have finished. A wrong
// result is never run again. docs/guides/running-the-dashboards-browser-tests.md
// says what a person sees of this.
"use strict";

const { spawn } = require("child_process");
const fs = require("fs");
const path = require("path");

// The most tests one check runs again. More than this ending the same way is a
// fault worth reading rather than a test or two that met a busy moment.
const most = 3;

// Set, in the second run alone, to the file count.js writes how each test
// ended to; it is what tells that run it is the second.
const secondRun = "DASHBOARD_BROWSER_AGAIN";

const onLimit = "it ended on its own time limit";
const onClosed = "its page, context or browser closed";

// What Playwright 1.56.1 says when a test's overall limit passed: in the test
// or a hook, in taking a fixture or the worker down, in an action the limit
// cut off, and at the end of the log of a check that repeats until it passes.
const limitWords = [
  /^(Error: )?Test timeout of \d+ms exceeded/,
  /^Tearing down ".*" exceeded the test timeout of \d+ms/,
  /^Worker teardown timeout of \d+ms exceeded/,
  /^"\w+" hook timeout of \d+ms exceeded/,
  /^Fixture ".*" timeout of \d+ms exceeded during (setup|teardown)/,
  /^(Error: )?[\w.]+: Test timeout of \d+ms exceeded/,
  /\nCall Log:\n- Test timeout of \d+ms exceeded\s*$/,
];
const closedWords = /^(Error: )?([\w.]+: )?(Target page, context or browser has been closed|Browser closed)/;

// Whether a check on the page was cut off before it finished. Playwright gives
// such a check no reason, but one that gave up looking by itself carries a
// "Timeout:" line with its own limit, and one that could not be made at all
// carries an "Error:" line saying why.
function cutOff(message) {
  // A check given words of its own has them on the lines before this one.
  const lines = message.split("\n");
  const at = lines.findIndex((line) => /^(Error: )?expect\((locator|page)\)\..* failed$/.test(line));
  const rest = lines.slice(at + 1);
  return at >= 0
    && !rest.some((line) => /^Timeout:/.test(line))
    && !rest.some((line) => /^Error: /.test(line) && line !== "Error: element(s) not found");
}

// why says why a test is worth running again, or "" where it is not: every
// error it ended with has to be its time limit or a closed page, so a test that
// also has a wrong result counts as a wrong result. A browser that would not
// start is not a closed one, though Playwright can word it as both.
function why(result) {
  if (result.status !== "failed" && result.status !== "timedOut") {
    return "";
  }
  let limit = result.status === "timedOut";
  let closed = false;
  for (const error of result.errors || []) {
    const message = String(error.message || error.value || "").replace(/\u001b\[[0-9;]*m/g, "");
    if (/browserType\.launch|Failed to launch/.test(message)) {
      return "";
    }
    if (limitWords.some((words) => words.test(message))) {
      limit = true;
    } else if (closedWords.test(message) || cutOff(message)) {
      closed = true;
    } else {
      return "";
    }
  }
  return limit ? onLimit : closed ? onClosed : "";
}

// runAgain runs the tests with these ids once more, one at a time, in a second
// Playwright with the first one's configuration, and returns the status each
// ended with, by id. An id missing from the answer did not run. Playwright's
// --last-failed reads the ids from the output folder, which is one of the
// second run's own, so the first run's screenshots stay.
async function runAgain(config, ids) {
  const folder = path.join(process.env.DASHBOARD_BROWSER_OUTPUT, "again");
  const results = path.join(folder, "results");
  const ended = path.join(folder, "ended.json");
  fs.rmSync(folder, { recursive: true, force: true });
  fs.mkdirSync(results, { recursive: true });
  fs.writeFileSync(path.join(results, ".last-run.json"), JSON.stringify({ status: "failed", failedTests: ids }));
  const args = [require.resolve("@playwright/test/cli"), "test", "--config", config.configFile, "--last-failed", "--workers=1", "--output", results];
  const problem = await new Promise((resolve) => {
    const child = spawn(process.execPath, args, { stdio: "inherit", env: { ...process.env, [secondRun]: ended } });
    child.on("error", (error) => resolve(error.message));
    child.on("close", () => resolve(""));
  });
  try {
    return JSON.parse(fs.readFileSync(ended, "utf8"));
  } catch (error) {
    console.log("the second run did not say how its tests ended: " + (problem || error.message));
    return {};
  }
}

module.exports = { most, secondRun, why, runAgain };
