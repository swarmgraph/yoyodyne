// The example data the page for one document draws its areas from where they
// are not yet made from real records
// (docs/designs/document-tree-as-the-specification.md, section 8): the thread
// beside a passage, what an edit would affect and who decides it, and what a
// passage connects to. Every name in it is invented, for a made-up garden
// allotment service, and shaped like none of this product's own documents or
// work items. It is the only place the page's examples come from, it is kept
// apart from every reading the page asks the dashboard for, and every area
// drawn from it says "Example, not from your records" on screen. The piece
// that makes an area real takes that area's data out of this file; when the
// last one is real the file is removed.
//
// Nothing here is sent anywhere: an action taken in an area drawn from it is
// kept in this browser only (document.js).

var documentExamples = {
  heading: "Example, not from your records",
  kept: "Kept in this browser only: this area is an example, so nothing was sent and nothing was recorded.",

  // The thread beside a passage: what was said before, oldest first, and the
  // reply the example gives to anything sent.
  thread: [
    { from: "You", at: "2026-11-03T16:20:00Z", text: "Does this still hold for plots shared by two households?" },
    { from: "The Lead Product Manager", at: "2026-11-03T16:24:00Z", text: "It does: a shared plot counts once against the waiting list. The allotment rules say so under Sharing a plot." }
  ],
  reply: "Thank you. In the product this question would reach the Lead Product Manager's conversation, and her answer would appear here.",

  // What an edit would affect, as it is known before it is submitted, and
  // who decides each kind of change.
  impact: [
    "Two agreed passages in the allotment rules depend on this one: Sharing a plot, and Giving up a plot.",
    "One piece of work already admitted, Send the yearly renewal letter, was planned against the current wording.",
    "Nothing is known yet about whether the running service already does what the new wording says."
  ],
  decides: [
    "A change to what the goals admit or refuse is yours: you would be asked one question for each decision, with an offer to talk it through first.",
    "A rewording that changes no meaning is the Lead Product Manager's to make, and she reports it to you afterwards.",
    "A change of meaning in a document another role owns is that owner's to approve, and is reported to you afterwards."
  ],

  // What the selected passage connects to. "start" stands for the passage the
  // owner selected; every other node is invented. Each link is from one node
  // to another with what the first is to the second, in words.
  graph: {
    nodes: {
      start: { name: "The passage you selected" },
      goal: { name: "Allotment goals: “Every household on the list is offered a plot within a year”" },
      rule: { name: "Allotment rules: “A plot left untended for a season is offered again”" },
      design: { name: "Waiting list design: “Offers go out in the order households joined”" },
      work: { name: "Send the yearly renewal letter (work item 12)" },
      check: { name: "The offer order check" },
      sharing: { name: "Allotment rules: “A shared plot counts once”" }
    },
    links: [
      { from: "start", to: "goal", says: "supports" },
      { from: "start", to: "rule", says: "constrains" },
      { from: "design", to: "start", says: "implements" },
      { from: "start", to: "check", says: "is checked by" },
      { from: "work", to: "start", says: "implements", suggested: true },
      { from: "sharing", to: "start", says: "contradicts" },
      { from: "design", to: "goal", says: "supports" },
      { from: "rule", to: "goal", says: "is part of" },
      { from: "design", to: "check", says: "is checked by" }
    ]
  }
};

if (typeof module !== "undefined" && module.exports) {
  module.exports = documentExamples;
}
