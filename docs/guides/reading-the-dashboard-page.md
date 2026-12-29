---
id: reading-the-dashboard-page
kind: guide
title: 'Reading the dashboard page: what each section shows'
covers:
    - internal/dashboard/assets/dashboard.js
    - internal/dashboard/assets/page-words.js
    - internal/dashboard/assets/dashboard.css
    - internal/dashboard/assets/shell.html
    - internal/readmodel/standing.go
    - internal/readmodel/problems.go
    - internal/readmodel/blockedgroups.go
    - internal/readmodel/emptyslots.go
    - internal/readmodel/mergequeues.go
    - internal/readmodel/programmanagers.go
    - internal/readmodel/spend.go
    - internal/readmodel/throughput.go
    - internal/readmodel/wording.go
    - internal/readmodel/workitem.go
    - internal/readmodel/operatorwaits.go
    - internal/dashboard/server.go
    - internal/cli/dashboard.go
    - internal/dashboard/acts.go
    - internal/dashboard/token.go
    - internal/dashboard/snapshot.go
    - internal/dashboard/fixtureserver
    - internal/dashboard/testdata/render.js
    - internal/readmodel/decisions.go
checked_at: 175fc56fe42f69cd84cb709e0cc170ec8a6bac5d
built: built
parent: dashboard
status: active
revision: 4
changed:
    action: amended
    by: architect
    at: 2026-12-26T04:36:38.351474Z
    reason: The guide said the dashboard binds 127.0.0.1 and nothing else. The code (internal/dashboard/server.go LoopbackBind, internal/cli/dashboard.go) accepts any configured loopback bind address and refuses a non-loopback one, naming the default. Only that sentence changes.
approved:
    policy: approvals.designs
    revision: 4
    by: harness
    at: 2026-12-26T04:36:38.351474Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 63, for document-63.1 under the automatic approval policy
---
# Reading the dashboard page: what each section shows

Part of: overview > dashboard

This guide is for an operator reading the dashboard's main page in a browser. It answers what the banner and the header say and how old the reading is, what each of the page's sections lists and in what order, how a section says it is loading, empty, failed or ready, how every distinction reads without colour, where the page's words come from, what the pop-ups it opens for the month of spend, a work item, and what is waiting and on whom show, how you approve, decline or ask from the page and with whose token, what a program manager's report card shows, and what the dashboard will and will not do. Starting the dashboard, its token and the other pages it serves are in [running the dashboard](running-the-dashboard.md).

## What the page presents

Ten sections, top to bottom, and seven more in their places only where the
product has something for them to list (the open epics, only in epic mode, the
reports not yet handled, the merge
queues, the operator's interventions, the items he raised on purpose, the MCP
calls, and the intake queries), in the order
[the dashboard design](../designs/dashboard-design.md#the-sections-in-order) sets,
each drawn from the read model and from nothing else, and each figure shown in
one section only. Above them, one banner and only one, while it stands: the same sentence
the terminal prints above the four lines when the harness is paused on the
provider's usage limit until it resets, when every role is held by one, or when the provider
is answering nobody; while the state is being moved to the new home, which is said after any of those that
stands too; and, where none of these stands, while no new work is
starting because as many pull requests as the limit allows are waiting for a
person to merge, each named by number and by its work item. Beside the product's name the page says when the reading
was taken and how old the dashboard's snapshot of it was when it was served —
`last read 14:05 PST, 4 seconds ago` — then when the tracker listed the open
and ready work it shows, and when it asks again: `open and ready work as the
tracker listed it at 14:04 PST; asks again every 10 seconds`. Where a reading
takes the dashboard longer than its interval, the age says how long the
reading took: `last read 14:05 PST, 1 minute ago, by a reading that took 58
seconds`. A standing that says nothing of when the tracker listed its work
leaves that part out. Every moment on the page is said this one way, in the
reader's own zone with the zone named and never to the second: `14:05 PST`
for a moment on the reading's day and `Dec 2, 14:05 PST` for one before; and
every duration in words: `45 seconds`, `12 minutes`, `2 hours 5 minutes`,
`3 days 4 hours`. The header says `this reading is out of date` when a reading
is older than two of its intervals and two of the time its last build took,
and says why. For the standing, routine lag gives only that sentence in the
header, with why there; its age warning under the header appears once the
reading is five minutes old or more. The throughput and spend age warnings
appear as soon as they are out of date. An age warning says plainly what is
old — `The reading of the standing is 5 minutes old, older than two of its 10
seconds intervals and two of the 12 seconds its last reading took: the
dashboard is falling behind reading it, so what is shown may not be what the
harness is doing now.` Failed builds and failed polls still get an explanation
immediately. A reading whose latest build failed shows the failure beside its
age — `The dashboard's last reading of the standing failed — bd list timed out
after 2m0s — so what is shown is the reading taken 34 seconds ago.` A
build past its deadline is said the same way, naming what it was doing when
the deadline passed. A poll that fails
after one that succeeded, of any of the three readings, says which reading
failed and which it is still showing. The throughput and spend
sections say the same under their own figures, rather than going blank on one
dropped request.

**The page asks less often while the dashboard is slow or failing.** An answer
that fails, or takes longer than five seconds, doubles the wait before that
reading is asked for again — up to a minute for the standing and three minutes
for the throughput and the spend — and the first quick answer puts it back on
its ordinary clock. While it is backed off the page says so where it says when
it asks again: `asks again in 20 seconds, less often while the dashboard answers
slowly or not at all`.

**The header says which mode the factory is in**, in the words `yoyo status`
prints after `Mode:`, and names no epic. A standing that says nothing of the
mode leaves the line out.

**Open epics**, between sections 1 and 2 and only in epic mode, is one
card for each open epic, in status's order: its title and identifier, its
state in words, a bar with the count beside it, such as `3 of 7 done, 2
running, 1 ready`, the members running now by title, what it waits on grouped
by who moves it, yours first, and its cost with any limit. Where the members
could not be counted the card says why, never a bar or a zero; an epic with
everything done is a short card saying so. Under one control, closed on load,
its history lists the members taken out with your words, those that joined
without you, how each was counted as done, and comments left after delivery.
Cards sit side by side, at most three to a row, and in one column on a phone.
With every epic ended the section is named in the line at the foot.

1. **Waiting on you** — every entry waiting on the operator with a step he can
   take now: the first group of [the Blocked list](blocked-list-and-problems.md#the-blocked-list-in-groups),
   whole and open when the page loads, its count in the section's heading.
   Each entry shows the command or the answers it takes, and an entry that is
   a decision the page can take carries **Approve**, **Decline**, and **Ask
   about it first**, each opening [the decisions window](#deciding-from-the-page)
   at that decision. Where any decision waits, or the record of them could not
   be read, one button — *Read each decision whole and decide, one at a time* —
   opens the window on the first. With nothing waiting on the operator the
   section is its heading and one line, `Nothing waits on you.`; with what
   waits on him unreadable it says so rather than nothing. The page's header
   carries the one link to it, `Waiting on you: N`, with the same count, or
   `Waiting on you: could not be read` where the section says so, or that the
   last reading, with nothing waiting, is out of date, beside
   the links to the work items, backlog, delivery, and Design Documents pages.
2. **Summary** — the owner summary for today or the last seven days, in the
   read model's words, without its decisions answer, because the first section
   is that answer; `yoyo status` still prints all of its answers.
3. **Running now** — a card for each run a live process is working on — a
   developer writing, checks running on this machine, or a review being made —
   and each conversation with a turn in flight: the work item's title and id, the phase (or `approved,
   resuming integration` where that is what the run is doing), how long it has
   been going, what it has spent so far or `cost unknown` and why, and the
   provider, model, and account alias it is spending. A run nothing works on
   is in Waiting instead, and the count counts only these.
   The title and the id
   each open [the item's card](#opening-a-work-item). A run's card also names
   the developer slot it is in and what that slot prefers, from
   `execution.developer_slots` in the configuration the dashboard read —
   `In developer slot 1, which prefers the reliability label.`, or
   `In developer slot 3, which prefers no label.` for a slot with no
   preference — whether or not any slot prefers a label. Under the cards, each
   developer slot with no run in it is listed with what it prefers,
   `Developer slot 2 is free and prefers the usability label.`, so a slot
   standing idle stays in view; with every slot idle the section lists them
   rather than saying it is empty. Under them the section says the slot
   figure in the terminal's words, `Developer slots: 3 of 3 developer slots
   taken: 2 developing, 1 in its checks; 1 document publication.` A
   document publication's card is titled `document publication`, names the
   document, and says it holds no developer slot; a run with no phase recorded
   says `starting`. The list of developer runs by work
   item, opened under the cards, leaves publications and waits out, and it and an
   item's card name the slot beside a run in flight the same way. A
   conversation card says the agent, its role, how long the turn has been in
   flight, and how many turns are recorded before it.
4. **Waiting** — directly under Running now, a card for every other run in
   flight, so each run is in one section only: titled `developer run,
   waiting`, with the item, its spend, and one sentence, the same words `yoyo
   status` prints, saying what it waits on and since when in local time —
   GitHub's checks, other work by title and id, an epic, a provider hold,
   GitHub, the shared remote, an install step, room to run a heavy check — or that
   no process is working on it, or that its record does not say. Each card's
   left edge is dotted, and red for a run with no process and for a wait GitHub
   has decided with nothing taking it up, which also says so as a problem.
5. **Where the work stands** — admitted items; how many are held back — not
   startable now — split into the read model's groups by what each waits on,
   exactly as the terminal's `-` lines under
   [the not-startable line](reading-where-things-stand.md#where-the-harness-stands-the-four-lines) count
   them: the development manager's decision, the harness carrying a decision
   out, a directive, a
   [step only a person can take](steps-only-you-can-take.md#recording-a-step-only-you-can-take), which is
   the operator's through `yoyo gate record`, ready work a switch or a missing session stops, ready work epic mode keeps out while nothing in the named epics may start, a ready member its epic's budget refuses, other
   items, a role's conversation, parked by the Lead Product Manager, covered by
   other work, and not offered for a reason nothing here can read — each with
   its next step and who has to act on it, the largest listed first, with
   how many await a decision or the carrying out of one and the documents
   waiting for a slot beside them; and how many are startable and next to be
   pulled — while every developer slot is taken, said as `45 ready, waiting
   for a developer slot; 3 slots, all taken` and never counted as held back,
   or, while a stall holds every pullable item, that the harness is choosing
   nothing and why. Under it, in words, whether anything held back is the
   operator's — the model's one sentence. What is running is in Running now
   and what landed in What finished, so neither is counted here. Every stage
   and every pile offers *List the N items*, which opens
   [the list of the items in it](#opening-a-work-item). With the tracker
   unreadable the section says so in its error state.
6. **Waiting on a decision** — every other group of
   [the Blocked list](blocked-list-and-problems.md#the-blocked-list-in-groups): each role's, other work,
   faults in the harness, and, while epic mode is on, the work outside every
   open epic last, with its sentence. Each group opens and closes and is
   closed when the page loads, showing its name and count while closed; a
   group you open stays open until the page is reloaded. Under the groups,
   *List the N items* opens
   [the list of everything waiting, and on whom](#opening-what-is-waiting-and-on-whom),
   the one place that whole is counted.
7. **Problems** — everything the harness is not doing that it should, where
   nothing in the ordinary flow fixes it by itself, from `standing.problems`
   less the blocked entries, which are the two sections above. It is drawn
   from three lists: every entry on the needs-a-human line, every factory
   problem, and every run and conversation held on provider capacity, each
   entry said once however many of those lists carry it. The page groups it
   under one heading per kind, what is not working first, each heading saying how many are
   under it: **Not working**, a part of the harness is down, a task keeps
   failing, or a record cannot be read (a
   product pass failing over and over, a part the supervisor left down, a run
   record that will not read, the tracker or GitHub not answering);
   **Stalled**, work that should be moving and is not, on an open item or in a
   run still going (a queue nothing pulls, a run that ended owing a step on
   an item still open, a merge whose checks cannot be read); and
   **Slowed**, work running slower or limited, including work held until the
   AI provider has capacity.
   Last comes **Cleanup after
   finished work**, which opens closed with its count in the heading and is
   never counted as stalled: a finished run's entry on a closed item, and a run
   whose clean-up the maintenance pass handed to the development manager, each
   saying why it is left over and, for a clean-up handed to her, the report that
   handed it on and when it is next tried. Every entry says what is
   wrong; since when, in the reader's zone, with the latest occurrence where
   the record keeps one, or `not recorded`; how many it covers; what it has
   cost so far — the runs spent on it, what waits behind it, how long it has
   stood, and money, which reads `not recorded` because no record yet ties
   spend to a problem; who has to act on it, from the
   [ownership registry](../designs/ownership-and-the-operator.md), with the act
   that ends it; and the work item that fixes it, as a button that opens the
   item, or `none admitted yet`; a document waiting on its kind's approval
   setting says *What stops the wait* instead. The fixing item is the open item whose own
   text cites the problem's record — a run's, a report's, or a proposed
   change's identifier — the most urgent first, or the item the registry names
   as closing a gap in the harness. A merge GitHub
   has queued with its checks passing is not listed.

   Provider capacity has no section of its own. The provider holding every
   role, each run parked or stopped on provider capacity (`standing.capacity_blocked`
   carries the same runs whole), each conversation the provider is still
   refusing, and a provider usage limit past
   `execution.usage_window_degraded_percent` are each a degraded entry. A run
   asleep on a reset is the harness's; a run the provider's usage limit or the refusal
   stopped is the development manager's to decide; a refused conversation and a limit past
   its threshold are nobody's, because they lift on the provider's clock.
   None of them is the operator's. A failing product pass is one broken entry
   with how many times in a row it has failed, since when, its latest error,
   who watches it, and who resolves its cause; it ends when its own pass next
   carries out its work, as described
   [under maintenance](supervisor-passes.md#the-supervisors-maintenance-pass). A watch session
   past its limit for winding down for three minutes without restarting, a
   part the supervisor starts with
   [more than one copy running](starting-and-stopping.md), each
   [run record that will not read](clearing-up-after-interrupted-runs.md#one-run-record-that-will-not-read), and a
   role's pass that found something and left no trace of it are listed here
   as they are on the attention line. A list it could not read whole says so
   above the entries.
8. **Reports not yet handled** — shown only where a report stands unhandled
   or the reports could not be read: the reports line `yoyo status` prints,
   each addressee's line under it, and then
   [the list of reports not yet handled](blocked-list-and-problems.md#reports-not-yet-handled), headed
   `Reports not yet handled: N` with its own count, closed when the page
   loads, its groups closed too; each of its entries reads as a report not yet
   handled, a critical one as a critical report not yet handled, and none is
   called blocked.
9. **Merge queues** — shown only where the product has a merge queue record;
   a product with none shows no panel at all. For each target branch: how many changes wait to land and
   how many left the queue, a change handed back among those that left, what
   the queue's worker last found, why the queue last refused a change where it
   did, and one line per change, the ones waiting first and then at most the
   three that most recently left, naming the work
   item by identifier and title, the queue it is in, where it stands, and why,
   all in the read model's words, then what the queue is doing with it now and
   since when, in the reader's zone, and the problem marked on a change whose
   step ran past `execution.merge_queue_step_overdue_after`, whose merge
   GitHub will not make, or that the queue's worker stopped on the same way on
   three passes in a row. The problem names whose it is to move, and why where
   it is yours, and for a stop that repeats how many passes, since when, and
   the reason. A change reads as landed only once the queue
   confirmed it on the target.
   [Merge queues on `yoyo status` and the dashboard](work/landing-a-change.md#merge-queues-on-yoyo-status-and-the-dashboard)
   says the same for the terminal. While shown it is ready, or says what could
   not be read; it is never shown loading or empty.
10. **Spend** — opening with each account's provider usage as plain
   information, never as a warning: the share of the week used with Fable's
   own week beside it, each window's reset in local time with the zone named,
   and how old the reading is, a Codex account on a line of its own and a
   reading from before the last reset said as stale, in the same sentence
   [`yoyo status` prints](what-waits-on-you.md#what-is-printed-above-and-under-the-four-lines) for it,
   shown whatever else the section says. Then the answer to what the machine
   is costing right now: two columns, the last twenty-four
   hours and the last seven local days, each with what every priced invocation
   in it cost, how many there were, and the split by kind — runs, conversations,
   branch reviews, side threads, and exchanges — with the count of records that could not be
   priced named beside the figure whenever there is one, because a cost with a
   hole in it is a floor rather than a total. The first window is **rolling**:
   it is reckoned from the moment the reading was taken rather than from
   midnight, so a figure read at ten past midnight is a figure about the day
   behind you and not about ten minutes; the column says which moment. The
   second is whole local days, today counting as the first, so it is exactly the
   sum of the seven newest lines of the listing behind it. Under the two, a
   label — *Every day for the past 30 days* — opens
   [that listing](#opening-the-month-of-spend), and another what the spend
   accomplished.
11. **What finished** — two columns, today and the last seven days, each labeled
   with the local days it covers: how many runs landed their work on the target
   branch, with *List the N items* opening those runs; the other endings, in the run history's own words (stopped on a
   blocker, cancelled, timed out, failed, and succeeded without promoting
   anything) — what each run ended as, never a wait it is still in, since a run
   that stopped days ago may have been decided, re-run, or landed since; and how many runs started. What those days cost is in Spend
   above rather than here: a page carrying "today" in one section and "the
   last 24 hours" in another is a page with two cost figures a reader has to
   reconcile, and with the money moved out this section needs no pricing at all,
   which is what keeps the page at one read of the event logs rather than two.
12. **Program managers** — first, under **Management roles unavailable**, each
   management role `standing.role_availability` marks unavailable, in the read
   model's sentence that says since when and why, the list `yoyo status` prints
   [under the four lines](what-waits-on-you.md#what-is-printed-above-and-under-the-four-lines);
   a role that is available is not listed. Then each [program manager](../designs/program-manager.md)
   instance `standing.program_managers` carries, which is the list `yoyo
   status` prints [under the four lines](what-waits-on-you.md#what-is-printed-above-and-under-the-four-lines),
   by name, opening with the three lists its lane report opens with —
   **Completed** and **Handed off** in the last 24 hours, and **Blocked on a
   human** — one line per entry, or `none`; then its lane; its status as a word in a box — **blocked**, **behind on its passes**,
   or **working**, for the read model's `blocked`, `stale` and `working`,
   derived by the read model and never by the page — and,
   where the status is not `working`, why, in the terminal's words, both halves
   where an instance is stale and blocked at once; under any word, the pass it
   missed since its last completed one, in the words its `yoyo status` line
   uses, with the time in the reader's zone; when its last pass
   completed; when its report was written, or that it has written none; how
   many restart requests it has open; and a button that
   [opens its current report](#opening-a-program-managers-report).
13. **The operator's interventions** — shown only where any is recorded or
    the record could not be read: the last day and each of the last four
    weeks, in the lines `yoyo status` prints under the four lines
    ([counting your hand steps](steps-only-you-can-take.md#counting-your-hand-steps)).
14. **Items the operator raised on purpose** — shown only where an unfinished
    item carries the `raised-by-operator` label or the work items could not be
    read: one line for each, in the words `yoyo status` prints under the four
    lines — the item with its priority, labels and title, when he raised it in
    local time with the zone named, his words, how many items waiting in the
    queue it stands ahead of now, and how long since his last word on it —
    read from the label and its note
    ([what is printed under the four lines](what-waits-on-you.md#what-is-printed-above-and-under-the-four-lines)).
15. **MCP calls** — shown only where the product has made some: the calls the
    harness made to MCP servers in the last 24 hours, by tool and how each
    ended.
16. **Intake messages** — shown only where a scheduled intake query has run
    or its record could not be read: one line for each query, in the words
    `yoyo status` prints for it — how far it has read, how many messages it
    recorded, how they ended (started work, ignored, of which how many because
    the sender is not listed, or could not start), how many wait and for what,
    the minutes it skipped as too large to read, how many of its last runs
    failed, and its questions and whom each waits on. No message's text,
    sender or link is in the standing, so none is shown; `yoyo intake list`
    at your terminal reads them
    ([message intake](setting-up-message-intake.md#reading-and-answering-at-your-terminal)).

Every section has four states and shows exactly one. **Loading** says it is
reading, and for the spend box that it is pricing the last thirty days, with one
slow pulse that stops for a reader who asked for reduced motion. **Empty** is
nothing to show: Waiting on you then says `Nothing waits on you.`, the summary
says so too, and every other empty section leaves its place and is named on one
line at the foot, such as `Nothing to show in: Problems, Program managers.`,
until it has something again. One whose reading is out of date stays in its
place and says when it was read. **Error** says what could not be
read, in the read model's own words, and what to do: which command says the
same thing with more room, and that the page keeps asking. **Ready** is the
content above. A section whose sources could only partly be read stays ready
and lists each unreadable source under its content; nothing on the page ever
shows a zero for a line the model did not answer.

Every distinction survives without colour. A state is a word in a box of one
colour: blue for moving, amber for waiting or slowed, red for wrong or waiting
on you, green for landed or done, grey for neither good nor bad. A card's left
edge repeats the colour, and is double only on what waits on you and nothing
else, dotted on other waiting, and solid on the rest: a program manager blocked
on you and on somebody else too is red and dotted. A problem says `Could not be read`, the largest
pile is listed first, and an arrow character joins the stages. The page follows
the reader's light or dark setting, text size and reduced-motion setting, and
keeps each box's edge under forced colours.

The words are the read model's wherever it has them — `no developer runs`,
`$3.41 so far`, `cost unknown (its event log is gone)`, the refusal each item
carries, the remedy each parked run carries — because the page and `yoyo
status` are two projections of one model. Where the page writes words of its
own, for a moment, a duration, or a value the read model stores as a code, it
takes them from one table in the page's words script: a run's stage reads
`running the checks` or `in review` rather than `checking` or `reviewing`, a
problem's kind reads `not working`, `stalled`, `slowed`, or `cleanup after
finished work`, a program manager that has missed its passes reads `behind on
its passes`, and a work item's status reads `being worked on` rather than
`in_progress`. A test holds that table to the read model's lists, so a new
value with no words fails it.

## Opening the month of spend

The spend box's label — *Every day for the past 30 days* — opens one listing, in the same pop-up the groupings below
open in and with the same four states: one line per local day, newest first,
with what that day cost, how many invocations it was, and the split by kind.
Its empty state is a month in which nothing was spent, said in the box's own
sentence rather than as thirty lines of `nothing spent`; its error state is the
reason the spend could not be read; and it is loading while the month is still
being priced.

Three things it says rather than leaving to be read off a zero. **A day no
priced record goes back to says so** — `no priced record reaches this far back`
— because a day nobody measured and a day nothing was spent on are different
answers and only one of them is zero; a day inside the reach with nothing on it
reads `nothing spent`. **Spend whose moment could not be read** is on a line of
its own at the foot, saying it is counted in every window of the box above and
on no day here, which is the only reason the days and the windows can differ.
And **records that could not be priced at all** are counted on a last line
saying every figure here and above is at least what it says.

Nothing in the listing opens anything: a day is not a record this page can show
more of. It is drawn again on every poll while it is open, from the reading the
page already holds, so it stays as live as the box it was opened from.

## Opening a work item

The sections show counts and names; the items behind them open in two pop-ups,
each a dialog over the page that closes on its **Close** button, on a click
outside it, or on Escape, and puts focus back on what opened it — on the
button now carrying that item or grouping where a poll has redrawn the page
in between.

**A grouping's items.** In *Where the work stands*, the label of each stage —
Admitted, Held back, Startable, Running, Landed — and of each pile under one
(`held after a stopped run`, `developing`, and the rest; the week's landed line is a
grouping of its own beside today's) ends in a chevron and opens a list of the
work items in it, by title, with the id under each and the pipeline's own word
for it beside: the refusal for a held-back item — for one held after a stopped
run, opened by since when it has been held and how long ago that was, in the
reader's zone, as `yoyo status` says it, and listed oldest hold first — the
phase and elapsed time for
a running one, when it landed for a landed one. The list is read from the
readings the page already holds — the standing names the admitted, startable,
and refused items and the throughput names the landed runs, so it is what the
figure counted rather than a list assembled on the page — and is drawn again
on every poll while it is open. It has the four states a section has:
**loading** while the landed figure is still being read, **empty** saying in
a sentence that no item is in the grouping, **error** with the reason the
grouping's source could not be read — a stage showing a dash still opens, so
the reason is readable in full — and **ready**. Each title in it opens the
item's card, over the list.

**One item's card.** Opened from a running item's title or id, or from any
entry of a grouping, the card shows the item whole under plain labels: **Id**,
**Title**, **Status**, **Priority** (bd's `P0` to `P4`, 0 the most urgent),
**Labels**, **Parent**, **Description**, **Design**, **Acceptance criteria**,
**Notes**, and **Run**. A field the item has nothing in says `none`, so a blank
is never mistaken for a field the page did not read, and prose keeps its line
breaks. **Run** is the run the harness last made for the item, in the words
`yoyo status <item>` lists it in, with the stage and the time in the page's
own words: `in flight — developing, 12 minutes elapsed, $3.41 so far` for one
still going; `preserved: stopped, in review — work preserved, checked` for one
that ended with its change still on a branch or in a checkout;
and otherwise that nothing is in flight or preserved and what the latest run
came to, `work gone, checked` or `no artifacts recorded`. What survives is
looked for in the repository as the card is read, exactly as `yoyo status` looks
for it, rather than read off the run's removal flags; a look that could not be
made says `not checked` and why. Under the line are the run's id
and when it started and ended, its cost or `cost unknown` and why, the reason it
gave for ending, and the branch, worktree, and developer session it preserved.
Below them are the run's routing lines, the same lines `yoyo status <item>`
prints: the endpoint pair it was pinned to and the pair configured now, and
each invocation attempt with the endpoint it asked for, the one that served it,
any switch or wait, and what it cost
([seeing which endpoint served a run](configuration/run-models.md#seeing-which-endpoint-served-a-run)).
An item never run says `none is recorded`; run records that could not be
opened say why in the run's place rather than the card showing an item nothing
ever touched. The card is read once, when it is opened, from
`/api/items/<id>`; it has the same four states, and its **empty** state is the
tracker holding nothing under the id — an item closed or removed since the
page last read the standing — which is a different answer from the item not
being readable, and is said as one. Every value on it reaches the page as JSON
and is written as text, under the same policy as the rest of the page.

## Opening what is waiting, and on whom

*List the N items* under the groups of Waiting on a decision opens the list
of everything the fourth line carries, the operator's and every other mover's, headed *What is
waiting, and on whom* — not *Needs a human*, because most of what it lists is
a role's or the harness's to move, and each entry of the list opens a card, in the same two pop-ups as
above. Both are drawn from [the structured entries the standing
carries](reading-where-things-stand.md#where-the-harness-stands-the-four-lines) under
`standing.needs_human` and from nothing else — the page never reads the
tracker or the amendment store for them — and both are drawn again on every
poll while they are open, so they stay as live as the page.

**The list.** Each entry is the thing waiting, in the sentence the terminal
prints for it, with its `kind` under it and the terminal's second sentence
beside — who it is waiting on and what settles it, `the architect's — nothing
reaches the document until they or the operator decide it` — in the movers'
order, the operator's first, so the list opens on what Waiting on you
counts; within one mover the entries are in the terminal's order. The list
carries the terminal's heads: **Yours to decide** over the operator's
entries, **A role's decision that needs your hand** over each role's decision
the harness cannot yet carry out — each with the role that decided, what to
type, and the item that ends the need beside it, and on its card the same
under *Needs your hand*, *What the harness cannot yet do*, *What to type*, and
*Ends once this lands*, or, for a document waiting on its kind's approval
setting, *Why it waits on you*, *What to type*, and *What stops the wait* —
and **Waiting on others** over the rest. An entry
carrying a hand is never under the first head, and Waiting on you never
counts it. It has the
four states the grouping list has: **empty**
saying `Nothing waits on the operator or anybody else.`, **error** with the reason the line could
not be read, when a reading since the list was opened could not read it,
**loading** while the standing has not arrived, and
**ready**. Each sentence is a button that opens the entry's card.

**An entry's card.** Headed by what sort of thing it is, in plain words — *A
change proposed to a document*, *A run that still owes a step*, *A work item
carried by a conversation* — with the entry's key and when the standing was
read under the heading. Every card opens with the terminal's two sentences,
**What** and **Waiting on**, then the entry's **Kind** and **Mover**, then
the ownership registry's answer the read model carries — **Why the operator's**,
the reason from his closed list, on an entry that is his and on no other;
**What ends it**; and **What that needs** — and then the record the kind names,
whole, under plain labels:

- an amendment's card shows the **Document**, its **Document kind** and
  **Owner**, who it was **Proposed by** (the role, and the agent), **In run**
  which run, **Working on** which item, the **Proposed change** and **Why** in
  full with their line breaks kept, when it was **Raised**, and its **Id**;
- an owed step's card shows the **Run**, its **Work item**, and where it
  stopped — **Ended** with the run's recorded status, and its **Phase** — and
  the command that settles it is in the *Waiting on* sentence above them,
  `yoyo reconcile`;
- a conversation-carried item's card shows the **Work item**, its **Executor**
  marker, and the **Role** the marker names;
- a waiting document's card shows the **Document** and its title, who it was
  **Written by** (the role, and the agent), the **Conversation** it waits in,
  whether it **Would** create or revise the document, **The document** itself
  and **Why** in full, and its **Id**;
- the other kinds — a publication, a degraded service, a hold, a directive, an
  outage, a stall, the report pile, held work, a step reserved for a person — show their own record's fields
  the same way.

A work item the entry names is a button on the card that opens the item's own
card in its place, over the list; closing that puts focus back on the list
entry that opened the entry card. The card has the four states: **ready**;
**empty** when a poll finds the entry gone from the line — settled since the
card was opened — which it says in a sentence with the key it was opened on;
**error** when a poll finds the line unreadable; and **loading** while the
standing has not arrived. Every value on it reaches the page as JSON and is
written as text, and no button on it does anything but open or close a pop-up.
What waits on your own decision — an approve, a decline, or an answer — is
decided from [a pop-up of its own](#deciding-from-the-page); every other entry here is still acted on at the command line.

## Deciding from the page

What the attention line names as yours, and a verb approves, declines, or
answers, is put to you on the page one thing at a time. Who owns each entry is the line's
answer and never the page's: the page lists only the line's own entries whose
mover is you, opened into the records they carry. Today there are three kinds:

- **A document waiting for your approval.** A document an owning role wrote in
  its conversation, under an approval policy that is not automatic, waits there
  until somebody approves or declines it, and the line carries it as a
  `document-approval` entry: `document document-41.1, a revision of
  v1-non-goals ("V1 non-goals") written by the Lead Product Manager in
  conversation chat-…, waits for the operator's approval, since …`, under
  `Needs a human` on `yoyo status` as well as on the page. Where the ownership
  registry names you as its mover — a document that states the product's
  intent: the brief, the goals, the non-goals, the operating rules — it is on
  the page's list. It is decided by `yoyo chat --message "approve
  document-41.1"` (`yoyo agent chat <agent> --message` for another agent's),
  which the page's buttons carry out. A document waiting only because its
  kind's approval setting asks for a person stays on the line as its owning
  role's, and is not on the page's list; a document confirmed for publication
  or held for sending is not waiting on anybody's approval, so it is on
  neither, except that one confirmed and waiting for a person to put it in place
  is on the line. Nor is a revision the harness holds back while another copy of the
  same document is still being published: it is confirmed, or put to you,
  once that copy lands or is handed back, and a revision the Lead Product
  Manager marked consistent with intent is then approved as hers. Where one of
  the product's documents does wait for you, the entry's reason names the
  document — "a change to the operating rules that the Lead Product Manager
  could not approve as consistent with intent, so it waits for the operator to
  decide" — rather than calling every one a change to the fundamental goals.
- **A change proposed to a document**, where the line names you: a change to
  the brief or the goals that changes their intent or does not say. It is
  decided by `yoyo amendment approve` and `decline`, and where its owner
  argued it on a recurring pass the page shows what the owner recommended. An
  ordinary proposed change is the owning role's to move, as its entry on the
  line says, and is not on the page's list.

- **A question a role stopped to ask you**, a `concern` on the line. It is
  answered in the role's conversation rather than approved or declined, so the
  pop-up offers no **Approve** or **Decline** for it: it shows the concern
  whole, with **How to answer** giving the command, and **Ask first** still
  sends the role a question.

Work an agent proposed in a conversation is not on the line naming you, so it
is not on the page's list either. The standing carries the list under
`standing.operator_decisions`, read from the same derivation the line is built
from, and while anything is on it Waiting on you offers a button that opens
the window on it. Anything on the line that no verb approves, declines, or answers
— a hold, a directive, a step only a person can take — stays where it was.

That button opens a pop-up headed by what sort of decision it is, with
`1 of 3` and when the standing was read under the heading, and the decision
whole under it: what it is, then [what changes, its before and after, what
approving and declining lead to, and why it is
yours](what-waits-on-you.md#what-each-decision-says), then the document or the work, the change,
the whole document, or the whole concern, why, why it waits on you where the proposal says,
what the owning role recommended where it argued about a proposed change, who
raised it, the authority it is decided under, and its id. **Previous** and
**Next** move between them. Each of these decisions on the summary's **Needs
your decision** also carries **Read it whole and decide**, which opens the
pop-up at it, so the whole text is a press away without `yoyo chat`. Under them:

- **Approve** decides it at once, with one press.
- **Decline** asks for a reason and declines it with **Decline it**. The
  pop-up asks for the reason as optional where the record takes a decline
  without one; a proposed change's record keeps why it was turned down and
  refuses a decline without one, so for those the pop-up says the reason is
  needed beside the box, and the refusal says so if it is left empty.
- **Ask first** asks for your question and sends it with **Send the
  question** to the conversation of the role that raised the decision, as
  `yoyo agent chat <agent> --message` would — or to the Lead Product Manager's
  where that role has no conversation here — naming what it is about, and
  decides nothing. The answer takes a turn, so it is sent in the background:
  what comes back at once says whose conversation it went to and the command
  that reads the answer there, and the decision stays where it was.

What came of each press is said under the buttons, in the verb's own words,
and a decision carried out leaves the list at once. A decision is recorded
exactly as the verb typed at the command line records it, as the operator's: the amendment
log's decision by the operator under the owner's authority, or, for a
document, the conversation's own record of the approval, which records your
approval in the document. An approved document then goes where the same
approval at the command line sends it: where a reviewed run can carry it, the
page starts that run straight away, as `yoyo chat --message "approve …"` does,
and says so — nothing is written into your checkout, `yoyo status` shows the
run until it merges, and the owning role's conversation says how it went;
where no run can carry it, the approval writes it into the checkout. The run
takes as long as its checks and review do, so the page does not wait for it,
and the conversation stays held until it has finished. Nothing the page does
is something the command line cannot. A document whose conversation is taking a turn right
now is refused with the reason, saying to decide again once the turn has ended,
rather than holding the page for minutes.

**A document is decided only as the page showed it.** A document's number,
such as `document-1.1`, is counted within its conversation, so a new
conversation started with `--new` begins again at `document-1.1`, and the
number alone could name a document you never saw. So **Approve** and
**Decline** on a document send the conversation it was shown from and a digest
of the text shown, beside its number. When a poll finds a different document
waiting under the same number, from a new conversation or with other text,
the pop-up is redrawn with what now waits, so what you press is what you read.
And an act sent from a view that was already out of date is refused, naming
which of the two changed and saying to look at the document again, with nothing
decided, nothing written, and nothing sent to a reviewed run. The conversation
checks this again while it holds its record, so a document that changed
between the page's check and the decision is refused the same way.

**Only a person acts, never a token.** The token the dashboard prints or reads
from `services.dashboard.token` reads everything and resolves to nobody, so a
tab holding it is told, when the pop-up opens, that it reads only, and every
act from it is refused with that reason, in words that say what to do rather
than naming a configuration key. Beside that reason, and beside any refusal
the token caused — a person without the grant included — the pop-up offers
**Use a different token**, which clears the stored token and asks for
another; the main page, `/backlog`, and `/delivery` carry the same button in
their header whenever they hold a token, so switching never waits for a
refusal. The token entered is stored in place of the old one, and every
request from then on carries it. To act, bind a token of your own in the
configuration's [operators mapping](configuration/agents.md#operators):

```yaml
operators:
  mason:
    git_email: you@example.com
    dashboard_token: keychain   # or: file
    grants:
      - own-intent
      - direct-work
      - decide-amendments
```

and, for `keychain`, paste the token into its file, readable by you alone:
`(umask 077 && mkdir -p <state root>/services/secrets && cat >
<state root>/services/secrets/yoyo-dashboard.<product id>.<name>)`. For
`file` there is nothing to do: where
<state root>/services/dashboard-<product id>/dashboard.<name>.token, in the
harness's services folder, is not there,
the dashboard creates it with a fresh token, readable and writable by the user
the harness runs as alone, and says in its log where it is; paste the token in
that file into the page. A token file that is there is never replaced or
rotated, so one you wrote yourself is the one read. `yoyo dashboard` reads each
person's token as it starts and says, in a line per person, which were bound
and which could not be read, with the command that stores a missing one, and
reads them all again every ten
seconds while it runs, so a token stored after it started is accepted and one
changed or removed is refused without a restart ([who the dashboard accepts is
applied while it runs](running-the-dashboard.md#the-dashboard-under-the-product)); a token shorter than sixty-four
characters, the shared token itself, or a token two people bound binds nobody.
For now only the operator binds a token: a `dashboard_token` on the entry of
anybody who does not hold `own-intent`, which one human at most may hold, is
refused when the configuration loads.
Sign in on the page with your own token and the pop-up says the session is
yours. Your token reads everything the shared one does, travels only as a
bearer header, and pays the same plain-HTTP cost. A configuration carrying
`dashboard_token` or `decide-amendments` is refused whole by a build from
before them, so every running part of the product needs restarting onto a
build that has them; `yoyo config validate` and `yoyo doctor` name any that
cannot read it.

A person acts only where they hold the grant the decision needs:
`decide-amendments` for a proposed change, with `own-intent` beside it for a
change to a document the Lead Product Manager owns, and `own-intent` for a
document or proposed work. Asking first is held to the same grant as deciding,
because it is the first half of deciding. A person without it is refused
naming the grant.

**Everything else is refused with the reason.** An act from a session with no
token, or one nobody bound; from the shared token; by a person without the
grant; on a decision no longer waiting, decided since the page last read; on a
document whose conversation was replaced or whose text changed since the page
showed it, or sent without the conversation and the digest it was shown with; of a
kind, a verdict, or a field the page does not take; sent as anything but JSON;
sent to any other path, or with any method but `POST` to `/api/acts/decide` and
`/api/acts/ask`; and from a foreign `Host` or `Origin` — each is refused with a
one-line reason, carries the content-security policy, reflects nothing of the
request, and does nothing. So is an act on a proposed change the line gives
to its owning role, as not waiting on you.

The rest of what a person does at the command line — releasing intake,
resuming, resolving a directive, recording a step only a person takes,
activating a role — is still to come to the page, each as an item of its own.

## Opening a program manager's report

Each row of the program managers section ends in a button that opens the
instance's current [lane report](conversation/program-managers.md#a-program-managers-lane-report)
on a card of its own, in a pop-up that closes like the others and puts focus
back on the button that opened it. The card is read once, when it is opened,
from `/api/program-managers/<agent>`, and shows, as text under plain labels,
first the three lists every lane report opens with, each as a list with one
line per entry, or `none`: **Completed**, what the instance finished in the
last 24 hours, and **Handed off**, what it passed to another agent in that
time, each entry naming its item by title and identifier, what happened, when,
and for a handoff the agent it went to — both derived from the instance's
recorded acts; and **Blocked on a human**, each entry naming its item, what the
operator must do, the reason from the closed list in words, since when, and the
record whose clearing act ends it — the instance's own list, carried from pass
to pass until that act is recorded
([a program manager's lane report](conversation/program-managers.md#a-program-managers-lane-report)).
A report written as one paragraph still shows the three as lists, because they
are fields rather than prose. Then **Status**, the word in its box with why beside it; **Lane**; the **Missed pass**, where
the instance has one since its last completed pass — which trigger owed it and
whether no pass followed or it was cancelled before it completed, when it fell
due or was taken and when the harness recorded it missed, the record's account
of the cause, and that it is waiting on the harness, which the next completed pass
ends — or that there is none; the report's **Summary**
with its line breaks kept, and what it says is **Remaining**; the
**Blockers** the record bears out, each with what is blocked, who has to act on it,
what it cites, and which open record of the instance's own that citation
resolved to; the blockers it names that the record does not bear out, under
**Not blockers**, each with the reason it blocks nothing; when the report was
**Written**, which version it is, and the pass — or the operator's own turn —
and the conversation turn that wrote it; the **Last pass** that completed; and
the open **Restart requests**, each with the part, the reason, and when it was
asked, and that the supervisor's
[maintenance pass](supervisor-passes.md#the-supervisors-maintenance-pass) answers each at its next
pass. That is everything the report holds, so the card ends there and names
no file: where the report is kept is in the answer's `instance.report_path`,
for a program that reads it. An instance that has written no report says so in
the summary's place. The instance is the one the
standing carries, from the same derivation, and the summary shown is the
version its blockers were read from, so the card, the row, and `yoyo status`
cannot disagree about it. The card has the four states: **loading** while it is
read; **empty** when the read model knows no instance by the name — one taken
out of the configuration since the page last read the standing; **error** with
the reason the state could not be read; and **ready**. What the model could not
read behind a ready card is said on it under **Could not be read**.

**Seeing every state without a harness behind it.** `internal/dashboard/testdata/renders`
holds the page as its own script renders it from the fixtures under
`internal/dashboard/testdata/fixtures` — the document as the script left it,
keeping the one page state and the one state per section a browser would show
and dropping the hidden ones — one file per scenario — `quiet`, `busy`,
`held`, `roles` (nothing waiting on the operator, everything on a role or the harness), `degraded`, `unreadable`, `loading`, `throughput-pending`,
`throughput-refused`, `throughput-stale`, `spend-pending`, `spend-stale`,
`refused`, `unreachable`,
`wrong-token`, `stale`, `snapshot`, `snapshot-old`, `snapshot-failed`, and
`signin` for the page, `spend-days`,
`spend-days-empty` and `spend-days-error` for the month
behind the spend box, `decisions` and `decisions-unreadable` for the decisions
in Waiting on you, `interventions` and `interventions-unreadable` for the
operator's interventions, `raised` and `raised-unreadable` for the items he
raised on purpose, and `card`, `card-loading`,
`card-missing`, `card-refused`, `grouping`, `grouping-landed`,
`grouping-empty`, `grouping-error`, `grouping-card`,
`closed`, and `closed-after-poll` for the pop-ups on work items, and
`attention`, `attention-empty`, `attention-error`, `attention-amendment`,
`attention-owed-step`, `attention-carried-item`,
`attention-carried-item-card`, `attention-settled`, `attention-unreadable`,
and `attention-closed` for the list of what is waiting, and on whom, and the cards
opened from it, and `report`, `report-blocked`,
`report-blocked-on-you`, `report-unwritten`,
`report-loading`, `report-missing`, `report-refused`, and `report-closed` for
a program manager's report card, and `decide`, `decide-next`,
`decide-approve`, `decide-decline`, `decide-ask`, `decide-unbound`,
`decide-loading`, `decide-empty`, `decide-error`, `decide-closed`,
`decide-document`, `decide-document-approve`, `decide-document-decline`,
`decide-document-ask`, and `attention-document` for
deciding from the page — the driver holding each act the page posts to the
path, the body, and the bearer header the scenario expects — each opened by clicking what a reader would click on
one of the pages and holding the pop-ups alone, over the page render it names
— which together show every section and each pop-up in each of its four
states. The `busy` page lists a program manager in each of the three
statuses, `managers-blocked` shows one blocked on the operator, one on somebody
else, and one on both, `quiet` names it in the line, `quiet-old` shows it empty, `unreadable` in its error, and
`degraded` ready with what could not be read listed under it. They are golden files:
`TestThePageRendersEverySectionInEveryState` runs the page's script under Node
against the fixtures, checks that each section and each pop-up reaches each
state and that the fixtures' words land on the page as text, and fails when a
render differs from what is recorded; `go test ./internal/dashboard -run TestThePageRendersEverySectionInEveryState -update-renders`
rewrites them after a deliberate change. Each render opens in a browser beside
the real stylesheet. To look at the live page in each state, with the real
server and the real policy in front of it, `go run ./internal/dashboard/fixtureserver`
serves one dashboard per scenario on a loopback port of its own and prints each
URL with its token; `-scenario name`, given once or more, serves only those,
and `-json` prints each as a line of JSON for a program to read, which is how
[the dashboard's browser tests](developing-yoyo/running-the-checks.md#running-the-dashboards-browser-tests)
start it.

**It is a projection and nothing else.** It reads the same durable records the
terminal reads and no request writes any of them. It writes two records as it
starts: when each program manager instance was
[first seen in the configuration](what-waits-on-you.md#what-is-printed-above-and-under-the-four-lines),
which `yoyo status` and the Slack sink write too, so an instance the scheduler
never woke can read stale; and its own build and the configuration keys that
build reads, under `projects/<product>/state/config-readers/`, so a later key it
cannot read is named against the dashboard. Both records direct no work. The
one thing a request does besides read is [the operator's own approve, decline,
and ask](#deciding-from-the-page), from a person's own token, carried out by
the code the verbs typed at the command line run; every other button on the page opens or
closes one of its own pop-ups and nothing else, and nothing but `GET` and
`HEAD`, and `POST` to the two act paths, is answered at all. Restarting it
changes nothing about the harness and loses nothing, because the history it
shows lives in the records rather than in the page. It is not a second control
plane, and work is still directed from the conversation and the commands above.

**What it will not do** is the part worth reading before leaving it running:

- **It answers only on this machine.** It listens only on a loopback address,
  `127.0.0.1` unless the configuration names another; a bind address that is
  not loopback is refused, naming the default to use instead. Nothing off the
  machine can reach it, and being on the machine is not
  enough on its own: every request for the read model has to carry the token.
  What is served without one is the page shell, the backlog page's shell at
  `/backlog`, and their own scripts and stylesheet, the chart library
  included — static text compiled into the binary, with nothing of the read
  model in it, which a browser needs before it can present a token at all.
  Everything that reads state is behind the token.
- **The token is never in a URL, and never in a cookie.** A token in a URL
  reaches the browser's history, the referrer of every link on the page, and
  every log a proxy keeps, which is why the URL it prints carries none and the
  page asks for it instead. A cookie would be worse than it looks: browsers key
  cookies on the host and not the port, so a cookie on `127.0.0.1` is sent to
  every other service on every other port of `127.0.0.1` the browser visits,
  and two dashboards for two products would overwrite each other's. So the page
  keeps the token in the browser's local storage, which is scoped to the origin
  with its port, and sends it in the request's `Authorization` header, as a
  bearer token, on each fetch; the
  server accepts it from that header and from nowhere else. Local storage is
  shared by every tab and window on that origin, so a token entered once is
  used by a new tab, a new window, and the backlog and delivery pages without
  asking, while a dashboard on another port asks for its own. A token the
  dashboard refuses is removed from storage and the page asks for it again. A restarted dashboard under the
  `generated` source generates a new token, so a bookmark outlives the token
  and the page simply asks again; under `keychain` or `file` it reads the same
  one, and what the page asks for after a restart is the token it already had.
- **It refuses anything that did not come from its own address.** A request
  whose `Host` is not the address it bound — a name somebody pointed at
  loopback — and a request whose `Origin` is some other page scripting calls
  at the port are both refused before anything is served, the shell included.
- **It loads nothing from anywhere else.** Every response carries a
  content-security policy that allows script and style from this origin only:
  no CDN, no inline script, and no framing by another page. A value that reached
  the page unescaped would have nowhere to run, and none does: the product's own
  name is the one value the server writes into the page, escaped, and everything
  the read model says — work-item titles, an item's description and notes,
  refusals, the reason a source could not be read — reaches the page as JSON
  and is written by the page as text.
- **Every failure is a refusal or said beside the last good answer, never a
  partial one.** No token, the wrong token, a foreign `Host` or `Origin`, a
  standing, throughput, or spend no build has ever produced, and a work item or
  program manager report that cannot be read each get a status and a one-line
  reason, and nothing of the read model beside it; the page shows that reason
  in its error state and keeps asking. A build of the standing, the throughput,
  or the spend that fails after one succeeded is not a refusal: the answer is
  the last good reading, whole, with the failure and when it happened under
  `snapshot.failure` and `snapshot.failed_at` beside that reading's age, and
  the page says the reading is out of date and names the failure. What the
  read model could read with one source missing is a different thing, and is
  said inside the answer line by line — the page says that line could not be
  read in place of its count, as the terminal does, and lists the reason under
  the counts, rather than counting an unreadable line as empty.

`internal/dashboard`'s tests drive each of those refusals from the outside and
are the evidence a reviewer is handed for the conventions; the
[dashboard design's web security rules](../designs/dashboard-design.md#web-security)
are where they are established, as the repository's rules for any web service
it runs. The same tests hold the page to them: the shell, the script, and
the stylesheet carry no inline script, no inline style, and nothing loaded from
anywhere but this origin, and the renders above are made by a driver that
refuses a render in which the script set a style or sent the token anywhere but
as a bearer to this origin.
