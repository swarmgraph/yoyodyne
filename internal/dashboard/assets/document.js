// The page for one design document, at /documents/<id>, which each name on
// the Design Documents page's tree links to: hold the token, read
// /api/documents/<id> with it, and show the document's header and its whole
// text exactly as written, with the commit they were read at. The text is
// not turned into formatted text (docs/designs/documents-pass.md, decision
// 17).
//
// The token is the main page's, held under the same local storage key on the
// same origin, so a tab this page opens in already has it. The same rules
// hold as there (dashboard.js): the token goes in the Authorization header of
// a request to this origin and nowhere else, every value goes into the page
// through textContent, and nothing here sets a style.

(function () {
  "use strict";

  var storageKey = "yoyo-dashboard-token";

  var page = document.getElementById("page");
  var signin = document.getElementById("signin");
  var signinNote = document.getElementById("signin-note");
  var tokenField = document.getElementById("token");
  var switchToken = document.getElementById("switch-token");

  // The id is the last part of this page's own address.
  var id = decodeURIComponent(window.location.pathname.replace(/^\/documents\//, ""));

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
    fetch("/api/documents/" + encodeURIComponent(id), {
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
    text("document-header", reading.header || "This file has no header the harness can read, so all of it is shown below.");
    text("document-text", reading.text);
    show("ready");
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
