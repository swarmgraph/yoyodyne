// The owner experience prototype: one page, routed by the part of the address
// after "#", drawing every screen from window.EXAMPLE_DATA.
//
// It writes nothing anywhere but this browser's own storage for this page
// (what was edited, decided, read and asked here), so trying it twice
// remembers the first try. "Start again" on the flows page clears that. It
// sends nothing: the page's content security policy refuses every connection,
// and the checks beside it hold this file to never asking for one.
//
// Every element is built with createElement and textContent, never from a
// string of markup, so example text can never become markup.
"use strict";

(function () {
  const DATA = window.EXAMPLE_DATA;
  const SVG_NS = "http://www.w3.org/2000/svg";
  const STORE_PREFIX = "owner-prototype:";
  const view = document.getElementById("view");

  // ---------------------------------------------------------------- storage

  // Browser storage for this page only, with a fallback kept in memory where
  // the browser refuses storage to a page opened from a file.
  const memory = {};
  const store = {
    get(key, fallback) {
      let raw = null;
      try {
        raw = window.localStorage.getItem(STORE_PREFIX + key);
      } catch (e) {
        raw = Object.prototype.hasOwnProperty.call(memory, key) ? memory[key] : null;
      }
      if (raw === null || raw === undefined) return fallback;
      try { return JSON.parse(raw); } catch (e) { return fallback; }
    },
    set(key, value) {
      const raw = JSON.stringify(value);
      try {
        window.localStorage.setItem(STORE_PREFIX + key, raw);
      } catch (e) {
        memory[key] = raw;
      }
    },
    clear() {
      try {
        const keys = [];
        for (let i = 0; i < window.localStorage.length; i++) {
          const key = window.localStorage.key(i);
          if (key && key.indexOf(STORE_PREFIX) === 0) keys.push(key);
        }
        keys.forEach((key) => window.localStorage.removeItem(key));
      } catch (e) { /* nothing stored */ }
      Object.keys(memory).forEach((key) => delete memory[key]);
    }
  };

  // ---------------------------------------------------------------- helpers

  // h builds an element: h("p", {class: "x"}, "text", child, ...).
  function h(tag, attrs, ...children) {
    const element = document.createElement(tag);
    applyAttributes(element, attrs);
    appendChildren(element, children);
    return element;
  }

  function s(tag, attrs, ...children) {
    const element = document.createElementNS(SVG_NS, tag);
    applyAttributes(element, attrs);
    appendChildren(element, children);
    return element;
  }

  function applyAttributes(element, attrs) {
    if (!attrs) return;
    Object.keys(attrs).forEach((name) => {
      const value = attrs[name];
      if (value === null || value === undefined || value === false) return;
      if (name.indexOf("on") === 0 && typeof value === "function") {
        element.addEventListener(name.slice(2), value);
      } else {
        element.setAttribute(name, value === true ? "" : String(value));
      }
    });
  }

  function appendChildren(element, children) {
    children.flat(Infinity).forEach((child) => {
      if (child === null || child === undefined || child === false) return;
      element.appendChild(typeof child === "string" || typeof child === "number" ? document.createTextNode(String(child)) : child);
    });
  }

  const timeFormat = new Intl.DateTimeFormat(undefined, {
    year: "numeric", month: "short", day: "numeric",
    hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZoneName: "short"
  });

  // Every time is shown in the reader's own local time with the zone named.
  function when(iso) {
    return timeFormat.format(new Date(iso));
  }

  function timeElement(iso) {
    return h("time", { datetime: iso }, when(iso));
  }

  function nowIso() {
    return new Date().toISOString();
  }

  function documentById(id) {
    return DATA.documents.find((doc) => doc.id === id) || null;
  }

  function splitKey(key) {
    const at = key.indexOf("#");
    return { doc: key.slice(0, at), passage: key.slice(at + 1) };
  }

  function passageByKey(key) {
    const parts = splitKey(key);
    const doc = documentById(parts.doc);
    if (!doc) return null;
    const passage = doc.passages.find((p) => p.id === parts.passage);
    return passage ? { doc, passage, key } : null;
  }

  // A passage is named by its document and its first words, never by its key
  // or address, which are for links and records.
  function passageName(key) {
    const found = passageByKey(key);
    if (!found) return "a passage this example does not hold";
    return found.doc.title + ": \u201c" + firstWords(found.passage.text) + "\u201d";
  }

  function firstWords(text) {
    const words = String(text).split(/\s+/).filter(Boolean);
    return words.slice(0, 8).join(" ") + (words.length > 8 ? "\u2026" : "");
  }

  function readLink(key, revision) {
    const parts = splitKey(key);
    return "#/read/" + parts.doc + "/" + parts.passage + (revision ? "?rev=" + revision : "");
  }

  function passageLink(key, label, revision) {
    return h("a", { href: readLink(key, revision) }, label || passageName(key));
  }

  // textAt is what a passage said at a revision of its document. A passage
  // records the revisions its wording differed at; later ones read as now.
  function textAt(passage, revision, doc) {
    if (!revision || revision >= doc.revision || !passage.revisions) return passage.text;
    const recorded = Object.keys(passage.revisions).map(Number).sort((a, b) => a - b);
    const at = recorded.find((r) => r >= revision);
    return at === undefined ? passage.text : passage.revisions[at];
  }

  function lastLooked() {
    return store.get("lastLooked", DATA.lastLooked);
  }

  function changedSinceLastLooked(passage) {
    return Boolean(passage.changedAt) && new Date(passage.changedAt) > new Date(lastLooked());
  }

  // ---------------------------------------------------------------- stages

  const STAGES = [
    { id: "draft", label: "Draft", symbol: "✎" },
    { id: "waiting", label: "Waiting for approval", symbol: "⏳" },
    { id: "approved", label: "Approved, not landed yet", symbol: "✓" },
    { id: "queue", label: "In the merge queue", symbol: "⇢" },
    { id: "merged", label: "Merged", symbol: "●" }
  ];

  function stage(id) {
    return STAGES.find((st) => st.id === id);
  }

  function badge(kind, label, symbol) {
    return h("span", { class: "badge " + kind }, (symbol ? symbol + " " : "") + label);
  }

  function statusBadge(doc) {
    const st = stage(doc.status);
    return badge(st.id, st.label, st.symbol);
  }

  function stageStrip(doc) {
    const current = STAGES.findIndex((st) => st.id === doc.status);
    return h("ol", { class: "stages", "aria-label": "Where this document stands" },
      STAGES.map((st, i) => h("li", { class: i < current ? "done" : i === current ? "current" : "" },
        (i < current ? "✓ " : i === current ? "▶ " : "") + st.label + (i === current ? " (now)" : ""))));
  }

  // ---------------------------------------------------------------- the tree

  function childrenOf(id) {
    return DATA.documents.filter((doc) => doc.parent === id);
  }

  // treeProblems is what an owner is told about a document's place in the
  // tree, each with who fixes it.
  function treeProblems(doc) {
    const problems = [];
    const placer = "The Lead Product Manager places it under a parent, or retires it.";
    if (!doc.parent && doc.kind !== "Overview") {
      problems.push({ says: "It has no parent: no document above it says it belongs in the tree, so nobody has placed it under the goals it would serve.", fixedBy: placer });
    }
    if (doc.parent) {
      const parent = documentById(doc.parent);
      if (!parent) {
        problems.push({ says: "Its parent, " + doc.parent + ", does not exist.", fixedBy: placer });
      } else if (parent.children.indexOf(doc.id) === -1) {
        problems.push({ says: "Its parent, " + parent.title + ", does not link to it, so a reader moving down from " + parent.title + " never finds it.", fixedBy: "The owner of " + parent.title + " adds the link." });
      }
    }
    return problems;
  }

  function ancestors(doc) {
    const chain = [];
    let at = doc;
    const seen = {};
    while (at && at.parent && !seen[at.id]) {
      seen[at.id] = true;
      at = documentById(at.parent);
      if (at) chain.unshift(at);
    }
    return chain;
  }

  // branchOf names the part of the tree a document sits in: the document just
  // below the overview it descends from.
  function branchOf(doc) {
    if (doc.kind === "Overview") return "Overview";
    const chain = ancestors(doc).concat([doc]);
    if (!chain.length || chain[0].kind !== "Overview") return "No parent";
    return chain.length > 1 ? chain[1].title : doc.title;
  }

  // ---------------------------------------------------------------- proposals

  function myProposals() {
    return store.get("proposals", []);
  }

  function allProposals() {
    return DATA.proposals.concat(myProposals());
  }

  function decisions() {
    return store.get("decisions", {});
  }

  function waitingItems() {
    const decided = decisions();
    const mine = [];
    myProposals().forEach((proposal) => {
      (proposal.questions || []).forEach((question, i) => {
        mine.push({
          id: proposal.id + "-q" + i,
          kind: "decision",
          title: question,
          reason: "Your edit to " + passageName(proposal.passage) + " changes what the goals admit or refuse. Only you decide that, one question at a time.",
          passage: proposal.passage,
          since: proposal.at
        });
      });
    });
    return DATA.waiting.concat(mine).filter((item) => !decided[item.id]);
  }

  function updateWaitingCount() {
    const count = waitingItems().length;
    document.getElementById("waiting-count").textContent = "(" + count + ")";
  }

  // Meaningful words: the ones whose change alters what a passage admits or
  // refuses. This stands in for the Lead Product Manager's reading of an edit.
  const MEANING_WORDS = /\b(not|no|never|only|every|all|any|must|may|cannot|can|within|most|least|before|after|one|two|three|four|five|six|seven|eight|nine|ten|minutes?|hours?|days?|weeks?|email|text|fine|fines)\b|\d+/gi;

  function meaningTokens(text) {
    return (text.match(MEANING_WORDS) || []).map((t) => t.toLowerCase());
  }

  // classify says what an edit is and who decides it.
  function classify(key, before, after) {
    const found = passageByKey(key);
    const normalised = (t) => t.trim().replace(/\s+/g, " ");
    if (normalised(before) === normalised(after)) return { kind: "none" };
    const removed = difference(meaningTokens(before), meaningTokens(after));
    const added = difference(meaningTokens(after), meaningTokens(before));
    if (!removed.length && !added.length) {
      return { kind: "rewording", removed, added };
    }
    const questions = [];
    const pairs = Math.max(removed.length, added.length);
    for (let i = 0; i < pairs; i++) {
      const from = removed[i];
      const to = added[i];
      if (from && to) questions.push("In " + passageName(key) + ", should \"" + from + "\" become \"" + to + "\"?");
      else if (from) questions.push("In " + passageName(key) + ", should \"" + from + "\" be taken out?");
      else questions.push("In " + passageName(key) + ", should \"" + to + "\" be added?");
    }
    // An example edit carries the questions the Lead Product Manager would ask.
    const example = EXAMPLE_EDITS[key];
    const asked = example && example.questions && normalised(after) === normalised(example.meaning) ? example.questions : questions;
    const goalLevel = found && (found.doc.kind === "Goals" || found.doc.kind === "Brief");
    return { kind: goalLevel ? "owner" : "meaning", removed, added, questions: goalLevel ? asked.slice() : [] };
  }

  function difference(a, b) {
    const left = b.slice();
    return a.filter((t) => {
      const at = left.indexOf(t);
      if (at === -1) return true;
      left.splice(at, 1);
      return false;
    });
  }

  // wordDiff marks the words removed and added between two wordings.
  function wordDiff(before, after) {
    const a = before.split(/(\s+)/);
    const b = after.split(/(\s+)/);
    const table = [];
    for (let i = 0; i <= a.length; i++) table.push(new Array(b.length + 1).fill(0));
    for (let i = a.length - 1; i >= 0; i--) {
      for (let j = b.length - 1; j >= 0; j--) {
        table[i][j] = a[i] === b[j] ? table[i + 1][j + 1] + 1 : Math.max(table[i + 1][j], table[i][j + 1]);
      }
    }
    const out = [];
    let i = 0;
    let j = 0;
    while (i < a.length && j < b.length) {
      if (a[i] === b[j]) { out.push(a[i]); i++; j++; } else if (table[i + 1][j] >= table[i][j + 1]) { out.push(h("del", null, a[i])); i++; } else { out.push(h("ins", null, b[j])); j++; }
    }
    while (i < a.length) out.push(h("del", null, a[i++]));
    while (j < b.length) out.push(h("ins", null, b[j++]));
    return h("p", { class: "diff" }, out);
  }

  function linksOf(key) {
    return DATA.links.filter((link) => link.from === key || link.to === key);
  }

  function conflictsOf(key) {
    return DATA.conflicts.filter((c) => c.passage === key || c.other === key);
  }

  // impactOf is everything an edit to a passage reaches.
  function impactOf(key) {
    const items = [];
    linksOf(key).forEach((link) => {
      const other = link.from === key ? link.to : link.from;
      const reading = link.from === key ? "This passage " + link.label + " " : passageName(other) + " " + link.label + " this passage: ";
      items.push(h("li", null, reading, link.from === key ? passageLink(other) : passageLink(other, "read it"), "."));
    });
    const delivery = DATA.delivery[key];
    if (delivery) {
      items.push(h("li", null, "Its delivery: ", delivery.epic.name + " (" + delivery.epic.id + "), with " + delivery.work.length + " work items. ", h("a", { href: "#/delivery/" + key.replace("#", "/") }, "Follow its delivery"), "."));
    }
    conflictsOf(key).forEach((c) => {
      items.push(h("li", null, "It is part of a conflict: ", h("a", { href: "#/conflicts" }, c.title), "."));
    });
    if (!items.length) items.push(h("li", null, "Nothing else is recorded as depending on this passage."));
    return items;
  }

  // Example edits an owner can try, so each kind of edit is one click away.
  const EXAMPLE_EDITS = {
    "goals#hold-a-book": {
      rewording: "Any book the library owns can be held by a reader, up to five at a time.",
      meaning: "A reader can hold any book the library owns or has ordered, up to eight at a time.",
      questions: [
        "Should a reader be able to hold eight books at a time instead of five?",
        "Should a reader be able to hold a book the library has ordered but does not own yet?"
      ]
    },
    "goals#ready-notice": {
      rewording: "When a held book is ready, the reader is told by the channel they chose, within one hour of it being put aside.",
      meaning: "A reader is told when a held book is ready, by the channel they chose, within two hours of it being put aside.",
      questions: ["Should a reader be told within two hours of a book being put aside, instead of one?"]
    },
    "goals#email-for-all": {
      rewording: "Every reader gets notices by email, and may also choose text messages as a second channel.",
      meaning: "Every reader receives notices by email or text message, whichever they choose.",
      questions: ["Should a reader be able to choose text messages as their only channel, with no email?"]
    },
    "decision-expiry#seven-days": {
      rewording: "A book put aside for a reader is kept for them for seven days, then goes to the next reader.",
      meaning: "A book put aside for a reader waits ten days for them to collect it, then goes to the next reader."
    },
    "design-notice-timing#reminder": {
      rewording: "If a book waiting for a reader has not been collected, a reminder is sent on its fourth day.",
      meaning: "A reminder is sent on the sixth day a book waits, if it has not been collected."
    }
  };

  // ---------------------------------------------------------------- chat

  function threadOf(key) {
    return store.get("thread:" + key, DATA.threads[key] || []);
  }

  // whatThePMReceives is the context a question about a passage carries.
  function whatThePMReceives(key, message) {
    const found = passageByKey(key);
    const lines = [];
    lines.push("Question from the owner about one passage");
    lines.push("Document: " + found.doc.title + " (" + found.doc.kind + "), revision " + found.doc.revision + ", " + stage(found.doc.status).label.toLowerCase());
    lines.push("Place in the tree: " + ancestors(found.doc).map((d) => d.title).concat([found.doc.title]).join(" > "));
    lines.push("Passage " + found.passage.id + (found.passage.binding ? " (binding)" : "") + ":");
    lines.push("  \"" + found.passage.text + "\"");
    const links = linksOf(key);
    if (links.length) {
      lines.push("Linked passages:");
      links.forEach((link) => lines.push("  " + passageName(link.from) + " " + link.label + " " + passageName(link.to)));
    }
    const delivery = DATA.delivery[key];
    if (delivery) lines.push("Delivery: " + delivery.epic.name + " (" + delivery.epic.id + "), " + delivery.epic.state);
    const open = allProposals().filter((p) => p.passage === key && (p.outcome === "accepted" || p.outcome.indexOf("waiting") === 0));
    if (open.length) lines.push("Open edits to this passage: " + open.length);
    lines.push("Earlier messages in this thread: " + threadOf(key).length);
    lines.push("The owner's message:");
    lines.push("  \"" + (message || "(not written yet)") + "\"");
    return lines.join("\n");
  }

  // scriptedReply stands in for the Lead Product Manager's answer.
  function scriptedReply(key, message) {
    const found = passageByKey(key);
    const parts = ["(A scripted example reply.)"];
    parts.push("This passage says: \"" + found.passage.text + "\"");
    const links = linksOf(key);
    if (links.length) {
      const first = links[0];
      parts.push(first.from === key
        ? "It " + first.label + " " + passageName(first.to) + "."
        : passageName(first.from) + " " + first.label + " it.");
    }
    if (/change|edit|instead|should|could/i.test(message)) {
      parts.push(found.doc.kind === "Goals" || found.doc.kind === "Brief"
        ? "Changing what it admits or refuses is your decision. Use Suggest an edit beside the passage and I will put each question to you on its own."
        : "A change to its meaning is approved by the document's owner and reported to you afterwards; you would not be asked to approve it.");
    } else {
      parts.push("Ask me to change it, or use Suggest an edit beside the passage, if it does not say what you mean.");
    }
    return parts.join(" ");
  }

  function chatPanel(key, topic) {
    const thread = h("div", { class: "thread", "aria-live": "polite" });
    const box = h("textarea", { id: "chat-box", "aria-label": "Your message to the Lead Product Manager", rows: 3 });
    const receives = h("pre", { class: "receives" });
    if (topic) box.value = topic;

    function drawThread() {
      thread.textContent = "";
      const messages = threadOf(key);
      if (!messages.length) thread.appendChild(h("p", { class: "meta" }, "No messages about this passage yet."));
      messages.forEach((m) => thread.appendChild(h("div", { class: "message " + m.from },
        h("div", { class: "who" }, (m.from === "owner" ? "You" : "Lead Product Manager (scripted)") + ", ", timeElement(m.at)),
        h("div", null, m.text))));
      receives.textContent = whatThePMReceives(key, box.value.trim());
    }

    box.addEventListener("input", () => { receives.textContent = whatThePMReceives(key, box.value.trim()); });

    function send() {
      const text = box.value.trim();
      if (!text) return;
      const messages = threadOf(key).concat([{ from: "owner", at: nowIso(), text }]);
      store.set("thread:" + key, messages);
      box.value = "";
      drawThread();
      // The reply is scripted, and arrives after a short pause like a real one.
      window.setTimeout(() => {
        store.set("thread:" + key, threadOf(key).concat([{ from: "pm", at: nowIso(), text: scriptedReply(key, text) }]));
        drawThread();
      }, 600);
    }

    drawThread();
    return h("aside", { class: "card chat", "aria-label": "Chat about this passage" },
      h("h2", null, "Ask the Lead Product Manager"),
      h("p", { class: "meta" }, "About ", h("strong", null, passageName(key)), ". The thread stays beside this passage, so it is here when you come back."),
      thread,
      box,
      h("div", { class: "choices" },
        h("button", { class: "primary", type: "button", id: "chat-send", onclick: send }, "Send"),
        h("a", { class: "button", href: readLink(key) }, "Close chat")),
      h("p", { class: "meta" }, "Simulated: the reply is scripted and nothing is sent."),
      h("details", { open: true },
        h("summary", null, "What the Lead Product Manager receives"),
        receives));
  }

  // ---------------------------------------------------------------- routing

  let cleanups = [];

  function parseRoute() {
    const raw = window.location.hash.replace(/^#\/?/, "");
    const at = raw.indexOf("?");
    const path = (at === -1 ? raw : raw.slice(0, at)).split("/").filter(Boolean).map(decodeURIComponent);
    const query = {};
    if (at !== -1) {
      raw.slice(at + 1).split("&").forEach((pair) => {
        const eq = pair.indexOf("=");
        if (eq === -1) query[decodeURIComponent(pair)] = "";
        else query[decodeURIComponent(pair.slice(0, eq))] = decodeURIComponent(pair.slice(eq + 1).replace(/\+/g, " "));
      });
    }
    return { name: path[0] || "", args: path.slice(1), query };
  }

  const ROUTES = {
    "": flowsView,
    read: readView,
    search: searchView,
    tree: treeView,
    status: statusView,
    edit: editView,
    edits: editsView,
    waiting: waitingView,
    graph: graphView,
    changes: changesView,
    conflicts: conflictsView,
    delivery: deliveryView
  };

  const NAV_FOR = { "": "flows", read: "read", search: "read", tree: "tree", status: "status", edit: "edits", edits: "edits", waiting: "waiting", graph: "read", changes: "changes", conflicts: "conflicts", delivery: "read" };

  function render() {
    cleanups.forEach((fn) => fn());
    cleanups = [];
    const route = parseRoute();
    const draw = ROUTES[route.name] || notFoundView;
    view.textContent = "";
    const focusTarget = draw(route);
    document.querySelectorAll("nav a").forEach((a) => {
      if (a.getAttribute("data-nav") === NAV_FOR[route.name]) a.setAttribute("aria-current", "page");
      else a.removeAttribute("aria-current");
    });
    updateWaitingCount();
    if (focusTarget) {
      focusTarget.scrollIntoView({ block: "start" });
      window.scrollBy(0, -60);
    } else {
      window.scrollTo(0, 0);
      view.focus({ preventScroll: true });
    }
  }

  function notFoundView() {
    view.appendChild(h("h1", null, "Nothing is at this address"));
    view.appendChild(h("p", null, h("a", { href: "#/" }, "Go to the list of flows"), "."));
    return null;
  }

  // ---------------------------------------------------------------- flows

  const FLOWS = [
    ["The reader", "#/read/goals", "Read a document, search from the box at the top, take a passage's stable link, leave and come back to the same place."],
    ["The document tree", "#/tree", "Move from the overview down to designs and decisions. Two documents show what you see when the tree is broken."],
    ["Where a document stands", "#/status", "Every document's stage, including a design approved but not landed yet."],
    ["Editing a passage", "#/edit/goals/hold-a-book", "Change the wording and see the change, its meaning and its impact before you submit it."],
    ["What became of an edit", "#/edits", "Edits accepted, refused with a reason, overtaken by another change, and merged, each traced to its passage."],
    ["Which edits are yours to decide", "#/edit/goals/email-for-all", "Try both example edits: one changes what the goals admit and is your decision; one is a rewording, handled and reported."],
    ["Waiting on you", "#/waiting", "Only what waits on you, each with its plain reason."],
    ["Chat beside a passage", "#/read/goals/ready-notice?chat=goals%23ready-notice", "Ask the Lead Product Manager about a passage, see what it receives, and find the thread again on reopening."],
    ["The dependency graph", "#/graph/goals/hold-a-book?from=goals%23hold-a-book", "Follow labelled links into other branches, by mouse or with the keyboard list, and return to where you started."],
    ["Changes since you last looked", "#/changes", "What changed, highlighted, and what each change set in motion."],
    ["Conflicts", "#/conflicts", "The software breaking a document, two documents disagreeing, and work built on outdated intent, with unknowns marked."],
    ["From a passage to its delivery", "#/delivery/goals/ready-notice", "Epic, work, landed changes and verification, and back to the exact passage and revision."],
    ["Plain words throughout", "#/changes", "Times in your local time with the zone named, work items named before their identifiers, on every screen."]
  ];

  function flowsView() {
    view.appendChild(h("h1", null, "The owner's view of the document tree"));
    view.appendChild(h("p", { class: "lede" }, "A clickable prototype of how an owner reads, edits and follows the documents that specify " + DATA.product + ". Every flow below works on the example data. Nothing here is real and nothing is sent."));
    view.appendChild(h("ol", { class: "flows" }, FLOWS.map((flow) => h("li", null,
      h("a", { href: flow[1] }, flow[0]), ": ", flow[2]))));
    view.appendChild(h("h2", null, "Start again"));
    view.appendChild(h("p", null, "Edits, decisions, chat messages and reading places you made here are kept in this browser only. ",
      h("button", { type: "button", id: "start-again", onclick: () => { store.clear(); render(); } }, "Forget them and start again")));
    return null;
  }

  // ---------------------------------------------------------------- reader

  function readView(route) {
    let docId = route.args[0];
    if (!docId) docId = store.get("position:last", "goals");
    const doc = documentById(docId);
    if (!doc) return notFoundView();
    const revision = route.query.rev ? Number(route.query.rev) : null;
    const chatKey = route.query.chat || null;
    let targetId = route.args[1] || null;
    let restored = false;
    if (!targetId && !revision) {
      const saved = store.get("position:" + doc.id, null);
      if (saved && saved.passage) {
        targetId = saved.passage;
        restored = true;
      }
    }

    const page = h("article", { class: "page" });
    const crumbs = ancestors(doc);
    page.appendChild(h("div", { class: "crumbs" }, crumbs.length ? crumbs.map((d) => [h("a", { href: "#/read/" + d.id }, d.title), " > "]) : "", doc.title));
    page.appendChild(h("h1", null, doc.title));
    page.appendChild(h("p", { class: "meta" }, doc.kind + ", revision " + doc.revision + " ", statusBadge(doc), " ", h("a", { href: "#/status" }, "where it stands")));
    if (doc.statusNote) page.appendChild(h("p", { class: "notice" + (doc.status === "approved" ? " warn" : "") }, doc.statusNote));
    if (restored) {
      page.appendChild(h("p", { class: "notice good", id: "restored" }, "Back where you left off, at \u201c" + firstWords((doc.passages.find((p) => p.id === targetId) || doc.passages[0]).text) + "\u201d. ",
        h("a", { href: "#/read/" + doc.id + "/" + doc.passages[0].id }, "Start from the top"), "."));
    }
    if (revision && revision < doc.revision) {
      page.appendChild(h("p", { class: "notice warn" }, "You are reading revision " + revision + ". The current revision is " + doc.revision + ". ",
        h("a", { href: "#/read/" + doc.id + (targetId ? "/" + targetId : "") }, "Read the current revision"), "."));
    }
    treeProblems(doc).forEach((problem) => page.appendChild(h("p", { class: "notice warn problem" }, "⚠ Tree problem: " + problem.says + " " + problem.fixedBy)));

    let focusTarget = null;
    doc.passages.forEach((passage) => {
      const key = doc.id + "#" + passage.id;
      const changed = !revision && changedSinceLastLooked(passage);
      const selected = passage.id === targetId;
      // A passage is selected by a click, a tap, or Enter, and only the
      // selected one shows its actions; its address is never shown as a name.
      const select = (event) => {
        if (event.type === "keydown" && event.key !== "Enter") return;
        if (event.target.closest("a, button") || selected) return;
        window.location.hash = readLink(key) + (revision ? "?rev=" + revision : "");
      };
      const label = [
        passage.binding ? h("strong", null, "Agreed") : "",
        selected ? (restored ? " · where you left off" : " · selected") : "",
        changed ? [" · ", h("a", { href: "#/changes" }, "changed since you last looked")] : ""];
      const element = h("section", {
        class: "passage" + (passage.binding ? " binding" : "") + (selected ? " selected" : "") + (changed ? " changed" : ""),
        id: "passage-" + passage.id,
        "data-passage": passage.id,
        tabindex: "0",
        "aria-label": passageName(key),
        onclick: select,
        onkeydown: select
      },
      label.some((part) => part) ? h("div", { class: "passage-label" }, label) : null,
      h("p", null, textAt(passage, revision, doc)),
      selected ? h("div", { class: "tools ui" },
        h("a", { class: "button", href: "#/read/" + doc.id + "/" + passage.id + "?chat=" + encodeURIComponent(key) }, "Ask about this"),
        h("a", { class: "button", href: "#/edit/" + doc.id + "/" + passage.id }, "Suggest an edit"),
        h("a", { class: "button", href: "#/graph/" + doc.id + "/" + passage.id + "?from=" + encodeURIComponent(key) }, "What it connects to"),
        DATA.delivery[key] ? h("a", { class: "button", href: "#/delivery/" + doc.id + "/" + passage.id }, "Its delivery") : null,
        h("a", { href: readLink(key), title: "A link to this passage, by its place in the document; it may point elsewhere once the text is reworded" }, "Copy link")) : null);
      if (selected) focusTarget = element;
      page.appendChild(element);
    });

    page.appendChild(h("h2", null, "Documents under this one"));
    const below = doc.children.map(documentById).filter(Boolean);
    page.appendChild(below.length
      ? h("ul", { class: "children" }, below.map((child) => h("li", null, h("a", { href: "#/read/" + child.id }, child.title), " ", statusBadge(child))))
      : h("p", { class: "meta" }, "None."));
    const unlinked = childrenOf(doc.id).filter((child) => doc.children.indexOf(child.id) === -1);
    if (unlinked.length) {
      page.appendChild(h("p", { class: "notice warn problem" }, "⚠ This document does not link to " + unlinked.map((d) => d.title).join(", ") + ", which names it as its parent. ",
        h("a", { href: "#/tree" }, "See it in the tree"), "."));
    }

    const layout = h("div", { class: "reader" + (chatKey ? "" : " no-side") }, page);
    if (chatKey && passageByKey(chatKey)) {
      layout.appendChild(h("div", { class: "side" }, chatPanel(chatKey, route.query.topic)));
    }
    view.appendChild(layout);

    // Keep the reading place: the first passage at the top of the window.
    store.set("position:last", doc.id);
    if (!revision) {
      if (targetId) store.set("position:" + doc.id, { passage: targetId, at: nowIso() });
      const remember = () => {
        const passages = view.querySelectorAll(".passage");
        for (const element of passages) {
          if (element.getBoundingClientRect().bottom > 80) {
            store.set("position:" + doc.id, { passage: element.getAttribute("data-passage"), at: nowIso() });
            return;
          }
        }
      };
      window.addEventListener("scroll", remember, { passive: true });
      cleanups.push(() => window.removeEventListener("scroll", remember));
    }
    return focusTarget;
  }

  // ---------------------------------------------------------------- search

  function searchView(route) {
    const query = (route.query.q || "").trim();
    document.getElementById("search-box").value = query;
    view.appendChild(h("h1", null, query ? "Search: " + query : "Search"));
    if (!query) {
      view.appendChild(h("p", null, "Type in the search box at the top of the page."));
      return null;
    }
    const needle = query.toLowerCase();
    const results = [];
    DATA.documents.forEach((doc) => {
      if (doc.title.toLowerCase().indexOf(needle) !== -1) results.push({ doc, passage: null });
      doc.passages.forEach((passage) => {
        if (passage.text.toLowerCase().indexOf(needle) !== -1) results.push({ doc, passage });
      });
    });
    view.appendChild(h("p", { class: "meta" }, results.length + (results.length === 1 ? " result" : " results") + "."));
    view.appendChild(h("ol", null, results.map((r) => h("li", { class: "card" },
      h("a", { href: r.passage ? "#/read/" + r.doc.id + "/" + r.passage.id : "#/read/" + r.doc.id },
        r.passage ? passageName(r.doc.id + "#" + r.passage.id) : r.doc.title),
      " ", statusBadge(r.doc),
      h("p", null, highlight(r.passage ? r.passage.text : r.doc.kind + " in " + branchOf(r.doc), query))))));
    return null;
  }

  function highlight(text, query) {
    const out = [];
    const lower = text.toLowerCase();
    const needle = query.toLowerCase();
    let at = 0;
    let found = lower.indexOf(needle, at);
    while (found !== -1 && needle) {
      out.push(text.slice(at, found), h("mark", null, text.slice(found, found + needle.length)));
      at = found + needle.length;
      found = lower.indexOf(needle, at);
    }
    out.push(text.slice(at));
    return out;
  }

  // ---------------------------------------------------------------- tree

  // unsettledUnder counts what is unsettled at a document and below it: each
  // tree problem, and each document not yet merged.
  function unsettledUnder(doc) {
    return treeProblems(doc).length + (doc.status === "merged" ? 0 : 1) +
      childrenOf(doc.id).reduce((sum, child) => sum + unsettledUnder(child), 0);
  }

  function treeView() {
    view.appendChild(h("h1", null, "The document tree"));
    view.appendChild(h("p", { class: "lede" }, "Each document has one parent and links to the documents under it. Read from the overview down: part descriptions, then the designs under them, then the decisions under those. Each branch folds, and says how much is unsettled under it."));
    function branch(doc) {
      const problems = treeProblems(doc);
      const unsettled = unsettledUnder(doc);
      const line = [h("a", { href: "#/read/" + doc.id }, doc.title), " ",
        h("span", { class: "meta" }, doc.kind + "; " + (unsettled ? unsettled + " unsettled here and below" : "nothing unsettled here or below")), " ", statusBadge(doc),
        problems.map((p) => h("div", { class: "problem" }, "⚠ " + p.says + " " + p.fixedBy))];
      const children = childrenOf(doc.id);
      if (!children.length) return h("li", null, line);
      return h("li", null, h("details", { open: doc.kind === "Overview" }, h("summary", null, line), h("ul", null, children.map(branch))));
    }
    const roots = DATA.documents.filter((doc) => !doc.parent || !documentById(doc.parent));
    view.appendChild(h("ul", { class: "tree card" }, roots.filter((d) => d.kind === "Overview").map(branch)));
    const strays = roots.filter((d) => d.kind !== "Overview");
    view.appendChild(h("h2", null, "Documents outside the tree"));
    view.appendChild(strays.length
      ? h("ul", { class: "tree card" }, strays.map(branch))
      : h("p", null, "None."));
    view.appendChild(h("h2", null, "What a tree problem means"));
    view.appendChild(h("ul", null,
      h("li", null, h("strong", null, "No parent: "), "nothing above the document says it belongs, so it serves no goal anyone approved. The Lead Product Manager is asked to place it or retire it."),
      h("li", null, h("strong", null, "Parent does not link to it: "), "the document names its parent, but a reader moving down from that parent never finds it. The parent's owner adds the link.")));
    return null;
  }

  // ---------------------------------------------------------------- status

  function statusView() {
    view.appendChild(h("h1", null, "Where each document stands"));
    view.appendChild(h("p", { class: "lede" }, "A document moves from draft, to waiting for approval, to approved, into the merge queue, and is merged. An approved revision that has not landed yet is not what the main branch says."));
    view.appendChild(h("table", null,
      h("thead", null, h("tr", null, h("th", null, "Document"), h("th", null, "Stage"), h("th", null, "Stages"), h("th", null, "What that means"))),
      h("tbody", null, DATA.documents.map((doc) => h("tr", null,
        h("td", { "data-label": "Document" }, h("a", { href: "#/read/" + doc.id }, doc.title), h("div", { class: "meta" }, doc.kind + ", revision " + doc.revision)),
        h("td", { "data-label": "Stage" }, statusBadge(doc)),
        h("td", { "data-label": "Stages" }, stageStrip(doc)),
        h("td", { "data-label": "What that means" }, doc.statusNote || (doc.status === "merged" ? "Revision " + doc.revision + " is on the main branch." : "")))))));
    return null;
  }

  // ---------------------------------------------------------------- editing

  function editView(route) {
    const key = route.args[0] + "#" + route.args[1];
    const found = passageByKey(key);
    if (!found) return notFoundView();
    const before = found.passage.text;
    view.appendChild(h("div", { class: "crumbs" }, h("a", { href: readLink(key) }, "Back to " + passageName(key))));
    view.appendChild(h("h1", null, "Suggest an edit"));
    view.appendChild(h("p", { class: "meta" }, found.doc.title + " (" + found.doc.kind + "), revision " + found.doc.revision + ", passage " + found.passage.id));
    view.appendChild(h("div", { class: "card" }, h("h3", null, "It says now"), h("p", null, before)));

    const box = h("textarea", { id: "edit-box", "aria-label": "Your wording", rows: 4 });
    box.value = before;
    const preview = h("div", { id: "edit-preview", "aria-live": "polite" });
    const submit = h("button", { class: "primary", type: "button", id: "edit-submit", disabled: true }, "Submit as a proposal");
    const examples = EXAMPLE_EDITS[key];

    view.appendChild(h("label", { for: "edit-box" }, h("h3", null, "Your wording")));
    view.appendChild(box);
    if (examples) {
      view.appendChild(h("div", { class: "choices" },
        h("button", { type: "button", id: "try-rewording", onclick: () => { box.value = examples.rewording; update(); } }, "Try an example rewording"),
        h("button", { type: "button", id: "try-meaning", onclick: () => { box.value = examples.meaning; update(); } }, "Try an example change of meaning"),
        h("button", { type: "button", onclick: () => { box.value = before; update(); } }, "Undo my changes")));
    }
    view.appendChild(preview);
    view.appendChild(h("div", { class: "choices" }, submit, h("a", { class: "button", href: readLink(key) }, "Cancel")));
    view.appendChild(h("p", { class: "meta" }, "Simulated: submitting records the proposal in this browser only. In the product it goes through the existing proposal and approval path."));

    let current = { kind: "none" };
    function update() {
      const after = box.value;
      current = classify(key, before, after);
      preview.textContent = "";
      submit.disabled = current.kind === "none";
      if (current.kind === "none") {
        preview.appendChild(h("p", { class: "meta" }, "Change the wording above to see the change, its meaning and its impact."));
        return;
      }
      preview.appendChild(h("div", { class: "card" }, h("h3", null, "The wording change"), wordDiff(before, after)));
      const meaning = h("div", { class: "card", id: "edit-meaning" }, h("h3", null, "Its meaning"));
      if (current.kind === "rewording") {
        meaning.appendChild(h("p", null, badge("merged", "Wording only", "≈"), " The passage still admits and refuses the same things. No new work follows from it."));
        meaning.appendChild(h("p", null, h("strong", null, "Who decides: "), "the Lead Product Manager handles it and reports it to you afterwards. It is not sent to you for approval."));
      } else {
        const changes = [];
        const pairs = Math.max(current.removed.length, current.added.length);
        for (let i = 0; i < pairs; i++) {
          changes.push(h("li", null, current.removed[i] && current.added[i]
            ? "\"" + current.removed[i] + "\" becomes \"" + current.added[i] + "\""
            : current.removed[i] ? "\"" + current.removed[i] + "\" is taken out" : "\"" + current.added[i] + "\" is added"));
        }
        meaning.appendChild(h("p", null, badge("waiting", "Changes the meaning", "!"), " What the passage admits or refuses changes:"));
        meaning.appendChild(h("ul", null, changes));
        if (current.kind === "owner") {
          meaning.appendChild(h("p", null, h("strong", null, "Who decides: you. "), "This changes what the goals admit or refuse, which only you decide. You will be asked one question per decision:"));
          meaning.appendChild(h("ol", null, current.questions.map((q) => h("li", null, q, " ",
            h("a", { href: "#/read/" + key.replace("#", "/") + "?chat=" + encodeURIComponent(key) + "&topic=" + encodeURIComponent("Before I decide: " + q) }, "Discuss it with the Lead Product Manager first")))));
        } else {
          meaning.appendChild(h("p", null, h("strong", null, "Who decides: "), "the owner of the " + found.doc.title + ", through the approval path. It stays inside the goals, so it is reported to you afterwards rather than sent for your approval."));
        }
      }
      preview.appendChild(meaning);
      preview.appendChild(h("div", { class: "card", id: "edit-impact" }, h("h3", null, "Its impact"), h("ul", null, impactOf(key))));
    }
    box.addEventListener("input", update);
    update();

    submit.addEventListener("click", () => {
      if (current.kind === "none") return;
      const proposals = myProposals();
      const proposal = {
        id: "my-edit-" + (proposals.length + 1),
        passage: key,
        fromRevision: found.doc.revision,
        before,
        after: box.value,
        kind: current.kind === "owner" ? "meaning" : current.kind,
        questions: current.questions || [],
        outcome: current.kind === "owner" ? "waiting-owner" : current.kind === "rewording" ? "waiting-report" : "waiting-approval",
        outcomeText: current.kind === "owner"
          ? "Waiting on you: " + current.questions.length + (current.questions.length === 1 ? " decision." : " decisions.")
          : current.kind === "rewording"
            ? "Handled by the Lead Product Manager; it will be reported to you once it lands. Nothing to build."
            : "Waiting for approval by the document's owner; reported to you afterwards.",
        at: nowIso(),
        mine: true
      };
      store.set("proposals", proposals.concat([proposal]));
      window.location.hash = "#/edits?submitted=" + proposal.id;
    });
    return null;
  }

  const OUTCOMES = {
    accepted: { label: "Accepted, not landed yet", symbol: "✓", css: "accepted" },
    refused: { label: "Refused, with a reason", symbol: "✗", css: "refused" },
    overtaken: { label: "Overtaken by another change", symbol: "↷", css: "overtaken" },
    merged: { label: "Merged", symbol: "●", css: "merged" },
    "waiting-owner": { label: "Waiting on you", symbol: "⏳", css: "waiting" },
    "waiting-approval": { label: "Waiting for approval", symbol: "⏳", css: "waiting" },
    "waiting-report": { label: "Handled, reported after it lands", symbol: "≈", css: "approved" }
  };

  function editsView(route) {
    const submitted = route.query.submitted;
    view.appendChild(h("h1", null, "What became of each edit"));
    view.appendChild(h("p", { class: "lede" }, "Every edit to a passage ends in an outcome you can see, and each one leads back to the passage and the revision it was made against."));
    if (submitted) {
      view.appendChild(h("p", { class: "notice good", id: "submitted" }, "Simulated: your edit was recorded in this browser as a proposal. Nothing was sent. It is listed first below."));
    }
    const proposals = allProposals().slice().sort((a, b) => (a.mine === b.mine ? new Date(b.at) - new Date(a.at) : a.mine ? -1 : 1));
    proposals.forEach((p) => {
      const outcome = OUTCOMES[p.outcome];
      const decided = decisions();
      const answered = (p.questions || []).map((q, i) => decided[p.id + "-q" + i]).filter(Boolean);
      view.appendChild(h("div", { class: "card", id: "edit-" + p.id },
        h("p", { class: "meta" }, p.mine ? "Your edit, " : "", timeElement(p.at)),
        h("h3", null, passageName(p.passage), " ", badge(outcome.css, outcome.label, outcome.symbol)),
        wordDiff(p.before, p.after),
        h("p", null, p.outcomeText),
        answered.length ? h("p", null, "Your answers so far: " + answered.map((a) => a.answer).join(", ") + ".") : null,
        h("p", { class: "ui" }, "Trail: ",
          passageLink(p.passage, "the passage at revision " + p.fromRevision, p.fromRevision),
          p.toRevision ? [", ", passageLink(p.passage, "the passage at revision " + p.toRevision, p.toRevision)] : "",
          ", ", passageLink(p.passage, "the passage now"),
          p.outcome === "waiting-owner" ? [", ", h("a", { href: "#/waiting" }, "your decisions")] : "")));
    });
    return null;
  }

  // ---------------------------------------------------------------- waiting

  function waitingView() {
    view.appendChild(h("h1", null, "Waiting on you"));
    view.appendChild(h("p", { class: "lede" }, "Only what waits on you is listed here: a decision about what the goals admit, or a step only a person can take. Everything else is handled by the roles and reported to you afterwards."));
    const items = waitingItems();
    if (!items.length) view.appendChild(h("p", { class: "notice good" }, "Nothing waits on you."));
    items.forEach((item) => {
      const decide = (answer) => {
        const decided = decisions();
        decided[item.id] = { answer, at: nowIso(), title: item.title };
        store.set("decisions", decided);
        render();
      };
      view.appendChild(h("div", { class: "card", id: "waiting-" + item.id },
        h("p", null, item.kind === "decision" ? badge("waiting", "Your decision", "?") : badge("waiting", "Only a person can do this", "✋"),
          " ", h("span", { class: "meta" }, "waiting since ", timeElement(item.since))),
        h("h3", null, item.title),
        h("p", null, h("strong", null, "Why it is yours: "), item.reason),
        h("p", { class: "ui" }, "From ", passageLink(item.passage), "."),
        item.kind === "decision"
          ? h("div", { class: "choices" },
            h("button", { type: "button", onclick: () => decide("yes") }, "Yes"),
            h("button", { type: "button", onclick: () => decide("no") }, "No"),
            h("a", { class: "button", href: "#/read/" + item.passage.replace("#", "/") + "?chat=" + encodeURIComponent(item.passage) + "&topic=" + encodeURIComponent("Before I decide: " + item.title) }, "Discuss it first"))
          : h("div", { class: "choices" }, h("button", { type: "button", onclick: () => decide("done") }, "I have done this"))));
    });
    const decided = decisions();
    const done = Object.keys(decided);
    if (done.length) {
      view.appendChild(h("h2", null, "Answered here"));
      view.appendChild(h("ul", null, done.map((id) => h("li", null, decided[id].title + ": " + decided[id].answer + ", ", timeElement(decided[id].at), " (simulated, nothing was sent)"))));
    }
    return null;
  }

  // ---------------------------------------------------------------- graph

  function graphView(route) {
    const key = route.args[0] + "#" + route.args[1];
    const found = passageByKey(key);
    if (!found) return notFoundView();
    const from = route.query.from && passageByKey(route.query.from) ? route.query.from : key;
    const keep = "?from=" + encodeURIComponent(from);

    view.appendChild(h("div", { class: "crumbs" }, h("a", { href: readLink(from), id: "graph-return" }, "Return to where you started: " + passageName(from))));
    view.appendChild(h("h1", null, "What " + passageName(key) + " connects to"));
    view.appendChild(h("p", { class: "card" }, "\"" + found.passage.text + "\" ", h("span", { class: "meta" }, "(in the " + branchOf(found.doc) + " branch)")));

    // Passages within two links of this one, in either direction.
    const depth = {};
    depth[key] = 0;
    let frontier = [key];
    for (let step = 1; step <= 2; step++) {
      const next = [];
      frontier.forEach((at) => {
        DATA.links.forEach((link) => {
          if (link.from === at && depth[link.to] === undefined) { depth[link.to] = step; next.push(link.to); }
          if (link.to === at && depth[link.from] === undefined) { depth[link.from] = -step; next.push(link.from); }
        });
      });
      frontier = next;
    }
    const keys = Object.keys(depth);
    const edges = DATA.links.filter((link) => depth[link.from] !== undefined && depth[link.to] !== undefined);

    // Columns by distance: what points here on the left, what this points to on the right.
    const columns = {};
    keys.forEach((k) => { (columns[depth[k]] = columns[depth[k]] || []).push(k); });
    // The gap between two columns is as wide as the widest label with room at
    // each side, so a label drawn in a gap meets no node.
    const nodeWidth = 220;
    const nodeHeight = 62;
    const rowHeight = 92;
    const labelHeight = 18;
    const gap = Math.max(0, ...edges.map((link) => link.label.length)) * 7 + 32;
    const columnWidth = nodeWidth + gap;
    const order = Object.keys(columns).map(Number).sort((a, b) => a - b);
    const tallest = Math.max(...order.map((c) => columns[c].length));
    const height = Math.max(tallest * rowHeight + 30, edges.length * labelHeight + 40, 180);
    const width = order.length * columnWidth + 40;
    const position = {};
    order.forEach((c, ci) => {
      columns[c].forEach((k, ri) => {
        const offset = (height - columns[c].length * rowHeight) / 2;
        position[k] = { x: 20 + ci * columnWidth, y: offset + ri * rowHeight + 20 };
      });
    });

    const svg = s("svg", { viewBox: "0 0 " + width + " " + height, width, height, role: "img", "aria-label": "Graph of the passages linked to " + passageName(key) + ". The list below holds the same links." });
    svg.appendChild(s("defs", null, s("marker", { id: "arrow", viewBox: "0 0 10 10", refX: 9, refY: 5, markerWidth: 7, markerHeight: 7, orient: "auto-start-reverse" }, s("path", { d: "M 0 0 L 10 5 L 0 10 z", fill: "#5a606b" }))));
    // Each label sits in one gap: the one its link crosses first from the left,
    // or, for a link inside a column, the one to that column's right.
    const inGap = {};
    edges.forEach((link) => {
      const a = position[link.from];
      const b = position[link.to];
      const forward = a.x <= b.x;
      const x1 = forward ? a.x + nodeWidth : a.x;
      const x2 = forward && a.x !== b.x ? b.x : b.x + nodeWidth;
      const y1 = a.y + nodeHeight / 2;
      const y2 = b.y + nodeHeight / 2;
      const bend = a.x === b.x ? x1 + gap / 2 : (x1 + x2) / 2;
      svg.appendChild(s("path", { class: "graph-edge" + (link.label === "conflicts with" ? " conflict" : ""), d: "M " + x1 + " " + y1 + " C " + bend + " " + y1 + ", " + bend + " " + y2 + ", " + x2 + " " + y2, "marker-end": "url(#arrow)" }));
      const left = Math.min(a.x, b.x) + nodeWidth;
      const between = Math.abs(a.x - b.x) <= columnWidth;
      (inGap[left] = inGap[left] || []).push({ label: link.label, y: between ? (y1 + y2) / 2 : (a.x < b.x ? y1 : y2) });
    });
    keys.forEach((k) => {
      const p = position[k];
      const node = passageByKey(k);
      const anchor = s("a", { href: "#/graph/" + k.replace("#", "/") + keep, class: "graph-node" + (k === key ? " focus" : "") },
        s("title", null, passageName(k)),
        s("rect", { x: p.x, y: p.y, width: nodeWidth, height: nodeHeight, rx: 6 }),
        s("text", { x: p.x + 8, y: p.y + 18 }, truncate(node.doc.title, 28)),
        s("text", { x: p.x + 8, y: p.y + 35 }, truncate("\u201c" + firstWords(node.passage.text), 32) + "\u201d"),
        s("text", { x: p.x + 8, y: p.y + 52, class: "graph-branch" }, truncate("Branch: " + branchOf(node.doc), 34)));
      svg.appendChild(anchor);
    });
    // The labels are drawn after the nodes, and each at least a line below the
    // one above it in its gap, so none lies under a node or over another.
    Object.keys(inGap).forEach((left) => {
      const labels = inGap[left].sort((a, b) => a.y - b.y);
      labels.forEach((each, at) => { each.y = Math.max(each.y, at ? labels[at - 1].y + labelHeight : labelHeight); });
      // Any pushed past the foot of the drawing move back up together.
      for (let at = labels.length - 1, foot = height - 8; at >= 0; at--, foot -= labelHeight) labels[at].y = Math.min(labels[at].y, foot);
      labels.forEach((each) => svg.appendChild(s("text", { class: "graph-label", x: Number(left) + gap / 2, y: each.y, "text-anchor": "middle" }, each.label)));
    });
    view.appendChild(h("div", { class: "graph-wrap" }, svg));
    view.appendChild(h("p", { class: "meta" }, "Choose a passage in the graph to centre on it. Dashed lines are conflicts. The same links are listed below; use Tab, or the up and down arrow keys, to move through them."));

    view.appendChild(h("h2", null, "Its links, as a list"));
    const list = h("ul", { class: "graph-list", id: "graph-list" }, edges.map((link) => h("li", null,
      h("a", { href: "#/graph/" + link.from.replace("#", "/") + keep }, passageName(link.from)),
      " ", h("strong", null, link.label), " ",
      h("a", { href: "#/graph/" + link.to.replace("#", "/") + keep }, passageName(link.to)),
      " ", h("span", { class: "meta" }, "(" + branchOf(passageByKey(link.from).doc) + " branch to " + branchOf(passageByKey(link.to).doc) + " branch)"))));
    if (!edges.length) list.appendChild(h("li", null, "Nothing is linked to this passage."));
    list.addEventListener("keydown", (event) => {
      if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
      const links = Array.from(list.querySelectorAll("a"));
      const at = links.indexOf(document.activeElement);
      const next = event.key === "ArrowDown" ? Math.min(at + 1, links.length - 1) : Math.max(at - 1, 0);
      if (links[next]) { links[next].focus(); event.preventDefault(); }
    });
    view.appendChild(list);
    view.appendChild(h("p", { class: "choices" },
      h("a", { class: "button", href: readLink(key) }, "Read " + passageName(key)),
      h("a", { class: "button primary", href: readLink(from) }, "Return to " + passageName(from))));
    return null;
  }

  function truncate(text, length) {
    return text.length > length ? text.slice(0, length - 1) + "…" : text;
  }

  // ---------------------------------------------------------------- changes

  function changesView() {
    const since = lastLooked();
    view.appendChild(h("h1", null, "Changes since you last looked"));
    view.appendChild(h("p", { class: "lede" }, "You last looked at ", timeElement(since), ". Removed words are struck through and marked [−…]; added words are underlined and marked [+…]."));
    const fresh = DATA.changes.filter((c) => new Date(c.at) > new Date(since));
    const earlier = DATA.changes.filter((c) => new Date(c.at) <= new Date(since));
    function card(change, isNew) {
      return h("div", { class: "card", id: "change-" + change.id },
        h("p", { class: "meta" }, isNew ? [badge("waiting", "New", "★"), " "] : "", timeElement(change.at)),
        h("h3", null, change.summary),
        wordDiff(change.before, change.after),
        h("h4", { class: "ui" }, "What it set in motion"),
        h("ul", null, change.setInMotion.map((line) => h("li", null, line))),
        h("p", { class: "ui" }, passageLink(change.passage, "Read " + passageName(change.passage)),
          DATA.delivery[change.passage] ? [" · ", h("a", { href: "#/delivery/" + change.passage.replace("#", "/") }, "follow its delivery")] : ""));
    }
    if (fresh.length) {
      view.appendChild(h("h2", null, fresh.length + (fresh.length === 1 ? " change" : " changes") + " since then"));
      fresh.forEach((c) => view.appendChild(card(c, true)));
      view.appendChild(h("p", null, h("button", { type: "button", id: "mark-seen", onclick: () => { store.set("lastLooked", nowIso()); render(); } }, "Mark these as seen")));
    } else {
      view.appendChild(h("p", { class: "notice good" }, "Nothing has changed since you last looked. ",
        h("button", { type: "button", onclick: () => { store.set("lastLooked", DATA.lastLooked); render(); } }, "Show the example changes again")));
    }
    if (earlier.length) {
      view.appendChild(h("details", null, h("summary", null, "Earlier changes (" + earlier.length + ")"), earlier.map((c) => card(c, false))));
    }
    return null;
  }

  // ---------------------------------------------------------------- conflicts

  function conflictsView() {
    view.appendChild(h("h1", null, "Conflicts"));
    view.appendChild(h("p", { class: "lede" }, "Three different problems, told apart: the software doing something a document forbids, two documents saying different things, and work built on intent that has since changed. What nobody knows yet is marked Unknown rather than guessed."));
    const kinds = [
      ["software", "The software breaks a document", "Something the product does disagrees with an approved passage. The fix is usually in the code."],
      ["documents", "Two documents say different things", "Both cannot be right. Somebody has to decide which one is meant."],
      ["outdated", "Work based on outdated intent", "Work started from a revision that has since changed, so it may build the old meaning."]
    ];
    kinds.forEach((kind) => {
      view.appendChild(h("h2", null, kind[1]));
      view.appendChild(h("p", { class: "meta" }, kind[2]));
      DATA.conflicts.filter((c) => c.kind === kind[0]).forEach((c) => {
        view.appendChild(h("div", { class: "card", id: "conflict-" + c.id },
          h("p", null, badge("bad", c.kindLabel, "⚠")),
          h("h3", null, c.title),
          h("p", { class: "ui" }, "Passage: ", passageLink(c.passage), c.other ? [" · against ", passageLink(c.other)] : ""),
          h("h4", { class: "ui" }, "Evidence"),
          h("ul", null, c.evidence.map((e) => h("li", null, e))),
          h("h4", { class: "ui" }, "Not known yet"),
          h("ul", null, c.unknowns.map((u) => h("li", null, badge("unknown", "Unknown", "?"), " ", u))),
          h("p", null, h("strong", null, "Next: "), c.next)));
      });
    });
    view.appendChild(h("h2", null, "Passages not checked"));
    view.appendChild(h("p", { class: "meta" }, "Listed on their own: nothing says these passages hold or fail, so they are neither conflicts nor verified."));
    DATA.notChecked.forEach((n) => {
      view.appendChild(h("div", { class: "card" },
        h("p", null, badge("unknown", "Not checked", "?"), " ", passageLink(n.passage)),
        h("p", { class: "ui" }, n.why)));
    });
    return null;
  }

  // ---------------------------------------------------------------- delivery

  function deliveryView(route) {
    const key = route.args[0] + "#" + route.args[1];
    const found = passageByKey(key);
    if (!found) return notFoundView();
    const delivery = DATA.delivery[key];
    view.appendChild(h("div", { class: "crumbs" }, passageLink(key, "Back to " + passageName(key))));
    view.appendChild(h("h1", null, "Delivering " + passageName(key)));
    if (!delivery) {
      view.appendChild(h("p", { class: "notice warn" }, badge("unknown", "Unknown", "?"), " No epic or work is recorded as delivering this passage, so whether anything delivers it is unknown."));
      return null;
    }
    const text = textAt(found.passage, delivery.revision, found.doc);
    view.appendChild(h("ol", { class: "chain" },
      h("li", null, h("strong", null, "The passage, at revision " + delivery.revision),
        h("p", null, "\"" + text + "\""),
        passageLink(key, "Read it at revision " + delivery.revision, delivery.revision)),
      h("li", null, h("strong", null, "Its epic"),
        h("p", null, delivery.epic.name + " (" + delivery.epic.id + "): " + delivery.epic.state + ".")),
      h("li", null, h("strong", null, "Its work"),
        h("table", null,
          h("thead", null, h("tr", null, h("th", null, "Work item"), h("th", null, "State"), h("th", null, "Built from"))),
          h("tbody", null, delivery.work.map((w) => h("tr", null,
            h("td", { "data-label": "Work item" }, w.name + " (" + w.id + ")"),
            h("td", { "data-label": "State" }, w.state.indexOf("unknown") === 0 ? badge("unknown", w.state, "?") : w.state, w.at ? [", ", timeElement(w.at)] : ""),
            h("td", { "data-label": "Built from" }, w.basedOn
              ? [passageLink(key, "revision " + w.basedOn, w.basedOn), " (outdated: the passage is now at revision " + found.doc.revision + ")"]
              : passageLink(key, "revision " + delivery.revision, delivery.revision))))))),
      h("li", null, h("strong", null, "What landed"),
        h("ul", null, delivery.landed.map((l) => h("li", null, l.name + ", from " + l.from + ", ", timeElement(l.at))))),
      h("li", null, h("strong", null, "How it was verified"),
        h("ul", null, delivery.verification.map((v) => h("li", null, v.name + ": ",
          v.result.indexOf("unknown") === 0 ? badge("unknown", v.result, "?") : v.result)))),
      h("li", null, h("strong", null, "Back to the passage"),
        h("p", null, passageLink(key, "The exact passage at revision " + delivery.revision, delivery.revision), " · ", passageLink(key, "the passage now")))));
    return null;
  }

  // ---------------------------------------------------------------- start

  document.getElementById("search-form").addEventListener("submit", (event) => {
    event.preventDefault();
    const query = document.getElementById("search-box").value.trim();
    window.location.hash = "#/search?q=" + encodeURIComponent(query);
  });
  window.addEventListener("hashchange", render);
  render();
}());
