// The one dashboard's page. Every word it shows comes from /api/view, made in
// Go (internal/machinedash/view.go), and is written here as text only. The
// token is kept in this browser's local storage for this address and sent in
// the Authorization header, never in an address or a cookie. It is kept under
// the name a factory's own pages keep theirs under, so a factory's pages shown
// here under /factories/<name>/, on this same address, find the token this
// page was given and the operator signs in once.
"use strict";
(function () {
  var key = "yoyo-dashboard-token";
  // How long to wait before reading again: 30 seconds on most pages, five
  // minutes on the document trees page, as /api/view says once it answers.
  var every = window.location.pathname === "/documents" ? 300000 : 30000;
  var timer = null;

  function $(id) { return document.getElementById(id); }

  function el(tag, text, className) {
    var node = document.createElement(tag);
    if (text !== undefined && text !== null) { node.textContent = text; }
    if (className) { node.className = className; }
    return node;
  }

  function say(text) { $("message").textContent = text; $("message").hidden = !text; }

  function askToken() {
    $("sign-in").hidden = false;
    say("");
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
    say("");
  }

  function again() {
    if (timer !== null) { window.clearTimeout(timer); }
    timer = window.setTimeout(load, every);
  }

  function load() {
    timer = null;
    var token = window.localStorage.getItem(key);
    if (!token) { askToken(); return; }
    var address = "/api/view?page=" + encodeURIComponent(window.location.pathname);
    fetch(address, { headers: { "Authorization": "Bearer " + token }, cache: "no-store" })
      .then(function (response) {
        if (response.status === 401) {
          window.localStorage.removeItem(key);
          askToken();
          return null;
        }
        return response.json().then(function (body) {
          if (!response.ok) { throw new Error(body.error || ("the dashboard answered " + response.status)); }
          return body;
        });
      })
      .then(function (view) { if (view) { draw(view); again(); } })
      .catch(function (error) {
        // Nothing earlier is left on the page: an old reading is never shown.
        ["menu", "this-page", "notes", "content"].forEach(function (id) { $(id).textContent = ""; });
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
      $("token").value = "";
      $("sign-in").hidden = true;
      say("Reading every factory…");
      load();
    });
    load();
  });
}());
