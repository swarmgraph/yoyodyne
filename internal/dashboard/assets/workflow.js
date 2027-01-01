// The Workflow page's script: hold the token, read /api/workflow with it, and
// place the picture of who hands work to whom that the answer carries.
//
// Every position and every word comes from the reading (internal/workflow/
// drawing, page.go); nothing here says which roles there are or what they hand
// on. The answer holds the picture along each path in two arrangements, wide
// and in one column, and the window's width chooses. The page changes nothing.
//
// The reader follows a path one arrow at a time. walk is the arrows chosen so
// far, the last being the one marked. Choosing an arrow that leaves the box the
// last one reached adds to the walk, so Back retraces it, and choosing any other
// starts a new one. The picture, the list under it and the buttons all choose
// through choose(), so they cannot come to differ.
//
// Below the roles stand the steps of a run, drawn the same way from the same
// answer. They are read and not followed, so nothing in them is pressed.
//
// The token is held as the other pages hold it (dashboard.js), every value goes
// into the page through textContent or an attribute, and nothing sets a style.

(function () {
  "use strict";

  // The address this page and its readings sit under (page-address.js).
  var root = pageAddress.root(window.location && window.location.pathname, 0);

  var storageKey = "yoyo-dashboard-token";
  // Each factory the one dashboard shows keeps a path of its own.
  var pathKey = "yoyo-workflow-path:" + root;
  var soon = 10000;
  var drawnIn = "http://www.w3.org/2000/svg";

  var signin = document.getElementById("signin");
  var tokenField = document.getElementById("token");
  var switchToken = document.getElementById("switch-token");
  var picker = document.getElementById("workflow-path");
  var picture = document.getElementById("workflow-picture");
  var list = document.getElementById("workflow-list");
  var choices = document.getElementById("workflow-choices");
  var back = document.getElementById("workflow-back");
  var next = document.getElementById("workflow-next");
  var reset = document.getElementById("workflow-reset");
  var narrow = window.matchMedia("(max-width: 639px)");

  var reading = null;
  var sheet = null;
  var boxes = {};
  var arrows = {};
  var walk = [];
  // place is where the reader last chose an arrow, which is where Next and Back
  // bring the marked one into view.
  var place = picture;
  var timer = null;
  var generation = 0;
  // landed is whether the page has gone to the heading its address names, which
  // the browser could not do while the page was still reading.
  var landed = false;

  function text(id, words) {
    document.getElementById(id).textContent = words;
  }

  function show(state) {
    document.getElementById("page").setAttribute("data-state", state);
  }

  function empty(element) {
    while (element.firstChild) {
      element.removeChild(element.firstChild);
    }
  }

  function make(tag, className, words) {
    var element = document.createElement(tag);
    if (className) {
      element.setAttribute("class", className);
    }
    element.textContent = words || "";
    return element;
  }

  function draw(tag, attributes, parent) {
    var element = document.createElementNS(drawnIn, tag);
    Object.keys(attributes).forEach(function (name) {
      element.setAttribute(name, attributes[name]);
    });
    parent.appendChild(element);
    return element;
  }

  // ---- what the browser keeps ------------------------------------------------

  function kept(key) {
    try {
      return window.localStorage.getItem(key) || "";
    } catch (error) {
      return "";
    }
  }

  function keep(key, value) {
    try {
      if (value) {
        window.localStorage.setItem(key, value);
      } else {
        window.localStorage.removeItem(key);
      }
    } catch (error) {
      // Storage refused: it is held for this page load only.
    }
  }

  function askForToken(note) {
    generation += 1;
    window.clearTimeout(timer);
    switchToken.hidden = true;
    text("signin-note", note || "");
    tokenField.value = "";
    show("signin");
    tokenField.focus();
  }

  // ---- reading ---------------------------------------------------------------

  function read(current) {
    var mine = generation;
    fetch(root + "api/workflow", {
      headers: { Accept: "application/json", Authorization: "Bearer " + current },
      cache: "no-store"
    })
      .then(function (response) {
        if (response.status === 401) {
          keep(storageKey, "");
          askForToken("that is not the token this dashboard printed when it started");
          return null;
        }
        return response.json().then(function (body) {
          if (!response.ok) {
            throw new Error((body && body.error) || (response.status + " " + response.statusText));
          }
          return body;
        }, function () {
          throw new Error(pageWords.unreadable);
        });
      })
      .then(function (body) {
        if (body && mine === generation) {
          reading = body;
          open();
        }
      })
      .catch(function (error) {
        if (mine !== generation) {
          return;
        }
        text("problem", error.name === "TypeError" ? pageWords.unreachable : error.message);
        text("remedy", "This page asks again in ten seconds; reloading it asks now.");
        show("error");
        timer = window.setTimeout(function () { read(current); }, soon);
      });
  }

  // ---- the picture and the list ----------------------------------------------

  function open() {
    show("ready");
    var observed = document.getElementById("observed-at");
    observed.textContent = pageWords.moment(reading.observed_at);
    observed.setAttribute("datetime", reading.observed_at);
    text("workflow-from", reading.drawn_from);
    text("workflow-outline", reading.outline);
    empty(picker);
    reading.paths.forEach(function (path) {
      picker.appendChild(make("option", "", path.name));
    });
    // A path this configuration no longer has anything on is not offered, and
    // the page then opens on the first, as it does for a new reader.
    var wanted = kept(pathKey);
    var offered = reading.paths.some(function (path) { return path.name === wanted; });
    picker.value = offered ? wanted : reading.paths[0].name;
    paragraphs("steps-notes", reading.steps.notes);
    paragraphs("steps-under", reading.steps.under);
    text("steps-outline", reading.steps.outline);
    arrangeAgain();
    drawSteps();
    var named = document.getElementById(window.location.hash.slice(1));
    if (named && !landed) {
      named.scrollIntoView();
      named.focus({ preventScroll: true });
    }
    landed = true;
  }

  function paragraphs(id, all) {
    var element = document.getElementById(id);
    empty(element);
    all.forEach(function (words) { element.appendChild(make("p", "", words)); });
  }

  function arrangeAgain() {
    var path = reading.paths[picker.selectedIndex];
    sheet = narrow.matches ? path.narrow : path.wide;
    text("workflow-left", path.says);
    boxes = {};
    arrows = {};
    sheet.boxes.forEach(function (box) { boxes[box.id] = box; });
    sheet.arrows.forEach(function (arrow) { arrows[arrow.id] = arrow; });
    drawPicture();
    drawList();
    mark();
  }

  // leaving is the arrows that leave a box, in the order they are drawn.
  function leaving(box) {
    return sheet.arrows.filter(function (arrow) { return arrow.from === box; });
  }

  function sentence(arrow) {
    var from = boxes[arrow.from].called;
    return from.charAt(0).toUpperCase() + from.slice(1) + " hands to " + boxes[arrow.to].called + ": " + arrow.words;
  }

  function lines(of, group) {
    of.lines.forEach(function (line) {
      draw("text", { "class": line.kind, x: line.x, y: line.y, "font-size": line.size }, group).textContent = line.words;
    });
  }

  function drawPicture() {
    drawSheet(sheet, picture, "roles", sentence, function (id) { choose(id, picture); });
  }

  // drawSteps draws no picture where the steps could not be read, which the
  // notes over it then say.
  function drawSteps() {
    var steps = narrow.matches ? reading.steps.narrow : reading.steps.wide;
    var into = document.getElementById("steps-picture");
    into.hidden = steps.boxes.length === 0;
    var called = {};
    steps.boxes.forEach(function (box) { called[box.id] = box.called; });
    drawSheet(steps, into, "steps", function (arrow) { return called[arrow.from] + " " + arrow.lead + ": " + arrow.words; }, null);
  }

  // drawSheet draws every line first, so that none strikes through words, and
  // then each box followed by the words of the arrows that leave it. That is
  // the order Tab goes through them. An arrow is a button where pressed is given.
  function drawSheet(sheet, into, heading, says, pressed) {
    empty(into);
    var svg = draw("svg", { width: sheet.width, height: sheet.height, viewBox: "0 0 " + sheet.width + " " + sheet.height,
      role: "group", "aria-labelledby": heading }, into);
    var head = draw("marker", { id: heading + "-head", viewBox: "0 0 8 8", refX: 8, refY: 4, markerWidth: 8, markerHeight: 8,
      markerUnits: "userSpaceOnUse", orient: "auto" }, draw("defs", {}, svg));
    draw("path", { "class": "head", d: "M0 0L8 4L0 8z" }, head);
    sheet.arrows.forEach(function (arrow) {
      var line = draw("g", { "class": "line", "data-line": arrow.id, "aria-hidden": "true" }, svg);
      if (pressed) {
        draw("path", { "class": "wide-line", d: arrow.route }, line);
        line.addEventListener("click", function () { pressed(arrow.id); });
      }
      draw("path", { d: arrow.route, "marker-end": "url(#" + heading + "-head)" }, line);
    });
    sheet.boxes.forEach(function (box) {
      var drawn = draw("g", { "class": "box", "data-box": box.id, tabindex: 0, role: "img", "aria-label": box.says }, svg);
      draw("rect", { x: box.x, y: box.y, width: box.w, height: box.h, rx: 8 }, drawn);
      lines(box, drawn);
      sheet.arrows.filter(function (arrow) { return arrow.from === box.id; }).forEach(function (arrow) {
        var label = draw("g", { "class": "arrow", "data-arrow": arrow.id, tabindex: 0, role: pressed ? "button" : "img", "aria-label": says(arrow) }, svg);
        draw("rect", { x: arrow.x, y: arrow.y, width: arrow.w, height: arrow.h }, label);
        lines(arrow, label);
        if (!pressed) {
          return;
        }
        label.addEventListener("click", function () { pressed(arrow.id); });
        label.addEventListener("keydown", function (event) {
          if (event.key === "Enter" || event.key === " ") {
            event.preventDefault();
            pressed(arrow.id);
          }
        });
      });
    });
  }

  function drawList() {
    empty(list);
    sheet.boxes.forEach(function (box) {
      var out = leaving(box.id);
      if (out.length === 0) {
        return;
      }
      list.appendChild(make("h4", "", box.heading));
      var rows = list.appendChild(make("ul"));
      out.forEach(function (arrow) {
        var button = make("button", "", "to " + boxes[arrow.to].called + ": " + arrow.words);
        button.setAttribute("type", "button");
        button.setAttribute("data-arrow", arrow.id);
        button.addEventListener("click", function () { choose(arrow.id, list); });
        rows.appendChild(make("li")).appendChild(button);
      });
    });
  }

  // ---- following a path --------------------------------------------------------

  function chosen() {
    return arrows[walk[walk.length - 1]];
  }

  // onward is the arrows Next offers: those that leave the box reached, or,
  // before any is chosen, those that leave the first box that has one.
  function onward() {
    if (chosen()) {
      return leaving(chosen().to);
    }
    return sheet.arrows.length ? leaving(sheet.boxes.filter(function (box) { return leaving(box.id).length > 0; })[0].id) : [];
  }

  function choose(id, from) {
    place = from;
    var last = chosen();
    if (!last || last.id !== id) {
      walk = last && last.to === arrows[id].from ? walk.concat(id) : [id];
    }
    mark();
  }

  // visited is whether the walk had been to the box its last arrow reaches.
  function visited() {
    var reached = chosen().to;
    return walk.some(function (id, at) {
      return arrows[id].from === reached || (at < walk.length - 1 && arrows[id].to === reached);
    });
  }

  function says() {
    var arrow = chosen();
    if (!arrow) {
      return "No arrow is chosen. Choose one in the picture or the list, or press Next to start where the path does.";
    }
    var words = "Chosen: " + sentence(arrow) + ".";
    if (visited()) {
      words += " This comes back to " + boxes[arrow.to].called + ", where you have already been.";
    }
    if (leaving(arrow.to).length === 0) {
      words += " No further arrow on this path leaves " + boxes[arrow.to].called + ".";
    }
    return words;
  }

  // mark brings the picture, the list and the buttons to the walk, in place, so
  // the keyboard stays where it is.
  function mark() {
    var id = chosen() ? chosen().id : "";
    document.querySelectorAll("#workflow [data-arrow]").forEach(function (each) {
      each.setAttribute("aria-pressed", String(each.getAttribute("data-arrow") === id));
    });
    picture.querySelectorAll("[data-line]").forEach(function (each) {
      each.setAttribute("class", each.getAttribute("data-line") === id ? "line chosen" : "line");
    });
    text("workflow-says", says());
    off(back, walk.length === 0);
    off(reset, walk.length === 0);
    off(next, onward().length === 0);
    empty(choices);
    choices.hidden = true;
  }

  function off(button, is) {
    if (is) {
      pageWords.turnOff(button);
    } else {
      pageWords.turnOn(button);
    }
  }

  // bringIntoView shows the marked arrow where the reader is choosing. It moves
  // at once, so there is no movement to ask for less of.
  function bringIntoView() {
    var marked = place.querySelector("[data-arrow][aria-pressed=true]");
    if (marked) {
      marked.scrollIntoView({ block: "center", inline: "center" });
    }
  }

  function press(button, act) {
    button.addEventListener("click", function () {
      if (!pageWords.isOff(button)) {
        act();
      }
    });
  }

  press(next, function () {
    var offered = onward();
    if (offered.length === 1) {
      choose(offered[0].id, place);
      bringIntoView();
      return;
    }
    empty(choices);
    choices.appendChild(make("p", "", "More than one arrow leaves " + boxes[offered[0].from].called + ". Choose one:"));
    offered.forEach(function (arrow) {
      var button = make("button", "", "to " + boxes[arrow.to].called + ": " + arrow.words);
      button.setAttribute("type", "button");
      button.addEventListener("click", function () {
        choose(arrow.id, place);
        next.focus();
        bringIntoView();
      });
      choices.appendChild(button);
    });
    choices.hidden = false;
    choices.querySelector("button").focus();
  });

  press(back, function () {
    walk = walk.slice(0, -1);
    mark();
    bringIntoView();
  });

  press(reset, function () {
    walk = [];
    mark();
  });

  document.getElementById("workflow").addEventListener("keydown", function (event) {
    if (event.key !== "Escape") {
      return;
    }
    if (!choices.hidden) {
      choices.hidden = true;
      next.focus();
    } else if (walk.length > 0) {
      walk = [];
      mark();
    }
  });

  // What the keyboard reaches going up the page would stop behind the bar, which
  // stays at the top, so the page moves on until it stands below it.
  document.getElementById("workflow").addEventListener("focusin", function (event) {
    var bar = document.getElementById("workflow-follow");
    var hidden = bar.getBoundingClientRect().bottom - event.target.getBoundingClientRect().top;
    if (hidden > 0 && (picture.contains(event.target) || list.contains(event.target)) && event.target.matches(":focus-visible")) {
      window.scrollBy(0, -hidden - 8);
    }
  });

  picker.addEventListener("change", function () {
    walk = [];
    place = picture;
    keep(pathKey, picker.value);
    arrangeAgain();
  });

  narrow.addEventListener("change", function () {
    if (reading) {
      arrangeAgain();
      drawSteps();
    }
  });

  // ---- starting ----------------------------------------------------------------

  function start(current) {
    generation += 1;
    window.clearTimeout(timer);
    switchToken.hidden = false;
    show("loading");
    read(current);
  }

  switchToken.addEventListener("click", function () {
    keep(storageKey, "");
    askForToken("The token this page held has been cleared. Paste the token to use instead.");
  });

  signin.addEventListener("submit", function (event) {
    event.preventDefault();
    var entered = tokenField.value.trim();
    if (entered) {
      keep(storageKey, entered);
      start(entered);
    }
  });

  if (kept(storageKey)) {
    start(kept(storageKey));
  } else {
    askForToken("");
  }
})();
