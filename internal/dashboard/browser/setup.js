// Builds the sample data server (internal/dashboard/fixtureserver) with go
// build into the tests' output folder, starts it with -json serving the
// samples below, and hands each sample's URL and token to the tests in the
// environment. The function it returns stops the server when the tests end;
// the server also stops when this process closes its standard input, so it
// does not outlive a run that was killed before that function ran.
"use strict";

const { execFileSync, spawn } = require("child_process");
const path = require("path");
const readline = require("readline");

// The samples the tests open. A test that opens another sample adds it here.
const samples = ["quiet", "busy", "long", "documents", "documents-waiting", "documents-unreadable", "documents-decisions-unreadable", "documents-labels", "documents-epics", "epics", "goal", "work-items", "work-items-old", "one-dashboard"];

const checkout = path.resolve(__dirname, "..", "..", "..");

module.exports = async function setup() {
  const output = process.env.DASHBOARD_BROWSER_OUTPUT;
  const binary = path.join(output, "fixtureserver");
  // The Makefile passes the Go command it uses, with the flags and the
  // toolchain it exports; run by hand, it is whatever go is on the PATH.
  const go = process.env.YOYODYNE_GO || "go";
  execFileSync(go, ["build", "-o", binary, "./internal/dashboard/fixtureserver"], { cwd: checkout, stdio: "inherit" });

  // The questions sample is in the server package's test binary
  // (fixtureserver/questions_test.go); tests/questions.spec.js starts one for
  // each of its tests.
  execFileSync(go, ["test", "-c", "-o", path.join(output, "questions-sample"), "./internal/dashboard/fixtureserver"], { cwd: checkout, stdio: "inherit" });

  const args = ["-json"];
  for (const name of samples) {
    args.push("-scenario", name);
  }
  args.push(path.join(checkout, "internal", "dashboard", "testdata", "fixtures"));
  const server = spawn(binary, args, { cwd: checkout, stdio: ["pipe", "pipe", "inherit"] });

  const served = await new Promise((resolve, reject) => {
    const found = {};
    const lines = readline.createInterface({ input: server.stdout });
    server.on("error", reject);
    server.on("exit", (code, signal) => {
      reject(new Error("the sample data server ended before it said where every sample is served (exit " + (code === null ? signal : code) + ")"));
    });
    lines.on("line", (line) => {
      let sample;
      try {
        sample = JSON.parse(line);
      } catch (err) {
        reject(new Error("the sample data server printed a line that is not JSON: " + line));
        return;
      }
      found[sample.scenario] = { url: sample.url, token: sample.token };
      if (samples.every((name) => found[name])) {
        resolve(found);
      }
    });
  });
  process.env.YOYO_DASHBOARD_SAMPLES = JSON.stringify(served);

  return async function teardown() {
    if (server.exitCode !== null || server.signalCode !== null) {
      return;
    }
    const ended = new Promise((resolve) => server.once("exit", resolve));
    server.stdin.end();
    server.kill("SIGTERM");
    await ended;
  };
};
