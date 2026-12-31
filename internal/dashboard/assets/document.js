// The page for one design document, at /documents/<id>, which each name on
// the Design Documents page's tree links to: hold the token, read
// /api/documents/<id> with it, and show the document's header and its text
// with the commit they were read at, in one of two views
// (docs/designs/documents-pass-what-is-shown.md, Formatted and Raw). Under
// its heading, above both views, a line links to the document's parent, or
// says in words why there is no parent to link to.
//
// Formatted is the text as headings, lists, tables, code and links, and is
// what the page opens on; Raw is the text exactly as written. The switch
// above the text changes between them and keeps the choice in the address,
// as ?view=raw, so a reload or a copied link opens the same view. Formatted
// needs markdown-it, a pinned file the dashboard serves itself and loads only
// where it matches its record (markdownlib.go); without it the page shows Raw
// and says the formatted view is not available.
//
// The formatted view is built from markdown-it's parsed tokens with
// createElement and text nodes, never by handing the page HTML, and the
// library runs with HTML turned off, so anything in a document that looks like
// HTML is text. A link becomes a link only where it is http or https, which
// opens in a tab of its own; a heading on this page; or a relative path to a
// document the reading lists, which leads to that document's own page.
// Anything else is shown as its text.
//
// The page is also where an owner reads the document as the product's
// specification (docs/designs/document-tree-as-the-specification.md, section
// 7). Beside the text it draws the document tree from the Design Documents
// reading, /api/documents, with what is unsettled under each branch and the
// tree's problems with who fixes each, and search over the titles and text of
// every document in the tree, which the dashboard works out
// (/api/document-search). In the formatted view each paragraph and list entry is
// a passage, reached by Tab in reading order and selected by a click or Enter;
// a right click on a passage, or the one small button the selected passage
// shows, opens a menu of what can be done with it, a passage in an agreed
// section is marked Agreed, and a passage is named in words, never by its address,
// which is its heading and its place under it and is used only in links. The
// place last read is kept in this browser and returned to, with no passage
// selected and no thread shown.
//
// A passage with a thread, or with words written about it and not sent, has a
// marker in the margin at its right that says so in words. The thread in the
// sidebar is always the one of the passage selected: a click on another passage
// takes it away and shows that passage's own.
//
// One area is made from real records: the list of what waits on the owner,
// opened from the button above the text. It is the read model's list of what
// is waiting and on whom narrowed to the owner, as the main page's Waiting on
// you shows it, so nothing that waits on a role is in it. A decision on it
// carries the decide act's approve, decline and ask; a step only a person can
// take says why it is his, what ends it and what that needs, with no button.
// Each entry links to the passage it comes from, or says it comes from none
// and opens its work item. It carries no example heading.
//
// The thread beside a passage and editing in place are made from real
// records too: a question or an edit goes to the Lead Product Manager's
// conversation through the dashboard's ask act, as the owner's own message,
// and her replies are read back from that conversation. Nothing on the page
// writes a document. A draft is kept in this browser with the revision it was
// written against, and one whose document has moved on is offered for
// comparing, reconciling or cancelling.
//
// The graph of what a passage connects to, and the same links as a list, are
// read from the documents' own records at /api/passage-links.
//
// Changes and Conflicts, opened from the buttons above the text, are drawn from
// records too, and each entry opens its passage in place. Changes is what
// landed in this document since the owner last looked, from its history on the
// target branch (/api/document-changes); when he last looked is kept in this
// browser. Under each passage changed is what became of that edit, all read in
// one request (/api/documents/<id>/change-outcomes). Conflicts is the contradictions with other documents the document's
// own reading carries, and the open work whose link to a passage here needs its
// role's attention (/api/documents/<id>/delivery). First come the agreed
// passages the product breaks, and last, folded, the ones not checked, both read
// from the evidence named for them (/api/documents/<id>/standings).
//
// What a change to a passage would affect, under the editor and in the impact
// panel, is worked out from records as it is asked
// (/api/documents/<id>/impact). The panel also shows what each change still
// waiting says of it, from the same address, with the question it asks the
// owner answered there, and what earlier changes said, from the document's
// history (/api/documents/<id>/outcomes).
//
// What became of each edit to an agreed passage is read from the document's
// history when its panel is opened (/api/documents/<id>/outcomes). An edit
// still open is counted above the text, in the tree and in Changes, with the
// role that moves it next.
//
// The work that carries out an agreed passage, in the delivery panel, is read
// from the documents, the work items, the epics and the merge records when the
// panel is opened (/api/documents/<id>/delivery).
//
// Whether an agreed passage has been checked, in the verification panel, is
// read from the document's header, the record of the checks on main and the
// record of document checks when the panel is opened
// (/api/documents/<id>/verification). The owner gives a judgment there, and
// ?panel=verification in the address opens it for the passage named.
//
// Words written about a passage and not sent are kept in this browser, as a
// draft edit is, until they are sent or cleared. A passage with an edit not
// submitted has a mark of its own under its conversation's marker, and what came
// of an edit whose editor is no longer open is said by the sidebar's button.
//
// The token is the main page's, held under the same local storage key on the
// same origin, so a tab this page opens in already has it. The same rules
// hold as there (dashboard.js): the token goes in the Authorization header of
// a request to this origin and nowhere else, every value goes into the page
// as text, and the only styles set here are where the passage menu opens, its
// left and top, the widths of the two sidebars, the room a notice asks for at the
// foot of an open panel, and which row of the graph each node and link's words
// are in.

(function () {
  "use strict";

  // The address this page and its readings sit under (page-address.js).
  // A document's page is documents/<id>, one folder below it.
  var root = pageAddress.root(window.location && window.location.pathname, 1);

  var storageKey = "yoyo-dashboard-token";

  var page = document.getElementById("page");
  var signin = document.getElementById("signin");
  var signinNote = document.getElementById("signin-note");
  var tokenField = document.getElementById("token");
  var switchToken = document.getElementById("switch-token");

  // The id is the last part of this page's own address.
  var id = decodeURIComponent(window.location.pathname.slice(window.location.pathname.lastIndexOf("/") + 1));

  function text(element, words) {
    document.getElementById(element).textContent = words;
  }

  function show(state) {
    page.setAttribute("data-state", state);
  }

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
    switchToken.setAttribute("hidden", "");
    signinNote.textContent = note || "";
    tokenField.value = "";
    show("signin");
    tokenField.focus();
  }

  switchToken.addEventListener("click", function () {
    forget();
    askForToken("The token this page held has been cleared. Paste the token to use instead.");
  });

  function failed(reason, remedy) {
    text("problem", reason);
    text("remedy", remedy);
    show("error");
  }

  // readTree is the Design Documents reading the tree and the document's
  // standing are drawn from; one that cannot be read costs those and nothing
  // else, and says why.
  function readTree(current) {
    return fetch(root + "api/documents", {
      headers: { Accept: "application/json", Authorization: "Bearer " + current },
      cache: "no-store"
    }).then(function (response) {
      return response.json().then(function (body) {
        if (!response.ok) {
          return { problem: (body && body.error) || (response.status + " " + response.statusText) };
        }
        return body;
      });
    }).catch(function (error) {
      return { problem: error.message };
    });
  }

  // readWaiting reads what waits on the owner from the standing: the Blocked
  // list's group of the owner's entries, which is what the main page's
  // Waiting on you shows (readmodel.BlockedGroup), each opened into the
  // entry on the line it is, and the decisions the decide act takes
  // (readmodel.OperatorDecision). The page narrows and groups nothing itself.
  // A standing that cannot be read costs this list and nothing else, and says
  // why.
  var waiting = { state: "loading" };
  var waitingToken = "";
  // waitingFailed is why the latest reading failed, where the one shown is an
  // earlier one that was kept.
  var waitingFailed = "";
  // live is set where the page reads the list with nothing sent from it
  // (keepUpToDate, and opening the list). A live reading that fails keeps the
  // last good count and list and says beside them that it failed, and one that
  // succeeds changes only the entries that changed (drawWaiting).
  function readWaiting(current, live) {
    waitingToken = current;
    return fetch(root + "api/standing", {
      headers: { Accept: "application/json", Authorization: "Bearer " + current },
      cache: "no-store"
    }).then(function (response) {
      if (response.status === 401) {
        tokenRefused(current);
      }
      return response.json().then(function (body) {
        if (!response.ok) {
          return { state: "error", problem: (body && body.error) || (response.status + " " + response.statusText) };
        }
        return waitingIn(body);
      }, function () {
        return { state: "error", problem: response.status + " " + response.statusText + ", and the answer was not JSON" };
      });
    }).catch(function (error) {
      return { state: "error", problem: error.message };
    }).then(function (answer) {
      if (live && answer.state === "error" && (waiting.state === "ready" || waiting.state === "empty")) {
        waitingFailed = answer.problem;
      } else {
        waitingFailed = "";
        waiting = answer;
      }
      drawWaitingButton();
      if (!side.hidden && !document.getElementById("waiting").hidden) {
        redrawWaitingKeepingFocus(live);
      }
      drawAnswering();
    });
  }

  // redrawWaitingKeepingFocus draws the list again with what was just read. A
  // reader who had moved into the list, by Tab or a click, would otherwise
  // lose their place when the control they were on is replaced, and focus
  // would leave the panel, so Escape would no longer close it. Focus goes to
  // the same control of the same entry, or to the sidebar's own button where
  // that entry has gone, and never to another entry's control, which could
  // approve something the reader was not on.
  function redrawWaitingKeepingFocus(live) {
    var entries = document.getElementById("waiting-entries");
    var focusable = "button, a[href], input, select, textarea, [tabindex]";
    var focused = document.activeElement;
    var held = focused && entries.contains(focused) ? focused.closest(".view-entry") : null;
    var place = held ? Array.prototype.indexOf.call(held.querySelectorAll(focusable), focused) : -1;
    drawWaiting(live);
    if (!held || document.activeElement === focused) {
      return;
    }
    var same = Array.prototype.filter.call(entries.children, function (item) {
      return item.getAttribute("data-identity") === held.getAttribute("data-identity");
    })[0];
    var again = same && same.querySelectorAll(focusable)[place];
    (again || sideSwitch).focus({ preventScroll: true });
  }

  // A refusal marked first_reading_under_way is not a failure: the dashboard
  // has just started and its first reading of the documents has not ended
  // yet (server.go, refuseReading). The page says so as it is loading and asks
  // again by itself every few seconds, as the refusal's Retry-After says, so
  // the document is shown as soon as that reading ends, with no reload.
  var firstReadingRetry = 3000;
  var retrying = null;

  function underWay(body) {
    return !!(body && body.first_reading_under_way === true);
  }

  function askAgainSoon(current, retryAfter) {
    var seconds = parseInt(retryAfter, 10);
    var wait = seconds > 0 && seconds <= 60 ? seconds * 1000 : firstReadingRetry;
    text("loading-note", "The dashboard has just started, and its first reading of the documents is still being taken. " +
      "This page asks again by itself every " + pageWords.duration(wait / 1000) +
      " and shows the document as soon as that reading is done, with no need to reload.");
    show("loading");
    window.clearTimeout(retrying);
    retrying = window.setTimeout(function () {
      retrying = null;
      read(current);
    }, wait);
  }

  function read(current) {
    switchToken.removeAttribute("hidden");
    show("loading");
    var trees = readTree(current);
    readWaiting(current);
    readWork(current);
    fetch(root + "api/documents/" + encodeURIComponent(id), {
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
          if (response.status === 404) {
            failed((body && body.error) || "nothing is served at that path",
              "No document in the tree is recorded under " + id + " in the dashboard's latest reading. The Design Documents page lists every one there is.");
            return null;
          }
          if (underWay(body)) {
            askAgainSoon(current, response.headers.get("Retry-After"));
            return null;
          }
          if (!response.ok) {
            throw new Error((body && body.error) || (response.status + " " + response.statusText));
          }
          return body;
        }, function () {
          throw new Error(response.status + " " + response.statusText + ", and the answer was not JSON");
        });
      })
      .then(function (body) {
        if (body) {
          text("loading-note", "");
          return trees.then(function (documents) {
            draw(body, documents);
          });
        }
      })
      .catch(function (error) {
        failed(error.name === "TypeError"
          ? "the dashboard could not be reached (" + error.message + "); the yoyo dashboard process may have stopped"
          : error.message, "Reloading this page asks again.");
      });
  }

  // draw shows a reading. keepPlace is set where the owner chose to see a
  // newer text of the document he was already reading (takeNewText), which
  // puts him back on the passage he had selected rather than on the one the
  // page's address names.
  function draw(reading, documents, keepPlace) {
    letGo(keepPlace);
    tree = documents || {};
    marksProblem = tree.marks_problem || "";
    words = null;
    wordsFailed = "";
    drawHeader(reading);
    text("document-text", reading.text);
    formatted = format(reading);
    show("ready");
    drawStanding(reading, documents || {});
    drawTree(documents || {});
    filter.read();
    passages = formatted ? markPassages(reading) : [];
    readWords();
    takeAnsweredUpTo(reading);
    setView(wanted(), false);
    keptDrafts();
    takeKeptMessages();
    drawEditMarks();
    drawEpics();
    if (!keepPlace && !leftFor && !toHeading()) {
      returnToLastRead();
    }
    returnFromEpic();
    if (!keepPlace && selected && new URLSearchParams(window.location.search).get("panel") === "verification") {
      openPanel("verification", null, { passage: selected });
    } else if (!keepPlace && new URLSearchParams(window.location.search).get("panel") === "waiting") {
      openPanel("waiting", openWaiting);
    } else if (!keepPlace && readRecord(sideBar.choice) === "shown" && wholeDocument[stored("beside")]) {
      openPanel(stored("beside"), null, { passage: selected, quiet: true });
    }
    tellOfAnswers();
    settleNotKnown();
    keepUpToDate();
  }

  // drawHeader is what the page says of the reading above its text: its
  // title, where it was read, its parent and its header. It is drawn again
  // when a later reading holds the same text under a changed header.
  function drawHeader(reading) {
    var before = shown;
    shown = reading;
    document.title = reading.title + " — yoyo dashboard";
    text("document-title", reading.title);
    text("document-kind", "(" + reading.kind + ")");
    text("document-where", reading.path + ", as the target branch holds it at commit " +
      String(reading.commit).slice(0, 12) + ", the commit the Design Documents page was read at.");
    // The link to the parent is left alone while it is the same, so focus on
    // it stays.
    if (!before || JSON.stringify(before.parent || {}) !== JSON.stringify(reading.parent || {})) {
      drawParent(reading.parent || {});
    }
    drawLabels(reading.labels || []);
    drawDisagreements(reading);
    text("document-header", reading.header ||"This file has no header the harness can read, so all of it is shown below.");
  }

  // drawLabels writes the document's labels under its title, in the read
  // model's words (doccoverage.Labels), and, in the folded lines, how much of
  // it is built with what the read model says of that. Straight after how much is
  // built stand how many passages have each word, and a warning where that or the
  // label may be out of date, whose reason is in the folded lines.
  function drawLabels(labels) {
    var line = document.getElementById("document-labels");
    var counts = isPartly(labels) && words ? words.counts || "" : "";
    var old = outOfDate(labels) !== "";
    labels = labels.concat(work && work.being_built ? [work.being_built] : []);
    // Drawn again only when it says something else, so focus on one stays.
    var holds = JSON.stringify([labels, counts, old]);
    if (line.getAttribute("data-holds") === holds) {
      return;
    }
    line.setAttribute("data-holds", holds);
    clear(line);
    line.hidden = labels.length === 0;
    labels.forEach(function (label) {
      var place = line.appendChild(document.createElement("li"));
      // A new version he has to approve opens what waits on him, where he does.
      if (pageWords.isYours(label)) {
        place = place.appendChild(document.createElement("button"));
        place.type = "button";
        place.className = "item-open";
        place.addEventListener("click", function () { openPanel("waiting", place); });
      }
      place.appendChild(pageWords.label(label));
      if (label.short && counts) {
        line.appendChild(document.createElement("li")).textContent = counts;
      }
      if (label.short && old) {
        line.appendChild(document.createElement("li")).appendChild(pageWords.stateWord("May be out of date", "waiting"));
      }
    });
    var mark = labels.find(function (label) { return label.short; });
    document.getElementById("document-built").hidden = !mark;
    if (mark) {
      labelled("document-built", "How much is built:", " " + mark.says + "." + (mark.detail ? " " + mark.detail : ""));
    }
  }

  // words is how much of each agreed passage of a document partly built is built,
  // as last read (readmodel.DocumentWords), wordsFailed why the latest reading of
  // it failed, and marksProblem why the documents' marks may be out of date.
  var words = null;
  var wordsFailed = "";
  var wordsReads = 0;
  var marksProblem = "";

  function isPartly(labels) {
    return labels.some(function (label) { return label.state === "partly-built"; });
  }

  // outOfDate is why how much of the document is built may be out of date, and
  // empty where it is not, or where no label says how much is.
  function outOfDate(labels) {
    if (!labels.some(function (label) { return ["planned", "partly-built", "built"].indexOf(label.state) >= 0; })) {
      return "";
    }
    var partly = isPartly(labels);
    var problem = (partly && words && words.problem) || "";
    return [
      // What the words could not be told from holds the marks' own problem.
      problem.indexOf(marksProblem) >= 0 ? "" : marksProblem,
      problem,
      partly && wordsFailed ? "how much of each agreed passage is built could not be read: " + wordsFailed : ""
    ].filter(Boolean).map(function (why) { return why.replace(/\.$/, ""); }).join("; ");
  }

  // sayOutOfDate draws the warning beside the label, and its reason, again.
  function sayOutOfDate() {
    drawLabels(shown.labels || []);
    drawMarkUnread(shown);
  }

  // readWords reads the words, as often as the document is read. One that fails
  // leaves the words last read. Words of another commit than the text shown are
  // about passages that may stand elsewhere, so only what they say could not be
  // read is taken.
  function readWords() {
    wordsReads += 1;
    var asked = wordsReads;
    if (!isPartly(shown.labels || [])) {
      words = null;
      wordsFailed = "";
      drawWords();
      return Promise.resolve();
    }
    return readOf("/words").then(function (body) {
      if (asked !== wordsReads) {
        return;
      }
      words = body.commit === shown.commit ? body : Object.assign({}, words, { problem: body.problem });
      wordsFailed = "";
    }, function (error) {
      if (asked === wordsReads) {
        wordsFailed = error.message;
      }
    }).then(function () {
      if (asked === wordsReads) {
        drawWords();
        sayOutOfDate();
      }
    });
  }

  // drawWords puts each word beside its passage, after Agreed. One that says what
  // it said is left alone, so the keyboard stays on it.
  function drawWords() {
    var said = {};
    ((words && words.passages) || []).forEach(function (each) { said[each.address] = each; });
    passages.forEach(function (passage) {
      var each = passage.agreed ? said[passage.address] : null;
      var holds = each ? JSON.stringify(each) : "";
      if (passage.wordMark && passage.wordMark.getAttribute("data-holds") === holds) {
        return;
      }
      var focused = !!passage.wordMark && passage.wordMark === document.activeElement;
      if (passage.wordMark) {
        passage.element.removeChild(passage.wordMark);
        passage.wordMark = null;
      }
      if (each) {
        passage.wordMark = pageWords.passageWord(each);
        passage.wordMark.setAttribute("data-holds", holds);
        passage.element.insertBefore(passage.wordMark, passage.element.querySelector(":scope > .state-word").nextSibling);
        if (focused) {
          passage.wordMark.focus({ preventScroll: true });
        }
      }
    });
  }

  // work is the epics this document belongs to and whether it is being built now,
  // as last read (readmodel.DocumentWork); workFailed is why the latest reading
  // of it failed. It is read as often as the standing it comes from.
  var work = null;
  var workFailed = "";
  var allEpics = false;
  var epicsShown = 2;

  function readWork(current) {
    return fetch(root + "api/documents/" + encodeURIComponent(id) + "/work", {
      headers: { Accept: "application/json", Authorization: "Bearer " + current },
      cache: "no-store"
    }).then(function (response) {
      return response.json().then(function (body) {
        // The first reading after the dashboard starts is asked for again with
        // the next one, and is no failure.
        if (underWay(body)) {
          return;
        }
        if (!response.ok) {
          throw new Error((body && body.error) || (response.status + " " + response.statusText));
        }
        work = body;
        workFailed = "";
      });
    }).catch(function (error) {
      workFailed = error.message;
    }).then(function () {
      if (shown) {
        drawLabels(shown.labels || []);
        drawEpics();
      }
    });
  }

  // drawEpics writes one line for each epic, under the labels, in the order the
  // read model gives, with all past the second behind a count, and what could
  // not be read. A document with no epic on record shows nothing.
  function drawEpics() {
    var box = document.getElementById("document-epics");
    var epics = (work && work.epics) || [];
    var problem = workFailed
      ? "The epics this document belongs to, and whether it is being built now, could not be read" + (work ? " again, so this is what was last read" : "") + ": " + workFailed + "."
      : (work && work.problem) || "";
    var holds = JSON.stringify([epics, problem, allEpics]);
    if (box.getAttribute("data-holds") === holds) {
      return;
    }
    box.setAttribute("data-holds", holds);
    var focused = box.contains(document.activeElement) ? document.activeElement.getAttribute("data-epic") : null;
    clear(box);
    box.hidden = epics.length === 0 && problem === "";
    if (epics.length > 0) {
      var list = box.appendChild(document.createElement("ul"));
      list.setAttribute("aria-label", "Epics this document belongs to");
      epics.slice(0, allEpics ? epics.length : epicsShown).forEach(function (epic) {
        list.appendChild(epicLine(epic));
      });
    }
    if (epics.length > epicsShown && !allEpics) {
      box.appendChild(actionButton("Show all " + epics.length + " epics", function () {
        allEpics = true;
        drawEpics();
        box.querySelectorAll("a[data-epic]")[epicsShown].focus();
      }));
    }
    if (problem !== "") {
      box.appendChild(paragraph("note note-problem", problem));
    }
    epicFocus(focused);
    returnFromEpic();
  }

  function epicLine(epic) {
    var row = document.createElement("li");
    row.appendChild(document.createTextNode("Epic: "));
    var link = row.appendChild(linkTo(pageAddress.under(root, epic.address), epic.title));
    link.setAttribute("data-epic", epic.work_item_id);
    link.addEventListener("click", function () {
      window.history.replaceState({ epic: epic.work_item_id, all: allEpics, top: window.scrollY }, "");
    });
    row.appendChild(document.createTextNode(" "));
    row.appendChild(pageWords.epicState(epic));
    row.appendChild(document.createTextNode((epic.state ? " " : ": " + (epic.state_problem || "the reading says no more") + ". ") + epic.landed + "."));
    return row;
  }

  // epicFocus puts the keyboard on one epic's link, and answers whether it has one.
  function epicFocus(epic) {
    var link = epic && Array.prototype.find.call(document.querySelectorAll("#document-epics a[data-epic]"), function (each) {
      return each.getAttribute("data-epic") === epic;
    });
    if (link) {
      link.focus({ preventScroll: true });
    }
    return !!link;
  }

  // leftFor is what the browser kept with this page as an epic's link was
  // followed from it: which epic, and how far down the page was. Coming back
  // returns there, with the keyboard on that link, once the text and the epics
  // are both drawn.
  var leftFor = window.history.state && window.history.state.epic ? window.history.state : null;

  function returnFromEpic() {
    if (!leftFor || (!work && workFailed === "") || page.getAttribute("data-state") !== "ready") {
      return;
    }
    var left = leftFor;
    leftFor = null;
    window.history.replaceState(null, "");
    if (left.all && !allEpics) {
      allEpics = true;
      drawEpics();
    }
    epicFocus(left.epic);
    window.scrollTo(0, left.top);
  }

  // drawDisagreements lists, in the folded lines, each document this one
  // disagrees with, by title, with both passages: those that mark this
  // document, and those between two product documents, which mark neither. The
  // list is drawn again only when it says something else, so focus stays.
  function drawDisagreements(reading) {
    var found = (reading.conflicts || []).filter(function (conflict) { return conflict.marks_this || conflict.unmarked; });
    var box = document.getElementById("document-disagrees-list");
    var holds = JSON.stringify(found);
    if (box.getAttribute("data-holds") === holds) {
      return;
    }
    box.setAttribute("data-holds", holds);
    clear(box);
    box.hidden = found.length === 0;
    document.getElementById("document-disagrees").hidden = found.length === 0;
    labelled("document-disagrees", "Disagrees with:", " " + plural(found.length, "passage") + " in other documents.");
    tenRows(box, document.createElement("ul"), found.map(function (conflict) {
      var row = document.createElement("li");
      row.appendChild(conflict.other_address
        ? linkTo(pageAddress.under(root, conflict.other_address), conflict.other)
        : document.createTextNode(conflict.other));
      row.appendChild(document.createTextNode(" says “" + conflict.there + "”, where this document says “" + conflict.here + "”" +
        (conflict.other_says ? " " + conflict.other_says : "")));
      return row;
    }), "disagreements");
  }

  // planned says the document shown is one nothing of which is built, so it is
  // never said to be checked against the code or behind it.
  function planned(reading) {
    return (reading.labels || []).some(function (label) { return label.state === "planned"; });
  }

  // drawParent fills the line under the document's heading, above both views:
  // a link to the parent's page in this same tab where the parent is in the
  // tree, and otherwise the plain words the reading gives for why there is
  // none (readmodel.DocumentParent).
  function drawParent(parent) {
    var line = document.getElementById("document-parent");
    while (line.firstChild) {
      line.removeChild(line.firstChild);
    }
    if (parent.address) {
      labelled("document-parent", "Part of:", " ");
      var a = document.createElement("a");
      a.setAttribute("href", pageAddress.under(root, parent.address));
      a.textContent = parent.title || parent.id;
      line.appendChild(a);
      line.setAttribute("data-parent", "linked");
      return;
    }
    line.textContent = parent.says || "The dashboard's reading does not say what this document's parent is.";
    line.setAttribute("data-parent", "none");
  }

  // The two views.

  var formattedView = document.getElementById("document-formatted");
  var rawView = document.getElementById("document-text");
  var formattedButton = document.getElementById("view-formatted");
  var rawButton = document.getElementById("view-raw");
  var viewNote = document.getElementById("document-view-note");
  // formatted is true once the text has been drawn in the formatted view.
  var formatted = false;

  // wanted is the view the address asks for: Raw for ?view=raw, and
  // Formatted otherwise.
  function wanted() {
    return new URLSearchParams(window.location.search).get("view") === "raw" ? "raw" : "formatted";
  }

  // setView shows one view, marks the switch, and, where remember is set,
  // keeps the choice in the address without loading the page again.
  function setView(view, remember) {
    var raw = view === "raw" || !formatted;
    rawView.hidden = !raw;
    formattedView.hidden = raw;
    rawButton.setAttribute("aria-pressed", String(raw));
    formattedButton.setAttribute("aria-pressed", String(!raw));
    text("document-text-heading", raw ? "Text, as it is written" : "Text, formatted");
    page.setAttribute("data-view", raw ? "raw" : "formatted");
    if (remember) {
      var query = new URLSearchParams(window.location.search);
      query.delete("view");
      var rest = query.toString().replace(/%2C/g, ",");
      var asks = (view === "raw" ? ["view=raw"] : []).concat(rest ? [rest] : []).join("&");
      window.history.replaceState(null, "", window.location.pathname + (asks ? "?" + asks : "") + window.location.hash);
    }
  }

  formattedButton.addEventListener("click", function () {
    setView("formatted", true);
  });
  rawButton.addEventListener("click", function () {
    setView("raw", true);
  });

  function unavailable(reason) {
    formattedButton.disabled = true;
    viewNote.textContent = reason;
    viewNote.hidden = false;
    page.setAttribute("data-formatted", "unavailable");
  }

  // format draws the reading's text in the formatted view, and says it is
  // true where it could.
  function format(reading) {
    while (formattedView.firstChild) {
      formattedView.removeChild(formattedView.firstChild);
    }
    if (typeof window.markdownit !== "function") {
      unavailable("The formatted view is not available: the Markdown library is not in this build, so the text is shown as it is written.");
      return false;
    }
    try {
      var markdown = window.markdownit({ html: false, linkify: false, typographer: false });
      build(markdown.parse(reading.text, {}), formattedView, links(reading));
      foldTitle();
    } catch (error) {
      unavailable("The formatted view is not available: the text could not be formatted (" + error.message + "), so it is shown as it is written.");
      return false;
    }
    formattedButton.disabled = false;
    viewNote.hidden = true;
    page.setAttribute("data-formatted", "available");
    return true;
  }

  // The elements the formatted view may hold. A token naming any other tag
  // is drawn as a span.
  var allowed = {
    h1: true, h2: true, h3: true, h4: true, h5: true, h6: true, p: true,
    ul: true, ol: true, li: true, blockquote: true, table: true, thead: true,
    tbody: true, tr: true, th: true, td: true, strong: true, em: true, s: true,
    code: true, pre: true, hr: true, br: true
  };

  function element(tag) {
    return document.createElement(allowed[tag] ? tag : "span");
  }

  // build appends markdown-it's tokens to parent, block and inline alike,
  // with lookup saying where each link leads.
  function build(tokens, parent, lookup) {
    var stack = [parent];
    var used = {};
    tokens.forEach(function (token) {
      var top = stack[stack.length - 1];
      if (token.nesting === 1) {
        if (token.hidden) {
          // A tight list's paragraph is not drawn; its text goes in the item.
          stack.push(top);
          return;
        }
        var opened = token.type === "link_open" ? link(token.attrGet("href"), lookup) : element(token.tag);
        if (token.tag === "ol" && token.attrGet("start")) {
          opened.setAttribute("start", token.attrGet("start"));
        }
        top.appendChild(opened);
        stack.push(opened);
        return;
      }
      if (token.nesting === -1) {
        var closed = stack.pop();
        if (token.type === "heading_close") {
          anchor(closed, used);
        }
        return;
      }
      switch (token.type) {
        case "inline":
          build(token.children || [], top, lookup);
          break;
        case "fence":
        case "code_block":
          var pre = element("pre");
          var code = element("code");
          code.textContent = token.content;
          pre.appendChild(code);
          top.appendChild(pre);
          break;
        case "code_inline":
          var inline = element("code");
          inline.textContent = token.content;
          top.appendChild(inline);
          break;
        case "hr":
          top.appendChild(element("hr"));
          break;
        case "hardbreak":
          top.appendChild(element("br"));
          break;
        case "softbreak":
          top.appendChild(document.createTextNode("\n"));
          break;
        default:
          // Text, and anything else that carries words: an image's
          // description, or HTML the library left as text.
          if (token.content) {
            top.appendChild(document.createTextNode(token.content));
          }
      }
    });
  }

  // anchor gives a heading the address a link to it names: its words in
  // lower case, with spaces as hyphens and other punctuation left out, as
  // the forge names them, numbered where the page already has one.
  function anchor(heading, used) {
    var slug = heading.textContent.trim().toLowerCase()
      .replace(/[^\p{L}\p{N}\s_-]/gu, "").replace(/\s/g, "-");
    if (Object.prototype.hasOwnProperty.call(used, slug)) {
      used[slug] += 1;
      slug = slug + "-" + used[slug];
    } else {
      used[slug] = 0;
    }
    heading.setAttribute("data-anchor", slug);
    if (!document.getElementById(slug)) {
      heading.id = slug;
    }
  }

  // toHeading scrolls to the heading the address names, which the browser
  // cannot do itself because the text is drawn after the page loads.
  // A passage's link names its address, a heading and a place under it, and
  // the page selects that passage. A page being reloaded only goes to its place,
  // since a reload selects nothing. It says whether the address named anything.
  var reloading = (performance.getEntriesByType("navigation")[0] || {}).type === "reload";

  function toHeading() {
    var wantedAnchor = decodeURIComponent(window.location.hash.replace(/^#/, ""));
    if (wantedAnchor === "" || formattedView.hidden) {
      return false;
    }
    var named = passageAt(wantedAnchor);
    if (named) {
      if (reloading) {
        lastAt = named;
      } else {
        select(named, true);
        follow();
      }
      named.element.scrollIntoView({ block: "center" });
      return true;
    }
    // A link by identity naming no passage here names one that was removed
    // (docs/designs/passage-identity.md, section 5): the page opens at its
    // top and says so.
    if (identityShape.test(wantedAnchor)) {
      window.scrollTo(0, 0);
      passageNote.textContent = "The passage this link names, " + wantedAnchor + ", was removed from this document: " +
        "no passage in " + revisionWords(shown && shown.revision ? String(shown.revision) : "") +
        " carries it. Which revision removed it could not be found here, so the page opens at the top of the document.";
      return true;
    }
    // A passage address naming no passage, such as the first passage of a
    // section that opens with a heading, scrolls to its heading instead.
    var underHeading = wantedAnchor.split("/")[0];
    var headings = formattedView.querySelectorAll("[data-anchor]");
    for (var i = 0; i < headings.length; i += 1) {
      if (headings[i].getAttribute("data-anchor") === wantedAnchor || headings[i].getAttribute("data-anchor") === underHeading) {
        (headings[i].hidden ? document.getElementById("document-heading") : headings[i]).scrollIntoView();
        return true;
      }
    }
    return false;
  }

  window.addEventListener("hashchange", function () {
    reloading = false;
    toHeading();
  });

  // foldTitle leaves a top-level heading the text opens with out of the
  // formatted view, whatever its words, because the title in the document's
  // header stands above the text already and one title is enough. One with
  // anything before it stays. A link to the heading left out goes to the title
  // (toHeading).
  function foldTitle() {
    var first = formattedView.firstElementChild;
    if (first && first.tagName === "H1") {
      first.hidden = true;
    }
  }

  // links is the lookup a link in the reading's text is resolved by: the
  // documents the reading lists, by their repository path, and the folder the
  // document itself is in.
  function links(reading) {
    var addresses = {};
    (reading.documents || []).forEach(function (listed) {
      addresses[listed.path] = listed.address;
    });
    var folder = String(reading.path).split("/").slice(0, -1);
    return function (href) {
      return resolve(href, folder, addresses);
    };
  }

  // resolve is where a link in the text leads: { href, outside } for a link
  // drawn as one, and null for one drawn as its text.
  function resolve(href, folder, addresses) {
    if (typeof href !== "string" || href === "") {
      return null;
    }
    if (/^https?:\/\//i.test(href)) {
      return { href: href, outside: true };
    }
    if (href.charAt(0) === "#") {
      return { href: href, outside: false };
    }
    if (/^[a-z][a-z0-9+.-]*:/i.test(href) || href.indexOf("//") === 0) {
      return null;
    }
    var hash = href.indexOf("#");
    var fragment = hash >= 0 ? href.slice(hash) : "";
    var path = hash >= 0 ? href.slice(0, hash) : href;
    if (path.indexOf("?") >= 0 || !/\.md$/i.test(path)) {
      return null;
    }
    try {
      path = decodeURI(path);
    } catch (error) {
      return null;
    }
    var parts = path.charAt(0) === "/" ? [] : folder.slice();
    var steps = path.split("/");
    for (var i = 0; i < steps.length; i += 1) {
      var step = steps[i];
      if (step === "" || step === ".") {
        continue;
      }
      if (step === "..") {
        if (parts.length === 0) {
          return null;
        }
        parts.pop();
        continue;
      }
      parts.push(step);
    }
    var address = addresses[parts.join("/")];
    if (!address) {
      return null;
    }
    return { href: pageAddress.under(root, address) + fragment, outside: false };
  }

  // link is the element a link token opens: an a where it leads somewhere the
  // page may send the reader, and a span holding its words otherwise.
  function link(href, lookup) {
    var where = lookup(href);
    if (!where) {
      var plain = element("span");
      plain.className = "document-link-text";
      return plain;
    }
    var a = document.createElement("a");
    a.setAttribute("href", where.href);
    if (where.outside) {
      a.setAttribute("target", "_blank");
      a.setAttribute("rel", "noopener");
    }
    return a;
  }

  // ---- where the document stands, and what is unsettled in it -------------

  // shown is the document reading drawn now, and passages its passages in
  // reading order, each { element, address, name, text, agreed }.
  var shown = null;
  var passages = [];

  // revisionOf is the revision the document's header records, or "" where it
  // records none.
  function revisionOf(reading) {
    var found = /^revision:\s*(\d+)\s*$/m.exec(reading.header || "");
    return found ? found[1] : "";
  }

  // standingOf is the Design Documents reading's line for one document, or
  // null for a document no check is kept for, one that covers no code.
  function standingOf(documents, wantedID) {
    var list = documents.documents || [];
    for (var i = 0; i < list.length; i += 1) {
      if (list[i].id === wantedID) {
        return list[i];
      }
    }
    return null;
  }

  // labelled writes one line about the document, its label in bold in an
  // element of its own and the rest after it.
  function labelled(lineID, label, words) {
    var line = document.getElementById(lineID);
    clear(line);
    var strong = document.createElement("strong");
    strong.textContent = label;
    line.appendChild(strong);
    line.appendChild(document.createTextNode(words));
  }

  // ---- the one line about the document, which opens to the rest ------------
  //
  // aboutSays is what the folded line says: how much is unsettled, how the
  // document stands against the code, for one not only planned, how many passages have a thread, and how
  // many have words not sent, where any have. Whether it is open is kept in this
  // browser for every document's page.
  var aboutSwitch = document.getElementById("about-switch");
  var aboutLines = document.getElementById("about-lines");
  var aboutKept = "yoyo-document-about";
  var aboutSays = { unsettled: "", check: "", checkTone: "plain", planned: false, neverChecked: false, threads: "", unsent: "" };
  var aboutTones = { "needs update": "wrong", "needs review": "waiting", "current": "landed" };

  function showAbout(open) {
    aboutLines.hidden = !open;
    aboutSwitch.setAttribute("aria-expanded", String(open));
  }

  aboutSwitch.addEventListener("click", function () {
    showAbout(aboutLines.hidden);
    writeRecord(aboutKept, aboutLines.hidden ? "folded" : "open");
  });
  showAbout(readRecord(aboutKept) === "open");

  function drawAbout() {
    clear(aboutSwitch);
    function part(label, words) {
      var strong = document.createElement("strong");
      strong.textContent = label;
      aboutSwitch.appendChild(strong);
      aboutSwitch.appendChild(document.createTextNode(" "));
      aboutSwitch.appendChild(typeof words === "string" ? document.createTextNode(words) : words);
      aboutSwitch.appendChild(document.createTextNode(" "));
    }
    part("Unsettled in this document:", aboutSays.unsettled + ".");
    if (!aboutSays.planned) {
      part("Checked against the code:", pageWords.stateWord(aboutSays.check, aboutSays.checkTone));
      if (aboutSays.neverChecked) {
        aboutSwitch.appendChild(document.createTextNode("(never checked) "));
      }
    }
    part("Threads:", aboutSays.threads + ".");
    if (aboutSays.unsent) {
      part("Not sent:", aboutSays.unsent + ".");
    }
  }

  // markUnread is the line under how much of the document is built. It is kept
  // apart from that line, which is written again whenever the labels are.
  var markUnread = document.createElement("p");
  markUnread.id = "document-built-unread";
  markUnread.hidden = true;
  document.getElementById("document-built").insertAdjacentElement("afterend", markUnread);

  // drawMarkUnread says there what could not be read for the documents' marks
  // or for the words beside the passages, which the warning beside the label is
  // about. A document whose label says no such thing, or that has none, shows
  // nothing.
  function drawMarkUnread(reading) {
    var why = outOfDate(reading.labels || []);
    markUnread.textContent = why && "This may be out of date: " + why + ".";
    markUnread.hidden = !why;
  }

  // dueAgainstCode is what is unsettled in the document because of the code
  // alone, in words, and empty where nothing is.
  function dueAgainstCode(reading, standing) {
    return {
      "needs update": planned(reading) ? pageWords.wrongWithThePlan : pageWords.behindTheCode,
      "needs review": "It needs a review"
    }[standing && standing.code_state] || "";
  }

  // unsettledIn is each thing unsettled in the document, in words, with the
  // links to its place. How many there are is the read model's to say
  // (TreeDocument.Unsettled, internal/readmodel/documenttree.go); this only
  // words them: the check and the contradictions together, then each problem
  // with its place and each open edit.
  function unsettledIn(reading, standing, contradictions) {
    var things = [];
    var due = dueAgainstCode(reading, standing);
    var untrue = !!due && standing.code_state === "needs update";
    // A question about its mark is no result of a check against the code.
    var marks = [standing && standing.untrue_by_reading, standing && standing.mark_question].filter(Boolean);
    if (due || contradictions.length > 0 || marks.length > 0) {
      var why = due && !untrue && planned(reading) && standing.plan_finding;
      var says = due ? [due + (why ? ". " + why.replace(/\.$/, "") : "")] : [];
      if (contradictions.length > 0) {
        says.push(contradictions.length === 1 ? "1 contradiction with another document" : contradictions.length + " contradictions with other documents");
      }
      marks.forEach(function (mark) { says.push(mark.replace(/\.$/, "")); });
      var links = due && (untrue || !planned(reading)) ? [{ words: "See what was found", check: true }] : [];
      var placed = (reading.conflicts || []).filter(function (conflict) {
        return conflict.passage && (conflict.unmarked || contradictions.some(function (found) {
          return found.commit === conflict.commit && (found.lower === id ? found.lower_passage : found.upper_passage) === conflict.here;
        }));
      });
      placed.forEach(function (conflict) {
        links.push({ words: "Open the passage that contradicts " + conflict.other, passage: conflict.passage, because: "which contradicts " + conflict.other });
      });
      if (contradictions.length > placed.length) {
        links.push({ words: "List the contradictions", conflicts: true });
      }
      things.push({ says: says.join("; ") + ".", links: links });
    }
    (reading.problems || []).forEach(function (problem, at) {
      things.push({ says: "A problem with where it sits in the tree: " + problemInShort(problem) + ".", links: [{ words: "Show it in the tree", problem: at }] });
    });
    (reading.open_edits || []).forEach(function (edit) {
      things.push({ says: "The edit revision " + edit.revision + " made has no outcome yet. The " + edit.moves + " moves it next.",
        links: [{ words: "Open the passage it changed", passage: edit.passage, because: "which has an edit with no outcome yet" }] });
    });
    return things;
  }

  // listUnsettled lists them under the line that counts them. The list is drawn
  // again only when it says something else, and the focus stays on its link.
  function listUnsettled(things) {
    var box = document.getElementById("document-unsettled-list");
    var holds = JSON.stringify(things);
    if (box.getAttribute("data-holds") === holds) {
      return;
    }
    var focused = box.contains(document.activeElement) ? document.activeElement.textContent : "";
    box.setAttribute("data-holds", holds);
    clear(box);
    box.hidden = things.length === 0;
    tenRows(box, document.createElement("ul"), things.map(function (thing) {
      var row = document.createElement("li");
      row.appendChild(document.createTextNode(thing.says));
      thing.links.forEach(function (link) {
        row.appendChild(document.createTextNode(" "));
        row.appendChild(wayToPlace(link));
      });
      return row;
    }), "unsettled things");
    var again = focused && Array.from(box.querySelectorAll("a, button")).find(function (link) { return link.textContent === focused; });
    if (again) {
      again.focus({ preventScroll: true });
    }
  }

  // wayToPlace is a link to a passage of this document, or a button that shows
  // another place on the page: the check's line, Conflicts, or a tree problem.
  function wayToPlace(link) {
    if (link.passage) {
      return linkToPassage("/documents/" + encodeURIComponent(id), id, link.passage, link.words, link.because);
    }
    var button = actionButton(link.words, function () {
      if (link.conflicts) {
        document.getElementById("open-conflicts").click();
      } else if (link.check) {
        document.getElementById("document-check").focus();
      } else {
        showProblem(link.problem);
      }
    });
    button.className = "item-open";
    return button;
  }

  // drawStanding writes, in the lines about the document, its stage, its check
  // against the code, and one line saying what is unsettled in it, all in
  // words, and the tree's problems with who fixes each. The stage is the read
  // model's, from the revisions the roles' conversations keep waiting
  // (readmodel.DocumentStage): draft, waiting for approval, approved and not
  // landed, in the merge queue, or merged, with a sentence saying whether the
  // revision it is about is what the main branch says.
  function drawStanding(reading, documents) {
    var revision = revisionOf(reading);
    var stage = reading.stage || {};
    var holds = revision ? " The target branch holds revision " + revision + "." : "";
    if (stage.stage || !stage.says) {
      labelled("document-stage", "Stage:", (stage.stage ? " " + stage.stage + "." : "") +
        " " + (stage.says || "not known, because the dashboard's reading does not say.") + holds);
    } else {
      text("document-stage", stage.says + holds);
    }
    document.getElementById("document-stage").setAttribute("data-stage", stage.stage || "not known");
    drawMarkUnread(reading);
    var standing = standingOf(documents, reading.id);
    var place = !documents.problem && (documents.tree || []).find(function (line) { return line.id === reading.id; });
    // One that covers code and is not in the reading's list was not checked,
    // because its header was refused.
    var refused = !documents.problem && !standing && !!place && !!place.covers;
    var check;
    if (documents.problem) {
      check = "not known, because the documents reading could not be read (" + documents.problem + ").";
    } else if (refused) {
      check = "not known, because its header could not be read.";
    } else if (!standing || !standing.code_state) {
      check = "it covers no code, so it is not checked against the code.";
    } else if (standing.code_state === "current") {
      check = "current against the code as of " + pageWords.moment(documents.observed_at) +
        (standing.code_finding ? "; the last check found it " + standing.code_finding : "") + ".";
    } else {
      check = standing.code_state === "needs update" ? standing.code_finding + "." : standing.code_state + (standing.code_finding ? ", because " + standing.code_finding : "") + ".";
    }
    // One found untrue goes straight to what the check found, and one only
    // planned has this line for that alone.
    var untrue = !documents.problem && !!standing && standing.code_state === "needs update";
    if (untrue && planned(reading)) {
      check = standing.plan_finding || "";
    }
    labelled("document-check", untrue ? dueAgainstCode(reading, standing) + ":" : "Checked against the code:", " " + (untrue && standing.found ? "" : check));
    if (untrue && standing.found) {
      document.getElementById("document-check").appendChild(pageWords.foundUntrue(standing.found, function (to) { return pageAddress.under(root, to); }));
    }
    document.getElementById("document-check").hidden = planned(reading) && !untrue;
    labelled("document-passages", "Its passages:", " select an agreed one and choose How it is checked to see whether it has been.");
    var unsettled = [];
    if (dueAgainstCode(reading, standing)) {
      unsettled.push(dueAgainstCode(reading, standing));
    }
    // One that marks neither of two product documents is unsettled in both.
    var contradictions = ((standing && standing.contradictions) || []).concat(
      (reading.conflicts || []).filter(function (conflict) { return conflict.unmarked; }));
    if (contradictions.length > 0) {
      unsettled.push(plural(contradictions.length, "contradiction") + " with another document");
    }
    if (standing && (standing.mark_question || standing.untrue_by_reading)) {
      unsettled.push("How much of it is built is in question");
    }
    var problems = reading.problems || [];
    if (problems.length > 0) {
      unsettled.push(plural(problems.length, "problem") + " with where it sits in the tree");
    }
    var openEdits = reading.open_edits || [];
    if (openEdits.length > 0) {
      unsettled.push(openEditsSay(openEdits));
    }
    // How many there are is the read model's to say (TreeDocument.Unsettled).
    aboutSays.unsettled = place ? String(place.unsettled || "nothing") : "not known";
    aboutSays.check = documents.problem || refused ? "not known" : untrue ? pageWords.behindTheCode : (standing && standing.code_state) || "covers no code";
    aboutSays.checkTone = documents.problem || refused ? "wrong" : (standing && aboutTones[standing.code_state]) || "plain";
    aboutSays.planned = planned(reading);
    aboutSays.neverChecked = !documents.problem && !!standing && !!standing.never_checked;
    drawAbout();
    listUnsettled(unsettledIn(reading, standing, contradictions));
    labelled("document-unsettled", "Unsettled in this document:", " " + (place ? place.unsettled || "nothing" : "how many is not known, because the tree could not be read") +
      (unsettled.length > 0 ? ". " + unsettled.join("; ").replace(/^i/, "I") : "") + ".");
    var unread = reading.threads_unread || [];
    labelled("document-threads", "Its threads:", " some passages may have a thread and not be marked, and a marker may count too few messages, because not all of the Lead Product Manager's conversation could be read: " + unread.join("; ") + ".");
    document.getElementById("document-threads").hidden = unread.length === 0;
    var list = document.getElementById("document-problems");
    clear(list);
    problems.forEach(function (problem) {
      var item = document.createElement("li");
      item.textContent = "Tree problem: " + problem.says + " Who fixes it: " + problem.fixed_by;
      list.appendChild(item);
    });
  }

  function plural(count, noun) {
    return count + " " + noun + (count === 1 ? "" : "s");
  }

  function clear(element) {
    while (element.firstChild) {
      element.removeChild(element.firstChild);
    }
  }

  // ---- the tree, and search -------------------------------------------------

  var treeList = document.getElementById("tree");
  var lines = [];
  var opened = {};
  // closedFiltered is the branches the reader closed while the filter is on. It
  // is kept apart from opened, so clearing the filter puts the tree back.
  var closedFiltered = {};
  var filter = documentFilter.make({
    root: root, place: "yoyo-document-tree-filter", token: token,
    changed: function () {
      closedFiltered = {};
      if (shown) {
        drawTree(tree);
        if (searchWords.value.trim() !== "") {
          search();
        }
      }
    }
  });

  function isOpen(at) {
    return filter.on() ? !closedFiltered[at] : !!opened[at];
  }

  function turnBranch(at) {
    var map = filter.on() ? closedFiltered : opened;
    map[at] = !map[at];
  }
  // toldWhole is which one-line notes in the tree are open, by document and place.
  var toldWhole = {};

  // ---- the two sidebars: hidden, brought back, and made wider or narrower --
  //
  // The tree's sidebar and the conversation's are hidden, sized and
  // remembered by this one function. bar names the sidebar's elements (box,
  // button and handle), what it is called in words (named), the attribute of
  // the reader that says whether it is shown and its two values (state and
  // says), the browser records its choice and its width are kept under
  // (choice and kept), the style property its column reads (column,
  // dashboard.css), its narrowest, usual and widest width in rem, and which
  // way its edge is dragged to widen it (widens, 1 for right, -1 for left).

  var reader = document.getElementById("reader");
  var sidebars = [];
  // textLeast is the narrowest a drag leaves the document's text, in rem, and
  // columnGap the space between two columns (dashboard.css, .reader).
  var textLeast = 24;
  var columnGap = 1.5;

  function readRecord(key) {
    try {
      return window.localStorage.getItem(key) || "";
    } catch (error) {
      return "";
    }
  }

  function writeRecord(key, value) {
    try {
      window.localStorage.setItem(key, value);
    } catch (error) {
      // Storage refused: nothing is kept past this page load.
    }
  }

  function sidebar(bar) {
    var box = document.getElementById(bar.box);
    var button = document.getElementById(bar.button);
    var handle = document.getElementById(bar.handle);
    var dragged = null;

    function rem() {
      return parseFloat(window.getComputedStyle(document.documentElement).fontSize);
    }

    // taken is the width the sidebar and the space beside it take now.
    bar.taken = function () {
      return box.hidden ? 0 : box.getBoundingClientRect().width + columnGap * rem();
    };

    // widest is as wide as it can be made now: its own limit, or less where
    // the text beside it would otherwise be too narrow to read.
    function widest() {
      var others = sidebars.reduce(function (sum, other) { return other === bar ? sum : sum + other.taken(); }, 0);
      return Math.max(bar.least * rem(), Math.min(bar.most * rem(), reader.clientWidth - others - (columnGap + textLeast) * rem()));
    }

    // describe gives a screen reader the width and its limits as they stand.
    bar.describe = function () {
      if (box.hidden || box.getBoundingClientRect().width === 0) {
        return;
      }
      var width = Math.round(box.getBoundingClientRect().width);
      handle.setAttribute("aria-valuemin", String(Math.round(bar.least * rem())));
      handle.setAttribute("aria-valuemax", String(Math.round(widest())));
      handle.setAttribute("aria-valuenow", String(width));
      handle.setAttribute("aria-valuetext", width + " pixels wide");
    };

    function resize(width) {
      var chosen = Math.round(Math.max(bar.least * rem(), Math.min(width, widest())));
      reader.style.setProperty(bar.column, chosen + "px");
      describeSidebars();
      return chosen;
    }

    // show shows or hides the sidebar, and names the button by what it will
    // do next. keepIt records it as what the reader chose, for a sidebar whose
    // choice is kept.
    bar.show = function (shown, keepIt) {
      box.hidden = !shown;
      handle.hidden = !shown;
      reader.setAttribute(bar.state, bar.says[shown ? 0 : 1]);
      var does = (shown ? "Hide " : "Show ") + bar.named;
      button.setAttribute("aria-label", does);
      button.title = does;
      if (keepIt && bar.choice) {
        writeRecord(bar.choice, shown ? "shown" : "hidden");
      }
      describeSidebars();
      if (!shown && bar.hid) {
        bar.hid();
      }
    };

    button.addEventListener("click", function () {
      if (bar.press) {
        bar.press();
      } else {
        bar.show(box.hidden, true);
      }
    });

    handle.addEventListener("pointerdown", function (event) {
      if (event.button !== 0) {
        return;
      }
      event.preventDefault();
      handle.focus({ preventScroll: true });
      handle.setPointerCapture(event.pointerId);
      dragged = { from: event.clientX, width: box.getBoundingClientRect().width, chosen: 0 };
    });
    handle.addEventListener("pointermove", function (event) {
      if (dragged) {
        dragged.chosen = resize(dragged.width + bar.widens * (event.clientX - dragged.from));
      }
    });
    handle.addEventListener("lostpointercapture", function () {
      if (dragged && dragged.chosen) {
        writeRecord(bar.kept, String(dragged.chosen));
      }
      dragged = null;
    });
    handle.addEventListener("keydown", function (event) {
      var width = box.getBoundingClientRect().width;
      var to = { ArrowRight: width + bar.widens * rem(), ArrowLeft: width - bar.widens * rem(), Home: 0, End: Infinity }[event.key];
      if (to !== undefined) {
        event.preventDefault();
        writeRecord(bar.kept, String(resize(to)));
      }
    });

    var kept = parseFloat(readRecord(bar.kept));
    if (kept > 0) {
      reader.style.setProperty(bar.column, Math.max(bar.least * rem(), Math.min(kept, bar.most * rem())) + "px");
    }
    handle.setAttribute("aria-valuenow", String(kept > 0 ? kept : bar.usual * rem()));
    sidebars.push(bar);
    return bar;
  }

  function describeSidebars() {
    sidebars.forEach(function (bar) { bar.describe(); });
  }

  window.addEventListener("resize", describeSidebars);

  // What the reader chose for the tree is kept for every document's page. With
  // nothing kept, a wide window starts with the tree beside the text and a
  // narrow one starts with it hidden.
  var treeBar = sidebar({
    box: "tree-box", button: "tree-switch", handle: "tree-width", named: "the document tree",
    state: "data-tree", says: ["shown", "hidden"], choice: "yoyo-document-tree",
    kept: "yoyo-document-tree-width", column: "--tree-width", least: 12, usual: 19, most: 26, widens: 1
  });
  treeBar.show(readRecord(treeBar.choice) ? readRecord(treeBar.choice) === "shown" : window.matchMedia("(min-width: 900px)").matches);

  // byTitle orders documents under one parent by the title the tree shows,
  // ignoring case.
  function byTitle(one, other) {
    return (one.title || one.id).localeCompare(other.title || other.id, "en", { sensitivity: "accent" });
  }

  function caretSays(caret, line) {
    caret.setAttribute("aria-expanded", String(isOpen(line.id)));
    caret.setAttribute("aria-label", (isOpen(line.id) ? "Close " : "Open ") + (line.title || line.id));
    caret.textContent = isOpen(line.id) ? "▾" : "▸";
  }

  // noCaret holds the triangle's place on a line with nothing under it, so
  // every name under one parent starts at the same place.
  function noCaret() {
    var place = document.createElement("span");
    place.className = "tree-caret";
    return place;
  }

  // problemInShort is a tree problem in a few words, as the read model says it.
  function problemInShort(problem) {
    return problem.short || "a problem with its place";
  }

  // treeNote is a note in the tree as one short line, a button that opens to the
  // whole sentence under it.
  function treeNote(key, className, short, whole) {
    var box = document.createElement("div");
    box.className = className;
    var sentence = paragraph("tree-whole", whole);
    sentence.id = "tree-whole-" + key;
    var button = actionButton(short, function () { tell(!toldWhole[key]); });
    button.className = "fold tree-short";
    button.setAttribute("aria-controls", sentence.id);
    function tell(open) {
      toldWhole[key] = open;
      sentence.hidden = !open;
      button.setAttribute("aria-expanded", String(open));
    }
    tell(!!toldWhole[key]);
    box.appendChild(button);
    box.appendChild(sentence);
    return box;
  }

  // showProblem brings one of this document's tree problems into view, open,
  // with the branches above it open. Where the tree could not be drawn, the same
  // problem among the lines about the document is gone to instead.
  function showProblem(at) {
    toldWhole[id + "-problem-" + at] = true;
    closedFiltered = {};
    treeBar.show(true, false);
    drawTree(tree);
    var sentence = document.getElementById("tree-whole-" + id + "-problem-" + at);
    if (!sentence) {
      document.getElementById("document-problems").focus();
      return;
    }
    sentence.previousElementSibling.scrollIntoView({ block: "center" });
    sentence.previousElementSibling.focus({ preventScroll: true });
  }

  // drawTree draws the tree folding: the overview at the top, each document
  // under its parent in title order, the branches leading to this document
  // open, and a last branch for documents not placed yet; each line says,
  // whether its branch is open or closed, how many documents are directly under it
  // (directly_under_says) and how much is unsettled at it and below
  // (unsettled_below), as the read model counted them, in short beside its name
  // and as a whole sentence (pageWords.shortCount), and the problems with
  // its place, each one line. While the filter is on, it draws the documents
  // the filter shows with every branch that holds one open, their parents in
  // quieter text, and the document being read whether or not it matches, said
  // where it does not. The page counts nothing itself
  // (docs/designs/documents-pass-what-is-shown.md).
  function drawTree(documents) {
    lines = documents.tree || [];
    clear(treeList);
    if (documents.problem || lines.length === 0) {
      text("tree-note", "The document tree could not be drawn: " + (documents.problem || "the documents reading holds no tree") + ".");
      return;
    }
    text("tree-note", "");
    var byID = {};
    var children = {};
    lines.forEach(function (line) {
      byID[line.id] = line;
    });
    var unplaced = [];
    lines.forEach(function (line) {
      if (line.parent && byID[line.parent]) {
        (children[line.parent] = children[line.parent] || []).push(line);
      } else if (line.id !== documents.overview) {
        unplaced.push(line);
      }
    });
    Object.keys(children).forEach(function (parent) {
      children[parent].sort(byTitle);
    });
    unplaced.sort(byTitle);
    opened[documents.overview] = true;
    for (var at = byID[id]; at && at.parent && byID[at.parent]; at = byID[at.parent]) {
      opened[at.parent] = true;
    }
    // stays says a document is drawn: for itself, as the one being read, or for
    // one below it.
    function stays(line) {
      return filter.holds(line.id) || line.id === id || (children[line.id] || []).some(stays);
    }
    function branch(line, into) {
      var quiet = !filter.holds(line.id);
      var item = document.createElement("li");
      item.className = "tree-entry";
      var head = document.createElement("div");
      head.className = "tree-entry-head" + (quiet ? " tree-quiet" : "");
      var kids = (children[line.id] || []).filter(stays);
      var nested = null;
      if (kids.length > 0) {
        var caret = document.createElement("button");
        caret.type = "button";
        caret.className = "tree-caret";
        caretSays(caret, line);
        caret.addEventListener("click", function () {
          turnBranch(line.id);
          caretSays(caret, line);
          nested.hidden = !isOpen(line.id);
        });
        head.appendChild(caret);
      } else {
        head.appendChild(noCaret());
      }
      var says = document.createElement("div");
      says.className = "tree-entry-says";
      head.appendChild(says);
      var name = document.createElement("a");
      name.className = "tree-name";
      name.setAttribute("href", filter.address(pageAddress.under(root, line.address)));
      name.textContent = line.title || line.id;
      if (line.id === id) {
        name.setAttribute("aria-current", "page");
      }
      says.appendChild(name);
      var mark = (line.labels || []).find(function (label) { return label.short; });
      if (mark) {
        says.appendChild(document.createTextNode(" "));
        says.appendChild(pageWords.shortLabel(mark));
      }
      if (line.id === id) {
        head.setAttribute("data-here", "true");
        if (quiet) {
          says.appendChild(document.createTextNode(" "));
          says.appendChild(pageWords.stateWord("Does not match the filter", "plain"));
        }
      }
      // The count takes in the documents below, so where there are any it says
      // "in all": the document's own page may say that nothing in it is unsettled.
      says.appendChild(document.createTextNode(" "));
      says.appendChild(pageWords.shortCount(
        (line.directly_under_says ? pageWords.underIt(line.directly_under_says) + ", " : "") + (line.unsettled_below || 0) + " unsettled" + (kids.length > 0 ? " in all" : ""),
        (line.id === id ? "you are reading this; " : "") + (line.directly_under_says ? line.directly_under_says + "; " : "") +
        (line.unsettled_below ? line.unsettled_below + " unsettled here and below" : "nothing unsettled here or below") +
        (quiet && line.id !== id ? "; it does not match the filter, and is here because a document below it is shown" : "")));
      item.appendChild(head);
      (line.problems || []).forEach(function (problem, at) {
        item.appendChild(treeNote(line.id + "-problem-" + at, "tree-problem", "Problem: " + problemInShort(problem),
          "Tree problem: " + problem.says + " Who fixes it: " + problem.fixed_by));
      });
      if (line.open_edits) {
        item.appendChild(treeNote(line.id + "-edits", "tree-open", plural(line.open_edits.length, "open edit"),
          "Unsettled here: " + openEditsSay(line.open_edits) + "."));
      }
      if (kids.length > 0) {
        nested = document.createElement("ul");
        nested.hidden = !isOpen(line.id);
        kids.forEach(function (child) {
          branch(child, nested);
        });
        item.appendChild(nested);
      }
      into.appendChild(item);
    }
    if (byID[documents.overview] && stays(byID[documents.overview])) {
      branch(byID[documents.overview], treeList);
    }
    unplaced = unplaced.filter(stays);
    if (unplaced.length > 0) {
      var stray = document.createElement("li");
      stray.className = "tree-entry";
      var heading = document.createElement("div");
      heading.className = "tree-entry-head";
      heading.appendChild(noCaret());
      var headingSays = document.createElement("div");
      headingSays.className = "tree-entry-says";
      headingSays.textContent = "Not placed in the document tree yet";
      heading.appendChild(headingSays);
      stray.appendChild(heading);
      var strays = document.createElement("ul");
      unplaced.forEach(function (line) {
        branch(line, strays);
      });
      stray.appendChild(strays);
      treeList.appendChild(stray);
    }
  }

  var searchWords = document.getElementById("search-words");
  var searchResults = document.getElementById("search-results");

  document.getElementById("search").addEventListener("submit", function (event) {
    event.preventDefault();
  });

  // Search asks the dashboard, which looks through the titles and text of
  // every document in the tree (readmodel.SearchDocuments), and lists each
  // document found with the passages that hold the words quoted under it; it
  // also lists this document's own passages that hold them, each named in
  // words, and a passage found here is selected where it stands. A search
  // starts once typing pauses, and an answer to words since changed is
  // dropped. While the filter on the tree is on, only documents it shows are
  // looked through.
  var searchAsked = 0;
  var searchPause = null;

  searchWords.addEventListener("input", function () {
    window.clearTimeout(searchPause);
    searchPause = window.setTimeout(search, 250);
  });

  function search() {
    var words = searchWords.value.trim();
    searchAsked += 1;
    var asked = searchAsked;
    clear(searchResults);
    if (words === "") {
      return;
    }
    var said = document.createElement("p");
    said.className = "search-count";
    said.textContent = "Searching every document in the tree…";
    searchResults.appendChild(said);
    fetch(root + "api/document-search?words=" + encodeURIComponent(words) + "&show=" + encodeURIComponent(filter.shown()), {
      headers: { Accept: "application/json", Authorization: "Bearer " + token() },
      cache: "no-store"
    }).then(function (response) {
      return response.json().then(function (body) {
        if (!response.ok) {
          throw new Error((body && body.error) || (response.status + " " + response.statusText));
        }
        return body;
      });
    }).then(function (answer) {
      if (asked === searchAsked) {
        drawSearch(words, answer, null);
      }
    }).catch(function (error) {
      if (asked === searchAsked) {
        drawSearch(words, null, error.message);
      }
    });
  }

  function drawSearch(words, answer, problem) {
    clear(searchResults);
    var wantedWords = words.toLowerCase();
    var here = passages.filter(function (passage) {
      return passage.text.toLowerCase().indexOf(wantedWords) >= 0;
    });
    var found = (answer && answer.found) || [];
    var said = document.createElement("p");
    said.className = "search-count";
    said.textContent = (problem
      ? "The other documents could not be searched: " + problem + ". "
      : plural(found.length, "document") + " in the tree with these words in the title or text" + (filter.on() ? " and shown by the filter" : "") +
        (answer.more ? ", the first " + found.length + " shown" : "") +
        (answer.unread ? ", and " + plural(answer.unread, "document") + " searched by title only, because its text could not be read" : "") + "; ") +
      plural(here.length, "passage") + " in this document with them in the text.";
    searchResults.appendChild(said);
    var list = document.createElement("ul");
    list.className = "search-list";
    found.forEach(function (each) {
      var item = document.createElement("li");
      var a = document.createElement("a");
      a.setAttribute("href", filter.address(pageAddress.under(root, each.address)));
      a.textContent = each.title + " (" + each.kind + ")";
      item.appendChild(a);
      var where = document.createElement("span");
      where.className = "search-count";
      where.textContent = (each.id === id ? " you are reading this;" : "") +
        (each.in_title ? " in the title" + (each.matches ? "," : "") : "") +
        (each.matches ? " " + plural(each.matches, "passage") : "");
      item.appendChild(where);
      (each.passages || []).forEach(function (quoted) {
        var quote = document.createElement("p");
        quote.className = "search-quote";
        quote.textContent = "“" + quoted + "”";
        item.appendChild(quote);
      });
      list.appendChild(item);
    });
    here.forEach(function (passage) {
      var item = document.createElement("li");
      var button = document.createElement("button");
      button.type = "button";
      button.className = "search-passage";
      button.textContent = passage.name;
      button.addEventListener("click", function () {
        select(passage, true);
        follow();
        passage.element.scrollIntoView({ block: "center" });
        passage.element.focus();
      });
      item.appendChild(button);
      list.appendChild(item);
    });
    searchResults.appendChild(list);
  }

  // ---- passages -------------------------------------------------------------

  function firstWords(words) {
    var all = words.split(/\s+/).filter(Boolean);
    return all.slice(0, 8).join(" ") + (all.length > 8 ? "…" : "");
  }

  // markPassages makes each paragraph and list entry of the formatted text a
  // passage: reachable by Tab in reading order, named in words, addressed by
  // its heading and its place under it, and marked Agreed where the reading
  // says it is. Which passages are agreed is the harness's one rule
  // (internal/artifact/passages.go), sent with the reading, and the page keeps
  // no list of agreed headings of its own; a browser test holds the addresses
  // drawn here to the ones the reading names.
  function markPassages(reading) {
    var found = [];
    var headings = [];
    var counts = {};
    var agreed = {};
    var recorded = {};
    var threads = threadsIn(reading);
    (reading.passages || []).forEach(function (passage) {
      agreed[passage.address] = passage.agreed === true;
      recorded[passage.address] = passage;
    });
    function take(element) {
      var under = headings.length > 0 ? headings[headings.length - 1] : null;
      var key = under ? under.anchor : "top";
      counts[key] = (counts[key] || 0) + 1;
      var words = element.textContent.replace(/\s+/g, " ").trim();
      if (words === "") {
        return;
      }
      var address = key + "/" + counts[key];
      var known = recorded[address] || {};
      var passage = {
        threaded: false, messages: 0, repliedAt: 0, unanswered: false, answering: false, step: "", unseen: false, unsent: "",
        under: under ? under.text : "",
        element: element, address: address, text: words, agreed: agreed[address] === true,
        id: known.id || "", reworded: known.reworded || 0,
        heading: headings.map(function (heading) { return heading.text; }).join(" > "),
        name: reading.title + (under ? ", under “" + under.text + "”" : "") + ": “" + firstWords(words) + "”"
      };
      element.classList.add("passage");
      element.setAttribute("tabindex", "0");
      element.setAttribute("data-address", passage.address);
      drawMarks(passage);
      takeThread(passage, threads[address], reading.threads_unread);
      found.push(passage);
    }
    Array.prototype.forEach.call(formattedView.children, function (child) {
      var level = /^H([1-6])$/.exec(child.tagName);
      if (level) {
        while (headings.length > 0 && headings[headings.length - 1].level >= Number(level[1])) {
          headings.pop();
        }
        headings.push({ level: Number(level[1]), text: child.textContent.trim(), anchor: child.getAttribute("data-anchor") });
        return;
      }
      if (child.tagName === "P") {
        take(child);
      } else if (child.tagName === "UL" || child.tagName === "OL") {
        Array.prototype.forEach.call(child.children, function (entry) {
          if (entry.tagName === "LI") {
            take(entry);
          }
        });
      }
    });
    return found;
  }

  // threadsIn is the passages a reading names as having a thread in the Lead
  // Product Manager's conversation, by address, and repliedAt when her latest
  // reply in one was recorded, 0 where she has not replied.
  function threadsIn(reading) {
    var threads = {};
    (reading.threads || []).forEach(function (thread) { threads[thread.address] = thread; });
    return threads;
  }

  function repliedAt(thread) {
    return (thread && Date.parse(thread.replied_at)) || 0;
  }

  // drawMarks puts on a passage the marks its reading gives it, Agreed, its
  // identity and the revision that reworded it, in place of any it carried,
  // so a later reading of the same text changes the marks and nothing else. The
  // word for how much of it is built is drawn apart from them (drawWords).
  function drawMarks(passage) {
    var element = passage.element;
    Array.prototype.slice.call(element.children).forEach(function (child) {
      if (child.classList.contains("passage-mark") && child !== passage.marker && child !== passage.editMark && child !== passage.wordMark) {
        element.removeChild(child);
      } else if (child.classList.contains("passage-reworded")) {
        var before = child.previousSibling;
        if (before && before.nodeType === 3 && before.textContent === " ") {
          element.removeChild(before);
        }
        element.removeChild(child);
      }
    });
    element.classList.toggle("passage-agreed", passage.agreed);
    if (passage.agreed) {
      var mark = document.createElement("span");
      mark.className = "passage-mark state-word tone-plain";
      mark.textContent = "Agreed";
      element.insertBefore(mark, element.firstChild);
    }
    if (passage.id) {
      element.setAttribute("data-identity", passage.id);
    } else {
      element.removeAttribute("data-identity");
    }
    if (passage.reworded) {
      // A passage whose words changed in the revision read says so beside
      // it, in words (section 5 of the passage identity design).
      var reworded = document.createElement("span");
      reworded.className = "passage-reworded";
      reworded.textContent = "Reworded in revision " + passage.reworded;
      var actionsHere = element.querySelector(":scope > .passage-actions") || passage.marker || passage.editMark || null;
      element.insertBefore(document.createTextNode(" "), actionsHere);
      element.insertBefore(reworded, actionsHere);
    }
  }

  // markerSays is what the marker beside a passage says, a line for each thing:
  // how many messages its thread holds, what became of the latest of them, and
  // whether words about it are written and not sent. It says nothing where there
  // is no thread and no such words, and the passage then has no marker.
  function markerSays(passage) {
    var says = [];
    if (passage.threaded) {
      says.push("Thread" + (passage.messages > 0 ? ": " + plural(passage.messages, "message") : ""));
    }
    if (passage.unseen) {
      says.push("New answer");
    }
    if (passage.unanswered) {
      says.push("No reply yet");
    }
    if (passage.answering) {
      says.push("Answer on its way");
    }
    if (passage.threaded && (passage.step === "not-sent" || passage.step === "not-known-if-sent")) {
      says.push(pageWords.said("step", passage.step));
    }
    if (passage.unsent && says.indexOf(passage.unsent) < 0) {
      says.push(passage.unsent);
    }
    return says;
  }

  // drawMarker puts the marker beside a passage, as the last thing in it: in the
  // margin at its right where there is one, and on a line of its own under the
  // passage where there is not (dashboard.css, .passage-thread-mark). Pressing it
  // does what a click on the passage does. One already there is changed in place,
  // so the keyboard stays on it.
  function drawMarker(passage) {
    var element = passage.element;
    var says = markerSays(passage);
    element.classList.toggle("passage-threaded", says.length > 0);
    // The room a marker of several lines needs beside a short passage.
    element.setAttribute("data-marker-lines", String(says.length));
    if (says.length === 0) {
      if (passage.marker) {
        element.removeChild(passage.marker);
        passage.marker = null;
      }
      return;
    }
    if (!passage.marker) {
      passage.marker = actionButton("", function () { openIts(passage); });
      passage.marker.className = "passage-mark passage-thread-mark";
      element.insertBefore(passage.marker, passage.editMark || null);
    }
    var words = says.join(". ") + ". About " + passage.name;
    if (passage.marker.getAttribute("aria-label") === words) {
      return;
    }
    passage.marker.setAttribute("aria-label", words);
    clear(passage.marker);
    says.forEach(function (line, at) {
      var span = document.createElement("span");
      span.textContent = line;
      passage.marker.appendChild(document.createTextNode(at > 0 ? " " : ""));
      passage.marker.appendChild(span);
    });
  }

  // drawEditMark puts a mark beside a passage whose edit is kept in this browser
  // and not submitted, under its conversation's marker and drawn as that is. It
  // says which edit it is about and how far it got, and pressing it opens the
  // edit. It goes once there is no such edit.
  function drawEditMark(passage) {
    var draft = draftFor(passage);
    var element = passage.element;
    element.classList.toggle("passage-edited", draft !== null);
    if (!draft) {
      if (passage.editMark) {
        element.removeChild(passage.editMark);
        passage.editMark = null;
      }
      return;
    }
    if (!passage.editMark) {
      passage.editMark = actionButton("", function () { openEdit(passage); });
      passage.editMark.className = "passage-mark passage-thread-mark passage-edit-mark";
      element.appendChild(passage.editMark);
    }
    var says = isSubmitting(passage) ? "sending…" : draft.sent ? "not known if sent" : "not submitted";
    var words = "Your edit: " + says + ". Open your edit of " + passage.name;
    if (passage.editMark.getAttribute("aria-label") === words) {
      return;
    }
    passage.editMark.setAttribute("aria-label", words);
    clear(passage.editMark);
    ["Your edit:", says].forEach(function (line, at) {
      var span = document.createElement("span");
      span.textContent = line;
      passage.editMark.appendChild(document.createTextNode(at > 0 ? " " : ""));
      passage.editMark.appendChild(span);
    });
  }

  function drawEditMarks() {
    var edited = editsKept().map(passageOfDraft);
    passages.forEach(function (passage) {
      if (passage.editMark || edited.indexOf(passage) >= 0) {
        drawEditMark(passage);
      }
    });
  }

  function openEdit(passage) {
    select(passage);
    follow();
    startEdit();
  }

  // drawThreaded says, among the lines above the text, how many passages have a
  // thread and how many have words not sent, with a link to each that does what
  // a click on the passage does. A list is drawn again only when the passages in
  // it change, and what each says is kept current in place.
  function drawThreaded() {
    if (!shown) {
      return;
    }
    var unread = (shown.threads_unread || []).length > 0;
    var threaded = passages.filter(function (passage) { return passage.threaded; });
    var unsent = passages.filter(function (passage) { return passage.unsent !== ""; });
    var many = formatted ? threaded.length : (shown.threads || []).length;
    labelled("document-threaded", "Threads:", " " + (many > 0
      ? (unread ? "at least " : "") + plural(many, "passage") + (many === 1 ? " has" : " have") + " a thread." +
        (formatted ? "" : " Which they are is not shown, because the formatted view is not available.")
      : unread ? "none was found, but not all of the conversation could be read." : "no passage has a thread yet."));
    listPassages("document-threaded-list", threaded);
    document.getElementById("document-unsent").hidden = unsent.length === 0;
    labelled("document-unsent", "Not sent:", " " + plural(unsent.length, "passage") + (unsent.length === 1 ? " has" : " have") +
      " a message you wrote that was not sent, or may not have been.");
    listPassages("document-unsent-list", unsent);
    aboutSays.threads = many > 0 ? (unread ? "at least " : "") + plural(many, "passage") : unread ? "none found, but not all could be read" : "none";
    aboutSays.unsent = unsent.length > 0 ? plural(unsent.length, "passage") : "";
    drawAbout();
  }

  function listPassages(boxID, listed) {
    var box = document.getElementById(boxID);
    var holds = listed.map(function (passage) { return passage.address; }).join("\n");
    if (box.getAttribute("data-holds") !== holds) {
      var focused = box.contains(document.activeElement) ? document.activeElement.getAttribute("data-address") : null;
      box.setAttribute("data-holds", holds);
      clear(box);
      box.hidden = listed.length === 0;
      tenRows(box, document.createElement("ul"), listed.map(function (passage) {
        var row = document.createElement("li");
        var a = linkTo("#" + encodeURI(passage.id || passage.address), (passage.under ? "Under “" + passage.under + "”: " : "") + "“" + firstWords(passage.text) + "”");
        a.setAttribute("data-address", passage.address);
        a.addEventListener("click", function (event) {
          if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
            return;
          }
          event.preventDefault();
          if (formattedView.hidden) {
            setView("formatted", true);
          }
          passageAt(passage.address).element.scrollIntoView({ block: "center" });
          openIts(passageAt(passage.address));
        });
        row.appendChild(a);
        row.appendChild(document.createElement("span"));
        return row;
      }), "passages");
      var again = focused && box.querySelector("a[data-address=\"" + CSS.escape(focused) + "\"]");
      if (again) {
        again.focus({ preventScroll: true });
      }
    }
    listed.forEach(function (passage, at) {
      var says = box.querySelectorAll("li > span")[at];
      var words = " " + markerSays(passage).join(", ");
      if (says.textContent !== words) {
        says.textContent = words;
      }
    });
  }

  // remarkPassages takes the marks of a later reading whose text is the one
  // drawn, so its passages are the same, at the same addresses. A thread never
  // goes away, so a reading that names none, as when her conversation could
  // not be read, takes no Thread mark off.
  function remarkPassages(reading) {
    var recorded = {};
    var threads = threadsIn(reading);
    takeAnsweredUpTo(reading);
    (reading.passages || []).forEach(function (passage) { recorded[passage.address] = passage; });
    passages.forEach(function (passage) {
      takeThread(passage, threads[passage.address], reading.threads_unread);
      var known = recorded[passage.address] || {};
      var agreed = known.agreed === true;
      var identity = known.id || "";
      var reworded = known.reworded || 0;
      if (agreed === passage.agreed && identity === passage.id && reworded === passage.reworded) {
        return;
      }
      passage.agreed = agreed;
      passage.id = identity;
      passage.reworded = reworded;
      drawMarks(passage);
    });
    tellOfAnswers();
    settleNotKnown();
  }

  // takeThreadsByIdentity takes the threads of a later reading whose text is
  // not the one drawn. An address may name another passage there, so only a
  // passage with an identity is matched. The reading's other answers are not
  // counted as told of (takeAnsweredUpTo), so they are once its text is shown.
  // A passage it cannot match that says an answer is on its way has its own
  // thread read instead, by the address the text shown gave it, so the words go
  // when the answer arrives. It is done once those have been read.
  function takeThreadsByIdentity(reading) {
    var threads = threadsIn(reading);
    var matched = [];
    (reading.passages || []).forEach(function (known) {
      var passage = identityShape.test(known.id || "") ? passageAt(known.id) : null;
      if (passage) {
        matched.push(passage);
        takeThread(passage, threads[known.address], reading.threads_unread);
      }
    });
    tellOfAnswers();
    return Promise.all(passages.filter(function (passage) {
      return passage.answering && matched.indexOf(passage) === -1;
    }).map(readMarks));
  }

  // takeThread takes what a reading says of one passage's thread: that it has
  // one, how many messages it holds, when her latest reply in it was recorded,
  // whether the latest message has no reply yet, whether an answer is on its way,
  // and the step of the latest message that has one, all as the read model says
  // them. Where the reading names none, no answer is on its way there any more,
  // unless some of her conversation could not be read, which unread names. Nor
  // does such a reading lower the count.
  function takeThread(passage, thread, unread) {
    var whole = (unread || []).length === 0;
    if (thread) {
      passage.threaded = true;
      passage.messages = whole ? thread.messages || 0 : Math.max(passage.messages, thread.messages || 0);
      passage.repliedAt = Math.max(passage.repliedAt, repliedAt(thread));
      passage.unanswered = thread.no_reply_yet === true;
      passage.answering = thread.answer_on_its_way === true;
      passage.step = thread.step || "";
    } else if (whole) {
      passage.unanswered = false;
      passage.answering = false;
    }
    drawMarker(passage);
  }

  // identityShape is a passage's identity as the header records it, such as
  // p12.3, which a link names in place of an address where it has one.
  var identityShape = /^p[0-9]+\.[0-9]+$/;

  // passageAt is the passage an address or an identity names.
  function passageAt(address) {
    var byIdentity = identityShape.test(address);
    for (var i = 0; i < passages.length; i += 1) {
      if (byIdentity ? passages[i].id === address : passages[i].address === address) {
        return passages[i];
      }
    }
    return null;
  }

  function passageOf(element) {
    for (var i = 0; i < passages.length; i += 1) {
      if (passages[i].element === element) {
        return passages[i];
      }
    }
    return null;
  }

  var selected = null;
  var actions = null;
  // lastAt is the passage whose place is kept as the one last read while it is in
  // the window: the one selected, or, after a reload, the one returned to.
  var lastAt = null;
  var passageNote = document.getElementById("passage-note");

  // select puts the one small button that opens the menu of actions at the
  // end of the passage and nowhere else, and keeps the passage in this
  // browser as the one last read.
  function select(passage, quietly) {
    window.clearTimeout(clickWaits);
    if (selected === passage) {
      return;
    }
    if (editing) {
      stopEdit();
    }
    if (actions) {
      actions.parentNode.removeChild(actions);
    }
    if (selected) {
      selected.element.removeAttribute("data-selected");
    }
    selected = passage;
    lastAt = passage;
    passage.element.setAttribute("data-selected", "true");
    actions = document.createElement("span");
    actions.className = "passage-actions";
    var button = document.createElement("button");
    button.type = "button";
    button.textContent = "Actions";
    button.setAttribute("aria-label", "Actions for " + passage.name);
    button.setAttribute("aria-haspopup", "menu");
    button.setAttribute("aria-expanded", "false");
    // Pressing it keeps a highlight, so the menu can ask about those words.
    button.addEventListener("mousedown", function (event) { event.preventDefault(); });
    button.addEventListener("click", function () {
      if (menuOpener === button) {
        closeMenu(true);
        return;
      }
      settleHighlight(false);
      var at = button.getBoundingClientRect();
      openMenu(passage, button, highlight && highlight.within && highlight.passage === passage ? highlight : null, { x: at.left, y: at.bottom + 4 });
    });
    actions.appendChild(button);
    passage.element.insertBefore(actions, passage.marker || passage.editMark || null);
    keep("last-read", passage.address);
    tellOfAnswers();
    if (!quietly) {
      passageNote.textContent = "";
    }
  }

  // A click on a passage waits a moment for a second one, because a double or a
  // triple click highlights words, and highlighting changes neither the passage
  // selected nor the thread shown. A tap does not wait.
  var clickWaits = 0;
  formattedView.addEventListener("mousedown", function (event) {
    if (event.detail > 1) {
      window.clearTimeout(clickWaits);
    }
  });
  formattedView.addEventListener("click", function (event) {
    if (event.target.closest("a, button, textarea, input, select, .passage-word, .passage-actions, .passage-editor, .highlight-actions")) {
      return;
    }
    // A click that ends a highlight leaves it to the highlight's own menu.
    if (highlightRange()) {
      return;
    }
    var passage = passageOf(event.target.closest(".passage"));
    window.clearTimeout(clickWaits);
    if (passage && event.pointerType === "touch") {
      openIts(passage);
    } else if (passage) {
      clickWaits = window.setTimeout(function () {
        if (!highlightRange() && passages.indexOf(passage) >= 0) {
          openIts(passage);
        }
      }, 300);
    }
  });

  // openIts is what a click on a passage does, and Enter on it, its marker and
  // its links near the top of the page: it selects the passage and shows its own
  // thread in the sidebar in place of whatever was there. With the sidebar hidden,
  // a passage with no thread, and no words about it not sent, leaves it hidden.
  function openIts(passage) {
    select(passage);
    if (side.hidden ? markerSays(passage).length > 0 : panelKind !== "thread" || panelFor !== passage) {
      openPanel("thread");
    }
  }

  // follow keeps the sidebar, where it is shown, on the passage selected some
  // other way than by a click, and leaves the keyboard and the window alone.
  function follow() {
    if (!side.hidden && panelFor !== selected) {
      openPanel("thread", null, { passage: selected, quiet: true });
    }
  }

  // ---- the menu of what can be done with a passage --------------------------
  //
  // One menu, opened by a right click on a passage, under the selected
  // passage's small button, or by words highlighted in the text. The
  // page's security policy refuses styles written in the page's text or in a
  // style attribute, and allows a script to set single style properties, which
  // is how the menu is placed. It lies in the page rather than the window, so
  // it stays by its passage when the page scrolls.

  var menu = document.getElementById("passage-menu");
  // menuOpener is what gets the focus back when the menu closes: the small
  // button, or the passage that was right-clicked. It is null while closed.
  // menuHighlight is the highlight the menu stands by, or null.
  var menuOpener = null;
  var menuHighlight = null;

  // openMenu opens the menu for a passage, its first line naming it. words is
  // the highlight its entries carry, or null for the whole passage. at is the
  // point in the window it opens at, kept wholly inside it, with the keyboard
  // put in it; without one it stands by the highlight, and the keyboard and the
  // highlight are left alone so the words can be copied. Words in no passage, in
  // a heading or a code block, can only be asked about.
  function openMenu(passage, from, words, at) {
    closeMenu(false);
    clear(menu);
    var within = !words || words.within;
    var named = "“" + firstWords(wordsApart(passage.element)) + "”";
    menu.setAttribute("aria-label", within ? "What you can do with " + passage.name : "What you can do with the words you highlighted");
    var about = paragraph("passage-menu-about", within ? named : "These words are in no passage. A question about them is kept with " + named + ".");
    about.setAttribute("role", "presentation");
    menu.appendChild(about);
    // Choosing an entry selects its passage, and the sidebar follows it.
    function onIt(then) {
      return function () {
        select(passage);
        then();
      };
    }
    [["Ask about this", function () {
      if (words) {
        askAboutHighlight(words);
      } else {
        select(passage);
        openPanel("thread");
      }
    }],
      ["Suggest an edit", function () {
        var chosen = words && placeInPassage(words);
        if (words) {
          dropHighlight();
          window.getSelection().removeAllRanges();
        }
        select(passage);
        follow();
        startEdit(null, chosen);
      }],
      ["What it connects to", onIt(function () { openPanel("graph"); })],
      ["What an edit would affect", onIt(function () { openPanel("impact"); })],
      ["What became of its edits", onIt(function () { openPanel("outcome"); })],
      ["Its delivery", onIt(function () { openPanel("delivery"); })],
      ["How it is checked", onIt(function () { openPanel("verification"); })],
      ["Copy link", onIt(function () { follow(); copyLink(); })]].slice(0, within ? undefined : 1).forEach(function (pair) {
      var item = document.createElement("button");
      item.type = "button";
      item.setAttribute("role", "menuitem");
      item.setAttribute("tabindex", "-1");
      item.textContent = pair[0];
      item.addEventListener("click", function () {
        closeMenu(!menuHighlight || menu.contains(document.activeElement));
        pair[1]();
      });
      menu.appendChild(item);
    });
    menu.hidden = false;
    menuOpener = from;
    if (from.hasAttribute("aria-expanded")) {
      from.setAttribute("aria-expanded", "true");
    }
    menu.style.maxHeight = "";
    if (!at) {
      menuHighlight = words;
      words.bar.hidden = true;
      placeByHighlight(menu, words);
      return;
    }
    menu.style.left = "0px";
    menu.style.top = "0px";
    var drawn = menu.getBoundingClientRect();
    var width = document.documentElement.clientWidth;
    menu.style.left = Math.max(8, Math.min(at.x, width - drawn.width - 8)) - drawn.left + "px";
    menu.style.top = Math.max(8, Math.min(at.y, window.innerHeight - drawn.height - 8)) - drawn.top + "px";
    intoMenu();
  }

  // wordsApart is a passage's text with a space between a list entry and the
  // entries under it, which the passage's own text runs together.
  function wordsApart(element) {
    var entry = null;
    return textIn(document.createRange(), element).map(function (part) {
      var was = entry;
      entry = part.node.parentElement.closest("li, p");
      return (was && was !== entry ? " " : "") + part.node.data;
    }).join("");
  }

  function menuItems() {
    return Array.prototype.slice.call(menu.querySelectorAll("button"));
  }

  function intoMenu() {
    menuItems()[0].focus({ preventScroll: true });
  }

  // closeMenu closes the menu, and shows the small button by the words it stood
  // by while they are still highlighted.
  function closeMenu(giveFocusBack) {
    if (!menuOpener) {
      return;
    }
    var from = menuOpener;
    var words = menuHighlight;
    menuOpener = null;
    menuHighlight = null;
    menu.hidden = true;
    if (words && words === highlight) {
      words.bar.hidden = false;
      placeByHighlight(words.bar, words);
    }
    if (from.hasAttribute("aria-expanded")) {
      from.setAttribute("aria-expanded", "false");
    }
    if (giveFocusBack) {
      from.focus({ preventScroll: true });
    }
  }

  // Pressing the menu keeps the highlight its entries carry.
  menu.addEventListener("mousedown", function (event) { event.preventDefault(); });

  menu.addEventListener("keydown", function (event) {
    var items = menuItems();
    var at = items.indexOf(document.activeElement);
    var to = { ArrowDown: (at + 1) % items.length, ArrowUp: (at + items.length - 1) % items.length, Home: 0, End: items.length - 1 }[event.key];
    if (to !== undefined) {
      event.preventDefault();
      items[to].focus();
    } else if (event.key === "Escape") {
      event.preventDefault();
      closeMenu(true);
    } else if (event.key === "Tab") {
      // Tab leaves the menu and goes on from where it was opened.
      closeMenu(true);
    }
  });

  document.addEventListener("pointerdown", function (event) {
    if (menuOpener && !menu.contains(event.target) && !(menuOpener.tagName === "BUTTON" && menuOpener.contains(event.target))) {
      closeMenu(false);
    }
  }, true);

  formattedView.addEventListener("keydown", function (event) {
    if (event.key !== "Enter" || !event.target.classList.contains("passage")) {
      return;
    }
    var passage = passageOf(event.target);
    if (passage) {
      event.preventDefault();
      openIts(passage);
    }
  });

  // ---- highlighted words ----------------------------------------------------
  //
  // Words highlighted in the formatted text have the menu of the passage they
  // start in. A mouse's highlight opens it once the highlight is finished; while
  // it is closed, and for a highlight made by keyboard or by touch, a small
  // Actions button by the words opens it. Neither takes room in the text, and
  // highlighting alone selects no passage. Ask about this opens the passage's
  // thread with every highlighted word, however many passages they run over,
  // quoted above the message box; the thread section sends them.

  // highlight is { range, words, passage, within, bar, button, says, reached },
  // or null: within says that some of the words are in the passage, which
  // otherwise is only the last one above them, and reached that Tab has been
  // to its button or menu.
  var highlight = null;
  var highlightAsked = "";
  var pendingHighlight = "";
  var pointerHeld = false;
  var rightClick = null;
  var highlightSettle = 0;
  // press is the latest press of a pointer: what made it, how many clicks in a
  // row it is, and whether a highlight it makes opens the menu. menuAwaited is
  // that such a highlight is finished and its menu about to open.
  var press = { by: "mouse", clicks: 0, opens: false };
  var menuAwaited = false;
  // anotherClick is how long after a double click a third may still come.
  var anotherClick = 500;
  // highlightLimit is the most an ask carries of the highlighted words, in
  // bytes, as the dashboard holds it (internal/dashboard/acts.go).
  var highlightLimit = 8192;
  // notTheText is what the page puts among the text, which is never part of a
  // highlight.
  var notTheText = ".passage-mark, .passage-reworded, .passage-actions, .highlight-actions";

  // highlightRange is the browser's highlight where it lies in the formatted
  // text, outside the editor and the page's own buttons, or null.
  function highlightRange() {
    var chosen = window.getSelection();
    if (!chosen || chosen.rangeCount === 0 || chosen.isCollapsed || formattedView.hidden) {
      return null;
    }
    var range = chosen.getRangeAt(0);
    var focused = document.activeElement;
    if (!formattedView.contains(range.commonAncestorContainer) || (focused && /^(TEXTAREA|INPUT)$/.test(focused.tagName))) {
      return null;
    }
    var outside = [range.startContainer, range.endContainer].some(function (container) {
      var at = container.nodeType === 1 ? container : container.parentElement;
      return at && at.closest(".passage-editor, .passage-actions, .highlight-actions");
    });
    return outside ? null : range;
  }

  // textIn is the text nodes of an element that are the document's own, each
  // with the part of it the range takes in, from and to, equal where it takes
  // none.
  function textIn(range, element) {
    var found = [];
    var walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
    for (var node = walker.nextNode(); node; node = walker.nextNode()) {
      if (!node.parentElement.closest(notTheText)) {
        var taken = range.intersectsNode(node);
        found.push({ node: node, from: taken && node === range.startContainer ? range.startOffset : 0,
          to: !taken ? 0 : node === range.endContainer ? range.endOffset : node.length });
      }
    }
    return found;
  }

  // startingPassage is the passage a highlight starts in, the first with a
  // highlighted word in it, and within true; or, for words in no passage, the
  // last passage above them, and within false.
  function startingPassage(range) {
    var above = null;
    for (var i = 0; i < passages.length; i += 1) {
      var element = passages[i].element;
      if (range.intersectsNode(element) && textIn(range, element).some(function (part) {
        return part.node.data.slice(part.from, part.to).trim() !== "";
      })) {
        return { passage: passages[i], within: true };
      }
      if (element.compareDocumentPosition(range.startContainer) & Node.DOCUMENT_POSITION_FOLLOWING) {
        above = passages[i];
      }
    }
    return { passage: above || passages[0] || null, within: false };
  }

  // placeInPassage is where the highlighted words stand in their passage's text,
  // as the editor holds it, with each run of spaces as one.
  function placeInPassage(found) {
    var before = "";
    var inside = "";
    textIn(found.range, found.passage.element).forEach(function (part) {
      if (part.to > part.from) {
        before += inside === "" ? part.node.data.slice(0, part.from) : "";
        inside += part.node.data.slice(part.from, part.to);
      } else if (inside === "") {
        before += part.node.data;
      }
    });
    var from = (before + inside.slice(0, inside.length - inside.trimStart().length)).replace(/\s+/g, " ").trimStart().length;
    return { from: from, to: from + inside.replace(/\s+/g, " ").trim().length };
  }

  function sameRange(a, b) {
    return a.compareBoundaryPoints(Range.START_TO_START, b) === 0 && a.compareBoundaryPoints(Range.END_TO_END, b) === 0;
  }

  // dropHighlight takes away the button by the words, and the menu where it
  // stands by them.
  function dropHighlight() {
    var gone = highlight;
    highlight = null;
    if (gone) {
      if (menuHighlight === gone) {
        closeMenu(false);
      }
      gone.bar.remove();
    }
  }

  // highlightedWords is the highlighted text as the browser gives it, line
  // breaks between passages included, without the page's own words in it, which
  // are hidden while it is read.
  function highlightedWords() {
    var own = Array.prototype.filter.call(formattedView.querySelectorAll(notTheText),
      function (element) { return !element.hidden; });
    own.forEach(function (element) { element.hidden = true; });
    var words = window.getSelection().toString().trim();
    own.forEach(function (element) { element.hidden = false; });
    return words;
  }

  // linesOf is where each highlighted line is drawn in the window.
  function linesOf(found) {
    var lines = [];
    textIn(found.range, formattedView).forEach(function (part) {
      if (part.to > part.from) {
        var range = document.createRange();
        range.setStart(part.node, part.from);
        range.setEnd(part.node, part.to);
        lines = lines.concat(Array.prototype.filter.call(range.getClientRects(), function (line) { return line.width > 0; }));
      }
    });
    return lines;
  }

  // placeByHighlight puts the menu or the button by the end of the highlighted
  // words in view, inside the window and not over them: under them, or else at
  // their right, above them or at their left, whichever is first with room. With
  // room nowhere, the menu is made short enough for the larger side and scrolls.
  function placeByHighlight(element, found) {
    var all = linesOf(found);
    if (all.length === 0) {
      return;
    }
    var seen = all.filter(function (line) { return line.bottom > 0 && line.top < window.innerHeight; });
    var lines = seen.length > 0 ? seen : all;
    var end = lines[lines.length - 1];
    var edge = function (side, pick) { return pick.apply(null, lines.map(function (line) { return line[side]; })); };
    var top = edge("top", Math.min);
    var bottom = edge("bottom", Math.max);
    // A touch screen puts handles of its own under the end of the words.
    var gap = press.by === "touch" ? 32 : 6;
    element.style.maxHeight = "";
    element.style.left = "0px";
    element.style.top = "0px";
    var drawn = element.getBoundingClientRect();
    var most = { x: document.documentElement.clientWidth - drawn.width - 8, y: window.innerHeight - drawn.height - 8 };
    // The button does not lie over the selected passage's own.
    var own = element !== menu && actions ? actions.getBoundingClientRect() : null;
    var at = [
      { x: end.right, y: bottom + gap },
      { x: edge("right", Math.max) + gap, y: end.top, beside: true },
      { x: end.right, y: top - gap - drawn.height },
      { x: edge("left", Math.min) - gap - drawn.width, y: end.top, beside: true }
    ].find(function (place) {
      var x = place.beside ? place.x : Math.max(8, Math.min(place.x, most.x));
      var y = place.beside ? Math.max(8, Math.min(place.y, most.y)) : place.y;
      return x >= 8 && x <= most.x && y >= 8 && y <= most.y &&
        !(own && x < own.right && x + drawn.width > own.left && y < own.bottom && y + drawn.height > own.top);
    });
    if (seen.length === 0) {
      at = { x: end.right, y: bottom + gap };
      most.y = Infinity;
    } else if (!at) {
      var under = window.innerHeight - bottom - gap - 8;
      var room = Math.max(under, top - gap - 8);
      if (room >= 96 && element === menu) {
        menu.style.maxHeight = room + "px";
        at = { x: end.right, y: under === room ? bottom + gap : 8 };
        most.y = Infinity;
      } else {
        at = { x: end.right, y: most.y };
      }
    }
    element.style.left = Math.max(8, Math.min(at.x, most.x)) - drawn.left + "px";
    element.style.top = (seen.length === 0 ? at.y : Math.max(8, Math.min(at.y, most.y))) - drawn.top + "px";
  }

  // What changes the shape of the text, such as a sidebar shown or a mark a new
  // reading adds, moves the words, and what stands by them goes with them.
  new ResizeObserver(function () {
    if (highlight) {
      placeByHighlight(menuHighlight === highlight ? menu : highlight.bar, highlight);
    }
  }).observe(document.getElementById("document"));

  // settleHighlight takes up the highlight as it now stands, with its button or,
  // where opens is set, its menu; or takes both away where nothing is
  // highlighted. A highlight already taken up is left as it is.
  function settleHighlight(opens) {
    window.clearTimeout(highlightSettle);
    menuAwaited = false;
    var range = highlightRange();
    if (range && highlight && sameRange(highlight.range, range)) {
      return;
    }
    dropHighlight();
    var words = range ? highlightedWords() : "";
    var starts = words === "" ? { passage: null } : startingPassage(range);
    if (!starts.passage) {
      return;
    }
    var bar = document.createElement("div");
    bar.className = "highlight-actions";
    var button = actionButton("Actions", function (event) {
      openMenu(found.passage, button, found);
      // The keyboard, which has no pointer to go on with, goes into the menu.
      if (event.detail === 0) {
        found.reached = true;
        intoMenu();
      }
    });
    button.setAttribute("aria-label", "Actions for the words you highlighted");
    button.setAttribute("aria-haspopup", "menu");
    button.setAttribute("aria-expanded", "false");
    var says = paragraph("", "");
    says.setAttribute("role", "status");
    bar.appendChild(button);
    bar.appendChild(says);
    // Pressing it keeps the highlight.
    bar.addEventListener("mousedown", function (event) { event.preventDefault(); });
    var found = { range: range.cloneRange(), words: words, passage: starts.passage, within: starts.within, bar: bar, button: button, says: says, reached: false };
    // It follows the block the highlight ends in, so Tab goes on from there and
    // the button is never among the words highlighted.
    var ends = range.endContainer === formattedView ? formattedView.childNodes[Math.max(0, range.endOffset - 1)] : range.endContainer;
    var item = (ends.nodeType === 1 ? ends : ends.parentElement).closest("#document-formatted li");
    if (item) {
      item.appendChild(bar);
    } else {
      while (ends.parentNode !== formattedView) {
        ends = ends.parentNode;
      }
      formattedView.insertBefore(bar, ends.nextSibling);
    }
    highlight = found;
    if (opens) {
      openMenu(found.passage, button, found);
    } else {
      placeByHighlight(bar, found);
    }
  }

  // askAboutHighlight opens the thread beside the passage the highlight
  // starts in, with the words quoted above the message box. Words too long to
  // send stay highlighted, and the page says by them how much too long they are.
  function askAboutHighlight(asked) {
    var bytes = new TextEncoder().encode(asked.words);
    if (bytes.length > highlightLimit) {
      var letters = Array.from(asked.words).length;
      var fit = Array.from(new TextDecoder().decode(bytes.slice(0, highlightLimit), { stream: true })).length;
      asked.says.textContent = "The words you highlighted are " + letters.toLocaleString("en-US") + " letters long, " + (letters - fit).toLocaleString("en-US") +
        " more than one question can carry. Highlight fewer and ask again.";
      placeByHighlight(asked.bar, asked);
      return;
    }
    dropHighlight();
    window.getSelection().removeAllRanges();
    select(asked.passage, true);
    pendingHighlight = asked.words;
    openPanel("thread");
  }

  document.addEventListener("selectionchange", function () {
    var range = highlightRange();
    if (!range) {
      window.clearTimeout(highlightSettle);
      menuAwaited = false;
      dropHighlight();
    } else if (pointerHeld) {
      if (highlight && !sameRange(highlight.range, range)) {
        dropHighlight();
      }
    } else if (!menuAwaited) {
      window.clearTimeout(highlightSettle);
      highlightSettle = window.setTimeout(settleHighlight, 200, false);
    }
  });

  document.addEventListener("mousedown", function (event) { press.clicks = event.detail; }, true);

  // While a pointer is held the highlight is still being made, so nothing is
  // done with it until the pointer is let go.
  document.addEventListener("pointerdown", function (event) {
    pointerHeld = true;
    // On a Mac, a click with Ctrl held is a right click.
    var right = event.button === 2 || (event.button === 0 && event.ctrlKey);
    if (right) {
      settleHighlight(false);
    }
    rightClick = right ? { highlight: highlight } : null;
    window.clearTimeout(highlightSettle);
    menuAwaited = false;
    press = { by: event.pointerType, clicks: 0, opens: event.pointerType !== "touch" && event.button === 0 && !right };
  }, true);
  ["pointerup", "pointercancel"].forEach(function (kind) {
    document.addEventListener(kind, function () {
      pointerHeld = false;
      var range = highlightRange();
      menuAwaited = press.opens && kind === "pointerup" && range !== null && !(highlight && sameRange(highlight.range, range));
      window.clearTimeout(highlightSettle);
      highlightSettle = window.setTimeout(settleHighlight, menuAwaited && press.clicks === 2 ? anotherClick : 0, menuAwaited);
    }, true);
  });

  // With words highlighted, Tab from the text goes into their menu, or once to
  // the button by them, and Escape closes the menu wherever the keyboard is.
  document.addEventListener("keydown", function (event) {
    var at = document.activeElement;
    if (!highlight || menu.contains(at)) {
      return;
    }
    if (event.key === "Escape" && menuHighlight) {
      event.preventDefault();
      event.stopPropagation();
      closeMenu(false);
    } else if (event.key === "Tab" && !event.shiftKey && (at === document.body || formattedView.contains(at)) && (menuHighlight || !highlight.reached)) {
      event.preventDefault();
      highlight.reached = true;
      if (menuHighlight) {
        intoMenu();
      } else {
        highlight.button.focus({ preventScroll: true });
      }
    }
  }, true);

  // A right click on highlighted words opens their menu, and one anywhere else
  // on a passage opens that passage's at the pointer. The browser's own menu
  // is kept on a link, outside any passage, with Shift held, and for a long
  // press on a touch screen, which is how words are highlighted there. The
  // highlight is the one before the press, because a right click may highlight
  // the word under it by itself.
  formattedView.addEventListener("contextmenu", function (event) {
    var pressed = rightClick;
    rightClick = null;
    if (event.shiftKey || event.pointerType === "touch" || event.target.closest("a, .passage-editor, .highlight-actions")) {
      return;
    }
    if (!pressed) {
      settleHighlight(false);
    }
    var words = pressed ? pressed.highlight : highlight;
    if (words && linesOf(words).some(function (line) {
      // The space between two lines belongs to them.
      return event.clientX >= line.left && event.clientX <= line.right && event.clientY >= line.top - 6 && event.clientY <= line.bottom + 6;
    })) {
      event.preventDefault();
      if (words !== highlight) {
        window.getSelection().removeAllRanges();
        window.getSelection().addRange(words.range);
        settleHighlight(false);
      }
      if (highlight) {
        openMenu(highlight.passage, highlight.button, highlight);
      }
      return;
    }
    var passage = passageOf(event.target.closest(".passage"));
    if (!passage) {
      return;
    }
    event.preventDefault();
    window.getSelection().removeAllRanges();
    dropHighlight();
    select(passage);
    follow();
    openMenu(passage, passage.element, null, { x: event.clientX, y: event.clientY });
  });

  // stored and keep are this browser's own record for this document: the
  // passage last read, and the drafts of edits not yet submitted.
  function stored(name) {
    return readRecord("yoyo-document-" + name + ":" + id);
  }

  function keep(name, value) {
    writeRecord("yoyo-document-" + name + ":" + id, value);
  }

  var returned = document.getElementById("document-returned");

  // returnToLastRead brings the reader back to the place they last read here,
  // and says so with a way back to the top. It selects nothing.
  function returnToLastRead() {
    var last = passageAt(stored("last-read"));
    if (!last || formattedView.hidden) {
      return;
    }
    lastAt = last;
    text("document-returned-words", "You were last reading " + last.name + ", so the page has returned you there.");
    returned.hidden = false;
    last.element.scrollIntoView({ block: "center" });
  }

  document.getElementById("document-top").addEventListener("click", function () {
    returned.hidden = true;
    window.scrollTo(0, 0);
  });

  // The place last read follows the reader down the page as well: once
  // scrolling stops, the passage selected or returned to while it is still in the
  // window, and otherwise the first passage that is.
  function inWindow(element) {
    var box = element.getBoundingClientRect();
    return box.bottom > 0 && box.top < window.innerHeight;
  }

  var scrolled = 0;
  window.addEventListener("scroll", function () {
    window.clearTimeout(scrolled);
    scrolled = window.setTimeout(function () {
      if (lastAt && inWindow(lastAt.element)) {
        keep("last-read", lastAt.address);
        return;
      }
      for (var i = 0; i < passages.length; i += 1) {
        if (!passages[i].element.hidden && passages[i].element.getBoundingClientRect().bottom > 80) {
          keep("last-read", passages[i].address);
          return;
        }
      }
    }, 400);
  }, { passive: true });

  // copyLink puts a link to the selected passage on the clipboard where the
  // browser allows, and shows it either way: by its identity where it has
  // one, which it keeps through rewording, and by its address otherwise.
  function copyLink() {
    var passage = selected;
    var named = passage.id || passage.address;
    var link = window.location.origin + window.location.pathname + window.location.search + "#" + encodeURI(named);
    window.history.replaceState(null, "", "#" + encodeURI(named));
    var caveat = passage.id ? "" : " It names the passage by its heading and its place under it, so it may point elsewhere once the text is reworded.";
    var done = function (copied) {
      passageNote.textContent = (copied ? "A link to " + passage.name + " is copied: " : "Copy this link to " + passage.name + ": ") + link + "." + caveat;
    };
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(link).then(function () { done(true); }, function () { done(false); });
    } else {
      done(false);
    }
  }

  // ---- the panels beside the text ------------------------------------------

  var side = document.getElementById("side");
  var sideSwitch = document.getElementById("side-switch");
  var threadBox = document.getElementById("thread-box");
  // panelKind is the area the sidebar holds, shown or hidden, or "" where
  // nothing has been opened in it, and panelFor the passage it is about.
  var panelKind = "";
  var panelFor = null;
  var editing = null;

  var panelHeadings = {
    thread: "Ask the Lead Product Manager about this passage",
    graph: "What this passage connects to",
    changes: "Changes since you last looked",
    conflicts: "Conflicts, and passages not checked",
    waiting: "What waits on you",
    impact: "What an edit to this passage would affect",
    outcome: "What became of the edits to this passage",
    delivery: "The delivery of this passage",
    verification: "How this passage is checked",
    nothing: "The conversation beside a passage"
  };
  var panelDrawers = {
    // The list is drawn anew each time the thread is opened, so the message
    // box is brought into view (drawThread).
    thread: function () { threadDrawn = ""; drawThread(); },
    graph: function () { openGraph(); },
    changes: function () { drawChanges(); },
    conflicts: function () { drawConflicts(); },
    waiting: function () { drawWaiting(); readWaiting(waitingToken, true); },
    impact: function () { drawImpact(); },
    outcome: function () { drawOutcomes(); },
    delivery: function () { drawDelivery(); },
    verification: function () { drawVerification(); },
    nothing: function () {}
  };

  // wholeDocument is the lists that are about the document and no one passage.
  var wholeDocument = { changes: true, conflicts: true, waiting: true };

  // The sidebar's width is one choice for every document's page. It is hidden
  // each time a page opens, because no passage is selected then, unless it was
  // left showing a list of the whole document (beside).
  var sideBar = sidebar({
    box: "side", button: "side-switch", handle: "side-width", named: "the conversation",
    state: "data-panel", says: ["open", "closed"], choice: "yoyo-document-conversation:" + id,
    kept: "yoyo-document-conversation-width", column: "--side-width", least: 17, usual: 20, most: 36, widens: -1
  });
  sideBar.show(false);

  // Its button hides it and brings back what it held, and keeps the keyboard.
  // On a narrow window the sidebar stands in place of the text, so hiding it
  // brings the passage it was about back into view.
  sideBar.press = function () {
    if (side.hidden) {
      bringBack();
      return;
    }
    if (backToChanges()) {
      return;
    }
    sideBar.show(false, true);
    if (window.innerWidth < 900 && panelFor) {
      panelFor.element.scrollIntoView({ block: "center" });
    }
  };

  // heldPanel is what the sidebar's button brings back: the area it was hidden
  // with, where that is about the passage selected now. Where another has been
  // selected since it is that passage's thread, or the same list of the whole
  // document. With no passage selected it is a line saying how to open a thread.
  function heldPanel() {
    if (panelKind !== "" && panelKind !== "nothing" && panelFor === selected) {
      return { kind: panelKind, passage: panelFor, open: true };
    }
    if (wholeDocument[panelKind]) {
      return { kind: panelKind, passage: selected };
    }
    return { kind: selected ? "thread" : "nothing", passage: selected };
  }

  // bringBack shows the sidebar with what its button brings back (heldPanel),
  // with anything written in it still there.
  function bringBack() {
    fromChange = null;
    var held = heldPanel();
    if (!held.open) {
      openPanel(held.kind, null, { passage: held.passage });
      return;
    }
    sideBar.show(true, true);
    tellOfAnswers();
    if (panelKind === "thread") {
      threadDrawn = "";
      drawThread();
    } else if (panelKind === "waiting") {
      readWaiting(waitingToken, true);
    } else if (panelKind === "changes" || panelKind === "conflicts" || panelKind === "outcome" || panelKind === "delivery") {
      panelDrawers[panelKind]();
    }
    if (window.innerWidth < 900) {
      panelIntoView();
    }
  }

  // While the sidebar is hidden, its button says that an answer is on its way
  // for as long as one is. An answer whose thread is not shown is said in words on
  // the button, to a screen reader, and on its passage's marker, until that thread
  // is shown. What has been seen is kept in this browser for each document
  // (answers-seen), so an answer not yet seen is still said after a reload, and
  // one that came while the page was closed is said too. The record is upTo, the
  // latest reply there was when the document was first opened here, and under
  // threads the latest reply seen in each passage's own thread since, by identity
  // or address.
  var news = document.getElementById("side-news");
  var answersSeen = "";

  function readAnswersSeen() {
    try {
      var seen = JSON.parse(stored("answers-seen") || answersSeen);
      return seen && typeof seen.upTo === "number" && seen.threads ? seen : null;
    } catch (error) {
      return null;
    }
  }

  function keepAnswersSeen(seen) {
    var words = JSON.stringify(seen);
    if (words !== answersSeen || words !== stored("answers-seen")) {
      answersSeen = words;
      keep("answers-seen", words);
    }
  }

  // takeAnsweredUpTo counts every answer there already is as seen, on a document
  // with nothing kept. A reading that read none of her conversation says nothing
  // of what there is, so it counts none.
  function takeAnsweredUpTo(reading) {
    var threads = reading.threads || [];
    if (!readAnswersSeen() && ((reading.threads_unread || []).length === 0 || threads.length > 0)) {
      keepAnswersSeen({ upTo: threads.reduce(function (latest, thread) { return Math.max(latest, repliedAt(thread)); }, 0), threads: {} });
    }
  }

  // seeAnswers records the latest reply in a thread that has just been drawn in
  // the sidebar as seen.
  function seeAnswers(passage, messages) {
    var seen = readAnswersSeen();
    var latest = messages.reduce(function (last, message) {
      return message.from === "you" ? last : Math.max(last, Date.parse(message.at) || 0);
    }, 0);
    var key = passage.id || passage.address;
    if (seen && !side.hidden && latest > Math.max(seen.upTo, seen.threads[key] || 0)) {
      seen.threads[key] = latest;
      keepAnswersSeen(seen);
    }
    tellOfAnswers();
  }

  // tellOfAnswers says on the button, and on each passage's marker, which answers
  // have not been seen, and on the button of a hidden sidebar that one is on its
  // way. The thread shown now is never said to hold one.
  function tellOfAnswers() {
    var seen = readAnswersSeen();
    var held = side.hidden ? heldPanel() : { kind: panelKind, passage: panelFor };
    var open = !side.hidden && panelKind === "thread" ? panelFor : null;
    var coming = side.hidden ? passages.filter(function (passage) { return passage.answering; }) : [];
    var unseen = passages.filter(function (passage) {
      return seen && passage !== open &&
        passage.repliedAt > Math.max(seen.upTo, seen.threads[passage.id] || 0, seen.threads[passage.address] || 0);
    });
    passages.forEach(function (passage) {
      passage.unseen = unseen.indexOf(passage) >= 0;
      drawMarker(passage);
    });
    drawThreaded();
    var words = "";
    var heard = "";
    if (unseen.length > 0) {
      var here = held.kind === "thread" && unseen.indexOf(held.passage) !== -1;
      var elsewhere = unseen.some(function (passage) { return passage !== held.passage; });
      words = here ? (elsewhere ? "New answer, and one about another passage" : "New answer")
        : held.passage && elsewhere ? "New answer about another passage" : "New answer about a passage";
      heard = "The Lead Product Manager has answered about " + namesOf(unseen) + ".";
    }
    if (coming.length > 0) {
      words += (words ? ". " : "") + "Answer on its way";
      heard += (heard ? " " : "") + "An answer is on its way about " + namesOf(coming) + ".";
    }
    sayNews(words, heard);
  }
  sideBar.hid = tellOfAnswers;

  function namesOf(some) {
    return some.map(function (passage) { return passage.name; }).join("; and about ");
  }

  // sayNews leaves words already there alone, so a screen reader hears them once.
  function sayNews(words, heard) {
    if (news.textContent !== words) {
      news.textContent = words;
      news.hidden = words === "";
    }
    if (document.getElementById("side-heard").textContent !== heard) {
      text("side-heard", heard);
    }
  }

  // opener is the button that opened Changes or Conflicts, which gets the
  // focus back where no passage was selected when it opened.
  var opener = null;

  // The message box belongs to one passage at a time, threadFor. Words not sent
  // are kept in this browser under their own passage as they are written, with
  // the highlighted words they are about, so they are never sent about another
  // and are back in the box whenever that passage's thread is opened, also after
  // a reload. They go once they are sent or the reader clears them. replacing is
  // the identity of the failed message whose words were put back in the box
  // (putBack), which what is sent from it then replaces.
  var threadFor = null;
  var replacing = "";

  // Each message kept is its passage's identity, address and text, the words, the
  // highlight and what they replace; and sent, where it was sent and what came of
  // it is not known: the words as they were sent, when, and the messages the
  // thread held before, by which one that arrived is told (settle). said is why the
  // last sending of it was refused, for when its thread is next shown. unstored is
  // all of them where the browser refuses to store them.
  var unstored = "";

  function messagesKept() {
    try {
      var all = JSON.parse(unstored || stored("messages") || "[]");
      return Array.isArray(all) ? all : [];
    } catch (error) {
      return [];
    }
  }

  // passageKeptFor is the passage a kept message is about in the text shown: by
  // identity where both have one, and otherwise the passage that reads the same,
  // the one at its place first. Where neither is there it is null, since another
  // passage may stand at its place, and keptDrafts says the words are kept.
  function passageKeptFor(message) {
    var same = passages.filter(function (passage) {
      return message.id && passage.id ? passage.id === message.id : passage.text === message.text;
    });
    return same.filter(function (passage) { return passage.address === message.address; })[0] || (same.length === 1 ? same[0] : null);
  }

  function messageFor(passage) {
    return messagesKept().filter(function (message) { return passageKeptFor(message) === passage; })[0] || null;
  }

  // keepMessage keeps what is changed of a passage's message, or, once no words
  // are left in it, forgets it, and has the passage's marker say which.
  function keepMessage(passage, changed) {
    var before = messageFor(passage) || {};
    var message = { id: passage.id, address: passage.address, text: passage.text, words: before.words || "",
      highlight: before.highlight || "", replaces: before.replaces || "", sent: before.sent, said: before.said };
    Object.keys(changed).forEach(function (name) { message[name] = changed[name]; });
    var left = message.words.trim() !== "";
    keepMessages(messagesKept().filter(function (each) { return passageKeptFor(each) !== passage; }).concat(left ? [message] : []));
    sayUnsent(passage, left ? message : null);
    drawMarker(passage);
    drawThreaded();
  }

  function keepMessages(all) {
    var words = JSON.stringify(all);
    keep("messages", words);
    unstored = stored("messages") === words ? "" : words;
  }

  // keepBox keeps what is in the message box, for the passage it belongs to.
  function keepBox(changed) {
    keepMessage(threadFor, Object.assign({ words: threadBox.value, highlight: highlightAsked, replaces: replacing }, changed || {}));
  }

  function sayUnsent(passage, message) {
    passage.unsent = !message || isSending(passage) ? "" : message.sent ? pageWords.said("step", "not-known-if-sent") : "Words not sent";
  }

  // takeKeptMessages marks the passages of a text just drawn that this browser
  // keeps words for.
  function takeKeptMessages() {
    passages.forEach(function (passage) { sayUnsent(passage, messageFor(passage)); });
  }

  // settleNotKnown reads the thread of each passage with a message or an edit not
  // known to be sent, which shows it if it arrived (settle, settleEdit).
  function settleNotKnown() {
    var edited = editsKept().filter(function (draft) { return draft.sent; }).map(passageOfDraft);
    passages.forEach(function (passage) {
      var kept = passage.unsent && messageFor(passage);
      var unknown = kept && kept.sent || edited.indexOf(passage) >= 0 && !isSubmitting(passage);
      if (unknown && !(panelKind === "thread" && panelFor === passage)) {
        readMarks(passage);
      }
    });
  }

  // sameWords reports whether a message in a thread is the words sent: the same,
  // or the same around what was taken out of it as a secret.
  function sameWords(said, sent) {
    var from = 0;
    var parts = said.split("[REDACTED]");
    return parts.length === 1 ? said === sent : parts.every(function (part) {
      var at = sent.indexOf(part, from);
      from = at + part.length;
      return at >= 0;
    });
  }

  function messageKey(message) {
    return message.id || message.at;
  }

  // settle looks in a thread just read for the message whose sending was not
  // known: one of his that the thread did not hold before it was sent, in the same
  // words. Where the thread had not been read by then, it is one accepted since.
  // Once found, its words and the line about it go.
  function settle(passage, messages) {
    var kept = messageFor(passage);
    if (!kept || !kept.sent || isSending(passage)) {
      return;
    }
    var sent = kept.sent;
    var arrived = messages.some(function (message) {
      return message.from === "you" && message.kind === "question" && !message.to &&
        (sent.before ? sent.before.indexOf(messageKey(message)) < 0 : Date.parse(message.accepted_at || message.at) >= sent.at) &&
        sameWords(message.text, sent.words) && sameWords(message.highlight || "", sent.highlight);
    });
    if (arrived) {
      messageSent(passage, sent);
      if (threadFor === passage) {
        text("thread-kept", "");
      }
    }
  }

  // messageSent forgets words that have been sent. What he has written since, in
  // the box or kept, stays, and is a message of its own.
  function messageSent(passage, sent) {
    if (threadFor === passage) {
      if (threadBox.value.trim() === sent.words) {
        threadBox.value = "";
      }
      if (highlightAsked === sent.highlight) {
        highlightAsked = "";
      }
      replacing = "";
      keepBox({ sent: undefined, said: undefined });
      drawReceives();
      return;
    }
    var kept = messageFor(passage);
    if (kept) {
      keepMessage(passage, kept.words.trim() === sent.words ? { words: "" } : { sent: undefined, said: undefined, replaces: "" });
    }
  }

  // emptyBox takes the message box from its passage, whose words are kept.
  function emptyBox() {
    threadFor = null;
    threadBox.value = "";
    replacing = "";
    highlightAsked = "";
  }

  // openPanel shows one area beside the text on a wide window, and in place
  // of the text on a narrow one. The thread and the graph are opened from the
  // selected passage; Changes and Conflicts from the buttons above the text,
  // with the selected passage, where there is one, quoted at the top of the
  // panel and given the focus back on closing.
  // back is set where bringBack opens it, with the passage it is about, and
  // back.drawn where the area still holds what it is to show.
  function openPanel(kind, from, back) {
    closeMenu(false);
    fromChange = null;
    emptyBox();
    panelKind = kind;
    panelFor = back ? back.passage : selected;
    keep("beside", wholeDocument[kind] ? kind : "");
    var kept = kind === "thread" && panelFor ? messageFor(panelFor) : null;
    if (kind === "thread" && panelFor) {
      threadFor = panelFor;
      threadBox.value = kept ? kept.words : "";
      replacing = kept ? kept.replaces : "";
      highlightAsked = pendingHighlight || (kept ? kept.highlight : "");
      if (kept) {
        keepBox();
      }
    }
    pendingHighlight = "";
    opener = from || null;
    // The area is named first, because the graph's column is wider than the
    // others' until a width is chosen (dashboard.css), and showing the sidebar
    // tells a screen reader its width.
    reader.setAttribute("data-area", kind);
    sideBar.show(true, true);
    tellOfAnswers();
    Object.keys(panelHeadings).forEach(function (area) {
      document.getElementById(area).hidden = area !== kind;
    });
    text("side-heading", panelHeadings[kind]);
    text("side-passage", panelFor ? "The passage " + (panelFor.under ? "under “" + panelFor.under + "”" : "before the first heading") + ". Press its words to see it in the text." : "");
    text("side-quote-show", panelFor ? panelFor.text : "");
    document.getElementById("side-passage").hidden = !panelFor;
    document.getElementById("side-quote").hidden = !panelFor;
    Object.keys(panelHeadings).forEach(function (area) {
      var note = document.getElementById(area + "-kept");
      if (note) {
        note.textContent = "";
      }
    });
    if (kept && (kept.said || kept.sent) && !isSending(panelFor)) {
      text("thread-kept", kept.said || notKnownIfSent("This thread"));
    }
    // The panel opens at its top, with the quoted passage in view, however
    // far it was scrolled when it last closed.
    side.scrollTop = 0;
    if (!back || !back.drawn) {
      panelDrawers[kind]();
    }
    if (back && back.quiet) {
      return;
    }
    if (!panelFor) {
      panelIntoView();
      sideSwitch.focus({ preventScroll: true });
      return;
    }
    if (window.innerWidth < 900) {
      panelIntoView();
    } else {
      panelFor.element.scrollIntoView({ block: "nearest" });
    }
    if (kind === "thread" && !back) {
      threadBox.focus({ preventScroll: true });
    } else {
      sideSwitch.focus({ preventScroll: true });
    }
  }

  // panelIntoView brings the top of the open panel, with its heading and
  // button, to the top of the window.
  function panelIntoView() {
    side.parentNode.scrollIntoView({ block: "start" });
  }

  // fromChange is the button in the Changes list that opened the delivery panel
  // now shown, and null where it was opened from anywhere else.
  var fromChange = null;

  // deliveryFrom opens the delivery of a passage from its entry in Changes. The
  // sidebar's button then says that it goes back there.
  function deliveryFrom(button, passage) {
    select(passage, true);
    openPanel("delivery");
    fromChange = button;
    sideSwitch.title = "Close this and go back to Changes";
    sideSwitch.setAttribute("aria-label", sideSwitch.title);
  }

  // backToChanges closes a delivery opened from an entry in Changes, which shows
  // that list again as it was left, with the keyboard on the entry.
  function backToChanges() {
    if (panelKind !== "delivery" || !fromChange || !fromChange.isConnected) {
      return false;
    }
    var entry = fromChange;
    openPanel("changes", null, { passage: panelFor, quiet: true, drawn: true });
    entry.scrollIntoView({ block: "center" });
    entry.focus({ preventScroll: true });
    return true;
  }

  // closePanel hides the sidebar, with the passage it is about in view and
  // focused, or the button that opened it where there was none. What it held
  // stays in it, and its thread is still read, so an answer is heard of.
  function closePanel() {
    if (side.hidden || backToChanges()) {
      return;
    }
    sideBar.show(false, true);
    if (panelFor) {
      toPassage(panelFor);
      return;
    }
    (opener || sideSwitch).scrollIntoView({ block: "center" });
    (opener || sideSwitch).focus({ preventScroll: true });
  }

  // toPassage brings a passage into view and puts the keyboard on it, or on the
  // editor that stands in its place.
  function toPassage(passage) {
    var to = editing && editing.passage === passage ? editing.box : passage.element;
    to.scrollIntoView({ block: "center" });
    to.focus({ preventScroll: true });
  }

  // Pressing the quoted passage shows it in the text. On a narrow window the
  // sidebar stands in place of the text, so it is hidden first.
  document.getElementById("side-quote-show").addEventListener("click", function () {
    if (formattedView.hidden) {
      setView("formatted", true);
    }
    if (window.innerWidth < 900) {
      sideBar.show(false, true);
    }
    toPassage(panelFor);
  });

  // ---- Changes and Conflicts, from the documents' records -------------------

  var openChanges = document.getElementById("open-changes");
  var openConflicts = document.getElementById("open-conflicts");
  openChanges.addEventListener("click", function () { openPanel("changes", openChanges); });
  openConflicts.addEventListener("click", function () { openPanel("conflicts", openConflicts); });

  // openPassage closes the panel and opens an entry's passage where it stands
  // in the text: selected, in view, and focused. at is its identity or its
  // address, list the view it was opened from, and ofNewer is set where the
  // entry is about a newer text than the one shown, which is then shown first.
  function openPassage(at, list, ofNewer) {
    if (ofNewer) {
      takeNewText();
    }
    var passage = passageAt(at);
    if (!passage) {
      passageNote.textContent = "The passage could not be opened from the " + list + " list, because " +
        (formatted ? "the text shown no longer has it." : "the formatted view is not available.");
      sideBar.show(false, true);
      passageNote.setAttribute("tabindex", "-1");
      passageNote.focus();
      return;
    }
    sideBar.show(false, true);
    if (formattedView.hidden) {
      setView("formatted", true);
    }
    select(passage, true);
    passageNote.textContent = "Opened " + passage.name + " from the " + list + " list.";
    passage.element.scrollIntoView({ block: "center" });
    passage.element.focus({ preventScroll: true });
  }

  // opening is the button, under an entry, that opens its passage.
  function opening(at, list, ofNewer) {
    var passage = ofNewer ? null : passageAt(at);
    var button = actionButton(ofNewer ? "Show the new text and open the passage" :
      "Open the passage" + (passage ? ": " + passage.name : ""), function () { openPassage(at, list, ofNewer); });
    button.className = "view-open";
    return button;
  }

  function paragraph(className, words) {
    var p = document.createElement("p");
    p.className = className;
    p.textContent = words;
    return p;
  }

  function listOf(title, lines, prefix) {
    var box = document.createDocumentFragment();
    var heading = document.createElement("h5");
    heading.className = "view-subheading";
    heading.textContent = title;
    box.appendChild(heading);
    var list = document.createElement("ul");
    lines.forEach(function (line) {
      var item = document.createElement("li");
      item.textContent = (prefix || "") + line;
      list.appendChild(item);
    });
    box.appendChild(list);
    return box;
  }

  // changes is the latest reading of what changed in this document, and
  // changesOfNewer whether it was read at a newer text than the one shown.
  // changesWhole is which of the two lists were asked for whole.
  var changes = null;
  var changesOfNewer = false;
  var changesWhole = {};
  var changesReads = 0;
  // became is the reading of what became of the edits in those changes, or why
  // there is none, and becameBoxes what draws each line that waits for it.
  var became = null;
  var becameBoxes = [];
  // changeRows is how many changed passages a list shows before "Show all".
  var changeRows = 10;

  // lastLooked is what this browser keeps of when the owner last marked this
  // document's changes as seen: the time, and the latest change there was
  // then with the time it landed. It is null where nothing is kept.
  function lastLooked() {
    try {
      var looked = JSON.parse(stored("changes-looked"));
      return looked && looked.at && looked.commit ? looked : null;
    } catch (error) {
      return null;
    }
  }

  // drawChanges reads what changed in this document and lists it. The reading
  // may be of a newer commit than the text shown, so the document is read
  // again first where it is, and an entry about a text that has since changed
  // offers the new text with its passage.
  function drawChanges() {
    changesReads += 1;
    var asked = changesReads;
    changes = null;
    changesWhole = {};
    showChanges("loading", "Reading this document's history on the main branch.");
    listOpenEdits();
    readBecame(asked);
    fetch(root + "api/document-changes?document=" + encodeURIComponent(id), {
      headers: { Accept: "application/json", Authorization: "Bearer " + waitingToken },
      cache: "no-store"
    }).then(function (response) {
      if (response.status === 401) {
        tokenRefused(waitingToken);
      }
      return response.json().then(function (body) {
        if (!response.ok) {
          throw new Error((body && body.error) || (response.status + " " + response.statusText));
        }
        return body;
      });
    }).then(function (body) {
      return (body.commit === shown.commit ? Promise.resolve() : readLater(waitingToken)).then(function () {
        if (asked === changesReads) {
          changes = body;
          changesOfNewer = !!newer;
          listChanges();
          listOpenEdits();
        }
      });
    }).catch(function (error) {
      if (asked === changesReads) {
        showChanges("error", "What changed could not be read: " + error.message + ". Opening this list again asks again.");
      }
    });
  }

  // showChanges empties the view and says the state it is in. The line
  // saying it can be reached by Tab (document.html), and is never replaced, so
  // a reader who tabs into the view before it holds any button stays inside
  // the panel, where Escape closes it.
  function showChanges(state, says) {
    document.getElementById("changes").setAttribute("data-state", state);
    text("changes-since", says);
    text("changes-kept", "");
    clear(document.getElementById("changes-new"));
    clear(document.getElementById("changes-earlier"));
    document.getElementById("changes-seen").hidden = true;
    document.getElementById("changes-earlier-box").hidden = true;
  }

  // listChanges lists the changes that landed since the owner last looked,
  // newest first, and the earlier ones folded under them. The change that was
  // the latest when he looked divides them; where the reading no longer
  // reaches it, the time it landed does.
  function listChanges() {
    var looked = lastLooked();
    var landings = changes.landings;
    var count = landings.length;
    if (looked) {
      count = 0;
      while (count < landings.length && landings[count].commit !== looked.commit &&
          Date.parse(landings[count].at) >= Date.parse(looked.landed)) {
        count += 1;
      }
    }
    var fresh = landings.slice(0, count);
    var earlier = landings.slice(count);
    showChanges("ready", (landings.length === 0 ? "No change to this document's text is recorded in the history read." :
      looked ? "You last looked at " + pageWords.moment(looked.at) + ", as this browser keeps it: " +
        (fresh.length === 0 ? "nothing has changed since then." : plural(fresh.length, "change") + " landed since then.") :
        "This browser keeps no time you last looked at this document, so every change read is listed: " + landings.length + ".") +
      (changes.earlier ? " Only the document's latest 20 landed changes are read, and it has older ones." : "") +
      (changesOfNewer ? " The text has changed since this page read it, so these are about the new text." : ""));
    drawLandings("changes-new", fresh, looked ? "New since you last looked: " : "Landed: ");
    drawLandings("changes-earlier", earlier, "Seen before: ");
    document.getElementById("changes-seen").hidden = fresh.length === 0;
    document.getElementById("changes-earlier-box").hidden = earlier.length === 0;
    text("changes-earlier-summary", "Earlier changes, already seen: " + earlier.length);
  }

  // listOpenEdits lists, above the changes, each edit to this document with no
  // outcome yet, with the role that moves it next and how long it has been
  // open. They come from the document's own reading, not from its history, so
  // they are listed while that is read and where it cannot be.
  function listOpenEdits() {
    var edits = (changesOfNewer && newer ? newer.reading : shown).open_edits || [];
    var box = document.getElementById("changes-open");
    clear(box);
    if (edits.length === 0) {
      return;
    }
    var heading = document.createElement("h4");
    heading.textContent = "Edits with no outcome yet: " + edits.length;
    box.appendChild(heading);
    var list = document.createElement("ol");
    list.className = "view-entries";
    edits.slice(0, changesWhole["changes-open"] ? edits.length : changeRows).forEach(function (edit) {
      var item = document.createElement("li");
      item.className = "view-entry";
      item.appendChild(paragraph("view-title", "The edit revision " + edit.revision + " made"));
      item.appendChild(paragraph("view-line", "Who moves it next: the " + edit.moves + ". It has been " + openFor(edit) + "."));
      item.appendChild(opening(edit.passage, "Changes", changesOfNewer));
      list.appendChild(item);
    });
    box.appendChild(list);
    if (!changesWhole["changes-open"] && edits.length > changeRows) {
      box.appendChild(actionButton("Show all " + edits.length + " open edits", function () {
        changesWhole["changes-open"] = true;
        listOpenEdits();
        box.focus({ preventScroll: true });
      }));
    }
  }

  // drawLandings draws one of the two lists: each landed change with who wrote
  // it and why, and under it each passage it changed. Past changeRows changed
  // passages, a button shows the rest.
  function drawLandings(boxID, landings, label) {
    var box = document.getElementById(boxID);
    clear(box);
    function rowsOf(landing) { return Math.max(1, landing.passages.length); }
    var total = landings.reduce(function (sum, landing) { return sum + rowsOf(landing); }, 0);
    var room = changesWhole[boxID] ? total : changeRows;
    var list = document.createElement("ol");
    list.className = "view-entries";
    landings.forEach(function (landing) {
      if (room <= 0) {
        return;
      }
      var item = document.createElement("li");
      item.className = "view-entry";
      item.appendChild(paragraph("view-when", label + pageWords.moment(landing.at)));
      item.appendChild(paragraph("view-title", "Revision " + landing.revision + (landing.by ? ", written by the " + landing.by : "")));
      item.appendChild(paragraph("view-line", landing.why ? "Why, as it was recorded: " + landing.why :
        "The document's header does not say who made this change or why."));
      if (landing.problem) {
        item.appendChild(paragraph("view-line", "Which passages it changed is not known: " + landing.problem + "."));
      } else if (landing.first) {
        item.appendChild(paragraph("view-line", "The document first appears here in the history read, so all of it was new."));
      } else if (landing.passages.length === 0) {
        item.appendChild(paragraph("view-line", "No passage's words changed: a heading, a table, a code block or where a link leads did."));
      }
      landing.passages.slice(0, room).forEach(function (change, at) {
        var entry = changedPassage(change);
        entry.appendChild(becameOf(change, landing.commit, at));
        item.appendChild(entry);
      });
      room -= rowsOf(landing);
      list.appendChild(item);
    });
    box.appendChild(list);
    if (!changesWhole[boxID] && total > changeRows) {
      box.appendChild(actionButton("Show all " + total + " changed passages", function () {
        changesWhole[boxID] = true;
        drawLandings(boxID, landings, label);
        box.focus({ preventScroll: true });
      }));
    }
  }

  // changedPassage is one passage a landed change reworded, added or removed,
  // with its words, and the button that opens it where it stands now.
  function changedPassage(change) {
    var box = document.createElement("div");
    box.className = "view-change";
    var says = { reworded: "A passage was reworded", added: "A passage was added", removed: "A passage was removed" };
    box.appendChild(paragraph("view-line view-what", says[change.what] + (change.heading ? ", under “" + change.heading + "”" : "") + "."));
    if (change.before) {
      box.appendChild(paragraph("view-line", (change.what === "removed" ? "It read: " : "Before: ") + change.before));
    }
    if (change.after) {
      box.appendChild(paragraph("view-line", (change.what === "added" ? "It reads: " : "After: ") + change.after));
    }
    if (change.passage) {
      box.appendChild(opening(change.passage, "Changes", changesOfNewer));
    } else {
      box.appendChild(paragraph("view-line", (change.what === "removed" ? "It" : "It was removed later, and") + " is no longer in the document, so there is no passage to open."));
    }
    return box;
  }

  // readBecame reads what became of every edit in the list, in one request beside
  // the list's own, so the list shows whether or not this is read.
  function readBecame(asked) {
    became = null;
    becameBoxes = [];
    function take(reading) {
      if (asked === changesReads) {
        became = reading;
        becameBoxes.forEach(function (draw) { draw(); });
        becameBoxes = [];
      }
    }
    readOf("/change-outcomes").then(take, function (error) { take({ problem: error.message }); });
  }

  // becameOf is what became of one edit in the list: the at-th passage of the
  // change that landed as commit.
  function becameOf(change, commit, at) {
    var box = document.createElement("div");
    box.className = "view-became";
    function draw() {
      clear(box);
      drawBecame(box, change, ((became.landings || {})[commit] || [])[at]);
    }
    if (became) {
      draw();
    } else {
      box.appendChild(paragraph("view-line", "Reading what became of this edit."));
      becameBoxes.push(draw);
    }
    return box;
  }

  // drawBecame says what became of one edit in the outcome panel's words, and,
  // where the outcome names a work item, the item, its state, whether a change
  // for it has landed, and the way to the passage's delivery. What could not be
  // read is named. The rest of an outcome is in the outcome panel, but a passage
  // no longer in the document has no panel, so there it is said here.
  function drawBecame(box, change, entry) {
    if (!entry || entry.unread) {
      box.appendChild(paragraph("view-line", "What became of this edit is not known. " + (became.problem ? "The outcomes could not be read: " + became.problem :
        entry ? "This could not be read: " + entry.unread : "The document changed while this list was being read") + ". Opening this list again asks again."));
      return;
    }
    if (!entry.agreed) {
      box.appendChild(paragraph("view-line", "This is not an agreed passage, so no outcome is kept for it."));
      return;
    }
    var edit = entry.edit;
    var says = outcomeSays(edit);
    var line = lineWithState("Outcome: ", says[0], says[2]);
    box.appendChild(line);
    if (edit.outcome === "open") {
      line.appendChild(document.createTextNode(". " + says[1] + "the " + edit.moves + "."));
    } else if (edit.outcome === "replaced") {
      line.appendChild(document.createTextNode(". " + says[1] + replacedBy(edit.names || "") + "."));
    } else if (!change.passage && !entry.item && edit.names) {
      box.appendChild(paragraph("view-line", (says[1] || "Evidence, as it was recorded: ") + edit.names));
    }
    if (entry.item) {
      drawBecameWork(box, change, entry.item);
    }
  }

  function drawBecameWork(box, change, item) {
    box.appendChild(itemCard(item.id, item.title));
    box.appendChild(became.items_unread ? paragraph("view-line", "Its title and state are not known, because this could not be read: " + became.items_unread + ".") : stateLine(item));
    var landing = (item.landed || [])[0];
    var older = became.merges_not_read || 0;
    box.appendChild(paragraph("view-line", landing ? "A change for it landed " + (landing.at ? pageWords.moment(landing.at) : "at a time that was not recorded") + "." :
      became.landings_unread ? "Whether a change for it has landed is not known, because this could not be read: " + became.landings_unread + "." :
        older ? "No landed change for it was found. " + plural(older, "older merge commit") + (older === 1 ? " was" : " were") + " not read." :
          "No change for it has landed."));
    if (!change.passage) {
      return;
    }
    // An address read at a newer text may be another passage in the text shown.
    var passage = changesOfNewer && !identityShape.test(change.passage) ? null : passageAt(change.passage);
    if (!passage) {
      box.appendChild(paragraph("view-line", "The text shown does not hold this passage, so its delivery cannot be opened from here."));
      return;
    }
    var button = actionButton("Its delivery: " + passage.name, function () { deliveryFrom(button, passage); });
    button.className = "view-open";
    box.appendChild(button);
  }

  // Marking the changes as seen is kept in this browser only. The focus stays
  // in the panel, on the line saying so, as the button goes.
  document.getElementById("changes-seen").addEventListener("click", function () {
    keep("changes-looked", JSON.stringify({ at: new Date().toISOString(), commit: changes.landings[0].commit, landed: changes.landings[0].at }));
    listChanges();
    text("changes-kept", "Kept in this browser only: nothing was sent.");
    document.getElementById("changes-since").focus({ preventScroll: true });
    side.scrollTop = 0;
  });

  // seeChecked is the button that selects a passage of this document, named by
  // its identity, and opens its verification panel.
  function seeChecked(at) {
    var passage = passageAt(at);
    if (!passage) {
      return paragraph("view-line", "Choose the passage in the formatted view, and “How it is checked” from its menu, to see it.");
    }
    var button = actionButton("See how it is checked: " + passage.name, function () {
      select(passage, true);
      openPanel("verification");
    });
    button.className = "view-open";
    return button;
  }

  // standingEntry is one agreed passage the product breaks, or one not checked:
  // its state, its evidence with what each piece came to, what is not known, who
  // moves it next, and the button that opens it. A passage with no identity is
  // opened by its place, so not from a reading of another commit than the text's.
  function standingEntry(entry, what, commit) {
    var item = document.createElement("li");
    item.className = "view-entry";
    item.appendChild(paragraph("view-when", what));
    item.appendChild(paragraph("view-title", (entry.heading ? "Under “" + entry.heading + "”: " : "") + "“" + entry.opens + "”"));
    var state = paragraph("view-line", "This passage: ");
    state.appendChild(checkWord(entry.state));
    item.appendChild(state);
    item.appendChild(paragraph("view-line", entry.says));
    if (entry.evidence.length > 0) {
      var heading = document.createElement("h5");
      heading.className = "view-subheading";
      heading.textContent = "Evidence";
      item.appendChild(heading);
      entry.evidence.forEach(function (each) { item.appendChild(checkedEntry("div", each)); });
    }
    item.appendChild(listOf("Not known yet", entry.unknown));
    item.appendChild(paragraph("view-line", "Who moves it next: " + entry.next));
    if (commit !== shown.commit && !identityShape.test(entry.passage)) {
      item.appendChild(paragraph("view-line", "The document's text has changed since this page read it, and this passage has no identity to find it by, so it cannot be opened from here until the new text is shown."));
      return item;
    }
    if (entry.evidence.length > 0 && passageAt(entry.passage)) {
      item.appendChild(seeChecked(entry.passage));
    }
    item.appendChild(opening(entry.passage, "Conflicts", false));
    return item;
  }

  // drawStandings draws the view's first list, the agreed passages the product
  // breaks, and its last, the ones not checked, folded, and gives each side of a
  // contradiction its state. Each list has a box already in its place, so a late
  // answer reaches nothing once the view is drawn again. sides is the line of each
  // side of a contradiction, by the name the reading gives its state under.
  function drawStandings(brokenBox, uncheckedBox, sides) {
    function place(into, title, boxID) {
      var heading = document.createElement("h4");
      var says = paragraph("view-line", "");
      var box = document.createElement("div");
      says.setAttribute("role", "status");
      box.id = boxID;
      box.tabIndex = -1;
      heading.textContent = title;
      [heading, says, box].forEach(function (part) { into.appendChild(part); });
      return {
        title: title,
        say: function (count, words) {
          heading.textContent = title + ": " + count;
          says.textContent = words;
          says.hidden = words === "";
        },
        list: function (rows, folded) {
          if (rows.length > 0) {
            foldingHeading(heading, boxID, title + ": " + rows.length, tenRows(box, entriesList(), rows, "passages"), folded);
          }
        }
      };
    }
    var broken = place(brokenBox, "Agreed passages the product breaks", "conflicts-broken");
    var unchecked = place(uncheckedBox, "Passages not checked", "conflicts-unchecked");
    broken.say("being read", "Reading what the evidence named for this document's passages came to.");
    unchecked.say("being read", "");
    function eachSide(draw) {
      Object.keys(sides).forEach(function (side) { sides[side].forEach(function (line) { draw(line, side); }); });
    }
    readOf("/standings").then(function (reading) {
      eachSide(function (line, side) {
        var standing = reading.contradicted[side];
        if (standing) {
          line.appendChild(document.createTextNode(" Its state is "));
          line.appendChild(checkWord(standing.state));
          line.appendChild(document.createTextNode(". " + standing.says));
        } else {
          line.appendChild(document.createTextNode(" Its state is not known: this list was read at a newer commit, where the passage or its evidence is no longer there."));
        }
      });
      if (reading.header_unread) {
        broken.say("not known", reading.says);
        unchecked.say("not known", "");
        return;
      }
      broken.say(reading.broken.length, reading.says);
      unchecked.say(reading.not_checked.length, "");
      broken.list(reading.broken.map(function (entry) { return standingEntry(entry, "An agreed passage the product breaks", reading.commit); }), false);
      unchecked.list(reading.not_checked.map(function (entry) { return standingEntry(entry, "An agreed passage not checked", reading.commit); }), true);
    }).catch(function (error) {
      broken.say("could not be read", "What the evidence named for this document's passages came to could not be read: " + error.message + ". Opening this list again asks again.");
      unchecked.say("could not be read", "");
      eachSide(function (line) { line.appendChild(document.createTextNode(" Its state could not be read.")); });
    });
  }

  // drawConflicts lists the agreed passages the product breaks; then the
  // contradictions recorded between this document and another, each with both
  // passages, what is not known and who moves it next; then the open work that
  // needs its role's attention; and last the passages not checked. The line above
  // them can be reached by Tab (document.html), as the one in Changes can, because
  // a document with nothing listed has no button here.
  function drawConflicts() {
    var into = document.getElementById("conflicts-groups");
    clear(into);
    function heading(words) {
      var h = document.createElement("h4");
      h.textContent = words;
      into.appendChild(h);
    }
    var broken = document.createElement("div");
    var unchecked = document.createElement("div");
    var sides = {};
    into.appendChild(broken);
    var conflicts = shown.conflicts || [];
    heading("Documents that disagree: " + conflicts.length);
    if (conflicts.length === 0) {
      into.appendChild(paragraph("view-line", "No check has recorded this document disagreeing with another."));
    }
    var list = document.createElement("ol");
    list.className = "view-entries";
    conflicts.forEach(function (conflict) {
      var item = document.createElement("li");
      item.className = "view-entry";
      item.appendChild(paragraph("view-when", "Conflict: two documents disagree"));
      item.appendChild(paragraph("view-title", "This document and " + conflict.other));
      item.appendChild(paragraph("view-line", "This document says: “" + conflict.here + "”"));
      item.appendChild(paragraph("view-line", conflict.other + " says: “" + conflict.there + "”"));
      item.appendChild(paragraph("view-line", "Why the two were compared: " + conflict.related + "."));
      item.appendChild(listOf("Evidence", ["A check of the documents on " + pageWords.moment(conflict.at) + " read both at commit " +
        String(conflict.commit).slice(0, 12) + " and found that they contradict each other."].concat(conflict.moved ? ["It was then placed on the document marked now, because: " + conflict.moved] : [])));
      item.appendChild(listOf("Not known yet", conflict.unknown || []));
      (conflict.evidence || []).forEach(function (side) {
        var line = paragraph("view-line", side.says);
        var named = side.passage || side.address;
        item.appendChild(line);
        sides[named] = (sides[named] || []).concat([line]);
        if (side.passage) {
          item.appendChild(seeChecked(side.passage));
          return;
        }
        var checked = paragraph("view-line", "");
        checked.appendChild(linkTo(pageAddress.under(root, side.address), "See how the passage in " + conflict.other + " is checked"));
        item.appendChild(checked);
      });
      item.appendChild(paragraph("view-line", "Who moves it next: " + conflict.next));
      if (conflict.passage) {
        item.appendChild(opening(conflict.passage, "Conflicts", false));
      }
      if (conflict.other_address) {
        var there = document.createElement("a");
        there.setAttribute("href", pageAddress.under(root, conflict.other_address));
        there.textContent = "Read the other passage in " + conflict.other;
        var line = paragraph("view-line", "");
        line.appendChild(there);
        item.appendChild(line);
      } else if (conflict.other_says) {
        item.appendChild(paragraph("view-line", conflict.other_says));
      }
      list.appendChild(item);
    });
    into.appendChild(list);
    drawFlagged(into);
    into.appendChild(unchecked);
    drawStandings(broken, unchecked, sides);
  }

  // drawFlagged lists the open work recorded against an older revision of a
  // passage here, or naming one the document no longer has, as the server says
  // it (readmodel.ReadDocumentDelivery). What is drawn goes in an element of its
  // own, so a late answer reaches nothing once the view is drawn again.
  function drawFlagged(into) {
    var title = "Work based on an older revision, or naming a removed passage";
    var heading = document.createElement("h4");
    var says = paragraph("view-line", "Reading the work linked to this document's passages.");
    says.setAttribute("role", "status");
    var box = document.createElement("div");
    box.id = "conflicts-flagged";
    box.tabIndex = -1;
    heading.textContent = title;
    into.appendChild(heading);
    into.appendChild(says);
    into.appendChild(box);
    readOf("/delivery").then(function (reading) {
      var unread = reading.unread || [];
      var words = title + ": " + howMany(reading.flagged.length, unread.length > 0);
      heading.textContent = words;
      says.textContent = (reading.flagged.length ? "" : unread.length ? "None was found in what could be read." : "No open work is linked to an older revision of a passage here, or to a passage it no longer has.") +
        notAllRead(unread);
      says.hidden = says.textContent === "";
      if (reading.flagged.length === 0) {
        return;
      }
      foldingHeading(heading, box.id, words, tenRows(box, entriesList(), reading.flagged.map(function (item) {
        var row = workEntry(item);
        row.insertBefore(paragraph("view-line", "Passage: " + item.flag.passage), row.firstChild);
        if (item.flag.open) {
          row.appendChild(opening(item.flag.open, "Conflicts", false));
        }
        return row;
      }), "items"));
    }).catch(function (error) {
      heading.textContent = title + ": could not be read";
      says.textContent = "The work linked to this document's passages could not be read: " + error.message + ". Opening this list again asks again.";
    });
  }

  // ---- what waits on the owner, from real records --------------------------
  //
  // The one area of the page that acts. A decision on the list carries the
  // decide act's approve, decline and ask, posted to /api/acts/decide and
  // /api/acts/ask exactly as the main page posts them (dashboard.js, send),
  // so the act is the operator's own and is refused there for a token that
  // is nobody's. A step only a person can take carries no button: it says why
  // it is his, what ends it and what that needs. No other area here sends
  // anything to an act address.

  var openWaiting = document.getElementById("open-waiting");
  openWaiting.addEventListener("click", function () { openPanel("waiting", openWaiting); });

  // decidedHere holds each decision acted on from this page until the
  // standing stops naming it, so it is not offered twice meanwhile.
  var decidedHere = {};
  var waitingOutcome = "";

  // halfWritten is the reason or question he has begun beside each decision, and
  // which of its buttons opened the box, so that it is still there when its panel
  // has given way to another and is opened again.
  var halfWritten = {};

  // sendingActs is the words of the button pressed for each act on a decision
  // that is being sent, and actSaid why the last one on it was not taken, or
  // that it is not known. Both are by the decision's version, so a decision
  // drawn again says the same.
  var sendingActs = {};
  var actSaid = {};

  function decisionKey(decision) {
    return decision.kind + ":" + (decision.agent || "") + ":" + decision.id;
  }

  function decisionVersion(decision) {
    return decisionKey(decision) + "|" + (decision.conversation_id || "") + "|" + (decision.digest || "");
  }

  // waitingIn is the list from one standing: each entry of the owner's group
  // with the entry on the line it is, the step it offers, and the decision it
  // is where it is one.
  function waitingIn(standing) {
    var yours = null;
    (standing.blocked_groups || []).forEach(function (group) {
      if (group.key === "yours") {
        yours = group;
      }
    });
    // An entry whose record could not be read since is listed as it was last
    // read, and says when that was.
    var kept = (standing.kept_problems || []).filter(function (problem) { return problem.group === "yours" && problem.listed; });
    var count = (yours ? (yours.entries || []).length : 0) + kept.length;
    if (standing.needs_human_problem && count === 0) {
      return { state: "error", problem: standing.needs_human_problem };
    }
    var byIdentity = {};
    (standing.problems || []).forEach(function (problem) { byIdentity[problem.identity] = problem; });
    var decisions = {};
    (standing.operator_decisions || []).forEach(function (decision) { decisions[decisionKey(decision)] = decision; });
    var entries = [];
    (yours ? yours.entries || [] : []).forEach(function (listed) {
      var decision = listed.decision ? decisions[listed.decision] || null : null;
      if (decision && decidedHere[decisionVersion(decision)]) {
        return;
      }
      entries.push({
        identity: listed.identity || "",
        entry: (byIdentity[listed.identity] || {}).entry || {},
        step: listed.step || null,
        serves: listed.serves || [],
        key: listed.decision || "",
        decision: decision
      });
    });
    kept.forEach(function (problem) {
      entries.push({
        identity: problem.identity,
        entry: problem.entry,
        step: problem.listed.step || null,
        serves: problem.listed.serves || [],
        key: problem.listed.decision || "",
        decision: null,
        lastRead: problem.last_read_at
      });
    });
    return {
      state: entries.length === 0 ? "empty" : "ready",
      entries: entries,
      problem: standing.needs_human_problem || "",
      decisionsProblem: standing.operator_decisions_problem || ""
    };
  }

  // drawWaitingButton says on the button how many things wait, or that they
  // could not be read, so the count is in words before the list is opened.
  function drawWaitingButton() {
    var says = { loading: "being read", error: "could not be read", empty: "nothing" };
    openWaiting.textContent = "What waits on you: " + (waiting.state === "ready" ? String(waiting.entries.length) : says[waiting.state]) +
      (waitingFailed ? ", when last read; the latest reading failed" : "");
  }

  // headingAnchor is the anchor the formatted view gives a heading's words
  // (anchor), so a link can name a section of another document's page.
  function headingAnchor(words) {
    return words.replace(/^#+\s*/, "").trim().toLowerCase()
      .replace(/[^\p{L}\p{N}\s_-]/gu, "").replace(/\s/g, "-");
  }

  // treeLine is the Design Documents reading's tree entry for one document,
  // or null where the tree holds none by that id.
  function treeLine(wantedID) {
    for (var i = 0; i < lines.length; i += 1) {
      if (lines[i].id === wantedID) {
        return lines[i];
      }
    }
    return null;
  }

  // goToPassage follows a link to a passage of this same document: the panel
  // closes and the passage opens where it stands, selected and focused. address
  // is its address or its identity, and because is why it was gone to.
  function goToPassage(address, because) {
    reloading = false;
    sideBar.show(false, true);
    if (formattedView.hidden) {
      setView("formatted", true);
    }
    window.history.replaceState(null, "", window.location.pathname + window.location.search + "#" + encodeURI(address));
    toHeading();
    if (selected && (selected.address === address || selected.id === address)) {
      selected.element.focus({ preventScroll: true });
      passageNote.textContent = "Opened " + selected.name + ", " + because + ".";
    } else if (!identityShape.test(address)) {
      passageNote.textContent = "This document has no passage at the start of that section, so the page has gone to its heading.";
    }
  }

  function linkTo(href, words) {
    var a = document.createElement("a");
    a.setAttribute("href", href);
    a.textContent = words;
    return a;
  }

  // linkToPassage is a link to a passage by its document's address on the
  // dashboard and its own address or identity. One of this document opens in
  // place.
  function linkToPassage(page, of, address, words, because) {
    var a = linkTo(pageAddress.under(root, page) + "#" + encodeURI(address), words);
    if (of === id) {
      a.addEventListener("click", function (event) {
        if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
          return;
        }
        event.preventDefault();
        goToPassage(address, because);
      });
    }
    return a;
  }

  // whereFrom is the line saying which passage an entry comes from, with a
  // link to it, or saying in words that it comes from none. Which document
  // and section an entry names is read from its own record: a waiting
  // document names both, a proposed change names its document. serves is each
  // passage the entry's work item says it serves.
  function whereFrom(entry, serves) {
    var line = document.createElement("p");
    line.className = "view-line waiting-from";
    var named = entry.document_approval ? entry.document_approval.document : (entry.amendment ? entry.amendment.artifact : "");
    var section = entry.document_approval ? (entry.document_approval.section || "").replace(/^#+\s*/, "") : "";
    var at = named ? treeLine(named) : null;
    if (at && section) {
      var address = headingAnchor(section) + "/1";
      var title = at.title || at.id;
      line.setAttribute("data-from", "passage");
      line.appendChild(document.createTextNode("It comes from the section “" + section + "” of " + title + ", which it replaces. "));
      line.appendChild(linkToPassage(at.address, at.id, address,
        "Open the passage it comes from, at the start of “" + section + "” in " + title, "which something waiting on you comes from"));
      return line;
    }
    if (serves.length > 0) {
      line.setAttribute("data-from", "passage");
      serves.forEach(function (served) {
        var of = treeLine(served.document);
        line.appendChild(document.createTextNode("Its work item serves a passage of " + (of ? of.title || of.id : served.document + ", which is not in the document tree") +
          ", recorded at revision " + served.revision + ". "));
        if (of) {
          line.appendChild(linkToPassage(of.address, of.id, served.passage, "Open the passage it serves in " + (of.title || of.id), "which the work item of something waiting on you serves"));
          line.appendChild(document.createTextNode(". "));
        }
      });
      if (at) {
        line.appendChild(document.createTextNode("The change itself is to " + (at.title || at.id) + ". "));
        line.appendChild(linkTo(pageAddress.under(root, at.address), "Open " + (at.title || at.id)));
      }
      return line;
    }
    line.setAttribute("data-from", "none");
    if (at) {
      line.appendChild(document.createTextNode("It comes from no passage: it is about " + (at.title || at.id) +
        " as a whole and names no one passage in it. "));
      line.appendChild(linkTo(pageAddress.under(root, at.address), "Open " + (at.title || at.id)));
    } else if (named) {
      line.textContent = "It comes from no passage: it is about " + named +
        ", which is not a document in the tree as the Design Documents page read it, so there is no page to link to.";
    } else {
      line.textContent = "It comes from no passage: its record names no document.";
    }
    if (!entry.work_item_id) {
      line.appendChild(document.createTextNode((line.lastChild && line.lastChild.tagName === "A" ? ". " : " ") +
        "It names no work item either."));
    }
    return line;
  }

  // itemCard is a button that opens, under the entry, the work item the
  // entry names, read from /api/items/<id> when it is first opened, as the
  // main page's card on an item is. It is text that opens something, as an
  // item's title is on every page. title, where given, names it on the button,
  // with its number after it.
  function itemCard(item, title) {
    var box = document.createDocumentFragment();
    var button = document.createElement("button");
    button.type = "button";
    button.className = "item-open waiting-item-open";
    button.setAttribute("aria-expanded", "false");
    button.setAttribute("data-item", item);
    button.textContent = title ? title + " " : "Its work item, " + item;
    if (title) {
      var number = document.createElement("span");
      number.className = "item-id";
      number.textContent = "(" + item + ")";
      button.appendChild(number);
    }
    var card = document.createElement("div");
    card.className = "waiting-item";
    card.hidden = true;
    var read = false;
    button.addEventListener("click", function () {
      var opening = card.hidden;
      card.hidden = !opening;
      button.setAttribute("aria-expanded", String(opening));
      if (!opening || read) {
        return;
      }
      read = true;
      card.setAttribute("data-state", "loading");
      card.textContent = "Reading the work item from the tracker…";
      fetch(root + "api/items/" + encodeURIComponent(item), {
        headers: { Accept: "application/json", Authorization: "Bearer " + waitingToken },
        cache: "no-store"
      }).then(function (response) {
        return response.json().then(function (body) {
          clear(card);
          if (response.status === 404) {
            card.setAttribute("data-state", "empty");
            card.textContent = "The tracker holds nothing under " + item + " now; it may have been closed or removed since this list was read.";
            return;
          }
          if (!response.ok) {
            throw new Error((body && body.error) || (response.status + " " + response.statusText));
          }
          card.setAttribute("data-state", "ready");
          card.appendChild(paragraph("view-title", body.title + " (" + body.id + ")"));
          var status = lineWithState("Status: ", pageWords.said("status", body.status), pageWords.tone("status", body.status));
          status.appendChild(document.createTextNode(". Priority: P" + body.priority + "."));
          card.appendChild(status);
          card.appendChild(paragraph("view-line waiting-item-text", "Description: " + (body.description || "none")));
        });
      }).catch(function (error) {
        read = false;
        clear(card);
        card.setAttribute("data-state", "error");
        card.textContent = "The work item could not be read: " + error.message + ". Closing it and opening it again asks again.";
      });
    });
    box.appendChild(button);
    box.appendChild(card);
    return box;
  }

  // sendAct posts one act, decide or ask, to the dashboard as the main page
  // does, and says what came of it at the top of the list. decision is what it
  // decides or asks about, and passage is set where it asks about that instead.
  // An act that was not taken leaves what was written in place, and says why
  // beside its buttons too. The impact panel says it too, only where the act was
  // taken from it and it is still about the same passage. pressed is the words of
  // the button. One act on a decision is sent at a time.
  function sendAct(act, body, decision, pressed, passage) {
    var version = decisionVersion(decision);
    if (sendingActs[version]) {
      return;
    }
    sendingActs[version] = pressed;
    delete actSaid[version];
    settleControls(version);
    var from = panelKind === "impact" ? panelFor : null;
    function say(words) {
      waitingOutcome = words;
      text("waiting-outcome", words);
      if (from && panelKind === "impact" && panelFor === from) {
        text("impact-kept", words);
      }
      placeOutcome();
    }
    // notTaken says it beside the buttons as well, and brings them back.
    function notTaken(words) {
      actSaid[version] = words;
      delete sendingActs[version];
      settleControls(version);
      say(words);
    }
    say("Sending…");
    pageWords.actOutcome(fetch(root + "api/acts/" + act, {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json", Authorization: "Bearer " + waitingToken },
      cache: "no-store",
      body: JSON.stringify(body)
    })).then(function (outcome) {
      var answer = outcome.taken;
      if (answer) {
        delete halfWritten[version];
        if (act === "decide") {
          // Its buttons stay off until the list, read again, no longer holds it.
          decidedHere[version] = true;
        } else {
          delete sendingActs[version];
          settleControls(version, true);
        }
        say((answer.decided ? "Done as " + answer.person + ": " : "Asked as " + answer.person + ": ") + answer.done);
      } else if (outcome.refused) {
        notTaken("Refused, so nothing was done: " + outcome.refused);
      } else if (passage) {
        notTaken(notKnownIfSent("This passage's thread, which Ask about this opens,") + " What you wrote is kept here.");
        readMarks(passage);
      } else {
        notTaken(act === "decide" ? pageWords.decisionNotKnown(decision, outcome.notKnown) : pageWords.questionNotKnown(decision, outcome.notKnown));
      }
      readWaiting(waitingToken, !answer).then(function () {
        if (answer && act === "decide") {
          delete sendingActs[version];
        }
      });
    });
  }

  // settleControls draws the buttons of one decision, wherever they stand, as
  // the act on it now is. asked is set where a question was just taken.
  function settleControls(version, asked) {
    document.querySelectorAll(".waiting-decide[data-decides]").forEach(function (box) {
      if (box.getAttribute("data-decides") === version) {
        box.settle(asked);
      }
    });
  }

  // placeOutcome keeps what came of the last act from being shown twice: where
  // the same words stand beside its buttons, the line at the top of that panel
  // is only read out. So is "Sending…", which the button pressed says itself: a
  // line appearing above it would move it from under a double click.
  function placeOutcome() {
    [["waiting-outcome", "waiting"], ["impact-kept", "impact"]].forEach(function (each) {
      var line = document.getElementById(each[0]);
      var beside = line.textContent === "Sending…" || Array.prototype.some.call(document.getElementById(each[1]).querySelectorAll(".waiting-decide .decide-outcome"), function (said) {
        return !said.hidden && said.textContent === line.textContent;
      });
      line.classList.toggle("side-heard", beside);
    });
  }

  // shownAs is what an approve or decline carries of what was shown: the
  // conversation it was shown from, where it is held in one, and the digest of
  // its text.
  function shownAs(decision, body) {
    if (decision.conversation_id) {
      body.conversation_id = decision.conversation_id;
    }
    body.digest = decision.digest || "";
    return body;
  }

  // decideControls are approve, decline and ask for one decision. A
  // question, answered in its conversation, offers only asking first.
  // Decline and ask open a box for the reason or the question first. Beside a
  // passage, asking goes to the Lead Product Manager, carrying the passage.
  function decideControls(decision, passage) {
    var box = document.createElement("div");
    box.className = "waiting-decide";
    box.setAttribute("role", "group");
    box.setAttribute("aria-label", "Decide " + (decision.subject || decision.id));
    var version = decisionVersion(decision);
    box.setAttribute("data-decides", version);
    var form = document.createElement("div");
    form.className = "waiting-form";
    form.hidden = true;
    var said = paragraph("decide-outcome decide-refused", "");
    // press is a button of these acts, which does nothing while one is sent.
    function press(words, then) {
      var button = actionButton(words, function () {
        if (!pageWords.isOff(button)) {
          then();
        }
      });
      return button;
    }
    var body = { kind: decision.kind, agent: decision.agent || "", id: decision.id };
    function copy(extra) {
      var each = { kind: body.kind, agent: body.agent, id: body.id };
      Object.keys(extra).forEach(function (key) { each[key] = extra[key]; });
      return each;
    }
    function ask(labelWords, sendWords, then) {
      clear(form);
      form.hidden = false;
      var field = "waiting-field-" + decisionKey(decision).replace(/[^a-zA-Z0-9-]/g, "-");
      var label = document.createElement("label");
      label.setAttribute("for", field);
      label.textContent = labelWords;
      var area = document.createElement("textarea");
      area.id = field;
      area.rows = 2;
      var send = press(sendWords, function () { then(area.value.trim()); });
      // A question to answer elsewhere has no Approve, so asking is its act.
      send.className = decision.kind === "concern" ? "main-button" : "";
      form.appendChild(label);
      form.appendChild(area);
      form.appendChild(send);
      var half = halfWritten[decisionVersion(decision)];
      if (half && half.from === sendWords) {
        area.value = half.words;
      }
      area.addEventListener("input", function () {
        halfWritten[decisionVersion(decision)] = { from: sendWords, words: area.value };
      });
      if (box.isConnected) {
        area.focus();
      }
    }
    var acts = decision.kind === "concern" ? [] : [
      ["Approve", function () { sendAct("decide", shownAs(decision, copy({ verdict: "approve" })), decision, "Approve"); }],
      ["Decline", function () {
        ask(decision.decline_needs_reason ? "Why you decline it (needed: a decline is refused without one)" : "Why you decline it (you may leave this empty)",
          "Decline it", function (reason) {
            sendAct("decide", shownAs(decision, copy({ verdict: "decline", reason: reason })), decision, "Decline it");
          });
      }]
    ];
    acts.push(passage ? ["Talk it through first", function () {
      ask("Your question, sent to the Lead Product Manager with this passage; it decides nothing", "Send the question", function (question) {
        sendAct("ask", { passage: passageOfAct(passage), question: question }, decision, "Send the question", passage);
      });
    }] : ["Ask about it first", function () {
      ask("Your question, sent to the " + (decision.ask_role || "role") + " that raised it; it decides nothing", "Send the question", function (question) {
        sendAct("ask", copy({ question: question }), decision, "Send the question");
      });
    }]);
    acts.forEach(function (pair) {
      var button = box.appendChild(press(pair[0], pair[1]));
      if (pair[0] === "Approve") {
        button.className = "main-button";
      }
    });
    box.appendChild(form);
    box.appendChild(said);
    // settle draws the buttons as the act on this decision now is: off while one
    // is being sent, with the one pressed saying so and what is written held as
    // it was sent, and back after, with why it was not taken. A question that was
    // taken closes its box, and the focus goes to the button that opened it.
    box.settle = function (asked) {
      var sending = sendingActs[version];
      if (asked) {
        var focused = form.contains(document.activeElement);
        clear(form);
        form.hidden = true;
        if (focused) {
          form.previousSibling.focus({ preventScroll: true });
        }
      }
      box.querySelectorAll("button").forEach(function (button) {
        pageWords.turnOn(button);
        if (sending) {
          pageWords.turnOff(button, button.textContent === sending ? "sending" : "");
        }
      });
      box.querySelectorAll("textarea").forEach(function (area) { area.readOnly = Boolean(sending); });
      said.textContent = actSaid[version] || "";
      said.hidden = said.textContent === "";
    };
    var begun = halfWritten[decisionVersion(decision)];
    if (begun && begun.words.trim() !== "") {
      acts[begun.from === "Decline it" ? 1 : acts.length - 1][1]();
    }
    box.settle();
    return box;
  }

  // fullIdentifier is an identifier a record is kept under, such as a run's or
  // a report's, with the words that lead to it.
  var fullIdentifier = "\\b(?:(?:the|an?) )?(?:([a-z]+) (?=\\1-))?([a-z]+)-[0-9a-f]{16,}\\b";

  function holdsIdentifier(words) {
    return new RegExp(fullIdentifier).test(words);
  }

  // stepInBrief is a step for a heading: with a command that holds an
  // identifier said as the command below, and cut at a word where it is long.
  // A step that names records outside its commands is not reworded, since which
  // record each part is about would be lost, so the heading says where it is.
  function stepInBrief(needs) {
    var brief = needs.replace(/`[^`]*`/g, function (command) { return holdsIdentifier(command) ? "the command below" : command; });
    if (holdsIdentifier(brief)) {
      return "what to do is below, in full";
    }
    return brief.length <= 160 ? brief : brief.slice(0, 160).replace(/\s+\S*$/, "") + "…";
  }

  // waitingWords is what waits, for its entry. says is the heading, from the
  // entry's own line, with every identifier its record gives left out: that of
  // a proposed change, a document, a question or a directive, the conversation
  // it was raised in, and any other of full length. lines is what was taken out
  // of the heading and is shown whole below it: where a finding is recorded.
  // ids is each identifier left out, with what it is of; named marks one the
  // line only mentions, which is listed only where nothing else in the entry
  // shows it.
  function waitingWords(entry) {
    var says = entry.what || "";
    var ids = [];
    var lines = [];
    function leaveOut(of, number, words, instead) {
      if (number) {
        ids.push({ of: of, id: number });
        says = says.replace(words, function () { return instead; });
      }
    }
    var change = entry.amendment || {};
    var written = entry.document_approval || {};
    var asked = entry.concern || {};
    var told = entry.directive || {};
    leaveOut("Its identifier", change.id, " (" + change.id + ")", "");
    leaveOut("Its identifier", written.write_id, "document " + written.write_id + ", ", "");
    leaveOut("Its identifier", asked.concern_id, "concern " + asked.concern_id + ", ", "a question, ");
    leaveOut("Its identifier", told.id, "directive " + told.id + " ", "a directive ");
    var raisedIn = written.conversation_id || asked.conversation_id;
    leaveOut("Its conversation", raisedIn, " in conversation " + raisedIn, "");
    var finding = entry.operator_action;
    if (finding) {
      var recorded = says.lastIndexOf(" (found by " + finding.found_by + "; recorded in ");
      if (recorded >= 0) {
        says = says.slice(0, recorded);
      }
      lines.push("Found by " + finding.found_by + ".", "Recorded in " + finding.recorded_in + ".");
      if (finding.hold_unread) {
        lines.push("Not known: " + finding.hold_unread + ".");
      }
    }
    // The line holds the start of a long step, so what it holds of the step is
    // found by comparing the two.
    var needs = stepWritten(entry);
    var at = needs === "" ? -1 : says.indexOf(needs.slice(0, 40));
    if (at >= 0) {
      var length = 0;
      while (length < needs.length && says[at + length] === needs[length]) {
        length += 1;
      }
      says = says.slice(0, at) + stepInBrief(needs) + says.slice(at + length).replace(/^…/, "");
    }
    says = says.replace(/`([^`]*)`/g, function (whole, command) {
      if (!holdsIdentifier(command)) {
        return whole;
      }
      ids.push({ of: "The command it names", id: command, named: true });
      return "the command below";
    });
    says = says.replace(new RegExp(fullIdentifier, "g"), function (found, twice, kind) {
      var what = kind === "amendment" ? "proposed change" : kind;
      ids.push({ of: "The " + what + " it names", id: found.split(" ").pop(), named: true });
      return (/^[aeiou]/.test(what) ? "an " : "a ") + what;
    });
    return { says: says, lines: lines, ids: ids };
  }

  // stepWritten is the step a finding or a program manager wrote for a person,
  // on one line, and empty for an entry that is neither.
  function stepWritten(entry) {
    var blocked = (entry.blocked_on_a_human || {}).entry || {};
    return ((entry.operator_action || {}).needs || blocked.what || "").trim().split(/\s+/).join(" ");
  }

  // waitingStep is the step whole, as the main page says it, with each command
  // apart from the words so it can be copied.
  function waitingStep(step) {
    var list = document.createElement("ul");
    list.className = "blocked-step waiting-step";
    pageWords.stepLines(step).forEach(function (line) {
      var item = document.createElement("li");
      item.className = "view-line";
      if (line.command) {
        item.appendChild(document.createTextNode((line.lead || "Type") + " "));
        var command = document.createElement("code");
        command.className = "blocked-command";
        command.textContent = line.command;
        item.appendChild(command);
        item.appendChild(document.createTextNode(line.says ? ": " + line.says : ""));
      } else {
        item.textContent = line.says;
      }
      list.appendChild(item);
    });
    return list;
  }

  // drawWaiting lists only what waits on the owner, each with what it is,
  // why it is the owner's, what can be done about it, and where it comes
  // from, in one of the four states every list on the dashboard has, each
  // said in words. keep is set for a reading the page took by itself: an
  // entry that has not changed is left on the page as it stands, with its work
  // item open and whatever is half written in it, and so is a changed entry
  // the owner is writing in, until what he wrote is sent.
  function drawWaiting(keep) {
    var area = document.getElementById("waiting");
    var into = document.getElementById("waiting-entries");
    var standing = {};
    if (keep && waiting.state === "ready") {
      Array.prototype.forEach.call(into.children, function (item) { standing[item.getAttribute("data-identity")] = item; });
    } else {
      clear(into);
    }
    var failed = waitingFailed ? " The latest reading of this list failed (" + waitingFailed +
      "), so this is the list as it was last read; the page asks again by itself." : "";
    area.setAttribute("data-state", waiting.state);
    text("waiting-outcome", waitingOutcome);
    placeOutcome();
    if (waiting.state === "loading") {
      text("waiting-says", "Reading what waits on you…");
      return;
    }
    if (waiting.state === "error") {
      text("waiting-says", "What waits on you could not be read: " + waiting.problem + ". Closing this list and opening it again asks again; the main page's Waiting on you says the same.");
      return;
    }
    if (waiting.state === "empty") {
      text("waiting-says", "Nothing waits on you." + failed);
      return;
    }
    var notes = [];
    if (waiting.problem) {
      notes.push(" Not everything waiting on you could be read: " + waiting.problem + ".");
    }
    if (waiting.decisionsProblem) {
      notes.push(" Your decisions were not fully read: " + waiting.decisionsProblem + ".");
    }
    text("waiting-says", plural(waiting.entries.length, "thing") + " waiting on you, and on nobody else." + notes.join("") + failed);
    var drawn = waiting.entries.map(function (listed) {
      var holds = JSON.stringify(listed);
      var before = standing[listed.identity];
      if (before && (before.getAttribute("data-holds") === holds || before.querySelector("textarea"))) {
        return before;
      }
      var entry = listed.entry;
      var owned = entry.ownership || {};
      var item = document.createElement("li");
      item.className = "view-entry";
      item.setAttribute("data-kind", listed.decision ? "decision" : "step");
      item.setAttribute("data-identity", listed.identity);
      item.setAttribute("data-holds", holds);
      item.appendChild(paragraph("view-when", "Waits on you: " + (entry.label || "something its record does not name")));
      if (listed.lastRead) {
        item.appendChild(paragraph("view-line", "Last read at " + pageWords.moment(listed.lastRead) + ". Its record could not be read since, so it may have changed or been settled."));
      }
      var words = waitingWords(entry);
      item.appendChild(paragraph("view-title", words.says || (listed.step && (listed.step.does || listed.step.question)) || "Its record does not say what it is."));
      item.appendChild(paragraph("view-line", "Why it is yours: " + (owned.reason_detail || entry.owner_reason ||
        "its record does not say why, only that the line names you as the one to move it") + "."));
      if (listed.decision) {
        item.appendChild(decideControls(listed.decision));
      } else {
        var written = stepWritten(entry);
        var step = listed.step || (written ? { does: written } : null);
        item.appendChild(paragraph("view-line", "What ends it: " + (owned.remedy || "its record does not say") + "."));
        item.appendChild(step ? waitingStep(step)
          : paragraph("view-line", "What that needs: " + (owned.capability || "nothing its record names beyond the step itself") + "."));
        item.appendChild(paragraph("view-line", listed.key
          ? "It is a decision, but the decisions could not be read, so it is decided from the main page."
          : "Only you can take it, and nothing on this page takes it, so it has no button."));
      }
      words.lines.forEach(function (line) { item.appendChild(paragraph("view-line", line)); });
      var shownAbove = item.textContent;
      var ids = words.ids.filter(function (each, at) {
        return !each.named || (shownAbove.indexOf(each.id) < 0 &&
          !words.ids.some(function (other, before) { return before !== at && other.id.indexOf(each.id) >= 0 && (other.id !== each.id || before < at); }));
      });
      if (ids.length > 0) {
        var known = paragraph("view-line waiting-ids", "");
        ids.forEach(function (each, at) {
          known.appendChild(document.createTextNode((at > 0 ? "; " : "") + each.of + ": "));
          var number = document.createElement("code");
          number.className = "item-id";
          number.textContent = each.id;
          known.appendChild(number);
        });
        item.appendChild(known);
      }
      item.appendChild(whereFrom(entry, listed.serves));
      // The passages its work item serves stand in place of the item itself.
      if (entry.work_item_id && listed.serves.length === 0) {
        // A work item he had open stays open when its entry is drawn again.
        var opened = before && before.querySelector(".waiting-item-open[aria-expanded=true][data-item=\"" + CSS.escape(entry.work_item_id) + "\"]");
        if (opened) {
          var card = opened.nextSibling;
          item.appendChild(opened);
          item.appendChild(card);
        } else {
          item.appendChild(itemCard(entry.work_item_id));
        }
      }
      return item;
    });
    // What is no longer listed goes, and an entry already in its place is not
    // moved, so focus in it stays.
    Array.prototype.slice.call(into.children).forEach(function (item) {
      if (drawn.indexOf(item) < 0) {
        into.removeChild(item);
      }
    });
    drawn.forEach(function (item, at) {
      if (into.children[at] !== item) {
        into.insertBefore(item, into.children[at] || null);
      }
    });
    placeOutcome();
  }

  // ---- what became of a passage's edits, from real records -----------------
  //
  // Read from the document's own history when the panel is opened
  // (/api/documents/<id>/outcomes). Each edit is said in words with its one
  // outcome; one made before outcomes were kept, and one with none recorded,
  // are said to be that and never counted as open. Asking for news of an open
  // edit goes through the ask act to the role that moves it next, and decides
  // nothing.

  // The outcomes an edit can end with, in words, what each one names, and,
  // where it is not grey, the colour of its state word.
  var outcomeWords = {
    "already-true": ["Satisfied, with evidence", "", "landed"],
    "existing-work": ["Covered by existing work", ""],
    "new-work": ["New work", ""],
    replaced: ["Superseded", "Replaced by "],
    declined: ["Declined, with a reason", "Why it was declined: "],
    "wording-only": ["Wording only", "The meaning is unchanged, so no work was made. "],
    open: ["Open, with no outcome yet", "Who moves it next: ", "waiting"]
  };
  var outcomeReads = 0;

  // outcomeSays is an edit's entry above, with words for one that has none.
  function outcomeSays(edit) {
    if (edit.state !== "recorded") {
      return [edit.state === "before-outcomes" ? "Made before outcomes were kept" : "None recorded", ""];
    }
    return outcomeWords[edit.outcome] || ["Not known: this outcome has no words on this page", ""];
  }

  // replacedBy is what a superseded edit's outcome names, in words.
  function replacedBy(names) {
    var by = passageAt(names);
    return by ? "the passage “" + by.text + "”" : /^[0-9]+$/.test(names) ? "revision " + names : "a passage the text shown does not hold (" + names + ")";
  }

  // openFor says how long an edit has been open, and since when.
  function openFor(edit) {
    return "open for " + pageWords.duration((Date.now() - Date.parse(edit.opened)) / 1000) + ", since " + pageWords.moment(edit.opened);
  }

  // openEditsSay counts a document's open edits by the role that moves each
  // next, with how long the one open longest has been.
  function openEditsSay(edits) {
    var roles = {};
    edits.forEach(function (edit) { (roles[edit.moves] = roles[edit.moves] || []).push(edit); });
    return plural(edits.length, "edit") + " with no outcome yet: " + Object.keys(roles).map(function (role) {
      var oldest = roles[role].reduce(function (first, edit) { return Date.parse(edit.opened) < Date.parse(first.opened) ? edit : first; });
      return roles[role].length + " that the " + role + " moves next, " + (roles[role].length > 1 ? "the oldest " : "") + openFor(oldest);
    }).join(", and ");
  }

  // showOutcomes empties the panel and says the state it is in, on a line Tab
  // reaches (document.html), so Escape closes a panel that holds no button.
  function showOutcomes(state, says) {
    document.getElementById("outcome").setAttribute("data-state", state);
    text("outcome-count", says);
    clear(document.getElementById("outcome-entries"));
  }

  // readOf reads one of this document's own records, under its address, or of
  // another document's where of names one.
  function readOf(path, of) {
    return fetch(root + "api/documents/" + encodeURIComponent(of || id) + path, {
      headers: { Accept: "application/json", Authorization: "Bearer " + waitingToken },
      cache: "no-store"
    }).then(function (response) {
      if (response.status === 401) {
        tokenRefused(waitingToken);
      }
      return response.json().then(function (body) {
        if (!response.ok) {
          throw new Error((body && body.error) || (response.status + " " + response.statusText));
        }
        return body;
      });
    });
  }

  // drawOutcomes reads what became of each edit to the passage. A reading of
  // a newer commit than the text shown reads the document again first, as
  // Changes does, so a news ask carries the text and revision it is about.
  function drawOutcomes() {
    outcomeReads += 1;
    var asked = outcomeReads;
    var passage = panelFor;
    showOutcomes("loading", "Reading this document's history on the main branch.");
    readOf("/outcomes?passage=" + encodeURIComponent(passage.id || passage.address)).then(function (body) {
      return (body.commit === shown.commit ? Promise.resolve() : readLater(waitingToken)).then(function () {
        if (asked !== outcomeReads) {
          return;
        }
        if (newer && !passage.id) {
          throw new Error("the document's text has changed since this page read it, and this passage has no identity to find it by in the new text");
        }
        listOutcomes(body, passage);
      });
    }).catch(function (error) {
      if (asked === outcomeReads) {
        showOutcomes("error", "What became of the edits to this passage could not be read: " + error.message + ". Opening this panel again asks again.");
      }
    });
  }

  function listOutcomes(reading, passage) {
    if (!reading.agreed) {
      showOutcomes("ready", "This passage is not agreed. What became of an edit is recorded only for an agreed passage.");
      return;
    }
    function count(holds) { return reading.edits.filter(holds).length; }
    var open = count(function (edit) { return edit.outcome === "open"; });
    var before = count(function (edit) { return edit.state === "before-outcomes"; });
    var missing = count(function (edit) { return edit.state === "not-recorded"; });
    var unread = reading.unread || [];
    showOutcomes("ready", (reading.edits.length === 0 ? "No edit to this passage is in the history read." :
      plural(reading.edits.length, "edit") + " to this passage: " + (reading.edits.length - open - before - missing) + " with an outcome, " + open + " still open" +
        (before ? ", " + before + " made before outcomes were kept" : "") + (missing ? ", " + missing + " with no outcome recorded" : "") + ".") +
      (reading.not_read ? " Only the latest 100 commits to this document were read: " + reading.not_read + " older " + (reading.not_read === 1 ? "one was" : "ones were") + " not." : "") +
      (unread.length ? " Not everything could be read: " + unread.join("; ") + "." : ""));
    var into = document.getElementById("outcome-entries");
    reading.edits.forEach(function (edit) { into.appendChild(outcomeEntry(edit, passage)); });
  }

  function outcomeEntry(edit, passage) {
    var item = document.createElement("li");
    item.className = "view-entry";
    item.appendChild(paragraph("view-when", "Revision " + edit.revision + (edit.at ? ", " + pageWords.moment(edit.at) : "") + (edit.by ? ", written by the " + edit.by : "")));
    item.appendChild(paragraph("view-title", edit.after || "The passage's words at this edit are not in the history read."));
    if (edit.before) {
      item.appendChild(paragraph("view-line", "Before: " + edit.before));
    }
    if (edit.why) {
      item.appendChild(paragraph("view-line", "Why, as it was recorded: " + edit.why));
    }
    var words = outcomeSays(edit);
    var names = edit.names || "";
    item.appendChild(lineWithState("Outcome: ", words[0], words[2]));
    if (edit.state !== "recorded") {
      return item;
    }
    if (edit.outcome === "existing-work" || edit.outcome === "new-work") {
      item.appendChild(itemCard(names));
    } else if (edit.outcome === "replaced") {
      item.appendChild(paragraph("view-line", words[1] + replacedBy(names) + "."));
    } else if (edit.outcome === "already-true") {
      item.appendChild(evidenceGiven(edit, passage));
    } else if (edit.outcome === "open") {
      item.appendChild(paragraph("view-line", words[1] + "the " + edit.moves + ". It has been " + openFor(edit) + "."));
      item.appendChild(newsAsk(edit, passage));
    } else {
      item.appendChild(paragraph("view-line", words[1] + names));
    }
    if (edit.settled_in !== undefined) {
      item.appendChild(paragraph("view-line", "It was open until revision " + edit.settled_in + " recorded this."));
    }
    return item;
  }

  // evidenceGiven is what an edit recorded as already true names: the evidence
  // entries of the passage, each by its name with the way to the panel that says
  // what it came to, or words, which nothing has checked.
  function evidenceGiven(edit, passage) {
    var box = document.createDocumentFragment();
    if (!edit.evidence) {
      box.appendChild(paragraph("view-line", "Evidence, in the role's words: “" + (edit.names || "") + "”. These words are as the role wrote them, and have not been checked."));
      return box;
    }
    box.appendChild(paragraph("view-line", "Evidence named for this passage:"));
    var list = document.createElement("ul");
    edit.evidence.forEach(function (entry) {
      var row = document.createElement("li");
      row.textContent = entry.name + (entry.gone ? ". This piece of evidence has since been taken out of the document." : "");
      list.appendChild(row);
    });
    box.appendChild(list);
    if (edit.evidence.some(function (entry) { return !entry.gone; })) {
      var button = actionButton("See what this evidence came to", function () {
        select(passage, true);
        openPanel("verification");
      });
      button.className = "view-open";
      box.appendChild(button);
    }
    return box;
  }

  // newsAsk is the button that asks the role an open edit waits on for news of
  // it, and the line saying where the ask went.
  function newsAsk(edit, passage) {
    var box = document.createDocumentFragment();
    var said = paragraph("view-line", "");
    said.setAttribute("role", "status");
    var button = actionButton("Ask the " + edit.moves + " for news of this edit", function () {
      if (pageWords.isOff(button)) {
        return;
      }
      pageWords.turnOff(button, "sending");
      said.textContent = "Sending.";
      var about = passageOfAct(passage);
      about.news_of = edit.revision;
      // An ask that failed about this same edit is replaced by this one.
      if (newsAgain && newsAgain.passage === passage && newsAgain.message.text.indexOf("the edit revision " + edit.revision + " made ") !== -1) {
        about.replaces = newsAgain.message.id;
      }
      postAsk({ passage: about }).then(function (answer) {
        pageWords.turnOn(button);
        if (answer.sent) {
          pageWords.turnOff(button);
        }
        said.textContent = answer.said || notKnownIfSent("This passage's thread, which Ask about this opens,");
        if (!answer.refused) {
          readLater(waitingToken);
        }
      });
    });
    box.appendChild(button);
    box.appendChild(said);
    return box;
  }

  // ---- the impact, delivery and verification panels ------------------------
  //
  // Opened from the selected passage, and read from real records each time.
  // Every state is written in words.

  function fill(listID, lines) {
    var into = document.getElementById(listID);
    clear(into);
    (lines || []).forEach(function (line) {
      var item = document.createElement("li");
      item.textContent = line;
      into.appendChild(item);
    });
  }

  function lineWithState(lead, words, tone) {
    var p = paragraph("view-line", lead);
    p.appendChild(pageWords.stateWord(words, tone || "plain"));
    return p;
  }

  function actionButton(words, then) {
    var button = document.createElement("button");
    button.type = "button";
    button.textContent = words;
    button.addEventListener("click", then);
    return button;
  }

  // drawAffects reads and draws what a change to the passage would affect, as
  // the server says it (readmodel.ReadPassageImpact). What is drawn goes in an
  // element of its own, so an answer that arrives after another passage's list
  // was asked for reaches nothing on the page.
  // then, where given, is told the answer, or null where there is none, and the
  // element each of its notes was drawn in.
  function drawAffects(into, passage, then) {
    var drawn = document.createElement("div");
    clear(into);
    into.appendChild(drawn);
    function say(state, words) {
      clear(drawn);
      drawn.setAttribute("data-state", state);
      drawn.appendChild(paragraph("view-line", words));
    }
    say("loading", "Working out what a change to it would affect, from the documents' records and the work already admitted.");
    readOf("/impact?passage=" + encodeURIComponent(passage.address)).then(function (impact) {
      say("ready", impact.says);
      var list = document.createElement("ul");
      impact.affects.forEach(function (each) {
        var item = document.createElement("li");
        if (each.address) {
          var open = document.createElement("a");
          open.setAttribute("href", pageAddress.under(root, each.address));
          open.textContent = each.name;
          if (open.pathname === window.location.pathname) {
            // A passage of this document is behind the panel on a narrow window.
            open.addEventListener("click", closePanel);
          }
          item.appendChild(open);
        } else {
          item.textContent = each.name;
        }
        item.appendChild(document.createTextNode(". " + each.why));
        list.appendChild(item);
      });
      if (impact.affects.length > 0) {
        drawn.appendChild(list);
      }
      if (impact.left_out) {
        drawn.appendChild(paragraph("view-line", impact.left_out));
      }
      var notes = impact.notes.map(function (words) { return drawn.appendChild(paragraph("view-line", words)); });
      if (then) {
        then(impact, notes);
      }
    }).catch(function (error) {
      say("error", "What a change to it would affect could not be read: " + error.message + ". Opening this again asks again.");
      if (then) {
        then(null, []);
      }
    });
  }

  var changingHead = "Changes to it already waiting";

  // drawChanging says in the editor which changes already waiting alter the
  // passage: who wrote each, when, and the words it would put there, with a
  // button that opens the whole of it in place. Nothing here stops an edit
  // being submitted, since it may be meant to replace the one that waits. The
  // heading over them folds the list, and carries its count.
  function drawChanging(heading, into, impact) {
    clear(into);
    if (!impact) {
      into.appendChild(paragraph("editor-line", "Whether a change to this passage is already waiting could not be read. You can still submit yours."));
      return;
    }
    var changing = impact.changing;
    if (changing.changes.length > 0) {
      into.appendChild(paragraph("editor-line", (changing.unread ? "At least " : "") + plural(changing.changes.length, "change") +
        " to this passage already waiting. You can still submit yours: the Lead Product Manager is told what waits, and keeps one where the two ask for the same thing."));
      var box = document.createElement("div");
      box.id = "editor-changing-list";
      box.tabIndex = -1;
      into.appendChild(box);
      foldingHeading(heading, box.id, changingHead + ": " + (changing.unread ? "at least " : "") + changing.changes.length,
        tenRows(box, document.createElement("ul"), changing.changes.map(changingEntry), "changes"));
    } else if (!changing.unread) {
      into.appendChild(paragraph("editor-line", "No change to this passage is waiting."));
    }
    if (changing.unread) {
      into.appendChild(paragraph("editor-line", "Not every change waiting to this document could be read, so there may be " +
        (changing.changes.length > 0 ? "more" : "one to this passage") + ": " + changing.unread + ". You can still submit yours."));
    }
    if (changing.unplaced) {
      into.appendChild(paragraph("editor-line", plural(changing.unplaced, "proposed change") + " to this document " +
        (changing.unplaced === 1 ? "does" : "do") + " not say which passage " + (changing.unplaced === 1 ? "it is" : "they are") + " to."));
    }
  }

  function changingEntry(change) {
    var item = document.createElement("li");
    item.appendChild(paragraph("editor-line", (change.proposed ? "A change proposed by the " : "A revision written by the ") + change.by +
      (change.at ? ", " + pageWords.moment(change.at) : ", at a time that was not recorded")));
    item.appendChild(paragraph("editor-line", change.removes ? "It would take this passage out." :
      (change.proposed ? "It asks: " : "It would read: ") + change.words));
    var whole = document.createElement("div");
    whole.hidden = true;
    if (change.why) {
      whole.appendChild(paragraph("editor-line", "Why: " + change.why));
    }
    if (change.text) {
      whole.appendChild(paragraph("editor-line", (change.proposed ? "What it asks for:" : change.section ? "The section “" + change.section + "” as it would read:" : "The whole document as it would read:") +
        (change.cut ? " Only its start is shown here." : "")));
      var written = document.createElement("pre");
      written.className = "waiting-text";
      written.tabIndex = 0;
      written.textContent = change.text;
      whole.appendChild(written);
    }
    var open = editorButton("Open the whole change", function () {
      whole.hidden = !whole.hidden;
      open.setAttribute("aria-expanded", String(!whole.hidden));
      open.textContent = whole.hidden ? "Open the whole change" : "Close the whole change";
    });
    open.setAttribute("aria-expanded", "false");
    item.appendChild(open);
    item.appendChild(whole);
    return item;
  }

  // drawImpact says first what question a waiting change asks him, where one
  // does, then what a change to the passage would affect, what each change to it
  // still waiting says of that, and what the earlier ones said, from the
  // document's history.
  var impactReads = 0;
  function drawImpact() {
    impactReads += 1;
    var asked = impactReads;
    var passage = panelFor;
    function still(then) { return function (answer, notes) { if (asked === impactReads) { then(answer, notes); } }; }
    clear(document.getElementById("impact-asks"));
    fill("impact-decides", whoDecides);
    impactSays("waiting", "Reading what the changes still waiting say of it.");
    drawAffects(document.getElementById("impact-affects"), passage, still(listWaitingAccounts));
    impactSays("earlier", "Reading this document's history on the main branch.");
    readOf("/outcomes?passage=" + encodeURIComponent(passage.id || passage.address)).then(still(listEarlierAccounts)).catch(still(function (error) {
      impactSays("earlier", "What earlier changes said could not be read: " + error.message + ". Opening this panel again asks again.");
    }));
  }

  // impactHeads is the words over each list of the impact panel that folds.
  var impactHeads = { waiting: "Changes to it still waiting, and what each asks you", earlier: "What earlier changes to it said" };

  // impactSays empties one list of the impact panel and says what it holds.
  function impactSays(list, words) {
    text("impact-" + list + "-head", impactHeads[list]);
    text("impact-" + list + "-says", words);
    clear(document.getElementById("impact-" + list));
  }

  // tenRows draws a list in a box: its first changeRows rows, and a button that
  // shows the rest. It returns what folds the list away, or opens it again.
  function tenRows(box, list, rows, noun) {
    var whole = rows.length <= changeRows;
    var open = true;
    var more = actionButton("Show all " + rows.length + " " + noun, function () {
      whole = true;
      draw();
      box.focus({ preventScroll: true });
    });
    function draw() {
      rows.forEach(function (row, at) {
        row.hidden = !open || (!whole && at >= changeRows);
      });
      more.hidden = whole || !open;
    }
    rows.forEach(function (row) { list.appendChild(row); });
    box.appendChild(list);
    box.appendChild(more);
    draw();
    return function (opened) { open = opened; draw(); };
  }

  // foldingRows draws one of the impact panel's two lists, with its heading as
  // the button that folds it. partly says the list may lack some, and head is
  // the heading's words where they are not the list's usual ones.
  function foldingRows(list, rows, noun, partly, head) {
    if (rows.length === 0) {
      return;
    }
    var entries = document.createElement("ol");
    entries.className = "view-entries";
    var fold = tenRows(document.getElementById("impact-" + list), entries, rows, noun);
    var heading = document.getElementById("impact-" + list + "-head");
    foldingHeading(heading, "impact-" + list, (head || impactHeads[list]) + ": " + (partly ? "at least " : "") + rows.length, fold);
  }

  // foldingHeading makes a list's heading the button that folds it. holds is
  // the list's own id, and fold what tenRows returned for it. The list starts
  // open unless folded is set.
  function foldingHeading(heading, holds, words, fold, folded) {
    var button = actionButton(words, function () {
      var opening = button.getAttribute("aria-expanded") === "false";
      button.setAttribute("aria-expanded", String(opening));
      fold(opening);
    });
    button.className = "fold";
    button.setAttribute("aria-expanded", String(!folded));
    button.setAttribute("aria-controls", holds);
    fold(!folded);
    clear(heading);
    heading.appendChild(button);
  }

  // listWaitingAccounts draws each waiting change once: one that asks him
  // something at the top of the panel, under the passage, and never folded away
  // (impact-asks), and the rest in their own list. notes is where each of the
  // answer's notes stands.
  function listWaitingAccounts(impact, notes) {
    if (!impact) {
      impactSays("waiting", "What the changes still waiting say of it could not be read. Opening this panel again asks again.");
      return;
    }
    var partly = impact.waiting_unread;
    var asking = impact.waiting.filter(function (account) { return account.question; });
    var others = impact.waiting.filter(function (account) { return !account.question; });
    impactSays("waiting", (impact.waiting.length === 0 ? "No change to this passage that says what it affects " + (partly ? "was found waiting." : "is waiting.") :
      (partly ? "At least " : "") + plural(impact.waiting.length, "change") + " to this passage still waiting.") +
      (asking.length > 0 ? " Needing your answer, at the top of this panel: " + asking.length + "." : "") +
      (partly ? " Not every waiting change could be read. Opening this panel again asks again." : ""));
    function entry() {
      var item = document.createElement("li");
      item.className = "view-entry";
      return item;
    }
    function madeBy(account) {
      return paragraph("view-when", (account.write_id ? "A revision written by the " : "A change proposed by the ") + account.by + (account.at ? ", " + pageWords.moment(account.at) : ""));
    }
    var asks = document.getElementById("impact-asks");
    asking.forEach(function (account) {
      var item = asks.appendChild(entry());
      item.appendChild(paragraph("view-title", "Needs your answer: " + account.question.asks));
      item.appendChild(paragraph("view-line", "Why it is yours: " + account.question.because + "."));
      item.appendChild(paragraph("view-line", "What answering unblocks: " + account.question.unblocks));
      (impact.bearing || []).forEach(function (bears) {
        item.appendChild(wayToNote(bears.says, notes[bears.note]));
      });
      if (account.write_id) {
        var controls = document.createElement("div");
        controls.setAttribute("data-write", account.write_id);
        item.appendChild(controls);
      } else {
        item.appendChild(paragraph("view-line", "You are asked when the role that owns this document writes the change into it."));
      }
      item.appendChild(madeBy(account));
      accountInto(item, account);
    });
    foldingRows("waiting", others.map(function (account) {
      var item = entry();
      item.appendChild(madeBy(account));
      item.appendChild(paragraph("view-title", "Asks you nothing"));
      accountInto(item, account);
      return item;
    }), "waiting changes", partly, asking.length > 0 ? "Other changes to it still waiting" : "");
    drawAnswering();
  }

  // wayToNote is the one line beside a question that names a note bearing on
  // it, and goes to the note where it stands lower in the panel.
  function wayToNote(says, note) {
    var line = actionButton(says, function () {
      note.tabIndex = -1;
      note.scrollIntoView({ block: "center" });
      note.focus({ preventScroll: true });
    });
    line.className = "item-open note-way";
    return line;
  }

  // drawAnswering puts approve, decline and talking it through beside each
  // question that waits on him now, or says that it does not. Controls already
  // drawn for the same decision stay, so words being written in them stay.
  function drawAnswering() {
    document.querySelectorAll("#impact-asks [data-write]").forEach(function (into) {
      var listed = (waiting.entries || []).filter(function (each) {
        return each.decision && each.decision.kind === "document" && each.decision.id === into.getAttribute("data-write") &&
          (each.entry.document_approval || {}).document === shown.id;
      })[0];
      var holds = listed ? decisionVersion(listed.decision) : waiting.state;
      if (into.getAttribute("data-holds") === holds) {
        return;
      }
      into.setAttribute("data-holds", holds);
      var focused = into.contains(document.activeElement);
      clear(into);
      if (listed) {
        into.appendChild(decideControls(listed.decision, panelFor));
      } else {
        into.appendChild(paragraph("view-line", waiting.state === "loading" ? "Reading whether it still waits on you." :
          waiting.state === "error" ? "Whether it still waits on you could not be read: " + waiting.problem + "." : "It is not on the list of what waits on you now, so there is nothing to answer here."));
      }
      if (focused) {
        // What came of the act is said there, and Escape still closes the panel.
        document.getElementById("impact-kept").focus({ preventScroll: true });
      }
    });
    placeOutcome();
  }

  function listEarlierAccounts(reading) {
    if (!reading.agreed) {
      impactSays("earlier", "This passage is not agreed. What a change affects is recorded only for an agreed passage.");
      return;
    }
    var unread = reading.unread || [];
    var partly = Boolean(reading.not_read || unread.length);
    impactSays("earlier", (reading.edits.length === 0 ? "No edit to this passage is in the history read." : (partly ? "At least " : "") + plural(reading.edits.length, "edit") + " to this passage.") +
      (reading.not_read ? " Only the latest 100 commits to this document were read: " + reading.not_read + " older " + (reading.not_read === 1 ? "one was" : "ones were") + " not." : "") +
      (unread.length ? " Not everything could be read: " + unread.join("; ") + "." : ""));
    var words = {
      given: "Its role said what it affects",
      "wording-only": "Changed wording only, so it needed no account of what it affects",
      "before-impact": "Made before impact was recorded"
    };
    foldingRows("earlier", reading.edits.map(function (edit) {
      var item = document.createElement("li");
      item.className = "view-entry";
      item.appendChild(paragraph("view-when", "Revision " + edit.revision + (edit.at ? ", " + pageWords.moment(edit.at) : "") + (edit.by ? ", written by the " + edit.by : "")));
      item.appendChild(paragraph("view-title", words[edit.impact_state] || "Not in the history read, so what it said is not known"));
      if (edit.impact) {
        if (edit.impact.question) {
          item.appendChild(paragraph("view-line", "It asked you: " + edit.impact.question.asks + " It was yours because " + edit.impact.question.because + ", and it landed on your approval."));
        }
        accountInto(item, edit.impact);
      }
      return item;
    }), "earlier edits", partly);
  }

  // accountInto draws what an account says of each thing that depends on the
  // passage, and what follows once the change is built, each a list of its own.
  function accountInto(item, account) {
    function listed(rows, noun) {
      if (rows.length > 0) {
        var box = document.createElement("div");
        box.tabIndex = -1;
        tenRows(box, document.createElement("ul"), rows, noun);
        item.appendChild(box);
      }
    }
    var follows = account.follows || [];
    listed(account.answers.map(function (answer) {
      var line = document.createElement("li");
      if (answer.address) {
        line.appendChild(linkTo(pageAddress.under(root, answer.address), answer.name));
      } else if (answer.item) {
        line.appendChild(itemCard(answer.item, answer.name));
      } else {
        line.textContent = answer.name;
      }
      line.appendChild(paragraph("view-line", (answer.because ? "Yours to answer, because " + answer.because + ". " : "None of the four reasons applies. ") + (answer.why || "")));
      return line;
    }), "answers");
    listed(follows.map(function (words) {
      var line = document.createElement("li");
      line.textContent = "What would follow: " + words;
      return line;
    }), "things that would follow");
    if (account.answers.length + follows.length === 0) {
      item.appendChild(paragraph("view-line", "Nothing was found to depend on it."));
    }
  }

  // notAllRead is the sentence naming what could not be read, or nothing.
  function notAllRead(unread) {
    return unread.length ? " Not everything could be read: " + unread.join("; ") + "." : "";
  }

  // howMany is a list's count, which is only the least there are while
  // something it is read from could not be.
  function howMany(count, partly) {
    return !partly ? String(count) : count === 0 ? "none found" : "at least " + count;
  }

  function entriesList() {
    var list = document.createElement("ol");
    list.className = "view-entries";
    return list;
  }

  // workEntry is one work item linked to a passage, as the server says it: its
  // title and then its identifier, its state, which side recorded the link, a
  // flag where the link needs its role's attention, and what landed for it.
  function workEntry(item) {
    var row = document.createElement("li");
    row.className = "view-entry";
    row.appendChild(itemCard(item.id, item.title));
    row.appendChild(stateLine(item));
    if (item.flag) {
      row.appendChild(lineWithState("Needs attention: ", item.flag.state, "waiting"));
      row.appendChild(paragraph("view-line", item.flag.says));
    }
    if (item.says) {
      row.appendChild(paragraph("view-line", item.says));
    }
    (item.landed || []).forEach(function (landing) {
      row.appendChild(paragraph("view-line", "Landed " + (landing.at ? pageWords.moment(landing.at) : "at a time that was not recorded") +
        ", as commit " + landing.commit.slice(0, 12) + ", " + landing.says + "."));
    });
    return row;
  }

  function stateLine(item) {
    var line = lineWithState("State: ", item.state, pageWords.itemTone(item.state_key, item.detail_key));
    if (item.detail) {
      line.appendChild(document.createTextNode(": " + item.detail));
    }
    return line;
  }

  // deliveryReads counts the readings of a delivery asked for, so an answer
  // that arrives after another passage's was asked for reaches nothing.
  var deliveryReads = 0;

  function showDelivery(state, says) {
    document.getElementById("delivery").setAttribute("data-state", state);
    text("delivery-says", says.trim());
    clear(document.getElementById("delivery-checks"));
    clear(document.getElementById("delivery-groups"));
  }

  // drawDelivery reads and draws the work that carries out the passage
  // (readmodel.ReadPassageDelivery).
  function drawDelivery() {
    deliveryReads += 1;
    var asked = deliveryReads;
    var passage = panelFor;
    showDelivery("loading", "Reading the work linked to this passage.");
    readOf("/delivery?passage=" + encodeURIComponent(passage.id || passage.address)).then(function (reading) {
      if (asked !== deliveryReads) {
        return;
      }
      if (reading.commit !== shown.commit && !passage.id) {
        throw new Error("the document's text has changed since this page read it, and this passage has no identity to find it by in the new text");
      }
      listDelivery(reading);
    }).catch(function (error) {
      if (asked === deliveryReads) {
        showDelivery("error", "The delivery of this passage could not be read: " + error.message + ". Opening this panel again asks again.");
      }
    });
  }

  // listDelivery draws each list of a delivery with its count, which says it is
  // the least there are while the list may lack some: a record that could not be
  // read touches every list, the limit on items only the lists of items it cut,
  // and the limit on merge commits only what landed.
  function listDelivery(reading) {
    if (!reading.agreed) {
      showDelivery("empty", "This passage is not agreed. Work is linked only to an agreed passage.");
      return;
    }
    var unread = reading.unread || [];
    var partly = Boolean(unread.length || reading.commits_not_read);
    var cut = Boolean(partly || reading.left_out);
    var linked = reading.epics.length + reading.open.length + reading.landed.length + reading.closed.length + reading.attributed.length;
    showDelivery(linked + reading.removed.length > 0 ? "ready" : "empty",
      (linked > 0 ? "" : partly ? "No work linked to this passage was found in what could be read." : "No work is linked to this passage.") +
      (reading.left_out ? " Only 100 work items are listed: " + reading.left_out + " more " + (reading.left_out === 1 ? "is" : "are") + " linked and not shown." : "") +
      (reading.commits_not_read ? " Only the latest 100 commits to this document were read for the work it names: " + reading.commits_not_read + " older " + (reading.commits_not_read === 1 ? "one was" : "ones were") + " not." : "") +
      (reading.merges_not_read ? " Only the newest 1,000 merge commits were read for changes the merge queue's record does not name: " + reading.merges_not_read.toLocaleString("en-US") + " older " + (reading.merges_not_read === 1 ? "one was" : "ones were") + " not." : "") +
      notAllRead(unread));
    sayChecked(reading.checks);
    deliveryGroup("epics", "Epics", reading.epics.map(function (epic) { return epicEntry(epic, partly); }), partly, "epics", linked > 0);
    deliveryGroup("open", "Open work", reading.open.map(workEntry), cut, "items", linked > 0);
    deliveryGroup("landed", "Landed changes", reading.landed.map(workEntry), Boolean(cut || reading.merges_not_read), "items", linked > 0);
    deliveryGroup("closed", "Closed, with no landed change found", reading.closed.map(workEntry), cut, "items", false);
    deliveryGroup("attributed", "Work attributed to this goal", reading.attributed.map(workEntry), cut, "items", Boolean(reading.goal && linked > 0));
    deliveryGroup("removed", "Work naming a passage this document no longer has", reading.removed.map(workEntry), partly, "items", false);
  }

  // sayChecked says how the passage stands, with the way to the panel that says
  // why, in place of the delivery.
  function sayChecked(standing) {
    var line = document.getElementById("delivery-checks");
    line.appendChild(document.createTextNode("Whether it has been checked: "));
    line.appendChild(checkWord(standing.state));
    line.appendChild(document.createTextNode(" " + standing.says + " "));
    var open = actionButton("See how it is checked", function () { openPanel("verification", null, { passage: panelFor }); });
    open.className = "view-open";
    line.appendChild(open);
  }

  // deliveryGroup draws one list under a heading that carries its count and
  // folds it. An empty one is drawn only where empty is set.
  function deliveryGroup(key, title, rows, partly, noun, empty) {
    if (rows.length === 0 && !empty) {
      return;
    }
    var into = document.getElementById("delivery-groups");
    var heading = document.createElement("h3");
    heading.className = "list-head";
    var box = document.createElement("div");
    box.id = "delivery-" + key;
    box.tabIndex = -1;
    into.appendChild(heading);
    into.appendChild(box);
    var words = title + ": " + howMany(rows.length, partly);
    if (rows.length === 0) {
      heading.textContent = words;
      return;
    }
    foldingHeading(heading, box.id, words, tenRows(box, entriesList(), rows, noun));
  }

  // epicEntry is one epic, and each passage its work serves, opened at the
  // revision its link names. partly says there may be more of them.
  function epicEntry(epic, partly) {
    var row = workEntry(epic);
    var heading = document.createElement("h4");
    heading.className = "list-head";
    var box = document.createElement("div");
    box.id = "delivery-epic-" + epic.id;
    box.tabIndex = -1;
    row.appendChild(heading);
    row.appendChild(box);
    foldingHeading(heading, box.id, "Passages its work serves, by each link recorded: " + howMany(epic.passages.length, partly), tenRows(box, document.createElement("ul"), epic.passages.map(function (served) {
      var line = document.createElement("li");
      line.appendChild(paragraph("view-line", served.name + "."));
      line.appendChild(paragraph("view-line", served.says));
      if (served.revision !== undefined) {
        line.appendChild(atRevision(served));
      }
      if (served.address) {
        var now = paragraph("view-line", "");
        now.appendChild(linkToPassage(served.address.split("#")[0], served.document, served.passage, "Open the passage as it stands now", "which the epic “" + epic.title + "” serves"));
        line.appendChild(now);
      }
      return line;
    }), "passage links"));
    return row;
  }

  // atRevision is the button that opens a passage as the revision its link
  // names left it, read from its document's history when first opened.
  function atRevision(served) {
    var box = document.createDocumentFragment();
    var then = document.createElement("div");
    then.className = "waiting-item";
    then.hidden = true;
    var read = false;
    var button = actionButton("Open it at revision " + served.revision, function () {
      then.hidden = !then.hidden;
      button.setAttribute("aria-expanded", String(!then.hidden));
      if (then.hidden || read) {
        return;
      }
      read = true;
      then.setAttribute("data-state", "loading");
      then.textContent = "Reading the document's history on the main branch.";
      readOf("/delivery?passage=" + encodeURIComponent(served.passage) + "&revision=" + served.revision, served.document).then(function (reading) {
        clear(then);
        then.setAttribute("data-state", reading.words ? "ready" : "empty");
        if (reading.words) {
          then.appendChild(paragraph("view-line", "Revision " + reading.revision + ", landed " + pageWords.moment(reading.at) + ":"));
          then.appendChild(paragraph("view-title", reading.words));
        }
        then.appendChild(paragraph("view-line", reading.says));
      }).catch(function (error) {
        read = false;
        then.setAttribute("data-state", "error");
        then.textContent = "The passage at that revision could not be read: " + error.message + ". Closing it and opening it again asks again.";
      });
    });
    button.className = "view-open";
    button.setAttribute("aria-expanded", "false");
    box.appendChild(button);
    box.appendChild(then);
    return box;
  }

  // The colour of each state a passage, a piece of evidence for it, or its
  // document's own check can be in. The words are the server's
  // (readmodel.ReadPassageVerification), and one with no colour here is grey.
  var checkTones = {
    Verified: "landed",
    Passed: "landed",
    "Partly met": "waiting",
    "Could not tell": "waiting",
    "Possible conflict": "waiting",
    "Not met": "wrong",
    Failed: "wrong",
    "Description found out of date": "wrong",
    "Not checked: a source could not be read": "wrong",
    "Not checked: a read was refused": "wrong"
  };

  function checkWord(words) {
    return pageWords.stateWord(words, checkTones[words] || "plain");
  }

  var verificationReads = 0;

  function showVerification(state, says) {
    document.getElementById("verification").setAttribute("data-state", state);
    text("verification-says", says);
    ["verification-state", "verification-entries", "verification-beside"].forEach(function (part) {
      clear(document.getElementById(part));
    });
  }

  // drawVerification reads and draws whether the passage has been checked.
  function drawVerification() {
    verificationReads += 1;
    var asked = verificationReads;
    var passage = panelFor;
    showVerification("loading", "Reading what is named as evidence for this passage, and what it came to.");
    readOf("/verification?passage=" + encodeURIComponent(passage.id || passage.address)).then(function (reading) {
      if (asked !== verificationReads) {
        return;
      }
      if (reading.commit !== shown.commit && !passage.id) {
        throw new Error("the document's text has changed since this page read it, and this passage has no identity to find it by in the new text");
      }
      listVerification(reading);
    }).catch(function (error) {
      if (asked === verificationReads) {
        showVerification("error", "Whether this passage has been checked could not be read: " + error.message + ". Opening this panel again asks again.");
      }
    });
  }

  function listVerification(reading) {
    if (!reading.agreed) {
      showVerification("empty", "This passage is not agreed. Evidence is named only for an agreed passage.");
      return;
    }
    showVerification("ready", reading.standing.says + notAllRead(reading.unread || []));
    var state = document.getElementById("verification-state");
    state.appendChild(document.createTextNode("This passage: "));
    state.appendChild(checkWord(reading.standing.state));
    var into = document.getElementById("verification-entries");
    reading.evidence.forEach(function (entry) {
      var item = checkedEntry("li", entry);
      if (entry.kind === "judgment") {
        item.appendChild(judgeControls(entry, reading.changed));
      }
      into.appendChild(item);
    });
    var beside = document.getElementById("verification-beside");
    function shownBeside(heading, entry) {
      var title = document.createElement("h3");
      title.textContent = heading;
      beside.appendChild(title);
      beside.appendChild(entry);
    }
    (reading.conflicts || []).forEach(function (conflict) {
      var entry = checkedEntry("div", { state: "Possible conflict", what: "With " + conflict.other, says: conflict.says + " It does not change the state above.", at: conflict.at });
      if (conflict.address) {
        var there = document.createElement("a");
        there.setAttribute("href", pageAddress.under(root, conflict.address));
        there.textContent = "Read the other passage in " + conflict.other;
        entry.appendChild(there);
      }
      shownBeside("A possible conflict", entry);
    });
    if (reading.description) {
      var described = checkedEntry("div", reading.description);
      described.appendChild(paragraph("view-line", "This checks the document's description and never counts toward the state above."));
      shownBeside("The document's own check", described);
    }
    if (reading.in_words) {
      shownBeside("Evidence given in words", paragraph("view-line", reading.in_words));
    }
  }

  // judgeControls are the owner's two judgments of one judgment entry. Each
  // opens a box for what the owner found, and nothing is recorded until that is
  // sent. changed is the revision whose wording the panel shows, which the server
  // holds the judgment to. Words begun are kept as a decision's are (halfWritten).
  function judgeControls(entry, changed) {
    var box = document.createElement("div");
    box.className = "waiting-decide";
    box.setAttribute("role", "group");
    box.setAttribute("aria-label", "Judge " + entry.name);
    var form = document.createElement("div");
    form.className = "waiting-form";
    form.hidden = true;
    var words = document.createElement("textarea");
    words.id = "judge-" + entry.name.replace(/[^a-zA-Z0-9-]/g, "-");
    words.rows = 2;
    var label = document.createElement("label");
    label.setAttribute("for", words.id);
    var key = "judge " + entry.name;
    var holds = true;
    words.addEventListener("input", function () { halfWritten[key] = { holds: holds, words: words.value }; });
    var said = paragraph("decide-outcome decide-refused", "");
    said.hidden = true;
    var send = actionButton("Record the judgment", function () {
      if (pageWords.isOff(send)) {
        return;
      }
      if (words.value.trim() === "") {
        said.hidden = true;
        document.getElementById("verification-kept").classList.remove("side-heard");
        text("verification-kept", "Nothing was recorded: say in your own words what you found.");
        words.focus();
        return;
      }
      box.querySelectorAll("button").forEach(function (button) { pageWords.turnOff(button, button === send ? "sending" : ""); });
      words.readOnly = true;
      said.hidden = true;
      sendJudgment({ document: id, entry: entry.name, changed: changed, holds: holds, words: words.value.trim() }, panelFor, key, function (why) {
        box.querySelectorAll("button").forEach(pageWords.turnOn);
        words.readOnly = false;
        said.textContent = why;
        said.hidden = false;
      });
    });
    function begin(does) {
      holds = does;
      label.textContent = "Why it " + (does ? "holds" : "does not hold") + ", in your own words";
      form.hidden = false;
    }
    [["It holds", true], ["It does not hold", false]].forEach(function (choice) {
      var button = box.appendChild(actionButton(choice[0], function () {
        if (pageWords.isOff(button)) {
          return;
        }
        begin(choice[1]);
        if (halfWritten[key]) {
          halfWritten[key].holds = holds;
        }
        words.focus();
      }));
    });
    if (halfWritten[key]) {
      words.value = halfWritten[key].words;
      begin(halfWritten[key].holds);
    }
    form.appendChild(label);
    form.appendChild(words);
    form.appendChild(send);
    box.appendChild(form);
    box.appendChild(said);
    return box;
  }

  // sendJudgment records one judgment, says what came of it, and reads the
  // passage's state again where it was recorded. Where it was not, notRecorded is
  // told why, to say it beside the button, and the panel's own line reads it out.
  function sendJudgment(judgment, passage, key, notRecorded) {
    function here() { return panelKind === "verification" && panelFor === passage; }
    var kept = document.getElementById("verification-kept");
    // Only read out: the button pressed says it (placeOutcome).
    kept.classList.add("side-heard");
    kept.textContent = "Sending…";
    pageWords.actOutcome(fetch(root + "api/acts/decide", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json", Authorization: "Bearer " + waitingToken },
      cache: "no-store",
      body: JSON.stringify({ judgment: judgment })
    })).then(function (outcome) {
      if (outcome.taken) {
        delete halfWritten[key];
      }
      if (!here()) {
        return;
      }
      if (outcome.taken) {
        drawVerification();
        kept.classList.remove("side-heard");
        text("verification-kept", "Done as " + outcome.taken.person + ": " + outcome.taken.done + ".");
        document.getElementById("verification-kept").focus({ preventScroll: true });
        return;
      }
      text("verification-kept", outcome.refused ? "Refused: " + outcome.refused :
        "It is not known whether this was recorded. Opening this panel again shows it if it was. " + outcome.notKnown);
      kept.classList.add("side-heard");
      notRecorded(kept.textContent);
    });
  }

  // checkedEntry is one result: its state, what it is about, what came of it,
  // and when, at which commit and where it was checked.
  function checkedEntry(tag, entry) {
    var item = document.createElement(tag);
    item.className = "view-entry";
    var state = paragraph("view-line", "");
    state.appendChild(checkWord(entry.state + (entry.reason ? ": " + entry.reason : "")));
    item.appendChild(state);
    item.appendChild(paragraph("view-title", (entry.name ? entry.name + ". " : "") + entry.what));
    item.appendChild(paragraph("view-line", entry.says));
    if (entry.at) {
      item.appendChild(paragraph("view-line", "Recorded " + pageWords.moment(entry.at) + ", " + pageWords.duration(Math.max(0, (Date.now() - Date.parse(entry.at)) / 1000)) + " ago" +
        (entry.of ? ", on " + entry.of : "") + (entry.commit ? ", at commit " + entry.commit.slice(0, 12) : "") + "."));
    }
    if (/^https:/.test(entry.url || "")) {
      var run = document.createElement("a");
      run.setAttribute("href", entry.url);
      run.textContent = "Open this check on the forge";
      item.appendChild(run);
    }
    return item;
  }

  // Escape hides the sidebar from inside it, and from its own button and edge.
  side.parentNode.addEventListener("keydown", function (event) {
    if (event.key === "Escape" && !side.hidden) {
      event.preventDefault();
      closePanel();
    }
  });

  // ---- the thread beside a passage, from her conversation ------------------
  //
  // What the owner asks about the selected passage goes to the Lead Product
  // Manager's conversation through the ask act, carrying the document, the
  // revision read here, the passage's address and the headings above it, and
  // any draft edit of it; it decides nothing. Her replies are read back from
  // her conversation (/api/passage-thread), oldest first and newest last, so
  // reopening the page shows the thread where it was. Her answer to one
  // message can take several turns, reading the repository or the tracker in
  // between, and each part is in the thread as soon as it is recorded. How far
  // each message of his has got, and whether an answer is still to come, is the
  // read model's to say (docs/designs/messages-sent-from-a-document-page.md,
  // sections 4 and 5), so both are still there after a reload. While an answer
  // is to come, the thread shows a moving indicator with words beside it, and
  // is read again every few seconds for as long as the sidebar holds it, shown
  // or hidden.

  var threadPoll = 0;
  var threadPollMs = 4000;
  // sending is the passages of messages sent from the thread's box that the
  // dashboard has not answered for yet. There can be several, since he can send
  // about one passage and go on to another before the first is answered.
  var sending = [];

  // isSending is whether a message about a passage is being sent. A newer text
  // taken meanwhile has passages of its own, so it is asked by which one it is.
  function isSending(passage) {
    return Boolean(passage) && sending.some(function (each) { return each === passage || passageKeptFor(each) === passage; });
  }

  // newsAgain is a failed ask for news of an open edit that he is asking
  // again, with its passage (putBack).
  var newsAgain = null;

  // showAnswering shows or hides the indicator under the thread, with its
  // words.
  function showAnswering(words) {
    var line = document.getElementById("thread-answering");
    text("thread-answering-says", words || "");
    line.hidden = !words;
  }

  // passageOfAct is what an ask about the passage carries of it.
  function passageOfAct(passage) {
    return {
      document: shown.id, title: shown.title, revision: revisionOf(shown),
      address: passage.address, identity: passage.id || undefined, heading: passage.heading, text: passage.text
    };
  }

  // notKnownIfSent says that an ask may or may not have reached the dashboard,
  // and where that shows.
  function notKnownIfSent(thread) {
    return "It is not known whether this was sent. " + thread + " shows it if it was.";
  }

  // postAsk sends one ask about a passage and answers what came of it: sent or
  // refused, with that in words, or neither where that is not known.
  function postAsk(body) {
    return pageWords.actOutcome(fetch(root + "api/acts/ask", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json", Authorization: "Bearer " + waitingToken },
      cache: "no-store",
      body: JSON.stringify(body)
    })).then(function (outcome) {
      if (outcome.taken) {
        return { sent: true, said: "Sent as " + outcome.taken.person + ": " + outcome.taken.done + "." };
      }
      return outcome.refused ? { refused: true, said: "Refused, so nothing was sent: " + outcome.refused } : {};
    });
  }

  // threadDrawn is the passage and the messages the thread's list was last
  // drawn from.
  var threadDrawn = "";

  // threadMessage is one message of the thread, read as a text message
  // exchange: his on the right with a rule down its right edge, hers on the
  // left with a rule down its left edge, each in its own colour
  // (dashboard.css, .thread-messages), and each opening with who said it, so
  // sent and received differ by side, by rule and in words where colour is
  // turned off.
  function threadMessage(message) {
    var item = document.createElement("li");
    item.setAttribute("data-from", message.from);
    var who = message.from === "you" ? "You" : "The Lead Product Manager";
    var what = { question: "asked", edit: "submitted an edit", reply: "replied" }[message.kind] || "said";
    item.appendChild(paragraph("thread-who", who + " " + what + ", " + pageWords.moment(message.at) +
      (message.from === "you" ? (message.revision ? ", about revision " + message.revision : ", about a revision the header did not record") : "")));
    if (message.by_address) {
      item.appendChild(paragraph("thread-said", "Sent before this passage had an identity, so it was found by the passage's heading and place at that revision, which may now point elsewhere."));
    }
    if (message.kind === "edit") {
      item.appendChild(paragraph("thread-said", "The passage as you would have it: " + message.text));
      if (message.change) {
        item.appendChild(paragraph("thread-said", "The change, in words: " + message.change));
      }
      item.appendChild(paragraph("thread-said", "What you mean by it: " + (message.meaning || "not said")));
      addStep(item, message);
      return item;
    }
    if (message.highlight) {
      item.appendChild(paragraph("thread-said thread-highlighted", "About the words you highlighted: “" + message.highlight + "”"));
    }
    item.appendChild(paragraph("thread-said", message.text));
    if (message.draft) {
      item.appendChild(paragraph("thread-said", "Sent with your draft edit: " + message.draft));
    }
    addStep(item, message);
    return item;
  }

  // addStep says how far one of his messages has got and since when and, for
  // one that failed, why, what to do next, and a button that puts its words
  // back. A message from before messages had steps says nothing.
  function addStep(item, message) {
    if (!message.step) {
      return;
    }
    var tone = pageWords.tone("step", message.step);
    var line = paragraph("thread-step", "");
    line.appendChild(pageWords.stateWord(pageWords.said("step", message.step), tone));
    line.appendChild(document.createTextNode((message.step === "on-its-way" || message.step === "being-answered" ? " since " : " ") + pageWords.moment(message.step_at)));
    item.appendChild(line);
    if (tone !== "wrong") {
      return;
    }
    if (message.step_reason) {
      item.appendChild(paragraph("thread-said", "Why: " + message.step_reason));
    }
    var whose = message.to ? "the " + message.to_title : "the Lead Product Manager";
    var reads = message.to ? "`yoyo agent chat " + message.to_agent + "` shows that" : "`yoyo chat` shows her";
    item.appendChild(paragraph("thread-said", {
      "not-sent": "This was not sent. Send it again when you are ready.",
      "not-known-if-sent": "It is not known whether this reached " + whose + "'s conversation. " + reads + " conversation. Send it again if it is not there.",
      "not-answered": "This reached the Lead Product Manager, and her answer did not finish. Send it again to ask her again."
    }[message.step]));
    var button = actionButton(message.to ? "Ask again from What became of its edits" :
      message.kind === "edit" ? "Put this edit back in the editor" : "Put these words back in the box", function () { putBack(message); });
    item.appendChild(button);
  }

  // putBack puts the words of a message that failed back where he wrote them,
  // for him to send: a question in the box, with the words it was about, and an
  // edit in the editor. It never replaces words already there, and sends
  // nothing. An ask that went to another role is asked again from its edit.
  function putBack(message) {
    var passage = panelFor;
    if (message.to) {
      newsAgain = { passage: passage, message: message };
      openPanel("outcome", null, { passage: passage });
      return;
    }
    if (message.kind === "edit") {
      putEditBack(passage, message);
      return;
    }
    var highlighted = message.highlight || "";
    var written = threadBox.value.trim();
    if ((written !== "" && written !== message.text) || (highlightAsked !== "" && highlightAsked !== highlighted) || (written !== "" && highlightAsked !== highlighted)) {
      text("thread-kept", written !== "" ? "Words are already in the box, so they were left as they are. Send them or clear the box, then press the button again." :
        "Other words you highlighted are already quoted above the box, so they were left as they are. Choose Ask about this from the passage's menu to drop them, then press the button again.");
    } else {
      threadBox.value = message.text;
      highlightAsked = highlighted;
      replacing = message.id;
      keepBox();
      drawReceives();
      text("thread-kept", "Your words are back in the box. Nothing is sent until you press Send.");
    }
    threadBox.focus({ preventScroll: true });
    boxInView();
  }

  function putEditBack(passage, message) {
    var written = editing && editing.passage === passage ? { text: editing.box.value, meaning: editing.meaning.value, before: passage.text } : draftFor(passage);
    var meaning = message.meaning || "";
    if (written && (written.text !== written.before || (written.meaning || "").trim() !== "") &&
        (written.text !== message.text || (written.meaning || "").trim() !== meaning)) {
      text("thread-kept", "You already have an edit of this passage that is not sent, so it was left as it is. Submit or cancel it, then press the button again. Suggest an edit, in the passage's menu, opens it.");
      return;
    }
    if (editing) {
      stopEdit();
    }
    if (window.innerWidth < 900) {
      sideBar.show(false, true);
    }
    if (formattedView.hidden) {
      setView("formatted", true);
    }
    select(passage, true);
    startEdit({ text: message.text, meaning: meaning, revision: revisionOf(shown), before: passage.text, replaces: message.id });
    var now = revisionOf(shown);
    editing.note.textContent = "Your edit is back in the editor. Nothing is sent until you submit it." +
      (String(message.revision || "") === String(now || "") ? "" : " It was written against " + revisionWords(message.revision) + ", and the change shown is against the text here, " + revisionWords(now) + ".");
  }

  // threadReads is how many readings of a thread are under way, threadAsked
  // counts those begun, so one overtaken by a later one is not drawn over it,
  // and threadSaid is the line above the thread as its last good reading gave
  // it.
  var threadReads = 0;
  var threadAsked = 0;
  var threadSaid = "";

  // sayThread says the line above the thread: what is given, or what was said
  // last, with Sending in its place until the dashboard answers for a message.
  function sayThread(words) {
    threadSaid = words === undefined ? threadSaid : words;
    text("thread-says", isSending(panelFor) ? "Sending…" : threadSaid);
  }

  // messageTaken says that the dashboard has a message, until the thread is
  // read again and shows it.
  function messageTaken() {
    sayThread("The dashboard has your message, and this thread is being read again.");
    showAnswering("Your message is on its way to the Lead Product Manager's conversation.");
  }

  // readThread reads one passage's thread and takes its marks from it, open or
  // not, unless a later reading of the same thread has begun since.
  function readThread(passage) {
    var reading = passage.threadReading = (passage.threadReading || 0) + 1;
    var byIdentity = passage.id ? "&identity=" + encodeURIComponent(passage.id) : "";
    threadReads += 1;
    return fetch(root + "api/passage-thread?document=" + encodeURIComponent(shown.id) + "&passage=" + encodeURIComponent(passage.address) + byIdentity, {
      headers: { Accept: "application/json", Authorization: "Bearer " + waitingToken },
      cache: "no-store"
    }).then(function (response) {
      return response.json().then(function (body) {
        if (!response.ok) {
          throw new Error((body && body.error) || (response.status + " " + response.statusText));
        }
        return body;
      }, function () {
        throw new Error(response.status + " " + response.statusText + ", and the answer was not JSON");
      });
    }).then(function (body) {
      threadReads -= 1;
      var messages = body.messages || [];
      if (reading === passage.threadReading) {
        var replies = messages.filter(function (message) { return message.from !== "you"; });
        var steps = messages.filter(function (message) { return message.step; });
        takeThread(passage, messages.length === 0 ? null : {
          messages: messages.length, replied_at: replies.length === 0 ? "" : replies[replies.length - 1].at,
          no_reply_yet: body.no_reply_yet, answer_on_its_way: body.answer_on_its_way, step: steps.length === 0 ? "" : steps[steps.length - 1].step
        }, body.unread);
        tellOfAnswers();
      }
      settle(passage, messages);
      settleEdit(passage, messages);
      passage.held = messages.map(messageKey);
      return body;
    }, function (error) {
      threadReads -= 1;
      throw error;
    });
  }

  // readMarks reads a thread for its marks alone. One that cannot be read
  // leaves them as they are, and is asked for again with the document.
  function readMarks(passage) {
    return readThread(passage).catch(function () {});
  }

  // drawThread reads the thread beside the passage the panel was opened for
  // and draws it, saying in words while it is read, when it could not be, and
  // when nothing has been said yet.
  function drawThread() {
    window.clearTimeout(threadPoll);
    if (document.hidden) {
      // Nothing is read while the tab is hidden; it is asked for again then.
      threadPoll = window.setTimeout(drawThread, threadPollMs);
      return;
    }
    var area = document.getElementById("thread");
    var list = document.getElementById("thread-messages");
    var passage = panelFor;
    drawReceives();
    if (!passage) {
      return;
    }
    if (isSending(passage)) {
      showAnswering("Sending your message to the Lead Product Manager…");
    } else if (area.getAttribute("data-for") !== passage.address) {
      showAnswering("");
    }
    if (!area.hasAttribute("data-state") || area.getAttribute("data-for") !== passage.address) {
      clear(list);
      area.setAttribute("data-state", "loading");
      threadSaid = "Reading the thread from the Lead Product Manager's conversation…";
    }
    area.setAttribute("data-for", passage.address);
    sayThread();
    threadAsked += 1;
    var asked = threadAsked;
    readThread(passage).then(function (thread) {
      if (panelFor !== passage || panelKind !== "thread" || asked !== threadAsked) {
        return;
      }
      var messages = thread.messages || [];
      // The thread is read again while it is open (keepUpToDate), so the
      // list is drawn again only when what it holds has changed, and a
      // reader scrolled back up it stays where he is until a message comes.
      var holds = passage.address + "\n" + JSON.stringify(messages);
      if (holds !== threadDrawn || list.children.length !== messages.length) {
        threadDrawn = holds;
        clear(list);
        messages.forEach(function (message) { list.appendChild(threadMessage(message)); });
        list.scrollTop = list.scrollHeight;
        if (document.activeElement === threadBox) {
          boxInView();
        }
      }
      area.setAttribute("data-state", messages.length === 0 ? "empty" : "ready");
      seeAnswers(passage, messages);
      var said = messages.length === 0
        ? "Nothing has been said about this passage yet. What you send here goes to the Lead Product Manager's conversation, and her answer appears here."
        : plural(messages.length, "message") + " about this passage, from the Lead Product Manager's conversation, newest last.";
      var answering = thread.waiting || messages.some(function (message) { return message.step === "being-answered"; });
      var hers = answering || messages.some(function (message) { return message.step === "on-its-way" && !message.to; });
      if (hers) {
        said += " Her answer to your last message is still to come; each part appears here as it arrives, and this thread is read again every 4 seconds while it is open.";
        threadPoll = window.setTimeout(drawThread, threadPollMs);
      }
      if (!isSending(passage)) {
        showAnswering(answering ? "The Lead Product Manager is answering. Each part of her answer appears above as it arrives." :
          hers ? "Your message is on its way to the Lead Product Manager's conversation." : "");
      }
      if ((thread.unread || []).length > 0) {
        said += " Not all of her conversation could be read: " + thread.unread.join("; ") + ".";
      }
      sayThread(said);
    }).catch(function (error) {
      if (panelFor !== passage || panelKind !== "thread" || asked !== threadAsked) {
        return;
      }
      var drawn = area.getAttribute("data-state");
      if (drawn === "ready" || drawn === "empty") {
        // The thread already drawn stays, and the line above it says the
        // latest reading failed. It is asked for again by itself.
        var good = threadSaid;
        sayThread(good + " The latest reading of this thread failed (" + error.message +
          "), so this is the thread as it was last read; the page asks again by itself.");
        threadSaid = good;
      } else {
        area.setAttribute("data-state", "error");
        sayThread("The thread could not be read: " + error.message + ". Closing it and opening it again asks again; `yoyo chat` shows her conversation too.");
      }
      // An answer still to come is asked after again.
      if (!document.getElementById("thread-answering").hidden) {
        threadPoll = window.setTimeout(drawThread, threadPollMs);
      }
    });
  }

  // boxInView keeps the message box wholly in the window once the thread
  // above it has been drawn and grown: on a narrow window by bringing the
  // panel's top to the top of the window, and on a wide one by scrolling the
  // panel itself.
  function boxInView() {
    function wholly() {
      var box = threadBox.getBoundingClientRect();
      var panel = side.getBoundingClientRect();
      return box.top >= Math.max(0, panel.top) && box.bottom <= Math.min(window.innerHeight, panel.bottom);
    }
    if (wholly()) {
      return;
    }
    if (window.innerWidth < 900) {
      panelIntoView();
    }
    if (!wholly()) {
      threadBox.scrollIntoView({ block: "nearest" });
    }
  }

  // drawReceives shows what the Lead Product Manager will receive with the
  // message: the document's title, its revision, the passage and its place,
  // and any draft edit of it.
  function drawReceives() {
    if (!panelFor) {
      return;
    }
    var said = ["Document: " + shown.title + " (" + shown.id + ")", "Revision: " + (revisionOf(shown) || "not recorded"),
      "Passage: " + panelFor.name, "Its address: " + panelFor.address].concat(panelFor.id ? ["Its identity: " + panelFor.id + ", which it keeps when it is reworded"] : [], ["Its text: " + panelFor.text]);
    var quoted = document.getElementById("thread-highlight");
    quoted.hidden = highlightAsked === "";
    text("thread-highlight-words", highlightAsked === "" ? "" : "“" + highlightAsked + "”");
    if (highlightAsked !== "") {
      said.push("The words you highlighted, from this passage on: " + highlightAsked);
    }
    if (editing && editing.passage === panelFor) {
      said.push("Your draft edit: " + editing.box.value);
    }
    said.push("Your message: " + threadBox.value);
    text("thread-receives", said.join("\n"));
  }

  threadBox.addEventListener("input", function () {
    if (threadBox.value.trim() === "") {
      replacing = "";
      text("thread-kept", "");
    }
    keepBox();
    drawReceives();
  });

  document.getElementById("thread-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var words = threadBox.value.trim();
    var passage = panelFor;
    if (words === "" || !passage || isSending(passage) || passage.checking) {
      return;
    }
    var kept = messageFor(passage);
    if (!kept || !kept.sent) {
      sendMessage(passage, words, null);
      return;
    }
    // The last one may have arrived after all. The thread is read first, which
    // shows it if it did, so sending again never puts it there twice.
    text("thread-kept", "Reading this thread first, to see whether your last message arrived…");
    // Until it is read, pressing Send again does nothing, so it is sent once.
    passage.checking = true;
    readThread(passage).finally(function () { passage.checking = false; }).then(function (thread) {
      if ((thread.unread || []).length > 0) {
        throw new Error("not all of her conversation could be read");
      }
      var now = messageFor(passage);
      if (threadFor === passage && threadBox.value.trim() === words) {
        sendMessage(passage, words, now && now.sent);
      } else if (panelFor === passage) {
        text("thread-kept", now ? "" : "Your last message had arrived, so it was not sent again.");
        drawThread();
      }
    }).catch(function (error) {
      if (threadFor === passage) {
        text("thread-kept", "Nothing was sent again, because it is not known whether your last message arrived: " + error.message +
          ". Try again in a moment, or clear the box and write it anew to send it anyway.");
      }
    });
  });

  // sendMessage sends what is in the message box about a passage. From the moment
  // he sends until the dashboard answers it is kept as not known to be sent, so a
  // page closed or reloaded meanwhile still has it. earlier is what was not known
  // of the same words before, which a refusal leaves as it was.
  function sendMessage(passage, words, earlier) {
    var body = { passage: passageOfAct(passage), question: words };
    if (editing && editing.passage === passage && editing.box.value.trim() !== passage.text) {
      body.passage.draft = editing.box.value.trim();
    }
    if (highlightAsked !== "") {
      body.passage.highlight = highlightAsked;
    }
    if (replacing !== "") {
      body.passage.replaces = replacing;
    }
    var sent = { words: words, highlight: highlightAsked, at: Date.now(), before: passage.held };
    text("thread-kept", "");
    // The indicator starts the moment he sends, not once her conversation
    // has the message.
    var sender = passage;
    sending.push(sender);
    keepBox({ sent: sent, said: undefined });
    sayThread();
    showAnswering("Sending your message to the Lead Product Manager…");
    postAsk(body).then(function (outcome) {
      sending.splice(sending.indexOf(sender), 1);
      // A newer text taken meanwhile has passages of its own.
      passage = passages.indexOf(passage) >= 0 ? passage : passageKeptFor(passage) || passage;
      var here = panelFor === passage && panelKind === "thread";
      var said = outcome.said || notKnownIfSent("This thread");
      if (outcome.refused && earlier) {
        said += " It is still not known whether an earlier sending of it arrived. This thread shows it if it did.";
      }
      // What came of it is said in its own thread alone. Where another is shown,
      // it is said when this one is next opened (openPanel).
      if (here) {
        text("thread-kept", said);
      }
      if (outcome.sent) {
        messageSent(passage, sent);
      } else if (messageFor(passage)) {
        keepMessage(passage, outcome.refused ? { sent: earlier || undefined, said: said } : { sent: sent });
      }
      if (!here) {
        readMarks(passage);
        readLater(waitingToken);
      } else {
        if (outcome.sent) {
          messageTaken();
        } else {
          sayThread(outcome.refused ? undefined : notKnownIfSent("This thread"));
          showAnswering("");
        }
        drawThread();
        if (!side.hidden) {
          threadBox.focus({ preventScroll: true });
        }
      }
    });
  }

  // The graph, centred on the selected passage. It is read from the documents'
  // own records at /api/passage-links (readmodel.ReadPassageLinks), one
  // centre at a time, so moving to a neighbour reads that neighbour's links.
  // The words for each link, its reason and each thing's name are the read
  // model's. Each link has a row of its own, its words in a column as wide as
  // the widest of them, between the columns of nodes and drawn after them; the
  // list under the drawing holds the same links for a keyboard or a screen
  // reader.
  var graph = null;
  var graphReads = 0;
  // graphStart is the key of the passage the graph was opened from, and
  // graphCentre of what it is centred on now.
  var graphStart = "";
  var graphCentre = "";
  // graphRows is how many links are shown before "Show all" is pressed.
  var graphRows = 10;
  var graphWhole = false;
  var graphFilter = document.getElementById("graph-filter");
  ["supports", "is part of", "constrains", "implements", "is checked by", "contradicts"].forEach(function (says) {
    var option = document.createElement("option");
    option.value = says;
    option.textContent = "only “" + says + "” links";
    graphFilter.appendChild(option);
  });
  graphFilter.addEventListener("change", function () {
    if (graph) {
      drawGraph();
    }
  });

  function openGraph() {
    graphStart = "passage:" + shown.id + "#" + panelFor.address;
    graphFilter.value = "";
    centreOn(graphStart, false);
  }

  // centreOn reads and draws the links of one thing. moved is set where the
  // owner moved there, whose button is redrawn, so the focus goes to the line
  // naming the new centre.
  function centreOn(key, moved) {
    graphReads += 1;
    var reading = graphReads;
    graphCentre = key;
    graph = null;
    graphWhole = false;
    showGraph("loading", "Reading what it connects to from the documents' records.");
    if (moved) {
      document.getElementById("graph-centre").focus({ preventScroll: true });
      side.scrollTop = 0;
    }
    fetch(root + "api/passage-links?at=" + encodeURIComponent(key), {
      headers: { Accept: "application/json", Authorization: "Bearer " + waitingToken },
      cache: "no-store"
    }).then(function (response) {
      if (response.status === 401) {
        tokenRefused(waitingToken);
      }
      return response.json().then(function (body) {
        if (!response.ok) {
          throw new Error((body && body.error) || (response.status + " " + response.statusText));
        }
        return body;
      });
    }).then(function (body) {
      if (reading === graphReads) {
        graph = body;
        drawGraph();
      }
    }).catch(function (error) {
      if (reading === graphReads) {
        showGraph("error", "What it connects to could not be read: " + error.message + ". Opening this panel again asks again.");
      }
    });
  }

  // showGraph empties the graph and says the state it is in.
  function showGraph(state, says) {
    document.getElementById("graph").setAttribute("data-state", state);
    text("graph-says", says);
    text("graph-centre", graph ? "Centred on " + graph.centre.name + "." : "");
    clear(document.getElementById("graph-drawing"));
    clear(document.getElementById("graph-list"));
    document.getElementById("graph-all").hidden = true;
    document.getElementById("graph-start").hidden = graphCentre === graphStart;
  }

  function drawGraph() {
    var matching = graph.links.filter(function (link) {
      return graphFilter.value === "" || link.says === graphFilter.value;
    });
    var links = graphWhole ? matching : matching.slice(0, graphRows);
    showGraph("ready", (matching.length === 0 ? "No link of this kind is recorded." :
      plural(matching.length, "link") + (links.length < matching.length ? ", the first " + links.length + " shown." : " shown.")) +
      (graph.unread > 0 ? " The text of " + plural(graph.unread, "document") + " could not be read, so links to or from " + (graph.unread === 1 ? "it" : "them") + " may be missing." : ""));
    var all = document.getElementById("graph-all");
    all.hidden = links.length === matching.length;
    all.textContent = "Show all " + matching.length + " links";
    var drawing = document.getElementById("graph-drawing");
    var list = document.getElementById("graph-list");
    function put(tag, className, words, row) {
      var box = document.createElement(tag);
      box.className = className;
      box.textContent = words;
      box.style.gridRow = row;
      drawing.appendChild(box);
      return box;
    }
    // The links start on the second row, with the centre reaching down beside
    // them. In a narrow panel the style puts the centre on the first row, above
    // them, however the panel came to be narrow (dashboard.css).
    var first = 2;
    put("p", "graph-node graph-here", graph.centre.name, first + " / span " + Math.max(links.length, 1));
    links.forEach(function (link, at) {
      var other = link.from.key === graph.centre.key ? link.to : link.from;
      var box = put("button", "graph-node graph-neighbour", other.name, String(first + at));
      box.type = "button";
      box.setAttribute("tabindex", "-1");
      box.addEventListener("click", function () { centreOn(other.key, true); });
    });
    links.forEach(function (link, at) {
      var words = put("p", "graph-label", link.from.key === graph.centre.key ? link.says + " →" : "← " + link.says, String(first + at));
      if (link.suggested) {
        var suggested = document.createElement("small");
        suggested.textContent = "(suggested)";
        words.appendChild(suggested);
      }
    });
    links.forEach(function (link) {
      var other = link.from.key === graph.centre.key ? link.to : link.from;
      var item = document.createElement("li");
      item.className = "graph-link";
      item.appendChild(document.createTextNode(link.from.name + " " + link.says + " " + link.to.name +
        (link.suggested ? " (a suggested link)" : "") + ". "));
      item.appendChild(paragraph("view-when", link.why));
      var move = document.createElement("button");
      move.type = "button";
      move.textContent = other.key === graphStart ? "Move to the passage it started from" : "Move to " + other.name;
      move.addEventListener("click", function () { centreOn(other.key, true); });
      item.appendChild(move);
      if (other.address) {
        var open = document.createElement("a");
        open.setAttribute("href", pageAddress.under(root, other.address));
        open.textContent = "Read it on its page";
        if (open.pathname === window.location.pathname) {
          // A passage of this document is behind the panel on a narrow window.
          open.addEventListener("click", closePanel);
        }
        item.appendChild(document.createTextNode(" "));
        item.appendChild(open);
      }
      list.appendChild(item);
    });
  }

  document.getElementById("graph-all").addEventListener("click", function () {
    graphWhole = true;
    drawGraph();
    document.getElementById("graph-centre").focus({ preventScroll: true });
  });

  document.getElementById("graph-start").addEventListener("click", function () {
    centreOn(graphStart, true);
  });

  // Editing in place: the selected passage becomes an editor where it stands,
  // with the text around it left on the page. Below the editor are the change
  // in words, what the owner means by it, what it would affect as far as it
  // is known, and who decides it. Submitting sends the edit to the Lead
  // Product Manager's conversation as the owner's own message, through the
  // ask act; nothing on the page writes a document. The draft is kept in this
  // browser as it is written, with the revision and the passage's text it was
  // written against, so one whose document has moved on since is offered for
  // comparing, reconciling or cancelling rather than lost.

  // whoDecides is who decides an edit, by what it changes (section 3 of the
  // design), said before it is submitted.
  var whoDecides = [
    "A change to what the goals admit or refuse is yours: you are asked one question for each decision, with an offer to talk it through first.",
    "A rewording that changes no meaning is the Lead Product Manager's to make, and she reports it to you afterwards.",
    "A change of meaning in a document another role owns is that owner's to approve, and is reported to you afterwards."
  ];

  // Each edit kept is a record of its own: the passage's identity, address and
  // text as it was written against (before), the revision, the words, what is
  // meant, and what it replaces; and sent, where it was submitted and what came of
  // it is not known: the words and meaning as they were sent, when, and the
  // messages the thread held before (settleEdit). said is why the last submitting
  // of it was refused, for when it is next opened. unkept holds the ones the
  // browser refuses to store.
  var draftPrefix = "yoyo-document-draft:";
  var unkept = {};

  // isEdit is whether a record holds an edit: one that was not sent, changes
  // nothing and says nothing of what is meant is none.
  function isEdit(draft) {
    return Boolean(draft.sent) || draft.meaning.trim() !== "" || oneLine(draft.text) !== draft.before;
  }

  // editsKept is the edits this browser keeps of this document. A record that
  // holds no edit is passed over.
  function editsKept() {
    var suffix = ":" + id;
    var all = Object.assign({}, unkept);
    try {
      for (var i = 0; i < window.localStorage.length; i += 1) {
        var key = window.localStorage.key(i);
        if (key && key.indexOf(draftPrefix) === 0 && key.slice(-suffix.length) === suffix) {
          all[key.slice(draftPrefix.length, key.length - suffix.length)] = window.localStorage.getItem(key);
        }
      }
    } catch (error) {
      // What could be read is what there is.
    }
    return Object.keys(all).map(function (key) {
      try {
        var draft = JSON.parse(all[key]);
        return draft && typeof draft.text === "string" ? Object.assign({ before: "", meaning: "", address: key }, draft, { key: key }) : null;
      } catch (error) {
        return null;
      }
    }).filter(function (draft) { return draft && isEdit(draft); });
  }

  // passageOfDraft is the passage a kept edit is of in the text shown: found as a
  // kept message's is, and otherwise the one at its place, whose words have been
  // changed since, unless their identities say it is another.
  function passageOfDraft(draft) {
    var found = passageKeptFor({ id: draft.id, address: draft.address, text: draft.before });
    var there = found || passageAt(draft.address);
    return !found && there && draft.id && there.id ? null : there;
  }

  // draftFor is the edit of a passage this browser keeps and the reader has not
  // submitted, or null.
  function draftFor(passage) {
    return editsKept().filter(function (draft) {
      return passageOfDraft(draft) === passage;
    })[0] || null;
  }

  function oneLine(words) {
    return words.replace(/\s+/g, " ").trim();
  }

  // keepDraft keeps what is changed of a passage's edit. A new one takes a
  // record no other passage's edit is in, and one that is left holding no edit
  // is forgotten.
  function keepDraft(passage, changed) {
    var old = draftFor(passage);
    var key = old ? old.key : passage.address;
    var taken = old ? [] : editsKept().filter(function (draft) { return passageOfDraft(draft) !== passage; }).map(function (draft) { return draft.key; });
    while (taken.indexOf(key) >= 0) {
      key += "~";
    }
    var draft = Object.assign({ id: passage.id || undefined, address: passage.address, before: passage.text, revision: revisionOf(shown),
      text: passage.text, meaning: "" }, old || {}, changed);
    if (!isEdit(draft)) {
      forgetDraft({ key: key });
      return;
    }
    delete draft.key;
    var words = JSON.stringify(draft);
    keep("draft:" + key, words);
    if (stored("draft:" + key) === words) {
      delete unkept[key];
    } else {
      unkept[key] = words;
    }
    drawEditMark(passage);
  }

  // forgetDraft forgets one kept edit, and takes its passage's mark away.
  function forgetDraft(draft) {
    if (!draft) {
      return;
    }
    delete unkept[draft.key];
    try {
      window.localStorage.removeItem(draftPrefix + draft.key + ":" + id);
    } catch (error) {
      // Nothing to forget where nothing could be kept.
    }
    drawEditMarks();
  }

  // submitting is the passages of edits submitted that the dashboard has not
  // answered for yet, as sending is of messages.
  var submitting = [];

  function isSubmitting(passage) {
    return submitting.some(function (each) { return each === passage || passageKeptFor(each) === passage; });
  }

  // submitEdit submits one edit. From then until the dashboard answers it is kept
  // as not known to be sent, so a page closed meanwhile still has it. What came
  // of it is said in its editor where that is still open, and otherwise beside
  // the sidebar's button. earlier is what was not known of a sending before this,
  // which a refusal leaves as it was.
  function submitEdit(passage, words, meaning, replaces, earlier) {
    var body = { passage: passageOfAct(passage) };
    body.passage.edit = words;
    body.passage.change = changeInWords(passage.text, words);
    body.passage.meaning = meaning;
    if (replaces) {
      body.passage.replaces = replaces;
    }
    var sent = { words: words, meaning: meaning, at: Date.now(), before: passage.held };
    var sender = passage;
    submitting.push(sender);
    keepDraft(passage, { sent: sent, said: undefined });
    tellEdit(passage, "");
    editorSays(passage, "Sending…");
    postAsk(body).then(function (outcome) {
      submitting.splice(submitting.indexOf(sender), 1);
      // A newer text taken meanwhile has passages of its own.
      passage = passages.indexOf(passage) >= 0 ? passage : passageKeptFor(passage) || passage;
      var here = selected === passage;
      if (outcome.sent) {
        var left = editSent(passage, sent);
        if (here && !left) {
          stopEdit();
          openPanel("thread");
          messageTaken();
          text("thread-kept", outcome.said);
          return;
        }
        var more = left ? " What you have written since is kept in this browser, and is not submitted." : "";
        if (!editorSays(passage, outcome.said + more)) {
          tellEdit(passage, "Your edit of " + called(passage) + " was submitted. " + outcome.said + more);
        }
        readMarks(passage);
        return;
      }
      var said = (outcome.said || notKnownIfSent("The passage's thread, which Ask about this edit opens,")).replace(/([^.!?])$/, "$1.");
      if (outcome.refused && earlier) {
        said += " It is still not known whether an earlier sending of it arrived. The passage's thread shows it if it did.";
      }
      var kept = draftFor(passage);
      if (kept) {
        keepDraft(passage, outcome.refused ? { sent: earlier || undefined, said: said } : { sent: sent });
        // Words put back as they were while it was being sent leave none.
        kept = draftFor(passage);
      }
      if (!editorSays(passage, said + (kept ? " Your draft is kept in this browser." : ""))) {
        tellEdit(passage, (outcome.refused ? "Your edit of " + called(passage) + " was not submitted. " + said :
          "It is not known whether your edit of " + called(passage) + " was submitted. The passage's thread shows it if it was.") +
          (kept ? " Your words are kept with the passage." : ""));
      }
      if (!outcome.refused) {
        if (panelFor === passage && panelKind === "thread") {
          drawThread();
        } else {
          readMarks(passage);
        }
      }
    });
  }

  // readingFirst is said while the thread is read before an edit is sent again.
  var readingFirst = "Reading the passage's thread first, to see whether your edit arrived…";

  // editorSays says something under a passage's editor, whose button is off
  // while the edit is being sent, and answers whether that editor is open.
  function editorSays(passage, words) {
    if (!editing || editing.passage !== passage) {
      return false;
    }
    if (isSubmitting(passage) || passage.checkingEdit) {
      pageWords.turnOff(editing.submit, "sending");
    } else {
      pageWords.turnOn(editing.submit);
    }
    editing.note.textContent = words;
    return true;
  }

  // editSent forgets an edit that has been submitted, and answers whether words
  // written since are left, which stay as an edit of their own.
  function editSent(passage, sent) {
    var kept = draftFor(passage);
    if (!kept) {
      return false;
    }
    if (editing && editing.passage === passage) {
      editing.replaces = "";
    }
    if (oneLine(kept.text) === sent.words && kept.meaning.trim() === sent.meaning) {
      forgetDraft(kept);
      return false;
    }
    keepDraft(passage, { sent: undefined, said: undefined, replaces: undefined });
    return draftFor(passage) !== null;
  }

  // settleEdit looks in a thread just read for the edit whose sending was not
  // known, by the rule settle has for a message.
  function settleEdit(passage, messages) {
    var kept = draftFor(passage);
    if (!kept || !kept.sent || isSubmitting(passage)) {
      return;
    }
    var sent = kept.sent;
    var arrived = messages.some(function (message) {
      return message.from === "you" && message.kind === "edit" &&
        (sent.before ? sent.before.indexOf(messageKey(message)) < 0 : Date.parse(message.accepted_at || message.at) >= sent.at) &&
        sameWords(message.text, sent.words) && sameWords(message.meaning || "", sent.meaning);
    });
    if (!arrived) {
      return;
    }
    var left = editSent(passage, sent);
    if (!left && editing && editing.passage === passage) {
      stopEdit(true);
    }
    var more = left ? " What you have written since is kept in this browser, and is not submitted." : "";
    if (!editorSays(passage, "Your edit had arrived, and is in the passage's thread." + more)) {
      tellEdit(passage, "Your edit of " + called(passage) + " was submitted, and is in the passage's thread." + more);
    }
  }

  // told is what the page says of edits whose editor was no longer open, the
  // latest for each passage. Each line leads to its passage, and goes once it has,
  // or once it is closed.
  var told = [];

  // called names a passage by its heading and its first words.
  function called(passage) {
    return "the passage " + (passage.under ? "under “" + passage.under + "”" : "before the first heading") + ", “" + firstWords(passage.text) + "”,";
  }

  function tellEdit(passage, words) {
    var before = told.length;
    told = told.filter(function (each) { return each.address !== passage.address; });
    if (words) {
      told.push({ id: passage.id, address: passage.address, text: passage.text, words: words });
    }
    if (words || told.length !== before) {
      drawTold();
    }
  }

  function drawTold() {
    var box = document.getElementById("side-edits");
    clear(box);
    told.forEach(function (each) {
      var line = document.createElement("div");
      line.className = "reading-notice side-edit";
      line.appendChild(paragraph("side-edit-says", each.words));
      function drop() {
        told = told.filter(function (one) { return one !== each; });
        drawTold();
      }
      line.appendChild(actionButton("Go to the passage", function () {
        var passage = passageKeptFor(each) || passageAt(each.address);
        drop();
        if (window.innerWidth < 900) {
          sideBar.show(false, true);
        }
        if (formattedView.hidden) {
          setView("formatted", true);
        }
        if (passage) {
          select(passage);
          follow();
          toPassage(passage);
        }
      }));
      line.appendChild(actionButton("Close", function () {
        drop();
        sideSwitch.focus({ preventScroll: true });
      }));
      box.appendChild(line);
    });
  }

  // movedOn reports a kept draft written against another revision, or
  // against other words at this passage's place.
  function movedOn(draft, passage) {
    return draft.revision !== revisionOf(shown) || draft.before !== passage.text;
  }

  // revisionWords names a revision in words, or says the header recorded none.
  function revisionWords(revision) {
    return revision ? "revision " + revision : "a revision its header did not record";
  }

  function editorButton(words, then) {
    var button = document.createElement("button");
    button.type = "button";
    button.textContent = words;
    button.addEventListener("click", then);
    return button;
  }

  // startEdit opens the editor on the selected passage, with the draft given,
  // as an edit that failed and is put back is (putEditBack), or else the one
  // this browser keeps. words is the part of the passage highlighted, selected in
  // the editor where no edit was begun.
  function startEdit(given, words) {
    if (editing) {
      editing.box.focus();
      return;
    }
    var passage = selected;
    var kept = given || draftFor(passage);
    var editor = document.createElement(passage.element.tagName === "LI" ? "li" : "div");
    editor.className = "passage-editor";
    var label = document.createElement("label");
    label.textContent = "Your edit of " + passage.name;
    var box = document.createElement("textarea");
    box.rows = 4;
    box.value = passage.text;
    label.appendChild(box);
    var change = document.createElement("p");
    change.className = "editor-change";
    var meaningLabel = document.createElement("label");
    meaningLabel.textContent = "What you mean by it";
    var meaning = document.createElement("textarea");
    meaning.rows = 2;
    meaningLabel.appendChild(meaning);
    var parts = document.createElement("div");
    parts.className = "editor-parts";
    parts.appendChild(label);
    parts.appendChild(change);
    parts.appendChild(meaningLabel);
    var changing = document.createElement("h4");
    changing.textContent = changingHead;
    parts.appendChild(changing);
    var changes = document.createElement("div");
    changes.className = "editor-changing";
    changes.appendChild(paragraph("editor-line", "Reading whether a change to this passage is already waiting."));
    parts.appendChild(changes);
    var affects = document.createElement("h4");
    affects.textContent = "What it would affect, as it is known";
    parts.appendChild(affects);
    var affected = document.createElement("div");
    affected.className = "editor-affects";
    parts.appendChild(affected);
    drawAffects(affected, passage, function (impact) { drawChanging(changing, changes, impact); });
    parts.appendChild(paragraph("editor-line", "Which of these changes need your answer before work starts is judged after you submit the edit, by the role that writes it into the document."));
    var decides = document.createElement("h4");
    decides.textContent = "Who decides it";
    parts.appendChild(decides);
    var list = document.createElement("ul");
    whoDecides.forEach(function (words) {
      var item = document.createElement("li");
      item.textContent = words;
      list.appendChild(item);
    });
    parts.appendChild(list);
    parts.appendChild(paragraph("editor-line", "Submitting sends the edit to the Lead Product Manager's conversation as your own message, as `yoyo chat` would. " +
      "Nothing here writes the document: she writes the revision where it is hers, or proposes it to the role that owns it, so the usual approval decides it."));
    var note = document.createElement("p");
    note.className = "note";
    note.setAttribute("role", "status");
    var buttons = document.createElement("div");
    buttons.className = "editor-buttons";
    var submit = editorButton("Submit the edit", function () {
      if (pageWords.isOff(submit)) {
        return;
      }
      var words = oneLine(box.value);
      if (words === "" || words === passage.text) {
        note.textContent = "Nothing is changed yet, so there is nothing to submit.";
        return;
      }
      saveDraft();
      var meant = meaning.value.trim();
      if (!draftFor(passage).sent) {
        submitEdit(passage, words, meant, editing.replaces, null);
        return;
      }
      // The last one may have arrived after all, so the thread is read first, as
      // it is for a message, and the edit is never put there twice.
      passage.checkingEdit = true;
      editorSays(passage, readingFirst);
      readThread(passage).finally(function () {
        passage.checkingEdit = false;
        if (editing && editing.passage === passage) {
          editorSays(passage, editing.note.textContent);
        }
      }).then(function (thread) {
        if ((thread.unread || []).length > 0) {
          throw new Error("not all of her conversation could be read");
        }
        // The reader may have gone to another passage since, or closed the editor.
        passage = passages.indexOf(passage) >= 0 ? passage : passageKeptFor(passage) || passage;
        var now = draftFor(passage);
        if (now && now.sent && oneLine(now.text) === words && now.meaning.trim() === meant) {
          submitEdit(passage, words, meant, now.replaces, now.sent);
        } else if (now && now.sent) {
          notSentAgain("your words have changed since you submitted them. Submit the edit sends them as they are now.");
        }
      }).catch(function (error) {
        notSentAgain("it is not known whether your edit arrived: " + error.message + ". Try again in a moment.");
      });
      function notSentAgain(why) {
        // An edit cancelled meanwhile has nothing left to say.
        if (draftFor(passage) && !editorSays(passage, "Nothing was sent again, because " + why)) {
          tellEdit(passage, "Your edit of " + called(passage) + " was not sent again, because " + why + " Your words are kept with the passage.");
        }
      }
    });
    submit.className = "main-button";
    buttons.appendChild(submit);
    buttons.appendChild(editorButton("Ask about this edit", function () { openPanel("thread"); }));
    buttons.appendChild(editorButton("Cancel the edit", function () {
      forgetDraft(draftFor(passage));
      stopEdit();
    }));
    parts.appendChild(buttons);
    editor.appendChild(parts);
    editor.appendChild(note);

    function drawChange() {
      change.textContent = "The change, in words: " + changeInWords(passage.text, box.value);
    }
    function saveDraft() {
      drawChange();
      keepDraft(passage, { id: passage.id || undefined, address: passage.address, before: passage.text, revision: revisionOf(shown),
        text: box.value, meaning: meaning.value, replaces: editing.replaces || undefined });
      drawReceives();
    }
    box.addEventListener("input", saveDraft);
    meaning.addEventListener("input", saveDraft);
    editor.addEventListener("keydown", function (event) {
      if (event.key === "Escape") {
        event.preventDefault();
        stopEdit();
      }
    });

    var focus = box;
    if (kept && !movedOn(kept, passage)) {
      box.value = kept.text;
      meaning.value = kept.meaning || "";
      note.textContent = "Your draft, kept in this browser, is back where you left it.";
    } else if (kept) {
      // The document has moved on since the draft was written: compare it,
      // reconcile it with the new text, or cancel it.
      parts.hidden = true;
      var moved = document.createElement("div");
      moved.className = "editor-moved";
      moved.setAttribute("role", "group");
      moved.setAttribute("aria-label", "Your draft, written against an earlier text");
      moved.appendChild(paragraph("editor-line", "You have a draft of this passage kept in this browser, written against " +
        revisionWords(kept.revision) + ". The document now holds " + revisionWords(revisionOf(shown)) +
        (kept.before === passage.text ? ", and this passage reads the same." : ", and this passage reads differently.")));
      var compared = document.createElement("div");
      compared.className = "editor-compare";
      compared.hidden = true;
      compared.appendChild(paragraph("editor-line", "When you wrote your draft, it read: " + kept.before));
      compared.appendChild(paragraph("editor-line", "It reads now: " + passage.text));
      compared.appendChild(paragraph("editor-line", "Since then: " + changeInWords(kept.before, passage.text)));
      compared.appendChild(paragraph("editor-line", "Your draft: " + kept.text));
      compared.appendChild(paragraph("editor-line", "What you meant by it: " + (kept.meaning || "not said")));
      var choices = document.createElement("div");
      choices.className = "editor-buttons";
      var compare = editorButton("Compare it with the new text", function () {
        compared.hidden = false;
        compare.setAttribute("aria-expanded", "true");
      });
      compare.setAttribute("aria-expanded", "false");
      choices.appendChild(compare);
      choices.appendChild(editorButton("Reconcile it with the new text", function () {
        editor.removeChild(moved);
        parts.hidden = false;
        box.value = kept.text;
        meaning.value = kept.meaning || "";
        saveDraft();
        note.textContent = "Your draft is now an edit of the text as it reads now; the change below is against that.";
        box.focus();
      }));
      choices.appendChild(editorButton("Cancel the draft", function () {
        forgetDraft(kept);
        stopEdit();
      }));
      moved.appendChild(choices);
      moved.appendChild(compared);
      editor.insertBefore(moved, parts);
      focus = compare;
    }
    drawChange();
    passage.element.hidden = true;
    passage.element.parentNode.insertBefore(editor, passage.element.nextSibling);
    // replaces is the failed message this edit is sent in place of.
    editing = { passage: passage, editor: editor, box: box, meaning: meaning, note: note, submit: submit, replaces: (kept && kept.replaces) || "" };
    if (given) {
      saveDraft();
      keepDraft(passage, { sent: undefined, said: undefined });
    } else if (kept && isSubmitting(passage)) {
      editorSays(passage, "Sending…");
    } else if (kept && passage.checkingEdit) {
      editorSays(passage, readingFirst);
    } else if (kept && (kept.said || kept.sent)) {
      note.textContent = (kept.said || notKnownIfSent("The passage's thread, which Ask about this edit opens,")) + " Your draft is kept in this browser.";
    }
    focus.focus();
    if (words && !kept) {
      box.setSelectionRange(words.from, words.to);
    }
  }

  // stopEdit closes the editor, whose passage gets the keyboard unless quietly
  // says to leave it where it is.
  function stopEdit(quietly) {
    if (!editing) {
      return;
    }
    var passage = editing.passage;
    editing.editor.parentNode.removeChild(editing.editor);
    passage.element.hidden = false;
    editing = null;
    if (!quietly) {
      passage.element.focus();
    }
  }

  // keptDrafts says, as the page opens, which drafts this browser keeps for
  // this document whose document has moved on since they were written, with a
  // way to open each where its passage still is, or cancel it where it is not,
  // and which words not sent are about a passage no longer here.
  function keptDrafts() {
    var box = document.getElementById("document-drafts");
    clear(box);
    editsKept().forEach(function (draft) {
      var passage = passageOfDraft(draft);
      if (passage && !movedOn(draft, passage)) {
        return;
      }
      var line = document.createElement("li");
      line.appendChild(document.createTextNode("Your draft edit of “" + firstWords(draft.before || "") + "”, kept in this browser, was written against " +
        revisionWords(draft.revision) + "; this document now holds " + revisionWords(revisionOf(shown)) + ". "));
      if (passage) {
        line.appendChild(editorButton("Open it to compare, reconcile or cancel it", function () {
          select(passage);
          follow();
          startEdit();
          keptDrafts();
        }));
      } else {
        line.appendChild(document.createTextNode("No passage is at its place any more. "));
        line.appendChild(editorButton("Cancel that draft", function () {
          forgetDraft(draft);
          keptDrafts();
        }));
      }
      box.appendChild(line);
    });
    // Without the formatted view there is no passage to look for.
    messagesKept().filter(function (message) { return formatted && !passageKeptFor(message); }).forEach(function (message) {
      var line = document.createElement("li");
      line.appendChild(document.createTextNode("You wrote “" + message.words + "” about “" + firstWords(message.text) + "”, and " +
        (message.sent ? "it is not known whether it was sent. " : "did not send it. ") +
        "It is kept in this browser, but no passage here has that identity or reads that way any more. "));
      line.appendChild(editorButton("Clear these words", function () {
        keepMessages(messagesKept().filter(function (each) { return JSON.stringify(each) !== JSON.stringify(message); }));
        keptDrafts();
      }));
      box.appendChild(line);
    });
    box.hidden = box.children.length === 0;
  }

  // changeInWords says what an edit takes out and puts in, by the words
  // between what the two texts share at their start and at their end.
  function changeInWords(before, after) {
    var a = before.split(/\s+/).filter(Boolean);
    var b = after.split(/\s+/).filter(Boolean);
    var start = 0;
    while (start < a.length && start < b.length && a[start] === b[start]) {
      start += 1;
    }
    var end = 0;
    while (end < a.length - start && end < b.length - start && a[a.length - 1 - end] === b[b.length - 1 - end]) {
      end += 1;
    }
    var removed = a.slice(start, a.length - end).join(" ");
    var added = b.slice(start, b.length - end).join(" ");
    if (removed === "" && added === "") {
      return "nothing is changed yet.";
    }
    if (removed === "") {
      return "it adds “" + added + "”.";
    }
    if (added === "") {
      return "it takes out “" + removed + "”.";
    }
    return "it takes out “" + removed + "” and puts “" + added + "” in its place.";
  }

  // ---- keeping the page up to date while it is open ------------------------
  //
  // Once a document is shown, the page reads again by itself, with no reload:
  // every liveMs, what waits on the owner, so the count on its button and an
  // open list are current, and the thread the sidebar holds, shown or hidden;
  // and every documentEvery of those, or each of them while an answer about any
  // passage is on its way, the document and the tree. While an answer is awaited the thread has its own, shorter, timer (threadPollMs)
  // and is left to it. A later reading of the same text takes its marks,
  // Agreed, identities and rewording, onto the passages in place, and its
  // stage and check above the text. A later reading whose text differs moves
  // nothing: a notice says the document has changed on the main branch and
  // offers the new text, and the page goes on showing the text he is reading
  // until he takes it. A reading that fails leaves what is shown and says so
  // beside it. Nothing is read while the tab is hidden.

  var liveMs = 10000;
  var documentEvery = 3;
  var liveTimer = 0;
  var liveTicks = 0;
  // tree is the Design Documents reading the text was drawn with, and newer
  // a later reading of this document whose text differs from the one shown.
  var tree = {};
  var newer = null;
  // setAside is a newer text the owner chose to keep reading past; the notice
  // comes back only for a text newer again, and a reload shows the newest.
  var setAside = null;
  // refused is set once the dashboard no longer accepts this page's token.
  var refused = false;
  var notices = document.getElementById("document-notices");
  var moved = document.getElementById("document-moved");
  var behind = document.getElementById("document-behind");
  var newToken = document.getElementById("document-new-token");

  function keepUpToDate() {
    window.clearTimeout(liveTimer);
    liveTimer = window.setTimeout(liveTick, liveMs);
  }

  function liveTick() {
    if (refused && token() !== "" && token() !== waitingToken) {
      // The new token was entered in another tab, so this page goes on with it.
      waitingToken = token();
      refused = false;
      notice(behind, "");
    }
    if (document.hidden || refused || page.getAttribute("data-state") !== "ready") {
      keepUpToDate();
      return;
    }
    liveTicks += 1;
    readWaiting(waitingToken, true);
    readWork(waitingToken);
    if (panelFor && panelKind === "thread" &&
        threadReads === 0 && document.getElementById("thread-answering").hidden) {
      drawThread();
    }
    var reads = liveTicks % documentEvery === 0 || passages.some(function (passage) { return passage.answering; }) ? readLater(waitingToken) : Promise.resolve();
    reads.then(keepUpToDate, keepUpToDate);
  }

  // notice shows a notice with its words, or hides it where there are none.
  // With a panel open on a narrow window the notices take room above the
  // panel, so the panel is scrolled by as much as it moved, and what is being
  // read or written stays where it is. Where the panel holds too little to be
  // scrolled that far, it is given the room it lacks at its foot
  // (--notice-room, dashboard.css).
  function notice(line, words) {
    if (line.hidden ? words === "" : line.firstElementChild.textContent === words) {
      return;
    }
    var top = side.getBoundingClientRect().top;
    var scrolled = side.scrollTop;
    line.firstElementChild.textContent = words;
    line.hidden = words === "";
    if (side.hidden) {
      return;
    }
    scrolled += side.getBoundingClientRect().top - top;
    // With as much room as the panel is tall, its content's own height can be
    // told however little it holds.
    var tall = side.clientHeight;
    reader.style.setProperty("--notice-room", tall + "px");
    var lacks = scrolled + tall - (side.scrollHeight - tall);
    reader.style.setProperty("--notice-room", (scrolled > 0 ? Math.max(0, Math.ceil(lacks)) : 0) + "px");
    side.scrollTop = scrolled;
  }

  // tokenRefused says the page has stopped keeping itself up to date, because
  // the dashboard refused its token, as one started again with a new token
  // does, and offers to take the new one.
  function tokenRefused(used) {
    if (used !== waitingToken || page.getAttribute("data-state") !== "ready") {
      return;
    }
    refused = true;
    newToken.hidden = false;
    notice(behind, "The dashboard no longer accepts the token this page holds, as when it has been started again with a new one, so this page has stopped updating itself. What it shows is what it last read.");
  }

  // readLater reads the document and the tree again. One that cannot be read
  // leaves what is shown and says that a change to the text would not be
  // seen, until a reading succeeds.
  function readLater(current) {
    var against = shown;
    var later = fetch(root + "api/documents/" + encodeURIComponent(id), {
      headers: { Accept: "application/json", Authorization: "Bearer " + current },
      cache: "no-store"
    }).then(function (response) {
      if (response.status === 401) {
        tokenRefused(current);
      }
      return response.json().then(function (body) {
        if (!response.ok) {
          throw new Error((body && body.error) || (response.status + " " + response.statusText));
        }
        return body;
      }, function () {
        throw new Error(response.status + " " + response.statusText + ", and the answer was not JSON");
      });
    });
    return Promise.all([later, readTree(current)]).then(function (both) {
      var reading = both[0];
      if (shown !== against || refused) {
        return;
      }
      notice(behind, "");
      var documents = both[1].problem ? tree : both[1];
      marksProblem = documents.marks_problem || "";
      if (reading.text !== shown.text) {
        newer = { reading: reading, documents: documents };
        if (reading.text !== setAside) {
          sayMoved(reading);
        }
        sayOutOfDate();
        readWords();
        return takeThreadsByIdentity(reading);
      }
      newer = null;
      setAside = null;
      notice(moved, "");
      tree = documents;
      filter.read();
      drawHeader(reading);
      drawStanding(reading, tree);
      remarkPassages(reading);
      readWords();
      if (revisionOf(reading) !== revisionOf(against)) {
        keptDrafts();
      }
    }).catch(function (error) {
      if (shown === against && !refused) {
        newToken.hidden = true;
        notice(behind, "The latest reading of this document failed (" + error.message +
          "), so a change to its text would not show here yet. The page asks again by itself.");
      }
    });
  }

  // sayMoved says, in words, that the document's text has changed on the main
  // branch since the text shown was read, and offers the new one.
  function sayMoved(reading) {
    var revision = revisionOf(reading);
    notice(moved, "This document has changed on the main branch since this page read it: the target branch now holds " +
      (revision ? "revision " + revision : "a newer text") + ", at commit " + String(reading.commit).slice(0, 12) +
      ". What you are reading has not moved and stays as it is until you choose to see the new text.");
  }

  // letGo closes what is open beside the text and forgets the selected
  // passage, before another reading's text takes its place. A draft edit is
  // kept in this browser and offered against the new text, as any draft is.
  function letGo(taken) {
    closeMenu(false);
    window.clearTimeout(threadPoll);
    emptyBox();
    sideBar.show(false, taken && !side.hidden);
    panelKind = "";
    stopEdit();
    dropHighlight();
    window.clearTimeout(clickWaits);
    if (actions && actions.parentNode) {
      actions.parentNode.removeChild(actions);
    }
    actions = null;
    selected = null;
    lastAt = null;
    panelFor = null;
    returned.hidden = true;
    newer = null;
    setAside = null;
    refused = false;
    notice(moved, "");
    notice(behind, "");
  }

  // takeNewText shows the newer text and puts the owner back on the passage
  // he had selected, by its identity where it has one and else by its place.
  function takeNewText() {
    if (!newer) {
      return;
    }
    var was = selected;
    draw(newer.reading, newer.documents, true);
    var again = was ? (was.id && passageAt(was.id)) || passageAt(was.address) : null;
    if (again) {
      select(again, true);
      again.element.scrollIntoView({ block: "center" });
      again.element.focus({ preventScroll: true });
    } else {
      focusHeading();
    }
  }

  function focusHeading() {
    var heading = document.getElementById("document-heading");
    heading.setAttribute("tabindex", "-1");
    heading.focus({ preventScroll: true });
  }

  document.getElementById("document-take-new").addEventListener("click", takeNewText);
  document.getElementById("document-keep-reading").addEventListener("click", function () {
    setAside = newer ? newer.reading.text : null;
    notice(moved, "");
    if (!side.hidden) {
      (panelKind === "thread" ? threadBox : sideSwitch).focus({ preventScroll: true });
    } else if (selected) {
      selected.element.focus({ preventScroll: true });
    } else {
      focusHeading();
    }
  });
  newToken.addEventListener("click", function () {
    forget();
    askForToken("The dashboard refused the token this page held. Paste the one it accepts now.");
  });

  signin.addEventListener("submit", function (event) {
    event.preventDefault();
    var entered = tokenField.value.trim();
    if (entered === "") {
      return;
    }
    remember(entered);
    read(entered);
  });

  var held = token();
  if (held !== "") {
    read(held);
  } else {
    askForToken("");
  }
})();
