---
id: what-the-work-cost
kind: guide
title: What the work cost
covers:
    - internal/cost
    - internal/pricing
    - internal/spend
    - internal/cli/cost.go
checked_at: 0078bb7c8e3b55fb24c7b16f25c65d8598d323d9
built: built
parent: cost
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-31T06:12:48.193211Z
    reason: It contradicted the cost description on what a cost log line names. Read at 0078bb7c8e3b, internal/runstate/spend.go requires exactly one of eight identifiers, only a run's line names a work item, and a message reading's line names no role. The guide listed four and left out the side thread, document check, message reading and sandbox check calls.
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-31T06:12:48.193211Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 167, for document-167.1 under the automatic approval policy
---
# What the work cost

Part of: overview > cost

For an operator asking what the harness has spent and what it bought: the
price of each work item and how it is worked out, where the money went by
phase, what the management roles' spend accomplished, the weekly cost per
closed item and per landed change, and the cost log every provider call writes
a line to. The other reporting guides are listed in
[what comes back to you](README.md).

Ask what is done and the completed items come back with a price tag:

```text
completed (3):
  [<item-1>] p1  $27.93 Resume an interrupted run
  [<item-2>] p2 ≥ $4.50 Pause on a provider usage limit
  [<item-3>] p2         Publish a pull request
  ≥ marks a floor: some runs of that item have no surviving record and could not be priced.
  1 completed item(s) carry no price: work the harness did not run has none, and work it did is priced by `yoyo cost --record`.
```

The price is of the item rather than of a run, which is the only figure that
answers what a piece of work cost: every run made for it counts, including the
attempt that was rejected, the repair attempts, and the reviewer's invocation
beside the developer's. One item in this repository cost roughly twenty-eight
dollars across a rejected attempt and a successful one; a per-run view shows two
numbers and this shows the truth.

Every figure in the price itself is the provider's own report of what an
invocation cost, read from the run's event log. The merge queue's review of a
run's change is the one exception: it is made after the run has ended and is
recorded in the candidate's own event log under the product's merge queues, so
the price reads it from there and adds it to the run's review. A candidate that
carries several runs' changes charges each run an equal share of its review,
and the shares add up to what the review cost once. A queue review that started
a session but whose cost cannot be read makes the run's price a floor rather
than leaving it out. Where a provider reports usage
but no cost, as Codex does, the price leaves that invocation out rather than
guessing at it, and the spend ledger says what kind of cost it was instead: see
[cost by kind](#cost-by-kind) below.

**What an invocation cost is not always what the provider said it cost.** A
provider asked to resume a session reports what that session has cost since it
opened, so the second invocation of a session reports the first one's money over
again. An invocation is therefore priced at what its own session's reported total
moved by — and the first invocation of a session, which has no earlier total to
have moved, at the whole of what was reported. A figure that did not rise is a
beginning rather than an increment: that is a provider reporting each
invocation's own cost, or one whose running total restarted, and both are
recorded whole. Nothing asks the provider which of the two it does; the rule
reads it off the figures, and it can never produce a negative one.

An invocation the provider ended twice is priced at both endings. The second
terminal is recorded as a `duplicate_terminal_result` anomaly rather than as a
second invocation, but the provider charged for the turn that produced it, so
its figure is priced by the same rule against the one before it and added to
the invocation it followed — in the same phase, without counting another
invocation. Without that, where nothing resumed the session afterwards, no
surface would count the money.

Pricing a resumed session by what its total moved is what keeps the recorded
spend close to the operator's bill. Management conversations resume one session
across every turn, and repair attempts resume the run's developer session, so
summing the reported totals would count their money many times over. A run of one
development attempt and one review is not affected, since each of those opens a
session of its own.

Reading the rule off the figures is also its one limit, and the limit falls
entirely on records written before a provider began reporting running totals.
Claude Code now reports a running total — its schema calls the field
"cumulative estimated cost … for this query() call", and
[the diagnosis of one-shot cache reads](../../history/diagnoses/yoyodyne-ifd-424-one-shot-cache-reads.md)
is where it was first caught — and before that each figure was the invocation's
own. Two of those older figures in a row that happen to rise are
indistinguishable from a running total, so they are differenced and the later
one reads as less than it cost. That understatement is small beside the
overstatement the rule prevents. Nothing tells the two apart from the money
alone, and the alternative — a date in the code — would be one machine's upgrade
hour written into every installation's ledger.

A run finishing writes the item's total onto the item in the tracker, and that
recorded total is what travels with the work: `/status`, the Lead Product Manager's
briefing, and `bd` itself all read the one number the tracker holds, rather than
each assembling a price of their own. `/show` is the exception, deliberately: it
prices the item from the run records themselves every time it is asked. That is
what lets it answer for an item nothing has recorded a price for yet — anything
finished before this existed, or an item whose run could not write its price
down — and it is why the two can differ. Where they do, `/show` is the current
one and the tracker is what was last recorded; `yoyo cost --record` makes them
agree. It agrees them by writing over what the item carries rather than by
filling in what it lacks: the price is re-derived from the run records every time
and stored whichever way it moved, which is what carries the correction above
onto every item priced before it — each of which is still carrying a total summed
from session running totals until the backfill is run.

Three things it deliberately will not do. A run whose event log no longer
survives is priced as unknown rather than as nothing — it is counted, left out
of the total, and marked with `≥`, because a zero meaning "no record" would
quietly understate every total it entered. A run whose event log survives but
holds a line that may say what an invocation cost and cannot be read is priced
from the lines that can be: its figure is kept, the line says what is missing,
and the total is marked `≥` the same way. `yoyo status --spend` reads the same
log by the same rule, so it keeps that figure too, names the log, and marks its
total `≥` rather than passing the unreadable line over. An item the harness has never run
carries no price at all rather than a price of nothing. And what is priced *per
item* is runs: the conversations that steer them cost money too and are recorded
just as durably, but attributing a conversation that discussed five items to any
one of them is a judgement rather than a join, so it is left out here and said
to be left out. The same holds for an
[exchange](../conversation/the-other-agents.md#roles-asking-each-other-things): its record names the
product, the repository, the two roles in it, and the conversation the asker
spoke from, and nothing that identifies a piece of work, so there is nothing to
attribute it to rather than a judgement declined. Neither is left out of
what the harness has spent altogether —
[`yoyo status --spend`](../following-a-run.md#following-a-run-a-conversation-or-a-branch-review) prices
conversations, branch reviews, side threads, and exchanges beside runs, and
`yoyo cost` carries the exchanges and the side threads into its total on rows of
their own, because a total that skipped any of them would be wrong rather than
merely unattributed. A side thread is attributed to the conversation it was
opened beside rather than to a work item, for the reason a conversation turn is.
The one report that does put management spend on items is
[what the spend accomplished](#what-the-spend-accomplished), below, which splits
each management pass evenly among the items it named and says how much named
none; the price the tracker carries stays the runs alone.

`/show` breaks one item's price down by attempt, which is what a single total
invites:

```text
cost: at least $27.93 across 3 run(s)
  run-0123…  started <start time> [stopped, reviewing] $8.91 from 3 invocation(s)
  run-89ab…  started <start time> [succeeded, complete, integrated] $19.02 from 2 invocation(s)
  run-cdef…  started <start time> [failed, developing] unknown: the run's event log is no longer recorded
```

The word in the brackets is the same fixed vocabulary
[`yoyo status`](../following-a-run.md#what-became-of-the-runs-and-what-remains-of-them) uses,
read from the same records: `stopped` ended on a blocker somebody has to decide
about and left its change intact, `failed` left nobody anything to act on, and a
run met in both places is described the same way in both.

From the command line, `yoyo cost` prices items from the same recorded runs —
one line per item, or a run-by-run breakdown when you name one — and
`yoyo cost --record` writes those prices onto the items. That is also the
backfill: the run state and event logs of everything already finished are still
under the state directory, so items closed before any of this existed can be
priced retroactively rather than the ledger starting today.

```sh
./bin/yoyo cost                     # every item the harness has run, and the total
./bin/yoyo cost <item-id>           # one item, broken down by run
./bin/yoyo cost --record            # write each price onto its work item
./bin/yoyo cost --reprice           # append later estimates where the rate data changed
./bin/yoyo status --shipped         # the 10 most recently shipped items, with the wall clock beside the price
```

What shipped lately, and how long each item took as well as what it cost, is
[`yoyo status --shipped`](../following-a-run.md#what-shipped-lately-and-what-it-took):
the same per-item join, read for the items whose work the harness promoted and
sorted by when each shipped, with elapsed time from first claim to promotion and
the part of it spent parked stated separately.

## Cost by kind

Every provider call the harness makes is one line in the spend ledger, and from
the provider usage and cost design on
([provider-usage-and-cost](../../designs/provider-usage-and-cost.md)) each line also
carries what the call used — fresh input, cached input read, cache writes,
output, and reasoning, each a measured number, a measured zero, or not reported
— and its cost as exactly one of four kinds:

- **reported**: the provider's own figure for the call;
- **estimated**: worked out from the counters and the rate data in
  `internal/pricing/rates.json`, naming the rate entry and the rate data version,
  for an account whose `billing` is `api_key`;
- **comparison only**: what the same use would cost at API prices, for an
  account billed by `subscription` or `credits` — not money spent — with credits
  shown apart where the rate data prices them;
- **unknown**: neither, with the reason, such as an account whose billing is not
  recorded or a model no rate entry covers.

`yoyo cost`, `yoyo status --spend`, and the dashboard's spend box each print a
line *by kind of cost, from the spend ledger*, summed by one function, and never
add two kinds together. The ledger starts later than the event logs and covers
every call rather than runs alone, so that line is labeled rather than added to
the price above it. Lines written before the design carry no counters and are
read with every counter absent and as reported or unknown, never as zero.
`yoyo cost --reprice` appends a later estimate for each call the current rate
data prices differently; the earlier figure stays in the ledger beside it, and a
reported figure is never recalculated.

The rate data ships empty until somebody reads the providers' pricing pages and
records each price with its page and the day it was checked, as
`internal/pricing/README.md` describes, so today a Codex call's cost reads as
unknown with that reason.

## Where the money went

Every price `yoyo cost` reports is split by what the money bought, per run, per
item, and across everything the harness has run:

```text
item                                     runs  unpriced      develop       review       repair         cost  cached    waited
<item-1>                                    4         0       $29.18        $5.78       $14.47       $49.43   68.4%     3h37m
ASKS BETWEEN ROLES                          -         0            -            -            -        $4.12       -
-----------------------------------------------------------------------------------------------------------------------------
TOTAL                                     176         1   ≥ $1764.42    ≥ $234.41    ≥ $732.75   ≥ $2735.69   61.2%    21h01m
```

The rule above the total is the shape
[`yoyo status --spend`](../following-a-run.md#following-a-run-a-conversation-or-a-branch-review)
closes its table with, and the shipped ledger closes the same way: the operator
reads all three and asked for one shape across them.

**ASKS BETWEEN ROLES** is what the roles spent asking each other, summed over
every recorded exchange. It is a row rather than a note under the table because
the total has to add up: an ask is a provider invocation the harness made and it
belongs in what the harness spent, and a figure visible only in the total would
be a difference the reader has to take on trust. It is one row for the product
rather than a figure per item because the record names no item — and because the
channel runs between the roles that own documents and queues, with the developer
and the reviewer, the two that work inside a run, off it. If an exchange ever
records the work it was taken for, it belongs in that item's price beside the
runs instead. The columns that split a run's price are left empty rather than
filled with zeros — an ask is not development, review, or repair — with one
exception: **unpriced** means on this row exactly what it means on an item's. An
exchange record that cannot be read is counted there, left out of the figure
beside it rather than counted as nothing, and every exchange that could be read
is still priced; the total carries the same `≥` a run's unpriced attempt puts on
it. That marker goes on the total column alone, since money nobody could read is
money that belongs to no phase.

Exchanges that cannot even be listed are the one case with no floor to state:
how much is missing is unknown, and so is how many records it is missing from,
so the row reads `unknown` rather than a figure.

**SIDE THREADS** is what the agents' side conversations spent, priced from their
own event logs by the same reader `yoyo status --spend` uses, and it sits beside
the asks for the same reason: it is money the harness spent that belongs to a
conversation rather than to an item. Under the table each conversation a side
thread was opened beside is listed with what its side threads cost, which is the
attribution the row itself has no column for. Its **unpriced** column counts
side thread logs that could not be read, and its **cached** column is filled,
because a side thread's terminals carry the provider's usage as a run's do. The
row is absent on a product whose agents have never held a side thread.

**develop** is each run's first developer attempt, **review** is every reviewer
invocation it made, and **repair** is every developer attempt after the first —
the failing check, the refused path, and the reviewer's findings handed back are
all repair, because from the money's point of view each is the same thing: the
change being made again because it was not right the first time. Every priced
run invocation that says which part of the run it served lands in exactly one of
the three, so nothing is missing from them and the split is a decomposition of
the price rather than a second opinion about it. An invocation the provider
refused or killed and the harness reissued is
charged to the attempt it was reissuing, not counted as a repair nobody asked
for: what an attempt cost is what it took to get it made.

An invocation that ends in a run's log without saying which part of the run it
served is the one thing none of the three will take. It is counted in the total
and named in a line under the table instead — how many, and what they cost —
because charging it to a phase would put somebody else's money in a column the
operator reads to decide something. That line is absent from a healthy record:
anything in it is a defect in whatever wrote the log rather than a cost of the
work. What "without saying" means exactly, and why the runs recorded before
anything could say are unaffected, is below.

**waited** is time rather than money — a provider that would not serve the
account, and the harness parked on the operator's hold — and it is counted apart
for that reason, since adding it to the money would make a run that waited
overnight read as expensive when what it was is slow. It comes from the run's
own record rather than from its event log, which is why a run nothing can price
still says how long it was held up.

**cached** is the one column that is not money: the cache-read share of input
tokens, `cache_read / (input + cache_read + cache_creation)`, read off the same
terminals the price is. It is here because the money on its own cannot answer
the question a token-efficiency change asks of itself — a run that got cheaper
because the provider changed its prices and a run that got cheaper because more
of its prompt was already cached are the same figure in dollars and opposite
facts about the harness. It is the measure a change made to share a longer
prompt prefix is kept or reverted on, and the first instrument any later
input-token lever has.

The denominator is every input token however the provider billed it, not the
fresh input alone: a prompt served entirely from the cache is reported with
almost no fresh input, and dividing by that would make the emptiest prompt read
as the best cached one. An invocation whose terminal carried no usage object at
all is counted apart and named under the table rather than added in as nought —
a run nobody measured and a run measured at nothing are the same figure and
opposite facts, and folding the first in would read as a caching change that
achieved nothing. The same distinction runs the other way: an invocation the
provider really did report as reading nothing keeps its `0.0%`, because that is a
reading, and a window where nothing reported usage says so instead of showing
one. What separates them is the count of invocations behind the share, which is
why every line carries it. The column carries no `≥`: it is a share rather than
a sum, so an unpriced run does not leave it short, and the ask row leaves it
empty because an exchange record carries what its rounds cost and no token counts
at all.

The share is over provider invocations rather than over runs, so a window is
whatever set of runs you take it across — which is what makes it answer a
before-and-after question about a change to what the harness sends. Whether it
can answer one is a separate matter, and the prompt prefix experiment is the
worked example of it not being able to: most of the cache-read in any window is a
developer session re-reading its own conversation, so a lever worth a few
thousand tokens of shared prefix does not move an aggregate built from tens of
millions. See
[the prompt prefix experiment](../../history/experiments/prompt-prefix-stability.md)
for the numbers and what they did and did not establish.

The line under it is that experiment's lesson made into an instrument. It says
the same share once per phase:

```text
cache-read share by phase: development 98.4% over 296 invocation(s), review 0.5% over 534 invocation(s), repair 95.8% over 252 invocation(s)
```

The phases neither assemble their prompts alike nor cache alike. A developer
session resumes and re-reads its own conversation on every turn; a review is one
short invocation with no session to resume, whose only cacheable part is the
prefix it shares with every other review. Summed, the larger decides the column,
and a review reading nothing at all leaves that column at ninety-seven per cent —
which is exactly what it did, unnoticed, for as long as the harness has kept
usage. So a change to what one phase sends is read here, and the column above is
what the harness costs altogether. Each phase carries the count of invocations
behind its share for the reason every other line does, and a phase nothing
measured is a dash rather than a nought; a window where nothing measured anything
has no line at all, because the one above it already says so.
[The review prompt cache experiment](../../history/experiments/review-prompt-cache.md)
is the finding it was built for.

Naming an item says the same thing per run, under each attempt:

```text
<item-1>: $49.43 across 4 run(s)
  development $29.18 from 4 invocation(s), review $5.78 from 4, repair $14.47 from 3; waited 3h37m for the provider
  cache-read share 68.4% of 41905311 input token(s) over 11 invocation(s): 28663234 cached, 12984077 fresh, 258000 written to the cache; 194422 output
  cache-read share by phase: development 71.2% over 4 invocation(s), review 0.0% over 4 invocation(s), repair 69.8% over 3 invocation(s)
  run-c25525d6…  started <start time> [cancelled, developing] $26.93 from 3 invocation(s)
    development $22.84 from 1 invocation(s), review $0.96 from 1, repair $3.13 from 1; waited 3h37m for the provider
    cache-read share 71.0% of 19218662 input token(s) over 3 invocation(s): 13645250 cached, 5461412 fresh, 112000 written to the cache; 88104 output
    cache-read share by phase: development 74.1% over 1 invocation(s), review 0.0% over 1 invocation(s), repair 66.3% over 1 invocation(s)
```

The split is read out of the run's event log, which is what makes it answer for
runs that finished long before it existed. Each invocation's terminal names the
role it was made as, so the reviewer's invocations are the reviewer's because
they say so, the developer's are the developer's for the same reason, and they
group into attempts by how each one ended. An invocation naming any other role,
or naming none at all, is left unattributed rather than placed.

Runs recorded before event schema version 2 had no role on their terminals to
omit, and are read the way they were written: a review announces itself with a
`review.started` and then makes exactly one invocation, so the terminal after
that announcement is the reviewer's and every other terminal is a developer's.
The schema version on each event is what confines that reading to those runs, so
a terminal written today with no role is never read positionally — it is an
invocation that could have said whose it was and did not, which is unattributed
money rather than a phase.

That older inference was sound for the runs it covers, and this is the evidence
it rests on. Only two things have ever written a terminal into a run's log: the
developer's attempts, and the reviewer, which always announces itself with a
`review.started` first. Every other provider invocation the harness makes writes
somewhere else — a conversation turn to its conversation's log, an inter-role ask
to the exchange record, and a branch review, **including every shadow review of
the closed shadow review experiment**, to its own log under `branch-reviews/` rather than under
`runs/`. So the closed shadow experiment polluted no run's phase data, and there
are no affected runs to name: not because its invocations announced themselves,
but because none of them was ever written into a run's log at all. The sweep in
`internal/execution/terminal_test.go` is what keeps that set of writers closed.

## What the spend accomplished

`yoyo status --spend --from <day> --to <day>` asks a different question of the
same spend: not what it cost but what it moved. The days are written
`YYYY-MM-DD` in Pacific time, first and last included; leave out `--from` and the
report starts on the Monday three weeks before this week's, leave out `--to`
and it ends today. `--json` carries every pass, review, and item behind the
figures. The dashboard serves the same reading for the current week and the
three before it at `/api/accomplishment`, rebuilt every fifteen minutes, and
lists it from **What the spend accomplished, by role and by week** under the
spend box.

```text
role                         USD  calls  passes  unblocked  records only  repeated  nothing
product-manager          $273.49    772     301        29%           56%        9%       6%
development-manager      $363.23    644     286        28%           54%        1%      17%
program-manager          $264.97    679     314         3%           91%        0%       5%
architect                $220.82    562     246         0%           75%       24%       1%
developer                $564.35    294       -          -             -         -        -
reviewer                 $387.27    402       -          -             -         -        -
```

It reads nothing a person or an agent wrote about itself. A management pass is
one recurring pass's turns taken together, as the pass's own record bounds them,
or one turn of a conversation, a side thread, or an answer to another role's
ask; each is classified from the harness's records alone, in this order:

- **unblocked delivery**: it acted on a work item in the tracker — admitted,
  released, repaired, decided, reprioritized — and a developer or reviewer then
  worked on that item, or a run for it started;
- **changed records only**: it acted on the tracker, wrote a memory or a lane
  report, filed a report, recorded a document, proposal, directive or concern,
  or answered an ask, and nothing it acted on progressed afterwards;
- **repeated an earlier pass**: it changed nothing, and an earlier pass of the
  same recurring task was handed the same things — the events, health
  conditions, critical reports, delivered work, and request its record names —
  and gave the same account: the same status, and each finding with the same
  disposition and the same filed work. A conversation turn's input is the
  operator's message, which is not compared, so a turn is never a repeat;
- **changed nothing**: it left the tracker and the records as they were.

The developer and the reviewer make no passes; their spend is the runs. A review
is one verdict on a run: it **prevented a defect** where it asked for a repair,
the developer repaired the change, and a later review approved it or it merged;
it **approved unchanged** where it approved; its **findings were not fixed**
where it asked for a repair and nothing later accepted the change; it
**escalated** where it sent the item to the development manager; and it has **no
verdict** where the reviewer was paid and recorded none. A document's second
review, made only to [compare a cheaper model's
verdict](../configuration/run-models.md#the-reviewers-model-by-kind-of-change), is not counted
among these, and its cost is in no verdict's. It is listed on its own, under the
reviews, with what it cost: each of its lines in the cost log is marked as a
comparison and names the provider session it ran in, and the run's record of
that second review names the same session, so the cost is matched to the review
by that session rather than by when it was spent. A marked line whose session
no recorded second review names — one recorded before the sessions were kept,
or on a run whose record could not be read — is still counted as a second
review's cost, and the line says how much could not be tied to one review.
`--json` carries each one under `comparisons`. All of it is still in the
reviewer's spend, so no total changes.

A completed item is one whose change merged in the range, read as the delivery
measures read a merge; a run that published a document served no item and is
left out. Its full cost is every invocation that named it at any time:
**development** is its first run's first attempt, **retries** are every repair
attempt and every later run's first attempt, **review** is every reviewer
invocation, and **management** is an even share of every management pass that
named it — the items it acted on and, for a recurring pass, the items its
account names. A pass that named no item is in no item's cost, and the report
totals those under the table rather than leaving them to be noticed missing.
Weeks run Monday to Sunday, clipped to the range, each with what was spent and
what each item completed in it cost on average. An invocation the provider never
priced is counted as unpriced and makes the figures a floor, and a record that
could not be read is named under the report.

## Weekly cost per closed item and per landed code change

`yoyo status` prints, under the four lines, what this week and last week cost
and what that came to per work item closed and per code change landed, with the
same split by role:

```text
Weekly cost, Monday to Sunday in America/Los_Angeles:
  This week, from <week start>: $412.30 known spend across 380 provider calls; 9 items closed, $45.81 per item; 7 code changes landed, $58.90 per change; management roles 38% of known spend
    by role: developer runs $200.00 ($22.22 per closed item, $28.57 per landed change); reviewers $55.00 (...); Lead Product Manager $90.00 (...)
    conflicts cost at least $21.00 across 6 provider calls, at least $3.00 per landed code change; 2 calls after a conflict ($4.10 known) cannot be told apart from other work
    files in conflict: changes handed back for a conflict 3 times, 41 conflicting lines; files named most: internal/cli/status.go in 2, from Show the conflict figures (<item-1>), Shorten the status (<item-2>)
  Last week, <week start> to <week end>: ...
```

`yoyo status --json` carries the current week and the three before it under
`weekly_cost`. The same figures, for every whole week the range touches, are
under `weekly_cost` in the reading of what the spend accomplished, printed by
`yoyo status --spend --from` and listed on the dashboard under **Cost per closed
item and per landed code change** in **What the spend accomplished**.

The figures attribute nothing. A week's cost is every call in the spend log
recorded in it, conversations and other records that name no work item
included, and each figure per item is that cost divided by a count: the items
the tracker records closed in the week, by their closed time, and the runs that
ended in the week having landed their change on the target branch, counted as
the throughput counts a landing. A run that published a document is counted
beside the code changes and never as one. Each role's figures are the same
division over that role's spend: developer runs, reviewers, and each management
role by name, and the management roles' share of the week's known spend is
stated on its own. Weeks run Monday to Sunday in Pacific time. A call the
provider never priced makes the week's cost a floor, and a count whose source
could not be read gives no figure divided by it and is named under `not read`.

### What conflicts cost

Each time a run's change is handed back because it no longer merges onto its
target branch — by the merge queue, at the run's own landing, or while its
waiting pull request is brought up to date — the run's record keeps an entry
under `conflict_handbacks`: the conflicting files, and how many lines
of either side conflict. A count that could not be made, such as where one side
deleted the file, says why instead. The attempt to bring the change up to date
and every review after it, the merge queue's review of the candidate included,
name that entry on their lines of the cost log, as `conflict: handback` and
`conflict_handback`. A change that merges again by itself keeps its entry, and
nothing is charged to it. The weekly figures add up those lines and divide them by
the code changes landed. A management role's turn deciding about a conflict
names no entry and is not in the figure.

Spend that cannot be told apart is stated on its own and added to no conflict.
Once the developer has been asked for something else since the conflict, such as
a failing check or a reviewer's findings, the target has moved again so that the
change or its merge queue candidate is reviewed again, or a new run was started
on the kept change, its calls are recorded as `conflict:
unclear`. A run's call recorded before any of this says nothing about conflicts.
Either of them, or a conflict's call the provider never priced, makes the figure
"at least" what is known, and "not known" where none of it is. A run's call made
for no conflict says `conflict: none`.

The files named in the most of those entries, with their items, are in the same
figures, and each of the development manager's scheduled passes is handed this
week's and last week's. A conflict the queue could not hand back to its run — its
item was already closed, its branch was gone, or its record refused the write —
is on the queue's own record of the entry and is not counted there.

## Every provider spend, one line

Beside all of that there is an append-only cost log, one line per provider
invocation, written the moment the provider says what that invocation cost. It
lives at `<state root>/projects/<product id>/state/spend.jsonl`, and every process the
harness runs appends to it: the developer's first attempt and every repair after
it, every review including a branch review, every management-conversation turn
and side thread turn, every round of an inter-role exchange, every quick check
of a document after a landing, every reading of a scheduled intake message, and
every session of the live checks of a provider's sandbox.

Each line carries the role and the configured agent that spent it, the phase, the
amount and its classification, the account alias and the configuration revision
that applied, the revision the harness binary that made the call was built from,
the one thing the invocation belonged to — and, on a run's line, the work item
it served — the backend, the adapter version that reached it, the requested and
resolved models, and when it happened. The reader of intake messages is no role,
so its lines name none.

The backend, the adapter version, the account alias, and the requested model are
one identity rather than four facts: they are the execution endpoint the turn was
served by. The adapter version is the one of the four that is not obvious. A
provider a project declared for itself is reached by an adapter this build ships,
so "which provider" and "which harness code read what it said" are separate
questions, and a line carrying only the first cannot answer the second. It is the
adapter's version rather than the provider CLI's: what a record has to be able to
tell apart is two harness builds reading one provider differently.

The last pin is the build, and it is taken by the metering itself rather than
supplied by whatever is invoking: a build a call site could pass in is one a call
site could forget, and the line would then say whose account paid for an
invocation without saying what code made it. The harness always knows the account
and the revision, so the build and the adapter version are the two pins that can
be absent on a line the harness wrote: a binary installed from the module cache
carries no revision of its own, and an invocation that died before its adapter
could say anything on a provider this build has no description of leaves nothing
to name. Each absence is recorded as one rather than guessed at, because a
comparison nobody can make is an answer and a comparison made against the wrong
thing is not.

That one thing is a run, a conversation, a side thread, an exchange, a branch
review, a document check, a reading of an intake message, or a round of the
sandbox checks, and a line names exactly one of the eight. A branch review has a
field of its own rather than borrowing the run's: it is not a run and nothing
ever made one for it, so a line that carried its identifier as a run id would
hand anything joining these lines back to run records an id naming no run.

**A line's amount is that invocation's own cost**, by the rule above, and never
the session's running total. Where the two differ the figure the provider
actually reported is kept beside it as `reported_total_usd`, so the correction
can be checked rather than taken on trust and the session's next invocation has
something to be priced against. A line with no such field is one the correction
left alone: the invocation that opened its session, an invocation with no session
at all, and every line written before any of this existed, whose `amount_usd` is
the figure the provider reported. Those older lines are re-derived by the same
rule when the log is read, from the session identifier every line has always
carried — the file itself is left exactly as it was written, because it is the
evidence of what the provider said, and a money record edited after the fact is a
worse thing to hold than one every reader corrects. Adding up `amount_usd`
straight out of the file therefore still overstates the part of it written before
the correction existed.

Three things it does deliberately. An invocation the provider ended without
pricing is written with an amount of zero, classified `unknown`, and given the
reason, and every total reads that line as unknown, never as free: a zero taken
at face value would understate every total it enters by however much was really
spent, so a total that includes one says it is a lower bound. Nothing here aggregates: adding the lines up is yours, and
any later query builds on the same lines rather than on a rollup something
decided for you in advance — which is also what makes the log evidence about what
each model charges rather than only about what they charge together. And a line
that cannot be made durable fails the invocation it belonged to, the same weight
an unrecordable event log carries, with one exception: a conversation turn comes
back anyway and says on the reply what could not be recorded. The provider has
already written that answer and already charged for it, and losing the answer to
report that the bookkeeping missed would cost you both.

None of the prices above change with it. `yoyo cost` still reads a run's event
log, which is what lets it answer for runs that finished long before this log
existed; this is the record that does not have to be reassembled from one. Both
work out an invocation's own cost by the same rule, from the sessions the
terminals name, so the two records agree about what a resumed session cost. The
one place they differ is their reach: this log follows a session across every
process that resumed it, and a run's event log sees only that run's terminals, so
a session a later run resumed begins again there.

`/diff` says what a run changed. It reads the run's own durable record rather
than shelling out to git, and that is what makes it survive success: a run is
cleaned up once it integrates, its worktree removed and its branch deleted, so
anything that answered by diffing a tree would stop having an answer exactly
when the work landed. The record keeps the file listing and the diff stat the
harness took while the worktree existed, along with the branch, the promotion,
and the pull request the work was published through — all still there to point
at after the tree is gone. Naming nothing asks about the run this conversation
last started — still going, already collected, or started by an earlier process
this conversation was resumed from, since the item it ran is written into the
conversation's own record rather than kept in whichever process happened to
start it. Naming an item asks about the most recent run of that item, whoever
started it. A run whose record holds no summary says so rather than printing an
empty listing that reads like one.

`/redirect` records your direction in the item's notes, where the developer's
context reads it on the next attempt, and stops the run first when the item you
are redirecting is the one running. It never changes the item's status: saying
what to do differently is not deciding that the work is done or blocked. Start
it again with `/work` when you want it retried.
