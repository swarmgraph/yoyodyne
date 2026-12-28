// The example data the page for one document draws its areas from where they
// are not yet made from real records
// (docs/designs/document-tree-as-the-specification.md, section 8): the impact, outcome, delivery
// and verification panels beside a selected passage. The thread beside a
// passage, editing in place, the graph of what a passage connects to, Changes
// and Conflicts are made from real records, and have nothing here. Every name in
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

  // The impact panel beside a selected passage: what a change to it would
  // affect, the questions that need the owner's answer before work starts,
  // each with which of the four reasons in section 3 of the design makes it
  // his and what answering unblocks, and what follows once it is built. Who
  // decides the rest is the design's own rule, which document.js says.
  impactPanel: {
    affects: [
      "Agreed passage: Allotment rules, “A shared plot counts once”, which counts on a plot being offered again only after it has been untended.",
      "Work already admitted: Send the yearly renewal letter, whose letter names the season a plot can be left.",
      "The running service: the offer order check runs against the current wording, and would need its households changed."
    ],
    questions: [
      {
        asks: "Should a plot shared by two households still count once if a plot can be offered again after one season?",
        reason: "It weakens an agreed passage that another agreed passage depends on.",
        unblocks: "Answering lets the Lead Product Manager revise Sharing a plot beside this passage."
      },
      {
        asks: "Should households already sent this year's renewal letter keep two seasons until next year?",
        reason: "It changes a limit in an agreed passage in a way that would change work already running.",
        unblocks: "Answering lets Send the yearly renewal letter go on, or be planned again."
      }
    ],
    follows: [
      "The renewal letter would be reworded before the next yearly run.",
      "About thirty households would be told a season sooner that their plot may be offered again."
    ]
  },

  // The outcome panel: each substantive edit made to the selected passage,
  // newest first, with the one outcome it ended with (section 4 of the
  // design) and what that outcome names, or, for an edit with no outcome
  // yet, who moves it next. "outcome" is one of the words document.js says
  // in full.
  outcomes: [
    { at: "2026-11-24T10:15:00Z", edit: "A plot is offered again after one untended season rather than two.",
      outcome: "open", next: "The Lead Product Manager, who is reading the replies from the two households asked." },
    { at: "2026-11-22T14:40:00Z", edit: "A plot shared by two households counts once against the waiting list.",
      outcome: "already-true", names: "The offer order check passed for shared plots at its run of November 21, on the running service." },
    { at: "2026-11-18T08:30:00Z", edit: "A household is written to before its plot is offered to anyone else.",
      outcome: "existing-work", names: "Send the yearly renewal letter (work item 12), already admitted." },
    { at: "2026-11-15T12:00:00Z", edit: "An untended plot notice is sent after six weeks.",
      outcome: "new-work", names: "Shorten the untended plot notice (work item 31), admitted for it." },
    { at: "2026-11-12T09:05:00Z", edit: "The yearly fee covers a share of the cost of water.",
      outcome: "replaced", names: "the passage naming the fee as forty pounds, in the revision of November 12." },
    { at: "2026-11-08T17:45:00Z", edit: "A household may hold two plots while the list is short.",
      outcome: "declined", names: "the list has never been short for more than a month." },
    { at: "2026-11-02T11:20:00Z", edit: "“Allotment” is spelled the same way throughout.",
      outcome: "wording-only", names: "the meaning is unchanged, so no work was made." }
  ],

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
