// The work items page's script: hold the token, read /api/work-items with it,
// and list every work item with the one state it is in
// (docs/designs/every-work-item-and-its-state.md). The read model works out
// each item's state, detail, step and sentences, and the names and counts of
// every state; this script chooses which rows to draw and works out none of
// them.
//
// The first answer holds every unfinished item and the counts over all of
// them. The finished ones are most of the items, so they are asked for only
// when the filter shows some or a search starts, and at most once every five
// minutes. Only the rows shown are drawn, a hundred at a time.
//
// The token is the main page's, under the same rules as there (dashboard.js):
// it goes in the Authorization header of a request to this origin and nowhere
// else, every value goes into the page through textContent, and nothing here
// sets a style. Every state is a word beside its colour, and the bars, which
// repeat the step written beside them, are hidden from a screen reader.

(function () {
  "use strict";

  // The address this page and its readings sit under (page-address.js).
  var root = pageAddress.root(window.location && window.location.pathname, 0);

  var storageKey = "yoyo-dashboard-token";
  // What the reader chose to show and hide, kept in this browser alone.
  var filterKey = "yoyo-work-items-filter";
  var every = 30000;
  var soon = 5000;
  var finishedEvery = 5 * 60000;
  var pageOf = 100;

  function at(id) {
    return document.getElementById(id);
  }

  var page = at("page");
  var signinNote = at("signin-note");
  var tokenField = at("token");
  var switchToken = at("switch-token");
  var search = at("work-items-search");
  var filterButton = at("work-items-filter");
  var menu = at("work-items-menu");
  var says = at("work-items-says");
  var rows = at("work-items-rows");
  var next = at("work-items-next");
  var states = at("states");

  var reading = null;
  // finished is the closed items' rows, null until they are asked for, with
  // when they came and why the latest request for them failed.
  var finished = null;
  var finishedAt = 0;
  var finishedProblem = "";
  var finishedUnderWay = false;
  var timer = null;
  var generation = 0;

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

  function number(count) {
    return count.toLocaleString("en-US");
  }

  function listed(words) {
    return words.length < 2 ? words.join("") : words.slice(0, -1).join(", ") + " and " + words[words.length - 1];
  }

  // ---- the token and the reader's choice --------------------------------------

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
    forget(storageKey);
    askForToken("The token this page held has been cleared. Paste the token to use instead.");
  });

  at("signin").addEventListener("submit", function (event) {
    event.preventDefault();
    var entered = tokenField.value.trim();
    if (entered === "") {
      signinNote.textContent = "Paste the token to open the page.";
      return;
    }
    keep(storageKey, entered);
    start(entered);
  });

  // ---- reading ----------------------------------------------------------------

  // ask makes one request, and answers through done or failed only while the
  // token it was made with is still the page's.
  function ask(query, current, done, failed) {
    var mine = generation;
    fetch(root + "api/work-items" + query, {
      headers: { Accept: "application/json", Authorization: "Bearer " + current },
      cache: "no-store"
    })
      .then(function (response) {
        if (response.status === 401) {
          if (mine === generation) {
            forget(storageKey);
            askForToken("that is not the token this dashboard printed when it started");
          }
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
          done(body);
        }
      })
      .catch(function (error) {
        if (mine === generation) {
          failed(error.name === "TypeError"
            ? "the dashboard could not be reached (" + error.message + "); the yoyo dashboard process may have stopped"
            : error.message);
        }
      });
  }

  function read(current) {
    ask("", current, function (body) {
      reading = body;
      stale(body.snapshot || {});
      show("ready");
      at("observed-at").textContent = pageWords.moment(readAt());
      draw();
      drawMenu();
      drawStates();
      readFinished(current);
      schedule(current, every);
    }, function (reason) {
      if (reading) {
        stale({ stale: true, failure: reason });
      } else {
        at("problem").textContent = reason;
        at("remedy").textContent = "This page asks again in a few seconds; reloading it asks now.";
        show("error");
      }
      schedule(current, reading ? every : soon);
    });
  }

  function schedule(current, wait) {
    window.clearTimeout(timer);
    timer = window.setTimeout(function () { read(current); }, wait);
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
  }

  // wantsFinished is whether what the reader asked to see can include a
  // finished item.
  function wantsFinished() {
    return searched().length > 0 || reading.states.some(function (state) {
      return state.finished && state.details.some(shows);
    });
  }

  function readFinished(current) {
    if (!reading || finishedUnderWay || !wantsFinished() || (finished && Date.now() - finishedAt < finishedEvery)) {
      return;
    }
    finishedUnderWay = true;
    ask("?finished=1", current, function (body) {
      var closed = {};
      body.states.forEach(function (state) { closed[state.key] = !!state.finished; });
      finished = body.items.filter(function (item) { return closed[item.state]; });
      finishedAt = Date.now();
      finishedUnderWay = false;
      finishedProblem = "";
      draw();
    }, function (reason) {
      finishedUnderWay = false;
      finishedProblem = reason;
      draw();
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

  // known is every row the page holds, in the backlog's order. An unfinished
  // row is from the latest reading, and wins over an older finished one.
  function known() {
    if (!finished) {
      return reading.items;
    }
    var latest = {};
    reading.items.forEach(function (item) { latest[item.id] = true; });
    return reading.items.concat(finished.filter(function (item) { return !latest[item.id]; }))
      .sort(function (a, b) { return a.priority - b.priority || a.order - b.order; });
  }

  function draw() {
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
    empty(rows);
    shown.slice(0, limit).forEach(function (item) {
      rows.appendChild(row(item, stateOf[item.state], details[item.detail]));
    });
    if (focused && at(focused) && document.activeElement !== at(focused)) {
      at(focused).focus();
    }
    setHidden(at("work-items-table"), shown.length === 0);
    summarise(words, shown, hiddenRows);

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

  function summarise(words, shown, hiddenRows) {
    empty(says);
    var searching = words.length > 0;
    var hidden = searching ? hiddenRows.length : reading.total - shown.length;
    says.appendChild(make("strong", "", number(shown.length) + (shown.length === 1 ? " item" : " items")));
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
    var none = at("work-items-empty");
    none.textContent = !searching && reading.total === 0 ? "The tracker holds no work items."
      : hidden > 0 ? "The filter hides every item that matches."
        : "No work item matches.";
    setHidden(none, shown.length > 0);
  }

  // ---- one row --------------------------------------------------------------------

  // The colour a state word takes (docs/parts/dashboard-styles.md, State words),
  // by the detail where the detail has one of its own.
  var tones = {
    "worked-on": "working", approved: "working", stopped: "wrong", merged: "landed",
    paused: "waiting", "handed-back": "waiting",
    "checks-answered": "wrong", unreadable: "wrong", "person-step": "wrong"
  };

  function cell(className) {
    var made = make("td", className);
    made.setAttribute("role", "cell");
    return made;
  }

  function link(item) {
    var made = make("a", "item-open", item.title || item.id);
    made.setAttribute("href", "./#item=" + encodeURIComponent(item.id));
    return made;
  }

  function row(item, state, detail) {
    var made = make("tr", "work-item tone-" + (tones[detail.key] || tones[state.key] || "plain"));
    made.setAttribute("role", "row");

    var what = cell("work-item-what");
    var title = make("p", "work-item-title", "P" + item.priority + " ");
    var opener = link(item);
    opener.setAttribute("id", "open-" + item.id);
    title.appendChild(opener);
    what.appendChild(title);
    what.appendChild(make("p", "work-item-id", item.id + (item.placed_first ? " · " + item.placed_first : "")));

    var where = cell("work-item-state");
    where.appendChild(make("span", "state-word", state.name));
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
      other.appendChild(link(item.after));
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

  // chosen takes a change to the filter: kept, drawn, and the finished items
  // asked for where the change shows some.
  function chosen() {
    keep(filterKey, JSON.stringify(choices));
    limit = pageOf;
    readFinished(kept(storageKey));
    draw();
    drawMenu();
  }

  function button(id, words, press) {
    var made = make("button", "decide-quiet", words);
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
    foot.appendChild(button("filter-first", "Back to the first setting", function () {
      choices = { details: {}, priorities: {} };
    }));
    menu.appendChild(foot);
    menu.scrollTop = scrolled;
    if (focused && at(focused)) {
      at(focused).focus();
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
  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape" && !menu.hasAttribute("hidden")) {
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
      readFinished(kept(storageKey));
      draw();
    }
  });
  next.addEventListener("click", function () {
    var from = limit;
    limit += pageOf;
    draw();
    // The button may be gone, so the focus goes to the first row it added.
    var first = rows.children[from];
    if (first) {
      first.querySelector("a").focus();
    }
  });

  // ---- what the states mean -----------------------------------------------------------

  function defined(list, name, words) {
    list.appendChild(make("dt", "", name));
    list.appendChild(make("dd", "", words));
  }

  function drawStates() {
    var into = at("states-list");
    empty(into);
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
  }

  // The list opens from its link and from the address that link names.
  function openStates() {
    if (window.location.hash === "#states" && !states.open) {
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
  openStates();

  // ---- starting ------------------------------------------------------------------------

  function start(current) {
    generation += 1;
    finishedUnderWay = false;
    setHidden(switchToken, false);
    show(reading ? "ready" : "loading");
    read(current);
  }

  var held = kept(storageKey);
  if (held !== "") {
    start(held);
  } else {
    askForToken("");
  }
})();
