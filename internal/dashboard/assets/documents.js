// The Design Documents page's script: hold the token, read /api/documents with
// it, and list every document that covers code, grouped as needs update, then
// needs review, then current, with current hidden until asked for. Above them
// it lists the documents epic mode keeps waiting, with who has to act next.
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
// still building its first, it asks again sooner.

(function () {
  "use strict";

  var storageKey = "yoyo-dashboard-token";
  var every = 60000;
  var soon = 10000;

  var page = document.getElementById("page");
  var signin = document.getElementById("signin");
  var signinNote = document.getElementById("signin-note");
  var tokenField = document.getElementById("token");
  var switchToken = document.getElementById("switch-token");
  var groups = document.getElementById("documents-groups");
  var showCurrent = document.getElementById("documents-current");

  var reading = null;
  var timer = null;
  var generation = 0;

  var headings = {
    "needs update": "Needs update: the last check found it untrue",
    "needs review": "Needs review: the code moved, or it was never checked",
    "current": "Current: nothing it covers changed since it was last checked"
  };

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
    fetch("/api/documents", {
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
    text("observed-at", new Date(reading.observed_at).toLocaleString());
    var documents = reading.documents || [];
    text("documents-summary", documents.length === 0
      ? "No document records the code it covers yet, so there is nothing to keep true."
      : plural(reading.needs_update, "document needs", "documents need") + " an update, " +
        plural(reading.needs_review, "needs", "need") + " a review, and " +
        plural(reading.current, "is", "are") + " current, at commit " + String(reading.commit).slice(0, 12) + "." +
        (reading.uncovered_code > 0
          ? " " + plural(reading.uncovered_code, "code file has", "code files have") +
            " no part description; yoyo document uncovered lists them."
          : ""));
    var links = document.getElementById("documents-links");
    links.textContent = reading.link_problem ? "There are no Open links: " + reading.link_problem : "";
    setHidden(links, !reading.link_problem);

    empty(groups);
    drawHeld();
    ["needs update", "needs review", "current"].forEach(function (state) {
      if (state === "current" && !showCurrent.checked) {
        return;
      }
      var members = documents.filter(function (each) { return each.state === state; });
      if (members.length === 0) {
        return;
      }
      var group = make("section", "documents-group");
      group.appendChild(make("h3", "", headings[state] + " (" + members.length + ")"));
      var list = make("ul", "documents-list");
      members.forEach(function (each) { list.appendChild(entry(each)); });
      group.appendChild(list);
      groups.appendChild(group);
    });
  }

  // The documents epic mode keeps waiting because they serve none of the open
  // epics, above needs update, each with who has to act next in words.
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
      var item = make("li", "document-entry document-kept-waiting");
      var title = make("p");
      // A document the operator answered to keep names nobody to act.
      if (each.kept) {
        title.appendChild(make("span", "document-state", "kept by your answer"));
      } else {
        title.appendChild(make("span", "document-state", "kept waiting"));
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

  function entry(each) {
    var item = make("li", "document-entry document-" + each.state.replace(" ", "-"));
    var title = make("p");
    // Built is shown first, in square brackets so it reads as words on a
    // screen that shows no style.
    if (each.built) {
      title.appendChild(make("span", "document-built", "[" + each.built + "]"));
      title.appendChild(document.createTextNode(" "));
    }
    title.appendChild(make("span", "document-state", each.state));
    title.appendChild(make("strong", "", each.title));
    title.appendChild(document.createTextNode(" (" + each.kind + ") "));
    title.appendChild(make("span", "document-path", each.path));
    item.appendChild(title);
    if (each.late_days > 0 || each.changes > 0) {
      item.appendChild(make("p", "", plural(each.late_days, "day", "days") + " late, with " +
        plural(each.changes, "commit", "commits") + " to the code it covers since it was last checked."));
    }
    item.appendChild(make("p", "", "Last check: " + each.finding + "."));
    var actions = make("p");
    if (each.compare_url) {
      actions.appendChild(link(each.compare_url, "Compare the changes since"));
    }
    if (each.open_url) {
      if (actions.firstChild) {
        actions.appendChild(document.createTextNode(" · "));
      }
      actions.appendChild(link(each.open_url, "Open in " + (reading.editor === "cursor" ? "Cursor" : "VS Code")));
    }
    if (actions.firstChild) {
      item.appendChild(actions);
    }
    return item;
  }

  function link(address, words) {
    var anchor = make("a", "page-link", words);
    anchor.setAttribute("href", address);
    anchor.setAttribute("rel", "noopener noreferrer");
    return anchor;
  }

  showCurrent.addEventListener("change", function () {
    if (reading) {
      draw();
    }
  });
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
