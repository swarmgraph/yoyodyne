#!/usr/bin/env node
// Holds the main page's words (assets/page-words.js) to the read model and to
// the dashboard page design pass (docs/designs/dashboard-design.md, under
// "Rules for the page"):
// every value of each list the read model stores as a code has words in the
// table, and the table has no words for a value the read model does not hold;
// a moment is said to the minute with its zone named, "14:05 UTC" on the
// reading's day and "Dec 2, 14:05 UTC" on another; and a duration is said in
// words. TestThePagesWordsCoverTheReadModelsValues writes the read model's
// lists to a file, names it as the one argument, and runs this with the
// machine set to UTC so the zone is the same on every machine.
//
// Usage: TZ=UTC node page-words.test.js <values.json>

"use strict";

const assert = require("assert");
const fs = require("fs");
const path = require("path");

const words = require(path.join(__dirname, "..", "assets", "page-words.js"));
const { stored: lists, labels, passages } = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));

const checks = [];
function check(name, run) {
  checks.push({ name, run });
}

// Every list the read model sends is in the table, and the table holds the
// list exactly: a value with no words fails, and so do words for a value the
// model no longer holds, which would hide a renamed value.
Object.keys(lists).forEach((list) => {
  check(`every ${list} value the read model holds has words, and no other`, () => {
    const table = words.stored[list];
    assert.ok(table, `the table of words has no list named ${list}`);
    const missing = lists[list].filter((value) => !Object.prototype.hasOwnProperty.call(table, value));
    assert.deepStrictEqual(missing, [], `${list} values with no words: ${missing.join(", ")}`);
    const extra = Object.keys(table).filter((value) => !lists[list].includes(value));
    assert.deepStrictEqual(extra, [], `${list} words for values the read model does not hold: ${extra.join(", ")}`);
    lists[list].forEach((value) => {
      const said = words.said(list, value);
      assert.ok(said && !/_/.test(said), `${list} ${value} is said as ${JSON.stringify(said)}`);
    });
  });
});

// The colours are those of docs/parts/dashboard-styles.md, State words.
check("every value in the table of words has one of the five colours, and no other value has one", () => {
  Object.keys(words.stored).forEach((list) => {
    Object.keys(words.stored[list]).forEach((value) => {
      const tone = words.tones[list] && words.tones[list][value];
      assert.ok(["working", "waiting", "wrong", "landed", "plain"].includes(tone), `${list} ${value} has the colour ${tone}`);
      assert.strictEqual(words.tone(list, value), tone);
    });
  });
  Object.keys(words.tones).forEach((list) => {
    assert.deepStrictEqual(Object.keys(words.tones[list]).sort(), Object.keys(words.stored[list]).sort(), list);
  });
  assert.strictEqual(words.tone("problem", "stalled"), "wrong", "Stalled is red");
  assert.strictEqual(words.tone("phase", "rebasing"), "plain", "a value with no words says nothing good or bad");
});

check("every label on a document has one of the five colours, and no other has one", () => {
  assert.deepStrictEqual(Object.keys(words.labelTones).sort(), labels.slice().sort());
  Object.values(words.labelTones).forEach((tone) => assert.ok(["working", "waiting", "wrong", "landed", "plain"].includes(tone), tone));
});

check("the word beside a passage has one of the five colours in every state, and an edge of its own", () => {
  assert.deepStrictEqual(Object.keys(words.passageTones).sort(), passages.slice().sort());
  Object.values(words.passageTones).forEach((tone) => assert.ok(["working", "waiting", "wrong", "landed", "plain"].includes(tone), tone));
  const css = fs.readFileSync(path.join(__dirname, "..", "assets", "dashboard.css"), "utf8");
  // Built has the solid edge every one of them starts from.
  passages.filter((state) => state !== "built").forEach((state) => assert.ok(css.includes(".passage-word-" + state + " {"), state));
});

check("a value with no words is said so, never shown as its code", () => {
  assert.strictEqual(words.said("phase", "rebasing"), "a value the page has no words for");
  assert.strictEqual(words.said("nothing-like-it", "x"), "a value the page has no words for");
});

const reading = "2026-12-04T22:05:09Z";

check("a moment on the reading's day is the minute and the zone", () => {
  assert.strictEqual(words.moment("2026-12-04T14:05:59Z", reading), "14:05 UTC");
});

check("a moment on another day names the day", () => {
  assert.strictEqual(words.moment("2026-12-02T14:05:00Z", reading), "Dec 2, 14:05 UTC");
});

check("a moment in another year names the year", () => {
  assert.strictEqual(words.moment("2025-12-31T23:59:00Z", reading), "Dec 31, 2025, 23:59 UTC");
});

check("a moment never shows seconds", () => {
  ["2026-12-04T14:05:09Z", "2026-11-04T14:05:09.123Z"].forEach((iso) => {
    assert.ok(!/\d:\d\d:\d\d/.test(words.moment(iso, reading)), words.moment(iso, reading));
  });
});

check("a moment nobody recorded is said so, and text that is not a moment is kept", () => {
  assert.strictEqual(words.moment("", reading), "not recorded");
  assert.strictEqual(words.moment("0001-01-01T00:00:00Z", reading), "not recorded");
  assert.strictEqual(words.moment("soon", reading), "soon");
});

check("a duration is said in words, in its two largest units", () => {
  const cases = [
    [0, "0 seconds"],
    [1, "1 second"],
    [45, "45 seconds"],
    [60, "1 minute"],
    [12 * 60 + 59, "12 minutes"],
    [3600, "1 hour"],
    [2 * 3600 + 5 * 60 + 30, "2 hours 5 minutes"],
    [86400, "1 day"],
    [3 * 86400 + 4 * 3600 + 59 * 60, "3 days 4 hours"],
    [-5, "no time at all; its record is stamped ahead of this reading"]
  ];
  cases.forEach(([seconds, said]) => assert.strictEqual(words.duration(seconds), said, `${seconds} seconds`));
});

check("a dashboard that cannot be reached, or read, is said in ordinary words with what to do", () => {
  assert.match(words.unreachable, /^the dashboard could not be reached, so it may have stopped; start it again with `yoyo start`/);
  assert.match(words.unreachable, /if this page then asks for a token, paste your own/);
  assert.match(words.unreadable, /^the dashboard answered, but this page could not read the answer; reload the page/);
  [words.unreachable, words.unreadable].forEach((said) => assert.doesNotMatch(said, /services\.|JSON|process|fetch/));
});

// The pages take those words from the table, so none says it its own way.
check("no page words an unreachable or unreadable dashboard for itself", () => {
  const assets = path.join(__dirname, "..", "assets");
  fs.readdirSync(assets).filter((name) => name.endsWith(".js") && name !== "page-words.js" && name !== "chart.umd.js").forEach((name) => {
    const script = fs.readFileSync(path.join(assets, name), "utf8");
    assert.doesNotMatch(script, /could not be reached \(|was not JSON|dashboard process may have stopped/, name);
  });
  ["dashboard", "backlog", "delivery", "documents", "document"].forEach((name) => {
    const script = fs.readFileSync(path.join(assets, name + ".js"), "utf8");
    assert.match(script, /pageWords\.unreachable/, name);
    assert.match(script, /pageWords\.unreadable/, name);
  });
});

let failed = 0;
checks.forEach(({ name, run }) => {
  try {
    run();
  } catch (error) {
    failed += 1;
    console.error(`FAIL ${name}: ${error.message}`);
  }
});
if (failed > 0) {
  process.exit(1);
}
console.log(`ok ${checks.length} checks`);
