// The example data the page for one document draws its areas from where they
// are not yet made from real records
// (docs/designs/document-tree-as-the-specification.md, section 8): the thread
// beside a passage, what an edit would affect and who decides it, what a
// passage connects to, what changed since the owner last looked, the
// conflicts and the passages nothing has checked, and the impact, outcome,
// delivery and verification panels beside a selected passage. Every name in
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
  },

  // Changes since the owner last looked, newest first. "place" is the
  // passage of the document being read that the entry opens, counted in
  // reading order from 1 (and counted round again in a shorter document);
  // everything else in an entry is invented. lastLooked is when the owner is
  // taken to have last looked until this browser keeps a later time.
  changes: {
    lastLooked: "2026-11-20T17:00:00Z",
    entries: [
      {
        at: "2026-11-24T10:15:00Z", place: 2,
        summary: "A rewording was approved: a plot is offered again after one untended season rather than two.",
        before: "A plot left untended for two seasons is offered to the next household on the list.",
        after: "A plot left untended for one season is offered to the next household on the list.",
        setInMotion: [
          "One piece of work was admitted: Shorten the untended plot notice.",
          "The waiting list design was marked as needing a review against the new wording."
        ]
      },
      {
        at: "2026-11-22T14:40:00Z", place: 4,
        summary: "A sentence was added saying a plot shared by two households counts once.",
        before: "Each household may hold one plot at a time.",
        after: "Each household may hold one plot at a time. A plot shared by two households counts once against the waiting list.",
        setInMotion: [
          "Nothing was admitted: the Lead Product Manager judged it to say what the service already does.",
          "The offer order check was asked to cover shared plots; whether it does is not known yet."
        ]
      },
      {
        at: "2026-11-12T09:05:00Z", place: 6,
        summary: "The yearly fee was named in pounds rather than as a share of the cost of water.",
        before: "The yearly fee covers a share of the cost of water for the site.",
        after: "The yearly fee is forty pounds and covers the cost of water for the site.",
        setInMotion: ["Nothing to build: the renewal letter already names the fee in pounds."]
      }
    ]
  },

  // The impact panel beside a selected passage: what a change to it would
  // affect, the questions that need the owner's answer before work starts,
  // each with which of the four reasons in section 3 of the design makes it
  // his and what answering unblocks, and what follows once it is built. Who
  // decides the rest is "decides" above.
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
  },

  // Conflicts, told apart by kind, and the passages nothing has checked,
  // listed on their own. "place" is as in changes.
  conflicts: {
    breaks: [
      {
        place: 3,
        title: "Renewal letters go out after the plot has already been offered again",
        evidence: [
          "The offer order check failed for 3 of 40 plots in its run of the week before.",
          "The passage says a household is written to before its plot is offered to anyone else."
        ],
        unknown: [
          "Whether any real household was affected is not known: the check runs on invented households only."
        ],
        next: "The development manager, under Send the yearly renewal letter."
      }
    ],
    disagree: [
      {
        place: 5,
        title: "Is a plot held for a whole year whatever its state?",
        against: "Allotment rules: “A plot is held for the full year once its fee is paid”",
        evidence: [
          "This passage offers an untended plot again after one season.",
          "The allotment rules hold a paid plot for the whole year."
        ],
        unknown: [
          "Which of the two is meant is not known until the owners of both documents settle it."
        ],
        next: "The owners of the two documents; a change of what the goals admit would come to you."
      }
    ],
    older: [
      {
        place: 1,
        title: "Shorten the untended plot notice was planned against an earlier wording",
        evidence: [
          "The work was planned when this passage said two seasons; it now says one."
        ],
        unknown: [
          "Whether the work already built the earlier meaning is not known: its change has not landed yet."
        ],
        next: "The architect, who is checking the plan against the new wording."
      }
    ],
    unchecked: [
      { place: 7, why: "No test, check or review is named against this passage, so whether the service does what it says is not known." },
      { place: 2, why: "Its last check did not run, because the offer order check was not answering, so it is shown as not checked." }
    ]
  }
};

if (typeof module !== "undefined" && module.exports) {
  module.exports = documentExamples;
}
