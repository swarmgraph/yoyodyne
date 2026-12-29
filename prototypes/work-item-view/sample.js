// The invented work items the prototype shows. None of them is real. Each is
// [id, title, priority, type, filed, state, detail, in the state since or null,
// who or what moves it next, the item it comes after or null].
window.WORK_ITEM_SAMPLE = [
  ["lamp-1", "Send a reader a notice when a held book is ready", 0, "feature", "2026-12-20T17:00Z", "3", "developing", "2026-12-28T00:10Z", "The developer", null],
  ["lamp-2", "Show how many people are waiting for a book", 0, "feature", "2026-12-20T18:00Z", "3", "github", "2026-12-28T01:02Z", "GitHub", null],
  ["lamp-3", "Stop counting a returned book as late", 0, "bug", "2026-12-21T16:00Z", "3", "answered", "2026-12-28T01:20Z", "The harness", null],
  ["lamp-4", "Let a reader renew a loan twice", 1, "feature", "2026-12-21T17:30Z", "3", "review", "2026-12-28T01:31Z", "The reviewer", null],
  ["lamp-5", "Print a shelf label from the desk", 1, "feature", "2026-12-22T17:00Z", "3", "repair", "2026-12-28T00:55Z", "The developer", null],
  ["lamp-6", "Agree the fine for a lost book", 1, "task", "2026-12-22T18:00Z", "4", "design4", "2026-12-27T20:00Z", "The architect", null],
  ["lamp-7", "Import the old card catalogue", 1, "task", "2026-12-22T19:00Z", "4", "decide", "2026-12-27T22:15Z", "The development manager", null],
  ["lamp-8", "Search by the colour of a cover", 2, "feature", "2026-12-23T17:00Z", "4", "unmet", "2026-12-26T19:00Z", "The Lead Product Manager", null],
  ["lamp-9", "Keep a reader signed in at the desk", 0, "bug", "2026-12-23T18:00Z", "5", "queue", "2026-12-28T01:25Z", "The harness", null],
  ["lamp-10", "Show opening hours on the front page", 1, "feature", "2026-12-23T19:00Z", "5", "verify", "2026-12-28T01:35Z", "The harness", null],
  ["lamp-11", "List the books due this week", 1, "feature", "2026-12-24T17:00Z", "2", "slot", "2026-12-27T23:00Z", "The harness", null],
  ["lamp-12", "Sort the waiting list by date", 1, "feature", "2026-12-24T18:00Z", "2", "files", "2026-12-28T00:12Z", "", "lamp-2"],
  ["lamp-13", "Shorten the notice for a late book", 2, "task", "2026-12-24T19:00Z", "2", "nothing", null, "The harness", null],
  ["lamp-14", "Charge the fine for a lost book", 1, "feature", "2026-12-24T20:00Z", "1", "waiting", "2026-12-24T20:00Z", "", "lamp-6"],
  ["lamp-15", "Lend books to other libraries", 3, "feature", "2026-12-25T17:00Z", "1", "parked", "2026-12-26T17:00Z", "The Lead Product Manager", null],
  ["lamp-16", "Everything a reader does with a hold", 1, "epic", "2026-12-25T18:00Z", "1", "covered", null, "Its smaller pieces", null],
  ["lamp-17", "Count the visitors on a rainy day", 3, "task", "2026-12-25T19:00Z", "1", "unread", null, "The harness", null],
  ["lamp-18", "Let a reader place a hold", 0, "feature", "2026-12-18T17:00Z", "6", "merged", "2026-12-23T21:00Z", "Nobody", null],
  ["lamp-19", "Show a book's shelf", 1, "feature", "2026-12-18T18:00Z", "6", "merged", "2026-12-24T21:00Z", "Nobody", null],
  ["lamp-20", "Add a paper sign to the door", 3, "task", "2026-12-19T17:00Z", "x", "done", "2026-12-22T21:00Z", "Nobody", null]
];
