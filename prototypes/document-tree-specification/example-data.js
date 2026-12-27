// Example data for the owner experience prototype. Every name, document, work
// item and time below is invented for the prototype: "Lantern" is not a real
// product, and nothing here was read from a tracker, a conversation or a
// repository. The prototype shows this data and nothing else.
//
// Times carry their offset so the page can show each one in the reader's own
// local time with the zone named.
"use strict";

window.EXAMPLE_DATA = {
  product: "Lantern, a library book holding service",
  owner: "the owner",
  // When the owner last looked at the changes list, before this visit.
  lastLooked: "2026-12-23T17:00:00-08:00",

  documents: [
    {
      id: "overview",
      title: "Lantern overview",
      kind: "Overview",
      parent: null,
      children: ["brief", "part-reservations", "part-notices"],
      status: "merged",
      revision: 4,
      passages: [
        { id: "what", text: "Lantern lets a library's readers hold books, hear when a held book is ready, and collect it." },
        { id: "parts", text: "It is made of three parts: reservations, notices and search. Each part has its own description below this overview." }
      ]
    },
    {
      id: "brief",
      title: "Lantern product brief",
      kind: "Brief",
      parent: "overview",
      children: ["goals"],
      status: "merged",
      revision: 2,
      passages: [
        { id: "who", text: "Lantern is for the readers of a small public library and for the staff who put books aside for them." },
        { id: "budget", text: "The library pays for at most five held books per reader at a time, because each held book takes a shelf space." }
      ]
    },
    {
      id: "goals",
      title: "Lantern goals",
      kind: "Goals",
      parent: "brief",
      children: [],
      status: "merged",
      revision: 3,
      passages: [
        {
          id: "hold-a-book",
          binding: true,
          text: "A reader can hold any book the library owns, up to five at a time."
        },
        {
          id: "ready-notice",
          binding: true,
          text: "A reader is told when a held book is ready, by the channel they chose, within one hour of it being put aside."
        },
        {
          id: "plain-notices",
          binding: true,
          text: "Every notice says in ordinary words what happened and what the reader can do next.",
          revisions: { 2: "Every notice communicates the event and the available next actions." },
          changedAt: "2026-12-24T10:15:00-08:00"
        },
        {
          id: "email-for-all",
          binding: true,
          text: "Every reader receives notices by email, and may add text messages as a second channel."
        }
      ]
    },
    {
      id: "part-reservations",
      title: "Reservations part",
      kind: "Part description",
      parent: "overview",
      children: ["design-queue"],
      status: "merged",
      revision: 3,
      passages: [
        { id: "what", text: "The reservations part keeps each book's list of readers waiting for it, in the order they asked." },
        { id: "limit", binding: true, text: "It refuses a sixth hold for a reader who already holds five books, and says why." }
      ]
    },
    {
      id: "part-notices",
      title: "Notices part",
      kind: "Part description",
      parent: "overview",
      children: ["design-notice-timing"],
      status: "waiting",
      revision: 2,
      statusNote: "Revision 2 is waiting for the Lead Product Manager's approval. Revision 1 is what is on the main branch.",
      passages: [
        { id: "channels", text: "The notices part sends each notice by email, and by text message where the reader asked for it." },
        { id: "wording", text: "Each notice is written from a template that names the book, the branch and the last day to collect it." }
      ]
    },
    {
      id: "part-search",
      title: "Search part",
      kind: "Part description",
      parent: "overview",
      children: [],
      status: "queue",
      revision: 1,
      statusNote: "Revision 1 is approved and in the merge queue, third in line.",
      passages: [
        { id: "find", text: "The search part finds books by title, author or subject, and offers a hold on each one it finds." }
      ]
    },
    {
      id: "design-queue",
      title: "Holding queue design",
      kind: "Design",
      parent: "part-reservations",
      children: ["decision-expiry"],
      status: "approved",
      revision: 5,
      landedRevision: 4,
      statusNote: "Revision 5 is approved but has not landed yet. Revision 4 is what is on the main branch until it does.",
      passages: [
        {
          id: "order",
          binding: true,
          text: "Readers wait in the order they asked. When a reader cancels, everyone behind them moves up one place at once.",
          revisions: { 4: "Readers wait in the order they asked. A cancelled hold leaves its place empty until the next nightly tidy." },
          changedAt: "2026-12-24T14:05:00-08:00"
        },
        { id: "limit-rule", binding: true, text: "A reader's holds are counted across all branches, so the limit of five cannot be avoided by asking at another branch." }
      ]
    },
    {
      id: "decision-expiry",
      title: "Decision: a ready book waits seven days",
      kind: "Decision",
      parent: "design-queue",
      children: [],
      status: "merged",
      revision: 2,
      passages: [
        {
          id: "seven-days",
          binding: true,
          text: "A book put aside for a reader waits seven days for them to collect it, then goes to the next reader.",
          revisions: { 1: "A book put aside for a reader waits five days for them to collect it, then goes to the next reader." },
          changedAt: "2026-12-24T09:30:00-08:00"
        },
        { id: "why", text: "Readers told us five days was too short when a notice arrived on a Friday." }
      ]
    },
    {
      id: "design-notice-timing",
      title: "Notice timing design",
      kind: "Design",
      parent: "part-notices",
      children: [],
      status: "draft",
      revision: 1,
      statusNote: "A draft. Nobody has asked for it to be approved yet.",
      passages: [
        { id: "within-hour", binding: true, text: "A ready notice is sent within ten minutes of staff marking the book as put aside, and retried for up to an hour." },
        { id: "reminder", text: "A reminder is sent on the fourth day a book waits, if it has not been collected." }
      ]
    },
    {
      id: "design-fines",
      title: "Overdue fines design",
      kind: "Design",
      parent: null,
      children: [],
      status: "draft",
      revision: 1,
      statusNote: "A draft with no parent: nothing above it in the tree says it belongs there.",
      passages: [
        { id: "block", binding: true, text: "A reader who owes a fine cannot hold books until the fine is paid." }
      ]
    }
  ],

  // How passages depend on each other. Each link reads "from <label> to".
  links: [
    { from: "goals#hold-a-book", to: "part-reservations#limit", label: "is carried out by" },
    { from: "goals#hold-a-book", to: "design-queue#limit-rule", label: "is carried out by" },
    { from: "brief#budget", to: "goals#hold-a-book", label: "sets the limit in" },
    { from: "goals#ready-notice", to: "design-notice-timing#within-hour", label: "is carried out by" },
    { from: "goals#ready-notice", to: "part-notices#channels", label: "is described in" },
    { from: "goals#email-for-all", to: "part-notices#channels", label: "is described in" },
    { from: "goals#plain-notices", to: "part-notices#wording", label: "constrains" },
    { from: "design-queue#order", to: "decision-expiry#seven-days", label: "relies on the decision" },
    { from: "decision-expiry#seven-days", to: "design-notice-timing#reminder", label: "sets the timing for" },
    { from: "part-search#find", to: "goals#hold-a-book", label: "serves" },
    { from: "design-fines#block", to: "goals#hold-a-book", label: "conflicts with" }
  ],

  // Proposed edits already made before this visit, each with its outcome.
  proposals: [
    {
      id: "edit-1",
      passage: "goals#plain-notices",
      fromRevision: 2,
      toRevision: 3,
      before: "Every notice communicates the event and the available next actions.",
      after: "Every notice says in ordinary words what happened and what the reader can do next.",
      kind: "rewording",
      outcome: "merged",
      outcomeText: "Merged as revision 3. A rewording: the Lead Product Manager approved it and reported it to you afterwards. No work was needed.",
      at: "2026-12-24T10:15:00-08:00"
    },
    {
      id: "edit-2",
      passage: "goals#hold-a-book",
      fromRevision: 3,
      before: "A reader can hold any book the library owns, up to five at a time.",
      after: "A reader can hold any book the library owns, up to ten at a time.",
      kind: "meaning",
      outcome: "refused",
      outcomeText: "Refused by you, with the reason: \"The library pays for five shelf spaces per reader; the brief says so.\"",
      at: "2026-12-22T16:40:00-08:00"
    },
    {
      id: "edit-3",
      passage: "design-queue#order",
      fromRevision: 4,
      before: "Readers wait in the order they asked. A cancelled hold leaves its place empty until the next nightly tidy.",
      after: "Readers wait in the order they asked. A cancelled hold is filled by the next reader within the hour.",
      kind: "meaning",
      outcome: "overtaken",
      outcomeText: "Overtaken: revision 5, approved from another change on Dec 24, already moves everyone up at once, so this edit had nothing left to do.",
      at: "2026-12-23T11:20:00-08:00"
    },
    {
      id: "edit-4",
      passage: "decision-expiry#seven-days",
      fromRevision: 1,
      toRevision: 2,
      before: "A book put aside for a reader waits five days for them to collect it, then goes to the next reader.",
      after: "A book put aside for a reader waits seven days for them to collect it, then goes to the next reader.",
      kind: "meaning",
      outcome: "merged",
      outcomeText: "Merged as revision 2 after you decided it. It started the work item Change the expiry from five to seven days (lan-48), which has landed.",
      at: "2026-12-24T09:30:00-08:00"
    },
    {
      id: "edit-5",
      passage: "design-queue#order",
      fromRevision: 4,
      toRevision: 5,
      before: "Readers wait in the order they asked. A cancelled hold leaves its place empty until the next nightly tidy.",
      after: "Readers wait in the order they asked. When a reader cancels, everyone behind them moves up one place at once.",
      kind: "meaning",
      outcome: "accepted",
      outcomeText: "Accepted by the architect as revision 5; it has not landed yet. It started Move readers up the queue when a hold is cancelled (lan-51).",
      at: "2026-12-24T14:05:00-08:00"
    }
  ],

  // What waits on the owner, and only that, each with its plain reason.
  waiting: [
    {
      id: "wait-1",
      kind: "decision",
      title: "Should a reader be able to choose text messages as their only channel?",
      reason: "It changes what the goals admit: the goal Every reader receives notices by email allows no reader without email. Only you decide what the goals admit.",
      passage: "goals#email-for-all",
      since: "2026-12-24T16:30:00-08:00"
    },
    {
      id: "wait-2",
      kind: "decision",
      title: "Should a reader who owes a fine still be able to hold books?",
      reason: "Two documents disagree. The goal says any reader can hold books; the Overdue fines design says a reader who owes a fine cannot. Which one the goals should admit is yours to decide.",
      passage: "design-fines#block",
      since: "2026-12-24T18:10:00-08:00"
    },
    {
      id: "wait-3",
      kind: "person",
      title: "Create an account with the text message service",
      reason: "Only a person can sign up for the text message service and accept its terms. The notices part cannot send text messages until there is an account.",
      passage: "part-notices#channels",
      since: "2026-12-25T08:45:00-08:00"
    }
  ],

  // Changes to documents, newest first, each with what it set in motion.
  changes: [
    {
      id: "change-1",
      passage: "design-queue#order",
      at: "2026-12-24T14:05:00-08:00",
      summary: "Holding queue design, revision 5 approved: a cancelled hold now moves everyone up at once.",
      before: "Readers wait in the order they asked. A cancelled hold leaves its place empty until the next nightly tidy.",
      after: "Readers wait in the order they asked. When a reader cancels, everyone behind them moves up one place at once.",
      setInMotion: [
        "Work item opened: Move readers up the queue when a hold is cancelled (lan-51), waiting for a developer.",
        "Revision 5 waits in the merge queue; revision 4 stays on the main branch until it lands."
      ]
    },
    {
      id: "change-2",
      passage: "goals#plain-notices",
      at: "2026-12-24T10:15:00-08:00",
      summary: "Lantern goals, revision 3: the plain notices goal reworded.",
      before: "Every notice communicates the event and the available next actions.",
      after: "Every notice says in ordinary words what happened and what the reader can do next.",
      setInMotion: [
        "Nothing to build: a rewording, handled by the Lead Product Manager and reported to you here."
      ]
    },
    {
      id: "change-3",
      passage: "decision-expiry#seven-days",
      at: "2026-12-24T09:30:00-08:00",
      summary: "Decision on how long a ready book waits, revision 2: seven days instead of five.",
      before: "A book put aside for a reader waits five days for them to collect it, then goes to the next reader.",
      after: "A book put aside for a reader waits seven days for them to collect it, then goes to the next reader.",
      setInMotion: [
        "Work item: Change the expiry from five to seven days (lan-48), landed Dec 24.",
        "The Notice timing design still sends its reminder on day four; it is listed under conflicts as work based on outdated intent."
      ]
    },
    {
      id: "change-0",
      passage: "brief#budget",
      at: "2026-12-20T12:00:00-08:00",
      summary: "Lantern product brief, revision 2: the five book limit explained.",
      before: "The library pays for at most five held books per reader at a time.",
      after: "The library pays for at most five held books per reader at a time, because each held book takes a shelf space.",
      setInMotion: ["Nothing to build: a rewording."]
    }
  ],

  conflicts: [
    {
      id: "conflict-1",
      kind: "software",
      kindLabel: "The software breaks a document",
      title: "Weekend ready notices arrive up to three hours late",
      passage: "goals#ready-notice",
      evidence: [
        "The check ready notice timing failed for 4 of 30 weekend cases on Dec 23, 2026, at 22:10 PST.",
        "The goal says a reader is told within one hour."
      ],
      unknowns: [
        "Whether any real reader was affected is unknown: the check runs on example readers only.",
        "Why the weekend cases are slow is unknown until Retry a notice that fails to send (lan-43) is finished."
      ],
      next: "The development manager is looking at it under Retry a notice that fails to send (lan-43)."
    },
    {
      id: "conflict-2",
      kind: "documents",
      kindLabel: "Two documents say different things",
      title: "A reader who owes a fine: can they hold books?",
      passage: "design-fines#block",
      other: "goals#hold-a-book",
      evidence: [
        "Lantern goals: \"A reader can hold any book the library owns, up to five at a time.\"",
        "Overdue fines design: \"A reader who owes a fine cannot hold books until the fine is paid.\""
      ],
      unknowns: [
        "Which of the two is meant is unknown until you decide; it is listed under Waiting on you.",
        "The Overdue fines design has no parent, so whether anyone meant it to be part of the product is unknown."
      ],
      next: "Waiting on you: one decision."
    },
    {
      id: "conflict-3",
      kind: "outdated",
      kindLabel: "Work based on outdated intent",
      title: "The day four reminder was built for a five day wait",
      passage: "design-notice-timing#reminder",
      other: "decision-expiry#seven-days",
      evidence: [
        "Send a reminder on the fourth day (lan-47) was started from the decision's revision 1, which said five days.",
        "Revision 2 of the decision, merged Dec 24, says seven days."
      ],
      unknowns: [
        "Whether a reminder on day four is still wanted with a seven day wait is unknown: nobody has said.",
        "Whether the change for Send a reminder on the fourth day (lan-47) has landed is unknown: its run has not reported yet."
      ],
      next: "The architect is revising the Notice timing design."
    }
  ],

  // Passages nothing has checked, listed apart from the conflicts because not
  // knowing is not the same as disagreeing.
  notChecked: [
    { passage: "goals#plain-notices", why: "No test, check or review is named against it, so whether the notices read plainly is unknown." },
    { passage: "part-notices#wording", why: "Its last check did not run: the wording check was not answering on Dec 24, 2026, at 09:30 PST." }
  ],

  // From a passage to the work that delivers it, and the checks that verify it.
  delivery: {
    "goals#ready-notice": {
      revision: 3,
      epic: { name: "Ready notices reach readers within an hour", id: "lan-30", state: "in progress, 1 of 3 work items done" },
      work: [
        { name: "Send the ready notice by text message", id: "lan-42", state: "landed", at: "2026-12-21T15:20:00-08:00" },
        { name: "Retry a notice that fails to send", id: "lan-43", state: "in progress" },
        { name: "Write the email notice in plain words", id: "lan-44", state: "open, not started" }
      ],
      landed: [
        { name: "Pull request 118: text message sender", from: "Send the ready notice by text message (lan-42)", at: "2026-12-21T15:20:00-08:00" }
      ],
      verification: [
        { name: "Check: ready notice is sent within an hour", result: "passed on weekdays; failed for 4 of 30 weekend cases" },
        { name: "Independent review of pull request 118", result: "passed, by a reviewer who did not write it" },
        { name: "Whether readers on real phones get it within the hour", result: "unknown: no check measures this yet" }
      ]
    },
    "goals#hold-a-book": {
      revision: 3,
      epic: { name: "Readers hold up to five books", id: "lan-12", state: "done" },
      work: [
        { name: "Count holds across branches", id: "lan-14", state: "landed", at: "2026-12-10T11:00:00-08:00" },
        { name: "Refuse a sixth hold and say why", id: "lan-15", state: "landed", at: "2026-12-11T09:40:00-08:00" }
      ],
      landed: [
        { name: "Pull request 97: hold limit across branches", from: "Count holds across branches (lan-14)", at: "2026-12-10T11:00:00-08:00" },
        { name: "Pull request 99: sixth hold refusal message", from: "Refuse a sixth hold and say why (lan-15)", at: "2026-12-11T09:40:00-08:00" }
      ],
      verification: [
        { name: "Check: a sixth hold is refused", result: "passed" },
        { name: "Check: holds at two branches count together", result: "passed" },
        { name: "Independent review of pull requests 97 and 99", result: "passed" }
      ]
    },
    "decision-expiry#seven-days": {
      revision: 2,
      epic: { name: "Readers have a week to collect", id: "lan-46", state: "in progress" },
      work: [
        { name: "Change the expiry from five to seven days", id: "lan-48", state: "landed", at: "2026-12-24T12:00:00-08:00" },
        { name: "Send a reminder on the fourth day", id: "lan-47", state: "unknown: its run has not reported", basedOn: 1 }
      ],
      landed: [
        { name: "Pull request 120: seven day expiry", from: "Change the expiry from five to seven days (lan-48)", at: "2026-12-24T12:00:00-08:00" }
      ],
      verification: [
        { name: "Check: a ready book is released on day eight", result: "passed" },
        { name: "Independent review of pull request 120", result: "passed" }
      ]
    }
  },

  // A thread already kept beside one passage, as it would be on reopening.
  threads: {
    "goals#ready-notice": [
      { from: "owner", at: "2026-12-23T19:02:00-08:00", text: "Does within one hour count from when staff put the book aside, or from when it arrives at the branch?" },
      { from: "pm", at: "2026-12-23T19:03:00-08:00", text: "From when staff mark it as put aside. The Notice timing design says so in its first passage. If you meant from arrival, that would change what the goal admits, so it would be your decision." }
    ]
  }
};
