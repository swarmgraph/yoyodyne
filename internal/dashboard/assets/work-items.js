// The view of every work item, on the main page: every item with the one state
// it is in (docs/designs/every-work-item-and-its-state.md), read from
// /api/work-items. The read model works out each item's state, detail, step and
// sentences, and the names and counts of every state; this script chooses which
// rows to draw and works out none of them.
//
// The first answer holds every unfinished item and the counts over all of
// them. The finished ones are most of the items, so they are asked for only
// when the filter shows some or a search starts, and at most once every five
// minutes. Only the rows shown are drawn, a hundred at a time, in the order the
// reader chose.
//
// The main page's script (dashboard.js) holds the token and starts and stops
// this view. It lends what it reads, draws and folds with, so the view keeps the
// page's rules: the token goes nowhere but to this origin, a row's title opens
// the item's card over the page, and a drawing leaves the reader where they
// were. Every value goes into the page through textContent, and nothing here
// sets a style. Every state is a word beside its colour, and the bars, which
// repeat the step written beside them, are hidden from a screen reader.
//
// What the reader opened or chose is kept by a state's or a detail's key, or by
// an item's id, and never by the words shown, which a reading may change.

var workItemsView = (function () {
  "use strict";

  // What the reader chose to show and hide, kept in this browser alone.
  var filterKey = "yoyo-work-items-filter";
  // The order the reader chose, kept the same way.
  var sortKey = "yoyo-work-items-sort";
  // The orders the page can draw, with the words above the rows for each.
  var orders = {
    priority: "In priority order.",
    state: "In order of state, and by priority within each.",
    time: "Longest in their state first."
  };
  var every = 30000;
  var soon = 5000;
  var finishedEvery = 5 * 60000;
  var pageOf = 100;

  function at(id) {
    return document.getElementById(id);
  }

  var search = at("work-items-search");
  var filterButton = at("work-items-filter");
  var menu = at("work-items-menu");
  var sort = at("work-items-sort");
  var orderSays = at("work-items-order");
  var says = at("work-items-says");
  var rows = at("work-items-rows");
  var next = at("work-items-next");
  var states = at("states");
  var view = at("work-items");

  // main is what the main page lends the view, and token what it reads with,
  // both given when it starts.
  var main = null;
  var token = "";

  var reading = null;
  // finished is the closed items' rows, null until they are asked for, with
  // when they came, the time of the reading they are from, and why the latest
  // request for them failed.
  var finished = null;
  var finishedAt = 0;
  var finishedRead = "";
  var finishedProblem = "";
  var finishedUnderWay = false;
  var timer = null;
  var generation = 0;
  // outOfDate is whether the reading drawn is not the latest.
  var outOfDate = false;

  var limit = pageOf;
  var opened = {};
  // matchesToo shows what a search matched although the filter hides it, until
  // the search ends. It changes nothing the reader chose to keep.
  var matchesToo = false;
  // choices holds the reader's own choices: details by key, true for shown and
  // false for hidden, and the priorities hidden. A detail not in it takes the
  // read model's first setting.
  var choices = { details: {}, priorities: {} };

  function setHidden(element, hidden) {
    if (hidden) {
      element.setAttribute("hidden", "");
    } else {
      element.removeAttribute("hidden");
    }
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

  function number(count) {
    return count.toLocaleString("en-US");
  }

  function listed(words) {
    return words.length < 2 ? words.join("") : words.slice(0, -1).join(", ") + " and " + words[words.length - 1];
  }

  // ---- the reader's choice --------------------------------------------------------

  function kept(key) {
    try {
      return window.localStorage.getItem(key) || "";
    } catch (error) {
      return "";
    }
  }

  // Storage refused leaves a value held for this page load only.
  function keep(key, value) {
    try {
      window.localStorage.setItem(key, value);
    } catch (error) {
      return;
    }
  }

  function forget(key) {
    try {
      window.localStorage.removeItem(key);
    } catch (error) {
      return;
    }
  }

  try {
    var before = JSON.parse(kept(filterKey) || "{}");
    choices.details = before.details || {};
    choices.priorities = before.priorities || {};
  } catch (error) {
    forget(filterKey);
  }

  // A remembered order the page does not know is read as priority.
  sort.value = Object.keys(orders).indexOf(kept(sortKey)) >= 0 ? kept(sortKey) : "priority";
  orderSays.textContent = orders[sort.value];

  // ---- reading ----------------------------------------------------------------

  // ask makes one request, and answers through done or failed only while the
  // view it was made for has not been stopped or started again.
  function ask(query, done, failed) {
    var mine = generation;
    var only = function (answer) {
      return function (given) {
        if (mine === generation) {
          answer(given);
        }
      };
    };
    main.read("/api/work-items" + query, token, only(done), only(failed));
  }

  function read() {
    ask("", function (body) {
      var first = !reading;
      still(function (held) {
        reading = body;
        stale(body.snapshot || {});
        view.setAttribute("data-state", "ready");
        draw(held);
        drawMenu();
        drawStates();
      });
      main.still(drawPublishing);
      main.drawn();
      if (first) {
        openStates();
      }
      readFinished();
      schedule(every);
    }, function (reason) {
      if (reading) {
        still(function () { stale({ stale: true, failure: reason }); });
      } else {
        at("work-items-problem").textContent = "Could not be read: " + reason;
        at("work-items-remedy").textContent = "This is asked for again in a few seconds; reloading the page asks now.";
        view.setAttribute("data-state", "error");
        outOfDate = true;
      }
      main.still(drawPublishing);
      main.drawn();
      schedule(reading ? every : soon);
    });
  }

  function schedule(wait) {
    window.clearTimeout(timer);
    timer = window.setTimeout(read, wait);
  }

  function readAt() {
    return (reading.snapshot && reading.snapshot.taken_at) || reading.observed_at;
  }

  // stale says a list that is not the latest is out of date, since when, and
  // why, above the rows it leaves in place.
  function stale(age) {
    var banner = at("work-items-stale");
    var old = !!age.stale || !!age.failure;
    if (old) {
      var seconds = (Date.now() - Date.parse(readAt())) / 1000;
      banner.textContent = "Out of date: this is the list as it was read at " + pageWords.moment(readAt()) + ", " +
        pageWords.duration(Math.max(seconds, 0)) + " ago. " +
        (age.failure ? "No newer one could be read: " + age.failure : "A newer one is still being read.");
    }
    setHidden(banner, !old);
    outOfDate = old;
  }

  // wantsFinished is whether what the reader asked to see can include a
  // finished item.
  function wantsFinished() {
    return searched().length > 0 || reading.states.some(function (state) {
      return state.finished && state.details.some(shows);
    });
  }

  function readFinished() {
    if (!reading || finishedUnderWay || !wantsFinished() || (finished && Date.now() - finishedAt < finishedEvery)) {
      return;
    }
    finishedUnderWay = true;
    ask("?finished=1", function (body) {
      var closed = {};
      body.states.forEach(function (state) { closed[state.key] = !!state.finished; });
      finished = body.items.filter(function (item) { return closed[item.state]; });
      finishedAt = Date.now();
      finishedRead = (body.snapshot && body.snapshot.taken_at) || body.observed_at;
      finishedUnderWay = false;
      finishedProblem = "";
      still(draw);
    }, function (reason) {
      finishedUnderWay = false;
      finishedProblem = reason;
      still(draw);
    });
  }

  // ---- what is shown ------------------------------------------------------------

  function shows(detail) {
    return Object.prototype.hasOwnProperty.call(choices.details, detail.key) ? choices.details[detail.key] : !detail.hidden;
  }

  function searched() {
    return search.value.toLowerCase().split(/\s+/).filter(Boolean);
  }

  function changed() {
    return reading.states.some(function (state) {
      return state.details.some(function (detail) { return shows(detail) === !!detail.hidden; });
    }) || Object.keys(choices.priorities).length > 0;
  }

  // known is every row the page holds. An unfinished row is from the latest
  // reading, and wins over an older finished one.
  function known() {
    if (!finished) {
      return reading.items;
    }
    var latest = {};
    reading.items.forEach(function (item) { latest[item.id] = true; });
    return reading.items.concat(finished.filter(function (item) { return !latest[item.id]; }));
  }

  function byPriority(a, b) {
    return a.priority - b.priority || a.order - b.order;
  }

  function byTime(a, b) {
    return Date.parse(a.since) - Date.parse(b.since) || byPriority(a, b);
  }

  // unread is whether a state's rows are wanted and are not all here: it is
  // finished, the filter, or a search showing what the filter hides, lets some
  // of it through, and its rows were never sent or the latest request for them
  // failed. Rows sent before that failure stay drawn.
  function unread(state) {
    return (!finished || finishedProblem !== "") && !!state.finished && state.details.some(function (detail) {
      return detail.count > 0 && (shows(detail) || matchesToo && searched().length > 0);
    });
  }

  // grouped puts the rows shown in the order chosen, in groups. A group with
  // words has a heading, and one with rows still to come says that there in
  // place of a number.
  function grouped(shown) {
    var why = finished ? "newer ones could not be read" : finishedProblem ? "could not be read" : "still being read";
    var all = shown.slice().sort(byPriority);
    if (sort.value === "state") {
      return reading.states.map(function (state) {
        var items = all.filter(function (item) { return item.state === state.key; });
        return { items: items, unread: unread(state), words: state.name + ": " + (unread(state) ? why : counted(items.length)) };
      }).filter(function (group) { return group.items.length > 0 || group.unread; });
    }
    if (sort.value === "time") {
      var undated = all.filter(function (item) { return !item.since; });
      return [
        { items: all.filter(function (item) { return item.since; }).sort(byTime) },
        { items: undated, words: "Time in state not recorded: " +
          (!reading.states.some(unread) ? counted(undated.length)
            : finished ? "newer merged and closed items could not be read"
              : "the merged and closed items " + (finishedProblem ? "could not be read" : "are still being read")) }
      ].filter(function (group) { return group.items.length > 0; });
    }
    return [{ items: all }];
  }

  function counted(count) {
    return number(count) + (count === 1 ? " item" : " items");
  }

  // ---- keeping the reader's place -------------------------------------------------

  function drawnRows() {
    return Array.prototype.slice.call(rows.querySelectorAll(".work-item"));
  }

  function drawnRow(id) {
    return drawnRows().filter(function (each) { return each.getAttribute("data-item") === id; })[0];
  }

  // still makes a change a reading brings without moving what is being read:
  // the row at the top of the window stays where it is on the screen, and the
  // focus stays on its row. While the top of the list is still in view, no row
  // is at the top of the window, and the main page keeps the place as it does
  // for every section.
  function still(change) {
    main.still(function () { return keepRow(change); });
  }

  // keepRow answers whether it kept a row in its place.
  function keepRow(change) {
    var before = drawnRows();
    var top = rows.getBoundingClientRect().top < 0
      ? before.filter(function (each) { return each.getBoundingClientRect().bottom > 0; })[0] : undefined;
    var from = top ? top.getBoundingClientRect().top : 0;
    var focused = rows.contains(document.activeElement) ? document.activeElement : null;
    var focusedRow = focused ? focused.closest(".work-item") : undefined;
    var nth = focused ? Array.prototype.indexOf.call(focusedRow.querySelectorAll("button"), focused) : 0;
    // draw puts another row's id here where one of these is gone.
    var held = {
      ids: before.map(function (each) { return each.getAttribute("data-item"); }),
      top: top && top.getAttribute("data-item"),
      focus: focusedRow && focusedRow.getAttribute("data-item")
    };
    change(held);
    var now = held.focus && drawnRow(held.focus);
    if (now) {
      var openers = now.querySelectorAll("button");
      (held.focus === focusedRow.getAttribute("data-item") && openers[nth] || openers[0]).focus({ preventScroll: true });
    }
    now = held.top && drawnRow(held.top);
    if (now) {
      window.scrollBy(0, now.getBoundingClientRect().top - from);
    }
    return Boolean(now);
  }

  // stays is the id itself where its row is still listed, or else the next
  // one's that is, or the nearest before it where none after it is.
  function stays(id, ids, listed) {
    var from = ids.indexOf(id);
    return ids.slice(from).concat(ids.slice(0, Math.max(from, 0)).reverse())
      .filter(function (each) { return listed.indexOf(each) >= 0; })[0];
  }

  // draw draws the rows. After a reading, held names the rows to keep in place,
  // which are drawn however far down the list they have moved.
  function draw(held) {
    var details = {};
    var stateOf = {};
    reading.states.forEach(function (state) {
      stateOf[state.key] = state;
      state.details.forEach(function (detail) { details[detail.key] = detail; });
    });
    var words = searched();
    var matching = known().filter(function (item) {
      var within = (item.title + " " + item.id).toLowerCase();
      return words.every(function (word) { return within.indexOf(word) >= 0; });
    });
    var passes = function (item) {
      return shows(details[item.detail]) && !choices.priorities[item.priority];
    };
    var through = matching.filter(passes);
    var shown = words.length > 0 && matchesToo ? matching : through;
    var hiddenRows = matching.filter(function (item) { return !passes(item); });

    var focused = document.activeElement && document.activeElement.id;
    var groups = grouped(shown);
    if (held) {
      var listed = [];
      groups.forEach(function (group) { group.items.forEach(function (item) { listed.push(item.id); }); });
      ["top", "focus"].forEach(function (which) {
        held[which] = held[which] && stays(held[which], held.ids, listed);
        while (held[which] && listed.indexOf(held[which]) >= limit) {
          limit += pageOf;
        }
      });
    }
    empty(rows);
    var room = limit;
    groups.forEach(function (group) {
      // A heading is drawn once the rows above it all are, and one whose rows
      // are still to come needs no room for them.
      if (group.words && (room > 0 || room === 0 && group.unread)) {
        rows.appendChild(heading(group.words));
      }
      group.items.slice(0, Math.max(room, 0)).forEach(function (item) {
        rows.appendChild(row(item, stateOf[item.state], details[item.detail]));
      });
      room -= group.items.length;
    });
    setHidden(at("work-items-table"), groups.every(function (group) { return !group.words && group.items.length === 0; }));
    summarise(words, shown, hiddenRows, groups.some(function (group) { return group.unread; }));
    // What the drawing replaced and was in use, such as the button in the line
    // above the rows, is in use again.
    if (focused && at(focused) && document.activeElement !== at(focused)) {
      at(focused).focus({ preventScroll: true });
    }

    var rest = shown.length - limit;
    setHidden(next, rest <= 0);
    next.textContent = "Show " + number(Math.min(rest, pageOf)) + " more of " + number(rest);
    filterButton.textContent = changed() ? "Filter (changed)" : "Filter";
  }

  // hiddenStates names the states, and the priorities, the hidden items are in.
  // Without a search it is told from the counts, which cover the finished items
  // the page has not been sent.
  function hiddenStates(hiddenRows, searching) {
    var inRows = {};
    hiddenRows.forEach(function (item) { inRows[item.state] = true; });
    var names = reading.states.filter(function (state) {
      return inRows[state.key] || !searching && state.details.some(function (detail) { return detail.count > 0 && !shows(detail); });
    }).map(function (state) { return state.short; });
    var priorities = reading.priorities.filter(function (each) { return choices.priorities[each.priority]; })
      .map(function (each) { return "P" + each.priority; });
    return listed(names) + (priorities.length > 0 && !searching ? (names.length ? ", with " : "") + "everything at " + listed(priorities) : "");
  }

  // waiting is whether a heading already says that rows are still to come.
  function summarise(words, shown, hiddenRows, waiting) {
    empty(says);
    var searching = words.length > 0;
    var hidden = searching ? hiddenRows.length : reading.total - shown.length;
    if (changed()) {
      says.appendChild(document.createTextNode("The filter is not at its first setting. "));
      var back = make("button", "item-open", "Back to the first setting");
      back.setAttribute("type", "button");
      back.setAttribute("id", "work-items-first");
      back.addEventListener("click", function () {
        firstSetting();
        chosen();
        filterButton.focus();
      });
      says.appendChild(back);
      says.appendChild(document.createTextNode(" "));
    }
    says.appendChild(make("strong", "", counted(shown.length)));
    var after = searching ? " matching “" + search.value.trim() + "”. " : " of " + number(reading.total) + ". ";
    if (hidden > 0 && !(searching && matchesToo)) {
      after += searching
        ? number(hidden) + (shown.length ? " more" : "") + (hidden === 1 ? " item matches and is" : " items match and are") + " hidden by the filter: " + hiddenStates(hiddenRows, true) + ". "
        : "The filter hides " + number(hidden) + ": " + hiddenStates(hiddenRows, false) + ". ";
    } else if (!searching) {
      after += "The filter hides none. ";
    }
    if (wantsFinished() && !finished) {
      after += finishedProblem
        ? "The merged and closed items could not be read, so they are not among these: " + finishedProblem + ". "
        : "The merged and closed items are still being read. ";
    } else if (wantsFinished() && finishedProblem) {
      after += "The merged and closed items are as they were read at " + pageWords.moment(finishedRead) +
        ", because newer ones could not be read: " + finishedProblem + ". ";
    }
    says.appendChild(document.createTextNode(after));
    if (searching && hidden > 0) {
      var button = make("button", "item-open", matchesToo ? "Hide those again" : "Show those too");
      button.setAttribute("type", "button");
      button.setAttribute("id", "work-items-show-hidden");
      button.addEventListener("click", function () {
        matchesToo = !matchesToo;
        draw();
        at("work-items-show-hidden").focus();
      });
      says.appendChild(button);
    }
    var none = at("work-items-none");
    none.textContent = "No row to show. " + (reading.total === 0 ? "The tracker holds no work items."
      : hidden === 0 ? "No work item’s title or identifier matches “" + search.value.trim() + "”."
        : "The filter hides " + (searching ? "every item that matches" : "every work item") + ": " + hiddenStates(hiddenRows, searching) + ".");
    setHidden(none, shown.length > 0 || waiting);
  }

  // ---- one row --------------------------------------------------------------------

  function cell(className) {
    var made = make("td", className);
    made.setAttribute("role", "cell");
    return made;
  }

  // heading is the line above a group of rows. It is a row of its own, so that
  // the rows under it stay in the one table.
  function heading(words) {
    var made = make("tr", "work-items-heading");
    made.setAttribute("role", "row");
    var across = cell("");
    across.setAttribute("colspan", "4");
    across.setAttribute("aria-colspan", "4");
    across.appendChild(make("h3", "", words));
    made.appendChild(across);
    return made;
  }

  function row(item, state, detail) {
    var tone = pageWords.itemTone(state.key, detail.key);
    var made = make("tr", "work-item tone-" + tone);
    made.setAttribute("role", "row");
    made.setAttribute("data-item", item.id);

    var what = cell("work-item-what");
    var title = make("p", "work-item-title", "P" + item.priority + " ");
    title.appendChild(main.itemOpener(item.id, item.title || item.id));
    what.appendChild(title);
    what.appendChild(make("p", "work-item-id", item.id + (item.placed_first ? " · " + item.placed_first : "")));

    var where = cell("work-item-state");
    where.appendChild(pageWords.stateWord(state.name, tone));
    where.appendChild(make("p", "work-item-detail", detail.name));
    if (item.step) {
      var bars = make("span", "work-item-bars");
      bars.setAttribute("aria-hidden", "true");
      for (var bar = 1; bar <= reading.steps.length; bar += 1) {
        bars.appendChild(make("i", bar <= item.step ? "filled" : ""));
      }
      where.appendChild(bars);
    }
    if (item.step_says) {
      where.appendChild(make("p", "work-item-step", item.step_says));
    }

    var since = cell("work-item-since");
    if (item.since) {
      since.appendChild(make("p", "", pageWords.duration((Date.parse(reading.observed_at) - Date.parse(item.since)) / 1000)));
      since.appendChild(make("p", "work-item-step", "since " + pageWords.moment(item.since)));
    } else {
      since.appendChild(make("p", "", "since: not recorded"));
      if (item.filed) {
        since.appendChild(make("p", "work-item-step", "filed " + pageWords.moment(item.filed)));
      }
    }

    var mover = cell("work-item-next");
    if (item.after) {
      var other = make("p", "", item.after.says + ": ");
      other.appendChild(main.itemOpener(item.after.id, item.after.title || item.after.id));
      if (item.after.title) {
        other.appendChild(make("span", "work-item-id", " " + item.after.id));
      }
      mover.appendChild(other);
    } else {
      mover.appendChild(make("p", "", item.mover || "not recorded"));
    }
    if (item.says) {
      mover.appendChild(make("p", "work-item-reason", item.says));
    }

    [what, where, since, mover].forEach(function (each) { made.appendChild(each); });
    return made;
  }

  // ---- the documents being published ---------------------------------------------

  // A list with nothing in it leaves its place to the line at the foot of the
  // page, as every section does, unless what says so is out of date or could
  // not all be read.
  function drawPublishing() {
    var documents = reading && reading.publishing || [];
    var problem = reading ? reading.publishing_problem || "" : at("work-items-problem").textContent;
    var none = documents.length === 0;
    var list = at("publishing-list");
    empty(list);
    documents.forEach(function (each) { list.appendChild(publishingRow(each)); });
    at("publishing-problem").textContent = !problem ? "" : reading ? "This list may be missing some: " + problem : problem;
    setHidden(at("publishing-problem"), !problem);
    at("publishing-empty").textContent = "No document was being published" +
      (outOfDate && reading ? " at " + pageWords.moment(readAt()) + ". That reading is out of date, so it may not be so now." : ", as far as could be read.");
    setHidden(at("publishing-empty"), !none || !reading);
    main.foldShownList("publishing-list", "Being published now (" + number(documents.length) + ")");
    var gone = none && !problem && !outOfDate;
    at("publishing").setAttribute("data-state", gone ? "empty" : "ready");
    setHidden(at("publishing"), gone);
  }

  function publishingRow(each) {
    var made = make("li", "publishing");
    var title = make("p", "work-item-title");
    if (each.address) {
      var opener = make("a", "item-open", each.title);
      opener.setAttribute("href", main.under(each.address));
      opener.setAttribute("id", "publishing-" + each.run_id);
      title.appendChild(opener);
    } else {
      title.appendChild(make("span", "", each.title));
      title.appendChild(make("span", "work-item-id", " (" + each.no_page + ")"));
    }
    made.appendChild(title);
    if (each.id) {
      made.appendChild(make("p", "work-item-id", each.id));
    }
    made.appendChild(make("p", "work-item-detail", each.step));
    made.appendChild(make("p", "work-item-step", each.since ? "since " + pageWords.moment(each.since) : "since: not recorded"));
    // A document has no card, so its line holds what a card says of a run.
    if (each.run) {
      var facts = make("ul", "card-run-facts");
      main.runFacts(each.run).forEach(function (fact) { facts.appendChild(make("li", "", fact)); });
      made.appendChild(facts);
    }
    return made;
  }

  // ---- the filter -------------------------------------------------------------------

  // box is one checkbox with its words and count. Drawing the menu again
  // replaces it, so the focus goes back to the one that was used.
  function box(id, words, count, checked, partly, choose) {
    var label = make("label", "check");
    var input = make("input");
    input.setAttribute("type", "checkbox");
    input.setAttribute("id", id);
    input.checked = checked;
    input.indeterminate = partly;
    input.addEventListener("change", function () {
      choose(input.checked);
      chosen();
      at(id).focus();
    });
    label.appendChild(input);
    label.appendChild(make("span", "", words));
    label.appendChild(make("span", "work-items-count", number(count)));
    return label;
  }

  function firstSetting() {
    choices = { details: {}, priorities: {} };
  }

  // chosen takes a change to the filter: kept, drawn, and the finished items
  // asked for where the change shows some.
  function chosen() {
    keep(filterKey, JSON.stringify(choices));
    limit = pageOf;
    readFinished();
    draw();
    drawMenu();
  }

  function button(id, words, press) {
    var made = make("button", "", words);
    made.setAttribute("type", "button");
    made.setAttribute("id", id);
    made.addEventListener("click", function () {
      press();
      chosen();
      at(id).focus();
    });
    return made;
  }

  function drawMenu() {
    var scrolled = menu.scrollTop;
    var focused = menu.contains(document.activeElement) ? document.activeElement.id : "";
    empty(menu);
    menu.appendChild(make("h3", "", "Show these states"));
    reading.states.forEach(function (state) {
      var on = state.details.filter(shows).length;
      var open = !!opened[state.key];
      var line = make("div", "work-items-choice");
      line.appendChild(box("show-" + state.key, (state.number ? state.number + ". " : "") + state.name, state.count,
        on > 0, on > 0 && on < state.details.length, function (checked) {
          state.details.forEach(function (detail) { choices.details[detail.key] = checked; });
        }));
      var caret = make("button", "tree-caret", open ? "▾" : "▸");
      caret.setAttribute("type", "button");
      caret.setAttribute("id", "details-" + state.key);
      caret.setAttribute("aria-expanded", open ? "true" : "false");
      caret.setAttribute("aria-label", "Details of " + state.name);
      caret.addEventListener("click", function () {
        opened[state.key] = !open;
        drawMenu();
      });
      line.appendChild(caret);
      menu.appendChild(line);
      if (open) {
        var inside = make("div", "work-items-details");
        state.details.forEach(function (detail) {
          inside.appendChild(box("show-" + state.key + "-" + detail.key, detail.name, detail.count, shows(detail), false, function (checked) {
            choices.details[detail.key] = checked;
          }));
        });
        menu.appendChild(inside);
      }
    });
    menu.appendChild(make("h3", "", "Show these priorities"));
    reading.priorities.forEach(function (each) {
      menu.appendChild(box("show-p" + each.priority, "P" + each.priority, each.count, !choices.priorities[each.priority], false, function (checked) {
        if (checked) {
          delete choices.priorities[each.priority];
        } else {
          choices.priorities[each.priority] = true;
        }
      }));
    });
    var foot = make("div", "work-items-foot");
    foot.appendChild(button("filter-everything", "Show everything", function () {
      choices = { details: {}, priorities: {} };
      reading.states.forEach(function (state) {
        state.details.forEach(function (detail) { choices.details[detail.key] = true; });
      });
    }));
    foot.appendChild(button("filter-first", "Back to the first setting", firstSetting));
    menu.appendChild(foot);
    menu.scrollTop = scrolled;
    if (focused && at(focused)) {
      at(focused).focus({ preventScroll: true });
    }
  }

  function openMenu(open) {
    setHidden(menu, !open);
    filterButton.setAttribute("aria-expanded", open ? "true" : "false");
  }

  filterButton.addEventListener("click", function () {
    openMenu(menu.hasAttribute("hidden"));
  });
  document.addEventListener("pointerdown", function (event) {
    if (!menu.contains(event.target) && event.target !== filterButton) {
      openMenu(false);
    }
  });
  // Escape closes the menu only where nothing is open over it: a card or the
  // meanings of the states is closed first.
  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape" && !menu.hasAttribute("hidden") && !states.open && !document.querySelector(".popup:not([hidden])")) {
      openMenu(false);
      filterButton.focus();
    }
  });
  search.addEventListener("input", function () {
    limit = pageOf;
    if (searched().length === 0) {
      matchesToo = false;
    }
    if (reading) {
      readFinished();
      draw();
    }
  });
  sort.addEventListener("change", function () {
    keep(sortKey, sort.value);
    orderSays.textContent = orders[sort.value];
    limit = pageOf;
    if (reading) {
      draw();
    }
  });
  next.addEventListener("click", function () {
    var from = limit;
    limit += pageOf;
    draw();
    // The button may be gone, so the focus goes to the first row it added.
    var first = drawnRows()[from];
    if (first) {
      first.querySelector("button").focus();
    }
  });

  // ---- what the states mean -----------------------------------------------------------

  function defined(list, name, words) {
    list.appendChild(make("dt", "", name));
    list.appendChild(make("dd", "", words));
  }

  // drawPicture is the states and moves as one picture. It is drawn at its own
  // size in a box that scrolls sideways where the window is narrower, and the
  // words under it say the same.
  function drawPicture(into) {
    var picture = make("img", "");
    picture.src = "assets/states.svg";
    picture.alt = "A picture of the states of a work item and the moves between them. The lists below say the same in words.";
    var box = make("div", "states-picture");
    box.setAttribute("role", "region");
    box.setAttribute("aria-label", "The states and moves as a picture");
    box.setAttribute("tabindex", "0");
    box.appendChild(picture);
    into.appendChild(box);
  }

  function drawMoves(into) {
    into.appendChild(make("h3", "", "How items move"));
    var moves = make("dl", "states-words");
    reading.moves.forEach(function (move) { defined(moves, move.from + ", to " + move.to, move.says); });
    into.appendChild(moves);
  }

  // A reading that comes while the window is open leaves what it shows alone,
  // so the reader keeps their place. A window opened before the first reading
  // has nothing to keep, and is filled when that reading comes.
  var statesDrawn = false;

  function drawStates() {
    var into = at("states-list");
    if (states.open && statesDrawn) {
      return;
    }
    statesDrawn = true;
    empty(into);
    drawPicture(into);
    into.appendChild(make("h3", "", "The five steps"));
    into.appendChild(make("p", "", reading.steps_say));
    var steps = make("dl", "states-words");
    reading.steps.forEach(function (step) { defined(steps, "Step " + step.number + ": " + step.name, step.says); });
    into.appendChild(steps);
    reading.states.forEach(function (state) {
      into.appendChild(make("h3", "", (state.number ? state.number + ". " : "") + state.name));
      into.appendChild(make("p", "", state.says));
      var details = make("dl", "states-words");
      state.details.forEach(function (detail) { defined(details, detail.name, detail.says); });
      into.appendChild(details);
    });
    drawMoves(into);
  }

  // The list opens from its link and from the address that link names.
  function openStates() {
    if (window.location.hash === "#states" && reading && !states.open) {
      states.showModal();
    }
  }

  at("explain").addEventListener("click", function (event) {
    event.preventDefault();
    states.showModal();
  });
  at("states-close").addEventListener("click", function () { states.close(); });
  states.addEventListener("click", function (event) {
    if (event.target === states) {
      states.close();
    }
  });
  window.addEventListener("hashchange", openStates);

  // ---- what the main page asks of the view -------------------------------------------

  // start reads the items with the token given and draws them with what the main
  // page lends, and goes on reading them until stop.
  function start(current, lent) {
    stop();
    main = lent;
    token = current;
    reading = null;
    finished = null;
    finishedProblem = "";
    outOfDate = false;
    view.setAttribute("data-state", "loading");
    setHidden(at("publishing"), true);
    read();
  }

  function stop() {
    generation += 1;
    finishedUnderWay = false;
    window.clearTimeout(timer);
    openMenu(false);
    states.close();
  }

  // movedSince is whether the latest list has an item in another state or
  // detail than its card, read before that list, says.
  function movedSince(item) {
    if (!reading || !item.placed || Date.parse(reading.observed_at) <= Date.parse(item.observed_at)) {
      return false;
    }
    var row = known().filter(function (each) { return each.id === item.id; })[0];
    return Boolean(row) && (row.state !== item.placed.state || row.detail !== item.placed.detail);
  }

  return { start: start, stop: stop, movedSince: movedSince };
})();
