// Where this dashboard's pages and readings are, worked out from the address a
// page was served from.
//
// A factory's dashboard is served at the root of its own address, and also
// under /factories/<name>/ when the one dashboard shows it
// (docs/designs/one-dashboard.md, section 2). So nothing a page names starts
// from the root. The page shells name their stylesheet, scripts and links
// relative to the page itself, and each page's script asks for its readings
// under root, the address its page was served under. The dashboard's own
// routes are unchanged, so at its own address everything is where it was.
//
// The one place this is decided is here; the page scripts load this file
// before their own and call it, and testdata/render.js holds the main page's
// requests to it under a factory's address.

var pageAddress = (function () {
  "use strict";

  // root is the address the dashboard's pages sit under, ending in "/": the
  // folder of the page's own path, less the folders the page sits below it.
  // The main, backlog, delivery, Workflow and Design Documents pages sit
  // directly under it, so below is 0; a document's page is documents/<id>, so below is 1.
  // Anything that is not a path, such as no window location under Node, reads
  // as the root of the address.
  function root(pathname, below) {
    var path = typeof pathname === "string" && pathname.charAt(0) === "/" ? pathname : "/";
    // "/factories/shop/backlog" has the folder "/factories/shop/", which
    // splits as ["", "factories", "shop", ""].
    var parts = path.slice(0, path.lastIndexOf("/") + 1).split("/");
    parts = parts.slice(0, Math.max(1, parts.length - 1 - (below || 0)));
    return parts.join("/") + "/";
  }

  // under moves an address written from the dashboard's root, such as
  // "/api/standing" or the "/documents/<id>" a reading names for a document's
  // page, under root. Anything else, a fragment or another scheme's link, is
  // returned as it is.
  function under(root, address) {
    if (typeof address !== "string" || address.charAt(0) !== "/" || address.charAt(1) === "/") {
      return address;
    }
    return root + address.slice(1);
  }

  return { root: root, under: under };
})();

if (typeof module !== "undefined" && module.exports) {
  module.exports = pageAddress;
}
