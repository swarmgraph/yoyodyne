// The example data the page for one document draws its areas from where they
// are not yet made from real records
// (docs/designs/document-tree-as-the-specification.md, section 8): the
// delivery and verification panels beside a selected passage. Everything else
// on the page is made from real records, and has nothing here. Every name in
// it is invented, for a made-up garden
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

  // The delivery panel: the epics, open work, landed changes and checks
  // that carry out a change to the selected passage. Each epic names the
  // revision of the passage that justified it, which the panel leads back to.
  delivery: {
    epics: [
      { name: "Fairer plot offers, an epic of four pieces of work", revision: 4,
        why: "Started for revision 4 of this passage, which shortened the untended season." }
    ],
    open: [
      "Shorten the untended plot notice (work item 31): being written, with its tests.",
      "Change the offer order check's households (work item 33): waiting for item 31."
    ],
    landed: [
      "Send offers in the order households joined (work item 27): landed on November 19."
    ],
    checks: [
      "The offer order check runs against item 27's change; it has not yet run against item 31's."
    ]
  },

  // The verification panel: the passage's state, which is never verified
  // while any part of it is unsettled, and each piece of evidence behind it,
  // with its age and whether it checked a branch or the running service.
  // "state" is one of the words document.js says in full.
  verification: {
    state: "partly-met",
    entries: [
      { state: "verified", what: "The offer order check, a measurable behaviour",
        says: "Passed for all 40 invented households.", at: "2026-11-21T06:00:00Z", of: "the running service" },
      { state: "skipped", what: "The untended plot check, a measurable behaviour",
        says: "Skipped at its last run because the plot records could not be read, so this part is not checked.",
        at: "2026-11-25T06:00:00Z", of: "a branch", rerun: true },
      { state: "no-evidence", what: "Whether the notice reads clearly, a judgment",
        says: "No review by the independent reviewer or by you is recorded against this passage, so there is no evidence either way." },
      { state: "uncertain", what: "A possible conflict with “A plot is held for the full year”",
        says: "A model reading the two passages suspected they disagree; until evidence settles it, it is a possible conflict, not a finding." },
      { state: "description", what: "The document check against the code",
        says: "The description was checked against the code at commit 4f1c09ab and found true; a description checked is never counted as verified.",
        at: "2026-11-24T22:00:00Z", of: "a branch" }
    ]
  }
};

if (typeof module !== "undefined" && module.exports) {
  module.exports = documentExamples;
}
