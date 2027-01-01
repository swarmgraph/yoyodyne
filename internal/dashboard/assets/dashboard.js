// The page's own script: hold the token, fetch the read model with it, and
// draw the sections from what comes back, in the order the dashboard page
// design pass sets (docs/designs/dashboard-design.md, under "The main
// page"): what waits
// on the operator first, then the open epics, the summary, and the view of
// every work item, whose own script (work-items.js) is loaded before this one
// and is started, stopped and lent this page's reading and drawing from here;
// and every figure in one section only. The reports, the merge queues, the operator's interventions, and the
// MCP calls are shown only where there are any. A page served without the
// summary (services.dashboard.hide_summary) draws the rest and never asks for
// it. It is served from this origin
// because the policy allows script from nowhere else.
//
// The token lives in localStorage and nowhere else. Local storage is scoped to
// the origin — scheme, host, and port — exactly as session storage is, so two
// dashboards on two ports of 127.0.0.1 hold two tokens and neither sees the
// other's, and it is never sent anywhere on its own: this script puts it in the
// Authorization header of each fetch to this origin and nothing else reads it.
// A cookie would be the wrong place, because a cookie on 127.0.0.1 is sent to
// every port of 127.0.0.1. Unlike session storage it is shared by every tab and
// window on the same origin and outlives them, so a token entered once is used
// by a new tab, a new window, and the /backlog and /delivery pages without
// asking. A token the dashboard refuses — a mistyped one, or one replaced since
// it was entered — is removed from storage and asked for again, so a stale one
// is never kept or retried.
//
// Nothing the read model says is written into the page as markup. Every value
// goes in through textContent, so a work-item title that happens to contain a
// tag is shown as the characters it is. Nothing here sets a style either: the
// policy allows no inline style, so every look is a class the stylesheet owns.
//
// Three readings feed the page, on three clocks. The standing — the four lines
// and the capacity state — is asked for every ten seconds. The throughput —
// what landed over today and the last seven days — and the spend — the last 24
// hours, the last seven local days, and the month of days behind them — are
// each asked for once a minute, the spend because pricing every event log a
// month holds is seconds of work. The dashboard builds each of the three in the
// background on those same clocks and answers every request with the latest
// one, carrying under "snapshot" when it was taken and how old it is; the page
// says that age, and how long the reading took where that is longer than its
// interval, and marks a reading stale when it is older than two of its
// intervals and two of its last build's durations, or the dashboard's last
// build of it failed. The standing's age
// warning waits until the reading is five minutes old. While answers are slow
// or failing the page asks less often, doubling the wait up to a ceiling, and
// goes back to its ordinary clock on the first quick answer. Each section says which of its sources it is
// still waiting for, which one could not be read, and what to do about it; none
// of them ever shows a zero in place of an answer the model did not give. A
// fourth reading is taken only when asked for: one work item whole, for the
// card a reader opens on it from its row or from anywhere else the page names
// it, and again while that card is open where the item has moved; a fifth the same way: one program manager instance's current
// lane report, for the card a reader opens on it from the program managers;
// and a sixth when its listing is opened under the spend box: what the spend of
// the current week and the three before it accomplished.
//
// The words are the read model's, which the terminal prints too. Where the page
// writes words of its own, for a moment, a duration, or a value the model
// stores as a code, it takes them from page-words.js, which the shell loads
// before this script: one way of saying when, one way of saying how long, and
// one table of words for stored values, as the dashboard page design pass sets
// them.

// The standing keeps its small stale marker for routine lag; this is how old
// it must be before the page also shows an age warning. The render tests read
// this same threshold.
var standingWarningAgeSeconds = 5 * 60;

(function () {
  "use strict";

  // The address this page and its readings sit under (page-address.js).
  var root = pageAddress.root(window.location && window.location.pathname, 0);

  // Each reading's ordinary clock, the longest it backs off to, and how long
  // an answer may take before it counts as slow.
  var every = { standing: 10000, summary: 10000, throughput: 60000, spend: 60000 };
  var ceiling = { standing: 60000, summary: 60000, throughput: 180000, spend: 180000 };
  var slowAnswer = 5000;
  var storageKey = "yoyo-dashboard-token";

  var page = document.getElementById("page");
  var observedAt = document.getElementById("observed-at");
  var readAgo = document.getElementById("read-ago");
  var freshness = document.getElementById("freshness");
  var trackerReach = null;
  var problem = document.getElementById("problem");
  var remedy = document.getElementById("remedy");
  var stale = document.getElementById("stale");
  var banner = document.getElementById("banner");
  var signin = document.getElementById("signin");
  var signinNote = document.getElementById("signin-note");
  var tokenField = document.getElementById("token");
  var switchToken = document.getElementById("switch-token");

  // model is what the page has been told so far: each reading, or why it could
  // not be had. A reading once had is kept through a later failure, so a page
  // that was showing something goes on showing it, marked stale, rather than
  // going blank on one dropped poll.
  var model = {
    standing: null,
    standingError: "",
    summary: null,
    summaryError: "",
    throughput: null,
    throughputError: "",
    spend: null,
    spendError: "",
    accomplishment: null,
    accomplishmentError: ""
  };
  // delays is how long each reading waits before it is asked for again, which
  // is its ordinary clock until an answer is slow or fails. timers holds the
  // one pending ask of each, and generation tells a chain started for an
  // earlier token from the current one, so a token entered again never leaves
  // two chains asking.
  var delays = { standing: every.standing, summary: every.summary, throughput: every.throughput, spend: every.spend };
  var timers = {};
  var generation = 0;
  // summaryPeriod is the time the summary counts what landed and what it cost
  // from, as the reader last chose it, and summaryOpen which of its lines have
  // their detail open, so a reading taken since keeps them open.
  var summaryPeriod = "today";
  var summaryOpen = {};
  // summaryShown is whether the page carries the summary at all; the server
  // leaves it out where services.dashboard.hide_summary says so.
  var summaryShown = document.getElementById("summary") !== null;

  // ---- small DOM helpers -------------------------------------------------

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) {
      node.className = className;
    }
    if (text !== undefined && text !== null) {
      node.textContent = String(text);
    }
    return node;
  }

  function clear(node) {
    while (node.firstChild) {
      node.removeChild(node.firstChild);
    }
  }

  function setHidden(node, hidden) {
    if (hidden) {
      node.setAttribute("hidden", "");
    } else {
      node.removeAttribute("hidden");
    }
  }

  // ---- folding a list, and how many of its rows it shows --------------------

  // Every list on the page folds one way, the way the dashboard page design
  // pass sets (docs/designs/dashboard-design.md, under "Rules for the page"):
  // one button in its
  // heading, carrying aria-expanded, that hides or shows the list's rows and
  // opens nothing else. A list shows at most rowsOnLoad rows, and where it
  // holds more, a button under it reads "Show all N" and shows the rest; a
  // folded list that holds more still offers it, and pressing it opens the
  // list whole. folded and shownWhole are what the operator chose for each
  // list, by its key, kept only until the page is reloaded, so the page's
  // regular rereading draws every list as he left it.
  var rowsOnLoad = 10;
  var folded = {};
  var shownWhole = {};

  // foldList fills heading with the list's folding button, worded label, and
  // more with its Show all button, once list holds its rows. heading and more
  // are elements the caller placed around list; closedOnLoad is whether the
  // list is folded until the operator opens it.
  function foldList(key, heading, label, list, more, closedOnLoad) {
    var rows = Array.prototype.filter.call(list.childNodes, function (row) { return Boolean(row.tagName); });
    var button = el("button", "fold", label);
    button.setAttribute("type", "button");
    button.setAttribute("data-fold", key);
    var all = el("button", "show-all");
    all.setAttribute("type", "button");
    all.setAttribute("data-show-all", key);
    var draw = function () {
      var isFolded = Object.prototype.hasOwnProperty.call(folded, key) ? folded[key] : Boolean(closedOnLoad);
      var whole = Boolean(shownWhole[key]);
      button.setAttribute("aria-expanded", isFolded ? "false" : "true");
      setHidden(list, isFolded);
      rows.forEach(function (row, at) { setHidden(row, !whole && at >= rowsOnLoad); });
      all.textContent = whole ? "Show the first " + rowsOnLoad + " only" : "Show all " + rows.length;
      setHidden(more, rows.length <= rowsOnLoad || (isFolded && whole));
    };
    button.addEventListener("click", function () {
      folded[key] = button.getAttribute("aria-expanded") === "true";
      draw();
    });
    all.addEventListener("click", function () {
      shownWhole[key] = !shownWhole[key];
      if (shownWhole[key]) {
        folded[key] = false;
      }
      draw();
    });
    clear(heading);
    heading.appendChild(button);
    clear(more);
    more.appendChild(all);
    draw();
  }

  // foldedList is a list drawn whole by its caller: a heading of the given
  // tag and class, the list, and the line its Show all button sits on, in
  // that order, in a block of their own. rows is called with the list to fill
  // it before the folding is applied.
  function foldedList(key, headingTag, headingClass, label, listClass, rows, closedOnLoad) {
    var block = el("div", "folded-list");
    block.setAttribute("data-list", key);
    var heading = el(headingTag, headingClass);
    var list = el("ul", listClass);
    var more = el("p", "show-all-line");
    rows(list);
    block.appendChild(heading);
    block.appendChild(list);
    block.appendChild(more);
    foldList(key, heading, label, list, more, closedOnLoad);
    return block;
  }

  // foldShownList folds one of the lists the page's shell holds, drawn under
  // its id: its block, heading, and Show all line carry the same id with
  // -block, -head, and -more after it. A list with no rows hides its block.
  function foldShownList(id, label, closedOnLoad) {
    var list = document.getElementById(id);
    var block = document.getElementById(id + "-block");
    setHidden(block, list.firstChild === null);
    if (list.firstChild === null) {
      setHidden(list, false);
      return;
    }
    foldList(id, document.getElementById(id + "-head"), label, list, document.getElementById(id + "-more"), closedOnLoad);
  }

  function show(state) {
    page.setAttribute("data-state", state);
  }

  // section moves one panel between its four states. The error state carries
  // what failed and what to do; the empty state carries the sentence that says
  // there is nothing, in words, because an empty panel and a panel nobody
  // filled look the same.
  function section(id, state, text, what) {
    document.getElementById(id).setAttribute("data-state", state);
    document.getElementById(id + "-problem").textContent = state === "error" ? "Could not be read: " + (text || "") : "";
    document.getElementById(id + "-remedy").textContent = state === "error" ? (what || "") : "";
    document.getElementById(id + "-empty").textContent = state === "empty" ? (text || "") : "";
  }

  // ---- sections with nothing in them ----------------------------------------

  // foldable is every section that can leave its place while it has nothing in
  // it, in the page's order, with the reading it is drawn from (Dashboard styles,
  // rule 17). Waiting on you is not here, because its being empty is
  // news, and neither is the summary, because its period is chosen on it. The
  // sections shown only where the product has what they list hide themselves,
  // and are not named; Open epics is the exception, in epic mode with no epic
  // open. Documents being published names no reading, because the view's script
  // draws it, and hides it where a current list is empty (work-items.js).
  // listed is whether what the section shows comes from the tracker's
  // listing of open work, which can be older than the standing carrying it.
  var foldable = [
    { id: "epics", reading: "standing" },
    { id: "publishing" },
    { id: "roles", reading: "standing" },
    { id: "waiting", reading: "standing", listed: true },
    { id: "factory", reading: "standing", listed: true },
    { id: "spend", reading: "spend" },
    { id: "throughput", reading: "throughput" },
    { id: "managers", reading: "standing" }
  ];
  var emptyLine = document.getElementById("empty-sections");
  // namedOnLine is the sections the line names now, by id.
  var namedOnLine = [];

  // oldReading is when the reading named was taken, as the page says a moment,
  // where it is out of date, and "" where it is current. A reading is out of
  // date where the last ask for it failed, where the dashboard says so of it,
  // or, for what the tracker lists, where the tracker's latest listing failed.
  function oldReading(name, listed) {
    var reading = model[name];
    if (!reading) {
      return "";
    }
    var snapshot = reading.snapshot;
    if (model[name + "Error"] || (snapshot && (snapshot.stale || snapshot.failure))) {
      return moment(reading.observed_at);
    }
    var listing = listed && reading.tracker_listing;
    return listing && listing.failure ? moment(listing.taken_at) : "";
  }

  // emptySection puts a foldable section in its empty state. Its sentence is
  // read only where the section keeps its place, which is where the reading is
  // out of date, so it then says when it was read.
  function emptySection(id, text) {
    var from = foldable.filter(function (each) { return each.id === id; })[0];
    var old = oldReading(from.reading, from.listed);
    section(id, "empty", text + (old ? " That was read at " + old + " and is out of date, so it may not be so now." : ""));
  }

  // keptSections is the sections of the standing each panel draws that keep
  // their last good figures where the latest reading of them failed.
  var keptSections = {
    yours: ["needs_human"],
    waiting: ["needs_human"],
    factory: ["problems"],
    managers: ["program_managers", "role_availability"],
    epics: ["epics"],
    "work-items": ["running", "not_startable"],
    roles: ["working"],
    reports: ["reports"],
    queues: ["merge_queues"],
    spend: ["usage_windows"],
    interventions: ["owner_interventions"],
    raised: ["raised_items"],
    mcp: ["mcp_calls"],
    intake: ["intake_queries"]
  };

  // outOfDate is the sentence each named section shown from an earlier reading
  // calls for: when it was read, and why nothing newer is shown.
  function outOfDate(names) {
    var sections = (model.standing && model.standing.section_health) || {};
    return names.map(function (name) { return sections[name]; }).filter(function (health) {
      return health && health.failure && health.taken_at;
    }).map(function (health) {
      if (health.partly) {
        return "Part of " + health.what + " could not be read at " + moment(health.failed_at) + " — " + health.failure +
          " — so something new may be missing here, and anything marked as last read earlier may have changed since. All of it was last read at " + moment(health.taken_at) + ".";
      }
      return "The latest reading of " + health.what + " failed at " + moment(health.failed_at) + " — " + health.failure +
        " — so what is shown was read at " + moment(health.taken_at) + " and may be out of date.";
    });
  }

  // sayUnread lists what a section could not read, unless the sentence under
  // its heading already says it.
  function sayUnread(id, problem) {
    listProblems(id + "-problems", outOfDate(keptSections[id]).length > 0 ? [] : [problem]);
  }

  // keptProblems is each entry an earlier reading had and this one, which could
  // not read its record, does not (kept_problems).
  function keptProblems(standing, wanted) {
    return ((standing && standing.kept_problems) || []).filter(wanted);
  }

  function keptYours(problem) { return problem.group === "yours"; }
  function keptWaiting(problem) { return !!problem.listed && problem.group !== "yours"; }
  function keptOther(problem) { return problem.kind !== "blocked"; }

  function lastReadSays(at) {
    return "Last read at " + moment(at) + ". Its record could not be read since, so it may have changed or been settled.";
  }

  // keptBlock is those entries as one list of their own, open when the page
  // loads, each saying when it was read.
  function keptBlock(id, kept) {
    var block = el("div", "problem-kind kept-entries");
    var heading = el("h3", "problem-kind-heading");
    block.appendChild(heading);
    var list = el("ul", "held-list");
    kept.forEach(function (problem) {
      if (problem.listed) {
        var only = {};
        only[problem.identity] = problem;
        blockedRows(list, { key: problem.group, entries: [problem.listed] }, only);
      } else {
        var row = problemRow(problem);
        row.appendChild(el("p", "stale", lastReadSays(problem.last_read_at)));
        list.appendChild(row);
      }
    });
    block.appendChild(list);
    var more = el("p", "show-all-line");
    block.appendChild(more);
    foldList("kept:" + id, heading, "From an earlier reading: " + kept.length, list, more, false);
    return block;
  }

  // nothingWas is said in place of entries where a section could not be read
  // whole and has none, once all of it has been read: an entry the unread
  // records had then would have been kept. It is null in any other section.
  function nothingWas(id, text) {
    var health = ((model.standing || {}).section_health || {})[keptSections[id][0]] || {};
    return health.failure && health.taken_at ? el("p", "empty", text + " in what could be read, and the rest held nothing when it was last read.") : null;
  }

  // renderOutOfDate puts those sentences under the heading of each panel. The
  // element is made the first time a panel needs one.
  function renderOutOfDate() {
    Object.keys(keptSections).forEach(function (id) {
      var said = outOfDate(keptSections[id]).join(" ");
      var note = document.getElementById(id + "-out-of-date");
      if (!note && said) {
        var head = document.getElementById(id + "-heading").parentNode;
        note = el("p", "stale");
        note.setAttribute("id", id + "-out-of-date");
        note.setAttribute("role", "status");
        head.parentNode.insertBefore(note, head.nextSibling);
      }
      if (note) {
        note.textContent = said;
        setHidden(note, !said);
      }
    });
  }

  // foldEmptySections hides every section that was read and has nothing in it
  // and names them together on the one line at the foot, and shows again, in
  // its own place, each that has something. The line's words change only when
  // the sections do, so a screen reader is told a change and not every poll.
  function foldEmptySections() {
    namedOnLine = foldable.filter(function (each) {
      var node = document.getElementById(each.id);
      var empty = node.getAttribute("data-state") === "empty" && !(each.reading && oldReading(each.reading, each.listed)) &&
        outOfDate(keptSections[each.id] || []).length === 0 &&
        // Spend shows the provider usage readings whatever the spend is.
        !(each.id === "spend" && document.getElementById("usage-limits").firstChild);
      // Open epics is hidden and shown by renderEpics, by the mode.
      if (each.reading && (empty || each.id !== "epics")) {
        setHidden(node, empty);
      }
      return empty;
    }).map(function (each) { return each.id; });
    var says = namedOnLine.length === 0 ? "" : "Nothing to show in: " + namedOnLine.map(function (id) {
      return document.getElementById(id + "-heading").textContent.trim();
    }).join(", ") + ".";
    if (emptyLine.textContent !== says) {
      emptyLine.textContent = says;
    }
    setHidden(emptyLine, says === "");
  }

  // ---- keeping the keyboard's place -------------------------------------------

  // Drawing the page again removes the button the keyboard was on, and a
  // section can leave or return under it. focusHeld is taken before the page
  // is drawn, and keepFocus puts the focus after it on the same control where
  // it is still shown, else on its section's heading, and else on the line
  // that names the section now. None of it scrolls the page.
  var controlKeys = ["id", "data-fold", "data-show-all", "data-item", "data-grouping", "data-entry", "data-report", "data-decide", "data-decide-step", "data-detail"];

  function controlKey(node) {
    return controlKeys.map(function (name) { return node.getAttribute(name) || ""; }).join("\n");
  }

  // isShown is whether nothing around node hides it: a hidden attribute, or a
  // panel or pop-up that is in another of its four states.
  function isShown(node) {
    var state = "";
    for (; node && node !== page; node = node.parentNode) {
      if (node.getAttribute("hidden") !== null) {
        return false;
      }
      var within = /(?:^| )section-(loading|error|empty|ready)(?: |$)/.exec(node.className);
      if (within) {
        state = within[1];
      } else if (state && node.getAttribute("data-state")) {
        if (node.getAttribute("data-state") !== state) {
          return false;
        }
        state = "";
      }
    }
    return Boolean(node);
  }

  function sameControls(panel, key) {
    return Array.prototype.filter.call(panel.getElementsByTagName("button"), function (button) { return controlKey(button) === key; });
  }

  function focusHeld() {
    var control = document.activeElement;
    if (control === emptyLine) {
      return { line: true, named: namedOnLine };
    }
    var panel = control;
    while (panel && !(panel.tagName && panel.tagName.toLowerCase() === "section" && panel.id)) {
      panel = panel.parentNode;
    }
    if (!panel) {
      return null;
    }
    var key = controlKey(control);
    return { control: control, panel: panel, key: key, at: sameControls(panel, key).indexOf(control) };
  }

  function focusOn(node) {
    if (node.getAttribute("tabindex") === null && node.tagName.toLowerCase() !== "button") {
      node.setAttribute("tabindex", "-1");
    }
    node.focus({ preventScroll: true });
  }

  // focusTheLine is where the focus goes when what held it has left the page:
  // the line, or the first section's heading, which never leaves, where no
  // section is empty.
  function focusTheLine() {
    focusOn(emptyLine.getAttribute("hidden") === null ? emptyLine : document.getElementById("yours-heading"));
  }

  function keepFocus(held) {
    var active = document.activeElement;
    // Nothing held it, or the drawing put it somewhere itself.
    if (!held || (active && active !== document.body && active !== held.control && active.isConnected)) {
      return;
    }
    if (held.line) {
      if (emptyLine.getAttribute("hidden") !== null) {
        focusOn(document.getElementById((held.named[0] || "yours") + "-heading"));
      }
      return;
    }
    if (!isShown(held.panel)) {
      focusTheLine();
      return;
    }
    if (held.control.isConnected && isShown(held.control)) {
      return;
    }
    var same = sameControls(held.panel, held.key).filter(isShown);
    // An epic's card a link led to is no button, and is found by its id.
    var card = cardNamed.test(held.control.id) ? document.getElementById(held.control.id) : null;
    focusOn(same[held.at] || same[0] || card || document.getElementById(held.panel.id + "-heading"));
  }

  // ---- keeping the reader's place ----------------------------------------------

  // Drawing the page again changes how tall what is above the reader is.
  // placeHeld notes where the first things in the window stand, and keepPlace
  // scrolls so that the first of them still on the page stands there again. The
  // stylesheet keeps the browser from moving the page as well. At the very top
  // of the page nothing is above the reader, and the page is left there. A
  // control in use, such as the search box or a box in an open menu, is kept in
  // place before anything else, unless it is in a row, which may itself move.
  var placeTags = ["button", "h2", "h3", "h4", "li", "p", "dt", "tr"];

  function placeMarks(panel, visit) {
    var seen = {};
    placeTags.forEach(function (tag) {
      Array.prototype.forEach.call(panel.getElementsByTagName(tag), function (node) {
        var words = tag + "\n" + (controlKey(node).trim() || node.textContent);
        seen[words] = (seen[words] || 0) + 1;
        visit(node, panel.id + "\n" + words + "\n" + seen[words]);
      });
    });
  }

  function onScreen(node) {
    var box = node.getBoundingClientRect();
    return box.height > 0 && box.bottom > 0 && box.top < window.innerHeight ? box : null;
  }

  function panelsOnScreen() {
    return Array.prototype.filter.call(page.getElementsByTagName("section"), function (node) { return node.id && onScreen(node); });
  }

  // inUse is the control the keyboard is on, or the smallest named box around it
  // that is in the window, such as its menu, short of its whole section.
  function inUse() {
    var node = document.activeElement;
    if (!node || !page.contains(node) || node.closest("li, tr")) {
      return null;
    }
    while (node !== page && node.tagName !== "SECTION" && !(node.id && onScreen(node))) {
      node = node.parentNode;
    }
    return node === page || node.tagName === "SECTION" ? null : node;
  }

  function placeHeld() {
    if (!window.scrollY) {
      return null;
    }
    var marks = [];
    panelsOnScreen().forEach(function (panel) {
      placeMarks(panel, function (node, key) {
        var box = onScreen(node);
        if (box) {
          marks.push({ node: node, key: key, panel: panel, top: box.top });
        }
      });
    });
    marks.sort(function (a, b) { return Math.max(a.top, 0) - Math.max(b.top, 0); });
    var used = inUse();
    return used ? [{ node: used, top: used.getBoundingClientRect().top }].concat(marks) : marks;
  }

  function keepPlace(marks) {
    var now = {};
    (marks || []).some(function (mark) {
      var node = mark.node;
      if (!mark.key) {
        node = document.getElementById(node.id);
      } else if (!node.isConnected) {
        if (!now[mark.panel.id]) {
          now[mark.panel.id] = {};
          placeMarks(mark.panel, function (each, key) { now[mark.panel.id][key] = each; });
        }
        node = now[mark.panel.id][mark.key];
      }
      if (!node || node.getBoundingClientRect().height === 0) {
        return false;
      }
      window.scrollBy(0, node.getBoundingClientRect().top - mark.top);
      return true;
    });
  }

  // following is the section the page's address names, until every section has
  // been read or the reader moves: the page is held on it while the sections
  // above it fill.
  var following = "";
  // The sections the work items took the place of lead to them.
  var replaced = { live: "work-items", paused: "work-items", pipeline: "work-items" };
  // An epic's card, which an address can name too, is drawn only once the
  // standing is read, so its name is followed before there is a card.
  var cardNamed = /^epic-/;

  function followAddress() {
    var id = ((window.location && window.location.hash) || "").slice(1);
    id = replaced[id] || id;
    following = id && (cardNamed.test(id) || document.getElementById(id)) ? id : "";
    follow();
  }

  function follow() {
    if (!following || page.getAttribute("data-state") !== "ready") {
      return;
    }
    var named = document.getElementById(following);
    if (named) {
      named.scrollIntoView();
      if (cardNamed.test(following) && document.activeElement === document.body) {
        focusOn(named);
      }
    }
    var loading = Array.prototype.some.call(page.getElementsByTagName("section"), function (node) {
      return node.getAttribute("data-state") === "loading" && node.getAttribute("hidden") === null;
    });
    if (!loading) {
      following = "";
    }
  }

  if (window.addEventListener) {
    window.addEventListener("hashchange", followAddress);
    ["wheel", "touchmove", "pointerdown", "keydown"].forEach(function (moved) {
      window.addEventListener(moved, function () { following = ""; }, { passive: true });
    });
    followAddress();
  }

  // still draws, and leaves the reader's place and the keyboard's where they
  // were. A drawing that kept the place itself answers true.
  function still(draw) {
    var place = placeHeld();
    var held = focusHeld();
    var kept = draw() === true;
    keepFocus(held);
    if (following) {
      follow();
    } else if (!kept) {
      keepPlace(place);
    }
  }

  function listProblems(id, problems) {
    var list = document.getElementById(id);
    clear(list);
    problems.forEach(function (text) {
      if (text) {
        list.appendChild(el("li", null, "Could not be read: " + text));
      }
    });
    setHidden(list, list.firstChild === null);
  }

  // ---- the terminal's words ----------------------------------------------

  function plural(number, noun) {
    return number === 1 ? noun : noun + "s";
  }

  function count(number, noun) {
    if (number === 0) {
      return "no " + noun + "s";
    }
    return number + " " + plural(number, noun);
  }

  // duration and moment are the page's one way of saying how long and its
  // one way of saying when, both in page-words.js. duration takes a Go
  // duration, nanoseconds on the wire, and durationOfSeconds the seconds a
  // reading's snapshot sends. Every moment is said against when the standing
  // was read, which is the page's now, so "today" is the reading's day.
  function duration(nanoseconds) {
    return pageWords.duration(nanoseconds / 1e9);
  }

  function durationOfSeconds(seconds) {
    return pageWords.duration(seconds);
  }

  function money(amount) {
    return "$" + Number(amount || 0).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  }

  function moment(iso) {
    return pageWords.moment(iso, model.standing && model.standing.observed_at);
  }

  // named says whether a moment was actually named: the field is absent where
  // the model has none, and a zero time — Go's "0001-01-01" — is the other way a
  // record says there was none.
  function named(iso) {
    return Boolean(iso) && iso.indexOf("0001-") !== 0;
  }

  // buildAgainst says where a running copy's build stands against the build on
  // disk, as the read model placed it (readmodel.BuildPlace), so a copy on a
  // newer build is never called old. A copy on the build on disk says nothing.
  function buildAgainst(running, deployed) {
    if (!running.behind) {
      return "";
    }
    var disk = deployed ? " " + deployed.slice(0, 12) : "";
    switch (running.build_is) {
      case "newer":
        return ", newer than the build on disk" + disk;
      case "older":
        return ", older than the build on disk" + disk;
      default:
        return ", not the build on disk" + disk + ", and which of the two is newer could not be told";
    }
  }

  // agoSaid is how long ago something happened, in the page's one way of
  // saying a duration: a hold is read for whether it has sat for hours or for
  // weeks.
  function agoSaid(milliseconds) {
    if (milliseconds < 0) {
      return "a moment stamped ahead of this reading";
    }
    return durationOfSeconds(milliseconds / 1000) + " ago";
  }

  // A run with no process behind it is still in flight by its record, but the
  // phase is only what the dead process last wrote, so the card says it is not
  // running rather than printing that phase as work under way. One whose
  // worker's process is shown to be gone also holds no developer slot
  // (holds_no_slot), which the card says too.
  function phaseOf(run) {
    if (run.no_process) {
      return "no process behind it, recorded as " + (run.phase ? pageWords.said("phase", run.phase) : "not yet started");
    }
    if (run.resuming_integration) {
      return "approved, resuming integration";
    }
    // A developer whose turn is over and whose session is still running on
    // work it backgrounded is not the provider developing; the model says so.
    if (run.after_reply) {
      return run.after_reply;
    }
    // A run waiting to try an install step again names the step and when, as
    // the model words it.
    if (run.install) {
      return run.install;
    }
    // A run with no phase recorded is still being set up: nothing is
    // developing it yet, so it is never said as developing.
    return run.phase ? pageWords.said("phase", run.phase) : "starting, no phase recorded yet";
  }

  function spendOf(run) {
    if (run.unknown_cost) {
      return "cost unknown (" + run.unknown_cost + ")";
    }
    return (run.cost_text || money(run.cost_usd || 0)) + " so far";
  }

  function provenance(record) {
    var parts = [];
    if (record.backend) {
      parts.push(record.backend);
    }
    if (record.model) {
      parts.push(record.model);
    }
    // Project the recorded level and source, retaining the level alone for
    // records without a description.
    if (record.effort_description) {
      parts.push("effort " + record.effort_description);
    } else if (record.effort) {
      parts.push(record.effort + " effort");
    }
    if (record.account) {
      parts.push("account " + record.account);
    }
    // A run's sub-agents and the models that did its work, as the read model
    // words them.
    if (record.subagents) {
      parts.push(record.subagents);
    }
    return parts.join(" · ");
  }

  function windowNamed(reading, label) {
    var found = null;
    (reading.windows || []).forEach(function (period) {
      if (period.label === label) {
        found = period;
      }
    });
    return found;
  }

  // kindNouns is the spend report's own vocabulary for what was invoked, in the
  // words the terminal prints it in, and splitOf is a window's or a day's cost
  // laid out by them — the split the read model summed, never one added up here.
  var kindNouns = { run: "run", conversation: "conversation", review: "branch review", side: "side thread", exchange: "exchange" };

  function splitOf(kinds) {
    var split = (kinds || []).map(function (kind) {
      var noun = kindNouns[kind.kind] || kind.kind;
      return (kind.cost_text || money(kind.cost_usd)) + " on " + kind.invocations + " " + plural(kind.invocations, noun);
    });
    return split.length ? split.join(", ") : "nothing priced";
  }

  function figureRow(label, value, className) {
    var row = el("div", "figure-row" + (className ? " " + className : ""));
    row.appendChild(el("dt", null, label));
    row.appendChild(el("dd", null, value));
    return row;
  }

  // ---- the header and the banners ----------------------------------------

  // movers is the read model's own vocabulary for who each thing waiting on a
  // person is waiting on, in the model's order and the model's words: the
  // operator first, because the page is read by the operator and what is his
  // is what the figure has to say, then the roles, then the movers that are
  // not people. Each entry arrives carrying its mover; nothing here reads it
  // off the sentence beside it. A test holds this list to the model's, token
  // and wording alike.
  var movers = [
    { mover: "operator", label: "the operator's" },
    { mover: "product-manager", label: "the Lead Product Manager's" },
    { mover: "architect", label: "the architect's" },
    { mover: "development-manager", label: "the development manager's" },
    { mover: "program-manager", label: "the program manager's" },
    { mover: "developer", label: "the developer's" },
    { mover: "reviewer", label: "the reviewer's" },
    { mover: "harness", label: "the harness's" },
    { mover: "forge", label: "the forge's" },
    { mover: "provider", label: "the provider's" },
    { mover: "nobody", label: "nobody's" },
    { mover: "unnamed-role", label: "the role it names" }
  ];

  // needsHand is an entry the read model carries as a role's decision that
  // needs the operator's hand: the registry's answer names a role as its owner
  // and carries the hand. It is counted apart, as the harness's missing
  // capability, and never in the operator's figure or under its role.
  function needsHand(entry) {
    return !!(entry.ownership && entry.ownership.hand) && entry.mover !== "operator";
  }

  // The two heads under the needs-a-human line, in the terminal's words.
  var yoursToDecide = "Yours to decide";
  var needsYourHand = "A role's decision that needs your hand";

  // moverLabel is the mover's possessive, from the vocabulary above.
  function moverLabel(mover) {
    var found = null;
    movers.forEach(function (named) {
      if (named.mover === mover) {
        found = named;
      }
    });
    return found ? found.label : String(mover);
  }

  // moverRank is where a mover stands in the vocabulary's order, which is the
  // order the list of what is waiting is shown in: the operator's
  // first, because the page is his.
  function moverRank(mover) {
    var rank = movers.length;
    movers.forEach(function (named, at) {
      if (named.mover === mover) {
        rank = at;
      }
    });
    return rank;
  }

  // asksAgain says when a reading is asked for next: on its ordinary clock, or
  // later while the page is backing off from slow or failed answers.
  function asksAgain(name) {
    if (delays[name] === every[name]) {
      return name === "standing" ? "asks again every 10 seconds" : "asks again every minute";
    }
    return "asks again in " + durationOfSeconds(delays[name] / 1000) + ", less often while the dashboard answers slowly or not at all";
  }

  // takenAgo is how old a reading was when it was served, said after the
  // moment it was read, from the snapshot the dashboard sends beside it, and
  // nothing where it sent none. A reading that takes the dashboard longer to
  // read than its interval is never newer than one read of it, so how long
  // that read took is said beside the age.
  function takenAgo(reading) {
    var snapshot = reading && reading.snapshot;
    if (!snapshot || typeof snapshot.age_seconds !== "number") {
      return "";
    }
    var took = snapshot.build_seconds || 0;
    if (took > (snapshot.interval_seconds || 0)) {
      return ", " + durationOfSeconds(snapshot.age_seconds) + " ago, by a reading that took " + durationOfSeconds(took);
    }
    return ", " + durationOfSeconds(snapshot.age_seconds) + " ago";
  }

  // snapshotNote is the sentence a reading's own age calls for: the
  // dashboard's latest build of it failed, so what is shown is the one before;
  // or it is older than two of its intervals and two of the time its last
  // build took, so the building is falling behind. The standing's age warning
  // also waits for minimumAgeSeconds.
  // Nothing where neither is so.
  function snapshotNote(what, reading, minimumAgeSeconds) {
    var snapshot = reading && reading.snapshot;
    if (!snapshot) {
      return "";
    }
    var old = durationOfSeconds(snapshot.age_seconds || 0);
    if (snapshot.failure) {
      return "The dashboard's last reading of " + what + " failed — " + snapshot.failure + " — so what is shown is the reading taken " + old + " ago.";
    }
    if (snapshot.stale && (snapshot.age_seconds || 0) >= (minimumAgeSeconds || 0)) {
      var took = snapshot.build_seconds || 0;
      var rounds = took > 0 ? " intervals and two of the " + durationOfSeconds(took) + " its last reading took" : " intervals";
      return "The reading of " + what + " is " + old + " old, older than two of its " + durationOfSeconds(snapshot.interval_seconds || 0) + rounds + ": the dashboard is falling behind reading it, so what is shown may not be what the harness is doing now.";
    }
    return "";
  }

  // listedAt is when the tracker listed the open and ready work the standing
  // shows, which the dashboard asks the tracker for at most once a minute
  // however often the standing is read, and nothing where the standing does
  // not say.
  function listedAt(standing) {
    var listing = standing && standing.tracker_listing;
    if (!listing || !listing.taken_at) {
      return "";
    }
    return "open and ready work as the tracker listed it at " + moment(listing.taken_at) + "; ";
  }

  // listingNote is the sentence a failed tracker listing calls for: the open
  // and ready work shown is the last listing the tracker answered, and when
  // that was. Nothing where the latest listing did not fail.
  function listingNote(standing) {
    var listing = standing && standing.tracker_listing;
    if (!listing || !listing.failure) {
      return "";
    }
    return "The tracker's latest listing of open and ready work failed at " + moment(listing.failed_at) + " — " + listing.failure + " — so the open and ready work shown is the tracker's last good listing, taken at " + moment(listing.taken_at) + ".";
  }

  // renderTrackerReach says how the tracker's store is reached, through its
  // server or opened directly and why, in the sentence yoyo status prints. The
  // element is made the first time a standing says it.
  function renderTrackerReach(standing) {
    var reach = standing && standing.tracker_reach;
    if (!trackerReach && reach) {
      trackerReach = el("p", "tracker-reach");
      freshness.parentNode.parentNode.appendChild(trackerReach);
    }
    if (trackerReach) {
      trackerReach.textContent = reach ? reach.said : "";
    }
  }

  function renderHeader() {
    var standing = model.standing;
    renderTrackerReach(standing);
    if (standing) {
      observedAt.textContent = moment(standing.observed_at);
      observedAt.setAttribute("datetime", standing.observed_at || "");
      readAgo.textContent = takenAgo(standing);
    }
    // A poll that fails after one that succeeded marks the page stale rather
    // than blanking it, whichever of the two readings failed: the strip says
    // which, and which reading is still being shown.
    var failed = [];
    if (model.standingError && standing) {
      failed.push("the standing — " + model.standingError + " — so this is the reading from " + moment(standing.observed_at) + ", and the page " + asksAgain("standing"));
    }
    if (model.throughputError && model.throughput) {
      failed.push("the throughput — " + model.throughputError + " — so its figures are from " + moment(model.throughput.observed_at) + ", and the page " + asksAgain("throughput"));
    }
    if (model.spendError && model.spend) {
      failed.push("the spend — " + model.spendError + " — so its figures are from " + moment(model.spend.observed_at) + ", and the page " + asksAgain("spend"));
    }
    // What the answers themselves say about their age: a build the dashboard
    // could not finish, or a reading old enough to warrant a warning. A stale
    // standing younger than the warning threshold still gets the small marker.
    var behind = [];
    var snapshotStale = false;
    [["the standing", standing, standingWarningAgeSeconds], ["the throughput", model.throughput], ["the spend", model.spend]].forEach(function (pair) {
      var snapshot = pair[1] && pair[1].snapshot;
      if (snapshot && (snapshot.stale || snapshot.failure)) {
        snapshotStale = true;
      }
      var said = snapshotNote(pair[0], pair[1], pair[2]);
      if (said) {
        behind.push(said);
      }
    });
    var listingSaid = listingNote(standing);
    if (listingSaid) {
      behind.push(listingSaid);
    }
    // A reading that is behind says so in words, "this reading is out of
    // date", and why: in the strip under the header where there is a sentence
    // to say, and in the header itself where the only reason is a reading
    // building more slowly than its clock, which is too young for the strip.
    if (failed.length > 0 || behind.length > 0 || snapshotStale) {
      var sentences = [];
      if (failed.length > 0) {
        sentences.push("The last reading failed for " + failed.join("; and for ") + ".");
      }
      stale.textContent = sentences.concat(behind).join(" ");
      setHidden(stale, stale.textContent === "");
      freshness.textContent = stale.textContent === ""
        ? "this reading is out of date: the dashboard is reading it more slowly than its clock asks"
        : "this reading is out of date; why is said under the header";
      freshness.className = "freshness freshness-stale";
    } else {
      freshness.textContent = standing ? listedAt(standing) + asksAgain("standing") : "";
      freshness.className = "freshness";
      stale.textContent = "";
      setHidden(stale, true);
    }
    // One thing is printed above the sections, and only one: the same sentence
    // the terminal prints above the four lines while the harness is paused on
    // the provider's usage limit, or the provider is answering nobody, or no
    // new work is starting because pull requests are waiting for a person to
    // merge.
    if (standing && standing.paused) {
      banner.textContent = standing.paused;
      setHidden(banner, false);
    } else {
      banner.textContent = "";
      setHidden(banner, true);
    }
    renderTeamMerge(standing);
    renderTeamBranchUpdate(standing);
    renderYoursLink(standing);
    renderMode(standing);
  }

  // renderMode says in the header which mode the factory is in, in the
  // sentence `yoyo status` prints after "Mode: " (Epics.ModeSays). The open
  // epics themselves are cards in their own section (renderEpics), not in the
  // header. Where the standing says nothing of the mode, as one read before
  // anything could read the epics, the header says nothing of it either.
  function renderMode(standing) {
    var mode = document.getElementById("factory-mode");
    var says = document.getElementById("factory-mode-says");
    var epics = standing && standing.epics && standing.epics.mode_says ? standing.epics : null;
    var health = ((standing && standing.section_health) || {}).epics || {};
    var old = health.failure && health.taken_at && !health.partly;
    says.textContent = epics ? "Mode: " + epics.mode_says + (old ? "; last read at " + moment(health.taken_at) + ", and it could not be read since" : "") : "";
    setHidden(mode, !epics);
  }

  // ---- Open epics: one card for each ----------------------------------------

  // renderEpics is the section Open epics, shown only while epic mode is on:
  // one card for each open epic, in the read model's order, as the dashboard
  // design's rules on epic cards set (docs/designs/dashboard-design.md, under
  // "Rules for the page"). With no epic open it says so on one line, in the
  // read model's words. Every figure and word on a card is one of the epic's
  // own fields (readmodel.OpenEpic); nothing is taken out of status's lines.
  function renderEpics() {
    var standing = model.standing;
    var panel = document.getElementById("epics");
    var cards = document.getElementById("epic-cards");
    var counted = document.getElementById("epics-heading-count");
    clear(cards);
    counted.textContent = "";
    var epics = standing && standing.epics ? standing.epics : null;
    // The record of the epics never having been read is said here, since
    // whether epic mode is on is then not known.
    if (epics && epics.record_problem) {
      setHidden(panel, false);
      section("epics", "error", epics.record_problem, whatToDoAboutTheStanding());
      return;
    }
    setHidden(panel, !epics || epics.mode !== "epic");
    if (!epics || epics.mode !== "epic") {
      // Left in no state it was drawn in, so it is not taken for a section
      // with nothing in it, which the line at the foot would name.
      section("epics", "loading");
      return;
    }
    var open = epics.open || [];
    if (open.length === 0) {
      emptySection("epics", epics.none_open_says || "No epic you named is open.");
      return;
    }
    counted.textContent = ": " + open.length;
    open.forEach(function (epic) {
      cards.appendChild(epicCard(epic, epic.last_read_at ? "" : epics.items_problem));
    });
    section("epics", "ready");
  }

  // namedRow is a row naming one work item by its title, with its identifier
  // after it in smaller type, and what follows it.
  function namedRow(id, title, after) {
    var row = el("li", "epic-row");
    row.appendChild(el("span", "epic-row-title", title || id));
    row.appendChild(el("span", "card-id", " " + id));
    if (after) {
      row.appendChild(el("span", null, after));
    }
    return row;
  }

  // epicList is one list on a card, folded the page's one way and showing at
  // most rowsOnLoad rows before its Show all button; rows fills it.
  function epicList(key, label, className, rows) {
    return foldedList(key, "h4", "epic-list-head", label, "epic-list" + (className ? " " + className : ""), rows, false);
  }

  // epicCard is one open epic, in the order the design sets: its title with
  // its identifier, its state in words, how far its members are, the members
  // running now, what it waits on grouped by who moves it with the operator's
  // group first, its cost, and then its history under one control, closed
  // when the page loads.
  function epicCard(epic, itemsProblem) {
    var key = "epic-" + epic.work_item_id;
    // An epic whose state could not be worked out is drawn as anything that
    // could not be read.
    var tone = epic.state ? pageWords.tone("epic", epic.state) : "wrong";
    var card = el("article", "epic-card tone-" + tone +
      (epic.state === "waiting-on-the-operator" ? " edge-yours" : epic.state === "blocked-outside-the-factory" ? " edge-waits" : ""));
    card.setAttribute("id", key);
    card.setAttribute("data-epic", epic.work_item_id);
    card.setAttribute("aria-labelledby", key + "-title");
    var title = el("h3", "epic-card-title");
    title.setAttribute("id", key + "-title");
    title.appendChild(el("span", "epic-card-name", epic.title || epic.work_item_id));
    title.appendChild(el("span", "card-id", " " + epic.work_item_id));
    card.appendChild(title);
    if (named(epic.last_read_at)) {
      card.appendChild(el("p", "stale", lastReadSays(epic.last_read_at)));
    }

    // Its state, always in words: the colour and the edge only repeat them.
    var state = el("p", "epic-state");
    if (epic.state) {
      state.appendChild(pageWords.epicState(epic));
      if (epic.budget) {
        state.appendChild(el("span", null, " The next start is refused by its budget: " + epic.budget));
      }
    } else {
      state.appendChild(pageWords.epicState(epic));
      state.appendChild(el("span", null, ": " + (epic.state_problem || "the reading says no more")));
    }
    card.appendChild(state);
    if (named(epic.delivered_before)) {
      card.appendChild(el("p", "epic-note", "It was delivered at " + moment(epic.delivered_before) + " and opened again since."));
    }

    // How far its members are. Where they could not be counted the card says
    // why, and never shows a bar or a zero.
    var total = (epic.done || 0) + (epic.running || 0) + (epic.ready || 0) + (epic.waiting || 0);
    if (itemsProblem) {
      card.appendChild(el("p", "epic-uncounted", "Its members could not be counted: " + itemsProblem));
    } else if (total === 0) {
      card.appendChild(el("p", "epic-counts", "No member of it is counted."));
    } else if (!epic.open_members) {
      card.appendChild(el("p", "epic-counts epic-all-done", "Everything in it is done: " + epic.done + " of " + total + " " + plural(total, "member") + "."));
    } else {
      var progress = el("div", "epic-progress-line");
      var bar = el("progress", "epic-bar");
      bar.setAttribute("max", String(total));
      bar.setAttribute("value", String(epic.done || 0));
      bar.setAttribute("aria-label", epic.done + " of " + total + " done");
      progress.appendChild(bar);
      var parts = [epic.done + " of " + total + " done"];
      [["running", epic.running], ["ready", epic.ready], ["waiting", epic.waiting]].forEach(function (part) {
        if (part[1]) {
          parts.push(part[1] + " " + part[0]);
        }
      });
      progress.appendChild(el("span", "epic-counts", parts.join(", ")));
      card.appendChild(progress);
    }

    var running = epic.running_members || [];
    if (running.length > 0) {
      card.appendChild(epicList(key + "-running", "Running now: " + running.length, null, function (list) {
        running.forEach(function (member) {
          list.appendChild(namedRow(member.work_item_id, member.title));
        });
      }));
    }

    // What it waits on, one group for each mover, in the vocabulary's order,
    // which puts the operator's first.
    var groups = [];
    (epic.waits || []).forEach(function (wait) {
      var group = groups.filter(function (each) { return each.owner === wait.owner; })[0];
      if (!group) {
        group = { owner: wait.owner, head: wait.waiting_on || "Waiting on " + moverLabel(wait.owner) + " move", waits: [] };
        groups.push(group);
      }
      group.waits.push(wait);
    });
    groups.sort(function (a, b) { return moverRank(a.owner) - moverRank(b.owner); });
    groups.forEach(function (group) {
      card.appendChild(epicList(key + "-waits-" + group.owner, group.head + ": " + group.waits.length, group.owner === "operator" ? "epic-waits-yours" : "epic-waits", function (list) {
        group.waits.forEach(function (wait) {
          list.appendChild(el("li", "epic-row", wait.says));
        });
      }));
    });

    var cost = epicCost(epic);
    if (cost) {
      card.appendChild(cost);
    }

    var history = epicHistory(key, epic);
    if (history) {
      card.appendChild(history);
    }
    return card;
  }

  // epicCost is what the epic has cost in provider reported cost, with its
  // limit where one is set, and what could not be priced said beside it and
  // never counted as nothing. An epic that nothing was spent on and that has
  // no limit has no cost to say.
  function epicCost(epic) {
    if (epic.cost_problem) {
      return el("p", "epic-cost epic-uncounted", "What it has cost could not be read: " + epic.cost_problem);
    }
    var cost = epic.cost;
    if (!cost) {
      return null;
    }
    var said = "Cost: " + money(cost.known_usd) + " in provider reported cost";
    said += cost.budget ? ", of a limit of " + money(cost.budget.limit_usd) + "." : "; no limit is set.";
    var unknown = [];
    if (cost.unknown_runs) {
      unknown.push(count(cost.unknown_runs, "run"));
    }
    if (cost.unpriced_calls) {
      unknown.push(count(cost.unpriced_calls, "paid call"));
    }
    if (cost.unpriced_passes) {
      unknown.push(cost.unpriced_passes + (cost.unpriced_passes === 1 ? " role pass" : " role passes"));
    }
    if (unknown.length > 0) {
      said += " Not counted in it, because their cost is unknown in whole or in part: " + unknown.join(", ") + ".";
    }
    if (cost.skipped_lines) {
      said += " " + cost.skipped_lines + " " + (cost.skipped_lines === 1 ? "line" : "lines") + " of the cost log could not be read, and may belong to its paid calls.";
    }
    return el("p", "epic-cost", said);
  }

  // epicHistory is everything about the epic that is done with, under one
  // control closed when the page loads: the members taken out with your words,
  // those that joined without you and the findings that did not, how each
  // member was counted as done, and the comments left after delivery. An
  // epic with none of these has no history to fold.
  function epicHistory(key, epic) {
    var parts = [];
    var counts = [];
    var takenOut = epic.taken_out || [];
    if (takenOut.length > 0) {
      counts.push(takenOut.length + " taken out");
      parts.push(epicList(key + "-taken-out", "Taken out by you: " + takenOut.length, null, function (list) {
        takenOut.forEach(function (out) {
          list.appendChild(namedRow(out.work_item_id, out.title, ", taken out at " + moment(out.at) + ": " + out.words));
        });
      }));
    }
    var joined = epic.joined || [];
    if (joined.length > 0) {
      counts.push(joined.length + " joined without you");
      parts.push(epicList(key + "-joined", "Joined without you: " + joined.length + (epic.joined_may ? " of the " + epic.joined_may + " that may" : ""), null, function (list) {
        joined.forEach(function (piece) {
          list.appendChild(namedRow(piece.work_item_id, piece.title, ", " + piece.act + ", " + (piece.how || "joined") + " at " + moment(piece.at) + ": " + piece.reason));
        });
      }));
    }
    var findings = epic.findings || [];
    if (findings.length > 0) {
      counts.push(findings.length + " asked of you");
      parts.push(epicList(key + "-findings", "Findings that did not join, asked of you: " + findings.length, null, function (list) {
        findings.forEach(function (finding) {
          list.appendChild(el("li", "epic-row", finding.says));
        });
      }));
    }
    var landed = epic.landed_by_commit || [];
    if (landed.length > 0) {
      counts.push(landed.length + " counted done");
      parts.push(epicList(key + "-landed", "How members were counted as done: " + landed.length, null, function (list) {
        landed.forEach(function (commit) {
          list.appendChild(el("li", "epic-row", commit.says));
        });
      }));
    }
    var feedback = epic.feedback || [];
    if (feedback.length > 0) {
      counts.push(feedback.length + " left after delivery");
      parts.push(epicList(key + "-feedback", "Comments left after delivery: " + feedback.length, null, function (list) {
        feedback.forEach(function (comment) {
          list.appendChild(el("li", "epic-row", "Feedback " + comment.said));
        });
      }));
    }
    if (parts.length === 0) {
      return null;
    }
    var block = el("div", "epic-history");
    block.setAttribute("data-list", key + "-history");
    var heading = el("h4", "epic-history-head");
    var body = el("div", "epic-history-body");
    parts.forEach(function (part) {
      body.appendChild(part);
    });
    var more = el("p", "show-all-line");
    block.appendChild(heading);
    block.appendChild(body);
    block.appendChild(more);
    foldList(key + "-history", heading, "History: " + counts.join(", "), body, more, true);
    return block;
  }

  // renderYoursLink is the header's one link to what waits on the operator,
  // carrying the count the first section's heading carries. Where what waits
  // on him could not be read and nothing was read in its place, the first
  // section says so, and the link says so too rather than a zero.
  function renderYoursLink(standing) {
    var link = document.getElementById("yours-link");
    var yours = yoursGroup(standing);
    var kept = keptProblems(standing, keptYours).length;
    if (kept > 0) {
      link.textContent = "Waiting on you: " + (yours && yours.count > 0 ? yours.count + ", and " : "") + kept + " from an earlier reading";
    } else if (standing && standing.needs_human_problem && (!yours || yours.count === 0)) {
      link.textContent = "Waiting on you: could not be read";
    } else if (yours && yours.count === 0 && oldReading("standing", true)) {
      link.textContent = "Waiting on you: the last reading is out of date";
    } else {
      link.textContent = yours ? "Waiting on you: " + yours.count : "Waiting on you";
    }
    setHidden(link, !standing);
  }

  // standingProblems is what the Problems section lists: every problem but
  // what waits on a decision, which has sections of its own.
  function standingProblems(standing) {
    return (standing.problems || []).filter(function (problem) { return problem.kind !== "blocked"; });
  }

  // renderProblemsLink is the header's link to the Problems section, with how
  // many it lists. A count that could not be read, or is from a reading out of
  // date, is said so and never as none. While the section has left its place,
  // the link leads to the line that names it.
  function renderProblemsLink(standing) {
    var link = document.getElementById("problems-link");
    var number = standingProblems(standing).length;
    var kept = keptProblems(standing, keptOther).length;
    if (kept > 0) {
      link.textContent = "Problems: " + (number > 0 ? number + ", and " : "") + kept + " from an earlier reading";
    } else if (standing.problems_problem) {
      link.textContent = number === 0 ? "Problems: could not be read" : "Problems: " + number + ", and some could not be read";
    } else if (number === 0 && oldReading("standing", true)) {
      link.textContent = "Problems: the last reading is out of date";
    } else {
      link.textContent = "Problems: " + number;
    }
    link.setAttribute("href", document.getElementById("factory").getAttribute("hidden") === null ? "#factory" : "#empty-sections");
    setHidden(link, false);
  }

  // renderTeamBranchUpdate says when the target branch was last brought up to
  // date with the team's branch and any update waiting, one line each in the
  // words the terminal prints, which the model says
  // (Standing.TeamBranchUpdateSays). It is made on first need, so a project with
  // no upstream branch carries nothing for it.
  function renderTeamBranchUpdate(standing) {
    var list = document.getElementById("team-branch-update");
    var said = standing && standing.team_branch_update_says ? standing.team_branch_update_says : [];
    said = outOfDate(["team_branch_updates"]).concat(said);
    var problem = standing && standing.team_branch_update_problem ? standing.team_branch_update_problem : "";
    if (!list) {
      if (!problem && said.length === 0) {
        return;
      }
      list = el("ul", "team-merge");
      list.id = "team-branch-update";
      list.setAttribute("aria-label", "The target branch and the team's branch");
      banner.parentNode.insertBefore(list, banner.nextSibling);
    }
    clear(list);
    if (problem) {
      list.appendChild(el("li", null, problem));
    }
    said.forEach(function (sentence) {
      list.appendChild(el("li", null, sentence));
    });
    setHidden(list, list.childNodes.length === 0);
  }

  // renderTeamMerge lists the items whose change landed on the target branch and
  // waits for the team to merge it, one line each in the words the terminal
  // prints, which the model says (Standing.WaitingForTeamMergeSays). It lists
  // beside them the records not yet shared with the team's other factories, in
  // the model's words (Standing.RecordsNotSharedSays).
  function renderTeamMerge(standing) {
    var list = document.getElementById("team-merge");
    var said = standing && standing.waiting_for_team_merge_says ? standing.waiting_for_team_merge_says : [];
    var problem = standing && standing.waiting_for_team_merge_problem ? standing.waiting_for_team_merge_problem : "";
    said = outOfDate(["waiting_for_team_merge", "batch_pull_request", "records_not_shared"]).concat(said);
    if (standing && standing.batch_pull_request_problem) {
      said = said.concat([standing.batch_pull_request_problem]);
    }
    if (standing && standing.batch_pull_request_says) {
      said = said.concat(standing.batch_pull_request_says);
    }
    if (standing && standing.records_not_shared_problem) {
      said = said.concat([standing.records_not_shared_problem]);
    }
    if (standing && standing.records_not_shared_says) {
      said = said.concat([standing.records_not_shared_says]);
    }
    if (!list) {
      // Made on first need, beside the banner it follows, so a page with nothing
      // waiting for the team carries nothing for it.
      if (!problem && said.length === 0) {
        return;
      }
      list = el("ul", "team-merge");
      list.setAttribute("id", "team-merge");
      list.setAttribute("aria-label", "Waiting for the team's merge");
      banner.parentNode.insertBefore(list, banner.nextSibling);
    }
    clear(list);
    if (problem) {
      list.appendChild(el("li", null, problem));
    }
    said.forEach(function (sentence) {
      list.appendChild(el("li", null, sentence));
    });
    setHidden(list, list.childNodes.length === 0);
  }

  // ---- usage, the operator's interventions, and reports ----------------------

  // renderUsageWindows is each account's provider usage at the top of the
  // Spend section, in the sentence the model derives for it, which is the one
  // `yoyo status` prints. It is information rather than attention, so nothing
  // here is styled as a warning; a window past the threshold is said among the
  // problems instead. It is drawn whatever state the spend is in, so an idle
  // harness still shows how much of the week is spent.
  function renderUsageWindows() {
    var list = document.getElementById("usage-limits");
    clear(list);
    var usage = model.standing && model.standing.usage_windows;
    ((usage && usage.accounts) || []).forEach(function (account) {
      list.appendChild(el("li", null, account.says));
    });
    if (usage && usage.problem) {
      list.appendChild(el("li", null, "not fully read: " + usage.problem));
    }
    foldShownList("usage-limits", "Usage readings (" + list.childNodes.length + ")");
  }

  // renderInterventions is how often the operator was asked or stepped in,
  // over the last day and each of the last four weeks, in the words the model
  // derives and `yoyo status` prints under the four lines. It is information,
  // and the section is shown only where any is recorded or something behind it
  // could not be read.
  function renderInterventions() {
    var standing = model.standing;
    var list = document.getElementById("owner-interventions");
    clear(list);
    var reading = standing && standing.owner_interventions;
    var weeks = (reading && reading.weeks) || [];
    if (reading && reading.recorded) {
      [reading.day].concat(weeks).forEach(function (stretch) {
        list.appendChild(el("li", null, stretch.label + ": " + stretch.says));
      });
    }
    setHidden(document.getElementById("interventions"), !reading || (!reading.recorded && !reading.problem));
    if (reading && reading.problem && !reading.recorded) {
      section("interventions", "error", reading.problem, whatToDoAboutTheStanding());
      return;
    }
    listProblems("interventions-problems", [reading ? reading.problem : ""]);
    foldShownList("owner-interventions", "Asks, messages, and hand steps, by stretch of time");
    section("interventions", "ready");
  }

  // renderRaised is every unfinished item the operator raised on purpose, one
  // line each in the words the model derives and `yoyo status` prints under
  // the four lines. It is information rather than attention, and the section
  // is shown only where an item carries the label or the work items could not
  // be read.
  function renderRaised() {
    var standing = model.standing;
    var list = document.getElementById("raised-items");
    clear(list);
    var reading = standing && standing.raised_items;
    var items = (reading && reading.items) || [];
    items.forEach(function (item) {
      list.appendChild(el("li", null, item.says));
    });
    setHidden(document.getElementById("raised"), items.length === 0 && !(reading && reading.problem));
    if (reading && reading.problem && items.length === 0) {
      section("raised", "error", reading.problem, whatToDoAboutTheStanding());
      return;
    }
    listProblems("raised-problems", [reading ? reading.problem : ""]);
    foldShownList("raised-items", "Raised items (" + items.length + ")");
    section("raised", "ready");
  }

  // renderReports is the reports line yoyo status prints, and under it the
  // same figures for each addressee, in the words the model gives them: how
  // many wait on it, how many of those are critical, and whether a recurring
  // pass reads them; then the reports themselves, in the read model's groups,
  // whose entries are in kept_reports where the reports are an earlier reading's.
  // The section is shown only where a report stands unhandled, as the
  // terminal prints the line only then, or where the reports could not be
  // read.
  function renderReports() {
    var standing = model.standing;
    var list = document.getElementById("unhandled-reports");
    clear(list);
    if (standing && standing.reports_says) {
      list.appendChild(el("li", null, "Reports: " + standing.reports_says));
      ((standing.reports && standing.reports.addressees) || []).forEach(function (addressee) {
        list.appendChild(el("li", null, addressee.says));
      });
    }
    foldShownList("unhandled-reports", "Reports, and who each waits on");
    var groups = document.getElementById("report-groups");
    clear(groups);
    var reportGroups = (standing && standing.report_groups) || [];
    if (reportGroups.length > 0) {
      groups.appendChild(renderReportGroups(reportGroups, (standing.problems || []).concat(standing.kept_reports || [])));
    }
    var problem = standing ? standing.reports_problem : "";
    setHidden(document.getElementById("reports"), list.firstChild === null && reportGroups.length === 0 && !problem);
    if (problem && list.firstChild === null && reportGroups.length === 0) {
      section("reports", "error", problem, whatToDoAboutTheStanding());
      return;
    }
    listProblems("reports-problems", [problem]);
    section("reports", "ready");
  }

  // ---- the spend -----------------------------------------------------------

  // The box at the top of the page: the last twenty-four hours, reckoned from
  // this reading rather than from midnight, and the last seven local days,
  // each split by kind, with the count of unpriced records beside a cost that
  // is therefore a floor. Its label opens the listing of the month behind it.
  // Every figure is the read model's; nothing is added up here.
  function spendWindowColumn(period) {
    var column = el("div", "window");
    column.appendChild(el("h3", "window-label", period.label));
    column.appendChild(el("p", "window-span", period.rolling ? "rolling, from " + moment(period.since) : "from " + period.since_day + ", local days"));
    var figures = el("dl", "figures");
    figures.appendChild(figureRow("Cost", (period.floor ? "at least " : "") + (period.cost_text || money(period.cost_usd)) + " from " + count(period.invocations, "invocation"), "figure-cost"));
    figures.appendChild(figureRow("Of which", splitOf(period.kinds)));
    if (period.unpriced) {
      figures.appendChild(figureRow("Not priced", count(period.unpriced, "exchange record") + " could not be read, so the cost is at least this much", "figure-unreadable"));
    }
    // The spend ledger's calls by kind of cost, in the read model's own words:
    // reported, estimated, the comparison at API prices that is not money
    // spent, and the share whose cost is unknown. They are never added together.
    if (period.cost_kinds_text) {
      figures.appendChild(figureRow("By kind", period.cost_kinds_text, "figure-kinds"));
    }
    column.appendChild(figures);
    return column;
  }

  // Nothing spent is a sentence rather than a column of zeroes, and it says
  // how far the log reaches, because nothing spent in a month and a log that
  // does not go back a month are different answers. The box and the listing
  // behind it both say it, so both read it from here.
  function spentNothing(spend) {
    return spend.unpriced === 0 && (!spend.undated || spend.undated.invocations === 0) &&
      (spend.days || []).every(function (day) { return day.invocations === 0; });
  }

  function nothingSpent(spend) {
    return spend.reaches
      ? "Nothing was spent in the last 30 days; the oldest priced record here is from " + spend.reaches + "."
      : "Nothing is recorded as spent: no run, conversation, branch review, side thread, or exchange here has a priced record.";
  }

  function renderSpend() {
    var spend = model.spend;
    renderUsageWindows();
    if (!spend) {
      section("spend", model.spendError ? "error" : "loading", model.spendError, whatToDoAboutTheSpend());
      return;
    }
    if (spend.problem) {
      section("spend", "error", spend.problem, whatToDoAboutTheSpend());
      return;
    }
    if (spentNothing(spend)) {
      emptySection("spend", nothingSpent(spend));
      return;
    }
    var staleFigures = document.getElementById("spend-stale");
    staleFigures.textContent = model.spendError
      ? "The last reading failed — " + model.spendError + " — so these are the figures from " + moment(spend.observed_at) + ". The page " + asksAgain("spend") + "."
      : snapshotNote("the spend", spend);
    setHidden(staleFigures, staleFigures.textContent === "");
    var windows = document.getElementById("spend-windows");
    clear(windows);
    (spend.windows || []).forEach(function (period) {
      windows.appendChild(spendWindowColumn(period));
    });
    var label = document.getElementById("spend-open");
    clear(label);
    label.appendChild(groupingOpener("spend:days", "spend-label", "Every day for the past 30 days"));
    label.appendChild(el("span", null, " "));
    label.appendChild(groupingOpener("accomplished", "spend-label", "What the spend accomplished, by role and by week"));
    section("spend", "ready");
  }

  // ---- what is under way, above the work items, and the roles at work --------

  function turnCard(turn) {
    var card = el("li", "card card-turn tone-working");
    var head = el("div", "card-head");
    head.appendChild(el("span", "card-kind", "conversation"));
    head.appendChild(pageWords.stateWord("a turn in flight", "working"));
    card.appendChild(head);
    card.appendChild(el("h3", "card-title", turn.agent));
    var meta = el("p", "card-meta");
    meta.appendChild(el("span", "item-id", turn.role));
    meta.appendChild(el("span", "sep", " · "));
    meta.appendChild(el("span", "elapsed", "for " + duration(turn.elapsed) + " after " + count(turn.turns, "recorded turn")));
    card.appendChild(meta);
    var where = provenance(turn);
    if (where) {
      card.appendChild(el("p", "card-provenance", where));
    }
    return card;
  }

  // sentence is a phrase from the read model said as a sentence of its own:
  // capitalised, with a full stop.
  function sentence(phrase) {
    return phrase.charAt(0).toUpperCase() + phrase.slice(1) + ".";
  }

  // renderUnderWay is the line above the work items: the read model's sentence
  // for what is under way while no developer works, how many developer slots
  // are taken and what the developers in them do, and that the harness is
  // choosing nothing, where it is. The free slots, what each prefers, and why
  // they take nothing are folded under it.
  function renderUnderWay() {
    var standing = model.standing;
    var unread = Boolean(standing.running_problem);
    var said = [];
    if (!unread && standing.no_developer_says) {
      said.push(standing.no_developer_says + ".");
    }
    if (!unread && standing.running_says) {
      said.push(sentence(standing.running_says));
    }
    var stalled = standing.not_startable_problem ? [] : (standing.not_startable || []).filter(function (item) { return item.kind === "stalled"; });
    if (stalled.length > 0) {
      said.push("The harness is choosing nothing: " + stalled[0].reason.replace(/\.$/, "") + ".");
    }
    listProblems("work-items-problems", [standing.running_problem, standing.not_startable_problem]);
    var line = document.getElementById("under-way");
    line.textContent = said.join(" ");
    setHidden(line, said.length === 0);

    // The developer slots with no run in them, each with what it prefers, so
    // a slot standing idle is still in view with what it would pull first. A
    // slot with a run in it is said on the card of the run's item.
    var idle = unread ? [] : (standing.developer_slots || []).filter(function (slot) { return !slot.run_id && !slot.work_item_id; });
    var slots = document.getElementById("slots-idle");
    clear(slots);
    idle.forEach(function (slot) { slots.appendChild(el("li", "slot-idle", sentence(slot.says))); });
    foldShownList("slots-idle", "Free developer slots (" + idle.length + "), and what each prefers", true);
    // Why the free slots take nothing, where every ready item has a reason on
    // record: the read model's sentence, which no list counts or shortens, and
    // each item's reason in a list of its own under it.
    var freeSlots = standing.running_problem ? null : standing.free_slots;
    var waits = document.getElementById("slots-wait");
    waits.textContent = freeSlots ? sentence(freeSlots.says) : "";
    setHidden(waits, !freeSlots);
    var waitItems = document.getElementById("slots-wait-items");
    clear(waitItems);
    var held = (freeSlots && freeSlots.items) || [];
    held.forEach(function (item) {
      waitItems.appendChild(el("li", "slot-idle", itemName(item.work_item_id, item.title) + ": " + item.wait_reason));
    });
    foldShownList("slots-wait-items", "What each ready item waits for (" + held.length + ")", true);
    // In epic mode, free slots with nothing in the named epics ready to start
    // are said as that, in the read model's words, with what each epic waits
    // on. The read model says whether that is a problem: it is where a member
    // waits on a step the role owing it was woken for until its passes ran
    // out, and that wait carries the sentence saying so.
    var forEpics = document.getElementById("slots-for-epics");
    clear(forEpics);
    var epicSlots = standing.running_problem ? null : standing.empty_slots_for_epics;
    if (epicSlots) {
      forEpics.appendChild(el("li", "slot-idle", epicSlots.says.charAt(0).toUpperCase() + epicSlots.says.slice(1)));
      (epicSlots.waits || []).forEach(function (wait) {
        var said = "In " + wait.epic + ": " + wait.says;
        if (wait.not_taken) {
          said = said.replace(/\.$/, "") + ". " + wait.not_taken.line;
        }
        forEpics.appendChild(el("li", "slot-idle", said));
      });
    }
    foldShownList("slots-for-epics", "Why the free developer slots take nothing in epic mode", true);
  }

  // renderRoles is Roles at work: each conversation with a turn in flight. No
  // work item stands for one, so none is a row of the view above it.
  function renderRoles() {
    var standing = model.standing;
    if (standing.working_problem) {
      section("roles", "error", standing.working_problem, whatToDoAboutTheStanding());
      return;
    }
    var working = standing.working || [];
    if (working.length === 0) {
      emptySection("roles", "No conversation has a turn in flight.");
      return;
    }
    var turns = document.getElementById("turns");
    clear(turns);
    working.forEach(function (turn) { turns.appendChild(turnCard(turn)); });
    foldShownList("turns", "Turns in flight (" + working.length + ")");
    section("roles", "ready");
  }

  // ---- what finished ------------------------------------------------------

  function windowColumn(period) {
    var column = el("div", "window");
    column.appendChild(el("h3", "window-label", period.label));
    column.appendChild(el("p", "window-span", period.days === 1 ? "since midnight, local time" : "from " + period.since + ", local days"));
    var figures = el("dl", "figures");
    var landed = figureRow("Landed", count(period.landed, "run") + " reached the target branch", period.landed > 0 ? "figure-landed" : null);
    appendListOpener(landed.childNodes[1], period.days === 1 ? "landed:today" : "landed:week", String(period.landed), "stage-list");
    figures.appendChild(landed);
    var endings = [];
    if (period.succeeded) { endings.push(period.succeeded + " succeeded without promoting"); }
    // What the run ended as, and not a wait: a run that stopped five days ago
    // may since have been decided, re-run, or landed, so the held pile and the
    // attention line are where a current wait and its mover are said.
    if (period.stopped) { endings.push(period.stopped + " stopped on a blocker"); }
    if (period.cancelled) { endings.push(period.cancelled + " cancelled"); }
    if (period.timed_out) { endings.push(period.timed_out + " timed out"); }
    if (period.failed) { endings.push(period.failed + " failed"); }
    figures.appendChild(figureRow("Other endings", endings.length ? endings.join(", ") : "none"));
    var causes = period.stops_by_cause || {};
    var byCause = Object.keys(causes).sort().map(function (cause) { return cause + ": " + causes[cause]; });
    figures.appendChild(figureRow("Stops by cause", byCause.length ? byCause.join(", ") : "none"));
    figures.appendChild(figureRow("Started", count(period.started, "run")));
    column.appendChild(figures);
    return column;
  }

  function renderThroughput() {
    var throughput = model.throughput;
    if (!throughput) {
      section("throughput", model.throughputError ? "error" : "loading", model.throughputError, whatToDoAboutTheThroughput());
      return;
    }
    if (throughput.runs_problem) {
      section("throughput", "error", throughput.runs_problem, whatToDoAboutTheThroughput());
      return;
    }
    var week = windowNamed(throughput, "last 7 days");
    // A run record that would not read may be of a run in these days, so
    // nothing ran is said only where every record was read.
    var quiet = week && (throughput.unreadable_runs || []).length === 0 &&
      week.started === 0 && week.landed === 0 && week.succeeded === 0 && week.stopped === 0 && week.cancelled === 0 && week.timed_out === 0 && week.failed === 0;
    if (quiet) {
      emptySection("throughput", "Nothing ran in the last 7 days, from " + week.since + ".");
      return;
    }
    // A run record that would not read is counted in no window, and is named
    // here so the counts are read as short by that run rather than whole.
    listProblems("throughput-problems", [throughput.runs_problem].concat((throughput.unreadable_runs || []).map(function (run) {
      return "the run record " + run.run_id + (run.path ? " (" + run.path + ")" : "") + ", so it is counted in no window: " + run.reason;
    })));
    var staleFigures = document.getElementById("throughput-stale");
    staleFigures.textContent = model.throughputError
      ? "The last reading failed — " + model.throughputError + " — so these are the figures from " + moment(throughput.observed_at) + ". The page " + asksAgain("throughput") + "."
      : snapshotNote("the throughput", throughput);
    setHidden(staleFigures, staleFigures.textContent === "");
    var windows = document.getElementById("windows");
    clear(windows);
    (throughput.windows || []).forEach(function (period) {
      windows.appendChild(windowColumn(period));
    });
    section("throughput", "ready");
  }

  // ---- the program managers ------------------------------------------------

  // missedPassSays is an instance's missed pass as `yoyo status` says it on the
  // instance's line: what the read model calls the miss, when, who ends it,
  // and the record's account of the cause. The time is the reader's own
  // clock with its zone named, where the terminal prints UTC.
  function missedPassSays(miss) {
    return miss.what + " at " + moment(miss.at) + " — " + moverLabel(miss.waiting_on) + " — " + miss.says;
  }

  // managerWhy is what follows an instance's status word, as `yoyo status`
  // says it: why it is stale, how many open asks of its own block it, how
  // many of its report's blockers the record does not bear out, and the pass
  // it missed since its last completed one. Both halves are said where both
  // hold, because stale outranks blocked in the word; a missed pass is said
  // under any word, because it is the stall before the instance reads stale.
  // The report card leaves the miss out of its status line, because it gives
  // the miss a field of its own.
  function managerWhy(instance, withoutMiss) {
    var parts = [];
    if (instance.stale) {
      parts.push(instance.stale_says);
    }
    var blockers = instance.blockers || [];
    if (blockers.length > 0) {
      parts.push("blocked on " + count(blockers.length, "open ask") + " (" + blockers.map(function (blocker) { return blocker.cites; }).join(", ") + ")");
    }
    var blockedOnAHuman = instance.blocked_on_a_human || [];
    if (blockedOnAHuman.length > 0) {
      parts.push("blocked on a human for " + count(blockedOnAHuman.length, "thing"));
    }
    var claims = instance.claims || [];
    if (claims.length > 0) {
      parts.push(count(claims.length, "blocker") + " its report names that the record does not bear out");
    }
    if (instance.missed_pass && !withoutMiss) {
      parts.push(missedPassSays(instance.missed_pass));
    }
    return parts.join("; ");
  }

  // The three lists a lane report opens with, one line per entry, each naming
  // its item by what it is. They are structured in the model, so a report
  // written as one paragraph still shows them as lists.
  // namedOr is the read model's name for an item where the reading carried
  // one, and what the record says of it otherwise.
  function namedOr(id, otherwise) {
    var named = itemName(id, "");
    return named && named !== id ? named : otherwise;
  }

  function laneEntrySays(entry) {
    var about = entry.item ? namedOr(entry.item, entry.title ? "\u201c" + entry.title + "\u201d (" + entry.item + ")" : entry.item) : entry.record;
    return about + " — " + entry.what + (entry.to ? ", to " + entry.to : "") + ", " + moment(entry.at);
  }

  function humanBlockSays(block) {
    var about = block.item ? namedOr(block.item, block.title ? "\u201c" + block.title + "\u201d (" + block.item + ")" : block.item) + ": " : "";
    return about + block.what + " — " + block.reason_says + "; since " + moment(block.since) + "; cleared when the act is recorded on " + block.cites +
      (block.unresolved ? " (" + block.unresolved + ")" : "");
  }

  function openingLists(instance) {
    return [
      { label: "Completed", lines: (instance.completed || []).map(laneEntrySays), none: "none in the last 24 hours" },
      { label: "Handed off", lines: (instance.handed_off || []).map(laneEntrySays), none: "none in the last 24 hours" },
      { label: "Blocked on a human", lines: (instance.blocked_on_a_human || []).map(humanBlockSays), none: "none" }
    ];
  }

  function figureList(label, lines, none) {
    var row = el("div", "figure-row");
    row.appendChild(el("dt", null, label));
    var body = el("dd");
    if (lines.length === 0) {
      body.textContent = none;
    } else {
      var list = el("ul", "card-run-facts");
      lines.forEach(function (text) { list.appendChild(el("li", null, text)); });
      body.appendChild(list);
    }
    row.appendChild(body);
    return row;
  }

  // managerWaitsOnYou is whether a blocked instance waits on the operator, by
  // who the read model says moves each thing it waits on: "only" where nothing
  // else holds it, "also" where something else does too, and "" where nothing
  // is the operator's or the instance's status is another. An open ask is never
  // the operator's.
  function managerWaitsOnYou(instance) {
    var blocks = instance.blocked_on_a_human || [];
    var yours = blocks.filter(function (block) { return block.mover === "operator"; });
    if (instance.status !== "blocked" || yours.length === 0) {
      return "";
    }
    return yours.length === blocks.length && (instance.blockers || []).length === 0 ? "only" : "also";
  }

  function managerTone(instance) {
    return managerWaitsOnYou(instance) ? "wrong" : pageWords.tone("manager", instance.status);
  }

  function managerBadge(instance) {
    return pageWords.stateWord(pageWords.said("manager", instance.status), managerTone(instance));
  }

  function managerRow(instance) {
    var row = el("li", "held manager tone-" + managerTone(instance) +
      (managerWaitsOnYou(instance) === "only" ? " edge-yours" : instance.status === "blocked" ? " edge-waits" : ""));
    var head = el("div", "held-head");
    head.appendChild(el("span", "held-kind", "program manager"));
    head.appendChild(managerBadge(instance));
    row.appendChild(head);
    row.appendChild(el("h3", "held-title", instance.agent));
    if (named(instance.last_read_at)) {
      row.appendChild(el("p", "stale", lastReadSays(instance.last_read_at)));
    }
    var facts = el("dl", "held-facts");
    openingLists(instance).forEach(function (named) {
      facts.appendChild(figureList(named.label, named.lines, named.none));
    });
    facts.appendChild(figureRow("Lane", instance.lane || "no lane configured"));
    var why = managerWhy(instance);
    if (why) {
      facts.appendChild(figureRow("Why", why));
    }
    facts.appendChild(figureRow("Last pass", named(instance.last_completed_pass_at) ? "completed " + moment(instance.last_completed_pass_at) : "none has completed"));
    facts.appendChild(figureRow("Report", named(instance.report_written_at) ? "written " + moment(instance.report_written_at) : "none written yet"));
    var requests = instance.restart_requests || [];
    if (requests.length > 0) {
      facts.appendChild(figureRow("Restarts", count(requests.length, "restart request") + " open, answered by the supervisor's next maintenance pass"));
    }
    row.appendChild(facts);
    var open = el("p", "manager-open");
    open.appendChild(reportOpener(instance.agent, "Open " + instance.agent + "'s current report"));
    row.appendChild(open);
    return row;
  }

  function renderManagers() {
    var standing = model.standing;
    if (!standing) {
      section("managers", model.standingError ? "error" : "loading", model.standingError, whatToDoAboutTheStanding());
      return;
    }
    var instances = standing.program_managers || [];
    // Each management role that is unavailable, in the sentence the model
    // derives for it, which names since when and why; roles that are
    // available are not listed.
    var unavailable = (standing.role_availability || []).filter(function (role) {
      return role.unavailable;
    });
    var away = document.getElementById("managers-unavailable");
    clear(away);
    unavailable.forEach(function (role) {
      away.appendChild(el("li", null, role.says + (named(role.last_read_at) ? " " + lastReadSays(role.last_read_at) : "")));
    });
    foldShownList("managers-unavailable", "Management roles unavailable (" + unavailable.length + ")");
    if (instances.length === 0 && unavailable.length === 0 && standing.program_managers_problem) {
      section("managers", "error", standing.program_managers_problem, whatToDoAboutTheStanding());
      return;
    }
    if (instances.length === 0 && unavailable.length === 0 && !standing.role_availability_problem) {
      emptySection("managers", "No instance of the program manager role is configured, and none has a restart request open.");
      return;
    }
    listProblems("managers-problems", [outOfDate(["program_managers"]).length > 0 ? "" : standing.program_managers_problem,
      outOfDate(["role_availability"]).length > 0 ? "" : standing.role_availability_problem]);
    var list = document.getElementById("managers-list");
    clear(list);
    instances.forEach(function (instance) {
      list.appendChild(managerRow(instance));
    });
    foldShownList("managers-list", "Instances (" + instances.length + ")");
    section("managers", "ready");
  }

  // queueProblem is the problem the read model marked on a queued change: whose
  // it is to move, and why where it is the operator's; the stop that repeats,
  // where that is the problem, since when in the reader's zone; and what it
  // waits on. Each is the read model's answer.
  function queueProblem(overdue) {
    var said = "Problem, " + moverLabel(overdue.mover) + " to move";
    if (overdue.owner_reason) {
      said += ", because it takes " + overdue.owner_reason;
    }
    said += ": ";
    if (overdue.stopped_passes) {
      said += "stopped the queue the same way on " + overdue.stopped_passes + " passes in a row since " + moment(overdue.since) +
        "; it stops because " + overdue.stopped_because + "; ";
    }
    return said + "waiting on " + overdue.waiting_on;
  }

  // The merge queues are shown only where the product has one: a product
  // that has never admitted a change to a queue, and a standing not read yet,
  // show no panel for them at all, so the page is what it was before queues
  // existed. Each entry's state is the read model's own words for it.
  function renderQueues() {
    var standing = model.standing;
    var node = document.getElementById("queues");
    var queues = (standing && standing.merge_queues) || [];
    var problem = standing && standing.merge_queues_problem;
    setHidden(node, queues.length === 0 && !problem);
    if (queues.length === 0) {
      if (problem) {
        section("queues", "error", problem, whatToDoAboutTheStanding());
      }
      return;
    }
    listProblems("queues-problems", [problem]);
    var list = document.getElementById("queues-list");
    clear(list);
    queues.forEach(function (queue) {
      var row = el("li", "held");
      // The heading's counts are the read model's words: how many wait to land and
      // how many left the queue, a change handed back among the second.
      var title = el("h3", "held-title");
      row.appendChild(title);
      if (queue.refusal) {
        row.appendChild(el("p", "held-reason", "Not in use: " + queue.refusal.requirement + " What would let it be used: " + queue.refusal.step + "."));
      }
      if (queue.last_pass && queue.last_pass.says) {
        row.appendChild(el("p", "held-reason", "Last pass: " + queue.last_pass_label + " \u2014 " + queue.last_pass.says));
      }
      if (queue.first_rule) {
        row.appendChild(el("p", "held-reason", "First in the queue's order (" + queue.first_rule + "): " + queue.first_why));
      }
      if (queue.figures && (queue.figures.candidates > 0 || queue.figures.splits > 0)) {
        row.appendChild(el("p", "held-reason", "Figures: " + queue.figures.says));
      }
      var entries = el("ul", "held-list");
      (queue.entries || []).forEach(function (entry) {
        var said = entry.place + ". " + namedOr(entry.work_item_id, entry.title ? entry.title + " (" + entry.work_item_id + ")" : entry.work_item_id) + " \u2014 " + entry.label + ", in " + entry.mode_label + " \u2014 " + entry.why;
        // What the queue is doing with the entry now and since when, in the
        // reader's zone, and the problem the read model marked on it, if any.
        if (entry.step) {
          said += ". Now: " + entry.step + ", since " + (entry.step_since ? moment(entry.step_since) : "a moment no record keeps");
        }
        var item = el("li", "held-reason", said);
        // The entry's place in the queue's order and what put it there, in
        // the words the read model wrote for every surface.
        if (entry.in_order && entry.in_order.says) {
          item.appendChild(el("p", "held-reason", "In the queue's order: " + entry.in_order.says));
        }
        // Every change the entry's candidate carries, and the split of a
        // failed candidate it is in a part of, in the read model's words.
        if (entry.carries_says) {
          item.appendChild(el("p", "held-reason", "Its candidate carries " + entry.carries_says));
        }
        if (entry.split && entry.split.says) {
          item.appendChild(el("p", "held-reason", "Split: " + entry.split.says));
        }
        // GitHub's required checks on the candidate: the wait for GitHub to
        // start them apart from the time they ran, in the read model's words.
        if (entry.github_checks && entry.github_checks.says) {
          item.appendChild(el("p", "held-reason", "GitHub's checks: " + entry.github_checks.says));
        }
        if (entry.overdue) {
          item.appendChild(el("p", "held-reason", queueProblem(entry.overdue)));
        }
        entries.appendChild(item);
      });
      row.appendChild(entries);
      var more = el("p", "show-all-line");
      row.appendChild(more);
      foldList("queue:" + queue.target_branch, title, "Merge queue for " + queue.target_branch + ": " + queue.counts_says, entries, more);
      list.appendChild(row);
    });
    section("queues", "ready");
  }

  // The MCP calls are shown only where the product has made some, as the
  // merge queues are: a product that declares no MCP server shows no panel.
  // Each tool is named with how its calls ended, in the read model's counts;
  // nothing a call sent or returned is in the standing, so nothing of it can
  // be drawn here.
  function mcpOutcomes(counts) {
    var parts = [];
    if (counts.performed) { parts.push(counts.performed + " made"); }
    if (counts.refused) { parts.push(counts.refused + " refused"); }
    if (counts.failed) { parts.push(counts.failed + " failed"); }
    if (counts.unknown) { parts.push(counts.unknown + " outcome not known"); }
    return parts.join(", ");
  }

  function renderMCP() {
    var standing = model.standing;
    var node = document.getElementById("mcp");
    var calls = standing && standing.mcp_calls;
    var problem = standing && standing.mcp_calls_problem;
    setHidden(node, !calls && !problem);
    if (!calls) {
      if (problem) {
        section("mcp", "error", problem, whatToDoAboutTheStanding());
      }
      return;
    }
    listProblems("mcp-problems", [calls.unreadable ? calls.unreadable + " line(s) of the MCP call record" : ""]);
    var list = document.getElementById("mcp-list");
    clear(list);
    var head = el("li", "held");
    var title = el("h3", "held-title");
    head.appendChild(title);
    var tools = el("ul", "held-list");
    (calls.tools || []).forEach(function (tool) {
      tools.appendChild(el("li", "held-reason", tool.tool + " (" + tool.class + "): " + mcpOutcomes(tool)));
    });
    if (calls.not_on_list) {
      tools.appendChild(el("li", "held-reason", "asked for a tool not on the caller's list: " + calls.not_on_list + " refused"));
    }
    head.appendChild(tools);
    var more = el("p", "show-all-line");
    head.appendChild(more);
    foldList("mcp-tools", title, calls.calls === 0
      ? "No MCP calls in the last 24 hours; " + calls.recorded + " in the record"
      : calls.calls + " MCP call(s) in the last 24 hours: " + mcpOutcomes(calls), tools, more);
    if (calls.unknown_acts) {
      head.appendChild(el("p", "held-reason", calls.unknown_acts + " act call(s) in the record may or may not have happened; check each before it is asked again, with yoyo mcp calls --unknown at your terminal."));
    }
    list.appendChild(head);
    section("mcp", "ready");
  }

  // The intake queries are shown only where one has run, as the MCP calls
  // are. Each query is one row: its name and the line the read model writes
  // for it, the same words `yoyo status` prints, shown as they stand. The
  // standing carries no message's text, sender or link, so none of it can be
  // drawn here.
  function intakeQuerySays(query) {
    return query.query + ": " + (query.says || "");
  }

  function renderIntake() {
    var standing = model.standing;
    var node = document.getElementById("intake");
    var intake = standing && standing.intake_queries;
    var problem = standing && standing.intake_queries_problem;
    setHidden(node, !intake && !problem);
    if (!intake) {
      if (problem) {
        section("intake", "error", problem, whatToDoAboutTheStanding());
      }
      return;
    }
    listProblems("intake-problems", [intake.unreadable ? intake.unreadable + " line(s) of the intake record" : ""]);
    var list = document.getElementById("intake-list");
    clear(list);
    var head = el("li", "held");
    var title = el("h3", "held-title");
    head.appendChild(title);
    var queries = el("ul", "held-list");
    (intake.queries || []).forEach(function (query) {
      queries.appendChild(el("li", "held-reason", intakeQuerySays(query)));
    });
    head.appendChild(queries);
    var more = el("p", "show-all-line");
    head.appendChild(more);
    foldList("intake-queries", title, "Intake queries: " + (intake.queries || []).length, queries, more);
    list.appendChild(head);
    section("intake", "ready");
  }

  // ---- the problems: not working, stalled, slowed, and cleanup -------------

  // problemKinds is the read model's kinds of problem, in the order the
  // section lists them, each headed by its words from the table of words for
  // stored values (page-words.js) and introduced by the line the dashboard
  // page design pass gives it. A test holds this list to the model's. The
  // blocked kind is drawn in its groups, in Waiting on you and Waiting on a
  // decision, and never in Problems. Cleanup after finished work comes last,
  // in a group that opens closed, and is never counted as stalled.
  var problemKinds = [
    { kind: "broken", heading: kindHeading("broken"), says: "a part of the harness is down, a task keeps failing, or a record cannot be read" },
    { kind: "stalled", heading: kindHeading("stalled"), says: "work that should be moving and is not" },
    { kind: "blocked", heading: kindHeading("blocked"), says: "work waiting on a decision somebody has not made yet" },
    { kind: "degraded", heading: kindHeading("degraded"), says: "work running slower or limited, including work held until the AI provider has capacity" },
    { kind: "leftover", heading: kindHeading("leftover"), says: "on closed items, or cleanups handed to the development manager; none of it counts as stalled", closed: true }
  ];

  // kindHeading is a problem kind's words with a capital, as a heading.
  function kindHeading(kind) {
    var words = pageWords.said("problem", kind);
    return words.charAt(0).toUpperCase() + words.slice(1);
  }

  // problemCostSays is what one problem has cost, every figure the record does
  // not hold said as not recorded rather than left out or shown as nothing.
  function problemCostSays(cost) {
    var parts = [];
    if (cost.runs) {
      parts.push(count(cost.runs, "run") + " spent on it");
    }
    if (cost.waiting) {
      parts.push(cost.waiting + " waiting behind it");
    }
    parts.push(cost.stood_seconds !== undefined && cost.stood_seconds !== null ? "stood " + durationOfSeconds(cost.stood_seconds) : "how long it has stood is not recorded");
    parts.push("money " + (cost.money || "not recorded"));
    return parts.join("; ");
  }

  function problemSinceSays(problem) {
    if (!named(problem.since)) {
      return "not recorded";
    }
    return moment(problem.since) + (named(problem.latest) ? "; latest " + moment(problem.latest) : "");
  }

  // problemRow is one problem as a row. report, where given, is the state a
  // report not yet handled is said to be in, and its colour, in place of the
  // problem's kind, as one is never said to be blocked. onYou says the row is
  // in the operator's own group, whose every entry waits on a step of the
  // operator's even where the decision is a role's.
  function problemRow(problem, report, onYou) {
    var entry = problem.entry;
    var yours = entry.mover === "operator" && !entry.no_step;
    // What waits on the operator is red with a double edge; a report or a
    // decision waiting on a role has a dotted one.
    var tone = onYou || yours ? "wrong" : report ? report.tone : pageWords.tone("problem", problem.kind);
    var row = el("li", "held problem problem-" + (report ? "report" : problem.kind) + " tone-" + tone +
      (onYou || yours ? " edge-yours" : report || problem.kind === "blocked" ? " edge-waits" : ""));
    var head = el("div", "held-head");
    head.appendChild(el("span", "held-kind", entry.label));
    var kindSays = pageWords.said("problem", problem.kind);
    head.appendChild(pageWords.stateWord(report ? report.says : (yours ? kindSays + ", yours" : kindSays), tone));
    row.appendChild(head);
    row.appendChild(el("h3", "held-title", saidWhat(entry)));
    var facts = el("dl", "held-facts");
    facts.appendChild(figureRow("Since", problemSinceSays(problem)));
    facts.appendChild(figureRow("Covers", String(problem.count)));
    facts.appendChild(figureRow("Cost so far", problemCostSays(problem.cost || {})));
    facts.appendChild(figureRow("Who acts next", saidWhose(entry)));
    // A wait the project's own setting makes has no fix to admit: the read
    // model's hand says what change to the setting stops it instead.
    var settingHand = entry.ownership && entry.ownership.hand && entry.ownership.hand.setting ? entry.ownership.hand : null;
    var fix = el("div", "figure-row");
    fix.appendChild(el("dt", null, settingHand ? "What stops the wait" : "Fixed by"));
    var fixedBy = el("dd");
    if (settingHand) {
      fixedBy.textContent = settingHand.ends;
    } else if (problem.fixed_by) {
      fixedBy.appendChild(itemOpener(problem.fixed_by, problem.fixed_by_says || itemName(problem.fixed_by, "")));
    } else {
      fixedBy.textContent = "none admitted yet";
    }
    fix.appendChild(fixedBy);
    facts.appendChild(fix);
    row.appendChild(facts);
    if (problem.leftover) {
      row.appendChild(el("p", "held-reason", problem.leftover));
    }
    if (problem.no_step) {
      row.appendChild(el("p", "held-reason", problem.no_step + "."));
    }
    if (problem.not_woken) {
      row.appendChild(el("p", "held-reason", problem.not_woken + "."));
    }
    if (named(problem.next_try)) {
      row.appendChild(el("p", "held-reason", "Next tried after " + moment(problem.next_try) + ", unless its run or item changes first."));
    }
    return row;
  }

  // ---- the Blocked list, in the read model's groups --------------------------

  // The read model puts every blocked entry in one group (blocked_groups), and
  // the page draws the groups as it is given them, grouping nothing itself
  // (docs/designs/dashboard-design.md, under "The Blocked list in groups").
  // The operator's group is the first
  // section, Waiting on you, open when the page loads; every other group is in
  // Waiting on a decision, folds by the one button in its heading, and is
  // folded when the page loads, still showing its name and count. A group the
  // operator opens or folds stays so across the page's rereading until the
  // page is reloaded, as every list does.

  function stepList(step) {
    var list = el("ul", "blocked-step");
    pageWords.stepLines(step).forEach(function (line) {
      var item = el("li", "held-reason");
      if (line.command) {
        item.appendChild(el("span", null, (line.lead || "Type") + " "));
        item.appendChild(el("code", "blocked-command", line.command));
        if (line.says) {
          item.appendChild(el("span", null, ": " + line.says));
        }
      } else {
        item.textContent = line.says;
      }
      list.appendChild(item);
    });
    return list;
  }

  // decisionControls are the decisions window's own controls for one entry
  // of the operator's: each opens the window on that decision at its step,
  // where the act is taken and recorded as it is from the window's list. A
  // question is answered rather than approved or declined.
  // Where the decision has left the window's list, nothing is offered.
  function decisionControls(key) {
    var controls = el("div", "blocked-decide");
    var listed = waitingDecisions().filter(function (decision) { return decisionKey(decision) === key; })[0];
    if (!listed) {
      return controls;
    }
    var acts = listed.kind === "concern"
      ? [{ form: "", step: "answer", text: "Answer it" }, { form: "ask", text: "Ask about it first" }]
      : [{ form: "", text: "Approve" }, { form: "decline", text: "Decline" }, { form: "ask", text: "Ask about it first" }];
    acts.forEach(function (act) {
      var button = opener("data-decide", key, el("button", "detail-toggle", act.text));
      button.setAttribute("data-decide-step", act.step || act.form || "approve");
      button.addEventListener("click", function () {
        decideShown = key;
        showDecide({ element: button, kind: "data-decide", key: key }, act.form);
      });
      controls.appendChild(button);
    });
    return controls;
  }

  // yoursGroup is the Blocked list's group of what the operator can move now,
  // or null where the reading carries none.
  function yoursGroup(standing) {
    var found = null;
    ((standing && standing.blocked_groups) || []).forEach(function (group) {
      if (group.key === "yours") {
        found = group;
      }
    });
    return found;
  }

  // blockedRows fills list with one row for each entry of a group, each with
  // what it waits on, the operator's step, and his decision's buttons where
  // the entry carries them.
  function blockedRows(list, group, byIdentity) {
    (group.entries || []).forEach(function (entry) {
      var problem = byIdentity[entry.identity];
      if (!problem) {
        return;
      }
      var row = problemRow(problem, null, group.key === "yours");
      if (named(problem.last_read_at)) {
        row.appendChild(el("p", "stale", lastReadSays(problem.last_read_at)));
      }
      if (entry.waits_on) {
        var waits = el("p", "held-reason", "Waits on ");
        waits.appendChild(itemOpener(entry.waits_on, itemName(entry.waits_on, "")));
        waits.appendChild(el("span", null, ", which is not finished."));
        row.appendChild(waits);
      }
      if (entry.step) {
        row.appendChild(stepList(entry.step));
      }
      if (entry.decision) {
        row.appendChild(decisionControls(entry.decision));
      }
      if (entry.no_step) {
        row.appendChild(el("p", "held-reason", entry.no_step));
      }
      if (entry.not_woken) {
        row.appendChild(el("p", "held-reason", entry.not_woken));
      }
      list.appendChild(row);
    });
  }

  // blockedGroup is one group as a folded list in a block of its own, worded
  // label, and folded on load where closed says so.
  function blockedGroup(group, byIdentity, label, closed) {
    var block = el("div", "blocked-group blocked-group-" + group.key.replace(/[^a-z0-9-]/g, "-") + (group.key === "yours" ? " blocked-yours" : ""));
    block.setAttribute("data-blocked-group", group.key);
    var heading = el("h3", "problem-kind-heading");
    block.appendChild(heading);
    var list = el("ul", "held-list");
    blockedRows(list, group, byIdentity);
    block.appendChild(list);
    var more = el("p", "show-all-line");
    block.appendChild(more);
    foldList("blocked:" + group.key, heading, label, list, more, closed);
    return block;
  }

  function problemsByIdentity(standing) {
    var byIdentity = {};
    (standing.problems || []).forEach(function (problem) { byIdentity[problem.identity] = problem; });
    return byIdentity;
  }

  // renderYours is the first section: the Blocked list's group of what the
  // operator can move now, whole, each entry with its step and, for a
  // decision this page can take, its buttons. Its heading carries the count,
  // which is the one the header's link says. Where his decisions wait, one
  // button opens the decisions window on them in turn. With nothing waiting
  // on him it is one line.
  function renderYours() {
    var standing = model.standing;
    var counted = document.getElementById("yours-heading-count");
    if (!standing) {
      counted.textContent = "";
      section("yours", model.standingError ? "error" : "loading", model.standingError, whatToDoAboutTheStanding());
      return;
    }
    var yours = yoursGroup(standing);
    var decide = document.getElementById("yours-decide");
    clear(decide);
    var list = document.getElementById("yours-list");
    clear(list);
    // What waits on the operator that could not be read, with nothing read
    // in its place, is said as that and never as nothing waiting.
    var kept = keptProblems(standing, keptYours);
    var nothing = nothingWas("yours", "Nothing waits on you");
    if (standing.needs_human_problem && (!yours || yours.count === 0) && kept.length === 0 && !nothing) {
      counted.textContent = "";
      section("yours", "error", standing.needs_human_problem, whatToDoAboutTheStanding());
      return;
    }
    // Nothing waiting is said only of a current reading: an older one says
    // when it was read, and gives no count of zero.
    var old = oldReading("standing", true);
    counted.textContent = yours && (yours.count > 0 || !(old || kept.length > 0 || standing.needs_human_problem)) ? ": " + yours.count : "";
    // The window says why where the decisions could not be read, so the
    // button is offered then too.
    if (waitingDecisions().length > 0 || standing.operator_decisions_problem) {
      var button = opener("data-decide", "list", el("button", "grouping-open", "Read each decision whole and decide, one at a time"));
      button.addEventListener("click", function () { showDecide({ element: button, kind: "data-decide", key: "list" }); });
      decide.appendChild(button);
    }
    if (standing.operator_decisions_problem) {
      decide.appendChild(el("span", "detail", (decide.firstChild ? " " : "") + "Your decisions were not fully read: " + standing.operator_decisions_problem));
    }
    setHidden(decide, decide.firstChild === null);
    sayUnread("yours", standing.needs_human_problem);
    if ((!yours || yours.count === 0) && kept.length === 0 && decide.firstChild === null && !standing.needs_human_problem) {
      section("yours", "empty", old
        ? "Nothing waited on you at " + old + ", when this was last read. That reading is out of date, so something may wait on you now."
        : "Nothing waits on you.");
      return;
    }
    if (yours && yours.count > 0) {
      list.appendChild(blockedGroup(yours, problemsByIdentity(standing), "Each with the step you can take", false));
    }
    if (kept.length > 0) {
      list.appendChild(keptBlock("yours", kept));
    } else if ((!yours || yours.count === 0) && nothing) {
      list.appendChild(nothing);
    }
    section("yours", "ready");
  }

  // renderWaiting is the Blocked list's other groups, in the read model's
  // order: each role, other work, faults in the harness, and work outside the
  // open epics, less the entries the read model says are on a work item's own
  // row (on_item_row), which that item's card shows whole. Under them one button lists everything waiting on anybody,
  // each by what it is and whom it waits on.
  function renderWaiting() {
    var standing = model.standing;
    if (!standing) {
      section("waiting", model.standingError ? "error" : "loading", model.standingError, whatToDoAboutTheStanding());
      return;
    }
    var shown = document.getElementById("waiting-groups");
    clear(shown);
    var groups = (standing.blocked_groups || []).filter(function (group) { return group.key !== "yours"; }).map(function (group) {
      var entries = (group.entries || []).filter(function (entry) { return !entry.on_item_row; });
      return { key: group.key, name: group.name, says: group.says, count: entries.length, entries: entries };
    }).filter(function (group) { return group.count > 0; });
    var kept = keptProblems(standing, keptWaiting);
    var nothing = nothingWas("waiting", "Nothing but work items waits on a decision, on other work, or on the harness");
    if (standing.needs_human_problem && groups.length === 0 && kept.length === 0 && !nothing) {
      section("waiting", "error", standing.needs_human_problem, whatToDoAboutTheStanding());
      return;
    }
    var everything = standing.needs_human_problem ? "—" : String((standing.needs_human || []).filter(function (entry) { return !entry.outside_epics; }).length);
    if (groups.length === 0 && kept.length === 0 && everything === "0") {
      emptySection("waiting", "Nothing but work items waits on a decision, on other work, or on the harness.");
      return;
    }
    sayUnread("waiting", standing.needs_human_problem);
    var byIdentity = problemsByIdentity(standing);
    groups.forEach(function (group) {
      shown.appendChild(blockedGroup(group, byIdentity, group.name + ": " + group.count + (group.says ? ". " + group.says : ""), true));
    });
    if (kept.length > 0) {
      shown.appendChild(keptBlock("waiting", kept));
    } else if (groups.length === 0) {
      shown.appendChild(nothing || el("p", "empty", "Nothing but work items waits on a decision, on other work, or on the harness."));
    }
    var all = el("p", "waiting-all", "Everything waiting on anybody, by whom it waits on:");
    appendListOpener(all, "attention", everything, "stage-list");
    if (all.childNodes.length > 1) {
      shown.appendChild(all);
    }
    section("waiting", "ready");
  }

  // renderReportGroups is the reports not yet handled, in their own section
  // and never inside the Blocked list, in the read model's groups
  // (report_groups). A report is never said to be blocked: each row reads as a
  // report not yet handled, a critical one marked so in words, and the list
  // has its own count. The list and every group in it are folded when the
  // page loads.
  function renderReportGroups(groups, problems) {
    var byIdentity = {};
    problems.forEach(function (problem) { byIdentity[problem.identity] = problem; });
    var counted = 0;
    var outside = 0;
    groups.forEach(function (group) {
      if (group.counted) {
        counted += group.count;
      } else {
        outside += group.count;
      }
    });
    var section = el("div", "problem-kind problem-kind-reports");
    var whole = el("div", "report-groups");
    whole.setAttribute("data-report-groups", "");
    var head = el("h3", "problem-kind-heading");
    whole.appendChild(head);
    var all = el("ul", "report-group-list");
    whole.appendChild(all);
    groups.forEach(function (group) {
      var details = el("li", "report-group report-group-" + group.key.replace(/[^a-z0-9-]/g, "-"));
      details.setAttribute("data-report-group", group.key);
      var heading = el("h4", "problem-kind-heading");
      details.appendChild(heading);
      var list = el("ul", "held-list");
      (group.entries || []).forEach(function (entry) {
        var problem = byIdentity[entry.identity];
        if (!problem) {
          return;
        }
        list.appendChild(entry.critical
          ? problemRow(problem, { says: "critical report not yet handled", tone: "wrong" })
          : problemRow(problem, { says: "report not yet handled", tone: "waiting" }));
      });
      details.appendChild(list);
      var more = el("p", "show-all-line");
      details.appendChild(more);
      foldList("report:" + group.key, heading, group.name + ": " + group.count + (group.says ? ". " + group.says : ""), list, more, true);
      all.appendChild(details);
    });
    var allMore = el("p", "show-all-line");
    whole.appendChild(allMore);
    foldList("reports", head, "Reports not yet handled: " + counted + (outside ? ", not counting " + outside + " outside the open epics" : ""), all, allMore, true);
    section.appendChild(whole);
    return section;
  }

  // renderFactory is the problems that are not waiting on a decision: what is
  // broken, stalled, or degraded, and the leftovers of finished work. The
  // blocked ones are the first section and Waiting on a decision, and the
  // reports not yet handled their own section.
  function renderFactory() {
    var standing = model.standing;
    if (!standing) {
      section("factory", model.standingError ? "error" : "loading", model.standingError, whatToDoAboutTheStanding());
      return;
    }
    var problems = standingProblems(standing);
    var kept = keptProblems(standing, keptOther);
    var nothing = nothingWas("factory", "Nothing is down, stalled, or slowed");
    if (problems.length === 0 && standing.problems_problem && kept.length === 0 && !nothing) {
      section("factory", "error", standing.problems_problem, whatToDoAboutTheStanding());
      return;
    }
    if (problems.length === 0 && kept.length === 0 && !standing.problems_problem) {
      emptySection("factory", "Nothing is down, stalled, or slowed, and no work is held on provider capacity.");
      return;
    }
    sayUnread("factory", standing.problems_problem);
    var kinds = document.getElementById("factory-kinds");
    clear(kinds);
    problemKinds.forEach(function (named) {
      var ofKind = problems.filter(function (problem) { return problem.kind === named.kind; });
      if (ofKind.length === 0) {
        return;
      }
      // A kind that opens folded still carries its count in its heading, so
      // the number is read without opening it.
      var group = el("div", "problem-kind problem-kind-" + named.kind);
      var heading = el("h3", "problem-kind-heading");
      group.appendChild(heading);
      var list = el("ul", "held-list");
      ofKind.forEach(function (problem) { list.appendChild(problemRow(problem)); });
      group.appendChild(list);
      var more = el("p", "show-all-line");
      group.appendChild(more);
      foldList("problems:" + named.kind, heading, named.heading + " (" + ofKind.length + "): " + named.says, list, more, named.closed);
      kinds.appendChild(group);
    });
    if (kept.length > 0) {
      kinds.appendChild(keptBlock("factory", kept));
    } else if (problems.length === 0 && nothing) {
      kinds.appendChild(nothing);
    }
    section("factory", "ready");
  }

  // ---- the pop-ups: a grouping's items, and one item's card -------------------

  // Two pop-ups, each a dialog over the page with the four states a section
  // has. The grouping lists what is behind one figure — the work that landed
  // in What finished, by title, the days behind the spend, or the entries
  // waiting on anybody, each by what it is and who it is waiting on —
  // drawn from the readings the page already holds and drawn again on every
  // poll while it is open, so it stays as live as the figure it was opened
  // from. The card is one thing whole: a work item, read from /api/items/<id>
  // when it is opened and not before, because it costs a tracker command; or
  // one entry of the attention line, drawn from the standing in hand — an
  // amendment with its proposed change and its reason in full, a run that owes
  // a step, an item a conversation carries — and drawn again on every poll, so
  // an entry settled since the card was opened says so. A card opens over a
  // grouping, and each closes on its button, on its backdrop, or on Escape,
  // putting focus back where it was.
  //
  // Nothing here reads the tracker or the amendment store: the card is the read
  // model's projection of the item or the entry, served by the same process
  // behind the same token. And nothing here acts: every button opens or closes
  // a pop-up and does nothing else.

  var groupingPopup = document.getElementById("grouping");
  var cardPopup = document.getElementById("card");
  // openGrouping is the key of the grouping that is open, or null; openCard is
  // the id of the item whose card is open, and openEntry the key of the
  // attention entry whose card is open — at most one of the two, or neither.
  // Each pop-up remembers what opened it, to give focus back to: the element,
  // and the key it carries, because every poll clears and redraws the
  // sections, so by the time a pop-up closes the element that opened it may be
  // gone from the page and what stands in its place is the element now
  // carrying the same key.
  var openGrouping = null;
  var openCard = null;
  var openEntry = null;
  var openers = { grouping: null, card: null, report: null, decide: null };
  // openersByKey is every opener on the page by the key it opens, newest last,
  // kept only while it is on the page: what close() gives focus back to when
  // the opener it remembered has been redrawn.
  var openersByKey = {};

  // panelOf is the id of the section node is in.
  function panelOf(node) {
    for (; node && node !== page; node = node.parentNode) {
      if (node.tagName && node.tagName.toLowerCase() === "section") {
        return node.id;
      }
    }
    return "";
  }

  function opener(kind, key, button) {
    var name = kind + "=" + key;
    openersByKey[name] = (openersByKey[name] || []).filter(function (each) { return each.isConnected; });
    openersByKey[name].push(button);
    button.setAttribute("type", "button");
    button.setAttribute(kind, key);
    return button;
  }

  // itemName is one work item as the read model names it, in the operator's
  // form — "(P1, reliability) Retry the merge (ex-7)" — with its priority and
  // labels as the tracker held them when the reading was made. The page
  // assembles no name of its own: where the reading named none, it shows the
  // title the record carried, or the id.
  function itemName(id, title) {
    var names = [model.standing && model.standing.work_item_names, model.throughput && model.throughput.work_item_names];
    for (var i = 0; i < names.length; i++) {
      if (names[i] && names[i][id]) {
        return names[i][id];
      }
    }
    return title || id;
  }

  function itemOpener(id, text, className) {
    var button = opener("data-item", id, el("button", "item-open" + (className ? " " + className : ""), text));
    button.addEventListener("click", function () { showCard(id, { element: button, kind: "data-item", key: id }); });
    return button;
  }

  // appendListOpener puts under a figure the one button that opens the list of
  // the items behind it, worded "List the N items". A figure that could not
  // be read, or is still being read, has no N, and its button reads "List the
  // items": the list says why. A figure with nothing in it offers no list. A
  // heading, a label, or a folding control never opens one.
  function appendListOpener(parent, key, figure, className) {
    var counted = /^[0-9]+$/.test(String(figure));
    if (!key || (counted && Number(figure) === 0) || (!counted && figure !== "—" && figure !== "…")) {
      return;
    }
    var text = !counted ? "List the items" : "List the " + figure + (Number(figure) === 1 ? " item" : " items");
    parent.appendChild(el("span", null, " "));
    parent.appendChild(groupingOpener(key, className, text));
  }

  function groupingOpener(key, className, text) {
    var button = opener("data-grouping", key, el("button", "grouping-open" + (className ? " " + className : ""), text));
    button.addEventListener("click", function () { showGrouping(key, { element: button, kind: "data-grouping", key: key }); });
    return button;
  }

  // entryKey names one entry of the attention line so a card can be opened on
  // it and found again on the next poll: its kind and the id of the record it
  // is about, or, for the two kinds about a set rather than a record, which
  // set — held work is one entry per wait, and the report pile is one.
  // saidWhat and saidWhose are an attention entry's two sentences as a person
  // reads them: with every work item beside its title, where the read model
  // could say one, and the derived sentence otherwise.
  function saidWhat(entry) {
    return entry.said_what || entry.what;
  }

  function saidWhose(entry) {
    return entry.said_whose || entry.whose;
  }

  function entryKey(entry) {
    if (entry.kind === "held-work") {
      // A wait on the architect's design is one entry per item, so its key
      // names the item; the other waits are one entry each.
      return entry.kind + ":" + (entry.held_work ? entry.held_work.awaiting : "") + (entry.id ? ":" + entry.id : "");
    }
    return entry.kind + ":" + (entry.id || "");
  }

  function entryOpener(key, text, className) {
    var button = opener("data-entry", key, el("button", "item-open" + (className ? " " + className : ""), text));
    button.addEventListener("click", function () { showEntry(key, { element: button, kind: "data-entry", key: key }); });
    return button;
  }

  function open(popup) {
    setHidden(popup, false);
  }

  // close hides a pop-up and gives focus back to what opened it — the very
  // element where it is still shown, and otherwise the element now carrying
  // the key it carried, drawn by a poll since. Where neither is, its section
  // has nothing in it any more, and the focus goes to the line naming it.
  function close(popup, which) {
    setHidden(popup, true);
    var back = openers[which];
    openers[which] = null;
    if (!back) {
      return;
    }
    var shown = [back.element].concat(openersByKey[back.kind + "=" + back.key] || []).filter(function (each) {
      return each.isConnected && isShown(each);
    });
    // An item is named in more than one section: the one it was opened from
    // is preferred.
    var target = shown.filter(function (each) { return panelOf(each) === back.panel; })[0] || shown[0];
    if (target) {
      target.focus();
    } else {
      focusTheLine();
    }
  }

  // ---- the grouping pop-up

  // groupingOf is what one grouping key lists, from the readings in hand: its
  // title and a note saying what the list is, and either the items — each with
  // the word the page had for it — or why there are none to list. The keys
  // are `spend:days` and `accomplished`, from Spend, `landed:today` or
  // `landed:week` for what landed in What finished, and `attention` for
  // everything waiting on anybody, opened from Waiting on a decision, which
  // lists the entries of the attention line rather than work items.
  function groupingOf(key) {
    var standing = model.standing;
    var parts = key.split(":");
    var kind = parts[0];
    var which = parts[1];
    if (kind === "landed") {
      return landedGrouping(which);
    }
    if (kind === "spend") {
      return spendGrouping();
    }
    if (kind === "accomplished") {
      return accomplishedGrouping();
    }
    if (!standing) {
      return { title: "What is waiting, and on whom", note: "", state: model.standingError ? "error" : "loading", problem: model.standingError, remedy: whatToDoAboutTheStanding() };
    }
    if (kind === "attention") {
      return attentionGrouping(standing);
    }
    return listing(key, "", "the page asked for a grouping it does not have", "", "", []);
  }

  // notedAge is a listing's note, with when its figures were read and why
  // nothing newer is shown where the reading behind it is old.
  function notedAge(note, what, reading) {
    var said = snapshotNote(what, reading);
    if (!said) {
      return note;
    }
    return (note ? note + ". " : "") + said + " It was read at " + moment(reading.snapshot.taken_at) + ".";
  }

  function landedGrouping(which) {
    var throughput = model.throughput;
    var label = which === "week" ? "last 7 days" : "today";
    var title = "Landed " + label;
    if (!throughput) {
      return { title: title, note: "", state: model.throughputError ? "error" : "loading", waiting: "Reading what the runs came to…", problem: model.throughputError, remedy: whatToDoAboutTheThroughput() };
    }
    var period = windowNamed(throughput, label);
    return listing(title, notedAge(period ? (which === "week" ? "runs whose work reached the target branch from " + period.since + ", local days, newest first" : "runs whose work reached the target branch since midnight, local time, newest first") : "", "the throughput", throughput),
      throughput.runs_problem, whatToDoAboutTheThroughput(), "No run landed its work " + label + ".",
      (period && period.landed_items ? period.landed_items : []).map(function (run) { return { id: run.work_item_id, title: run.title, detail: "landed " + moment(run.landed_at) }; }));
  }

  // spendGrouping lists what each of the last thirty local days cost, newest
  // first, with the by-kind split the read model summed beside each. A day no
  // priced record goes back to says so rather than reading as a day nothing was
  // spent on, because only one of those is zero. Two lines follow
  // the days where there is anything to say: the spend whose moment could not
  // be read, which is counted in every window of the box and on no day here,
  // and the records that could not be priced at all, which make every figure
  // above a floor. Nothing in the list opens anything — a day is not a record
  // this page can show more of.
  function spendGrouping() {
    var spend = model.spend;
    var title = "Spend by day";
    var note = "one line per local day for the past 30 days, newest first, priced from the spend log";
    if (!spend) {
      return { title: title, note: note, state: model.spendError ? "error" : "loading", waiting: "Pricing the last thirty days…", problem: model.spendError, remedy: whatToDoAboutTheSpend() };
    }
    note = notedAge(note, "the spend", spend);
    if (!spend.problem && spentNothing(spend)) {
      return listing(title, note, "", "", nothingSpent(spend), []);
    }
    var lines = (spend.days || []).map(function (day) {
      var detail = "no priced record reaches this far back";
      if (day.reached) {
        detail = day.invocations === 0
          ? "nothing spent"
          : (day.cost_text || money(day.cost_usd)) + " from " + count(day.invocations, "invocation") + " — " + splitOf(day.kinds);
      }
      return { day: day.day, title: day.day, detail: detail, className: day.reached ? null : "grouping-day-unreached" };
    });
    if (spend.undated && spend.undated.invocations > 0) {
      lines.push({
        day: spend.undated.day,
        title: "undated",
        detail: (spend.undated.cost_text || money(spend.undated.cost_usd)) + " from " + count(spend.undated.invocations, "invocation") + " whose moment could not be read, counted in every window above and on no day here"
      });
    }
    if (spend.unpriced) {
      lines.push({
        day: "unpriced",
        title: "not priced",
        detail: count(spend.unpriced, "exchange record") + " could not be read, so every figure here and above is at least what it says",
        className: "grouping-day-unreached"
      });
    }
    // The heading counts lines rather than days, because the two at the foot
    // are not days and a count that called them days would be wrong by two.
    return listing(title, note, spend.problem, whatToDoAboutTheSpend(), "The spend log holds no days.", lines, "line");
  }

  // accomplishedGrouping says what the spend of the current week and the three
  // before it accomplished, as /api/accomplishment reads it and `yoyo status
  // --spend --from` prints it: each role's spend and, for a management role,
  // what share of its passes unblocked delivery, changed records only,
  // repeated an earlier pass, or changed nothing; each week's spend and what
  // each item completed in it cost in full; each week's cost per closed item
  // and per landed code change, by role; what the reviews led to; and the
  // completed items' mean cost beside the management spend that named no item.
  // It is asked for when the listing is opened rather than polled, because it
  // reads the whole spend log, and every figure and word in it is the read
  // model's.
  function accomplishedGrouping() {
    var reading = model.accomplishment;
    var title = "What the spend accomplished";
    var note = reading ? reading.from + " to " + reading.to + ", Pacific time, the current week and the three before it" : "the current week and the three before it, Pacific time";
    var remedy = "The listing asks once, when it is opened; close it and open it again to ask again. yoyo status --spend --from <day> --to <day> prints the same reading for any days at the terminal.";
    if (!reading) {
      return { title: title, note: note, state: model.accomplishmentError ? "error" : "loading", waiting: "Reading what each pass, review, and item came to…", problem: model.accomplishmentError, remedy: remedy };
    }
    note = notedAge(note, "what the spend accomplished", reading);
    if (reading.problem) {
      return listing(title, note, reading.problem, remedy, "", []);
    }
    var lines = [];
    var row = function (label, detail, className) {
      lines.push({ day: label, title: label, detail: detail, className: className || null });
    };
    lines.push({ heading: "By role, with what each management role's passes led to" });
    (reading.roles || []).forEach(function (role) {
      var detail = money(role.cost_usd) + " from " + count(role.invocations, "invocation");
      if (role.management) {
        detail += " — " + passCount(role.passes, "pass") + ": " + (role.outcomes || []).map(function (share) {
          return Math.round(share.share * 100) + "% " + share.says;
        }).join(", ");
      }
      row(role.role, detail);
    });
    lines.push({ heading: "By week, Monday to Sunday" });
    (reading.weeks || []).forEach(function (week) {
      var completed = week.completed === 0 ? "no item completed" : count(week.completed, "item") + " completed at " + money(week.cost_per_completed_item) + " each in full";
      row(week.from + " to " + week.to, money(week.cost_usd) + "; " + completed);
    });
    // The weekly cost figures: each week's known spend divided by the items
    // the tracker closed and the code changes that landed in it, and the same
    // by role, newest week first. The sentences are the read model's, which
    // `yoyo status` prints for the current week and the one before it.
    var weekly = reading.weekly_cost || {};
    lines.push({ heading: "Cost per closed item and per landed code change, newest week first" });
    if (weekly.problem) {
      row("not read", weekly.problem, "grouping-day-unreached");
    }
    (weekly.weeks || []).slice().reverse().forEach(function (week) {
      var label = (week.current ? "this week, from " + week.from : week.from + " to " + week.to);
      row(label, week.says);
      row("by role", week.roles_says);
      var conflicts = week.conflicts || {};
      row("conflicts", conflicts.says || "not recorded");
      row("files in conflict", (conflicts.files && conflicts.files.says) || "not known");
    });
    (weekly.not_read || []).forEach(function (problem) {
      row("not read", problem, "grouping-day-unreached");
    });
    lines.push({ heading: "Reviews and completed items" });
    var reviews = (reading.review_outcomes || []).filter(function (share) { return share.count > 0; });
    row("reviews", reviews.length === 0 ? "no review in these weeks" : count((reading.reviews || []).length, "review") + ": " + reviews.map(function (share) {
      return share.count + " " + share.says + " (" + Math.round(share.share * 100) + "%)";
    }).join(", "));
    if (reading.comparisons_says) {
      row("second reviews", reading.comparisons_says);
    }
    var completedItems = (reading.completed || []).length;
    row("completed", completedItems === 0 ? "no item completed" : count(completedItems, "item") + " at " + money(reading.cost_per_completed_item) + " each in full, development, review, retries, and management together");
    if (reading.unnamed_passes) {
      row("named no item", passCount(reading.unnamed_passes, "management pass") + " costing " + money(reading.unnamed_management_usd) + " named no work item, so that spend is in no item's cost");
    }
    (reading.not_read || []).forEach(function (problem) {
      row("not read", problem + ", so the figures are a floor", "grouping-day-unreached");
    });
    var described = listing(title, note, "", "", "", lines, "line");
    if (described.state === "ready") {
      described.counted = lines.filter(function (line) { return !line.heading; }).length;
    }
    return described;
  }

  // passCount counts passes, whose plural count() would misspell.
  function passCount(number, noun) {
    return number + " " + noun + (number === 1 ? "" : "es");
  }

  // askAccomplishment asks for what the spend accomplished, once each time its
  // listing is opened, keeping the last reading in view while it asks.
  function askAccomplishment() {
    model.accomplishmentError = "";
    read("/api/accomplishment", token(), function (reading) {
      model.accomplishment = reading;
      model.accomplishmentError = "";
      renderGrouping();
    }, function (reason) {
      model.accomplishmentError = reason;
      if (model.accomplishment) {
        model.accomplishment = null;
      }
      renderGrouping();
    });
  }

  // attentionGrouping lists what is waiting and on whom: each entry of the
  // attention line, in the order the movers' vocabulary puts them — the
  // operator's first, so the list opens on what Waiting on you counts —
  // and within one mover in the order the terminal prints them, each by the
  // thing waiting, with its kind and who it is waiting on beside, and each opening
  // its card.
  function attentionGrouping(standing) {
    // Work outside every open epic is listed in the Blocked list's own group
    // for it, and not here among what waits on somebody.
    // An entry whose record could not be read since is listed as it was last
    // read, and says when that was.
    var readAt = {};
    var kept = keptProblems(standing, function (problem) { return problem.on_line; }).filter(function (problem) {
      var key = entryKey(problem.entry);
      var first = !readAt[key];
      readAt[key] = problem.last_read_at;
      return first;
    }).map(function (problem) { return problem.entry; });
    var entries = (standing.needs_human || []).concat(kept).filter(function (entry) { return !entry.outside_epics; }).map(function (entry, at) { return { entry: entry, at: at }; });
    // The operator's first, then the roles' decisions that need his hand, then
    // everybody else's in the movers' order.
    var rank = function (entry) {
      if (entry.no_step) {
        return moverRank("harness");
      }
      if (entry.mover === "operator") {
        return -2;
      }
      return needsHand(entry) ? -1 : moverRank(entry.mover);
    };
    entries.sort(function (a, b) {
      return (rank(a.entry) - rank(b.entry)) || (a.at - b.at);
    });
    var items = [];
    var operators = entries.filter(function (each) { return each.entry.mover === "operator" && !each.entry.no_step; });
    var hands = entries.filter(function (each) { return needsHand(each.entry); });
    if (operators.length > 0 || hands.length > 0) {
      items.push({ heading: yoursToDecide + (operators.length ? " (" + operators.length + ")" : ": nothing") });
    }
    var others = false;
    entries.forEach(function (each) {
      if (hands.length > 0 && each === hands[0]) {
        items.push({ heading: needsYourHand + " (" + hands.length + "), each the harness's missing capability rather than yours to decide" });
      }
      if (!others && items.length > 0 && rank(each.entry) >= 0) {
        others = true;
        items.push({ heading: "Waiting on others" });
      }
      var detail = needsHand(each.entry) ? handSays(each.entry) : saidWhose(each.entry);
      var last = readAt[entryKey(each.entry)];
      if (last) {
        detail += ". " + lastReadSays(last);
      }
      items.push({ entry: entryKey(each.entry), label: each.entry.label, title: saidWhat(each.entry), detail: detail });
    });
    var listed = items.filter(function (item) { return !item.heading; });
    var described = listing("What is waiting, and on whom", "what is yours to decide first, then each role's decision that needs your hand, then what waits on each role, the harness, and the forge, each with its kind and who it is waiting on; each opens its card" +
        (standing.needs_human_problem && listed.length > 0 ? ". Not everything could be read: " + standing.needs_human_problem : ""),
      listed.length > 0 ? "" : standing.needs_human_problem, whatToDoAboutTheStanding(), "Nothing waits on the operator or anybody else.",
      items, "thing");
    if (described.state === "ready") {
      described.counted = listed.length;
    }
    return described;
  }

  // handSays is a role's decision that needs the operator's hand, in the read
  // model's words: the role that decided, what to type, and the item whose
  // landing ends the need.
  function handSays(entry) {
    return entry.said_hand || entry.hand_says || saidWhose(entry);
  }

  // listing folds a grouping's readings into one of the four states: error
  // where its source could not be read, empty where the source was read and
  // holds nothing, and ready otherwise. The noun is what the heading counts
  // the items as: work items unless the listing says otherwise.
  function listing(title, note, problem, remedy, empty, items, noun) {
    if (problem) {
      return { title: title, note: note, state: "error", problem: problem, remedy: remedy };
    }
    if (items.length === 0) {
      return { title: title, note: note, state: "empty", empty: empty };
    }
    return { title: title, note: note, state: "ready", items: items, noun: noun || "item" };
  }

  function renderGrouping() {
    if (!openGrouping) {
      return;
    }
    var described = groupingOf(openGrouping);
    document.getElementById("grouping-heading").textContent = described.title + (described.state === "ready" ? " (" + count(described.counted === undefined ? described.items.length : described.counted, described.noun) + ")" : "");
    document.getElementById("grouping-note").textContent = described.note || "";
    // What a grouping is waiting for is its own source's: the runs, the month
    // of spend, or where the harness stands.
    document.getElementById("grouping-waiting").textContent = described.waiting || "Reading…";
    section("grouping", described.state, described.state === "error" ? described.problem : described.empty, described.remedy);
    var list = document.getElementById("grouping-items");
    clear(list);
    (described.items || []).forEach(function (item) {
      // A head names the rows under it rather than being one: the needs-a-human
      // line's two heads, and where everybody else's waiting begins.
      if (item.heading) {
        list.appendChild(el("li", "grouping-head", item.heading));
        return;
      }
      var entry = el("li", "grouping-item" + (item.className ? " " + item.className : ""));
      // A row is a work item, opening its card by id, or an entry of the
      // attention line, opening its card by key with its kind where the id
      // would stand, or one day of the spend, which opens nothing.
      if (item.day) {
        entry.appendChild(el("span", "grouping-title grouping-day", item.title));
      } else if (item.entry) {
        entry.appendChild(entryOpener(item.entry, item.title, "grouping-title"));
        entry.appendChild(el("span", "item-id", item.label));
      } else {
        entry.appendChild(itemOpener(item.id, itemName(item.id, item.title), "grouping-title"));
        entry.appendChild(el("span", "item-id", item.id));
      }
      if (item.detail) {
        entry.appendChild(el("span", "grouping-detail", item.detail));
      }
      list.appendChild(entry);
    });
  }

  function showGrouping(key, from) {
    openGrouping = key;
    openers.grouping = from || null;
    if (key === "accomplished") {
      askAccomplishment();
    }
    renderGrouping();
    open(groupingPopup);
    document.getElementById("grouping-close").focus();
  }

  function closeGrouping() {
    openGrouping = null;
    close(groupingPopup, "grouping");
  }

  // ---- the card

  // field is one labeled line of the card. A value is its words, or the
  // element that says them, such as a state word. Prose keeps its line breaks; a
  // field the item has nothing in says "none" in words, so a blank is never
  // mistaken for a field the page did not read.
  function field(label, value, className) {
    var row = el("div", "card-field" + (className ? " " + className : ""));
    row.appendChild(el("dt", null, label));
    if (value && typeof value === "object") {
      var holds = el("dd");
      holds.appendChild(value);
      row.appendChild(holds);
      return row;
    }
    var body = el("dd", value === "" || value === null || value === undefined ? "card-none" : null, value === "" || value === null || value === undefined ? "none" : value);
    row.appendChild(body);
    return row;
  }

  // A card opens on what is recorded (docs/designs/dashboard-design.md, under
  // "Rules for the page"):
  // it shows the fields that hold a value, and names the ones that do not
  // together in one last line, "Not recorded: Target branch, Build on disk",
  // rather than a row each. unrecorded is the words a field is drawn with
  // when its record holds nothing, and gatherUnrecorded moves every such
  // field of a card into that one line, once the card is drawn.
  var unrecorded = { "none": true, "not recorded": true, "not recorded yet": true, "none recorded": true, "none is recorded": true };

  function gatherUnrecorded(fields) {
    var missing = [];
    Array.prototype.slice.call(fields.childNodes).forEach(function (row) {
      if (!row.tagName || row.childNodes.length !== 2 || !unrecorded[row.childNodes[1].textContent.trim()]) {
        return;
      }
      missing.push(row.childNodes[0].textContent);
      fields.removeChild(row);
    });
    if (missing.length > 0) {
      fields.appendChild(field("Not recorded", missing.join(", "), "card-field-unrecorded"));
    }
  }

  // runInFlight is the run in flight that is asked for, as the standing holds
  // it, and null where it holds none.
  function runInFlight(wanted) {
    var standing = model.standing;
    if (!standing || standing.running_problem) {
      return null;
    }
    return (standing.running || []).concat(standing.paused_runs || []).filter(wanted)[0] || null;
  }

  // newerThan is whether the standing was read after a card's item was.
  function newerThan(item) {
    return Boolean(model.standing) && Date.parse(model.standing.observed_at) > Date.parse(item.observed_at);
  }

  // liveFacts is what the standing knows of a run in flight beside its phase,
  // time and cost: what it runs on, its newest result, and what it waits on, in
  // the read model's words.
  function liveFacts(run) {
    var facts = [];
    var add = function (label, text) {
      if (text) {
        facts.push(label + text);
      }
    };
    add("", provenance(run));
    add("newest result: ", run.evidence && run.evidence + (named(run.evidence_at) ? ", " + moment(run.evidence_at) : ""));
    add("", run.checks);
    add("", run.stopping);
    add("not being worked on: ", run.waiting);
    add("", run.ci_decided && "GitHub has decided (" + run.ci_decided + "), and nothing has taken the run up yet; it is due to be continued ahead of new work");
    add("", run.continuation_waiting);
    add("", run.not_continued);
    add("", run.environments);
    add("", run.process_stop);
    add("", run.waiting_for_remote && "waiting for the shared remote, " + duration(run.remote_waited) + " so far, " + run.remote_tries + " tries: " + run.waiting_for_remote);
    add("no process can be found behind this run: ", run.no_process && run.no_process + (run.no_process_remedy ? "; " + run.no_process_remedy : ""));
    add("it holds no developer slot: ", run.holds_no_slot);
    return facts;
  }

  // runField is the run the harness last made for the item, in the words the
  // terminal lists a run in: in flight with its phase and spend, ended with
  // its outcome and what remains of its change, and the facts under it.
  function runField(item) {
    var row = el("div", "card-field card-field-run");
    row.appendChild(el("dt", null, "Run"));
    var body = el("dd");
    row.appendChild(body);
    if (item.run_problem) {
      body.appendChild(el("p", "problem", "Could not be read: " + item.run_problem));
      return row;
    }
    var run = item.run;
    if (!run) {
      body.appendChild(el("p", "card-none", "none is recorded"));
      return row;
    }
    var lines = [];
    var facts = [];
    if (run.in_flight) {
      var live = runInFlight(function (each) { return each.run_id === run.run_id; });
      var latest = live && newerThan(item) ? live : run;
      lines.push("in flight — " + phaseOf(latest) + ", " + duration(latest.elapsed) + " elapsed, " + spendOf(latest) + (live && live.slot_says ? ", " + live.slot_says : ""));
      facts.push("run " + run.run_id + ", started " + moment(run.started_at));
      if (live) {
        facts = facts.concat(liveFacts(live));
      }
    } else {
      var ending = run.outcome + (run.phase ? ", " + phaseOf(run) : "") + " — " + (run.remains || "no artifacts recorded");
      lines.push(run.preserved ? "preserved: " + ending : "nothing is in flight or preserved; the latest run " + ending);
      facts.push("run " + run.run_id + ", started " + moment(run.started_at) + (run.completed_at ? ", ended " + moment(run.completed_at) : ""));
      facts.push(run.unknown_cost ? "cost unknown (" + run.unknown_cost + ")" : "cost " + (run.cost_text || money(run.cost_usd || 0)));
    }
    // The last command the harness stopped for holding too many processes. A run
    // the standing holds has said it already, among its live facts.
    if (run.process_stop && !live) {
      facts.push(run.process_stop);
    }
    if (run.reason) {
      facts.push("reason: " + run.reason);
    }
    if (run.branch) {
      facts.push("branch: " + run.branch);
    }
    if (run.worktree_path) {
      facts.push("worktree: " + run.worktree_path);
    }
    if (run.provider_session_id) {
      facts.push("developer session: " + run.provider_session_id);
    }
    lines.forEach(function (text) { body.appendChild(el("p", run.in_flight ? "card-run-flight" : (run.preserved ? "card-run-preserved" : "card-run-ended"), text)); });
    var list = el("ul", "card-run-facts");
    facts.forEach(function (text) { list.appendChild(el("li", null, text)); });
    body.appendChild(list);
    // The run's routing in the read model's own lines, the ones `yoyo status
    // <item>` prints: the pinned pair, the pair configured now, and each
    // attempt with the endpoint it asked for, the one that served it, and its
    // cost. The page words none of it itself.
    if (run.routing && run.routing.says && run.routing.says.length) {
      var routing = el("ul", "card-run-routing");
      run.routing.says.forEach(function (text) { routing.appendChild(el("li", null, text)); });
      body.appendChild(routing);
    }
    return row;
  }

  // itemDecisionFields is what an item that needs a decision asks, in the read
  // model's own words: who decides and the question, what raised it, each choice
  // with what follows from it, and since when. It offers no act.
  function itemDecisionFields(fields, decision) {
    fields.appendChild(field("Decision", decision.decider + ": " + decision.asks));
    fields.appendChild(field("What happened", decision.happened, "card-field-prose"));
    var choices = el("ul", "card-choices");
    (decision.choices || []).forEach(function (choice) {
      var line = el("li");
      line.appendChild(el("strong", null, choice.name));
      line.appendChild(document.createTextNode(": " + choice.follows));
      choices.appendChild(line);
    });
    fields.appendChild(field("Choices", decision.choices ? choices : decision.choices_say));
    fields.appendChild(field("Waiting since", decision.since ? moment(decision.since) : "The time is not recorded."));
  }

  // blockedFields is each entry of the Blocked list about the item, whole, under
  // its group's name: the read model leaves them to the item's row, which has
  // room for a sentence.
  function blockedFields(fields, item) {
    var standing = model.standing;
    if (!standing) {
      return;
    }
    var byIdentity = problemsByIdentity(standing);
    (standing.blocked_groups || []).forEach(function (group) {
      var about = (group.entries || []).filter(function (entry) {
        var problem = byIdentity[entry.identity];
        return entry.on_item_row && problem && problem.entry && problem.entry.work_item_id === item.id;
      });
      if (about.length > 0) {
        var list = el("ul", "held-list");
        blockedRows(list, { key: group.key, entries: about }, byIdentity);
        fields.appendChild(field(group.name, list));
      }
    });
  }

  // cardItem is the item the open card shows, cardRun the field holding its
  // run, and cardReread when the item was last read again while open.
  var cardItem = null;
  var cardRun = null;
  var cardReread = 0;

  // refreshCard keeps an open card up to date. A run going has its cost, stage
  // and time drawn again from each standing. Where the run has ended or begun
  // since, or the item is in another state, the item itself is read again, at
  // most once a minute, because that costs a tracker command.
  function refreshCard() {
    if (openCard === null || !cardItem) {
      return;
    }
    var run = cardItem.run && cardItem.run.in_flight ? cardItem.run : null;
    var live = runInFlight(function (each) { return each.work_item_id === openCard; });
    if (run && live && live.run_id === run.run_id) {
      var drawn = runField(cardItem);
      if (drawn.textContent !== cardRun.textContent) {
        clear(cardRun);
        while (drawn.firstChild) {
          cardRun.appendChild(drawn.firstChild);
        }
      }
    }
    var moved = newerThan(cardItem) && !model.standing.running_problem && (run ? run.run_id : "") !== (live ? live.run_id : "");
    if ((moved || workItemsView.movedSince(cardItem)) && Date.now() - cardReread > 60000) {
      cardReread = Date.now();
      var id = openCard;
      read("/api/items/" + encodeURIComponent(id), token(), function (item) {
        if (openCard === id) {
          renderCard(item);
        }
      }, function () {});
    }
  }

  function renderCard(item) {
    document.getElementById("card-heading").textContent = item.named || item.title || item.id;
    document.getElementById("card-note").textContent = item.id + " · read " + moment(item.observed_at);
    var fields = document.getElementById("card-fields");
    clear(fields);
    fields.appendChild(field("Id", item.id, "card-field-id"));
    fields.appendChild(field("Title", item.title));
    // The state the view of every work item puts the item in, where a reading placed it:
    // the tracker calls an item in progress whether or not anything is working
    // on it.
    if (item.placed) {
      fields.appendChild(field("State", pageWords.stateWord(item.placed.state_name, pageWords.itemTone(item.placed.state, item.placed.detail))));
      fields.appendChild(field("In that state", item.placed.detail_name));
      if (item.placed.says) {
        fields.appendChild(field("Reason", item.placed.says, "card-field-prose"));
      }
    } else {
      fields.appendChild(field("Status", item.status ? pageWords.stateWord(pageWords.said("status", item.status), pageWords.tone("status", item.status)) : ""));
    }
    if (item.decision) {
      itemDecisionFields(fields, item.decision);
    }
    blockedFields(fields, item);
    // Who holds the item now, in the read model's own words.
    fields.appendChild(field("Held by", item.held_by ? item.held_by.says : ""));
    fields.appendChild(field("Priority", item.priority === undefined || item.priority === null ? "" : "P" + item.priority + " (0 is the most urgent, 4 the least)"));
    fields.appendChild(field("Labels", (item.labels || []).join(", ")));
    fields.appendChild(field("Relevant goals — goals the change must not break", (item.relevant_goals || []).join("; ") || "none recorded"));
    fields.appendChild(field("Parent", item.parent, "card-field-id"));
    fields.appendChild(field("Description", item.description, "card-field-prose"));
    fields.appendChild(field("Design", item.design, "card-field-prose"));
    fields.appendChild(field("Acceptance criteria", item.acceptance_criteria, "card-field-prose"));
    fields.appendChild(field("Notes", item.notes, "card-field-prose"));
    cardItem = item;
    cardRun = runField(item);
    fields.appendChild(cardRun);
    // The last recurring pass handed this item, in the read model's own words.
    fields.appendChild(field("Last pass", item.considered_problem ? "could not be read: " + item.considered_problem : (item.last_considered ? item.last_considered.says : "no recurring pass has been handed this item")));
    gatherUnrecorded(fields);
    section("card", "ready");
  }

  // showCard opens the card on one item and asks for it. A 404 is the tracker
  // holding nothing under the id — an item closed or removed since the page
  // last read the standing — which is the card's empty state rather than a
  // failure; a 401 sends the page back to asking for the token, as every
  // reading does; anything else is the card's error state, with the reason.
  function showCard(id, from) {
    openCard = id;
    cardItem = null;
    cardReread = 0;
    openEntry = null;
    openers.card = from || null;
    if (from) {
      from.panel = panelOf(from.element);
    }
    document.getElementById("card-heading").textContent = id;
    document.getElementById("card-note").textContent = "";
    clear(document.getElementById("card-fields"));
    section("card", "loading");
    open(cardPopup);
    document.getElementById("card-close").focus();
    var current = token();
    read("/api/items/" + encodeURIComponent(id), current, function (item) {
      if (openCard !== id) {
        return;
      }
      renderCard(item);
    }, function (reason, status) {
      if (openCard !== id) {
        return;
      }
      if (status === 404) {
        section("card", "empty", "No work item is recorded under " + id + ": it may have been closed or removed since the page last read where the work stands.");
        return;
      }
      section("card", "error", reason, "The card asks once, when it is opened; close it and open it again to ask again. yoyo status " + id + " says the same thing at the terminal, and bd show " + id + " prints the item itself.");
    });
  }

  // openAddressed opens the card the page's address names as #item=<id>, which
  // is how another page links to it. The name is taken out of the
  // address once it is open, so reading the page again does not open it again.
  function openAddressed() {
    var named = /^#item=(.+)$/.exec((window.location && window.location.hash) || "");
    if (!named || page.getAttribute("data-state") !== "ready") {
      return;
    }
    window.history.replaceState(null, "", window.location.pathname);
    var id;
    try {
      id = decodeURIComponent(named[1]);
    } catch (error) {
      return;
    }
    showCard(id);
  }

  if (window.addEventListener) {
    window.addEventListener("hashchange", openAddressed);
  }

  function closeCard() {
    openCard = null;
    openEntry = null;
    close(cardPopup, "card");
  }

  // ---- the entry card

  // The card on one entry of the attention line. It is drawn from the standing
  // the page holds, so it costs nothing to open and is drawn again on every
  // poll: an entry the harness or a person has settled since it was opened is
  // gone from the standing, and the card says so rather than showing a record
  // that is no longer waiting on anyone. Every value is the record's own,
  // written as text; the proposed change and its reason are shown whole.

  // cardItemOpener is a work item's id on an entry card, opening the item's
  // card in this same pop-up. What opened the entry card stays what focus goes
  // back to, because the button being clicked is about to be redrawn away.
  function cardItemOpener(id) {
    var button = opener("data-item", id, el("button", "item-open item-id", id));
    button.addEventListener("click", function () { showCard(id, openers.card); });
    return button;
  }

  // entryFields lays the entry's record out under plain labels: first what is
  // waiting and who it is waiting on, in the terminal's words, then the record the
  // kind names, whole. A work item the entry is about is an opener on its id.
  function entryFields(entry) {
    var fields = document.getElementById("card-fields");
    clear(fields);
    var add = function (label, value, className) { fields.appendChild(field(label, value, className)); };
    var addItem = function (label, id) {
      var row = el("div", "card-field card-field-id");
      row.appendChild(el("dt", null, label));
      var body = el("dd");
      body.appendChild(cardItemOpener(id));
      row.appendChild(body);
      fields.appendChild(row);
    };
    add("What", saidWhat(entry), "card-field-prose");
    add("Waiting on", saidWhose(entry), "card-field-prose");
    add("Kind", entry.label);
    add("Mover", moverLabel(entry.mover));
    // The ownership registry's answer, as the read model carries it: why the
    // entry is the operator's where it is, the act that ends it, and what that
    // act needs. Nothing here decides any of it.
    var answer = entry.ownership || {};
    if (entry.owner_reason) {
      add("Why the operator's", entry.owner_reason, "card-field-prose");
    }
    add("What ends it", answer.remedy || "", "card-field-prose");
    add("What that needs", answer.capability || "");
    // A role's decision that needs the operator's hand: what the harness
    // cannot yet do, what he types, and the item whose landing ends the need.
    // A hand the project's own setting makes instead names that setting and
    // the change to it that stops the wait, as the read model carries them,
    // and no work item, because none would end it.
    if (needsHand(entry)) {
      add("Needs your hand", handSays(entry), "card-field-prose");
      if (answer.hand.setting) {
        add("Why it waits on you", answer.hand.setting, "card-field-prose");
        add("What to type", answer.hand.types, "card-field-id");
        add("What stops the wait", answer.hand.ends, "card-field-prose");
      } else {
        add("What the harness cannot yet do", answer.hand.missing, "card-field-prose");
        add("What to type", answer.hand.types, "card-field-id");
        add("Ends once this lands", entry.hand_ends || answer.hand.closed_by || "no work item is admitted yet", "card-field-prose");
      }
    }
    switch (entry.kind) {
      case "amendment":
        var proposal = entry.amendment;
        if (!proposal) {
          break;
        }
        add("Document", proposal.artifact, "card-field-id");
        add("Document kind", proposal.kind);
        add("Owner", proposal.owner);
        add("Proposed by", proposal.role + (proposal.agent ? " (agent " + proposal.agent + ")" : ""));
        if (entry.proposed_in_conversation) {
          add("In conversation", entry.proposed_in_conversation, "card-field-id");
        } else {
          add("In run", proposal.run_id, "card-field-id");
        }
        if (proposal.work_item_id) {
          addItem("Working on", proposal.work_item_id);
        }
        add("Proposed change", proposal.change, "card-field-prose");
        add("Why", proposal.why, "card-field-prose");
        add("Raised", named(proposal.raised_at) ? moment(proposal.raised_at) : "");
        add("Id", proposal.id, "card-field-id");
        break;
      case "owed-step":
        add("Run", entry.id, "card-field-id");
        if (entry.work_item_id) {
          addItem("Work item", entry.work_item_id);
        }
        if (entry.owed_step) {
          add("Ended", entry.owed_step.status);
          add("Stage", entry.owed_step.phase ? pageWords.said("phase", entry.owed_step.phase) : "none recorded");
        }
        break;
      case "conversation-carried-item":
        addItem("Work item", entry.work_item_id || entry.id);
        add("Executor", entry.executor, "card-field-id");
        add("Role", entry.mover === "unnamed-role" ? "none the harness recognizes from the marker" : entry.mover);
        break;
      case "publication":
        var publication = entry.publication;
        add("Run", entry.id, "card-field-id");
        if (entry.work_item_id) {
          addItem("Work item", entry.work_item_id);
        }
        if (!publication) {
          break;
        }
        add("Target branch", publication.target_branch || "not recorded", "card-field-id");
        add("Branch", publication.branch, "card-field-id");
        var request = publication.pull_request;
        add("Pull request", request ? "#" + request.number + " " + request.url + (request.state ? " (" + request.state + ")" : "") + (request.merge_queued ? ", merge queued" : "") : "none recorded");
        if (publication.merge_drop) {
          add("Merge dropped", moment(publication.merge_drop.at) + ": " + publication.merge_drop.reason, "card-field-prose");
        }
        break;
      case "degraded-service":
        var service = entry.service;
        if (!service) {
          break;
        }
        add("Service", service.service);
        add("State", service.state);
        add("Reason", service.reason, "card-field-prose");
        add("Died", named(service.died_at) ? moment(service.died_at) : "");
        add("Failures", service.failures === undefined ? "" : String(service.failures));
        add("Log", service.log, "card-field-id");
        break;
      case "config-mismatch":
        var mismatch = entry.config_mismatch;
        add("Service", entry.id);
        if (!mismatch) {
          break;
        }
        add("Build", mismatch.build || "not recorded", "card-field-id");
        add("Process", String(mismatch.pid));
        add("Started", named(mismatch.started_at) ? moment(mismatch.started_at) : "");
        add("Configuration", mismatch.config_path, "card-field-id");
        add("Keys it cannot read", (mismatch.keys || []).join(", "), "card-field-id");
        break;
      case "service-copies":
        var copies = entry.service_copies;
        add("Service", entry.id);
        if (!copies) {
          break;
        }
        add("Build on disk", copies.deployed || "not recorded", "card-field-id");
        (copies.copies || []).forEach(function (running) {
          add("Process " + running.pid,
            (running.build ? "build " + running.build.slice(0, 12) + buildAgainst(running, copies.deployed) : "a build that recorded no revision") +
            ", started " + (named(running.started_at) ? moment(running.started_at) : "at a time not recorded") +
            (running.supervised ? "; the supervisor's"
              : running.earlier ? "; an earlier copy the supervisor started, which it stops at its next look at builds"
              : "; started outside the supervisor, so it is left running; `kill " + running.pid + "` stops it"), "card-field-prose");
        });
        break;
      case "failing-task":
        var failing = entry.failing_task;
        add("Task", entry.id);
        if (!failing) {
          break;
        }
        add("Role", failing.role);
        add("Cause", failing.cause);
        add("Failures in a row", String(failing.failures));
        add("First failed", moment(failing.first_at));
        add("Latest", moment(failing.latest_at));
        add("What stopped it", failing.problem, "card-field-prose");
        if (failing.ownership) {
          add("Watching", failing.ownership.agent || failing.ownership.watcher);
          add("Resolving", failing.ownership.resolver);
          add("Person's step", failing.ownership.person_step, "card-field-prose");
          add("Finding", failing.report_id, "card-field-id");
        }
        break;
      case "conversation-turn-too-large":
        var stopped = entry.turn_too_large;
        add("Conversation", entry.id, "card-field-id");
        if (!stopped) {
          break;
        }
        add("Role", stopped.role);
        add("Turns not sent", String(stopped.refused.refusals));
        add("First refused", moment(stopped.refused.first_at));
        add("Latest", moment(stopped.refused.at));
        add("Size of the latest turn", stopped.refused.request_bytes + " bytes, limit " + stopped.refused.limit_bytes);
        add("What stopped it", stopped.refused.problem, "card-field-prose");
        break;
      case "untraced-pass":
        var untraced = entry.untraced_pass;
        add("Task", entry.id);
        if (!untraced) {
          break;
        }
        add("Role", untraced.role);
        add("Pass", moment(untraced.started_at));
        add("Findings", String(untraced.findings));
        add("First finding", untraced.first, "card-field-prose");
        break;
      case "factory-stall":
        var stall = entry.factory_stall;
        if (!stall) {
          break;
        }
        add("Since", moment(stall.since));
        add("Last pull", named(stall.last_pull) ? moment(stall.last_pull) : "none recorded");
        add("Last successful pass", named(stall.last_pass) ? stall.last_pass_task + " at " + moment(stall.last_pass) : "none recorded");
        (stall.failures || []).forEach(function (failure) {
          add("Failing: " + failure.task, failure.attempts + " attempt(s), latest " + moment(failure.at) + ": " + failure.problem, "card-field-prose");
        });
        break;
      case "tracker-unanswered":
        var listings = entry.tracker_listings;
        if (!listings) {
          break;
        }
        add("Failing since", moment(listings.failing_since));
        add("Listings failed", String(listings.failures || 0));
        add("Latest", moment(listings.latest_at));
        add("What it said", listings.latest, "card-field-prose");
        break;
      case "forge-certificate":
        var certificate = entry.forge_certificate;
        if (!certificate) {
          break;
        }
        add("Supervisor", "pid " + String(certificate.supervisor_pid || 0));
        add("Failing since", moment(certificate.since));
        add("Checks failed", String(certificate.checks || 0));
        add("Latest", moment(certificate.latest_at));
        add("What it said", certificate.latest, "card-field-prose");
        break;
      case "unpublished-release-tag":
        var unpublished = entry.unpublished_tag;
        add("Tag", entry.id, "card-field-id");
        if (!unpublished) {
          break;
        }
        add("Commit", unpublished.commit, "card-field-id");
        add("Pushed", named(unpublished.pushed_at) ? moment(unpublished.pushed_at) : "not known");
        // How the release run ended is said in plain words by the entry's own
        // sentence, under What above; GitHub's stored codes are not shown.
        add("Release workflow", unpublished.run ? "attempt " + String(unpublished.run.attempt || 0) : "no run on GitHub");
        add("Install script gives", unpublished.install_gives || "no published release");
        if (unpublished.asked) {
          add("The harness", unpublished.asked + (named(unpublished.asked_at) ? " at " + moment(unpublished.asked_at) : ""), "card-field-prose");
        }
        break;
      case "hold":
        var hold = entry.operator_hold || entry.intake_hold || entry.capacity_hold;
        add("Switch", entry.id);
        if (!hold) {
          break;
        }
        if (entry.capacity_hold) {
          add("Since", moment(hold.since));
          add("Resets", named(hold.resets_at) ? moment(hold.resets_at) : "no reset named");
          add("Refusals", count(hold.refusals || 0, "turn") + (hold.parked_runs ? ", " + count(hold.parked_runs, "run") + " parked" : ""));
          add("Agents", (hold.agents || []).join(", "));
          add("Models", (hold.models || []).join(", "));
          add("Alternates", (hold.alternates || []).join(", "));
        } else {
          add("Held since", moment(hold.held_at));
          if (entry.intake_hold) {
            add("Held by", hold.held_by);
            add("Reason", hold.reason, "card-field-prose");
          }
        }
        break;
      case "directive":
        var directive = entry.directive;
        if (!directive) {
          break;
        }
        add("Directive", directive.id, "card-field-id");
        add("Directive kind", directive.kind);
        add("Received", "by " + directive.received_by + " at " + moment(directive.received_at));
        add("Text", directive.text, "card-field-prose");
        add("Unresolved", directive.unresolved, "card-field-prose");
        add("Artifact", directive.artifact, "card-field-id");
        add("Scope", (directive.scope || []).join(", "), "card-field-id");
        break;
      case "outage":
        var outage = entry.outage;
        if (!outage) {
          break;
        }
        add("Cause", outage.cause);
        add("Provider", (outage.provider || "") + (outage.account_alias ? " (account " + outage.account_alias + ")" : ""));
        add("Since", moment(outage.since));
        add("Last seen", moment(outage.last_seen));
        add("Refusals", count(outage.refusals || 0, "turn"));
        add("Detail", outage.detail, "card-field-prose");
        add("Waiting", outage.waiting, "card-field-prose");
        break;
      case "stall":
        var stall = entry.stall;
        if (!stall) {
          break;
        }
        add("Reason", stall.reason);
        add("Says", stall.says, "card-field-prose");
        add("Clears", stall.clears, "card-field-prose");
        add("Since", named(stall.since) ? moment(stall.since) : "");
        add("Problem", stall.problem, "card-field-prose");
        break;
      case "report":
        var pile = entry.reports;
        if (!pile) {
          break;
        }
        add("Collected", String(pile.collected));
        add("Unhandled", String(pile.unhandled));
        add("Oldest", named(pile.oldest) ? moment(pile.oldest) + ", " + duration(pile.oldest_age || 0) + " ago" : "");
        add("Worst", pile.worst);
        break;
      case "held-work":
        if (entry.held_work && entry.held_work.awaiting === "design") {
          add("Awaiting", "the architect's design");
          add("Item", entry.work_item_id || "");
          if (entry.held_work.priority !== undefined) {
            add("Priority", "p" + entry.held_work.priority);
          }
          add("Since", entry.held_work.since ? moment(entry.held_work.since) : "not recorded yet");
        } else if (entry.held_work) {
          add("Awaiting", entry.held_work.awaiting === "carry-out" ? "carry-out of a decision already recorded" : "the development manager's decision");
          add("Items", count(entry.held_work.count, "admitted item"));
        }
        break;
      case "operator-action":
        if (entry.operator_action) {
          add("Needs", entry.operator_action.needs);
          add("Found by", entry.operator_action.found_by);
          add("Recorded in", entry.operator_action.recorded_in);
          add("Since", named(entry.operator_action.since) ? moment(entry.operator_action.since) : "");
        }
        break;
      case "document-approval":
        var waiting = entry.document_approval;
        if (!waiting) {
          break;
        }
        add("Document", waiting.document, "card-field-id");
        add("Title", waiting.title || "");
        add("Document kind", waiting.kind || "");
        add("Change", waiting.action === "create" ? "a new document" : "a revision");
        add("Written by agent", waiting.agent, "card-field-id");
        add("Conversation", waiting.conversation_id, "card-field-id");
        add("Why", waiting.reason, "card-field-prose");
        if (waiting.placement) {
          // Already confirmed: what is left is a person putting it there.
          add("Goes to repository", waiting.placement.repository, "card-field-id");
          add("Goes to file", waiting.placement.path, "card-field-id");
        }
        var waitingSince = waiting.placement ? waiting.placement.since : waiting.written_at;
        add("Waiting since", named(waitingSince) ? moment(waitingSince) : "not recorded");
        add("Id", waiting.write_id, "card-field-id");
        break;
      case "blocked-on-a-human":
        if (entry.blocked_on_a_human) {
          var block = entry.blocked_on_a_human.entry;
          add("Needs", block.what);
          add("Why only a person", block.reason_says);
          add("Listed by", "the program manager " + entry.blocked_on_a_human.agent);
          add("Cleared by", "the act recorded on " + block.cites);
          add("Since", named(block.since) ? moment(block.since) : "");
        }
        break;
      case "addressed-report":
        if (entry.report) {
          add("Severity", entry.report.severity);
          add("Filed by", entry.report.role);
          add("For", entry.report["for"] || "names no role");
          add("Says", entry.report.message, "card-field-prose");
          add("Filed", named(entry.report.recorded_at) ? moment(entry.report.recorded_at) : "");
        }
        break;
      default:
        break;
    }
  }

  // renderEntry draws the open entry card from the standing in hand. Its empty
  // state is the entry no longer being on the line — settled since the card
  // was opened — and its error state is the line not being readable now.
  function renderEntry() {
    if (!openEntry) {
      return;
    }
    var standing = model.standing;
    var heading = document.getElementById("card-heading");
    var note = document.getElementById("card-note");
    if (!standing) {
      heading.textContent = "What is waiting, and on whom";
      note.textContent = "";
      clear(document.getElementById("card-fields"));
      section("card", model.standingError ? "error" : "loading", model.standingError, whatToDoAboutTheStanding());
      return;
    }
    var found = standing.needs_human ? standing.needs_human.filter(function (entry) { return entryKey(entry) === openEntry; }) : [];
    var kept = found.length > 0 ? [] : keptProblems(standing, function (problem) { return entryKey(problem.entry) === openEntry; });
    if (standing.needs_human_problem && found.length === 0 && kept.length === 0) {
      heading.textContent = "What is waiting, and on whom";
      note.textContent = "";
      clear(document.getElementById("card-fields"));
      section("card", "error", standing.needs_human_problem, whatToDoAboutTheStanding());
      return;
    }
    if (found.length === 0 && kept.length === 0) {
      heading.textContent = "What is waiting, and on whom";
      note.textContent = "read " + moment(standing.observed_at);
      clear(document.getElementById("card-fields"));
      section("card", "empty", "This entry is no longer waiting: it was settled since the page last read where the harness stands, at " + moment(standing.observed_at) + ".");
      return;
    }
    var entry = found[0] || kept[0].entry;
    heading.textContent = entry.label;
    note.textContent = (entry.id || entry.work_item_id || entry.label) + " · " + (found.length > 0 ? "read " + moment(standing.observed_at) : lastReadSays(kept[0].last_read_at));
    entryFields(entry);
    gatherUnrecorded(document.getElementById("card-fields"));
    section("card", "ready");
  }

  function showEntry(key, from) {
    openCard = null;
    openEntry = key;
    openers.card = from || null;
    renderEntry();
    open(cardPopup);
    document.getElementById("card-close").focus();
  }

  // ---- the lane report

  // The card on one program manager instance's current lane report, opened
  // from its row. It is read from /api/program-managers/<agent> when it is
  // opened and not before, and once: the instance as the standing carries it,
  // and the report's own text beside it — the summary, what remains, and the
  // blockers, each with who it waits on and what it cites, split into the ones
  // the record bears out and the ones it does not. Every value is written as
  // text.

  var reportPopup = document.getElementById("report");
  var openReport = null;

  function reportOpener(agent, text) {
    var button = opener("data-report", agent, el("button", "item-open manager-report", text));
    button.addEventListener("click", function () { showReport(agent, { element: button, kind: "data-report", key: agent }); });
    return button;
  }

  // citedRecords is what each kind of record a blocker's citation resolved to
  // is, in words: an open ask of the instance's own.
  var citedRecords = {
    "directive": "a directive nobody has resolved",
    "report": "a report of its own the Lead Product Manager has not handled",
    "amendment": "an amendment of its own nobody has decided",
    "exchange": "an exchange of its own still open",
    "restart-request": "a restart request of its own nothing has answered"
  };

  function listField(label, entries, none, className) {
    var row = el("div", "card-field" + (className ? " " + className : ""));
    row.appendChild(el("dt", null, label));
    var body = el("dd");
    if (entries.length === 0) {
      body.className = "card-none";
      body.textContent = none;
    } else {
      var list = el("ul", "card-run-facts");
      entries.forEach(function (text) { list.appendChild(el("li", null, text)); });
      body.appendChild(list);
    }
    row.appendChild(body);
    return row;
  }

  function renderReport(answer) {
    var instance = answer.instance;
    var text = answer.report;
    document.getElementById("report-heading").textContent = instance.agent;
    document.getElementById("report-note").textContent = (instance.lane ? "lane " + instance.lane : "no lane configured") + " · read " + moment(answer.observed_at);
    var fields = document.getElementById("report-fields");
    clear(fields);
    openingLists(instance).forEach(function (named) {
      fields.appendChild(listField(named.label, named.lines, named.none));
    });
    var status = el("div", "card-field");
    status.appendChild(el("dt", null, "Status"));
    var word = el("dd", "manager-line");
    word.appendChild(managerBadge(instance));
    var why = managerWhy(instance, true);
    if (why) {
      word.appendChild(el("span", "manager-why", why));
    }
    status.appendChild(word);
    fields.appendChild(status);
    fields.appendChild(field("Lane", instance.lane));
    // A missed pass is the instance's since its last completed pass: what
    // owed it and how it was missed, when, the record's account of the cause,
    // and who ends it, which the read model names and is always the harness.
    var miss = instance.missed_pass;
    fields.appendChild(listField("Missed pass", miss ? [
      miss.what,
      "at " + moment(miss.at) + ", recorded missed at " + moment(miss.recorded_at),
      "cause: " + miss.says,
      moverLabel(miss.waiting_on) + " move: its next completed pass ends this"
    ] : [], "none since its last completed pass"));
    if (answer.problem) {
      var problemRow = el("div", "card-field");
      problemRow.appendChild(el("dt", null, "Could not be read"));
      problemRow.appendChild(el("dd", "problem", answer.problem));
      fields.appendChild(problemRow);
    }
    if (text) {
      fields.appendChild(field("Summary", text.summary, "card-field-prose"));
      fields.appendChild(listField("Remaining", text.remaining || [], "nothing remains, the report says"));
    } else {
      fields.appendChild(field("Summary", named(instance.report_written_at) ? "the report could not be read" : "it has written no report yet", "card-field-prose"));
    }
    fields.appendChild(listField("Blockers", (instance.blockers || []).map(function (blocker) {
      return blocker.what + " — " + moverLabel(blocker.waiting_on) + " move; cites " + blocker.cites + ", " + (citedRecords[blocker.record] || blocker.record);
    }), text ? "none the record bears out" : "none: there is no report to name one"));
    fields.appendChild(listField("Not blockers", (instance.claims || []).map(function (claim) {
      return claim.what + " — " + moverLabel(claim.waiting_on) + " move; cites " + claim.cites + ", and blocks nothing: " + claim.reason;
    }), text ? "none: the record bears out every blocker it names" : "none: there is no report to name one"));
    var written = "";
    if (text) {
      written = moment(text.written_at) + ", version " + text.version + ", by " + (text.pass ? "pass " + text.pass : "an operator's turn") + " in " + text.conversation_id + " turn " + text.turn;
    } else if (named(instance.report_written_at)) {
      written = moment(instance.report_written_at);
    }
    fields.appendChild(field("Written", written));
    fields.appendChild(field("Last pass", named(instance.last_completed_pass_at) ? "completed " + moment(instance.last_completed_pass_at) : "none has completed"));
    fields.appendChild(listField("Restart requests", (instance.restart_requests || []).map(function (request) {
      return request.part + ": " + request.reason + " — asked " + moment(request.requested_at) + ", unanswered; the supervisor's maintenance pass answers it at its next pass (" + request.id + ")";
    }), "none open"));
    // The card ends with what it shows. report_path stays in the answer for a
    // program that reads the file; a path on a card a person reads suggests
    // content the card does not show, and there is none.
    section("report", "ready");
  }

  // showReport opens the card on one instance's report and asks for it. A 404
  // is the read model knowing no instance by the name — one taken out of the
  // configuration since the page last read the standing — which is the card's
  // empty state; a 401 sends the page back to asking for the token; anything
  // else is the card's error state, with the reason.
  function showReport(agent, from) {
    openReport = agent;
    openers.report = from || null;
    document.getElementById("report-heading").textContent = agent;
    document.getElementById("report-note").textContent = "";
    clear(document.getElementById("report-fields"));
    section("report", "loading");
    open(reportPopup);
    document.getElementById("report-close").focus();
    read("/api/program-managers/" + encodeURIComponent(agent), token(), function (answer) {
      if (openReport !== agent) {
        return;
      }
      renderReport(answer);
    }, function (reason, status) {
      if (openReport !== agent) {
        return;
      }
      if (status === 404) {
        section("report", "empty", "No program manager instance is recorded under " + agent + ": it may have been taken out of the configuration since the page last read where the harness stands.");
        return;
      }
      section("report", "error", reason, "The card asks once, when it is opened; close it and open it again to ask again. yoyo status --json carries the same instance under standing.program_managers, and its report is the file the row names.");
    });
  }

  function closeReport() {
    openReport = null;
    close(reportPopup, "report");
  }

  // ---- deciding

  // The pop-up Waiting on you opens, from its one button or from an entry's
  // own buttons: what the attention line
  // names as the operator's and a verb approves, declines, or answers, from the
  // standing's operator_decisions, one at a time. Approve and Decline post the act to
  // /api/acts/decide and Ask first posts the question to /api/acts/ask; the
  // dashboard checks who the session is and carries each out with the
  // command-line verb's own code, so the page says what came back and nothing
  // of its own. Who the session is comes from /api/session when the pop-up is
  // opened. A poll redraws the decision only when the one shown has gone from
  // the list, or when what stands behind it has changed: a number is counted
  // per conversation, so the same number can come back from a new conversation
  // with other text, and the view is then redrawn rather than left showing the
  // old text. Every decision and answer carries the conversation and the digest
  // of the text drawn, and the dashboard refuses it where either no longer
  // matches what waits. A decision drawn that another surface decided stays
  // open with its acts off until the reader leaves it.
  //
  // What is typed or chosen is kept in this browser under the decision's own
  // name until an act is taken or the decision stops waiting, so a failure, a
  // new reading, closing the window and a reload all leave it.

  var decidePopup = document.getElementById("decide");
  var openDecide = false;
  // decideShown is the key of the decision on screen and decideDrawn the key
  // last drawn; decideForm is "" or the form open under it, "decline" or
  // "ask"; a question's own answer is always open. decideOutcome is what the last act on it came to, and decideRefused
  // whether it was refused or is not known to have been taken. decideByToken is a
  // refusal the token caused — the shared token, or a person without the
  // grant — which a different token can answer, so the pop-up offers one.
  var decideShown = "";
  var decideDrawn = "";
  // decideDrawnDecision is the decision as last drawn, whose conversation and
  // digest an act sends, so what is decided is what the person read.
  var decideDrawnDecision = null;
  var decideForm = "";
  var decideOutcome = "";
  var decideRefused = false;
  var decideByToken = false;
  // decideGone says the decision drawn no longer waits: "answered" for a
  // question answered from here, which stays drawn until the reader leaves it,
  // and "elsewhere" for a decision made on another surface while it was open.
  // decideChanged says that while it was open its text was replaced, "text", or
  // another decision came to wait under its number, "other".
  var decideGone = "";
  var decideChanged = "";
  // What belongs to one decision and not to the window is kept by its version,
  // because the window can close on one act still being sent and open on
  // another decision. decideSending is each act in flight, with the form it was
  // sent from; decideUnknown each whose last act is not known to have been
  // taken, which leaves the window once it leaves the list; and decideMissed
  // what an act came to where the window had left its decision, said when it is
  // next drawn.
  var decideSending = {};
  var decideUnknown = {};
  var decideMissed = {};
  // draftsKept holds what this page has kept, for a browser that refuses to
  // store it.
  var draftPrefix = "yoyo-decision-draft:" + root + ":";
  var draftsKept = {};
  // decideOpening counts the times the window opened, so that an answer can
  // tell whether the window it was asked from is still the one open.
  var decideOpening = 0;
  // decidedHere is every decision this page decided, left out of the list
  // until the standing stops naming it: a snapshot taken before the act still
  // lists it, and offering it again would ask for a second decision.
  var decidedHere = {};
  var session = null;

  function decisionKey(decision) {
    return decision.kind + ":" + (decision.agent || "") + ":" + decision.id;
  }

  // decisionVersion is the decision's key with the conversation and the
  // digest of the text behind it, which change when another document comes to
  // wait under the same key.
  function decisionVersion(decision) {
    return decisionKey(decision) + "|" + (decision.conversation_id || "") + "|" + (decision.digest || "");
  }

  // decisionName is what a decision keeps while its text changes.
  function decisionName(decision) {
    return decisionKey(decision) + "|" + (decision.conversation_id || "");
  }

  // shownAs is what a decision or an answer carries of the decision drawn: the
  // conversation it was shown from, where it is held in one, and the digest of
  // its text.
  function shownAs(decision, body) {
    if (decision.conversation_id) {
      body.conversation_id = decision.conversation_id;
    }
    body.digest = decision.digest || "";
    return body;
  }

  // draftOf is what is written for a decision and not yet taken: the words in
  // each box, the offered answer chosen, in its own words so that a question
  // asked again with other answers chooses none of them by its number, whether
  // his own words are chosen instead, and the form open.
  function draftOf(decision) {
    var name = decisionName(decision);
    if (!draftsKept[name]) {
      var kept = null;
      try {
        kept = JSON.parse(window.localStorage.getItem(draftPrefix + name));
      } catch (error) {
        // What cannot be read is no draft.
      }
      draftsKept[name] = Object.assign(noDraft(), kept);
    }
    return draftsKept[name];
  }

  function noDraft() {
    return { form: "", decline: "", ask: "", answer: "", chose: "", own: false };
  }

  function keepDraft(decision) {
    var name = decisionName(decision);
    var draft = draftOf(decision);
    try {
      if (draft.decline || draft.ask || draft.answer || draft.chose) {
        window.localStorage.setItem(draftPrefix + name, JSON.stringify(draft));
      } else {
        window.localStorage.removeItem(draftPrefix + name);
      }
    } catch (error) {
      // Kept in this page alone.
    }
  }

  // forgetDrafts lets go of what was written for decisions that no longer wait,
  // on a reading that lists them all. The one drawn keeps its words on screen.
  function forgetDrafts() {
    var standing = model.standing;
    if (!standing || standing.operator_decisions_problem) {
      return;
    }
    var waits = {};
    (standing.operator_decisions || []).forEach(function (decision) { waits[draftPrefix + decisionName(decision)] = true; });
    try {
      for (var at = window.localStorage.length - 1; at >= 0; at -= 1) {
        var key = window.localStorage.key(at);
        if (key.indexOf(draftPrefix) === 0 && !waits[key]) {
          window.localStorage.removeItem(key);
        }
      }
    } catch (error) {
      // They go at a later reading.
    }
  }

  // mayAct is whether this session may decide a decision, as far as the page
  // knows: the dashboard checks it again.
  function mayAct(decision) {
    if (!session || session.acts === undefined) {
      return true;
    }
    var grants = (session.person && session.person.grants) || [];
    return session.acts && (decision.needs || []).every(function (grant) { return grants.indexOf(grant) >= 0; });
  }

  // answerInHand is what "Send this answer" would send: the number of an answer
  // offered, chosen or typed alone, or his own words; and says, which tells him
  // so before he sends it.
  function answerInHand(decision) {
    var draft = draftOf(decision);
    var options = (decision.options || []).map(function (option) { return option.trim(); });
    var quoted = function (at) { return "answer " + at + ": “" + options[at - 1] + "”"; };
    var words = draft.answer.trim();
    if (!draft.own && draft.chose) {
      var number = options.indexOf(draft.chose) + 1;
      return { send: String(number), says: "This sends " + quoted(number) + "." };
    }
    if (words === "" || (options.length > 0 && !draft.own)) {
      return { send: "", says: options.length > 0 ? "Choose an answer, or write your own." : "Write your answer." };
    }
    var typed = /^[+-]?\d+$/.test(words) ? parseInt(words, 10) : 0;
    if (typed >= 1 && typed <= options.length) {
      return { send: words, says: "You typed only the number " + typed + ", so this sends " + quoted(typed) + "." };
    }
    return { send: words, says: "This sends your own words." };
  }

  function waitingDecisions() {
    var standing = model.standing;
    var listed = (standing && standing.operator_decisions) || [];
    var keys = {};
    listed.forEach(function (decision) { keys[decisionVersion(decision)] = true; });
    Object.keys(decidedHere).forEach(function (key) {
      if (!keys[key]) {
        delete decidedHere[key];
      }
    });
    return listed.filter(function (decision) { return !decidedHere[decisionVersion(decision)]; });
  }

  // actButton is one act's button. main is set for the one act the window is
  // for, which is the only solid button in it.
  function actButton(act, text, main) {
    var button = el("button", main ? "main-button" : null, text);
    button.setAttribute("type", "button");
    button.setAttribute("data-act", act);
    button.addEventListener("click", function () { onAct(act); });
    return button;
  }

  // wordsBox is one labelled box under a decision, whose words are kept as they
  // are typed.
  function wordsBox(decision, form, id, label, then) {
    var box = el("div", "decide-form");
    var said = el("label", null, label);
    said.setAttribute("for", id);
    box.appendChild(said);
    var words = el("textarea");
    words.setAttribute("id", id);
    words.setAttribute("data-words-of", form);
    words.value = draftOf(decision)[form];
    words.addEventListener("input", function () {
      draftOf(decision)[form] = words.value;
      if (then) {
        then();
      }
      keepDraft(decision);
    });
    box.appendChild(words);
    return box;
  }

  // answerForm is the answers a question offers, as choices, and the box for
  // the operator's own words, which is always there.
  function answerForm(decision) {
    var form = el("div", "decide-form");
    var draft = draftOf(decision);
    var options = (decision.options || []).map(function (option) { return option.trim(); });
    if (options.indexOf(draft.chose) < 0) {
      draft.chose = "";
    }
    var says = el("p", "decide-sends");
    says.setAttribute("id", "decide-sends");
    says.setAttribute("role", "status");
    var tell = function () { says.textContent = answerInHand(decision).says; };
    var own = null;
    if (options.length > 0) {
      var choices = el("fieldset", "decide-choices");
      choices.appendChild(el("legend", null, "Your answer"));
      var choice = function (id, text, chosen, choose) {
        var line = el("label", "decide-choice");
        var mark = el("input");
        mark.setAttribute("type", "radio");
        mark.setAttribute("name", "decide-choice");
        mark.setAttribute("id", id);
        mark.checked = chosen;
        mark.addEventListener("change", function () {
          choose();
          keepDraft(decision);
          tell();
        });
        line.appendChild(mark);
        line.appendChild(el("span", null, text));
        choices.appendChild(line);
        return mark;
      };
      options.forEach(function (option, at) {
        choice("decide-choice-" + (at + 1), (at + 1) + ". " + option, !draft.own && draft.chose === option, function () {
          draft.chose = option;
          draft.own = false;
        });
      });
      own = choice("decide-choice-own", "In my own words", draft.own, function () {
        draft.own = true;
        draft.chose = "";
      });
      form.appendChild(choices);
    }
    form.appendChild(wordsBox(decision, "answer", "decide-answer", options.length > 0 ? "Your own words" : "Your answer, in your own words", function () {
      if (own && draft.answer.trim() !== "") {
        draft.own = true;
        draft.chose = "";
        own.checked = true;
      }
      tell();
    }));
    tell();
    form.appendChild(says);
    form.appendChild(actButton("answer-send", "Send this answer", true));
    return form;
  }

  // sendingAct is the act in flight on the decision drawn, or "".
  function sendingAct() {
    return decideSending[decideDrawn] ? decideSending[decideDrawn].act : "";
  }

  // drawBusy turns the window's acts off while one on the decision drawn is
  // being sent, with the one
  // pressed saying so and what is written held as it was sent, and brings them
  // back after. The acts on a decision made elsewhere stay off. The buttons
  // stay the same ones, so focus stays on them.
  function drawBusy() {
    var actions = document.getElementById("decide-actions");
    var sending = sendingAct();
    var over = decideGone === "elsewhere";
    Array.prototype.forEach.call(actions.getElementsByTagName("button"), function (button) {
      if (sending) {
        pageWords.turnOff(button, button.getAttribute("data-act") === sending ? "sending" : "");
      } else if (over && ["previous", "next"].indexOf(button.getAttribute("data-act")) < 0) {
        pageWords.turnOff(button, "");
      } else {
        pageWords.turnOn(button);
      }
    });
    Array.prototype.forEach.call(actions.getElementsByTagName("textarea"), function (box) {
      if (sending || over) {
        box.setAttribute("readonly", "");
      } else {
        box.removeAttribute("readonly");
      }
    });
    Array.prototype.forEach.call(actions.getElementsByTagName("input"), function (mark) {
      mark.disabled = Boolean(sending || over);
    });
    renderOutcome();
  }

  // decideHeld is the control under the decision that has the focus, and
  // keepDecideFocus gives the focus on where drawing the window again took that
  // control away: to the same control of the same decision, to Previous or Next
  // on whichever decision they led to, and otherwise to what the last act came
  // to or the window's Close. It never goes to another decision's act.
  function decideHeld() {
    var control = document.activeElement;
    for (var node = control; node; node = node.parentNode) {
      if (node.id === "decide-actions") {
        return {
          control: control, act: control.getAttribute("data-act"), id: control.id, from: control.selectionStart, to: control.selectionEnd,
          decision: decideDrawnDecision && decisionName(decideDrawnDecision)
        };
      }
    }
    return null;
  }

  function keepDecideFocus(held) {
    if (!held || (held.control.isConnected && isShown(held.control))) {
      return;
    }
    var actions = document.getElementById("decide-actions");
    var same = held.id ? document.getElementById(held.id) : Array.prototype.filter.call(actions.getElementsByTagName("button"), function (button) {
      return button.getAttribute("data-act") === held.act;
    })[0];
    if (same && isShown(same) && ((decideDrawnDecision && held.decision === decisionName(decideDrawnDecision)) || held.act === "previous" || held.act === "next")) {
      same.focus();
      if (same.tagName === "TEXTAREA" && same.setSelectionRange) {
        same.setSelectionRange(held.from, held.to);
      }
      return;
    }
    var outcome = document.getElementById("decide-outcome");
    (isShown(outcome) ? outcome : document.getElementById("decide-close")).focus();
  }

  // accountLines is a decision's account in the read model's own words, one
  // part to a line, as yoyo status prints it under the entry.
  function accountLines(account) {
    if (!account) {
      return [];
    }
    var lines = [];
    var add = function (label, text) {
      if (text) {
        lines.push(label + ": " + text);
      }
    };
    add("What changes", account.changes);
    add("Before", account.before);
    add("After", account.after);
    add("Why", account.why + ((account.serves || []).length > 0 ? " (serves " + account.serves.join(", ") + ")" : ""));
    add("If you approve", account.if_approved);
    add("If you decline", account.if_declined);
    add("Why it is yours", account.why_yours);
    if ((account.missing || []).length > 0) {
      lines.push("Not in its record: " + account.missing.join("; "));
    }
    return lines;
  }

  // questionFields is a role's question whole: what it asks, who asks, what it
  // is about, since when, and what the answer lets go ahead.
  function questionFields(decision, account, add) {
    add("Question", decision.question || "not recorded", "card-field-prose");
    add("Asked by", "the " + (decision.asked_by || decision.role) + (decision.agent ? " (agent " + decision.agent + ")" : ""));
    add("About", decision.subject || "not recorded", "card-field-prose");
    if ((decision.work_items || []).length > 0) {
      add("Work item", decision.work_items.map(function (id) {
        var name = itemName(id, "");
        return name && name.indexOf(id) < 0 ? name + " (" + id + ")" : name || id;
      }).join("; "), "card-field-prose");
    }
    add("Waiting since", decision.raised_at && named(decision.raised_at) ? moment(decision.raised_at) : "not recorded");
    add("What your answer lets go ahead", (decision.lets_go || "not recorded") + ". It is told your answer at its next turn; an answer starts no turn.", "card-field-prose");
    add("Why it asks", account.why || decision.detail, "card-field-prose");
    if (account.why_yours) {
      add("Why it is yours", account.why_yours, "card-field-prose");
    }
    if ((account.missing || []).length > 0) {
      add("Not in its record", account.missing.join("; "), "card-field-prose");
    }
    if (decision.conversation_id) {
      add("Conversation", decision.conversation_id, "card-field-id");
    }
    add("Id", decision.id, "card-field-id");
  }

  function decisionFields(decision) {
    var fields = document.getElementById("decide-fields");
    clear(fields);
    var add = function (label, value, className) { fields.appendChild(field(label, value, className)); };
    var account = decision.account;
    if (decision.kind === "concern") {
      questionFields(decision, account || {}, add);
      return;
    }
    add("What", decision.says, "card-field-prose");
    if (account) {
      add("What changes", account.changes, "card-field-prose");
      if (account.before) {
        add("Before", account.before, "card-field-prose");
      }
      if (account.after) {
        add("After", account.after, "card-field-prose");
      }
      add("If you approve", account.if_approved, "card-field-prose");
      add("If you decline", account.if_declined, "card-field-prose");
      add("Why it is yours", account.why_yours, "card-field-prose");
      if ((account.missing || []).length > 0) {
        add("Not in its record", account.missing.join("; "), "card-field-prose");
      }
      if ((account.serves || []).length > 0) {
        add("Serves", account.serves.join(", "), "card-field-id");
      }
    }
    add(decision.kind === "amendment" ? "Document" : decision.kind === "document" ? "Document written" : "Work proposed", decision.subject, "card-field-prose");
    add(decision.kind === "amendment" ? "Proposed change" : decision.kind === "document" ? "The whole document" : "Description", decision.detail, "card-field-prose");
    add("Why", decision.why, "card-field-prose");
    if (decision.asking) {
      add("Why it waits on you", decision.asking, "card-field-prose");
    }
    if (decision.recommendation) {
      var recommendation = decision.recommendation;
      add("The " + recommendation.owner + " recommends", recommendation.verdict + (recommendation.into ? " into " + recommendation.into : "") + ": " + recommendation.reason, "card-field-prose");
    }
    add("Raised by", decision.role + (decision.agent ? " (agent " + decision.agent + ")" : ""));
    if (decision.owner && decision.kind === "amendment") {
      add("Decided under", "the " + decision.owner + "'s authority");
    }
    if (decision.conversation_id) {
      add("Conversation", decision.conversation_id, "card-field-id");
    }
    if (decision.work_item_id) {
      add("Working on", decision.work_item_id, "card-field-id");
    }
    if (decision.raised_at && named(decision.raised_at)) {
      add("Raised", moment(decision.raised_at));
    }
    add("Id", decision.id, "card-field-id");
  }

  function decisionActions(decision, index, total) {
    var actions = document.getElementById("decide-actions");
    clear(actions);
    var answered = decideGone === "answered";
    if (total > 1 || (answered && total > 0)) {
      actions.appendChild(actButton("previous", "Previous"));
      actions.appendChild(actButton("next", "Next"));
    }
    if (answered) {
      drawBusy();
      return;
    }
    // A question is answered rather than approved or declined. A session that
    // may not answer it is shown its choices and what answering needs, and no
    // button that would be refused.
    if (decision.kind === "concern" && !mayAct(decision)) {
      var offered = el("div", "decide-form");
      if ((decision.options || []).length > 0) {
        offered.appendChild(el("p", null, "The answers it offers:"));
        var list = el("ol");
        decision.options.forEach(function (option) { list.appendChild(el("li", null, option.trim())); });
        offered.appendChild(list);
      }
      offered.appendChild(el("p", "decide-needs", "To answer it here, or ask about it first, you need your own dashboard token and permission to decide what this product is for."));
      actions.appendChild(offered);
      return;
    }
    if (decision.kind === "concern") {
      actions.appendChild(answerForm(decision));
    } else {
      actions.appendChild(actButton("approve", "Approve", true));
      actions.appendChild(actButton("decline", "Decline"));
    }
    actions.appendChild(actButton("ask", "Ask first"));
    if (decideForm === "decline") {
      var reason = wordsBox(decision, "decline", "decide-reason", decision.decline_needs_reason ? "Why you are declining it (the record keeps the reason, and a decline without one is refused)" : "Why you are declining it (optional)");
      reason.appendChild(actButton("decline-confirm", "Decline it"));
      actions.appendChild(reason);
    }
    if (decideForm === "ask") {
      var ask = wordsBox(decision, "ask", "decide-question", "Your question for the " + decision.ask_role + " (agent " + decision.ask_agent + "); nothing is decided by asking");
      ask.appendChild(actButton("ask-send", "Send the question"));
      actions.appendChild(ask);
    }
    drawBusy();
  }

  // renderMoved says what became of the decision drawn while it was open.
  function renderMoved() {
    var moved = document.getElementById("decide-moved");
    var says = decideGone === "elsewhere"
      ? "This no longer waits on you: it was already decided or answered elsewhere, or withdrawn. Nothing was sent from here, and what you wrote stays until you leave it."
      : decideChanged === "text" ? "The text changed while you had it open. This is the new text; what you wrote is kept, and nothing was sent."
        : decideChanged === "other" ? "The one you had open no longer waits, and this is another that came to wait under the same number. Nothing was sent." : "";
    if (moved.textContent !== says) {
      moved.textContent = says;
    }
    setHidden(moved, says === "");
  }

  // The outcome stands outside the window's states, so it stays beside the
  // words saying that nothing else waits.
  function renderOutcome() {
    var outcome = document.getElementById("decide-outcome");
    var says = decideOutcome || (sendingAct() ? "Sending…" : "");
    if (outcome.textContent !== says) {
      outcome.textContent = says;
    }
    outcome.className = "decide-outcome" + (decideOutcome && decideRefused ? " decide-refused" : "");
    setHidden(outcome, says === "");
  }

  // renderDecide draws the pop-up from the standing in hand. force redraws the
  // decision shown even where it is the one already drawn, which is what a
  // press does; a poll does not. The focus is kept in the window either way.
  function renderDecide(force) {
    if (!openDecide) {
      return;
    }
    var held = decideHeld();
    drawDecide(force);
    keepDecideFocus(held);
  }

  // A session that is nobody, or may not answer the question drawn, is offered
  // a different token before it presses anything, and any session is offered one once its token is refused.
  function offerAnotherToken() {
    setHidden(document.getElementById("decide-switch"), !(decideByToken || (session && session.acts === false && !session.person) ||
      (decideDrawnDecision && decideDrawnDecision.kind === "concern" && !mayAct(decideDrawnDecision))));
  }

  function drawDecide(force) {
    var standing = model.standing;
    var heading = document.getElementById("decide-heading");
    var note = document.getElementById("decide-note");
    document.getElementById("decide-session").textContent = session ? session.says : "Reading who this session is…";
    renderOutcome();
    offerAnotherToken();
    // Nothing is offered until the page knows who would be acting, so a
    // session that reads only is told so before it presses anything.
    if (!standing || session === null) {
      heading.textContent = "Your decisions";
      note.textContent = "";
      decideDrawn = "";
      decideDrawnDecision = null;
      section("decide", model.standingError ? "error" : "loading", model.standingError, whatToDoAboutTheStanding());
      return;
    }
    var waiting = waitingDecisions();
    if (leftTheList(waiting, standing)) {
      note.textContent = (waiting.length === 0 ? "Nothing else waits on your decision" : waiting.length + " more " + (waiting.length === 1 ? "waits" : "wait") + " on your decision") +
        " · read " + moment(standing.observed_at);
      renderMoved();
      if (force) {
        decisionActions(decideDrawnDecision, -1, waiting.length);
      } else {
        drawBusy();
      }
      section("decide", "ready");
      return;
    }
    decideGone = "";
    if (waiting.length === 0) {
      heading.textContent = "Your decisions";
      note.textContent = "read " + moment(standing.observed_at);
      decideDrawn = "";
      decideDrawnDecision = null;
      if (standing.operator_decisions_problem) {
        section("decide", "error", standing.operator_decisions_problem, whatToDoAboutTheStanding());
        return;
      }
      section("decide", "empty", "Nothing the attention line names as yours waits on your decision, as of " + moment(standing.observed_at) + ".");
      return;
    }
    var index = 0;
    waiting.forEach(function (decision, at) {
      if (decisionKey(decision) === decideShown) {
        index = at;
      }
    });
    var decision = waiting[index];
    var key = decisionKey(decision);
    var version = decisionVersion(decision);
    note.textContent = (index + 1) + " of " + waiting.length + " · read " + moment(standing.observed_at);
    if (!force && version === decideDrawn) {
      return;
    }
    var same = Boolean(decideDrawnDecision) && decisionName(decideDrawnDecision) === decisionName(decision);
    if (!decideDrawnDecision || decisionKey(decideDrawnDecision) !== key) {
      decideChanged = "";
    } else if (decideDrawn !== version) {
      decideChanged = same ? "text" : "other";
    }
    if (!same) {
      decideForm = (key === decideShown && decideStep) || draftOf(decision).form;
    }
    decideStep = "";
    decideShown = key;
    decideDrawn = version;
    if (decideSending[version]) {
      decideForm = decideSending[version].form;
    }
    var missed = decideMissed[version];
    if (missed) {
      delete decideMissed[version];
      decideOutcome = missed.said;
      decideRefused = missed.refused;
      decideByToken = missed.byToken;
      offerAnotherToken();
    }
    decideDrawnDecision = decision;
    heading.textContent = decision.label;
    renderMoved();
    decisionFields(decision);
    decisionActions(decision, index, waiting.length);
    offerAnotherToken();
    section("decide", "ready");
  }

  // leftTheList is whether the decision drawn has left the list and stays
  // drawn: a question answered from here, one whose act is still being sent,
  // and one decided elsewhere. One decided from here, or whose last act is not
  // known to have been taken, gives way to the next.
  function leftTheList(waiting, standing) {
    var drawn = decideDrawnDecision;
    if (!drawn || standing.operator_decisions_problem || waiting.some(function (decision) { return decisionKey(decision) === decisionKey(drawn); })) {
      return false;
    }
    if (decideGone === "" && !sendingAct()) {
      if (decidedHere[decideDrawn] || decideUnknown[decideDrawn]) {
        return false;
      }
      decideGone = "elsewhere";
    }
    return true;
  }

  function onAct(act) {
    // An act decides what was drawn. Where the list has moved on since, the
    // dashboard refuses it if it no longer waits as drawn.
    var decision = decideDrawnDecision;
    if (!decision || sendingAct() || (decideGone && act !== "previous" && act !== "next")) {
      return;
    }
    var waiting = waitingDecisions();
    var draft = draftOf(decision);
    Array.prototype.forEach.call(document.getElementById("decide-actions").getElementsByTagName("textarea"), function (box) {
      draft[box.getAttribute("data-words-of")] = box.value;
    });
    switch (act) {
      case "previous":
      case "next":
        if (waiting.length === 0) {
          return;
        }
        var index = waiting.map(decisionKey).indexOf(decideShown);
        var to = act === "next" ? index + 1 : (index < 0 ? waiting.length : index) - 1;
        decideShown = decisionKey(waiting[(to + waiting.length) % waiting.length]);
        decideDrawnDecision = null;
        // What an act came to stays in view as the reader goes on; a refusal
        // belongs to the decision it was of.
        if (decideRefused) {
          decideOutcome = "";
        }
        decideByToken = false;
        renderDecide(true);
        return;
      case "decline":
      case "ask":
        decideForm = decideForm === act ? "" : act;
        draft.form = decideForm;
        keepDraft(decision);
        renderDecide(true);
        var focus = document.getElementById(act === "decline" ? "decide-reason" : "decide-question");
        if (focus) {
          focus.focus();
        }
        return;
      case "approve":
        send("/api/acts/decide", shownAs(decision, { kind: decision.kind, agent: decision.agent || "", id: decision.id, verdict: "approve" }), decision, act);
        return;
      case "decline-confirm":
        send("/api/acts/decide", shownAs(decision, { kind: decision.kind, agent: decision.agent || "", id: decision.id, verdict: "decline", reason: document.getElementById("decide-reason").value.trim() }), decision, act);
        return;
      case "answer-send":
        var answer = answerInHand(decision);
        if (answer.send === "") {
          decideOutcome = answer.says + " Nothing was sent.";
          decideRefused = true;
          renderOutcome();
          return;
        }
        send("/api/acts/decide", shownAs(decision, { kind: decision.kind, agent: decision.agent || "", id: decision.id, answer: answer.send }), decision, act);
        return;
      case "ask-send":
        send("/api/acts/ask", { kind: decision.kind, agent: decision.agent || "", id: decision.id, question: document.getElementById("decide-question").value.trim() }, decision, act);
        return;
    }
  }

  // send posts one act and says what came back: the verb's own account where
  // it was carried out, the refusal's reason where it was refused, and that it
  // is not known where nothing says (pageWords.actOutcome). A decision carried
  // out leaves the list here at once; one not known to be leaves it once the
  // standing, read again, no longer lists it. What was written stays in its
  // box until an act is taken. A 401 is the token being refused, and sends
  // the page back to asking for it, as every reading does. A 403 is the
  // token's refusal of this act: whoever it is may not do this, and a
  // different token may.
  function send(path, body, decision, act) {
    var current = token();
    var deciding = path === "/api/acts/decide";
    var version = decisionVersion(decision);
    var opening = decideOpening;
    var sending = { act: act, form: decideForm };
    keepDraft(decision);
    decideSending[version] = sending;
    delete decideUnknown[version];
    decideChanged = "";
    renderMoved();
    decideOutcome = "";
    decideRefused = false;
    decideByToken = false;
    drawBusy();
    renderDecide(false);
    // The answer is said in the window where it still shows this decision, or
    // where the decision left the list under the reader and they have begun
    // nothing on the one that took its place. Anywhere else it is kept for when
    // this decision is next drawn, and the window is left as it is.
    var finish = function (said, refusedAct, byToken) {
      var stillAsked = decideSending[version] === sending;
      if (stillAsked) {
        delete decideSending[version];
      }
      if (!refusedAct) {
        if (deciding) {
          decidedHere[version] = true;
          draftsKept[decisionName(decision)] = noDraft();
          keepDraft(decision);
        } else {
          draftOf(decision).ask = draftOf(decision).form = "";
          keepDraft(decision);
        }
      }
      var here = decideDrawn === version;
      if (openDecide && (here || (opening === decideOpening && decideForm === "" && !sendingAct()))) {
        drawBusy();
        decideOutcome = said;
        decideRefused = refusedAct;
        decideByToken = Boolean(byToken);
        if (here && !refusedAct) {
          decideForm = "";
          if (deciding && decision.kind === "concern") {
            decideGone = "answered";
          } else if (deciding) {
            decideDrawnDecision = null;
          }
        }
        render();
        renderDecide(!refusedAct);
        return;
      }
      if (stillAsked) {
        decideMissed[version] = { said: said, refused: refusedAct, byToken: Boolean(byToken) };
      }
      render();
      renderDecide(false);
    };
    pageWords.actOutcome(fetch(pageAddress.under(root, path), {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json", Authorization: "Bearer " + current },
      cache: "no-store",
      body: JSON.stringify(body)
    })).then(function (outcome) {
      var answer = outcome.taken;
      if (outcome.status === 401) {
        forget();
        askForToken("that is not the token this dashboard printed when it started");
      } else if (answer) {
        finish((answer.decided ? "Done as " + answer.person + ": " : "Asked as " + answer.person + ": ") + answer.done + (answer.decided ? "\nThis is recorded." : ""), false);
      } else if (outcome.refused) {
        finish("Refused: " + outcome.refused, true, outcome.status === 403);
      } else if (deciding) {
        decideUnknown[version] = true;
        finish(pageWords.decisionNotKnown(decision, outcome.notKnown), true);
        // One reading beside the page's own clock, which goes on as it was.
        read("/api/standing", current, function (reading) {
          model.standing = reading;
          model.standingError = "";
          render();
        }, function () {});
      } else {
        finish(pageWords.questionNotKnown(decision, outcome.notKnown), true);
      }
    });
  }

  // decideStep is the form the window was asked to open on, "" for none.
  var decideStep = "";

  function showDecide(from, step) {
    openDecide = true;
    decideStep = step || "";
    decideGone = "";
    decideChanged = "";
    decideOpening += 1;
    openers.decide = from || null;
    decideForm = "";
    decideOutcome = "";
    decideByToken = false;
    decideDrawn = "";
    decideDrawnDecision = null;
    session = null;
    renderDecide(true);
    open(decidePopup);
    document.getElementById("decide-close").focus();
    read("/api/session", token(), function (answer) {
      session = answer;
      renderDecide(false);
    }, function (reason) {
      session = { says: "Who this session is could not be read: " + reason };
      renderDecide(false);
    });
  }

  function closeDecide() {
    openDecide = false;
    decideShown = "";
    decideDrawn = "";
    decideDrawnDecision = null;
    decideOutcome = "";
    close(decidePopup, "decide");
  }

  document.getElementById("grouping-close").addEventListener("click", closeGrouping);
  document.getElementById("grouping-backdrop").addEventListener("click", closeGrouping);
  document.getElementById("card-close").addEventListener("click", closeCard);
  document.getElementById("card-backdrop").addEventListener("click", closeCard);
  document.getElementById("report-close").addEventListener("click", closeReport);
  document.getElementById("report-backdrop").addEventListener("click", closeReport);
  document.getElementById("decide-close").addEventListener("click", closeDecide);
  document.getElementById("decide-backdrop").addEventListener("click", closeDecide);
  document.getElementById("decide-switch-token").addEventListener("click", useAnotherToken);
  // Escape closes the pop-up on top: a lane report where one is open, else the
  // card where one is open, on an item or an entry, else the grouping.
  document.addEventListener("keydown", function (event) {
    if (event.key !== "Escape") {
      return;
    }
    if (openReport !== null) {
      closeReport();
    } else if (openDecide) {
      closeDecide();
    } else if (openCard !== null || openEntry !== null) {
      closeCard();
    } else if (openGrouping !== null) {
      closeGrouping();
    }
  });

  // ---- what to do -----------------------------------------------------------

  function whatToDoAboutTheStanding() {
    return "The dashboard asks again every ten seconds. If this stays, yoyo status in the checkout says the same thing with more room, and yoyo doctor says what cannot be read.";
  }

  function whatToDoAboutTheThroughput() {
    return "The dashboard asks again every minute. yoyo status reads the same run records at the terminal and names what could not be read.";
  }

  function whatToDoAboutTheSpend() {
    return "The dashboard asks again every minute. yoyo status --spend 30 prices the same records at the terminal and names what could not be read.";
  }

  // ---- the summary ----------------------------------------------------------

  // The owner summary is the read model's five answers, each line worded by
  // the model; the page adds nothing to them but the button that opens what
  // is behind a line — run records, stop causes, commands — which the summary
  // keeps out of its lines.
  function detailToggle(key, lines) {
    var wrap = el("div", "summary-detail");
    var button = el("button", "detail-toggle", summaryOpen[key] ? "Hide detail" : "Detail");
    button.setAttribute("type", "button");
    button.setAttribute("data-detail", key);
    button.setAttribute("aria-expanded", summaryOpen[key] ? "true" : "false");
    var list = el("ul", "detail-lines");
    lines.forEach(function (line) { list.appendChild(el("li", null, line)); });
    setHidden(list, !summaryOpen[key]);
    button.addEventListener("click", function () {
      summaryOpen[key] = !summaryOpen[key];
      renderSummary();
    });
    wrap.appendChild(button);
    wrap.appendChild(list);
    return wrap;
  }

  function summaryAnswer(answer, at) {
    var item = el("div", "answer" + (answer.unread ? " answer-unread" : ""));
    var heading = el("dt", null, answer.heading);
    item.appendChild(heading);
    var says = el("dd", null);
    says.appendChild(el("p", "answer-says", answer.says));
    if ((answer.detail || []).length > 0) {
      says.appendChild(detailToggle("answer-" + at, answer.detail));
    }
    var entries = answer.entries || [];
    if (entries.length > 0) {
      var list = el("ul", "answer-lines");
      entries.forEach(function (entry, index) {
        var line = el("li", entry.count > 1 ? "grouped" : null);
        line.appendChild(el("span", "answer-line", entry.line));
        // A decision of the owner's carries its account under the line, and a
        // button that opens it whole in the decisions pop-up.
        var account = accountLines(entry.account);
        if (account.length > 0) {
          var parts = el("ul", "account-lines");
          account.forEach(function (part) { parts.appendChild(el("li", null, part)); });
          line.appendChild(parts);
        }
        if (entry.decision) {
          var whole = opener("data-decide", entry.decision, el("button", "detail-toggle", "Read it whole and decide"));
          whole.setAttribute("type", "button");
          whole.addEventListener("click", function () {
            decideShown = entry.decision;
            decideForm = "";
            showDecide({ element: whole, kind: "data-decide", key: entry.decision });
          });
          line.appendChild(whole);
        }
        if ((entry.detail || []).length > 0) {
          line.appendChild(detailToggle("entry-" + at + "-" + index, entry.detail));
        }
        list.appendChild(line);
      });
      says.appendChild(list);
      var more = el("p", "show-all-line");
      says.appendChild(more);
      foldList("summary:" + answer.heading, heading, answer.heading, list, more);
    }
    item.appendChild(says);
    return item;
  }

  function renderSummary() {
    if (!summaryShown) {
      return;
    }
    document.getElementById("summary-today").setAttribute("aria-pressed", summaryPeriod === "today" ? "true" : "false");
    document.getElementById("summary-week").setAttribute("aria-pressed", summaryPeriod === "week" ? "true" : "false");
    var summary = model.summary;
    if (!summary) {
      section("summary", model.summaryError ? "error" : "loading", model.summaryError, whatToDoAboutTheSummary());
      return;
    }
    if (summary.quiet) {
      section("summary", "empty", summary.quiet);
      return;
    }
    section("summary", "ready");
    document.getElementById("summary-since").textContent = "Counted " + summary.since_says + ", in this machine's local time.";
    // A condition refusing every new run start is said ahead of the answers,
    // in the model's own line, and the line goes when the condition clears.
    var stopped = document.getElementById("summary-stopped");
    stopped.textContent = summary.starts_stopped ? summary.starts_stopped.line : "";
    setHidden(stopped, !summary.starts_stopped);
    var answers = document.getElementById("summary-answers");
    clear(answers);
    // The decisions answer is not drawn: Waiting on you, the first section,
    // is that answer, and `yoyo status` keeps printing it.
    [summary.landed, summary.published, summary.moving, summary.blocked, summary.failures, summary.cost].forEach(function (answer, at) {
      if (answer) {
        answers.appendChild(summaryAnswer(answer, at));
      }
    });
  }

  function whatToDoAboutTheSummary() {
    return "The dashboard asks again every ten seconds. yoyo status opens with the same summary at the terminal, and yoyo status --detail prints what is behind each line.";
  }

  function chooseSummaryPeriod(period) {
    if (period === summaryPeriod) {
      return;
    }
    summaryPeriod = period;
    summaryOpen = {};
    model.summary = null;
    model.summaryError = "";
    renderSummary();
    var current = token();
    if (current !== "") {
      window.clearTimeout(timers.summary);
      delays.summary = every.summary;
      refresh("summary", current);
    }
  }

  if (summaryShown) {
    document.getElementById("summary-today").addEventListener("click", function () { chooseSummaryPeriod("today"); });
    document.getElementById("summary-week").addEventListener("click", function () { chooseSummaryPeriod("week"); });
  }

  // ---- the page -------------------------------------------------------------

  function render() {
    if (!model.standing) {
      // Nothing has been read yet. Until the first standing arrives the page is
      // loading; if the first reading failed there is nothing to show but the
      // failure, so the page says that in full and keeps asking.
      if (!model.standingError) {
        show("loading");
        return;
      }
      problem.textContent = model.standingError;
      remedy.textContent = whatToDoAboutTheStanding();
      show("error");
      return;
    }
    show("ready");
    forgetDrafts();
    openAddressed();
    still(drawSections);
    // An open grouping, and an open entry card, are drawn again from the
    // reading just taken, so each stays as live as what it was opened from.
    renderGrouping();
    renderEntry();
    refreshCard();
    renderDecide(false);
  }

  function drawSections() {
    renderHeader();
    renderYours();
    renderEpics();
    renderSummary();
    renderUnderWay();
    renderRoles();
    renderWaiting();
    renderFactory();
    renderReports();
    renderQueues();
    renderSpend();
    renderThroughput();
    renderManagers();
    renderInterventions();
    renderRaised();
    renderMCP();
    renderIntake();
    renderOutOfDate();
    foldEmptySections();
    renderProblemsLink(model.standing);
  }

  // lent is what the view of every work item draws and reads with
  // (work-items.js), so that its rows, its lists and its requests behave as the
  // rest of the page does.
  var lent = {
    read: function (path, current, onBody, onFailure) { read(path, current, onBody, onFailure); },
    still: still,
    itemOpener: itemOpener,
    runFacts: function (run) {
      return [duration(run.elapsed) + " elapsed, " + spendOf(run), "run " + run.run_id + ", started " + moment(run.started_at)].concat(liveFacts(run));
    },
    foldShownList: foldShownList,
    under: function (address) { return pageAddress.under(root, address); },
    drawn: function () { foldEmptySections(); refreshCard(); }
  };

  // ---- the token ------------------------------------------------------------

  function token() {
    try {
      return window.localStorage.getItem(storageKey) || "";
    } catch (error) {
      return "";
    }
  }

  function remember(value) {
    try {
      window.localStorage.setItem(storageKey, value);
    } catch (error) {
      // Storage refused (a private window, say): the token is held for this
      // page load only, and the page asks again on the next one.
    }
  }

  function forget() {
    try {
      window.localStorage.removeItem(storageKey);
    } catch (error) {
      // Nothing to forget where nothing could be kept.
    }
  }

  function stopAsking() {
    generation += 1;
    Object.keys(timers).forEach(function (name) { window.clearTimeout(timers[name]); });
    timers = {};
    window.clearTimeout(documentsTimer);
    workItemsView.stop();
  }

  // closeEverything closes every pop-up and forgets what opened each, without
  // giving focus back to it: it is for a page that is starting over or asking
  // for a token, where the sign-in field or the page itself takes the focus.
  function closeEverything() {
    openGrouping = null;
    openCard = null;
    openEntry = null;
    openReport = null;
    openers = { grouping: null, card: null, report: null, decide: null };
    openersByKey = {};
    openDecide = false;
    decideShown = "";
    decideDrawn = "";
    decideDrawnDecision = null;
    decideSending = {};
    decideMissed = {};
    decideOutcome = "";
    decideRefused = false;
    decideByToken = false;
    setHidden(decidePopup, true);
    setHidden(groupingPopup, true);
    setHidden(cardPopup, true);
    setHidden(reportPopup, true);
  }

  // askForToken closes whatever is open over the page first, so the sign-in
  // form it shows is the only thing asking anything of the reader.
  function askForToken(note) {
    stopAsking();
    closeEverything();
    setHidden(switchToken, true);
    signinNote.textContent = note || "";
    tokenField.value = "";
    show("signin");
    tokenField.focus();
  }

  // useAnotherToken is the way to sign in again with a different token,
  // offered in the header of a page holding one and beside a refusal the token
  // caused. It clears the stored token, so no reading goes on asking with it,
  // and asks for the next; the token entered is stored in its place and every
  // request from then on carries it.
  function useAnotherToken() {
    forget();
    askForToken("The token this page held has been cleared. Paste the token to use instead: your own dashboard token approves, declines, answers, and asks from here, and the shared one reads only.");
  }

  switchToken.addEventListener("click", useAnotherToken);

  // ---- fetching ---------------------------------------------------------------

  // read asks for one reading with the token and hands back the body, or the
  // reason there is none, with the status where there was one. A 401 is the
  // token being wrong — a mistyped one and a restarted dashboard look the same
  // — and sends the page back to asking for it rather than being reported as a
  // failure of the read model.
  function read(path, current, onBody, onFailure) {
    fetch(pageAddress.under(root, path), {
      headers: { Accept: "application/json", Authorization: "Bearer " + current },
      cache: "no-store"
    })
      .then(function (response) {
        if (response.status === 401) {
          forget();
          askForToken("that is not the token this dashboard printed when it started");
          return null;
        }
        return response.json().then(function (body) {
          if (!response.ok) {
            onFailure((body && body.error) || (response.status + " " + response.statusText), response.status);
            return null;
          }
          return body;
        }, function () {
          onFailure(pageWords.unreadable, response.status);
          return null;
        });
      })
      .then(function (body) {
        if (body) {
          onBody(body);
        }
      })
      .catch(function () {
        onFailure(pageWords.unreachable);
      });
  }

  // refresh asks for one reading, and once it is answered schedules the next
  // ask: on the reading's ordinary clock after a quick answer, and after
  // double the last wait, up to the ceiling, after a slow or failed one. A
  // 401 schedules nothing, because the page has gone back to asking for the
  // token.
  function refresh(name, current) {
    var mine = generation;
    var asked = Date.now();
    // A summary asked for one period and answered after the reader chose the
    // other is dropped, and the chain the new choice started is the one that
    // goes on asking.
    var period = summaryPeriod;
    var superseded = function () { return name === "summary" && period !== summaryPeriod; };
    var answered = function (backOff) {
      if (mine !== generation || superseded()) {
        return;
      }
      delays[name] = backOff ? Math.min(delays[name] * 2, ceiling[name]) : every[name];
      timers[name] = window.setTimeout(function () { refresh(name, current); }, delays[name]);
    };
    read(name === "summary" ? "/api/summary?since=" + period : "/api/" + name, current, function (reading) {
      if (superseded()) {
        return;
      }
      answered(Date.now() - asked > slowAnswer);
      model[name] = reading;
      model[name + "Error"] = "";
      render();
    }, function (reason) {
      if (superseded()) {
        return;
      }
      answered(true);
      model[name + "Error"] = reason;
      render();
    });
  }

  // documentsDue puts how many design documents need an update or a review,
  // and how many of them contradict another document, beside the link to
  // their page, as words, asked when the page starts and
  // every minute after; a reading that fails leaves the link with no number.
  var documentsTimer = null;
  function documentsDue(current) {
    window.clearTimeout(documentsTimer);
    var due = document.getElementById("documents-due");
    var again = function () {
      documentsTimer = window.setTimeout(function () { documentsDue(current); }, 60000);
    };
    read("/api/documents", current, function (reading) {
      // Documents found contradicting another document are
      // counted beside the number due, among which they are counted too.
      due.textContent = "(" + reading.due + " due" +
        (reading.contradicted > 0 ? ", " + reading.contradicted + " contradicting another document" : "") + ")";
      again();
    }, function () {
      due.textContent = "";
      again();
    });
  }

  function start(current) {
    model = { standing: null, standingError: "", summary: null, summaryError: "", throughput: null, throughputError: "", spend: null, spendError: "", accomplishment: null, accomplishmentError: "" };
    summaryOpen = {};
    // A page starting over — a token just entered — opens with nothing over it.
    closeEverything();
    decidedHere = {};
    setHidden(switchToken, false);
    stopAsking();
    delays = { standing: every.standing, summary: every.summary, throughput: every.throughput, spend: every.spend };
    render();
    refresh("standing", current);
    if (summaryShown) {
      refresh("summary", current);
    }
    refresh("throughput", current);
    refresh("spend", current);
    documentsDue(current);
    workItemsView.start(current, lent);
  }

  signin.addEventListener("submit", function (event) {
    event.preventDefault();
    var entered = tokenField.value.trim();
    if (entered === "") {
      return;
    }
    remember(entered);
    start(entered);
  });

  var held = token();
  if (held !== "") {
    start(held);
  } else {
    askForToken("");
  }
})();
