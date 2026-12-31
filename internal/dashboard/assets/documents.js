// The Design Documents page's script: hold the token, read /api/documents with
// it, and draw the document tree (docs/designs/documents-pass.md, decision
// 17). Every branch opens and closes with a caret and starts closed below
// level 1; a summary at the top says how much needs work, how much of that
// can be worked now and how much is held until epic mode ends, each with its
// size; each branch counts what needs work under it and how much of that is
// held, as the read model counts it; a held document says how it is
// released; filters show only documents needing review, found wrong,
// or either, a switch shows only what can be worked now, and the filter the
// tree beside a document has (document-filter.js) shows documents by their
// labels, each parent of a match kept in quieter text. Each line shows
// the document's labels first, in the read model's words, then its size against
// its level's limit and, in words, where it stands against the code. Its name is a link to the dashboard's own page
// for that document, opened in a tab of its own; nothing here listens for a
// click on it, so a click with Cmd, Ctrl or the middle button is the
// browser's. Above the tree it lists the documents epic mode keeps waiting,
// with who has to act next.
//
// The token is the main page's, held under the same local storage key on the
// same origin, and the same rules hold as there (dashboard.js): the token goes
// in the Authorization header of a request to this origin and nowhere else,
// every value goes into the page through textContent, and nothing here sets a
// style. Each state is written as words beside its colour, so nothing on the
// page is told apart by colour alone.
//
// The reading is a snapshot the dashboard builds once a minute, so the page
// asks for it when it opens and every minute after; while the dashboard is
// still building its first, it asks again sooner. A branch the operator opened
// or closed stays so across those readings.

(function () {
  "use strict";

  // The address this page and its readings sit under (page-address.js).
  var root = pageAddress.root(window.location && window.location.pathname, 0);

  var storageKey = "yoyo-dashboard-token";
  var every = 60000;
  var soon = 10000;

  var page = document.getElementById("page");
  var signin = document.getElementById("signin");
  var signinNote = document.getElementById("signin-note");
  var tokenField = document.getElementById("token");
  var switchToken = document.getElementById("switch-token");
  var groups = document.getElementById("documents-groups");
  var tree = document.getElementById("documents-tree");
  var filter = document.getElementById("documents-filter");
  var workable = document.getElementById("documents-workable");

  var reading = null;
  var timer = null;
  var generation = 0;
  // opened holds what the operator set each branch to, by id: true open,
  // false closed. A branch not in it takes its first look.
  var opened = {};
  // openedFiltered is the same while anything narrows the tree, so clearing it
  // puts back the branches as they were.
  var openedFiltered = {};
  var byLabel = documentFilter.make({
    root: root, place: "yoyo-documents-list-filter", token: token,
    changed: function () { narrowed(); }
  });

  // The states a document's line can be in, in words: its standing against
  // the code ("needs update", "needs review", "current"), or, for one that
  // describes no code, that there is nothing to check it against.
  var noCode = "covers no code";

  function text(id, words) {
    document.getElementById(id).textContent = words;
  }

  function setHidden(element, hidden) {
    if (hidden) {
      element.setAttribute("hidden", "");
    } else {
      element.removeAttribute("hidden");
    }
  }

  function show(state) {
    page.setAttribute("data-state", state);
  }

  function make(tag, className, words) {
    var element = document.createElement(tag);
    if (className) {
      element.setAttribute("class", className);
    }
    if (words !== undefined) {
      element.textContent = words;
    }
    return element;
  }

  function empty(element) {
    while (element.firstChild) {
      element.removeChild(element.firstChild);
    }
  }

  function plural(count, one, many) {
    return count === 1 ? "1 " + one : count + " " + many;
  }

  // ---- the token -------------------------------------------------------------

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
      // Storage refused: the token is held for this page load only.
    }
  }

  function forget() {
    try {
      window.localStorage.removeItem(storageKey);
    } catch (error) {
      // Nothing to forget where nothing could be kept.
    }
  }

  function askForToken(note) {
    generation += 1;
    window.clearTimeout(timer);
    setHidden(switchToken, true);
    signinNote.textContent = note || "";
    tokenField.value = "";
    show("signin");
    tokenField.focus();
  }

  switchToken.addEventListener("click", function () {
    forget();
    askForToken("The token this page held has been cleared. Paste the token to use instead.");
  });

  // ---- reading ---------------------------------------------------------------

  function read(current) {
    var mine = generation;
    fetch(root + "api/documents", {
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
            throw new Error((body && body.error) || (response.status + " " + response.statusText));
          }
          return body;
        }, function () {
          throw new Error(response.status + " " + response.statusText + ", and the answer was not JSON");
        });
      })
      .then(function (body) {
        if (body && mine === generation) {
          reading = body;
          draw();
          schedule(current, every);
        }
      })
      .catch(function (error) {
        if (mine !== generation) {
          return;
        }
        failed(error.message.indexOf("Failed to fetch") >= 0 || error.name === "TypeError"
          ? "the dashboard could not be reached (" + error.message + "); the yoyo dashboard process may have stopped"
          : error.message);
        schedule(current, reading ? every : soon);
      });
  }

  function schedule(current, wait) {
    window.clearTimeout(timer);
    timer = window.setTimeout(function () { read(current); }, wait);
  }

  function failed(reason) {
    if (reading) {
      var banner = document.getElementById("documents-stale");
      banner.textContent = "The latest reading failed, so this is the one before it: " + reason;
      setHidden(banner, false);
      return;
    }
    text("problem", reason);
    text("remedy", "This page asks again in ten seconds; reloading it asks now.");
    show("error");
  }

  // ---- drawing ---------------------------------------------------------------

  function draw() {
    show("ready");
    setHidden(document.getElementById("documents-stale"), true);
    text("observed-at", pageWords.moment(reading.observed_at));
    var due = reading.needs_update + reading.needs_review;
    var summary = due === 0
      ? "No document needs work"
      : plural(due, "document needs", "documents need") + " work: " +
        reading.needs_update + " found wrong and " + reading.needs_review + " to review";
    if (due > 0 && reading.epic_mode) {
      // Held documents are counted apart, each count with the size of the
      // documents in it (decision 16).
      summary += ". " + reading.workable_now + " of them can be worked now (" + bytes(reading.workable_bytes) + "), and " +
        (reading.waiting_for_epics === 1
          ? "1 is held until epic mode ends because no open epic covers it"
          : reading.waiting_for_epics + " are held until epic mode ends because no open epic covers them") +
        " (" + bytes(reading.held_bytes) + ")" +
        (reading.held_release ? "; " + reading.held_release : "");
    } else if (due > 0) {
      summary += ", and all of them can be worked now";
    }
    summary += ". " + plural(reading.current, "document that covers code is", "documents that cover code are") +
      " current. Read at commit " + String(reading.commit).slice(0, 12) + "." +
      (reading.contradicted > 0
        ? " " + plural(reading.contradicted, "document contradicts", "documents contradict") +
          " another document; nothing is refused for it."
        : "") +
      (reading.uncovered_code > 0
        ? " " + plural(reading.uncovered_code, "code file has", "code files have") +
          " no part description; yoyo document uncovered lists them."
        : "");
    text("documents-summary", summary);
    var epics = document.getElementById("documents-epics");
    var unread = [reading.scope_problem, reading.marks_problem].filter(Boolean);
    epics.textContent = unread.join(". ");
    setHidden(epics, unread.length === 0);
    var links = document.getElementById("documents-links");
    links.textContent = reading.link_problem ? "There are no Open links: " + reading.link_problem : "";
    setHidden(links, !reading.link_problem);

    empty(groups);
    drawHeld();
    drawTree();
    byLabel.read();
  }

  // The documents epic mode keeps waiting because they serve none of the open
  // epics, above the tree, each with who has to act next in words.
  function drawHeld() {
    var held = reading.held || [];
    if (held.length === 0 && !reading.held_problem) {
      return;
    }
    var group = make("section", "documents-group");
    group.appendChild(make("h3", "", "Kept waiting for the epics: each serves none of the open epics (" + held.length + ")"));
    if (reading.held_problem) {
      group.appendChild(make("p", "footnote", "The documents kept waiting could not be read: " + reading.held_problem));
    }
    var list = make("ul", "documents-list");
    held.forEach(function (each) {
      var item = make("li", "document-entry document-kept-waiting tone-waiting edge-waits");
      var title = make("p");
      // A document the operator answered to keep names nobody to act.
      if (each.kept) {
        title.appendChild(pageWords.stateWord("kept by your answer", "waiting"));
      } else {
        title.appendChild(pageWords.stateWord("kept waiting", "waiting"));
      }
      title.appendChild(make("strong", "", each.title || "a document with no title recorded"));
      title.appendChild(document.createTextNode(" (" + each.document_id + ", " + each.write_id + ")"));
      item.appendChild(title);
      item.appendChild(make("p", "", each.says + "."));
      list.appendChild(item);
    });
    group.appendChild(list);
    groups.appendChild(group);
  }

  // ---- the tree --------------------------------------------------------------

  // stateOf is a line's state in words: its standing against the code, or that
  // it covers no code and so has nothing to be checked against.
  function stateOf(line) {
    return line.standing ? line.standing.state : noCode;
  }

  // isHeld is whether the read model marked a document held until epic mode
  // ends (decision 16): it sends how a held one is released, and nothing for
  // any other.
  function isHeld(line) {
    return !!line.standing && !!line.standing.held_says;
  }

  // matches is whether a document's line passes the filters and the switch.
  function matches(line) {
    if (!byLabel.holds(line.document.id)) {
      return false;
    }
    var state = stateOf(line);
    var due = state === "needs update" || state === "needs review";
    if (workable.checked && !(due && line.standing.workable_now)) {
      return false;
    }
    switch (filter.value) {
      case "needs review":
      case "needs update":
        return state === filter.value;
      case "either":
        return due;
    }
    return true;
  }

  function filtering() {
    return filter.value !== "all" || workable.checked || byLabel.on();
  }

  // drawTree hangs every document from its parent, the overview at the top.
  // A document that names no parent, or one whose parents do not lead up to a
  // document naming none, is drawn under a branch of its own for what is not
  // placed yet. Every document is drawn once, however its parents run.
  function drawTree() {
    empty(tree);
    var standing = {};
    (reading.documents || []).forEach(function (each) { standing[each.id] = each; });
    var all = reading.tree || [];
    var lines = {};
    all.forEach(function (each) {
      lines[each.id] = { document: each, standing: standing[each.id] || null };
    });
    var children = {};
    all.forEach(function (each) {
      if (each.parent && each.parent !== each.id && lines[each.parent]) {
        (children[each.parent] = children[each.parent] || []).push(each.id);
      }
    });
    var drawn = {};
    function grow(id) {
      drawn[id] = true;
      var line = lines[id];
      var under = (children[id] || []).filter(function (child) {
        if (drawn[child]) {
          return false;
        }
        drawn[child] = true;
        return true;
      });
      line.children = under.map(grow);
      line.matches = matches(line);
      line.kept = line.matches || line.children.some(function (child) { return child.kept; });
      line.due = line.children.reduce(function (count, child) { return count + child.due; },
        stateOf(line) === "needs update" || stateOf(line) === "needs review" ? 1 : 0);
      // How many held documents sit here and below is the read model's.
      line.held = line.document.held_below || 0;
      return line;
    }
    var roots = [];
    if (reading.overview && lines[reading.overview]) {
      roots.push(grow(reading.overview));
    }
    var unplaced = { label: "Not placed in the document tree yet", id: "(not placed)", children: [] };
    // Each document naming no parent the tree holds starts a branch there,
    // with whatever hangs from it.
    all.forEach(function (each) {
      if (!drawn[each.id] && !(each.parent && each.parent !== each.id && lines[each.parent])) {
        unplaced.children.push(grow(each.id));
      }
    });
    // Whatever is left hangs from a loop of parents: it is put with what is
    // not placed, where it can still be read.
    all.forEach(function (each) {
      if (!drawn[each.id]) {
        unplaced.children.push(grow(each.id));
      }
    });
    if (unplaced.children.length > 0) {
      unplaced.kept = unplaced.children.some(function (child) { return child.kept; });
      unplaced.due = unplaced.children.reduce(function (count, child) { return count + child.due; }, 0);
      unplaced.held = reading.unplaced_held || 0;
      roots.push(unplaced);
    }
    var any = false;
    roots.forEach(function (top) {
      if (top.kept) {
        tree.appendChild(node(top, 0));
        any = true;
      }
    });
    if (!any) {
      tree.appendChild(make("li", "footnote", all.length === 0
        ? "No document is recorded in the tree yet."
        : "No document matches what is chosen above."));
    }
  }

  // isOpen is whether a branch is drawn open: as the operator left it, and
  // otherwise open at the top and closed below level 1. While a filter or the
  // switch is chosen, every branch holding a match is open, so it is seen.
  function isOpen(id, depth) {
    var held = filtering() ? openedFiltered : opened;
    if (Object.prototype.hasOwnProperty.call(held, id)) {
      return held[id];
    }
    return filtering() || depth === 0;
  }

  function node(line, depth) {
    var item = make("li", "tree-node" + (line.document && !line.matches ? " tree-quiet" : ""));
    var head = make("div", "tree-line");
    var kept = line.children.filter(function (child) { return child.kept; });
    var id = line.document ? line.document.id : line.id;
    var open = isOpen(id, depth);
    if (kept.length > 0) {
      var caret = make("button", "tree-caret", open ? "▾" : "▸");
      caret.setAttribute("type", "button");
      caret.setAttribute("aria-expanded", open ? "true" : "false");
      caret.setAttribute("aria-label", (open ? "Close" : "Open") + " the documents under " +
        (line.document ? line.document.title || id : line.label));
      caret.addEventListener("click", function () {
        (filtering() ? openedFiltered : opened)[id] = !open;
        drawTree();
      });
      head.appendChild(caret);
    } else {
      head.appendChild(make("span", "tree-caret", ""));
    }
    var body = line.document ? entry(line) : make("p", "tree-branch", line.label);
    // How many documents are directly under it is the read model's, in the same
    // short words as the tree on a document's own page, with its sentence behind.
    var underSays = line.document ? line.document.directly_under_says : reading.unplaced_under_says;
    if (underSays) {
      var count = make("p", "tree-count", "");
      count.appendChild(pageWords.shortCount(pageWords.underIt(underSays), underSays));
      count.appendChild(document.createTextNode((line.due > 0 ? "; " + line.due + " here and below " + (line.due === 1 ? "needs" : "need") + " work" +
          (line.held > 0 ? ", of which " + line.held + " " + (line.held === 1 ? "is" : "are") + " held until epic mode ends." : ".") : ".")));
      body.appendChild(count);
    }
    if (line.document && !line.matches) {
      body.appendChild(make("p", "tree-count", "Here because a document below it matches; it does not match itself."));
    }
    head.appendChild(body);
    item.appendChild(head);
    if (kept.length > 0 && open) {
      var list = make("ul", "document-tree");
      kept.forEach(function (child) { list.appendChild(node(child, depth + 1)); });
      item.appendChild(list);
    }
    return item;
  }

  // contradiction is one contradiction as the line of the document that says
  // here shows it, both passages quoted, followed by more.
  function contradiction(other, here, there, commit, more) {
    return make("p", "document-contradiction", "Contradicts " + other +
      ": this document says \u201c" + here + "\u201d, where " + other +
      " says \u201c" + there + "\u201d (read at " + String(commit).slice(0, 12) + ")." + more);
  }

  // againstTheCode is a line of its own for where a document stands against its
  // code in words, or null where there is nothing to say. One behind the code
  // says what the check found under its label's own words; one only planned says
  // what was found of the plan, never that it is checked or behind.
  function againstTheCode(line, isPlanned) {
    var standing = line.standing;
    var state = standing && standing.code_state;
    var says = make("p", "document-check");
    if (state === "needs update") {
      says.textContent = (isPlanned ? pageWords.wrongWithThePlan : pageWords.behindTheCode) + ": " +
        (standing.found ? "" : (isPlanned ? standing.plan_finding : standing.code_finding + ".") || "");
      if (standing.found) {
        says.appendChild(pageWords.foundUntrue(standing.found, function (to) { return pageAddress.under(root, to); }));
      }
    } else if (isPlanned) {
      if (state !== "needs review") {
        return null;
      }
      says.textContent = "It needs a review. " + (standing.plan_finding || "");
    } else if (!standing && line.document.covers) {
      says.textContent = "Where it stands against the code is not known, because its header could not be read.";
    } else if (!state) {
      says.textContent = "It covers no code, so it is not checked against the code.";
    } else {
      says.textContent = "Checked against the code: " + state + ". Last check: " + standing.code_finding + ".";
    }
    return says;
  }

  // entry is one document's line: its labels first, its name as a link to its
  // own page, its size against its limit, and what its last check found, with the Compare and Open links the page has always had.
  function entry(line) {
    var each = line.document;
    var labels = each.labels || [];
    var isPlanned = labels.some(function (label) { return label.state === "planned"; });
    // The edge has the colour of the first state word, and is dotted while epic
    // mode holds the document.
    var tone = labels.length > 0 ? pageWords.labelTones[labels[0].state] : isHeld(line) ? "waiting" : "";
    var item = make("div", "document-entry" + (tone ? " tone-" + tone : "") + (isHeld(line) ? " edge-waits" : labels.length === 1 && pageWords.isYours(labels[0]) ? " edge-yours" : ""));
    var title = make("p");
    labels.forEach(function (label) {
      // A new version he has to approve opens the document's page where he does.
      title.appendChild(pageWords.isYours(label) ? yours(each, label) : pageWords.label(label));
      title.appendChild(document.createTextNode(" "));
    });
    if (isHeld(line)) {
      title.appendChild(pageWords.stateWord("held until epic mode ends", "waiting"));
    }
    // The name opens the document's own page in a tab of its own. Nothing here
    // listens for a click on it, so Cmd, Ctrl or the middle button are the
    // browser's to handle.
    var name = make("a", "document-name", each.title || each.id);
    name.setAttribute("href", pageAddress.under(root, each.address));
    name.setAttribute("target", "_blank");
    name.setAttribute("rel", "noopener");
    title.appendChild(name);
    title.appendChild(document.createTextNode(" (" + each.kind + ", level " + each.level + ") "));
    title.appendChild(make("span", "document-path", each.path));
    item.appendChild(title);
    item.appendChild(make("p", "document-size", size(each)));
    // A problem with where the document sits in the tree, with who fixes it,
    // in the server's words.
    (each.problems || []).forEach(function (problem) {
      item.appendChild(make("p", "tree-problem", "Tree problem: " + problem.says + " Who fixes it: " + problem.fixed_by));
    });
    // A contradiction between two product documents marks neither, so it is no
    // part of either's standing, and each of the two says it from its side.
    (reading.unmarked || []).forEach(function (found) {
      if (found.lower !== each.id && found.upper !== each.id) {
        return;
      }
      var lower = found.lower === each.id;
      item.appendChild(contradiction(lower ? found.upper : found.lower,
        lower ? found.lower_passage : found.upper_passage, lower ? found.upper_passage : found.lower_passage, found.commit,
        " Neither is marked to change, because both are product documents; the Lead Product Manager, who owns both, moves it next."));
    });
    labels.forEach(function (label) {
      if (label.detail) {
        item.appendChild(make("p", "document-detail", label.detail));
      }
    });
    var stands = againstTheCode(line, isPlanned);
    if (stands) {
      item.appendChild(stands);
    }
    var standing = line.standing;
    if (!standing) {
      return item;
    }
    // Why its mark is in question is a reason of its own, and no result of a
    // check against the code.
    [standing.untrue_by_reading, standing.mark_question].filter(Boolean).forEach(function (says) {
      item.appendChild(make("p", "document-mark", says));
    });
    // A held document says how it is released, in the words the server gives.
    if (isHeld(line)) {
      item.appendChild(make("p", "document-held", "This document is " + standing.held_says + "."));
    }
    if (!isPlanned && (standing.late_days > 0 || standing.changes > 0)) {
      item.appendChild(make("p", "", plural(standing.late_days, "day", "days") + " late, with " +
        plural(standing.changes, "commit", "commits") + " to the code it covers since it was last checked."));
    }
    // Each contradiction is quoted, both passages, beside the document.
    (standing.contradictions || []).forEach(function (found) {
      item.appendChild(contradiction(found.upper, found.lower_passage, found.upper_passage, found.commit, ""));
    });
    var actions = make("p");
    if (standing.compare_url) {
      actions.appendChild(link(standing.compare_url, "Compare the changes since"));
    }
    if (standing.open_url) {
      if (actions.firstChild) {
        actions.appendChild(document.createTextNode(" · "));
      }
      actions.appendChild(link(standing.open_url, "Open in " + (reading.editor === "cursor" ? "Cursor" : "VS Code")));
    }
    if (actions.firstChild) {
      item.appendChild(actions);
    }
    return item;
  }

  function yours(each, label) {
    var to = make("a", "item-open");
    to.setAttribute("href", pageAddress.under(root, each.address) + "?panel=waiting");
    to.setAttribute("target", "_blank");
    to.setAttribute("rel", "noopener");
    to.appendChild(pageWords.label(label));
    return to;
  }

  // bytes is a size in words.
  function bytes(count) {
    return Number(count || 0).toLocaleString("en-US") + " bytes";
  }

  // size is the document's text below its header against its level's limit,
  // in words, saying so where it is over.
  function size(each) {
    if (each.bytes < 0) {
      return "Its size could not be read: " + (each.size_problem || "no reason was given") + ".";
    }
    var words = each.bytes.toLocaleString("en-US") + " of the " + each.limit.toLocaleString("en-US") +
      " bytes a level " + each.level + " document may hold below its header";
    return each.bytes > each.limit ? words + "; it is over its limit, so it is split rather than added to." : words + ".";
  }

  function link(address, words) {
    var anchor = make("a", "page-link", words);
    anchor.setAttribute("href", address);
    anchor.setAttribute("rel", "noopener noreferrer");
    return anchor;
  }

  [filter, workable].forEach(function (control) {
    control.addEventListener("change", narrowed);
  });

  // narrowed draws the tree again once what narrows it has changed, every branch
  // holding a match open.
  function narrowed() {
    openedFiltered = {};
    if (reading) {
      drawTree();
    }
  }

  document.getElementById("documents-controls").addEventListener("submit", function (event) {
    event.preventDefault();
  });

  function start(current) {
    generation += 1;
    reading = null;
    setHidden(switchToken, false);
    show("loading");
    read(current);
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
