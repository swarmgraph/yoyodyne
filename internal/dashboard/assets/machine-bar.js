// The bar a factory's page draws when it is shown through the one dashboard
// (docs/designs/one-dashboard.md, section 1, "How the bar reaches a factory's
// page").
//
// A page served under /factories/<name>/ is being shown by the one dashboard,
// on the one dashboard's own address. The script then asks the one dashboard,
// at the root of that address, for /api/view?page= and the page's own path,
// the reading the one dashboard's own pages draw their menu from, sending the
// token this page already holds. It draws the menu of factories and their
// states at the top of the page, marks this page in words, and names the build
// this factory's dashboard runs, which the page's shell carries in this
// script's data-build. Served on the factory's own address, the page draws no
// bar. Where the reading fails, the bar says so in words with the error, and
// the page itself still works.
//
// Every word is written as text, never as markup.

var machineBar = (function () {
  "use strict";

  var storageKey = "yoyo-dashboard-token";

  // shown is whether a page at this path is shown through the one dashboard.
  function shown(pathname) {
    return typeof pathname === "string" && pathname.indexOf("/factories/") === 0;
  }

  // factoryOf is the factory's name in a path under /factories/<name>/.
  function factoryOf(pathname) {
    return decodeURIComponent(pathname.split("/")[2] || "");
  }

  // words is what the bar says: the menu's entries, this page, and the build.
  function words(view, factory, build) {
    return {
      entries: (view.menu || []).map(function (entry) {
        return { says: entry.says, href: entry.href, current: !!entry.current };
      }),
      thisPage: "This page: " + (view.this_page || factory),
      build: build ? factory + "'s page, drawn by its build " + build : factory + "'s page; its build is not known"
    };
  }

  // failed is what the bar says where the reading could not be had.
  function failed(message) {
    return "The menu of factories could not be read: " + message;
  }

  function draw(bar, said) {
    bar.textContent = "";
    var label = document.createElement("label");
    label.textContent = "Factory: ";
    var menu = document.createElement("select");
    said.entries.forEach(function (entry) {
      var option = document.createElement("option");
      option.textContent = entry.says;
      option.value = entry.href;
      option.selected = entry.current;
      menu.appendChild(option);
    });
    menu.addEventListener("change", function () { window.location.assign(this.value); });
    label.appendChild(menu);
    bar.appendChild(label);
    [said.thisPage, said.build].forEach(function (text) {
      var span = document.createElement("span");
      span.textContent = " " + text + ".";
      bar.appendChild(span);
    });
  }

  function start(script) {
    var pathname = window.location.pathname;
    if (!shown(pathname)) { return; }
    var factory = factoryOf(pathname);
    var build = (script && script.getAttribute("data-build")) || "";
    var bar = document.createElement("nav");
    bar.className = "machine-bar";
    bar.setAttribute("aria-label", "Factories");
    document.body.insertBefore(bar, document.body.firstChild);
    function load() {
      var token = "";
      try { token = window.localStorage.getItem(storageKey) || ""; } catch (ignored) { token = ""; }
      fetch("/api/view?page=" + encodeURIComponent(pathname), {
        headers: { Accept: "application/json", Authorization: "Bearer " + token },
        cache: "no-store"
      }).then(function (response) {
        return response.json().then(function (body) {
          if (!response.ok) { throw new Error(body.error || ("the one dashboard answered " + response.status)); }
          return body;
        });
      }).then(function (view) {
        draw(bar, words(view, factory, build));
      }).catch(function (error) {
        bar.textContent = failed(error.message) + ". " + words({}, factory, build).build + ".";
      }).then(function () { window.setTimeout(load, 30000); });
    }
    load();
  }

  return { shown: shown, factoryOf: factoryOf, words: words, failed: failed, start: start };
})();

if (typeof module !== "undefined" && module.exports) {
  module.exports = machineBar;
} else if (typeof document !== "undefined") {
  machineBar.start(document.currentScript);
}
