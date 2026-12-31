// The filter on the documents, one piece of code for the tree beside a document
// and the Design Documents list: a menu of choices with their counts, one line
// saying what is shown, and a button that clears it. What each choice counts,
// what matches and the line's words are the read model's, from
// /api/document-filter; this only asks and draws.
//
// What is chosen is part of the page's address (?show=planned,behind), so a
// link shows the same, and is kept in the browser under place, one key for each
// of the two pages. An address that names choices goes before what was kept.
// Where the answer cannot be had, the line says so and nothing is hidden.

var documentFilter = (function () {
  "use strict";

  // make is one page's filter. page holds root, the address its readings sit
  // under; place, the key its choices are kept under; token, which gives the
  // token; and changed, called whenever what is shown may differ.
  function make(page) {
    var button = document.getElementById("document-filter");
    var menu = document.getElementById("document-filter-menu");
    var says = document.getElementById("document-filter-says");
    var clearIt = document.getElementById("document-filter-clear");
    // The names of the documents that could not be told, which the line's own
    // last words open.
    var untold = document.createElement("ul");
    untold.id = "document-filter-untold";
    untold.className = "document-filter-untold";
    untold.hidden = true;
    says.parentNode.insertBefore(untold, says.nextSibling);
    var boxes = {};
    var asked = 0;
    var answer = null;
    var drawn = "";
    var chosen = first();

    function first() {
      var named = new URLSearchParams(window.location.search).get("show");
      if (named === null) {
        try {
          named = window.localStorage.getItem(page.place);
        } catch (error) {
          // Storage refused: the page starts with every document shown.
        }
      }
      return (named || "").split(",").filter(Boolean);
    }

    function keep() {
      try {
        if (chosen.length > 0) {
          window.localStorage.setItem(page.place, chosen.join(","));
        } else {
          window.localStorage.removeItem(page.place);
        }
      } catch (error) {
        // Storage refused: the choice is held in the address alone.
      }
      var here = window.location;
      var now = here.pathname + here.search + here.hash;
      if (address(now) !== now) {
        window.history.replaceState(null, "", address(now));
      }
    }

    // address is a page's address with the filter in it, or without one where
    // nothing is chosen, and the rest of it as it was.
    function address(to) {
      var parts = /^([^?#]*)(\?[^#]*)?(#.*)?$/.exec(to);
      var query = new URLSearchParams(parts[2] || "");
      query.delete("show");
      var rest = query.toString();
      var show = chosen.length > 0 ? "show=" + chosen.map(encodeURIComponent).join(",") : "";
      var all = [rest, show].filter(Boolean).join("&");
      return parts[1] + (all ? "?" + all : "") + (parts[3] || "");
    }

    function choose(state, on) {
      chosen = chosen.filter(function (each) { return each !== state; });
      if (on) {
        chosen.push(state);
      }
      keep();
      read();
    }

    function clearAll() {
      chosen = [];
      keep();
      read();
      button.focus();
    }

    // read asks what the choices show. It never fails: an answer that cannot be
    // had is said on the line, and shows every document.
    function read() {
      asked += 1;
      var mine = asked;
      return fetch(page.root + "api/document-filter?show=" + encodeURIComponent(chosen.join(",")), {
        headers: { Accept: "application/json", Authorization: "Bearer " + page.token() },
        cache: "no-store"
      }).then(function (response) {
        return response.json().then(function (body) {
          if (!response.ok) {
            throw new Error((body && body.error) || (response.status + " " + response.statusText));
          }
          return body;
        });
      }).then(function (body) {
        take(mine, body, "");
      }).catch(function (error) {
        take(mine, null, error.message);
      });
    }

    function take(mine, body, problem) {
      if (mine !== asked) {
        return;
      }
      answer = body;
      if (body) {
        // A choice an address names that there is none of is let go of.
        chosen = body.shown;
        keep();
      }
      var words = body ? body.says + "." : "The filter could not be read (" + problem + "), so nothing is hidden.";
      say(words, (body && body.untold) || [], body ? body.untold_says : "");
      clearIt.hidden = chosen.length === 0;
      button.textContent = chosen.length > 0 ? "Filter (" + chosen.length + " chosen)" : "Filter";
      draw();
      var now = JSON.stringify([words, body && body.shown, body && body.matches, body && body.untold]);
      if (now !== drawn) {
        drawn = now;
        page.changed();
      }
    }

    // say writes the line, and how many documents could not be told as a button
    // that opens their names. It is left alone while it says the same, so it is
    // not heard twice and the keyboard stays where it is.
    var said = "";
    function say(words, documents, why) {
      var now = JSON.stringify([words, documents, why]);
      if (now === said) {
        return;
      }
      said = now;
      says.textContent = words;
      untold.textContent = "";
      untold.hidden = true;
      if (documents.length === 0) {
        return;
      }
      var opens = document.createElement("button");
      opens.type = "button";
      opens.className = "fold";
      opens.textContent = why + ".";
      opens.setAttribute("aria-expanded", "false");
      opens.setAttribute("aria-controls", untold.id);
      opens.addEventListener("click", function () {
        untold.hidden = !untold.hidden;
        opens.setAttribute("aria-expanded", String(!untold.hidden));
      });
      says.appendChild(document.createTextNode(" "));
      says.appendChild(opens);
      documents.forEach(function (each) {
        var link = untold.appendChild(document.createElement("li")).appendChild(document.createElement("a"));
        link.href = address(pageAddress.under(page.root, each.address));
        link.textContent = each.title || each.id;
      });
    }

    // draw brings the menu up to date in place, so the keyboard stays where it is.
    function draw() {
      ((answer && answer.choices) || []).forEach(function (choice, at, all) {
        var box = boxes[choice.state];
        if (!box) {
          if (at === 0 || choice.narrows && !all[at - 1].narrows) {
            menu.appendChild(document.createElement("h3")).textContent = choice.narrows ? "And of those, only" : "Show documents that are";
          }
          var label = menu.appendChild(document.createElement("label"));
          label.className = "check";
          box = boxes[choice.state] = { input: document.createElement("input"), count: document.createElement("span") };
          box.input.type = "checkbox";
          box.input.id = "show-" + choice.state;
          box.input.addEventListener("change", function () { choose(choice.state, box.input.checked); });
          box.count.className = "work-items-count";
          label.appendChild(box.input);
          label.appendChild(document.createElement("span")).textContent = choice.says;
          label.appendChild(box.count);
        }
        box.count.textContent = String(choice.count);
        box.input.checked = chosen.indexOf(choice.state) >= 0;
      });
    }

    function open(shown) {
      menu.hidden = !shown;
      button.setAttribute("aria-expanded", String(shown));
    }

    button.addEventListener("click", function () { open(menu.hidden); });
    clearIt.addEventListener("click", clearAll);
    document.addEventListener("pointerdown", function (event) {
      if (!menu.contains(event.target) && event.target !== button) {
        open(false);
      }
    });
    document.addEventListener("keydown", function (event) {
      if (event.key === "Escape" && !menu.hidden) {
        open(false);
        button.focus();
      }
    });

    function on() {
      return !!answer && answer.shown.length > 0;
    }

    function among(list, id) {
      return !!list && list.indexOf(id) >= 0;
    }

    return {
      read: read,
      address: address,
      // shown is what is chosen, as an address says it.
      shown: function () { return chosen.join(","); },
      on: on,
      // holds says a document is shown for itself: it matches, or whether it
      // does could not be told.
      holds: function (id) {
        return !on() || among(answer.matches, id) || (answer.untold || []).some(function (each) { return each.id === id; });
      }
    };
  }

  return { make: make };
})();
