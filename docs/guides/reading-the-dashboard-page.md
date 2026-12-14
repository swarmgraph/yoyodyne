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
checked_at: 44f503cac6e0533205e40e4d11576f2e9a585ca6
built: built
parent: dashboard
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-14T04:00:00Z
    reason: "moved out of docs/operations.md into the guides folder, a piece of splitting the operations guide by reader; the section 'What the page presents' is moved as it was, with only its relative links fixed for the new folder and its links to the sections still in the operations guide pointed there, and this opening paragraph added."
---
# Reading the dashboard page: what each section shows

Part of: dashboard

This guide is for an operator reading the dashboard's main page in a browser. It answers what the banner and the header say and how old the reading is, what each of the page's sections lists and in what order, how a section says it is loading, empty, failed or ready, how every distinction reads without colour, where the page's words come from, and what the pop-ups it opens for the month of spend, a work item, and what is waiting and on whom show. Starting the dashboard, its token and the other pages it serves are in [running the dashboard](running-the-dashboard.md); the decisions window and a program manager's report are still in [the operations guide](../operations.md#deciding-from-the-page).

## What the page presents

Nine sections, top to bottom, and four more in their places only where the
product has something for them to list, in the order
[the dashboard page design pass](../designs/dashboard-page-design-pass.md) sets,
each drawn from the read model and from nothing else, and each figure shown in
one section only. Above them, one banner and only one, while it stands: the same sentence
the terminal prints above the four lines when the harness is paused on the
provider's usage window, when every role is held by one, or when the provider
is answering nobody, and, where none of those stands, when no new work is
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

1. **Waiting on you** — every entry waiting on the operator with a step he can
   take now: the first group of [the Blocked list](blocked-list-and-problems.md#the-blocked-list-in-groups),
   whole and open when the page loads, its count in the section's heading.
   Each entry shows the command or the answers it takes, and an entry that is
   a decision the page can take carries **Approve**, **Decline**, and **Ask
   about it first**, each opening [the decisions window](../operations.md#deciding-from-the-page)
   at that decision. Where any decision waits, or the record of them could not
   be read, one button — *Read each decision whole and decide, one at a time* —
   opens the window on the first. With nothing waiting on the operator the
   section is its heading and one line, `Nothing waits on you.`; with what
   waits on him unreadable it says so rather than nothing. The page's header
   carries the one link to it, `Waiting on you: N`, with the same count, or
   `Waiting on you: could not be read` where the section says so, beside
   the links to the backlog, delivery, and Design Documents pages.
2. **Summary** — the owner summary for today or the last seven days, in the
   read model's words, without its decisions answer, because the first section
   is that answer; `yoyo status` still prints all of its answers.
3. **Running now** — a card for each developer run and each conversation with a
   turn in flight: the work item's title and id, the phase (or `approved,
   resuming integration` where that is what the run is doing), how long it has
   been going, what it has spent so far or `cost unknown` and why, and the
   provider, model, and account alias it is spending. A run with
   [no process behind it](reading-where-things-stand.md#where-the-harness-stands-the-four-lines) says `no
   process behind it` in place of the phase, with why under it, and its card
   carries a dashed rule a running card does not. The title and the id
   each open [the item's card](#opening-a-work-item). A run's card also names
   the developer slot it is in and what that slot prefers, from
   `execution.developer_slots` in the configuration the dashboard read —
   `In developer slot 1, which prefers the reliability label.`, or
   `In developer slot 3, which prefers no label.` for a slot with no
   preference — whether or not any slot prefers a label. Under the cards, each
   developer slot with no run in it is listed with what it prefers,
   `Developer slot 2 is free and prefers the usability label.`, so a slot
   standing idle stays in view; with every slot idle the section lists them
   rather than saying it is empty. The list of runs by work item, opened under
   the cards, and an item's card name the slot beside a run in flight the same way. A
   conversation card says the agent, its role, how long the turn has been in
   flight, and how many turns are recorded before it.
4. **Where the work stands** — admitted items; how many are held back — not
   startable now — split into the read model's groups by what each waits on,
   exactly as the terminal's `-` lines under
   [the not-startable line](reading-where-things-stand.md#where-the-harness-stands-the-four-lines) count
   them: the development manager's decision, the harness carrying a decision
   out, a directive, a
   [step only a person can take](steps-only-you-can-take.md#recording-a-step-only-you-can-take), which is
   the operator's through `yoyo gate record`, ready work a switch or a missing session stops, other
   items, a role's conversation, parked by the Lead Product Manager, covered by
   other work, and not offered for a reason nothing here can read — each with
   its next step and whose move that is, the largest listed first, with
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
5. **Waiting on a decision** — every other group of
   [the Blocked list](blocked-list-and-problems.md#the-blocked-list-in-groups): each role's, other work,
   faults in the harness, and, while epic mode is on, the work outside every
   open epic last, with its sentence. Each group opens and closes and is
   closed when the page loads, showing its name and count while closed; a
   group you open stays open until the page is reloaded. Under the groups,
   *List the N items* opens
   [the list of everything waiting, and on whom](#opening-what-is-waiting-and-on-whom),
   the one place that whole is counted.
6. **Problems** — everything the harness is not doing that it should, where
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
   spend to a problem; whose move it is, from the
   [ownership registry](../designs/ownership-and-the-operator.md), with the act
   that ends it; and the work item that fixes it, as a button that opens the
   item, or `none admitted yet`. The fixing item is the open item whose own
   text cites the problem's record — a run's, a report's, or a proposed
   change's identifier — the most urgent first, or the item the registry names
   as closing a gap in the harness. A merge GitHub
   has queued with its checks passing is not listed.

   Provider capacity has no section of its own. The provider holding every
   role, each run parked or stopped on provider capacity (`standing.capacity_blocked`
   carries the same runs whole), each conversation the provider is still
   refusing, and a provider usage limit past
   `execution.usage_window_degraded_percent` are each a degraded entry. A run
   asleep on a reset is the harness's; a run the usage window or the refusal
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
7. **Reports not yet handled** — shown only where a report stands unhandled
   or the reports could not be read: the reports line `yoyo status` prints,
   each addressee's line under it, and then
   [the list of reports not yet handled](blocked-list-and-problems.md#reports-not-yet-handled), headed
   `Reports not yet handled: N` with its own count, closed when the page
   loads, its groups closed too; each of its entries reads as a report not yet
   handled, a critical one as a critical report not yet handled, and none is
   called blocked.
8. **Merge queues** — shown only where the product has a merge queue record;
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
9. **Spend** — opening with each account's provider usage as plain
   information, never as a warning: the share of the week used with Fable's
   own week beside it, each window's reset in local time with the zone named,
   and how old the reading is, in the same sentence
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
10. **What finished** — two columns, today and the last seven days, each labeled
   with the local days it covers: how many runs landed their work on the target
   branch, with *List the N items* opening those runs; the other endings, in the run history's own words (stopped on a
   blocker, cancelled, timed out, failed, and succeeded without promoting
   anything) — what each run ended as, never a wait it is still in, since a run
   that stopped days ago may have been decided, re-run, or landed since; and how many runs started. What those days cost is in Spend
   above rather than here: a page carrying "today" in one section and "the
   last 24 hours" in another is a page with two cost figures a reader has to
   reconcile, and with the money moved out this section needs no pricing at all,
   which is what keeps the page at one read of the event logs rather than two.
11. **Program managers** — each [program manager](../designs/program-manager.md)
   instance `standing.program_managers` carries, which is the list `yoyo
   status` prints [under the four lines](what-waits-on-you.md#what-is-printed-above-and-under-the-four-lines),
   by name, opening with the three lists its lane report opens with —
   **Completed** and **Handed off** in the last 24 hours, and **Blocked on a
   human** — one line per entry, or `none`; then its lane; its status in words in a badge — **blocked**, **behind on its passes**,
   or **working**, for the read model's `blocked`, `stale` and `working`,
   derived by the read model and never by the page — and,
   where the status is not `working`, why, in the terminal's words, both halves
   where an instance is stale and blocked at once; under any word, the pass it
   missed since its last completed one, in the words its `yoyo status` line
   uses, with the time in the reader's zone; when its last pass
   completed; when its report was written, or that it has written none; how
   many restart requests it has open; and a button that
   [opens its current report](../operations.md#opening-a-program-managers-report).
12. **The operator's interventions** — shown only where any is recorded or
    the record could not be read: the last day and each of the last four
    weeks, in the lines `yoyo status` prints under the four lines
    ([counting your hand steps](steps-only-you-can-take.md#counting-your-hand-steps)).
13. **MCP calls** — shown only where the product has made some: the calls the
    harness made to MCP servers in the last 24 hours, by tool and how each
    ended.

Every section has four states and shows exactly one. **Loading** says it is
reading, and for the spend box that it is pricing the last thirty days, with one
slow pulse that stops for a reader who asked for reduced motion. **Empty** says
in a sentence that there is nothing — nothing waits on you, nothing is running,
the backlog is empty, nothing ran in the last seven days, nothing was spent in
the last thirty days (and, where anything has ever been priced, how far back the
oldest priced record goes),
no run or conversation is waiting on capacity, no instance of the program
manager role is configured and none has a restart request open — because a panel with nothing in
it and a panel nobody filled look the same. **Error** says what could not be
read, in the read model's own words, and what to do: which command says the
same thing with more room, and that the page keeps asking. **Ready** is the
content above. A section whose sources could only partly be read stays ready
and lists each unreadable source under its content; nothing on the page ever
shows a zero for a line the model did not answer.

Every distinction survives without colour. A state is a word in a badge as
well as a tint, a problem is `Could not be read` as well as a red rule, a
waiting run and a blocked one differ in the word and in a solid against a
dashed rule, a program manager that is working, blocked, or behind on its passes differs in
the words and in a solid, a dashed, or a dotted rule, the largest pile is listed first as well as being bold, and the
stages are joined by an arrow character rather than by a coloured bar. The page
follows the reader's light or dark setting and their reduced-motion setting,
and holds its badges' edges under forced colours.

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
*Ends once this lands* — and **Waiting on others** over the rest. An entry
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
decided from [a pop-up of its own](../operations.md#deciding-from-the-page); every other entry here is still acted on at the command line.
