// The three ways an act's answer can be lost, each as a Playwright route
// handler that answers the act so, with the words a page gives for why it is
// not known whether the act was taken (docs/designs/one-dashboard.md, "When a
// request is sent to a factory again").
"use strict";

const notKnown = "It is not known whether shop took this. Its dashboard stopped answering before it replied. The error was: EOF";

const lostAnswers = [
  { name: "an answer with not_known", why: notKnown, answer: (route) => route.fulfill({ status: 502, json: { error: notKnown, not_known: true } }) },
  { name: "an answer that is not JSON", why: "The dashboard answered 502 Bad Gateway, and what it did could not be read from that.", answer: (route) => route.fulfill({ status: 502, contentType: "text/html", body: "<p>Bad gateway</p>" }) },
  { name: "no answer at all", why: "No answer came from the dashboard (", answer: (route) => route.abort() },
];

module.exports = { lostAnswers };
