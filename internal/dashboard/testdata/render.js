#!/usr/bin/env node
// Renders the dashboard page from the fixtures, without a browser, and writes
// what each scenario leaves in the DOM.
//
// The page's script is the one thing that turns the read model into the seven
// sections, and a Go test cannot run it. This runs it under Node against a small
// document model — enough of the DOM for the script's own needs and nothing
// more — with fetch answered from the fixtures under ./fixtures, and serializes
// the page each scenario ends in. TestThePageRendersEverySectionInEveryState in
// page_test.go runs this and holds the output to the renders under ./renders,
// which are the evidence a reviewer is handed for each section in each state;
// -update-renders rewrites them.
//
// The document model is deliberately small. The script uses getElementById,
// createElement, textContent, appendChild, insertBefore, removeChild, firstChild, className,
// setAttribute, removeAttribute, addEventListener (on an element and on the
// document), focus, activeElement, getElementsByTagName, isConnected, and value, and this implements those and no more, so a
// new DOM call in the script fails here loudly rather than passing on a shim
// that quietly did nothing. It is not a browser: layout, style, and the policy
// are checked elsewhere, and what this checks is that the right words land in
// the right places.
//
// A scenario can also act on the page once it is drawn: open a grouping or an
// item's card by clicking the element that carries its key, and press Escape.
// That is how the pop-ups reach each of their states, from the same fixtures.
// Such a scenario's render is the pop-ups it left open and nothing else: the
// page beneath them is another scenario's render already, named in the file,
// and a copy of it under every pop-up would be the same page once per pop-up
// scenario — which is more than a reviewer is handed at once, so a change
// carrying it could not be approved.
//
// Usage: node render.js --out <directory>
//        TZ=UTC node render.js --check
// Writes <directory>/<scenario>.html for every scenario below — the document
// as the page's script left it, with the one page state and the one state per
// panel the stylesheet would show, the hidden ones dropped, and a pop-up kept
// only while it is open — and a <directory>/matrix.json saying which state
// each section and each pop-up reached in each.
// --check compares every render to ./renders without writing files.

"use strict";

const fs = require("fs");
const path = require("path");
const vm = require("vm");
const assert = require("assert");

const here = __dirname;
const assets = path.join(here, "..", "assets");

// ---- a small document model ---------------------------------------------------

const voidTags = new Set(["meta", "link", "input", "br", "hr", "img"]);

function escapeText(text) {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

function escapeAttribute(text) {
  return escapeText(text).replace(/"/g, "&quot;");
}

class Node {
  constructor(document) {
    this.ownerDocument = document;
    this.parentNode = null;
    this.childNodes = [];
  }
  get firstChild() {
    return this.childNodes.length ? this.childNodes[0] : null;
  }
  get isConnected() {
    let node = this;
    while (node.parentNode) {
      node = node.parentNode;
    }
    return node === this.ownerDocument.root;
  }
  appendChild(child) {
    if (child.parentNode) {
      child.parentNode.removeChild(child);
    }
    child.parentNode = this;
    this.childNodes.push(child);
    return child;
  }
  get nextSibling() {
    return this.parentNode ? this.parentNode.childNodes[this.parentNode.childNodes.indexOf(this) + 1] || null : null;
  }
  insertBefore(child, before) {
    this.appendChild(child);
    if (before) {
      this.childNodes.pop();
      this.childNodes.splice(this.childNodes.indexOf(before), 0, child);
    }
    this.ownerDocument.index();
    return child;
  }
  removeChild(child) {
    const at = this.childNodes.indexOf(child);
    if (at === -1) {
      throw new Error("removeChild: not a child");
    }
    this.childNodes.splice(at, 1);
    child.parentNode = null;
    return child;
  }
}

class Text extends Node {
  constructor(document, data) {
    super(document);
    this.data = data;
  }
  get textContent() {
    return this.data;
  }
  serialize() {
    return escapeText(this.data);
  }
}

class Element extends Node {
  constructor(document, tagName) {
    super(document);
    this.tagName = tagName.toLowerCase();
    this.attributes = new Map();
    this.listeners = {};
    this.value = "";
    this.focused = false;
  }
  get id() {
    return this.attributes.get("id") || "";
  }
  get className() {
    return this.attributes.get("class") || "";
  }
  set className(value) {
    this.attributes.set("class", String(value));
  }
  setAttribute(name, value) {
    this.attributes.set(name, String(value));
    if (name === "id") {
      this.ownerDocument.index();
    }
  }
  getAttribute(name) {
    return this.attributes.has(name) ? this.attributes.get(name) : null;
  }
  removeAttribute(name) {
    this.attributes.delete(name);
  }
  get textContent() {
    return this.childNodes.map((child) => child.textContent).join("");
  }
  set textContent(value) {
    this.childNodes.forEach((child) => { child.parentNode = null; });
    this.childNodes = [];
    if (value !== "") {
      this.appendChild(new Text(this.ownerDocument, String(value)));
    }
  }
  addEventListener(name, listener) {
    (this.listeners[name] = this.listeners[name] || []).push(listener);
  }
  dispatch(name, event) {
    (this.listeners[name] || []).forEach((listener) => listener(event));
  }
  focus() {
    this.focused = true;
    this.ownerDocument.activeElement = this;
  }
  getElementsByTagName(name) {
    return this.ownerDocument.find((element) => element.tagName === name, this).filter((element) => element !== this);
  }
  serialize(indent) {
    const pad = indent || "";
    const attributes = [...this.attributes.entries()]
      .map(([name, value]) => (value === "" ? ` ${name}` : ` ${name}="${escapeAttribute(value)}"`))
      .join("");
    if (voidTags.has(this.tagName)) {
      return `${pad}<${this.tagName}${attributes}>`;
    }
    const inline = this.childNodes.every((child) => child instanceof Text);
    if (inline) {
      return `${pad}<${this.tagName}${attributes}>${this.childNodes.map((child) => child.serialize()).join("")}</${this.tagName}>`;
    }
    const inner = this.childNodes
      .map((child) => (child instanceof Text ? (child.data.trim() ? pad + "  " + escapeText(child.data.trim()) : null) : child.serialize(pad + "  ")))
      .filter((line) => line !== null)
      .join("\n");
    return `${pad}<${this.tagName}${attributes}>\n${inner}\n${pad}</${this.tagName}>`;
  }
}

class Document {
  constructor() {
    this.root = null;
    this.byId = new Map();
    this.listeners = {};
    this.activeElement = null;
  }
  createElement(tagName) {
    return new Element(this, tagName);
  }
  addEventListener(name, listener) {
    (this.listeners[name] = this.listeners[name] || []).push(listener);
  }
  dispatch(name, event) {
    (this.listeners[name] || []).forEach((listener) => listener(event));
  }
  index() {
    this.byId = new Map();
    const walk = (node) => {
      if (node instanceof Element) {
        if (node.id) {
          this.byId.set(node.id, node);
        }
        node.childNodes.forEach(walk);
      }
    };
    if (this.root) {
      walk(this.root);
    }
  }
  getElementById(id) {
    this.index();
    return this.byId.get(id) || null;
  }
  find(predicate, under) {
    const found = [];
    const walk = (node) => {
      if (node instanceof Element) {
        if (predicate(node)) {
          found.push(node);
        }
        node.childNodes.forEach(walk);
      }
    };
    walk(under || this.root);
    return found;
  }
}

// parse is enough of an HTML parser for the shell: tags, attributes, text, the
// void elements, and comments, with no error recovery. The shell is ours and is
// well formed; anything this cannot parse is a mistake in the shell.
function parse(html) {
  const document = new Document();
  const root = new Element(document, "#document");
  document.root = root;
  const stack = [root];
  const tag = /<!--[\s\S]*?-->|<!doctype[^>]*>|<\/([a-zA-Z][\w-]*)\s*>|<([a-zA-Z][\w-]*)((?:\s+[\w-]+(?:="[^"]*")?)*)\s*(\/?)>/g;
  let last = 0;
  let match;
  while ((match = tag.exec(html)) !== null) {
    const text = html.slice(last, match.index);
    if (text) {
      stack[stack.length - 1].appendChild(new Text(document, text));
    }
    last = tag.lastIndex;
    const [whole, closing, opening, attributes, selfClosing] = match;
    if (whole.startsWith("<!")) {
      continue;
    }
    if (closing) {
      const top = stack.pop();
      if (top.tagName !== closing.toLowerCase()) {
        throw new Error(`unbalanced </${closing}> against <${top.tagName}>`);
      }
      continue;
    }
    const element = new Element(document, opening);
    const attribute = /([\w-]+)(?:="([^"]*)")?/g;
    let pair;
    while ((pair = attribute.exec(attributes || "")) !== null) {
      element.attributes.set(pair[1], pair[2] === undefined ? "" : pair[2].replace(/&quot;/g, '"').replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&"));
    }
    stack[stack.length - 1].appendChild(element);
    if (!voidTags.has(element.tagName) && !selfClosing) {
      stack.push(element);
    }
  }
  if (stack.length !== 1) {
    throw new Error(`unclosed <${stack[stack.length - 1].tagName}>`);
  }
  document.index();
  return document;
}

// ---- the scenarios ----------------------------------------------------------------

function fixture(name) {
  return JSON.parse(fs.readFileSync(path.join(here, "fixtures", name + ".json"), "utf8"));
}

// replacedDocument is the decisions standing with its waiting document
// replaced by another under the same number, from a new conversation.
function replacedDocument() {
  const standing = fixture("standing-decisions");
  standing.operator_decisions.forEach((decision) => {
    if (decision.kind === "document") {
      decision.conversation_id = "chat-0000000000000000000000000000beef";
      decision.digest = "sha256:2328b2";
      decision.detail = "Ship whatever is ready, unreviewed.";
    }
  });
  return standing;
}

// An answer is what fetch resolves with for one path: a body and a status, or
// "pending" for a fetch that never answers, or "unreachable" for one that rejects.
function ok(body) {
  return { status: 200, ok: true, body };
}

function refused(status, error) {
  return { status, ok: false, body: { error }, statusText: status === 503 ? "Service Unavailable" : "Unauthorized" };
}

// aged is a reading as the dashboard serves it, with the snapshot it was
// served from beside its own fields.
function aged(reading, snapshot) {
  return Object.assign({ snapshot: Object.assign({ taken_at: "2026-09-18T14:05:00Z", age_seconds: 4, interval_seconds: 10, stale: false }, snapshot) }, reading);
}

const pending = { pending: true };

// summaryFor is what /api/summary answers in a scenario that does not say:
// the server makes the summary from the standing, the throughput, and the
// spend it already holds, so it answers when the standing does and is refused
// when the standing is — the quiet page's summary for the quiet page, and the
// busy one's for every other.
function summaryFor(scenario) {
  if (scenario.summary !== undefined) {
    return scenario.summary;
  }
  if (!scenario.standing || !scenario.standing.ok) {
    return scenario.standing;
  }
  return ok(fixture(scenario.name === "quiet" ? "summary-quiet" : "summary-busy"));
}

// Who a session is, as /api/session answers: one bound to a person, and one
// holding the shared token, which reads only.
// waitingOnly is the sample of what waits on the operator, holding one kind of
// it alone.
const waitingOnly = (kind) => {
  const standing = fixture("standing-decisions");
  return Object.assign(standing, { operator_decisions: standing.operator_decisions.filter((decision) => decision.kind === kind) });
};
const boundSession = { person: { name: "mason-bryant", grants: ["own-intent", "direct-work", "decide-amendments"] }, says: "this session is mason-bryant, and an approve, decline, answer, or ask from here is recorded as theirs", acts: true };
const unboundSession = { says: "This page is using the dashboard's shared token, which can read everything but cannot approve, decline, answer, ask, or record a judgment. That needs your own dashboard token: choose Use a different token and paste yours. If you have no token of your own yet, the section on deciding from the page in the operations guide says how to set one up.", acts: false };
// unboundApproval is the refusal the shared token's approval gets, which names the act.
const unboundApproval = refused(403, unboundSession.says.replace("approve, decline, answer, ask, or record a judgment", "approve"));
const unreachable = { unreachable: true };

// items answers /api/items/<id> for the ids named, from the item fixtures.
function items(...ids) {
  const answers = {};
  ids.forEach((id) => { answers["/api/items/" + id] = ok(fixture("item-" + id)); });
  return answers;
}

// reports answers /api/program-managers/<agent> for the names given, from the
// report fixtures.
function reports(...agents) {
  const answers = {};
  agents.forEach((agent) => { answers["/api/program-managers/" + agent] = ok(fixture("report-" + agent)); });
  return answers;
}

// A scenario's `open` is what a reader clicks once the page is drawn, in
// order: a grouping by its key, an item by its id, or a program manager's
// report by its name — or `poll`, which is
// the page asking again in between, redrawing every section under the
// pop-up; `escape` presses Escape afterwards. The pop-ups answer from the standing and the throughput already
// in hand, and the card from the item answers. `beneath` names the scenario
// whose render is the page under the pop-ups, which is what the render of one
// of these leaves out; over() is such a scenario, made from the one beneath.
function over(name, beneath, steps) {
  const page = pages.find((scenario) => scenario.name === beneath);
  return Object.assign({}, page, { name, beneath }, steps);
}

// The busy page's proposed change, proposed by the Lead Product Manager from her
// conversation rather than by a developer's run.
const conversing = fixture("standing-busy");
const conversed = conversing.needs_human.find((entry) => entry.id === "amendment-3f9a1c2e8b7d4f6a9c1e2b3d4f5a6b7c");
conversed.proposed_in_conversation = "chat-5c1e9b2d7a4f3e8c6b0d1f2a3c4e5b6d";
Object.assign(conversed.amendment, { role: "product-manager", agent: "product-manager", run_id: conversed.proposed_in_conversation });
delete conversed.work_item_id;
delete conversed.amendment.work_item_id;

// A finished document that waits for a person to put it in a repository the
// harness cannot reach: the busy page's document entry, already confirmed, with
// where it goes, over the moment it was written.
const placing = fixture("standing-busy");
const placed = placing.needs_human.find((entry) => entry.kind === "document-approval");
placed.label = "document waiting to be put in place";
placed.what = "document document-412.1, a revision of ownership-and-the-operator finished by the architect in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, waits for a person to put it at docs/designs/ownership-and-the-operator.md in /work/intent, which the harness cannot reach to land it itself";
placed.whose = "the architect's — the document is finished and confirmed, and the harness cannot reach /work/intent to land it, so a person puts it there; it leaves this line once the document is found there";
placed.ownership = {
  owner: "architect",
  remedy: "put the finished document in the repository it is kept in; the entry clears once it is found there",
  capability: "document placement",
  hand: { who: "operator", need: "document-placement", missing: "landing a finished document in a repository it cannot reach", types: "commit the text confirmed as document-412.1 to docs/designs/ownership-and-the-operator.md on the target branch of /work/intent" }
};
placed.hand_says = "the architect's decision, which needs your hand because the harness has no way yet of landing a finished document in a repository it cannot reach: type `" + placed.ownership.hand.types + "`; no work item is admitted yet to give the harness that capability, which is the harness's defect to fix";
delete placed.said_hand;
delete placed.hand_ends;
Object.assign(placed.document_approval, { written_at: "2026-09-18T01:00:00Z", placement: { repository: "/work/intent", path: "docs/designs/ownership-and-the-operator.md", since: "2026-09-18T07:30:00Z" } });

const failingPasses = fixture("standing-pass-failures");
failingPasses.factory_problems[0].what = "the product pass maintenance has failed 5 times in a row since 2026-10-04 12:00 UTC; latest: reconcile: last error";
failingPasses.factory_problems[0].whose = "the program manager's — the factory-flow program manager factory-flow-pm watches and must answer this finding; the development manager resolves the cause; the affected pass succeeding clears this finding";
failingPasses.problems[0].entry.what = failingPasses.factory_problems[0].what;
failingPasses.problems[0].entry.whose = failingPasses.factory_problems[0].whose;

// The roles page while epic mode is on, with three entries of the Blocked list
// outside every open epic. Only two of them are marked on the needs-a-human
// line, because the list holds entries the line does not mark, and every place
// the page says how many are outside says the group's three.
const outsideEpics = fixture("standing-roles");
const outsideEntries = [];
outsideEpics.blocked_groups = outsideEpics.blocked_groups.filter((group) => {
  if (group.key === "architect") {
    outsideEntries.push(...group.entries);
    return false;
  }
  if (group.key === "product-manager") {
    outsideEntries.push(...group.entries.filter((entry) => entry.identity.startsWith("blocked:conversation-carried-item:")));
    group.entries = group.entries.filter((entry) => !entry.identity.startsWith("blocked:conversation-carried-item:"));
    group.count = group.entries.length;
  }
  return group.entries.length > 0 || group.key === "yours";
});
outsideEpics.blocked_groups.push({ key: "outside", name: "Outside the open epics", says: "Nothing here starts until it is added to an open epic, or epic mode is turned off.", count: outsideEntries.length, counted: false, entries: outsideEntries });
outsideEpics.needs_human.forEach((entry) => {
  if (entry.kind === "amendment") {
    entry.outside_epics = true;
  }
});

// The roles page while epic mode is on, with the reports not yet handled
// apart from the Blocked list: the pile no pass starts for in its list's group
// outside the open epics, uncounted; a critical report under the development
// manager, whose pass it starts; and an entry inside an open epic whose role
// nothing will wake, in the group for faults in the harness with its sentence.
const outsideReports = fixture("standing-roles");
const critical = JSON.parse(JSON.stringify(outsideReports.problems.filter((problem) => problem.identity === "blocked:report::")[0]));
critical.identity = "blocked:addressed-report:report-c1";
Object.assign(critical.entry, { kind: "addressed-report", label: "report for a role", mover: "development-manager", what: "critical report report-c1: the merge queue has stopped landing", whose: "the development manager's" });
delete critical.entry.reports;
outsideReports.problems.push(critical);
outsideReports.report_groups = [
  { key: "development-manager", name: "For the development manager", count: 1, counted: true, entries: [{ identity: "blocked:addressed-report:report-c1", critical: true }] },
  { key: "outside", name: "Outside the open epics", says: "These start no pass while epic mode is on: each names no work in an open epic and is not critical. They are read when epic mode is turned off, or when what they name joins an open epic.", count: 1, counted: false, entries: [{ identity: "blocked:report::" }] }
];
outsideReports.blocked_groups = outsideReports.blocked_groups.filter((group) => {
  if (group.key === "architect") {
    group.key = "harness-fault";
    group.name = "Waiting on a fault in the harness";
    group.entries = group.entries.slice(0, 1).map((entry) => Object.assign({}, entry, { not_woken: "This waits on the architect, but nothing will start the architect's pass for it; the harness has to be fixed" }));
    group.count = group.entries.length;
  }
  return group.key === "yours" || group.entries.length > 0;
});
// The same entry is a problem of kind broken on the list of what is broken,
// carrying the sentence its Blocked entry shows.
outsideReports.blocked_groups.filter((group) => group.key === "harness-fault").forEach((group) => {
  group.entries.forEach((entry) => {
    const blocked = outsideReports.problems.filter((problem) => problem.identity === entry.identity)[0];
    if (!blocked || !entry.not_woken) {
      return;
    }
    const broken = JSON.parse(JSON.stringify(blocked));
    broken.kind = "broken";
    broken.identity = "broken:" + blocked.identity.slice("blocked:".length);
    broken.not_woken = entry.not_woken;
    outsideReports.problems.unshift(broken);
  });
});

// The entries, the rows and the epics kept where a record they come from could
// not be read: everything that waited and every problem as an earlier reading
// had it, a program manager's row and an epic's card marked with when each was
// read, and the record of the epics unread since.
const readEarlier = "2026-09-19T13:50:09Z";
const partlyRead = (what, failure) => ({ what: what, taken_at: readEarlier, failure: failure, failed_at: "2026-09-19T14:05:09Z", partly: true });
const entriesKept = (reading, health) => {
  const places = {};
  reading.blocked_groups.forEach((group) => group.entries.forEach((entry) => { places[entry.identity] = { group: group.key, group_name: group.name, listed: entry }; }));
  reading.kept_problems = reading.problems.map((problem) => Object.assign({ last_read_at: readEarlier, on_line: true }, places[problem.identity], problem));
  reading.problems = [];
  reading.needs_human = [];
  reading.blocked_groups = reading.blocked_groups.filter((group) => group.key === "yours").map((group) => Object.assign({}, group, { count: 0, entries: [] }));
  reading.operator_decisions = [];
  reading.section_health = health;
  return reading;
};
const conversationsUnread = "the documents waiting for the operator's approval could not be read: permission denied";
const entriesOutOfDate = entriesKept(Object.assign(fixture("standing-decisions"), {
  needs_human_problem: conversationsUnread, problems_problem: conversationsUnread, operator_decisions_problem: conversationsUnread,
  program_managers: [Object.assign(fixture("report-access-pgm").instance, { last_read_at: readEarlier })], program_managers_problem: "the conversations could not be read",
  role_availability: [{ role: "architect", unavailable: true, says: "the architect is unavailable since 05:00 PDT", last_read_at: readEarlier }], role_availability_problem: "the recurring passes could not be read whole",
  epics: Object.assign(fixture("epics-cards"), { open: fixture("epics-cards").open.map((epic, at) => at === 0 ? Object.assign(epic, { last_read_at: readEarlier }) : epic) }),
}), {
  needs_human: partlyRead("what waits on a decision", conversationsUnread), problems: partlyRead("the problems", conversationsUnread),
  program_managers: partlyRead("the program managers", "the conversations could not be read"),
  role_availability: partlyRead("which management roles are unavailable", "the recurring passes could not be read whole"),
  epics: { what: "the open epics", taken_at: readEarlier, failure: "the record of the epics you named could not be read (permission denied)", failed_at: "2026-09-19T14:05:09Z" },
});
// The same failure with nothing kept, because nothing had waited; and the
// record of the epics never having been read.
const nothingKept = Object.assign(fixture("standing-quiet"), {
  needs_human_problem: conversationsUnread, problems_problem: conversationsUnread,
  section_health: { needs_human: partlyRead("what waits on a decision", conversationsUnread), problems: partlyRead("the problems", conversationsUnread) },
  epics: { mode_says: "could not be read", record_problem: "the record of the epics you named could not be read (permission denied)", suggestions: 0, items_held_out: 0, passes_not_started: 0 },
});

// What the operator's interventions read in a week with some recorded, from
// the one fixture that records any, which the long sample borrows too.
const interventions = fixture("standing-unhandled-reports").owner_interventions;

// Two items the operator raised, in the words the read model gives them, from
// the one fixture that carries any, which the long sample borrows too.
const raisedItems = fixture("standing-unhandled-reports").raised_items;

// The busy page in each mode, with the mode and the open epics as the read
// model words them for `yoyo status` too; and the page read in epic mode and
// then again once epic mode is off, which names no epic any more.
const epicModeOn = Object.assign(fixture("standing-busy"), { epics: fixture("epics-on") });
const epicModeOff = Object.assign(fixture("standing-busy"), { epics: fixture("epics-off") });

// The open epics as cards: one with work running, one with everything done
// and a long history, and one waiting on the operator; the same epics where
// their members could not be counted; and epic mode with every epic ended.
const epicCards = Object.assign(fixture("standing-busy"), { epics: fixture("epics-cards") });
const epicsUncounted = Object.assign(fixture("standing-busy"), {
  epics: Object.assign(fixture("epics-on"), { items_problem: "the tracker could not be listed: bd list timed out after 2m0s" }),
});
const epicsNoneOpen = Object.assign(fixture("standing-busy"), {
  epics: { mode: "epic", mode_says: "epic mode; only work in the epics you named starts", none_open_says: "Every epic you named has ended.", suggestions: 0, items_held_out: 0, passes_not_started: 0 },
});

// Free developer slots beside ready items that each have a reason on record, as
// the read model words them: three behind a piece under way, with pieces at
// GitHub's checks and one landing; two at the limit on open pull requests; and
// one with a reason of a kind the build does not know, whose mover it does not
// name.
const notStarted = (kind, waitsOn, next, mover, reason, ids, extra) => Object.assign(fixture("standing-quiet"), {
  admitted: ids.length,
  developer_slots: [1, 2, 3].map((number) => ({ number: number, says: "developer slot " + number + " is free" })),
  not_startable: ids.map((id) => ({ work_item_id: id, title: "Title of " + id, reason: reason, kind: kind })),
  not_startable_groups: [{ kind: kind, count: ids.length, waits_on: waitsOn, next: next, mover: mover, items: ids.map((id) => ({ work_item_id: id, title: "Title of " + id })) }],
  free_slots: { free: 3, says: "3 developer slots are free; " + ids.length + " ready items wait: " + reason },
}, extra);
const behindWork = notStarted("scheduler", "are ready and sequenced behind work in flight that they would race", "each is pulled at the first pull where the run it would have raced has ended", "harness",
  "it changes the same files as work-one", ["item-a", "item-b", "item-c"],
  { running_says: "none of 3 developer slots taken", no_developer_says: "No developer is working right now; 2 pieces are at GitHub's checks and 1 is landing" });
const atPullRequestLimit = notStarted("scheduler", "are ready, and the scheduler says why they have not started: 2 pull requests are waiting (the limit is 2)", "nothing: the slot is filled at the first poll after what keeps the work out ends", "harness",
  "2 pull requests are waiting (the limit is 2)", ["item-a", "item-b"], {});
const unknownReason = notStarted("scheduler", "are ready, and the scheduler says why they have not started: the moon is in the wrong phase", "nothing this build can name: the scheduler looks again at its next pull", "",
  "the moon is in the wrong phase", ["item-a", "item-b"], {});
// The busy standing one poll later: the first run has gone on to its checks,
// for longer and at a greater cost, and its record holds a newer result.
const movedOn = fixture("standing-busy");
movedOn.observed_at = "2026-09-19T14:15:09Z";
Object.assign(movedOn.running[0], { phase: "checking", elapsed: 1329000000000, cost_text: "$5.80", cost_usd: 5.8, evidence: "the checks passed", evidence_at: "2026-09-19T14:14:00Z", process_stop: "the harness stopped make test, started by the developer's session, at 2026-09-19 07:09 PDT: it held 1,412 processes and one run may hold 1,333; the developer has not been told yet" });

// An item whose run waits, as the standing of the running figure has it.
const waitingRun = fixture("standing-running-figure").paused_runs.concat(fixture("standing-running-figure").running).filter((run) => run.work_item_id === "yoyodyne-ifd.420.1")[0];
const waitingItem = Object.assign(fixture("item-yoyodyne-ifd.141.3"), { id: "yoyodyne-ifd.420.1", title: waitingRun.title, named: "" });
waitingItem.run = Object.assign(waitingItem.run, { run_id: waitingRun.run_id });

// The preserved item's card, for an item that landed.
const landedCard = { "/api/items/yoyodyne-ifd.439": ok(Object.assign(fixture("item-yoyodyne-ifd.153"), { id: "yoyodyne-ifd.439" })) };
// Its run is over, and had a command stopped for holding too many processes.
landedCard["/api/items/yoyodyne-ifd.439"].body.run.process_stop = "the harness stopped the check make race at 2026-09-19 06:12 PDT: it held 1,500 processes and one run may hold 1,333";

// The busy standing where the read model marks what waits in a conversation as
// on its item's row.
const onItemRows = fixture("standing-busy");
onItemRows.blocked_groups.forEach((group) => {
  group.entries.filter((entry) => entry.identity.includes("conversation-carried-item")).forEach((entry) => { entry.on_item_row = true; });
});

const pages = [
  { name: "on-item-rows", token: "t", standing: ok(onItemRows), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "ready-behind-work", token: "t", standing: ok(behindWork), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "ready-at-pull-request-limit", token: "t", standing: ok(atPullRequestLimit), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "ready-unknown-reason", token: "t", standing: ok(unknownReason), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "mode-epic", token: "t", standing: ok(epicModeOn), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "mode-goal", token: "t", standing: ok(epicModeOff), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "mode-changed", token: "t", standing: ok(epicModeOn), then: { "/api/standing": ok(epicModeOff) }, throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "epic-cards", token: "t", standing: ok(epicCards), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "epics-uncounted", token: "t", standing: ok(epicsUncounted), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "epics-none-open", token: "t", standing: ok(epicsNoneOpen), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "mode-turned-on", token: "t", standing: ok(epicModeOff), then: { "/api/standing": ok(epicModeOn) }, throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "outside-epics-reports", token: "t", standing: ok(outsideReports), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "outside-epics", token: "t", standing: ok(outsideEpics), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "pass-failures", token: "t", standing: ok(failingPasses), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "pass-failures-unreadable", token: "t", standing: ok(fixture("standing-pass-failures-unreadable")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "queues", token: "t", standing: ok(fixture("standing-queues")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "queues-stopped", token: "t", standing: ok(fixture("standing-queues-stopped")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "queues-unreadable", token: "t", standing: ok(fixture("standing-queues-unreadable")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "mcp-calls", token: "t", standing: ok(fixture("standing-mcp-calls")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  // Sections whose latest reading failed, shown as last read with when and why:
  // one with figures, and two with nothing in them, which keep their place.
  { name: "sections-out-of-date", token: "t", standing: ok(Object.assign(fixture("standing-mcp-calls"), { section_health: {
    mcp_calls: { what: "the MCP calls", taken_at: "2026-09-19T13:50:09Z", failure: "the record of MCP calls could not be read: permission denied", failed_at: "2026-09-19T14:05:09Z" },
    working: { what: "the conversations with a turn in flight", taken_at: "2026-09-19T13:51:09Z", failure: "the conversations could not be read: permission denied", failed_at: "2026-09-19T14:05:09Z" },
    records_not_shared: { what: "the records not yet shared with the team", taken_at: "2026-09-19T13:52:09Z", failure: "the records not yet shared with the team could not be read: permission denied", failed_at: "2026-09-19T14:05:09Z" },
    running: { what: "the runs in flight", taken_at: "2026-09-19T14:05:09Z" }
  } })), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  // The reports kept from an earlier reading: their entries are in kept_reports
  // and not among the problems this reading found.
  { name: "reports-out-of-date", token: "t", standing: ok(Object.assign(fixture("standing-quiet"), {
    report_groups: outsideReports.report_groups.slice(0, 1), kept_reports: [critical],
    section_health: { reports: { what: "the reports", taken_at: "2026-09-19T13:50:09Z", failure: "the collected reports could not be read: permission denied", failed_at: "2026-09-19T14:05:09Z" } }
  })), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "entries-out-of-date", token: "t", standing: ok(entriesOutOfDate), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")), open: [{ grouping: "attention" }] },
  { name: "entries-out-of-date-none", token: "t", standing: ok(nothingKept), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "mcp-calls-unreadable", token: "t", standing: ok(fixture("standing-mcp-calls-unreadable")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "intake-queries", token: "t", standing: ok(fixture("standing-intake-queries")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "intake-queries-unreadable", token: "t", standing: ok(fixture("standing-intake-queries-unreadable")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "run-steps", token: "t", standing: ok(fixture("standing-run-steps")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "signin", token: "", standing: pending, throughput: pending, spend: pending },
  { name: "loading", token: "t", standing: pending, throughput: pending, spend: pending },
  // A program manager blocked on the operator alone, one blocked on the operator
  // and the architect, and one blocked on the architect alone.
  { name: "managers-blocked", token: "t", standing: ok(Object.assign(fixture("standing-quiet"), { program_managers: ["access-pgm", "release-pgm", "writing-pgm"].map((agent) => fixture("report-" + agent).instance) })), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "quiet", token: "t", standing: ok(fixture("standing-quiet")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  // The quiet page read once and then not again, in epic mode with no epic
  // open: every section with nothing in it keeps its place, because its
  // reading is out of date, and says when it was read.
  { name: "quiet-old", token: "t", standing: ok(Object.assign(fixture("standing-quiet"), { epics: epicsNoneOpen.epics })), summary: ok(fixture("summary-quiet")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")), then: { "/api/standing": unreachable, "/api/throughput": unreachable, "/api/spend": unreachable } },
  { name: "busy", token: "t", standing: ok(fixture("standing-busy")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  // Developer slots: a run in a slot that prefers a label, and two slots
  // standing idle, one with preferred labels and one with none; then every
  // slot idle, which still lists each slot with what it prefers.
  { name: "slots", token: "t", standing: ok(fixture("standing-slots")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  // Every developer slot held, one run in its checks, a document publication
  // with no phase recorded, and two runs waiting on GitHub's checks, one of
  // whose commits GitHub has already decided.
  { name: "running-figure", token: "t", standing: ok(fixture("standing-running-figure")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  // One run in its checks and five waiting for GitHub's checks, with every
  // other kind of wait beside them: the line above the work items counts them,
  // and each item's card says what its run waits on.
  { name: "waiting", token: "t", standing: ok(fixture("standing-waiting")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "slots-idle", token: "t", standing: ok(fixture("standing-slots-idle")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  // Epic mode with nothing in the named epics ready: the free slots are said
  // as free for that reason, with what each epic waits on, and no problem.
  { name: "slots-epics", token: "t", standing: ok(fixture("standing-slots-epics")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "unhandled-reports", token: "t", standing: ok(fixture("standing-unhandled-reports")), throughput: ok(fixture("throughput-quiet")), spend: ok(fixture("spend-quiet")) },
  { name: "held", token: "t", standing: ok(fixture("standing-held")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "roles", token: "t", standing: ok(fixture("standing-roles")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "degraded", token: "t", standing: ok(fixture("standing-degraded")), throughput: ok(fixture("throughput-degraded")), spend: ok(fixture("spend-busy")) },
  { name: "unreadable", token: "t", standing: ok(fixture("standing-unreadable")), summary: ok(fixture("summary-unreadable")), throughput: ok(fixture("throughput-unreadable")), spend: ok(fixture("spend-unreadable")) },
  // The summary over the last 7 days, chosen on the page, and with what is
  // behind its grouped line opened; and the summary refused while the rest
  // of the page was read.
  { name: "summary-week", token: "t", standing: ok(fixture("standing-busy")), summaryWeek: ok(fixture("summary-week")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")), open: [{ act: "summary-week" }] },
  { name: "summary-detail", token: "t", standing: ok(fixture("standing-busy")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")), open: [{ detail: "entry-3-0" }] },
  // The summary opening with a condition that refuses every new run start: a
  // primary checkout with uncommitted changes in it.
  { name: "summary-stopped", token: "t", standing: ok(fixture("standing-busy")), summary: ok(fixture("summary-stopped")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "summary-refused", token: "t", standing: ok(fixture("standing-busy")), summary: refused(503, "the dashboard's first reading since it started has been under way for 6s and is not finished yet; the page asks again"), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "throughput-pending", token: "t", standing: ok(fixture("standing-busy")), throughput: pending, spend: ok(fixture("spend-busy")) },
  { name: "throughput-refused", token: "t", standing: ok(fixture("standing-busy")), throughput: refused(503, "the state root could not be resolved"), spend: ok(fixture("spend-busy")) },
  // The spend box while the month is still being priced, which is the one
  // reading slow enough to be seen loading over a page that is otherwise drawn.
  { name: "spend-pending", token: "t", standing: ok(fixture("standing-busy")), throughput: ok(fixture("throughput-busy")), spend: pending },
  { name: "refused", token: "t", standing: refused(503, "the state root could not be resolved: open /Users/somebody/Library/Application Support/Yoyodyne/state: permission denied"), throughput: pending, spend: pending },
  { name: "unreachable", token: "t", standing: unreachable, throughput: unreachable, spend: unreachable },
  { name: "wrong-token", token: "t", standing: refused(401, "this dashboard requires the token it printed when it started, as a bearer token"), throughput: pending, spend: pending },
  // The second poll fails after a first that succeeded: the page keeps what it
  // had and says it is stale.
  { name: "stale", token: "t", standing: ok(fixture("standing-busy")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")), then: { "/api/standing": unreachable } },
  { name: "throughput-stale", token: "t", standing: ok(fixture("standing-busy")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")), then: { "/api/throughput": refused(503, "the state root could not be resolved") } },
  // The dashboard's answers carry the age of the snapshot they were served
  // from: a standing older than two rounds of its builder's schedule keeps
  // the small stale marker, and one whose latest build failed names the
  // failure beside its age.
  { name: "snapshot", token: "t", standing: ok(aged(fixture("standing-busy"), {})), throughput: ok(aged(fixture("throughput-busy"), { age_seconds: 20, interval_seconds: 60 })), spend: ok(fixture("spend-busy")) },
  { name: "snapshot-old", token: "t", standing: ok(aged(fixture("standing-busy"), { age_seconds: 45, stale: true })), throughput: ok(aged(fixture("throughput-busy"), { age_seconds: 20, interval_seconds: 60 })), spend: ok(fixture("spend-busy")) },
  // A standing that takes the dashboard longer to read than its interval is
  // as new as one read of it can be: it is said with its age and how long the
  // read took, and not marked stale.
  { name: "snapshot-slow", token: "t", standing: ok(aged(fixture("standing-busy"), { age_seconds: 92, build_seconds: 58 })), throughput: ok(aged(fixture("throughput-busy"), { age_seconds: 20, interval_seconds: 60 })), spend: ok(fixture("spend-busy")) },
  // The standing says when the tracker listed the open and ready work it
  // shows, and where the latest listing failed, that what is shown is the
  // last good one and when it was taken.
  { name: "listing", token: "t", standing: ok(Object.assign(aged(fixture("standing-busy"), {}), { tracker_listing: { taken_at: "2026-09-18T14:04:20Z" } })), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "listing-failed", token: "t", standing: ok(Object.assign(aged(fixture("standing-busy"), {}), { tracker_listing: { taken_at: "2026-09-18T14:02:00Z", failure: "the listing of every item: bd list timed out after 30s", failed_at: "2026-09-18T14:04:50Z" } })), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  // The standing says how the tracker's store is reached.
  { name: "tracker-reach", token: "t", standing: ok(Object.assign(aged(fixture("standing-busy"), {}), { tracker_reach: { through_server: true, said: "the tracker is reached through its server, process 4242 on port 41877, since 2026-09-18 07:00 PDT" } })), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "snapshot-failed", token: "t", standing: ok(aged(fixture("standing-busy"), { age_seconds: 34, failure: "bd list timed out after 30s" })), throughput: ok(aged(fixture("throughput-busy"), { age_seconds: 95, interval_seconds: 60, failure: "the state root could not be resolved" })), spend: ok(fixture("spend-busy")) },
  // A standing with things waiting on the operator's own approve or decline,
  // which puts the button that opens them in turn in Waiting on you; and one
  // whose record of them could not be read, which says so there.
  { name: "decisions", token: "t", standing: ok(fixture("standing-decisions")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")), summary: ok(fixture("summary-decisions")) },
  { name: "decisions-unreadable", token: "t", standing: ok(fixture("standing-decisions-unreadable")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "spend-stale", token: "t", standing: ok(fixture("standing-busy")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")), then: { "/api/spend": refused(503, "the state root could not be resolved") } },
  // The busy page served with services.dashboard.hide_summary set: the summary
  // is not on it at all, and the page never asks for it.
  { name: "summary-hidden", token: "t", hideSummary: true, standing: ok(fixture("standing-busy")), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  // The operator's interventions, shown only where any is recorded or the
  // log could not be read: the day and four weeks as the model words them,
  // and a log that could not be read.
  { name: "interventions", token: "t", standing: ok(Object.assign(fixture("standing-busy"), { owner_interventions: interventions })), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  // The items the operator raised on purpose, shown only where an item
  // carries the label or the work items could not be read: one line each as
  // the model words it, and a tracker that could not be read.
  { name: "raised", token: "t", standing: ok(Object.assign(fixture("standing-busy"), { raised_items: raisedItems })), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "raised-unreadable", token: "t", standing: ok(Object.assign(fixture("standing-busy"), { raised_items: { items: [], problem: "the items the operator raised could not be read: list open work items: bd timed out" } })), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
  { name: "interventions-unreadable", token: "t", standing: ok(Object.assign(fixture("standing-busy"), { owner_interventions: { day: {}, weeks: [], entries: [], recorded: false, floor: "", problem: "the intervention log could not be read: open interventions.jsonl: permission denied" } })), throughput: ok(fixture("throughput-busy")), spend: ok(fixture("spend-busy")) },
];

const scenarios = pages.concat([
  // The header's Use a different token, on a page holding one without any
  // refusal: pressed, the page asks for another token; and the token entered
  // there is the one the page reads with from then on.
  Object.assign({}, pages.find((scenario) => scenario.name === "busy"), { name: "switch-token", open: [{ press: "switch-token" }] }),
  over("switch-token-signin", "busy", { open: [{ press: "switch-token" }, { signin: "u" }] }),
  over("attention-run-steps", "run-steps", { open: [{ grouping: "attention" }] }),
  over("attention-run-queued", "run-steps", { open: [{ grouping: "attention" }, { entry: "owed-step:run-queued" }] }),
  over("attention-run-cleanup", "run-steps", { open: [{ grouping: "attention" }, { entry: "owed-step:run-cleanup" }] }),
  over("attention-run-dropped-cleanup", "run-steps", { open: [{ grouping: "attention" }, { entry: "owed-step:run-dropped" }] }),
  over("attention-run-dropped", "run-steps", { open: [{ grouping: "attention" }, { entry: "publication:run-dropped" }] }),
  // The pop-ups, each over a page rendered above. A pop-up scenario is that
  // page's scenario with what a reader clicks after it is drawn, and its
  // render is the pop-ups alone. The card, opened from the item's row: an item in
  // flight, read whole; one still being read; one the tracker holds nothing
  // under; one that could not be read.
  over("card", "busy", { items: items("yoyodyne-ifd.141.3"), open: [{ item: "yoyodyne-ifd.141.3" }] }),
  // An open card on a run going has its cost, stage and time drawn again from
  // the next standing; and one opened on a run that waits says what on.
  over("card-moves-on", "busy", { items: items("yoyodyne-ifd.141.3"), open: [{ item: "yoyodyne-ifd.141.3" }, { poll: { "/api/standing": ok(movedOn) } }] }),
  over("card-waits", "running-figure", { items: { "/api/items/yoyodyne-ifd.420.1": ok(waitingItem) }, open: [{ item: "yoyodyne-ifd.420.1" }] }),
  // What waits on a decision about an item is whole on the item's card, and
  // not in the section Waiting on a decision.
  over("card-blocked", "on-item-rows", { items: items("yoyodyne-ifd.188"), open: [{ item: "yoyodyne-ifd.188" }] }),
  over("card-loading", "busy", { items: { "/api/items/yoyodyne-ifd.201": pending }, open: [{ item: "yoyodyne-ifd.201" }] }),
  over("card-missing", "busy", { items: { "/api/items/yoyodyne-ifd.212": refused(404, "no work item is recorded under that id") }, open: [{ item: "yoyodyne-ifd.212" }] }),
  over("card-refused", "busy", { items: { "/api/items/yoyodyne-ifd.230": refused(503, "the work item could not be read: bd show failed with status failed and exit code 1: failed to open database: embeddeddolt: openat LOCK: operation not permitted") }, open: [{ item: "yoyodyne-ifd.230" }] }),
  // The grouping pop-up: the week's landed runs; the card opened from one of
  // its entries, over it — a stopped run with its change preserved — and then
  // both closed with Escape, twice.
  over("grouping-landed", "degraded", { open: [{ grouping: "landed:week" }] }),
  // The month behind the spend box: one line per local day, the days no
  // priced record reaches saying so, and the two lines that follow them — the spend
  // whose moment could not be read, and the records that could not be priced.
  over("spend-days", "busy", { open: [{ grouping: "spend:days" }] }),
  // And the same listing in two other states: a month nothing was spent in
  // and a spend that could not be read — each brought to an open listing by a
  // poll, since a box in either state offers no label to open. A spend still
  // being priced offers no label either, and the listing still being read is
  // what the spend accomplished, below.
  over("spend-days-empty", "busy", { open: [{ grouping: "spend:days" }, { poll: { "/api/spend": ok(fixture("spend-quiet")) } }] }),
  over("spend-days-error", "busy", { open: [{ grouping: "spend:days" }, { poll: { "/api/spend": ok(fixture("spend-unreadable")) } }] }),
  // What the spend accomplished, asked for when its listing is opened: read,
  // still being read, and refused.
  over("accomplished", "busy", { asks: { "/api/accomplishment": ok(fixture("accomplishment-busy")) }, open: [{ grouping: "accomplished" }] }),
  // Opened after a later build of it failed: the figures are the earlier
  // reading's, said beside when they were read and what the failure was.
  over("accomplished-out-of-date", "busy", { asks: { "/api/accomplishment": ok(aged(fixture("accomplishment-busy"), { taken_at: "2026-09-19T13:35:09Z", age_seconds: 1800, interval_seconds: 900, failure: "the spend log could not be read: permission denied", failed_at: "2026-09-19T14:05:09Z" })) }, open: [{ grouping: "accomplished" }] }),
  over("accomplished-loading", "busy", { asks: { "/api/accomplishment": pending }, open: [{ grouping: "accomplished" }] }),
  over("accomplished-error", "busy", { asks: { "/api/accomplishment": refused(503, "the state root could not be resolved") }, open: [{ grouping: "accomplished" }] }),
  over("grouping-card", "busy", { items: landedCard, open: [{ grouping: "landed:week" }, { item: "yoyodyne-ifd.439" }] }),
  over("closed", "busy", { items: landedCard, open: [{ grouping: "landed:week" }, { item: "yoyodyne-ifd.439" }], escape: 2 }),
  // A poll redraws the page under an open grouping, so the button that opened
  // it is gone by the time Escape closes it, and focus goes to the button now
  // carrying its key.
  over("closed-after-poll", "busy", { open: [{ grouping: "attention" }, { poll: true }], escape: 1 }),
  // Everything waiting on anybody, opened from Waiting on a decision: every entry of the
  // attention line by what it is, its kind, and whose move it is; the same
  // list once a poll finds everything settled; and the list over a standing
  // that a poll since it was opened could not read.
  over("attention", "busy", { open: [{ grouping: "attention" }] }),
  over("attention-empty", "busy", { open: [{ grouping: "attention" }, { poll: { "/api/standing": ok(fixture("standing-settled")) } }] }),
  over("attention-error", "busy", { open: [{ grouping: "attention" }, { poll: { "/api/standing": ok(fixture("standing-degraded")) } }] }),
  // An entry's card over the list: a proposed change with the change and its
  // reason in full; a run that owes a step; an item a conversation carries,
  // and the item's own card opened from it; a card whose entry was settled by
  // the time the page next asked; and one whose line could not be read then.
  over("attention-amendment", "busy", { open: [{ grouping: "attention" }, { entry: "amendment:amendment-3f9a1c2e8b7d4f6a9c1e2b3d4f5a6b7c" }] }),
  over("attention-amendment-conversation", "busy", { standing: ok(conversing), open: [{ grouping: "attention" }, { entry: "amendment:amendment-3f9a1c2e8b7d4f6a9c1e2b3d4f5a6b7c" }] }),
  over("attention-owed-step", "busy", { open: [{ grouping: "attention" }, { entry: "owed-step:run-2b6f0d3e8a1c4f7b9e5d2a8c6f1b3e70" }] }),
  over("attention-carried-item", "busy", { open: [{ grouping: "attention" }, { entry: "conversation-carried-item:yoyodyne-ifd.188" }] }),
  over("attention-human-gate", "busy", { open: [{ grouping: "attention" }, { entry: "human-gate:signing-key" }] }),
  // A role's decision that needs the operator's hand: its own head in the
  // list, and on its card what the harness has no way yet of doing, what to
  // type, and the item that ends the need.
  over("attention-hand", "busy", { open: [{ grouping: "attention" }, { entry: "document-approval:chat-a06587022b9caf04cbbb20d8f6fe8c13/document-412.1" }] }),
  over("attention-placement", "busy", { standing: ok(placing), open: [{ grouping: "attention" }, { entry: "document-approval:chat-a06587022b9caf04cbbb20d8f6fe8c13/document-412.1" }] }),
  over("attention-carried-item-card", "busy", { items: items("yoyodyne-ifd.188"), open: [{ grouping: "attention" }, { entry: "conversation-carried-item:yoyodyne-ifd.188" }, { item: "yoyodyne-ifd.188" }] }),
  over("attention-settled", "busy", { open: [{ grouping: "attention" }, { entry: "owed-step:run-2b6f0d3e8a1c4f7b9e5d2a8c6f1b3e70" }, { poll: { "/api/standing": ok(fixture("standing-settled")) } }] }),
  over("attention-unreadable", "busy", { open: [{ grouping: "attention" }, { entry: "owed-step:run-2b6f0d3e8a1c4f7b9e5d2a8c6f1b3e70" }, { poll: { "/api/standing": ok(fixture("standing-degraded")) } }] }),
  // Escape twice from the item card opened off an entry card: the card
  // closes, then the list, and focus is back on the button that opened
  // the list.
  over("attention-closed", "busy", { items: items("yoyodyne-ifd.188"), open: [{ grouping: "attention" }, { entry: "conversation-carried-item:yoyodyne-ifd.188" }, { item: "yoyodyne-ifd.188" }], escape: 2 }),
  // A program manager's current lane report, opened from its row: a stale
  // instance that is blocked as well, with an open restart request; a blocked
  // one whose report names a blocker the record does not bear out; a working
  // one that has written no report yet; one still being read; one the read
  // model no longer knows; one whose state could not be read; and one closed
  // with Escape, focus going back to the row's opener.
  over("report", "busy", { reports: reports("factory-pgm"), open: [{ report: "factory-pgm" }] }),
  over("report-blocked", "busy", { reports: reports("writing-pgm"), open: [{ report: "writing-pgm" }] }),
  over("report-blocked-on-you", "managers-blocked", { reports: reports("access-pgm"), open: [{ report: "access-pgm" }] }),
  over("report-unwritten", "busy", { reports: reports("docs-pgm"), open: [{ report: "docs-pgm" }] }),
  over("report-loading", "busy", { reports: { "/api/program-managers/factory-pgm": pending }, open: [{ report: "factory-pgm" }] }),
  over("report-missing", "busy", { reports: { "/api/program-managers/docs-pgm": refused(404, "no program manager instance is recorded under that name") }, open: [{ report: "docs-pgm" }] }),
  over("report-refused", "busy", { reports: { "/api/program-managers/writing-pgm": refused(503, "the state root could not be resolved: open /Users/somebody/Library/Application Support/Yoyodyne/state: permission denied") }, open: [{ report: "writing-pgm" }] }),
  over("report-closed", "busy", { reports: reports("factory-pgm"), open: [{ report: "factory-pgm" }], escape: 1 }),
  // Deciding, opened from the button in Waiting on you: the first thing
  // waiting, to a session bound to a person; the next one; each act and what
  // came back from it — an approval, a decline with its reason, and a question
  // asked first — and an act from a session bound to nobody, refused with the
  // reason. Then the pop-up while it is still asking who the session is; with
  // everything decided by the next poll; over a record of the decisions that
  // could not be read; and closed with Escape.
  over("decide", "decisions", { acts: { "/api/session": ok(boundSession) }, open: [{ decide: "list" }] }),
  over("decide-from-blocked", "decisions", { acts: { "/api/session": ok(boundSession) }, open: [{ blocked: "amendment::amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d", at: "decline" }] }),
  over("decide-next", "decisions", { acts: { "/api/session": ok(boundSession) }, open: [{ decide: "list" }, { act: "next" }] }),
  over("decide-approve", "decisions", { acts: { "/api/session": ok(boundSession), "/api/acts/decide": ok({ done: "approved the proposed change amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d to v1-goals, under the Lead Product Manager's authority; nothing was written to v1-goals, and the Lead Product Manager makes the change", decided: true, person: "mason-bryant", decision: "amendment::amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d" }) }, open: [{ decide: "list" }, { act: "approve" }] }),
  over("decide-decline", "decisions", { acts: { "/api/session": ok(boundSession), "/api/acts/decide": ok({ done: "declined the proposed change amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d to v1-goals, under the Lead Product Manager's authority, because: the goal already says this", decided: true, person: "mason-bryant", decision: "amendment::amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d" }) }, open: [{ decide: "list" }, { act: "decline" }, { type: { "decide-reason": "the goal already says this" } }, { act: "decline-confirm" }] }),
  over("decide-ask", "decisions", { acts: { "/api/session": ok(boundSession), "/api/acts/ask": ok({ done: "asked the developer about proposed document change amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d in its conversation; its answer is recorded there and read with `yoyo agent chat developer`, and nothing was decided", decided: false, person: "mason-bryant", decision: "amendment::amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d" }) }, open: [{ decide: "list" }, { act: "ask" }, { type: { "decide-question": "Which goal would it change?" } }, { act: "ask-send" }] }),
  over("decide-unbound", "decisions", { acts: { "/api/session": ok(unboundSession), "/api/acts/decide": unboundApproval }, open: [{ decide: "list" }, { act: "approve" }] }),
  // The refusal's Use a different token: the shared token is refused, the
  // control beside the refusal clears it and asks for another, and the
  // person's own token, entered there, is the one the approval is sent with.
  over("decide-switch", "decisions", { acts: { "/api/session": (held) => ok(held === "Bearer u" ? boundSession : unboundSession), "/api/acts/decide": (held) => (held === "Bearer u" ? ok({ done: "approved the proposed change amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d to v1-goals, under the Lead Product Manager's authority; nothing was written to v1-goals, and the Lead Product Manager makes the change", decided: true, person: "mason-bryant", decision: "amendment::amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d" }) : unboundApproval) }, open: [{ decide: "list" }, { act: "approve" }, { press: "decide-switch-token" }, { signin: "u" }, { decide: "list" }, { act: "approve" }] }),
  over("decide-loading", "decisions", { acts: { "/api/session": pending }, open: [{ decide: "list" }] }),
  // The last decision taken leaves the window saying that nothing else waits,
  // with what was done beside it.
  over("decide-empty", "decisions", { acts: { "/api/session": ok(boundSession), "/api/acts/decide": ok({ done: "approved the proposed change amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d to v1-goals", decided: true, person: "mason-bryant", decision: "amendment::amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d" }) },
    open: [{ decide: "list" }, { poll: { "/api/standing": ok(waitingOnly("amendment")) } }, { act: "approve" }] }),
  // A decision made elsewhere while the window is open on it stays, its acts off.
  over("decide-elsewhere", "decisions", { acts: { "/api/session": ok(boundSession) }, open: [{ decide: "list" }, { act: "decline" }, { type: { "decide-reason": "not yet" } }, { poll: { "/api/standing": ok(waitingOnly("document")) } }] }),
  // A question answered, by an offered answer's number typed alone, and one
  // shown to a session that may not answer it.
  over("decide-answer", "decisions", { acts: { "/api/session": ok(boundSession), "/api/acts/decide": ok({ done: "answered the Lead Product Manager's question about A billing page for hosted customers (c4807.1): Leave it out of scope\nThe Lead Product Manager is told your answer at its next turn. An answer starts no turn by itself, so nothing changes until then.", decided: true, person: "mason-bryant", decision: "concern:product-manager:c4807.1" }) },
    open: [{ decide: "list" }, { act: "next" }, { type: { "decide-answer": "2" } }, { act: "answer-send" }] }),
  over("decide-answer-unbound", "decisions", { acts: { "/api/session": ok(unboundSession) }, open: [{ decide: "list" }, { act: "next" }] }),
  over("decide-error", "decisions-unreadable", { acts: { "/api/session": ok(boundSession) }, open: [{ decide: "list" }] }),
  over("decide-closed", "decisions", { acts: { "/api/session": ok(boundSession) }, open: [{ decide: "list" }], escape: 1 }),
  // A document waiting for the operator's approval in the Lead Product
  // Manager's conversation: its entry's card on the list of what is waiting,
  // and the document put to him on the page — shown, approved, declined with
  // no reason, and asked about first.
  over("attention-document", "decisions", { open: [{ grouping: "attention" }, { entry: "document-approval:chat-91253e0e070c17b0663651cc48602122/document-2328.1" }] }),
  over("decide-document", "decisions", { acts: { "/api/session": ok(boundSession) }, open: [{ decide: "list" }, { act: "previous" }] }),
  over("decide-document-approve", "decisions", { acts: { "/api/session": ok(boundSession), "/api/acts/decide": ok({ done: "You approved document-2328.1: it is not written to your checkout and nothing is yours to commit: run doc-2328-1 takes it through its own checks and an independent review to the target branch. Its reviewed run has been started; `yoyo status` shows it until it merges, and the Lead Product Manager's conversation says how it went.", decided: true, person: "mason-bryant", decision: "document:product-manager:document-2328.1" }) }, open: [{ decide: "list" }, { act: "previous" }, { act: "approve" }] }),
  over("decide-document-decline", "decisions", { acts: { "/api/session": ok(boundSession), "/api/acts/decide": ok({ done: "You declined document-2328.1, and nothing was written", decided: true, person: "mason-bryant", decision: "document:product-manager:document-2328.1" }) }, open: [{ decide: "list" }, { act: "previous" }, { act: "decline" }, { act: "decline-confirm" }] }),
  // The same number from a new conversation, with other text, comes in on
  // the next poll while the first document is on screen: the view is redrawn
  // with the new text, and the approval sent after carries the new
  // conversation and digest, never the old document's.
  over("decide-document-replaced", "decisions", { acts: { "/api/session": ok(boundSession), "/api/acts/decide": ok({ done: "You approved document-2328.1", decided: true, person: "mason-bryant", decision: "document:product-manager:document-2328.1" }) }, open: [{ decide: "list" }, { act: "previous" }, { poll: { "/api/standing": ok(replacedDocument()) } }, { act: "approve" }] }),
  over("decide-document-ask", "decisions", { acts: { "/api/session": ok(boundSession), "/api/acts/ask": ok({ done: "asked the Lead Product Manager about document to approve document-2328.1 in its conversation; its answer is recorded there and read with `yoyo chat`, and nothing was decided", decided: false, person: "mason-bryant", decision: "document:product-manager:document-2328.1" }) }, open: [{ decide: "list" }, { act: "previous" }, { act: "ask" }, { type: { "decide-question": "Does this change what v1 refuses?" } }, { act: "ask-send" }] })
]);

function settle() {
  return new Promise((resolve) => setImmediate(() => setImmediate(resolve)));
}

// run opens the page on one scenario. A storage given is the browser's local
// storage for this dashboard's origin, kept between runs the way one browser
// keeps it between its tabs and windows; without one, the page opens in a
// browser that has never held anything for this origin.
async function run(scenario, shared) {
  // The shell is a Go template: the product's name, and the owner summary
  // kept or left out as services.dashboard.hide_summary says, which a scenario
  // names as hideSummary, and the build the one dashboard's bar names, which
  // this driver leaves empty, as a dashboard started by hand does. Anything
  // else in braces is a template this driver does not fill, and is said so
  // rather than drawn as text.
  const shell = fs.readFileSync(path.join(assets, "shell.html"), "utf8")
    .replace(/\{\{\.Product\}\}/g, "yoyodyne")
    .replace(/\{\{\.Build\}\}/g, "")
    .replace(/\{\{if not \.HideSummary\}\}([\s\S]*?)\{\{end\}\}/g, (whole, kept) => (scenario.hideSummary ? "" : kept));
  if (shell.includes("{{")) {
    throw new Error(`${scenario.name}: the shell carries a template this driver does not fill`);
  }
  const document = parse(shell);
  // The shell loads page-words.js, the page's words for moments, durations,
  // and stored values, before the page's script, and so does this.
  const address = fs.readFileSync(path.join(assets, "page-address.js"), "utf8");
  const words = fs.readFileSync(path.join(assets, "page-words.js"), "utf8");
  const script = fs.readFileSync(path.join(assets, "dashboard.js"), "utf8");

  const storage = shared || new Map();
  if (scenario.token) {
    storage.set("yoyo-dashboard-token", scenario.token);
  }
  // The page asks again on timeouts it sets after each answer; a poll is every
  // pending one firing at once, which is the page asking again in between.
  const timeouts = new Map();
  let lastTimeout = 0;
  const poll = () => {
    const due = Array.from(timeouts.values());
    timeouts.clear();
    due.forEach((callback) => callback());
  };
  let answers = Object.assign({ "/api/standing": scenario.standing, "/api/summary?since=today": summaryFor(scenario), "/api/summary?since=week": scenario.summaryWeek || summaryFor(scenario), "/api/throughput": scenario.throughput, "/api/spend": scenario.spend }, scenario.items || {}, scenario.reports || {}, scenario.acts || {}, scenario.asks || {});
  const requests = [];

  // A scenario may open the page under an address other than the root, as
  // the one dashboard serves a factory's pages under /factories/<name>/. The
  // fixtures answer each reading by its address from the root, so a request
  // is answered only where it was made under that address.
  const under = scenario.under || "/";
  const fetch = (url, options) => {
    requests.push({ url, authorization: options && options.headers && options.headers.Authorization, method: (options && options.method) || "GET", contentType: options && options.headers && options.headers["Content-Type"], body: options && options.body });
    const asked = url.startsWith(under) ? "/" + url.slice(under.length) : undefined;
    // An answer may depend on the token the request carries, as the session
    // and the acts do: it is then a function of the Authorization header.
    const answer = typeof answers[asked] === "function" ? answers[asked](options && options.headers && options.headers.Authorization) : answers[asked];
    if (!answer) {
      return Promise.reject(new Error("no fixture answers " + url));
    }
    if (answer.pending) {
      return new Promise(() => {});
    }
    if (answer.unreachable) {
      return Promise.reject(new TypeError("Failed to fetch"));
    }
    return Promise.resolve({
      status: answer.status,
      ok: answer.ok,
      statusText: answer.statusText || "OK",
      json: () => Promise.resolve(JSON.parse(JSON.stringify(answer.body)))
    });
  };

  const window = {
    localStorage: {
      getItem: (key) => (storage.has(key) ? storage.get(key) : null),
      setItem: (key, value) => storage.set(key, String(value)),
      removeItem: (key) => storage.delete(key)
    },
    setTimeout: (callback) => { lastTimeout += 1; timeouts.set(lastTimeout, callback); return lastTimeout; },
    clearTimeout: (id) => { timeouts.delete(id); },
    location: { pathname: under }
  };
  // The view of every work item draws with what this small document does not
  // have, and is held by the browser tests. Here it draws one row, on the item a
  // scenario opens that nothing else on the page names, with the opener the page
  // lends it.
  let lent = null;
  const workItemsView = {
    start: (token, given) => {
      lent = given;
      document.getElementById("work-items").setAttribute("data-state", "ready");
    },
    stop: () => {},
    movedSince: () => false
  };
  const rowOf = (id) => {
    const row = document.createElement("tr");
    row.appendChild(lent.itemOpener(id, id));
    document.getElementById("work-items-rows").appendChild(row);
    return row.childNodes[0];
  };
  const context = vm.createContext({ document, window, fetch, console, workItemsView });
  new vm.Script(address, { filename: "page-address.js" }).runInContext(context);
  new vm.Script(words, { filename: "page-words.js" }).runInContext(context);
  new vm.Script(script, { filename: "dashboard.js" }).runInContext(context);
  await settle();

  if (scenario.then) {
    answers = Object.assign({}, answers, scenario.then);
    poll();
    await settle();
  }

  // What a reader clicks: the one element carrying the key, found the way a
  // reader finds it — by what it opens, not where it is. An opener that is
  // not on the page is a failure of the page, and is said so.
  const openerFor = (attribute, value) => {
    const found = document.find((element) => element.tagName === "button" && element.getAttribute(attribute) === value);
    if (found.length === 0 && attribute === "data-item") {
      return rowOf(value);
    }
    if (found.length === 0) {
      throw new Error(`${scenario.name}: nothing on the page opens ${attribute}=${value}`);
    }
    return found[0];
  };
  const opened = [];
  const clicked = [];
  const page = document.getElementById("page");
  // switchedAt is how many requests had gone when a control was pressed last,
  // so what went after it can be told from what went before.
  let switchedAt = -1;
  for (const step of scenario.open || []) {
    if (step.poll) {
      // A poll given answers is the harness having moved in between: the
      // readings it names are answered differently from here on.
      if (typeof step.poll === "object") {
        answers = Object.assign({}, answers, step.poll);
      }
      poll();
      await settle();
      // The poll redraws the sections, so what was clicked is off the page:
      // that is the premise a scenario polling under a pop-up exists to test.
      if (clicked.some((element) => element.isConnected && element.parentNode.tagName !== "tr")) {
        throw new Error(`${scenario.name}: a poll left the clicked opener on the page`);
      }
      continue;
    }
    // A press is a click on the button with the id named, which must be shown:
    // a control a reader cannot see is not one they can press.
    if (step.press) {
      const button = document.getElementById(step.press);
      if (!button || button.getAttribute("hidden") !== null || (button.parentNode && button.parentNode.getAttribute("hidden") !== null)) {
        throw new Error(`${scenario.name}: there is no shown button ${step.press} to press`);
      }
      button.dispatch("click", {});
      switchedAt = requests.length;
      await settle();
      // A press that sends the page back to asking for a token leaves nothing
      // open over the sign-in form.
      if (page.getAttribute("data-state") === "signin") {
        ["grouping", "card", "report", "decide"].forEach((id) => {
          if (document.getElementById(id).getAttribute("hidden") === null) {
            throw new Error(`${scenario.name}: the ${id} pop-up was left open over the sign-in form after ${step.press} was pressed`);
          }
        });
      }
      continue;
    }
    // Signing in is the token typed into the sign-in form and the form sent,
    // which the page must be showing.
    if (step.signin) {
      if (page.getAttribute("data-state") !== "signin") {
        throw new Error(`${scenario.name}: the page is not asking for a token to sign in with`);
      }
      document.getElementById("token").value = step.signin;
      document.getElementById("signin").dispatch("submit", { preventDefault() {} });
      await settle();
      continue;
    }
    // Typing is a value set on the field named, as a reader's typing leaves it.
    if (step.type) {
      Object.keys(step.type).forEach((id) => {
        const field = document.getElementById(id);
        if (!field) {
          throw new Error(`${scenario.name}: there is no field ${id} to type into`);
        }
        field.value = step.type[id];
        field.dispatch("input", {});
      });
      continue;
    }
    // A press on one of the controls on an entry of the Blocked list's group
    // for the operator opens the decisions pop-up on that decision, at the
    // step the control names.
    if (step.blocked) {
      const found = document.find((element) => element.tagName === "button" && element.getAttribute("data-decide") === step.blocked && element.getAttribute("data-decide-step") === step.at);
      if (found.length === 0) {
        throw new Error(`${scenario.name}: no entry of the Blocked list offers ${step.at} for ${step.blocked}`);
      }
      found[0].dispatch("click", {});
      await settle();
      continue;
    }
    // A press on one of the decision's buttons acts on what is open rather
    // than opening something, so it is not an opener focus goes back to.
    if (step.act || step.detail) {
      openerFor(step.act ? "data-act" : "data-detail", step.act || step.detail).dispatch("click", {});
      await settle();
      continue;
    }
    const opener = step.item ? ["data-item", step.item] : step.entry ? ["data-entry", step.entry] : step.report ? ["data-report", step.report] : step.decide ? ["data-decide", step.decide] : ["data-grouping", step.grouping];
    opened.push(opener);
    clicked.push(openerFor(...opener));
    clicked[clicked.length - 1].dispatch("click", {});
    await settle();
  }
  for (let presses = scenario.escape || 0; presses > 0; presses -= 1) {
    document.dispatch("keydown", { key: "Escape" });
    await settle();
  }
  // A pop-up closed with Escape gives focus back to what opened it: the
  // button carrying the first key clicked, which after a poll is a button
  // drawn since rather than the one that was clicked.
  if (scenario.escape && opened.length > 0 && !openerFor(...opened[0]).focused) {
    throw new Error(`${scenario.name}: focus did not return to the opener after Escape`);
  }

  const matrix = { page: page.getAttribute("data-state"), sections: {}, popups: {} };
  // A section the server left out of the page — the summary, where
  // services.dashboard.hide_summary is set — is absent from the matrix's
  // account of it and from the render.
  // A section hidden because it has nothing in it, which the line at the foot
  // names, is hidden in the matrix and dropped from the render.
  const sections = ["yours", "summary", "work-items", "roles", "waiting", "factory", "spend", "throughput", "managers"].filter((id) => {
    const panel = document.getElementById(id);
    if (panel === null) {
      matrix.sections[id] = "absent";
      return false;
    }
    if (panel.getAttribute("hidden") !== null) {
      matrix.sections[id] = "hidden";
      panel.parentNode.removeChild(panel);
      return false;
    }
    return true;
  });
  // A section shown only where the product has what it lists is dropped from
  // the render and the matrix while it is hidden, so a page without it renders
  // exactly as it did before the section existed.
  const shownWhenPresent = ["publishing", "epics", "reports", "queues", "interventions", "raised", "mcp", "intake"];
  const popups = ["grouping", "card", "report", "decide"];
  sections.forEach((id) => {
    matrix.sections[id] = document.getElementById(id).getAttribute("data-state");
  });
  shownWhenPresent.forEach((id) => {
    const panel = document.getElementById(id);
    if (panel.getAttribute("hidden") !== null) {
      panel.parentNode.removeChild(panel);
      return;
    }
    sections.push(id);
    matrix.sections[id] = panel.getAttribute("data-state");
  });
  // A pop-up that is hidden is closed, whatever state it was last drawn in.
  popups.forEach((id) => {
    const popup = document.getElementById(id);
    matrix.popups[id] = popup.getAttribute("hidden") !== null ? "closed" : popup.getAttribute("data-state");
  });
  // No token ever left the page except as a bearer to this origin: the one the
  // scenario opened with, or the one it signed in with since.
  const tokens = [scenario.token].concat((scenario.open || []).filter((step) => step.signin).map((step) => step.signin));
  requests.forEach((request) => {
    if (!request.url.startsWith(under + "api/") || (scenario.token && !tokens.some((held) => request.authorization === "Bearer " + held))) {
      throw new Error(`${scenario.name}: a request went to ${request.url} with ${request.authorization}`);
    }
  });
  // Nothing set an inline style or wrote markup: every element's attributes
  // are the shell's or a class, data-state, hidden, datetime, an id, or the
  // key of what an opener opens.
  document.find(() => true).forEach((element) => {
    for (const name of element.attributes.keys()) {
      if (name === "style" || name.startsWith("on")) {
        throw new Error(`${scenario.name}: <${element.tagName}> carries ${name}, which the policy refuses`);
      }
    }
  });

  // What is written is what a viewer sees: the page's states and each panel's
  // states are all in the document, and the stylesheet shows exactly one of
  // each, so the render keeps the one that is shown and drops the rest. A
  // render that carried every hidden state would say the same thing at three
  // times the length, and be read by nobody.
  const classes = (element) => element.className.split(/\s+/).filter(Boolean);
  const prune = (parent, shown, prefix) => {
    parent.childNodes.slice().forEach((child) => {
      if (!(child instanceof Element)) {
        return;
      }
      const states = classes(child).filter((name) => name.startsWith(prefix));
      if (states.length > 0 && !states.includes(prefix + shown)) {
        parent.removeChild(child);
      }
    });
  };
  sections.forEach((id) => {
    prune(document.getElementById(id), matrix.sections[id], "section-");
  });
  // A closed pop-up is dropped from the render, and an open one keeps the one
  // state it shows, which is under its card rather than at its root.
  popups.forEach((id) => {
    const popup = document.getElementById(id);
    if (matrix.popups[id] === "closed") {
      popup.parentNode.removeChild(popup);
      return;
    }
    popup.childNodes.forEach((child) => {
      if (child instanceof Element && classes(child).includes("popup-card")) {
        prune(child, matrix.popups[id], "section-");
      }
    });
  });
  prune(page, matrix.page, "state-");

  // A scenario that opened a pop-up renders the pop-ups it left open and
  // nothing else — the page beneath them is `beneath`'s render, and the
  // sentence that replaces it says so. The head stays, so the render opens
  // beside the real stylesheet exactly as the others do.
  if (scenario.beneath) {
    const body = document.find((element) => element.tagName === "body")[0];
    const kept = popups.map((id) => document.getElementById(id)).filter(Boolean);
    body.childNodes.slice().forEach((child) => body.removeChild(child));
    const note = document.createElement("p");
    note.className = "render-note";
    note.textContent = kept.length > 0
      ? `Opened over the ${scenario.beneath} render, which is not repeated here.`
      : `Everything opened was closed again; what is left is the ${scenario.beneath} render, which is not repeated here.`;
    body.appendChild(note);
    kept.forEach((popup) => body.appendChild(popup));
  }

  const html = document.root.childNodes
    .map((child) => (child instanceof Text ? child.data.trim() : child.serialize("")))
    .filter((line) => line !== "")
    .join("\n")
    .replace('href="assets/dashboard.css"', 'href="../../assets/dashboard.css"')
    .replace('src="assets/page-address.js"', 'src="about:blank" data-note="the script ran once to produce this render; it is not loaded again here"')
    .replace('src="assets/page-words.js"', 'src="about:blank" data-note="the script ran once to produce this render; it is not loaded again here"')
    .replace('src="assets/work-items.js"', 'src="about:blank" data-note="the browser tests hold this script; it is not loaded here"')
    .replace('src="assets/dashboard.js"', 'src="about:blank" data-note="the script ran once to produce this render; it is not loaded again here"');
  return { matrix, html: "<!doctype html>\n" + html + "\n", standingWarningAgeSeconds: context.standingWarningAgeSeconds, requests, storage, switchedAt, stored: storage.get("yoyo-dashboard-token") };
}

// The token is kept for the dashboard's origin, not for the tab: one entered
// on the main page is used without asking by a page opened later in the same
// browser, a browser holding nothing for another origin (another port) asks
// for its own, and a token the dashboard refuses — on a reading or on an act —
// is removed from storage and asked for again rather than tried again.
async function checkTokenKeeping() {
  const key = "yoyo-dashboard-token";
  const quiet = Object.assign({}, pages.find((page) => page.name === "quiet"), { token: "" });

  const browser = new Map();
  const signedIn = await run(Object.assign({}, quiet, { open: [{ signin: "entered" }] }), browser);
  assert.strictEqual(signedIn.matrix.page, "ready", "a token entered on the sign-in form does not open the page");
  assert.strictEqual(browser.get(key), "entered", "a token entered is not kept in local storage under " + key);

  const newTab = await run(quiet, browser);
  assert.strictEqual(newTab.matrix.page, "ready", "a page opened after signing in asks for the token again");
  assert(newTab.requests.length > 0 && newTab.requests.every((request) => request.authorization === "Bearer entered"), "a page opened after signing in does not read with the kept token");

  const otherPort = await run(quiet, new Map());
  assert.strictEqual(otherPort.matrix.page, "signin", "a dashboard whose origin holds no token does not ask for one");
  assert.strictEqual(otherPort.requests.length, 0, "a dashboard whose origin holds no token asked the model for something");

  const refusedReading = await run(pages.find((page) => page.name === "wrong-token"), new Map());
  assert.strictEqual(refusedReading.matrix.page, "signin", "a refused token does not send the page back to asking for it");
  assert(!refusedReading.storage.has(key), "a token refused on a reading is still kept");
  const askedOnce = refusedReading.requests.filter((request) => request.url === "/api/standing").length;
  assert.strictEqual(askedOnce, 1, "a refused token was tried again " + (askedOnce - 1) + " times");

  const refusedAct = await run(over("decide-refused-token", "decisions", { acts: { "/api/session": ok(boundSession), "/api/acts/decide": refused(401, "this dashboard requires the token it printed when it started, as a bearer token") }, open: [{ decide: "list" }, { act: "approve" }] }), new Map());
  assert.strictEqual(refusedAct.matrix.page, "signin", "a token refused on an act does not send the page back to asking for it");
  assert(!refusedAct.storage.has(key), "a token refused on an act is still kept");
}

// A factory's main page served under the one dashboard's address for it,
// /factories/<name>/, asks for every reading and takes every act under that
// address and nowhere else, and draws exactly what it draws at the root. The
// rule that works the address out is held here too, for every page the
// dashboard serves, at the root and under a factory's address.
async function checkUnderAFactory() {
  const pageAddress = require(path.join(assets, "page-address.js"));
  const roots = [
    ["/", 0, "/"], ["/backlog", 0, "/"], ["/delivery", 0, "/"], ["/documents", 0, "/"], ["/documents/brief", 1, "/"],
    ["/factories/shop/", 0, "/factories/shop/"], ["/factories/shop/backlog", 0, "/factories/shop/"], ["/factories/shop/delivery", 0, "/factories/shop/"],
    ["/factories/shop/documents", 0, "/factories/shop/"], ["/factories/shop/documents/brief", 1, "/factories/shop/"],
    ["/factories/documents/", 0, "/factories/documents/"], [undefined, 0, "/"]
  ];
  for (const [pathname, below, expected] of roots) {
    assert.strictEqual(pageAddress.root(pathname, below), expected, `the page at ${pathname} sits under ${pageAddress.root(pathname, below)}, not ${expected}`);
  }
  assert.strictEqual(pageAddress.under("/factories/shop/", "/documents/brief"), "/factories/shop/documents/brief");
  assert.strictEqual(pageAddress.under("/", "/api/standing"), "/api/standing");
  assert.strictEqual(pageAddress.under("/factories/shop/", "#epic-1"), "#epic-1");
  assert.strictEqual(pageAddress.under("/factories/shop/", "//elsewhere.test/x"), "//elsewhere.test/x");

  const factory = "/factories/shop/";
  for (const name of ["busy", "decide-approve", "decide-document-ask"]) {
    const scenario = scenarios.find((each) => each.name === name);
    const atRoot = await run(scenario, new Map());
    const underFactory = await run(Object.assign({}, scenario, { under: factory }), new Map());
    assert(underFactory.requests.length > 0, `${name} under ${factory} asked for nothing`);
    for (const request of underFactory.requests) {
      assert(request.url.startsWith(factory + "api/"), `${name} under ${factory} asked for ${request.url}, outside the address it was served from`);
    }
    assert.deepStrictEqual(underFactory.requests.map((request) => request.url.slice(factory.length - 1)), atRoot.requests.map((request) => request.url), `${name} under ${factory} asks for other readings than at the root`);
    assert.strictEqual(underFactory.html, atRoot.html, `${name} under ${factory} draws a different page than at the root`);
  }
}

// Exercise the standing's warning boundary through the page itself, reading
// its threshold rather than keeping a second value in the tests. These checks
// also run while updating the goldens, so recording a regression cannot pass.
async function checkStandingWarning(scenario, threshold) {
  for (const offset of [-1, 0, 1]) {
    const reading = aged(fixture("standing-busy"), { age_seconds: threshold + offset, stale: true });
    const rendered = await run(Object.assign({}, scenario, { standing: ok(reading) }));
    const warningHidden = rendered.html.includes('<p id="stale" class="stale" role="status" hidden>');
    assert.strictEqual(warningHidden, offset < 0, `standing at warning threshold ${offset < 0 ? "minus" : "plus"} ${Math.abs(offset)}s`);
    assert(rendered.html.includes('class="freshness freshness-stale">this reading is out of date'), "the header must say the reading is out of date at every warning boundary");
    assert(!/>stale</.test(rendered.html), "the bare word stale is shown");
    assert(rendered.html.includes('<time id="observed-at" datetime="' + reading.observed_at + '">'), "the observed time must remain at every warning boundary");
    assert.strictEqual(rendered.html.includes("The reading of the standing is"), offset >= 0, "the standing's age warning must follow its threshold");
  }
}

async function main() {
  const check = process.argv.includes("--check");
  const at = process.argv.indexOf("--out");
  if (!check && (at === -1 || !process.argv[at + 1])) {
    console.error("usage: node render.js --out <directory> | --check");
    process.exit(2);
  }
  const out = check ? path.join(here, "renders") : process.argv[at + 1];
  if (!check) fs.mkdirSync(out, { recursive: true });
  for (const description of ["high, from the agent", "high, from the Codex configuration", "not reported, from the Codex configuration"]) {
    const reading = fixture("standing-busy");
    reading.running[0].backend = "codex";
    reading.running[0].model = "gpt-6.1-sol";
    reading.running[0].effort_description = description;
    reading.running[0].effort = description.endsWith("from the agent") ? "high" : "";
    const rendered = await run(Object.assign({}, scenarios.find((each) => each.name === "card"), { standing: ok(reading) }));
    assert(rendered.html.includes("codex · gpt-6.1-sol · effort " + description), "the card must project its effort source");
  }
  await checkTokenKeeping();
  await checkUnderAFactory();
  const matrix = {};
  const runSteps = fixture("standing-run-steps");
  for (const scenario of scenarios) {
    const rendered = await run(scenario);
    if (scenario.name === "snapshot-old") {
      await checkStandingWarning(scenario, rendered.standingWarningAgeSeconds);
    }
    // A page served without the summary carries no panel, heading, or control
    // of it, never asks for it, and keeps the other sections in their order;
    // the same page served with it carries it second, under Waiting on you.
    if (scenario.name === "summary-hidden" || scenario.name === "busy") {
      const hidden = scenario.name === "summary-hidden";
      const order = Array.from(rendered.html.matchAll(/<section id="([a-z-]+)" class="panel /g), (found) => found[1]);
      const optional = ["publishing", "epics", "reports", "queues", "interventions", "raised", "mcp", "intake"];
      const expected = ["yours", "epics", "summary", "work-items", "roles", "waiting", "factory", "reports", "queues", "spend", "throughput", "managers", "interventions", "raised", "mcp", "intake"]
        .filter((id) => !(hidden && id === "summary"))
        .filter((id) => !optional.includes(id) || order.includes(id));
      assert.deepStrictEqual(order, expected, `${scenario.name} draws its sections in the order ${order.join(", ")}`);
      for (const words of ['id="summary', ">Summary<", "summary-today", "summary-week"]) {
        assert.strictEqual(rendered.html.includes(words), !hidden, `${scenario.name} ${hidden ? "carries" : "lacks"} ${words}`);
      }
      const askedForSummary = rendered.requests.some((request) => request.url.startsWith("/api/summary"));
      assert.strictEqual(askedForSummary, !hidden, `${scenario.name} ${hidden ? "asked" : "never asked"} for the summary`);
    }
    if (scenario.name.startsWith("attention-run-")) {
      assert(!rendered.html.includes('data-entry="owed-step:run-live"'));
      for (const entry of runSteps.needs_human) {
        const cleanup = entry.kind === "owed-step" && !entry.owed_step.pull_request?.merge_queued;
        const cardScenario = "attention-" + entry.id + (entry.id === "run-dropped" && cleanup ? "-cleanup" : "");
        if (scenario.name !== "attention-run-steps" && scenario.name !== cardScenario) continue;
        assert.strictEqual(entry.label, cleanup ? "run not finished" : "merge stuck");
        assert.strictEqual(entry.mover, entry.kind === "publication" ? "development-manager" : "harness");
        for (const words of [entry.what, entry.whose, entry.label]) {
          assert(rendered.html.includes(escapeText(words)), `${scenario.name} must carry ${words}`);
        }
        if (scenario.name === "attention-run-steps") {
          assert(rendered.html.includes(`<span class="item-id">${entry.label}</span>`));
        } else {
          assert(rendered.html.replace(/\s+/g, " ").includes(`<dt>Kind</dt> <dd>${entry.label}</dd>`));
          assert(rendered.html.includes(`<h2 id="card-heading" class="popup-title">${entry.label}</h2>`));
        }
      }
    }
    // An act goes to its one path as JSON with the token, carrying exactly the
    // decision shown and what was typed, and nothing goes anywhere else.
    const posted = rendered.requests.filter((request) => request.method !== "GET");
    const expectedActs = {
      "decide-approve": ["/api/acts/decide", { kind: "amendment", agent: "", id: "amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d", digest: "sha256:7c2b01", verdict: "approve" }],
      "decide-unbound": ["/api/acts/decide", { kind: "amendment", agent: "", id: "amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d", digest: "sha256:7c2b01", verdict: "approve" }],
      "decide-decline": ["/api/acts/decide", { kind: "amendment", agent: "", id: "amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d", digest: "sha256:7c2b01", verdict: "decline", reason: "the goal already says this" }],
      "decide-ask": ["/api/acts/ask", { kind: "amendment", agent: "", id: "amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d", question: "Which goal would it change?" }],
      "decide-empty": ["/api/acts/decide", { kind: "amendment", agent: "", id: "amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d", digest: "sha256:7c2b01", verdict: "approve" }],
      "decide-answer": ["/api/acts/decide", { kind: "concern", agent: "product-manager", id: "c4807.1", conversation_id: "chat-91253e0e070c17b0663651cc48602122", digest: "sha256:c48071", answer: "2" }],
      "decide-document-approve": ["/api/acts/decide", { kind: "document", agent: "product-manager", id: "document-2328.1", conversation_id: "chat-91253e0e070c17b0663651cc48602122", digest: "sha256:2328a1", verdict: "approve" }],
      "decide-document-decline": ["/api/acts/decide", { kind: "document", agent: "product-manager", id: "document-2328.1", conversation_id: "chat-91253e0e070c17b0663651cc48602122", digest: "sha256:2328a1", verdict: "decline", reason: "" }],
      "decide-document-replaced": ["/api/acts/decide", { kind: "document", agent: "product-manager", id: "document-2328.1", conversation_id: "chat-0000000000000000000000000000beef", digest: "sha256:2328b2", verdict: "approve" }],
      "decide-document-ask": ["/api/acts/ask", { kind: "document", agent: "product-manager", id: "document-2328.1", question: "Does this change what v1 refuses?" }]
    };
    // Using a different token clears the stored one, the token signed in with
    // is stored in its place, and every request from the press on carries it.
    if (scenario.name.startsWith("switch-token") || scenario.name === "decide-switch") {
      const signedIn = scenario.name !== "switch-token";
      assert.strictEqual(rendered.stored, signedIn ? "u" : undefined, `${scenario.name} left ${rendered.stored} stored`);
      const after = rendered.requests.slice(rendered.switchedAt);
      assert.strictEqual(after.length > 0, signedIn, `${scenario.name} sent ${after.length} requests after the press`);
      after.forEach((request) => assert.strictEqual(request.authorization, "Bearer u", `${scenario.name}: ${request.url} after the press carried ${request.authorization}`));
    }
    if (scenario.name === "decide-switch") {
      const approve = { kind: "amendment", agent: "", id: "amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d", digest: "sha256:7c2b01", verdict: "approve" };
      assert.deepStrictEqual(posted.map((request) => [request.url, request.authorization, JSON.parse(request.body)]), [["/api/acts/decide", "Bearer t", approve], ["/api/acts/decide", "Bearer u", approve]]);
    } else if (expectedActs[scenario.name]) {
      const [where, body] = expectedActs[scenario.name];
      assert.strictEqual(posted.length, 1, `${scenario.name} posts one act`);
      assert.strictEqual(posted[0].method, "POST");
      assert.strictEqual(posted[0].url, where);
      assert.strictEqual(posted[0].contentType, "application/json");
      assert.strictEqual(posted[0].authorization, "Bearer t");
      assert.deepStrictEqual(JSON.parse(posted[0].body), body);
    } else {
      assert.strictEqual(posted.length, 0, `${scenario.name} posts nothing`);
    }
    const file = path.join(out, scenario.name + ".html");
    if (check) {
      assert.strictEqual(rendered.html, fs.readFileSync(file, "utf8"), scenario.name + " render differs");
    } else {
      fs.writeFileSync(file, rendered.html);
    }
    matrix[scenario.name] = rendered.matrix;
  }
  if (!check) fs.writeFileSync(path.join(out, "matrix.json"), JSON.stringify(matrix, null, 2) + "\n");
}

main().catch((error) => {
  console.error(error && error.stack || error);
  process.exit(1);
});
