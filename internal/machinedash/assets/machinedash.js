// The one dashboard's page. Every word it shows comes from /api/view, made in
// Go (internal/machinedash/view.go), and is written here as text only. The
// token is kept in this browser's local storage for this address and sent in
// the Authorization header, never in an address or a cookie. It is kept under
// the name a factory's own pages keep theirs under, so a factory's pages shown
// here under /factories/<name>/, on this same address, find the token this
// page was given and the operator signs in once.
//
// A token the dashboard refuses is removed and asked for again, and the form
// says why, in words that differ from a first visit's: a token just typed in
// was not the right one, while a token this browser kept was most likely made
// by an earlier start, because the dashboard makes a new shared token each
// time it starts (internal/machinedash/token.go).
"use strict";
(function () {
  var key = "yoyo-dashboard-token";
  // How long to wait before reading again: 30 seconds on most pages, five
  // minutes on the document trees page, as /api/view says once it answers.
  var every = window.location.pathname === "/documents" ? 300000 : 30000;
  var timer = null;
  // Whether the token in storage was typed into the form and has not yet been
  // accepted, as opposed to kept from an earlier visit or an earlier reading.
  var entered = false;

  function $(id) { return document.getElementById(id); }

  function el(tag, text, className) {
    var node = document.createElement(tag);
    if (text !== undefined && text !== null) { node.textContent = text; }
    if (className) { node.className = className; }
    return node;
  }

  function say(text) { $("message").textContent = text; $("message").hidden = !text; }

  // The command the sign-in words name, shown as code.
  var tokenCommand = "yoyo director dashboard token";

  // askToken shows the sign-in form. refused is "" on a first visit, where the
  // form's own words say what the token is; "entered" for a token just typed
  // in, and "kept" for one this browser kept, each of which the dashboard
  // refused and the note under the form's words explains.
  function askToken(refused) {
    var note = $("sign-in-note");
    note.textContent = "";
    if (refused === "entered") {
      note.appendChild(document.createTextNode("That token was not accepted. Run "));
      note.appendChild(el("code", tokenCommand));
      note.appendChild(document.createTextNode(" and paste the whole line it prints below, or paste your own token exactly as you were given it."));
    } else if (refused === "kept") {
      note.appendChild(document.createTextNode("The token this browser kept from your last sign-in is no longer accepted. The dashboard makes a new token each time it starts, so it has most likely restarted since then. Run "));
      note.appendChild(el("code", tokenCommand));
      note.appendChild(document.createTextNode(" to print the new one, and paste it below."));
    }
    note.hidden = !refused;
    $("sign-in").hidden = false;
    say("");
    if (refused) { $("token").focus(); }
  }

  function drawMenu(view) {
    var menu = $("menu");
    menu.textContent = "";
    view.menu.forEach(function (entry) {
      var option = el("option", entry.says);
      option.value = entry.href;
      option.selected = entry.current;
      menu.appendChild(option);
    });
    var mark = $("this-page");
    mark.textContent = "This page: ";
    mark.appendChild(el("strong", view.this_page));
  }

  function line(parent, tag, text, className) {
    if (text) { parent.appendChild(el(tag, text, className)); }
  }

  function command(parent, words, cmd) {
    var p = el("p", words + " ");
    p.appendChild(el("code", cmd));
    parent.appendChild(p);
  }

  function drawBlocks(content, blocks) {
    (blocks || []).forEach(function (b) {
      var block = el("section", null, "block state-" + b.state);
      var heading = el("h2");
      var link = el("a", b.id + ": " + b.state_says);
      link.href = b.link;
      heading.appendChild(link);
      block.appendChild(heading);
      line(block, "p", b.why, "why");
      if (b.brief && b.brief.length) { block.appendChild(el("pre", b.brief.join("\n"), "brief")); }
      line(block, "p", b.waiting);
      line(block, "p", b.read_at, "read-at");
      if (b.more) { command(block, "More:", b.more); }
      content.appendChild(block);
    });
  }

  function drawFactory(content, factory) {
    factory.lines.forEach(function (text) { content.appendChild(el("p", text)); });
    if (factory.command) { content.appendChild(el("p")).appendChild(el("code", factory.command)); }
  }

  function drawNodes(parent, nodes) {
    var list = el("ul", null, "tree");
    (nodes || []).forEach(function (node) {
      var item = el("li");
      if (node.link) {
        var link = el("a", node.says);
        link.href = node.link;
        item.appendChild(link);
      } else {
        item.appendChild(document.createTextNode(node.says));
      }
      if (node.children && node.children.length) { drawNodes(item, node.children); }
      list.appendChild(item);
    });
    parent.appendChild(list);
  }

  function drawTrees(content, trees) {
    (trees || []).forEach(function (t) {
      var block = el("section", null, t.unread ? "block state-not_readable" : "block");
      block.appendChild(el("h2", t.heading));
      line(block, "p", t.why, "why");
      line(block, "p", t.read_at, "read-at");
      line(block, "p", t.from, "read-at");
      (t.groups || []).forEach(function (group) {
        line(block, "p", group.heading);
        if (group.documents && group.documents.length) { drawNodes(block, group.documents); }
      });
      line(block, "p", t.check);
      if (t.findings && t.findings.length) {
        var findings = el("ul", null, "findings");
        t.findings.forEach(function (text) { findings.appendChild(el("li", text)); });
        block.appendChild(findings);
      }
      content.appendChild(block);
    });
  }

  function draw(view) {
    drawMenu(view);
    document.title = view.title + " - every factory on this machine";
    $("title").textContent = view.title;
    var notes = $("notes");
    notes.textContent = "";
    (view.notes || []).forEach(function (text) { notes.appendChild(el("p", text)); });
    var content = $("content");
    content.textContent = "";
    if (view.factory) {
      drawFactory(content, view.factory);
    } else if (view.trees) {
      drawTrees(content, view.trees);
    } else {
      drawBlocks(content, view.blocks);
    }
    if (view.refresh_seconds > 0) { every = view.refresh_seconds * 1000; }
    entered = false;
    say("");
  }

  function again() {
    if (timer !== null) { window.clearTimeout(timer); }
    timer = window.setTimeout(load, every);
  }

  // clear empties everything a reading drew, so an old reading is never shown.
  function clear() {
    ["menu", "this-page", "title", "notes", "content"].forEach(function (id) { $(id).textContent = ""; });
  }

  function load() {
    timer = null;
    var token = window.localStorage.getItem(key);
    if (!token) { askToken(""); return; }
    var address = "/api/view?page=" + encodeURIComponent(window.location.pathname);
    fetch(address, { headers: { "Authorization": "Bearer " + token }, cache: "no-store" })
      .then(function (response) {
        if (response.status === 401) {
          window.localStorage.removeItem(key);
          clear();
          askToken(entered ? "entered" : "kept");
          entered = false;
          return null;
        }
        return response.json().then(function (body) {
          if (!response.ok) { throw new Error(body.error || ("the dashboard answered " + response.status)); }
          return body;
        });
      })
      .then(function (view) { if (view) { draw(view); again(); } })
      .catch(function (error) {
        clear();
        say("This page could not be read: " + error.message);
        again();
      });
  }

  document.addEventListener("DOMContentLoaded", function () {
    $("menu").addEventListener("change", function () { window.location.assign(this.value); });
    $("sign-in").addEventListener("submit", function (event) {
      event.preventDefault();
      var token = $("token").value.trim();
      if (!token) { return; }
      window.localStorage.setItem(key, token);
      entered = true;
      $("token").value = "";
      $("sign-in").hidden = true;
      $("sign-in-note").hidden = true;
      say("Reading every factory…");
      load();
    });
    load();
  });
}());
