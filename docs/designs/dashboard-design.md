---
id: dashboard-design
kind: design
title: 'The dashboard: one read model that every surface shows, and a local page that shows it and takes only the operator''s own decisions'
supports:
    - v1-goals
covers:
    - internal/readmodel
    - internal/dashboard
    - internal/cli/dashboard.go
    - internal/cli/dashboardaccess.go
    - internal/cli/dashboardacts.go
    - internal/cli/dashboardchild.go
    - internal/maystart/inside.go
checked_at: 575fea716704a06554ea5e45e94a219bf123f29a
built: partly built
parent: dashboard
status: active
revision: 12
changed:
    action: amended
    by: architect
    at: 2026-12-31T01:52:32.948747Z
    reason: 'The section named the wrong place for the generated token: dashboard/token under the product''s state root, which every session can read. Read at main 575fea716: TokenPath in internal/runstate/dashboard.go and DashboardSecretsFolder in internal/runstate/secretfile.go keep it at services/dashboard-<product id>/token under the harness''s state root. Only that fact, and the folders the mode applies to, change. Part of correcting the documents whose text or built marks are wrong (yoyodyne-hczrn).'
approved:
    policy: approvals.designs
    revision: 12
    by: harness
    at: 2026-12-31T01:52:32.948747Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 280, for document-280.1 under the automatic approval policy
---
# The dashboard

Part of: overview > dashboard

## What this is for

The operator can see what the harness does in several places: the conversation, `yoyo status`, `yoyo cost`, the Slack threads and the dashboard. If each of those works out its own answer, every new one is another place where a number can disagree with the tracker, and the operator ends up judging between them. This design prevents that. The harness works out status, throughput, cost and capacity once, on the server side, in one read model, and every surface only shows what it is given. The dashboard is a page on this machine that shows that read model and also lets the operator take the decisions that are already his, without becoming a second place where work state is kept.

It serves these goals in [the v1 goals](../product/goals/v1-goals.md): the operator can see what the harness spends on his behalf; the harness's surfaces read clearly, which is a standing goal; and development runs nearly autonomously, so his attention goes only where it is needed. It also serves the milestone measure of useful work per hour of the owner's attention: a page that puts his own decisions far down and counts them five times costs him time every time he looks.

How the code works now is in [the dashboard part description](../parts/dashboard.md). This design keeps the decisions, why they were made, what is built and what is not.

## Where this design came from

On December 16, 2026 this design replaced four designs, under the documents pass's rule of one design for each subject (yoyodyne-lssw.3): the observability read model and dashboard design, the design pass over the main page, the browser tests design and the Blocked list in groups. Each one moved to the history folder and names this design as the one that replaced it. Their decisions stand unless this design says otherwise. Three things changed in the merge, and each is said where it applies:

- **The token is never in a cookie.** The old design said a token could come in a header or a cookie. The code takes it only from the Authorization header, and rule 2 of the part description says why. This design now says the same.
- **A document decision names what was shown.** Approving or declining a document from the page names the conversation it was shown from and a digest of the text shown. That rule was built after the old design was last revised, and is stated below.
- **The top status band is gone.** The old design described the band, the band's top line and links from it. The page design pass removed the band, so this design says where each of those things now appears.

## What is built and what is not

Built, as the part description says: the read model and every query below; the main page in the order below, with its rules on figures, folding, labels and times; the Blocked list in groups and the separate list of reports not yet handled; the summary; usage limits; the team at work; what the spend accomplished; the work items page, which shows every work item and its state; the backlog, delivery and Design Documents pages and the page for one document, with the acts that page takes; the security rules; approve, decline and ask about it first; the supervisor's handling of the dashboard and its generated token; and the browser tests, with the machine set up for them.

Not built:

- the view of every work item on the main page. It is on a page of its own today, and [its design](every-work-item-and-its-state.md) says which of its build pieces are built;
- the operator's decisions on a work item: answering one on the item's row or card, answering a role's question on the page, recording a step only a person can take, the acts about open epics and their budgets, and the link to a pull request a person merges. Acting from the dashboard, below, sets each of them;
- the two acts on an item's card, starting a run and releasing a hold, also described there.

Everything under Deferred is left out on purpose.

The rules every page follows are in [Dashboard styles](../parts/dashboard-styles.md), and that document keeps the one list of which of them are not built yet. The change that builds a rule takes it off that list. Where this design describes something one of those rules sets, such as the one line that sections with nothing in them share, it describes the page with the rule built, and that list says whether it is.

## The read model

The read model is a Go package that has no HTTP or drawing code. It reads only durable records that already exist (run state, normalized event logs, the tracker, conversation records, the report pile and recorded prices), and it writes nothing. The read model owns working things out and deciding which work they belong to. Each surface owns how it presents the result, and nothing else. Its queries give:

- the health of each source and the time it was read, on every answer;
- active invocations, each with role, backend, model, account alias, configuration revision, work item id and title, phase and start time;
- queued work and what needs the operator's attention;
- counts by pipeline stage, recent changes between stages, and a bounded list of recent activity;
- integrated work over daily and weekly windows, counting the same events the command line counts;
- provider cost, each figure one of the four kinds that [provider usage and cost](provider-usage-and-cost.md) defines: reported, estimated, unknown and comparison only. No total adds two kinds together. Each total shows its reported and estimated parts, its comparison figure apart from both, and its unknown share as a count of calls and a percentage. Unknown is shown as unknown, never as zero. A figure tied to no work item is counted in the total and shown under its role and conversation, never dropped;
- capacity for each configured account: model, active invocations, state (healthy, waiting, usage limited or capacity blocked), reset time and recent capacity events. `yoyo status --json` carries the runs that are waiting on capacity as `standing.capacity_blocked`, each with its reset time, how long it has waited, and what would free it;
- usage limits, what the spend accomplished, the team at work, one piece of work, the backlog, the delivery measures and the summary, each described below;
- factory problems, described below;
- program managers: for each configured instance, its name, lane, status (blocked, stale or working, as [the program manager design](program-manager.md) says), its open restart requests and its lane report, served whole one instance at a time. Where a lane report cites a problem, the read model adds that instance's remedy, account of the cause and fixing item to the problem;
- the rendered text of everything a role wrote that names a work item, under the rules of [the work item references design](work-item-references.md).

It also serves what Slack needs, such as status for each item, directive marks and item titles, so Slack shows these answers and works none out itself.

**Honesty belongs to the read model, not to the page's style.** Every figure names its time window, every source carries its health, and every cost total shows its kinds apart and names its unknown share. A source that is out of date or cannot be read makes the answer visibly worse. It never quietly makes the answer smaller.

### Factory problems

A factory problem is something the line is not doing that the goals say it should, where nothing in the ordinary flow will fix it. Problems are worked out from the records, never from what a role writes. Each problem has one of four kinds, which the page words as the page rules below say:

- **Not working:** the harness failed at its own work, such as a firing refused before its first turn, a tracker listing it could not read, a part the supervisor left down, or a page that cannot be built.
- **Stalled:** something should be moving and is not, such as a stall record, idle slots while ready work waits, a recorded decision nobody tried to carry out, or a queued merge whose checks cannot be read.
- **Blocked:** somebody owes a decision and has not made it. These are shown in the Blocked list rather than under Problems.
- **Slowed:** work is running but slower or limited, such as a stage held back under load, a provider limit, or a part running an old build.

A deep queue, a run in progress and a green queued merge are not problems. A problem is identified by its kind, cause and subject, and every occurrence with that identity counts toward the same problem. Each carries: what is wrong, in one sentence; when it was first and last seen; its count; what it has cost so far (runs, decisions waiting behind it, hours the line stood still, and money in its kind of cost); who moves it; the admitted item that fixes it, found because that item cites the problem's source record, or the words `none admitted yet`; and the source records.

**Who owns each entry.** The read model calls the resolver from [ownership and the operator](ownership-and-the-operator.md) once for each entry and carries what it returns: owner, reason, remedy, capability and who has to act. Every surface shows that answer and works out no owner of its own.

**Only what the operator must act on is put to him.** What `yoyo status`, the page and the channel show as needing a person is exactly this: the problems whose owner is the operator for a reason on his closed list, plus two kinds of request he holds by design. Those two are a proposal to change the brief or the goals in a way that changes intent ([who approves a change to intent](../decisions/who-approves-a-change-to-intent.md)), and a directive waiting for his answer. An entry a role or the harness moves is shown to him but never asked of him. A problem that only needs a step from his hands is shown as the harness's fault, under that heading.

## The main page

On December 3, 2026, at about 18:40 PST, the operator wrote that the dashboard was a mess: the layout was bad, the labels were wrong, and some lists could be folded while others could not. The dashboard epic's design pass over the whole page (yoyodyne-9515.2) set the page out as below, and its four fixes built it. On December 23, 2026 the operator asked for each epic to be a card on the page; section 2 and the rule on cards below are that decision.

### The sections, in order

`internal/dashboard/browser/sections.json` records this order, and the browser tests hold the page to it.

1. **Waiting on you.** Group 1 of the Blocked list, open when the page loads. Each entry shows its step and, where the page can take the decision, the controls for that kind of decision, which acting from the dashboard sets. Today those are Approve, Decline and Ask about it first. The heading carries the count. When the list is empty it says `Nothing waits on you` on one line.
2. **Open epics,** only while epic mode is on: one card for each open epic, in the order the read model lists them, as the rules on epic cards below say. While no epic is open, the section is named in the one line at the foot of the page that sections with nothing in them share, as rule 17 of [Dashboard styles](../parts/dashboard-styles.md#rules-that-must-hold) says. In goal mode the section is neither shown nor named.
3. **Summary,** for today or the last 7 days, without its fourth answer, because section 1 is that answer.
4. **Running now:** the team at work. Directly below it, under its own heading **Waiting**, comes each run in flight that nothing is working on now, with what it waits on and since when. It is part of section 4 for the numbering in this design, because both list runs in progress; the page shows it as a heading of its own, and `sections.json` lists it as one.
5. **Where the work stands:** Admitted, Held back by what each waits on, and Startable. Running and landed work are in their own sections.
6. **Waiting on a decision:** groups 2 to 8 of the Blocked list.
7. **Problems:** Not working, Stalled, Slowed, and Cleanup after finished work. The factory flow program manager's remedy is shown where its report cites an entry, and its lane report summary heads the section. A provider running slow or limited appears here as entries; it has no section of its own.
8. **Reports not yet handled.**
9. **Merge queues,** only where the product has one.
10. **Spend:** the last 24 hours and the last seven local days by kind (runs, conversations, branch reviews, exchanges, side threads), a daily list for 30 days behind it, each account's usage reading, and a link to what the spend accomplished.
11. **What finished:** the same two windows, giving endings only in the run history's own words, with cost left to Spend.
12. **Program managers:** each instance with its full name, lane, status and a link to its lane report.
13. **The operator's interventions:** today and the last four weeks.
14. **Items the operator raised on purpose,** only where an unfinished item carries the `raised-by-operator` label or the work items could not be read: one line for each, giving the item with its priority, labels and title, when he raised it, his words, how many waiting items it stands ahead of now, and how long since his last word on it, read from the label and its note as section 6 of [reviewing unmet goals](unmet-goal-review.md) says.
15. **MCP calls,** only where the product has made some.
16. **Intake messages,** only once a scheduled intake query has run: how many messages the intake has read, counted by how each ended, read through the read model and never showing a message's text, as [scheduled message intake](scheduled-message-intake.md) says.

**This order is due to change.** On December 27, 2026 the operator asked for one view of every work item with its state. [Every work item and its state](every-work-item-and-its-state.md) designs it and says what becomes of each section above. The view replaces sections 4 and 5, and section 6 keeps only entries about no single work item. The view is on a page of its own first, and the order above stays true until the view takes its place on the main page.

The page header holds the product name, when the page last read the harness, one link reading `Waiting on you: N` that goes to section 1, and links to the work items, backlog, delivery and Design Documents pages. It also holds the one sentence saying which mode the factory is in, in the words the read model gives. The epics themselves are in section 2, not in the header. There is no band of figures at the top.

Further pages sit beside the main page: the work items page, until the view it shows moves to the main page; the backlog page; the delivery page; the Design Documents page that [design document upkeep](design-document-upkeep.md) describes; and a page for each document. Each is linked from the header, except a document's page, which the Design Documents page links to, and each links back. They are separate pages so the main page stays one screen of what is happening now.

### Rules for the page

The rules every dashboard page follows are in [Dashboard styles](../parts/dashboard-styles.md#rules-that-must-hold), which the operator asked for on December 28, 2026: how a state is shown, how a list folds, how a time is written, how work is named, the four states of a panel, and the colours, sizes, edges and buttons. They are stated there and not here. What follows is why some of them were chosen, and what is settled for the main page alone.

- **Each figure has one home.** What waits on the operator is in section 1 and the header link; each epic's own counts on its card in section 2; runs in progress in section 4; held work in section 5 by what it waits on and in section 6 by entry; landed work in section 11; cost in section 10. The summary may state a figure once as the headline for its period, and that figure must equal the figure in the section that is its home. A section that needs to refer to another figure links to it rather than repeating the count. An epic card's counts are that epic's members only, so they are not a second home for the product-wide figures.
- **Folding.** Lists fold one way because, on the page this design replaced, some lists could be folded and others could not. The button that folds a list carries `aria-expanded` and opens nothing else. Lists open when the page loads, except the groups this design says open closed, Cleanup after finished work, and each epic card's history. The window listing the items behind a figure opens only from a link worded `List the N items`. The item card and the decisions window stay as windows. A folded or expanded list stays as the operator left it when the page rereads the harness, until the page is reloaded.
- **One list shows more than 10 rows on load.** The view of every work item shows 100 rows at a time with a button for the next 100, on its own page and later on the main page. Its filter, not a short first list, is what keeps it readable. Every other list keeps to the 10 rows that rule 3 of Dashboard styles sets.
- **A merge queue entry leaves the list once handed back.** The read model counts an entry that was handed back as finished, alongside entries that landed, were released or were set aside. A queue shows its waiting entries, then at most the 3 that left most recently, each saying how it left, under the heading `N waiting to land; M left the queue`. The queue's own record is not changed.
- **Labels use ordinary words.** The problem kinds read: `Not working: a part of the harness is down, a task keeps failing, or a record cannot be read`; `Stalled: work that should be moving and is not`; `Slowed: work running slower or limited, including work held until the AI provider has capacity`; `Cleanup after finished work: on closed items, or cleanups handed to the development manager; none of it counts as stalled`. Where a reading is out of date, the header says `this reading is out of date` and why. No stored value is shown as it is stored. Run stages, problem kinds, entry kinds, epic states, queue modes and states go through one table of words in `page-words.js`, and a Node test checks that table against the read model's lists, so a new value with no words fails.
- **Times.** One way of writing a moment lets the operator compare two of them without working anything out: `14:05 PST` for today, `Dec 2, 14:05 PST` for an earlier day. Durations are written in words, such as `2 hours 5 minutes`. A Go test renders the standing for every saved sample and fails on any moment the read model writes in UTC or without its zone.
- **Where a title comes from.** Work is named by its title because nobody remembers which item a number is. Where a problem or Blocked entry's sentence carries a work item, its heading is that item as `work_item_names` names it, and the read model's sentence follows, unchanged, on the line below. The read model puts every item those entries carry into `work_item_names`, so the page never builds a name itself.
- **Sections with nothing in them.** The operator asked for these to take one line together, so that what is happening now is not spread out by sections saying that nothing is. How they share that line, and which sections keep their place, is rule 17 of Dashboard styles. It changes no section's place in the order above: a section returns to its place when it has something to show. In epic mode with no epic open, Open epics is one of the sections named in the shared line.
- **Lists read down the page.** A list is one column, read from top to bottom, no wider than about 75 characters of text. Side by side columns are used only for short figures, such as the spend windows, and for the epic cards in section 2, as the next rule says. Every list inside a card still reads down the card in one column.
- **Epic cards may sit side by side.** An epic card is one block about one epic, not a row of a list, so the cards may sit in columns where the window is wide enough. Each card is at least about 45 and at most about 75 characters of text wide. As many cards sit side by side as fit at that width, and never more than three. Below the width of two cards, as on a phone, they sit in one column. The cards read left to right and then down, in the read model's order, and that is also their order for the keyboard and for a screen reader. A card is as tall as what it holds; cards in one row do not stretch to match.
- **What an epic card shows, in this order.** First the epic's title, with its identifier once after it. Then its state, in the words `page-words.js` gives it. Then a progress bar with the count written beside it, such as `44 of 50 done`, followed by the running, ready and waiting counts, leaving out any that are zero. Then the members running now, by title. Then what the epic is held by, grouped by who has to act, with the operator's group first. Then its cost, with its limit where one is set, each figure in its kind of cost. Where the members could not be counted, the card says that and why in place of the bar and the counts. An epic with every member done is a short card that says so, with its history still folded under it.
- **An epic's history is folded.** Under one control on each card, closed when the page loads, sit the members taken out and the operator's words for each, the members that joined without the operator, how each member was counted as done, and the comments left on merged members after delivery. Nothing that the epic block shows today is dropped; it is either on the card or in its history.
- **The card reads the read model's fields, not its sentences.** The card is drawn from the same epics reading `yoyo status` uses: each open epic's counts, state, waits, budget, cost, taken out, joined, feedback and how each member was counted as done, as separate fields. The page never takes a sentence apart to find a figure. The read model adds the running members' titles to that reading where it does not carry them yet. `yoyo status`'s own output does not change. The browser tests cover an epic with work running, an epic with everything done and a long history, an epic held by the operator, goal mode, and a window as narrow as a phone.
- **A card shows what is recorded.** An item's card shows the fields that hold a value. The empty fields are named together on one last line, such as `Not recorded: Target branch, Build on disk`.
- **Looks matter, but never claim more than the read model does.** The page must look good, because a page that is hard to read costs the operator time every time he looks. It must never suggest more precision than the read model claims, which is why a state is always a word, and a figure nobody could read is never zero. The page polls the harness; nothing is pushed to it. A source that cannot be read is marked and the rest of the page stays usable.

Two other ways of placing the epics were rejected. Keeping them as lines in the header, with the detail at the foot, is what the page did before December 23, 2026, and it buried what an epic is doing and waiting on under its history: that day the four open epics came to 75 lines at the foot. Folding the epics into Where the work stands would mix one epic's counts with the product-wide figures that section is the home of. Cards straight after Waiting on you were chosen because, while epic mode is on, the named epics are what the factory is working on, and the operator asked for them as cards.

### The summary

The page and `yoyo status` show the same short summary, built from the same answer. `yoyo status` opens with it. It answers five questions, always in this order:

1. **What landed:** changes merged in the last 24 hours and in the last seven local days, with code changes counted separately from document publications.
2. **What is in progress:** each run, its work item, and the newest result it recorded.
3. **What is blocked:** each blocked entry with who it waits on and the next step, and the runs that ended without landing, grouped by why, with counts.
4. **What needs you:** the entries that are the operator's to act on, as described above, or the words saying nothing needs him.
5. **What it cost:** spend over the same two windows, each figure in its kind of cost.

It keeps no figure of its own; it is built from the standing, throughput and spend answers. Run ids and stop causes are kept out of the summary's main text: on the page they sit in a folded list under each answer, and in `yoyo status` they appear only with `--detail`.

## The Blocked list in groups

On December 2, 2026, the operator looked at a Blocked list 89 entries long and asked that it be grouped by who or what each entry waits on; that the entries he can do something about come first, with what he can do; and that work outside every open epic be kept apart while epic mode is on. On December 3, looking at 20 reports listed as blocked under the development manager, he said: "They say 'blocked'". The rules below carry both.

The Blocked list holds work waiting on a decision somebody owes, or on other work, and nothing else. A report not yet handled is not blocked work and is listed apart, except where the ownership resolver gives it to the operator with a step he can take. The read model groups the entries once, in its blocked groups code. The page, `yoyo status` and `yoyo status --json` show the same groups, order and counts.

### Whether a role's pass will start for an entry

While epic mode is on, a role's pass starts only for an event of an open epic. The read model's code for the events of the named epics lists those events, and the harness's record of which role each event now goes to (`internal/epicwake`) says where each one sits. An event moves to the Lead Product Manager after two passes of its role end without settling it. After two of her passes also fail to settle it, it is shown in status as a problem and starts nobody's pass. A role's pass will start for an entry when an event about the entry's work item or report is currently with that role. When the record cannot be read, every event is treated as being with the role it was owed to. With epic mode off, every role's pass will start for every entry its owner names. The grouping calls that code and the code that decides whether work may start (`internal/maystart`), and keeps no copy of either rule.

### The groups, in order

Every entry is in exactly one group. The groups are tested in this order, and shown in this order:

1. **Waiting on you.** Entries the resolver gives to the operator for a reason on his closed list, with a step he can take now. Entries outside the open epics stay here as well. This group also holds a document a role wrote that is waiting only for the operator's approval, with its approve and decline step. The document is still the role's; only the step is his. A document that the harness approves by itself offers him no step and does not belong here.
2. **Waiting on the Lead Product Manager.**
3. **Waiting on the architect.**
4. **Waiting on the development manager.**
5. **Waiting on** each program manager instance, one group for each, named in full.
6. **Waiting on other work,** each entry naming the unfinished item that holds it.
7. **Waiting on a fault in the harness:** entries the harness owns; entries that name the operator but offer him no step; and, while epic mode is on, entries for work inside an open epic whose role's pass will not start for them.
8. **Outside the open epics,** only while epic mode is on: every other entry for work outside every open epic, and every entry that names no work item.

A decision that a role owns but that needs something only the operator can do is placed before any test about epics or passes, because the operator acting is what moves it, not a pass of the role. A document waiting only on his approval goes to group 1. Any other such decision goes to its owner's group, 2 to 5, and is counted there. It is never placed in group 7 or 8. This rule was approved on December 15, 2026 and built by the fix for documents waiting on the operator's approval that status did not show (yoyodyne-3l14). Without it, the overview's first version waited about 19 hours without status showing it.

Apart from those decisions, groups 2 to 5 take an entry only when its owner is that role and that role's pass will start for it. While epic mode is on, an entry inside an open epic whose role's pass will not start for it goes to group 7 with the sentence `This waits on the <role>, but nothing will start the <role>'s pass for it; the harness has to be fixed`. An entry outside every open epic in that position is waiting by design and goes to group 8. A program manager's events go to the Lead Product Manager while epic mode is on, so its entry goes to group 2 where her pass will start for it, otherwise to group 7 if it names a member of an open epic, and to group 8 if it does not. An entry that names the operator but offers no step, or fewer answers than its question accepts, goes to group 7 with the sentence `This names you, but offers no step you can take; the harness has to be fixed`. Each entry that group 7 takes by these two rules is also one factory problem of kind Not working, showing the same sentence.

A group with no entries is not shown, except group 1. Within a group, the entry that has waited longest comes first. The Blocked count, the summary's third answer and the Blocked line in `yoyo status` count groups 1 to 7 only.

### Open and closed, and what the operator can do

Group 1 is the page's first section and is open when the page loads. Groups 2 to 8 are in Waiting on a decision. Each one is closed when the page loads and still shows its name and count, for example `Waiting on the architect: 10`. The operator first asked for every group to be closed on load, group 1 included. Once the band at the top was gone, a closed group 1 would have hidden the only steps he alone can take behind a click.

Every entry in group 1 gives either the whole command, in backticks with one sentence saying what it does, or every answer the question accepts, each with its command or control and what it causes. An entry leaves group 1 the first time the page reads the harness after his answer is recorded.

### Outside the open epics

Whether an item is inside an open epic comes from the same function that decides whether work may start. Group 8 is shown last, closed, under `Outside the open epics: N` and the sentence `Nothing here starts until it is added to an open epic, or epic mode is turned off.` Its entries are counted only beside its own name. With epic mode off, group 8 does not exist.

### Reports not yet handled

Reports not yet handled have their own section, `Reports not yet handled: N`, which is closed when the page loads and is never worded as blocked. Its groups are: for the Lead Product Manager, which also holds every report addressed to no role; for the architect; for the development manager; `For a program manager`, one group for all instances, because a report records the role it is addressed to and not the instance; and, while epic mode is on, Outside the open epics. A report goes under its role only when a pass of that role, or of the Lead Product Manager for a program manager's report, will start for it. In practice that means a report naming an item of an open epic, or a critical report. Any other report goes to the last group, under the sentence `These start no pass while epic mode is on: each names no work in an open epic and is not critical. They are read when epic mode is turned off, or when what they name joins an open epic.` That group is not counted in N. Within a group, critical reports come first, marked `critical` in words, then the rest, oldest first.

An open epic is never an entry of its own. A report about the harness follows the same rules as any other report, and the harness's own problems stay on the Problems list whatever epic mode says.

### What `yoyo status` prints

One line for each group of the Blocked list, with its name and count; every entry of group 1 with its step; then `Reports not yet handled: N` and one line for each of its groups. The sentences for group 8 and for the reports' last group are printed on their lines. `--blocked` prints every entry of both lists. `--json` carries both lists, each group with its name, its count, whether that count is in the list's total, and its entries.

## Usage limits across providers and accounts

The `usage_limits` query returns one entry for each limit each configured account reports: provider, account alias, the limit as the provider names its period, the share used as a measured percentage or `not recorded`, the reset time in the operator's zone with the zone named, when the reading was taken, and the runs and conversations held on it. It reads only what the adapters and the usage limit log record.

Each limit is in exactly one state: **limit reached**, when the provider refused work because of it or reports it fully used; **near limit**, at 80 percent or more; **fine**, under 80 percent; **not recorded**, when no share was reported or the latest reading is more than an hour old. The state is always printed in words beside the figure. All surfaces share the 80 percent mark, and changing it means revising this design.

With one account, the reading shows that account's limits. With more than one, it names the single limit most likely to hold work: first, a reached limit that is holding work, choosing the one holding the most runs and conversations and then the one that resets latest; otherwise, the near limit with the largest share used; otherwise, the limit with the largest share used. Remaining ties go to the account alias in alphabetical order. For example: `Codex, account b: weekly limit 86% used, near limit, resets 14:00 PDT — 5 more limits`. On the page this reading is in Spend, beside each account's reading. `yoyo status` prints it with one line under it for each limit that is near or reached.

A reached limit that is holding work is a Slowed problem that names the limit and its reset time. So is an account with work assigned whose limits read `not recorded`. A near limit is not a problem. Nothing here is put to the operator: a reached limit is waited out, and moving work between accounts is the routing that [provider adapters and execution endpoints](provider-adapters-and-endpoints.md) already does. An average across accounts was rejected because it hides the one limit that is holding work.

## The team at work

The `team` query returns one row for each role conversation, for each configured developer slot, and for each review in progress. Each row has who it is, the work item it holds, the phase, when the phase began, the latest recorded activity and its time, and how fresh the reading is. Each row is in exactly one state:

- **working:** an invocation is running and its event log recorded activity in the last five minutes;
- **waiting:** it is held on something that will arrive without anybody deciding, such as a provider reset, a check, a free slot or a queued merge, and the row says what;
- **blocked:** it is held on a decision somebody owes, and the row links to that problem;
- **idle:** nothing is assigned or running;
- **stale:** the records support none of the above. A reading the read model is unsure of is stale, never working.

Recorded activity (turns, tool use, files touched) is shown apart from verified progress (checks passed, a review approved, a change merged), and the two are never combined. Below the rows are the last day's handoffs: from what, to what, the item, and the time. The `work` query shows one work item in four parts: what was asked for, what changed, why it was accepted, and what is uncertain. A part with nothing recorded says `not recorded`.

## What the spend accomplished

The `accomplishment` query, served at `/api/accomplishment`, opened from Spend and printed by `yoyo status --spend`, shows what the spend led to. It is built every 15 minutes, and an answer more than 30 minutes old is shown as out of date.

Each turn of the Lead Product Manager, the architect, the development manager and each program manager is in exactly one class, tested in this order: it **repeated an earlier one** (same role, same inputs, same outcome); it **unblocked delivery** (work it admitted, released, decided or repaired then moved on); it **changed nothing**; or it **changed something, but no work has moved yet**. The class is worked out from the records, never from what a role says about its own turn, and the four shares add up to the whole.

A review counts as preventing a defect only where a later revision from the developer followed its finding and a later review accepted it. A finding with no later revision is shown apart. A completed item's cost has four parts that never count the same money twice: development, its first developer attempt; review, its first review; retries, every later attempt; and management, an equal share of each management turn that named it. A turn that names no item is counted under its role. The first week shown is October 17 to 24, 2026.

## The backlog and delivery pages

**The backlog page** charts work filed, open and closed over time. `/api/backlog` gives, for every item: filed time, closed time, priority, labels, kind, who does the work, whether it is ready or waiting and on what, who filed it, and its parent. Times come from the item's own record, never from its dependency records. An origin that was not recorded is shown as `not recorded`. A part split from an item counts under its parent by default, with splits shown as their own series and one control to count them as filings instead. The chart can be split by priority, who does the work, label, ready or waiting, or who filed it, hourly, daily or weekly.

**The delivery page** gives daily and weekly figures from `/api/delivery`, each saying which records it came from and showing `not recorded` rather than zero. Durations are shown as the median and the 90th percentile. The figures are: deployments (merges to main); lead time from filing to merge, split into queued, developing, checks, review and repair, and merging; change failure rate (a revert, main failing its checks on the merge commit, or a defect filed within 48 hours that cites the change); recovery time for Not working and Stalled problems; rework rate, with merges whose item has no kind shown beside it; the operator's interventions per merged change, shown as at least the recorded count; the share of merged changes that passed both their first check run and their first review; and tokens per merged change, by model.

**The chart library.** Both pages draw with `Chart.js` at one exact version, stored in `internal/dashboard/assets` and served by the dashboard itself, with a file beside it recording its version, source, checksum and MIT licence. No other script from outside this project is allowed without a revision of this design naming it. These two pages and what the spend accomplished are the only readings that use a date range the operator chooses.

## Web security

These are the repository's rules for any web service it runs, set here. The part description states them as built, as its rules 1 to 11.

- **It listens only on a loopback address,** such as 127.0.0.1 or ::1. An address that is not loopback is refused twice: when the configuration is loaded, so no command starts with a setting the dashboard cannot use, and again where the listener is opened, which covers an address given on the command line. Each refusal names the address and this rule. Neither refusal falls back to loopback, because a dashboard that starts somewhere other than where it was configured hides the mistake. The non-goals keep the page local and not hosted, and the Lead Product Manager ruled that it stays on this machine (yoyodyne-ifd.432.40). Reaching it from another device is not offered in v1. Doing that safely would need encryption and a way to prove who is connecting, which v1 does not take on.
- **Every request that reads state carries a token,** in the Authorization header only: never in a web address, which reaches browser history and logs, and never in a cookie, which on 127.0.0.1 is sent to every other port. Tokens are compared in constant time.
- **Host and Origin must name the bound address, localhost, or a host in `allowed_hosts`,** on the bound port. `allowed_hosts` never changes where the dashboard listens.
- **A restrictive content security policy** on every response allows only this origin's own script and style, and nothing from a CDN.
- **Everything shown is escaped.** All text from users, models, the repository or Slack is untrusted and escaped. No secret, credential or private identifier enters the read model or the page.
- **Any failure refuses the whole answer.** A reading whose later build failed is served as the last good one, with the failure shown beside its age.
- **Plain HTTP on loopback.** Nothing leaves the machine, so v1 adds no encryption.

## Acting from the dashboard

The dashboard is a view of the read model, never the thing that runs the work. It owns no workflow, conversation, provider or configuration state. The only writes it makes are the operator's own decisions, each carried out by the same code the command line runs for the same act and recorded the same way. It offers no act the command line does not. This is the limit [the v1 non-goals](../product/goals/v1-non-goals.md) have set since the operator's change of October 11, 2026.

### Who a session is

The shared token reads everything and belongs to nobody, so every act it asks for is refused. A person who acts binds their own token under the operators settings as `dashboard_token`. It is a file in the harness's services folder, which no agent session can read: `dashboard-<product id>/dashboard.<name>.token` for the setting `file`, which the dashboard creates where there is none, or `secrets/yoyo-dashboard.<product id>.<name>` for `keychain`. A person's token must be at least 64 characters, must not be the shared token, and must not be held by anybody else. For now only the operator may be bound. Binding anyone else is refused until this design and the v1 non-goals are revised to allow it.

### What the operator may decide from the page

The page lists every entry in Waiting on you that is a decision: documents waiting for the operator's approval, proposed changes waiting on them, and the other decisions the resolver names them for. Each shows what it is, which role put it there, what each choice would do, and the item it serves.

A document, a proposed change and proposed work have three controls. Approve and Decline are one click each and take the command line's own act. Ask about it first asks the role a question about that entry and takes no act. The other kinds of decision have controls of their own, in the table under the operator's decisions on a work item.

Each act needs a grant the person holds, never the token: owning intent (`own-intent`) for a document, proposed work or a concern; deciding amendments (`decide-amendments`) for a proposed change, with owning intent beside it where the document is the Lead Product Manager's; and directing work (`direct-work`) for settling an owed step. Asking needs the same grant as deciding. An act arrives as one JSON object of at most 16 KiB with no unknown fields. The decision is read fresh from the durable records before anything is done, and one decided since the page last read is refused.

**A document decision names what was shown.** Approving or declining a document names the conversation the page showed it from and a digest of the text shown. If either one is missing the act is refused, and if either differs from the waiting document the act is refused and nothing is done. This makes sure the operator decides exactly the text they read. The read model carries the conversation and the digest with each waiting document.

**The page for one document takes acts of its own:** asking about a passage, sending an edit to it, and saying whether an agreed passage holds where that is a matter of judgment. [The document tree as the specification](document-tree-as-the-specification.md) describes them. Judging needs the grant to own intent, and is recorded as `yoyo document judge` records it.

Any further act the command line offers comes by a revision of this design that names the act, the grant it needs and the record it writes. Until then the page refuses it.

### The operator's decisions on a work item, not yet built

On December 29, 2026 the operator asked to answer their own decisions on the work item they are about (yoyodyne-x3ma4). Until then this design allowed only two acts on an item's card, starting a run and releasing a hold, and only three controls on any decision. This section replaces both limits.

A decision tied to a work item may be answered in three places: under Waiting on you, on the item's row in the view of every work item, and on the item's card. It is one decision wherever it is shown. It is counted once, and an answer in one place clears it from all of them. [The design of that view](every-work-item-and-its-state.md) says how a decision is tied to its item, what the row and the card show, and what happens when a decision is answered elsewhere, changes while it is open, or fails to send. This section says which acts are allowed:

| The decision | The act | What carries it out | The grant it needs | The record it writes |
|---|---|---|---|---|
| A document or a proposed change | Approve, Decline, Ask first, as above | as above | as above | as above |
| A question from a role | one of the answers it offers, the operator's own words, or Ask first | the answer the conversation takes, as `yoyo chat` or `yoyo agent chat` gives it | `own-intent` | the answer, in that role's conversation |
| A step only a person can take | what they did, recorded as done | the code of `yoyo gate record` | `direct-work` | the record of that step on the item that declares it |
| An item outside the open epics | add it to an open epic, or keep it out where the harness has asked, with their words | the code of `yoyo epic add` and `yoyo epic remove` | `own-intent` | the record of named epics |
| An epic's budget | a new limit | the code of `yoyo epic budget` | `own-intent` | the record of named epics |
| A pull request a person merges | none; a link opens it on GitHub | the operator, on GitHub | none | GitHub's own |

- **Every one of these acts names what was shown.** It carries the decision's identifier, the conversation where the decision is kept in one, and a digest of the text shown. The harness reads the decision fresh, and does nothing where it is no longer waiting or its text differs.
- **The person's own token shows that a person is acting.** Some of these commands refuse a process the harness started, and a dashboard run by the supervisor can be one. The commands keep what they refuse today. The page calls the function under the command, and only for a request that carries a person's own token with the grant in the table.
- **An act that is hard to undo asks once more,** naming the item or the epic by its title: recording a step, adding to an epic, keeping out of one, and changing a budget. Any other answer is sent by one press.
- **A decision a role owes offers no act.** It is shown with who decides it.
- **There is no button that merges a pull request.** The command line has no such act. It would merge with the harness's account, so the record would show the harness where a person was required.

**The acts about epics change a rule, and wait for it.** Rule 2 of [the epic mode part](../parts/epic-mode.md#rules-that-must-hold) says the record of named epics is written only through the operator's acts, which only a command the operator runs may open, and that a test holds the folder to the list of files that do. Adding to an epic, keeping out of one and changing a budget from the page write that record without such a command, so while that rule reads so it forbids them. What the rule protects does not change: only the operator's own act writes the record, and no role and no scheduler can. What changes is that a request carrying a person's own token, with the grant to own intent, counts as the operator's own act beside a command they run. Section 1 of [the epic mode design](epic-mode-design.md) already allows this, from when this design names the acts and they are built, and states the limits on it. The architect revises rule 2 of the part to match, and build piece 8 does not start until that revision is on main. Naming an epic, ending one, and turning epic mode on or off stay at the command line.

The pieces that build this are 7a, 7b and 8 in the design of the view. 7a answers a role's question under Waiting on you, 7b puts the first two kinds of decision in the table on the row and the card, and 8 is the rest of the table. Each lands with tests that its acts write the command's own record, that the shared token and a person without the grant are refused, and that a decision whose text changed is refused with nothing done.

### Two acts on an item's card, not yet built

On August 20 the operator asked to watch the work queue next to their conversation with the Lead Product Manager (yoyodyne-ifd.432.56). This design first planned a page of its own for that, with two acts on it. That page will not be built. The view of every work item, put in the order the scheduler pulls work, shows the same queue, and [its design](every-work-item-and-its-state.md) says what the view shows and names its build pieces.

The two acts move to the item's card, which opens from the item's row, beside the answers above:

- **start a run on this item,** which is `yoyo run <item>` through the same code and checks;
- **release a hold the operator placed,** through the command line's own command for that hold.

Each needs the grant to direct work, asks once to confirm and names the item by its title, because starting a run spends money. Each writes the record its command writes. The card offers these two and the answers above, and nothing else. Neither the view nor the card reorders, changes priority, places first, parks or admits work, because those are the Lead Product Manager's decisions.

The two acts are piece 6 in that design. It lands with tests for the records the acts write, for what is refused and for the shared token, and it takes the exact release command for each kind of hold from the command help.

### What an act records

An act records the person who took it (their name, the `dashboard` namespace and the start of a digest of their token) on the same record the command line writes, so the two differ only in who took the act and where. The record of named epics and the record of a step have no place for all of that today, so piece 8 adds one optional field to each. A session may never direct work beyond the acts named here, never reach anything an agent could reach, and never write anything but the records of those acts.

## How it runs

The dashboard is its own command. It reads the durable records and answers health and readiness requests. The browser being up is never needed for the harness to work.

**Under the supervisor.** The dashboard is one part of the product: it is started, stopped, restarted and moved onto a new build with the rest of the product. The supervisor takes over a running dashboard only when its build matches the product's and its start matches the supervisor's own record of starting it. Moving to a new build starts the new dashboard, waits until it is ready, and only then stops the old one. The two share the port while that happens, as the part description says. A dashboard on an old build is a Slowed problem until it is replaced.

**The generated token.** The token the dashboard generates each time it starts is published only to `services/dashboard-<product id>/token` under the harness's state root, in the services folder that every session the harness starts is refused. Both folders have mode 0700 and the file 0600, all owned by the user the dashboard runs as. None is followed through a symbolic link. A link, a wrong owner or permissions that are too wide are refused, never repaired. The file is written to a new file and renamed over the old one, so a reader never sees half a token. The dashboard becomes ready only after the file is published and the supervisor's own request using that token has been accepted, and until then it answers only health requests. A new token is generated only when a new dashboard process starts. A clean stop removes the file. If the file cannot be written safely, the dashboard never becomes ready and is a Not working problem; it never prints the token anywhere else instead. `yoyo dashboard token` prints the token for a person and is refused to agents. `yoyo status` names the file and that command, never the value. A dashboard a person starts by hand prints its token to their own terminal; a supervised one prints none, because its output goes to logs.

## Browser tests

The page's own script is tested under Node against saved drawings, which cannot see layout. On December 3 the operator's complaints were about layout: lists that fold in four ways, lists that never get shorter, narrow columns, and text running off the page. So the page is also tested in a real browser. The Node tests stay, because they are fast and check what the script draws in every state.

**The tool.** Playwright Test at exactly 1.56.1, driving the Chromium build that version installs, with no window. The packages are in `internal/dashboard/browser`, with their own `package.json` and no lock file. Every package down the chain is pinned exactly, and the install runs with `--no-package-lock --ignore-scripts`. A later version that adds a dependency not pinned exactly brings a lock file with it, written by the operator's assistant, who can reach the package registry. Rejected: chromedp, which needs a machine-wide Chrome at a version nobody pins; screenshots compared pixel by pixel, which fail because fonts are drawn differently on different machines; and Safari and Firefox, which cost another install and another run for no problem Chromium misses.

**How the packages reach a run.** Through the project's declared install step ([installing a project's dependencies](../guides/configuration/check-environment.md#installing-a-projects-dependencies)), which runs once in every new worktree. The step, the `dashboard browser` environment, the path check and the limit of one browser suite at a time are in `.yoyodyne/config.yaml`.

**Where they run.** The run that decides a change is `make dashboard-browser`, run by the harness outside the developer's sandbox, because Chromium does not start normally inside it. It runs as a path check for any change touching `scripts/dashboard-browser.paths`, and as the environment named by the dashboard epic's items. When the packages or Chromium are missing, it prints a line starting `yoyo check could not run:`, which spends no repair attempt. When they are present but Chromium did not start or no test ran, it prints a line starting `the dashboard browser check failed:` and fails the change. Every run ends with counts of tests that passed, failed, were expected to fail, or were skipped, in total and for each sample. The merge queue's checks and GitHub's do not run these tests.

**A developer's own run.** `make dashboard-browser-one-process` runs the same tests inside the sandbox with Chromium as one process, keeping one page for each worker through Playwright's undocumented option, which works on 1.56.1. A developer whose change touches the dashboard runs it before submitting and records the result as their own evidence. That result never decides a change. If Chromium crashes in this mode, that says nothing against the change and costs no repair attempt. [Running the dashboard's browser tests](../guides/running-the-dashboards-browser-tests.md) says how to run both.

**What the tests run against.** `internal/dashboard/fixtureserver` serves the real dashboard over saved samples, with `-json` and `-scenario`. Each test puts the sample's token in local storage before the page loads. The `long` sample, built in Go at start, holds at least 50 entries in every list, 60 in the merge queue with a third of them handed back, titles of up to 240 characters, an 80 character run with no space, and times on two days. A Go test fails if any list in it holds fewer than 50 entries. Every check runs at 1440 by 900 and at 390 by 844 with a touch screen. Nothing the tests write lands in the checkout.

**The checks.** The page is ready (also `make dashboard-browser-ready`); the sections are in the order `sections.json` records; every list folds by its one control; no list shows more than 10 rows on load, except the view of every work item; nothing runs off the page sideways.

**No test is marked as expected to fail on main.** `internal/dashboard/browsermarks_test.go` fails `make test` on any such mark. A new check the page fails lands together with its fix, or is reported so that both can be admitted together. A check is never skipped or deleted to make the suite pass.

## Deferred on purpose

Each of these arrives only by a revision of this design that names it: pages that open detail under each figure; date ranges the operator chooses beyond the three readings named above; pictures of which work is ready and which changes would conflict; pushing updates to the page; controls over a pool of accounts; and acts beyond those named under acting from the dashboard.

## Alternatives rejected

- **Each surface working out its own answer,** which lets the page and `yoyo status` disagree about the same records. This applies to the summary, the groups and the order the scheduler pulls work alike.
- **A band of figures at the top,** which caused most of the double counting, and **the summary first on the page,** because the summary covers a period while Waiting on you is what only the operator can move now.
- **A work queue page beside the view of every work item,** which would list the same items in the same order in two places.
- **Native `details` elements for folding,** which cannot carry the count and `Show all` the same way in every browser.
- **Counting work outside the open epics as blocked,** which buried the entries that really were blocked, and **reports in the Blocked list,** which the operator ruled out.
- **A second copy of the rule for inside or outside an epic, or for whose pass will start,** which would drift away from the code that decides what starts.
- **Leaving the acts about epics at the command line for good,** which would keep rule 2 of the epic mode part as it is. The operator asked to answer a decision where they meet it, and the row of an item the harness has asked about is where they meet that one.
- **Letting a role mark its own turn as useful,** which makes the measure what roles say about themselves.
- **Keeping the setting of September 19 that let the dashboard listen on an address other machines can reach,** which would send the operator's token in the clear and make the page the hosted control plane the non-goals exclude.
- **Showing the generated token in `yoyo status` or Slack,** which conversations, agents and other people read.

## What a reviewer can check

- Every figure has one home section. The summary's figures equal the figures there. The page and `yoyo status` give the same figures for the same answer. Code changes and document publications are counted apart.
- No total adds two kinds of cost, and unknown is never shown as zero.
- The main page's sections are in the order above, and Waiting on you shows even when it is empty.
- Every list folds by one control, shows at most 10 rows on load, and reads down the page. The view of every work item is the one exception to the 10 rows and shows 100 at a time.
- No moment on the page is in UTC, lacks its zone, or shows seconds. No stored value is shown as it is stored.
- Every entry is in exactly one group. A document waiting only on the operator's approval is in group 1 with its step. Any other decision needing his hand is in its owner's group and counted. Group 8 and the reports' last group are in no count.
- Once the operator's decisions on a work item are built: a decision shown in more than one place is counted once, and one answer clears it from all of them; an answer to a text that changed does nothing; a decision a role owes has no button; and nothing on any page merges a pull request.
- Once the acts about epics are built, rule 2 of the epic mode part allows them, and the epic commands still refuse every process they refused before.
- An act with only the shared token is refused. A document decision whose conversation or digest differs is refused and does nothing. An act's record matches the command line's own, except for who took it and where.
- A configured address that is not loopback is refused both when the configuration is loaded and where the listener opens, and a token in a web address or a cookie is ignored.
- The token value appears in no log, status output, run record, conversation, channel post or web address.
- `make dashboard-browser` passes on the `busy` and `long` samples at both window sizes, and no test on main is marked as expected to fail.
