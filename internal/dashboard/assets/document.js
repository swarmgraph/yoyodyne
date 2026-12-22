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
// The token is the main page's, held under the same local storage key on the
// same origin, so a tab this page opens in already has it. The same rules
// hold as there (dashboard.js): the token goes in the Authorization header of
// a request to this origin and nowhere else, every value goes into the page
// as text, and nothing here sets a style.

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

  function read(current) {
    switchToken.removeAttribute("hidden");
    show("loading");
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
          draw(body);
        }
      })
      .catch(function (error) {
        failed(error.name === "TypeError"
          ? "the dashboard could not be reached (" + error.message + "); the yoyo dashboard process may have stopped"
          : error.message, "Reloading this page asks again.");
      });
  }

  function draw(reading) {
    document.title = reading.title + " — yoyo dashboard";
    text("document-title", reading.title);
    text("document-heading", reading.title + " (" + reading.kind + ")");
    text("document-where", reading.path + ", as the target branch holds it at commit " +
      String(reading.commit).slice(0, 12) + ", the commit the Design Documents page was read at.");
    drawParent(reading.parent || {});
    text("document-header", reading.header ||"This file has no header the harness can read, so all of it is shown below.");
    text("document-text", reading.text);
    formatted = format(reading);
    show("ready");
    setView(wanted(), false);
    toHeading();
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
      line.appendChild(document.createTextNode("Part of: "));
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
      var address = window.location.pathname + (view === "raw" ? "?view=raw" : "") + window.location.hash;
      window.history.replaceState(null, "", address);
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
  function toHeading() {
    var wantedAnchor = decodeURIComponent(window.location.hash.replace(/^#/, ""));
    if (wantedAnchor === "" || formattedView.hidden) {
      return;
    }
    var headings = formattedView.querySelectorAll("[data-anchor]");
    for (var i = 0; i < headings.length; i += 1) {
      if (headings[i].getAttribute("data-anchor") === wantedAnchor) {
        headings[i].scrollIntoView();
        return;
      }
    }
  }

  window.addEventListener("hashchange", toHeading);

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
