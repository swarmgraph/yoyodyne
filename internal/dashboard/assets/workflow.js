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
// The reader may also check boxes, and then only the arrows of the path that
// leave or reach a checked one are drawn. whole is the path as the reading has
// it and sheet is what is drawn of it, so everything that goes by sheet follows
// the filter. What is left keeps its place. checkOnly() is the one way in.
//
// Choosing a box opens the panel on it, beside the wide picture and under the
// box in the one column, which is then drawn in two pieces with the panel
// between them. Escape or Close returns the keyboard to the box.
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
  var rolesKey = "yoyo-workflow-roles:" + root;
  var soon = 10000;
  var drawnIn = "http://www.w3.org/2000/svg";

  var signin = document.getElementById("signin");
  var tokenField = document.getElementById("token");
  var switchToken = document.getElementById("switch-token");
  var picker = document.getElementById("workflow-path");
  var roleList = document.getElementById("workflow-roles");
  var clear = document.getElementById("workflow-clear");
  var widen = document.getElementById("workflow-widen");
  var picture = document.getElementById("workflow-picture");
  var list = document.getElementById("workflow-list");
  var choices = document.getElementById("workflow-choices");
  var back = document.getElementById("workflow-back");
  var next = document.getElementById("workflow-next");
  var reset = document.getElementById("workflow-reset");
  var stage = document.getElementById("workflow-stage");
  var panel = document.getElementById("workflow-panel");
  var parts = document.getElementById("workflow-panel-parts");
  var shut = document.getElementById("workflow-panel-close");
  var narrow = window.matchMedia("(max-width: 639px)");

  var reading = null;
  var whole = null;
  var sheet = null;
  var boxes = {};
  var arrows = {};
  var walk = [];
  // checked is the identifiers of the checked boxes, in the order of the boxes.
  var checked = [];
  // ended is why following stopped by itself, until the reader goes on.
  var ended = "";
  // opened is the box the panel is open on, or nothing.
  var opened = "";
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
    openRoles();
    // The box the panel was open on may not be in this reading.
    opened = "";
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
    var last = chosen();
    var said = last ? sentence(last) : "";
    whole = narrow.matches ? path.narrow : path.wide;
    sheet = { width: whole.width, height: whole.height, boxes: whole.boxes, arrows: whole.arrows.filter(passes) };
    boxes = {};
    arrows = {};
    sheet.boxes.forEach(function (box) { boxes[box.id] = box; });
    sheet.arrows.forEach(function (arrow) { arrows[arrow.id] = arrow; });
    if (last && !arrows[last.id]) {
      walk = [];
      ended = "Following has ended, because the arrow chosen is no longer drawn: " + said + ".";
    }
    // Back goes no further than the last arrow that is no longer drawn.
    walk = walk.slice(walk.reduce(function (from, id, at) { return arrows[id] ? from : at + 1; }, 0));
    countArrows(path);
    // Drawing again moves the panel, which would lose the keyboard from it.
    var held = panel.contains(document.activeElement);
    drawPicture();
    drawList();
    mark();
    if (held) {
      panel.focus({ preventScroll: true });
    }
  }

  // ---- the arrows to and from checked boxes ------------------------------------

  function passes(arrow) {
    return checked.length === 0 || checked.indexOf(arrow.from) >= 0 || checked.indexOf(arrow.to) >= 0;
  }

  function startUpper(words) {
    return words.charAt(0).toUpperCase() + words.slice(1);
  }

  // openRoles makes the list of boxes to check, and checks those kept from
  // before. They are kept with what they were called, so that one this
  // configuration no longer has can be named.
  function openRoles() {
    var wanted = [];
    try {
      wanted = JSON.parse(kept(rolesKey) || "[]").filter(function (each) { return each && each.id && each.called; });
    } catch (error) {
      // Not something this page wrote, so nothing is checked.
    }
    var here = reading.paths[0].wide.boxes;
    var gone = wanted.filter(function (each) { return !here.some(function (box) { return box.id === each.id; }); });
    empty(roleList);
    here.forEach(function (box) {
      var label = make("label", "check");
      var tick = label.appendChild(make("input"));
      tick.setAttribute("type", "checkbox");
      tick.setAttribute("value", box.id);
      label.appendChild(document.createTextNode(" " + startUpper(box.called)));
      tick.addEventListener("change", function () { checkOnly(ticked()); });
      roleList.appendChild(label);
    });
    keepChecked(wanted.map(function (each) { return each.id; }));
    text("workflow-dropped", gone.map(function (each) {
      return startUpper(each.called) + " is no longer in the configuration, so it is no longer checked.";
    }).join(" "));
  }

  function ticks() {
    return Array.prototype.slice.call(roleList.querySelectorAll("input"));
  }

  function ticked() {
    return ticks().filter(function (tick) { return tick.checked; }).map(function (tick) { return tick.value; });
  }

  function keepChecked(ids) {
    ticks().forEach(function (tick) { tick.checked = ids.indexOf(tick.value) >= 0; });
    checked = ticked();
    var named = reading.paths[0].wide.boxes.filter(function (box) { return checked.indexOf(box.id) >= 0; });
    keep(rolesKey, named.length ? JSON.stringify(named.map(function (box) { return { id: box.id, called: box.called }; })) : "");
    off(clear, checked.length === 0);
  }

  // checkOnly checks these boxes and no other, and draws what that leaves.
  function checkOnly(ids) {
    ended = "";
    text("workflow-dropped", "");
    keepChecked(ids);
    arrangeAgain();
  }

  function countArrows(path) {
    var drawn = sheet.arrows.length;
    // The last path is every handoff (drawing.Offered).
    var every = reading.paths[reading.paths.length - 1];
    var more = checked.length ? every.wide.arrows.filter(passes).length - drawn : 0;
    widen.hidden = more === 0;
    if (checked.length === 0) {
      text("workflow-left", path.says);
      return;
    }
    var names = checked.map(function (id) { return boxes[id].called; });
    var them = (names.length > 1 ? names.slice(0, -1).join(", ") + " or " : "") + names[names.length - 1];
    var along = path === every ? "" : " on this path";
    var words = drawn === 0 ? "No arrow" + along + " leaves or reaches " + them + "." :
      (drawn === 1 ? "1 arrow is" : drawn + " arrows are") + " drawn: every one" + along + " that leaves or reaches " + them + ".";
    if (path !== every) {
      words += more === 0 ? " There are none on other paths." :
        " " + more + (drawn ? " more" : "") + (more === 1 ? " is on another path." : " are on other paths.");
    }
    text("workflow-left", words);
  }

  // leaving is the arrows that leave a box, in the order they are drawn.
  function leaving(box) {
    return sheet.arrows.filter(function (arrow) { return arrow.from === box; });
  }

  function sentence(arrow) {
    return startUpper(boxes[arrow.from].called) + " hands to " + boxes[arrow.to].called + ": " + arrow.words;
  }

  function lines(of, group) {
    of.lines.forEach(function (line) {
      draw("text", { "class": line.kind, x: line.x, y: line.y, "font-size": line.size }, group).textContent = line.words;
    });
  }

  // drawPicture draws the roles. cut is how far down the one column the panel
  // stands, which then has a piece of the picture on each side of it.
  function drawPicture() {
    empty(picture);
    var under = opened && narrow.matches;
    var cut = under ? boxes[opened].y + boxes[opened].h + 1 : sheet.height;
    var svg = piece(sheet, picture, "roles", 0, cut);
    var below = null;
    panel.hidden = !opened;
    stage.setAttribute("class", opened && !under ? "workflow-beside" : "");
    if (under) {
      picture.appendChild(panel);
      below = piece(sheet, picture, "roles", cut, sheet.height);
    } else {
      stage.appendChild(panel);
    }
    drawSheet(sheet, function (y) { return y < cut ? svg : below; }, "roles", sentence, {
      arrow: function (id) { choose(id, picture); },
      box: function (id) {
        if (opened === id) {
          closeBox();
        } else {
          openBox(id);
        }
      }
    });
  }

  // drawSteps draws no picture where the steps could not be read, which the
  // notes over it then say.
  function drawSteps() {
    var steps = narrow.matches ? reading.steps.narrow : reading.steps.wide;
    var into = document.getElementById("steps-picture");
    into.hidden = steps.boxes.length === 0;
    empty(into);
    var svg = piece(steps, into, "steps", 0, steps.height);
    var called = {};
    steps.boxes.forEach(function (box) { called[box.id] = box.called; });
    drawSheet(steps, function () { return svg; }, "steps", function (arrow) { return called[arrow.from] + " " + arrow.lead + ": " + arrow.words; }, null);
  }

  // drawSheet draws every line first, so that none strikes through words, and
  // then each box followed by the words of the arrows that leave it. That is
  // the order Tab goes through them. at is the piece something at a height
  // stands in. The boxes and arrows are buttons where pressed is given.
  function drawSheet(sheet, at, heading, says, pressed) {
    var head = draw("marker", { id: heading + "-head", viewBox: "0 0 8 8", refX: 8, refY: 4, markerWidth: 8, markerHeight: 8,
      markerUnits: "userSpaceOnUse", orient: "auto" }, draw("defs", {}, at(0)));
    draw("path", { "class": "head", d: "M0 0L8 4L0 8z" }, head);
    sheet.arrows.forEach(function (arrow) {
      var line = draw("g", { "class": "line", "data-line": arrow.id, "aria-hidden": "true" }, at(arrow.y));
      if (pressed) {
        draw("path", { "class": "wide-line", d: arrow.route }, line);
        line.addEventListener("click", function () { pressed.arrow(arrow.id); });
      }
      draw("path", { d: arrow.route, "marker-end": "url(#" + heading + "-head)" }, line);
    });
    var role = pressed ? "button" : "img";
    sheet.boxes.forEach(function (box) {
      var drawn = draw("g", { "class": "box", "data-box": box.id, tabindex: 0, role: role, "aria-label": box.says }, at(box.y));
      draw("rect", { x: box.x, y: box.y, width: box.w, height: box.h, rx: 8 }, drawn);
      lines(box, drawn);
      if (pressed) {
        drawn.setAttribute("aria-controls", "workflow-panel");
        onPress(drawn, function () { pressed.box(box.id); });
      }
      // A step is not a role to check, whatever its identifier.
      if (pressed && checked.indexOf(box.id) >= 0) {
        drawn.setAttribute("aria-label", "Checked. " + box.says);
        draw("path", { "class": "tick", d: "M" + (box.x + box.w - 19) + " " + (box.y + 8) + "l4 4l8 -8" }, drawn);
      }
      sheet.arrows.filter(function (arrow) { return arrow.from === box.id; }).forEach(function (arrow) {
        var label = draw("g", { "class": "arrow", "data-arrow": arrow.id, tabindex: 0, role: role, "aria-label": says(arrow) }, at(arrow.y));
        draw("rect", { x: arrow.x, y: arrow.y, width: arrow.w, height: arrow.h }, label);
        lines(arrow, label);
        if (pressed) {
          onPress(label, function () { pressed.arrow(arrow.id); });
        }
      });
    });
  }

  // piece is a picture from one height down to another.
  function piece(sheet, into, heading, from, to) {
    return draw("svg", { width: sheet.width, height: to - from, viewBox: "0 " + from + " " + sheet.width + " " + (to - from),
      role: "group", "aria-labelledby": heading }, into);
  }

  // onPress gives something drawn what a button has of itself.
  function onPress(drawn, act) {
    drawn.addEventListener("click", act);
    drawn.addEventListener("keydown", function (event) {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        act();
      }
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

  // ---- a box, opened -----------------------------------------------------------

  function drawnBox(id) {
    return Array.prototype.filter.call(picture.querySelectorAll("[data-box]"), function (each) {
      return each.getAttribute("data-box") === id;
    })[0];
  }

  // moved draws what opening or closing a box changes. Only the one column is
  // drawn again, since the wide picture stays as it is beside the panel.
  function moved() {
    if (narrow.matches) {
      drawPicture();
    } else {
      panel.hidden = !opened;
      stage.setAttribute("class", opened ? "workflow-beside" : "");
    }
    mark();
  }

  function openBox(id) {
    opened = id;
    text("workflow-panel-heading", reading.panels[id].heading);
    empty(parts);
    reading.panels[id].parts.forEach(function (part) {
      parts.appendChild(make("h4", "", part.title));
      var said = parts.appendChild(make("ul"));
      part.lines.forEach(function (line) {
        var row = said.appendChild(make("li"));
        row.appendChild(make(part.keys ? "code" : "span", "", line));
      });
    });
    moved();
    panel.scrollTop = 0;
    // The picture beside the panel is narrower, so the box may need bringing
    // back. A panel under its box starts no lower than half way down, and one
    // beside the end of the picture no higher than the bar.
    drawnBox(id).scrollIntoView({ block: "nearest", inline: "nearest" });
    panel.focus({ preventScroll: true });
    var top = panel.getBoundingClientRect().top;
    var low = top - window.innerHeight / 2;
    var high = top - document.getElementById("workflow-follow").getBoundingClientRect().bottom - 8;
    if (narrow.matches && low > 0) {
      window.scrollBy(0, low);
    } else if (high < 0) {
      window.scrollBy(0, high);
    }
  }

  function closeBox() {
    var left = opened;
    opened = "";
    moved();
    drawnBox(left).focus();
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

  // leftOut says how many arrows of this path leave a box and are not drawn.
  function leftOut(box) {
    var count = whole.arrows.filter(function (arrow) { return arrow.from === box && !arrows[arrow.id]; }).length;
    if (count === 0) {
      return "";
    }
    return " " + (count === 1 ? "1 arrow" : count + " arrows") + " on this path from " + boxes[box].called +
      (count === 1 ? " is" : " are") + " left out, because only arrows to and from the checked roles are drawn.";
  }

  function choose(id, from) {
    place = from;
    ended = "";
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
      var first = onward()[0];
      return (ended ? ended + " " : "") + (first ?
        "No arrow is chosen. Choose one in the picture or the list, or press Next to start " +
          (checked.length ? "at " + boxes[first.from].called + "." + leftOut(first.from) : "where the path does.") :
        "No arrow is drawn, so there is none to follow.");
    }
    var words = "Chosen: " + sentence(arrow) + ".";
    if (visited()) {
      words += " This comes back to " + boxes[arrow.to].called + ", where you have already been.";
    }
    if (leaving(arrow.to).length === 0) {
      words += leftOut(arrow.to) ? " No arrow that is drawn leaves " + boxes[arrow.to].called + "." :
        " No further arrow on this path leaves " + boxes[arrow.to].called + ".";
    }
    return words + leftOut(arrow.to);
  }

  // mark brings the picture, the list and the buttons to the walk, in place, so
  // the keyboard stays where it is.
  function mark() {
    var id = chosen() ? chosen().id : "";
    document.querySelectorAll("#workflow [data-arrow]").forEach(function (each) {
      each.setAttribute("aria-pressed", String(each.getAttribute("data-arrow") === id));
    });
    picture.querySelectorAll("[data-box]").forEach(function (each) {
      each.setAttribute("aria-expanded", String(each.getAttribute("data-box") === opened));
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
    ended = "";
    mark();
  });

  press(shut, closeBox);

  // Escape closes what was opened last: the choices, then the panel, and then
  // it clears the path. It is heard wherever a press left the keyboard.
  document.addEventListener("keydown", function (event) {
    if (event.key !== "Escape") {
      return;
    }
    if (!choices.hidden) {
      choices.hidden = true;
      next.focus();
    } else if (opened) {
      closeBox();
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

  function changePath() {
    walk = [];
    ended = "";
    place = picture;
    keep(pathKey, picker.value);
    arrangeAgain();
  }

  picker.addEventListener("change", changePath);

  press(clear, function () { checkOnly([]); });

  press(widen, function () {
    picker.selectedIndex = reading.paths.length - 1;
    changePath();
    // The button has gone, so the keyboard goes to what it changed.
    picker.focus();
  });

  // Enter in a checkbox would otherwise load the page again.
  document.getElementById("workflow-controls").addEventListener("submit", function (event) { event.preventDefault(); });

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
