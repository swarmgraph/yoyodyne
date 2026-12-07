# What comes back to you

*For an operator asking what the work cost and what came back. Part of
[yoyo's documentation](../README.md#further-reading).*

## What the work cost

Ask what is done and the completed items come back with a price tag:

```text
completed (3):
  [yoyodyne-ifd.2.7] p1  $27.93 Resume an interrupted run
  [yoyodyne-ifd.12]  p2 ≥ $4.50 Pause on a provider usage limit
  [yoyodyne-ifd.13]  p2         Publish a pull request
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
invocation. Until yoyodyne-ifd.435.2 that money was on the anomaly event alone,
and where nothing resumed the session afterwards no surface counted it: $0.88
of run-f3755e3f's last attempt.

That is a correction rather than a refinement, and it is the difference between
this product's recorded spend and the operator's bill. Every figure on this page
was wrong by it until yoyodyne-ifd.432.10. Management conversations resume one
session across every turn, so the development manager's own conversation read at
$24,659 against an actual $825; repair attempts resume the run's developer
session, so repair read at $1,467 against $351. Taken across this machine's
records as they stood, `yoyo status --spend` read the last seven days at $33,400
where it now reads $3,108, and `yoyo cost` read every run ever made at $12,578
where it now reads $10,668. What was never affected is a run of one development
attempt and one review, since each of those opens a session of its own — which is
why the overstatement hid in the repairs and the conversations rather than
showing up in every total at once.

Reading the rule off the figures is also its one limit, and the limit falls
entirely on records written before a provider began reporting running totals.
Claude Code began on 2026-09-19 — its schema now calls the field "cumulative
estimated cost … for this query() call", and
[`docs/diagnoses/yoyodyne-ifd-424-one-shot-cache-reads.md`](diagnoses/yoyodyne-ifd-424-one-shot-cache-reads.md)
is where it was first caught — and before that each figure was the invocation's
own. Two of those in a row that happen to rise are indistinguishable from a
running total, so they are differenced and the later one reads as less than it
cost. Over this product's recorded history that understates the five weeks before
the change by $796 of $8,325, against the $30,000 the other direction was costing
after it. Nothing tells the two apart from the money alone, and the alternative —
a date in the code — would be this machine's upgrade hour written into every
installation's ledger.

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
[exchange](guides/conversation/the-other-agents.md#roles-asking-each-other-things): its record names the
product, the repository, the two roles in it, and the conversation the asker
spoke from, and nothing that identifies a piece of work, so there is nothing to
attribute it to rather than a judgement declined. Neither is left out of
what the harness has spent altogether —
[`yoyo status --spend`](operations.md#following-a-run-a-conversation-or-a-branch-review) prices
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
  run-0123…  started 2026-08-10T09:14:02Z [stopped, reviewing] $8.91 from 3 invocation(s)
  run-89ab…  started 2026-08-10T11:02:41Z [succeeded, complete, integrated] $19.02 from 2 invocation(s)
  run-cdef…  started 2026-08-09T18:30:00Z [failed, developing] unknown: the run's event log is no longer recorded
```

The word in the brackets is the same fixed vocabulary
[`yoyo status`](operations.md#what-became-of-the-runs-and-what-remains-of-them) uses,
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
./bin/yoyo cost yoyodyne-ifd.2.7    # one item, broken down by run
./bin/yoyo cost --record            # write each price onto its work item
./bin/yoyo cost --reprice           # append later estimates where the rate data changed
./bin/yoyo status --shipped         # the 10 most recently shipped items, with the wall clock beside the price
```

What shipped lately, and how long each item took as well as what it cost, is
[`yoyo status --shipped`](operations.md#what-shipped-lately-and-what-it-took):
the same per-item join, read for the items whose work the harness promoted and
sorted by when each shipped, with elapsed time from first claim to promotion and
the part of it spent parked stated separately.

### Cost by kind

Every provider call the harness makes is one line in the spend ledger, and from
the provider usage and cost design on
([provider-usage-and-cost](designs/provider-usage-and-cost.md)) each line also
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

### Where the money went

Every price `yoyo cost` reports is split by what the money bought, per run, per
item, and across everything the harness has run:

```text
item                                     runs  unpriced      develop       review       repair         cost  cached    waited
yoyodyne-ifd.1.5                            4         0       $29.18        $5.78       $14.47       $49.43   68.4%     3h37m
ASKS BETWEEN ROLES                          -         0            -            -            -        $4.12       -
-----------------------------------------------------------------------------------------------------------------------------
TOTAL                                     176         1   ≥ $1764.42    ≥ $234.41    ≥ $732.75   ≥ $2735.69   61.2%    21h01m
```

The rule above the total is the shape
[`yoyo status --spend`](operations.md#following-a-run-a-conversation-or-a-branch-review)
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
can answer one is a separate matter, and the ifd.84 experiment is the worked
example of it not being able to: most of the cache-read in any window is a
developer session re-reading its own conversation, so a lever worth a few
thousand tokens of shared prefix does not move an aggregate built from tens of
millions. See
[`docs/experiments/yoyodyne-ifd-84-prompt-prefix-stability.md`](experiments/yoyodyne-ifd-84-prompt-prefix-stability.md)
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
[`docs/experiments/yoyodyne-ifd-205-review-prompt-cache.md`](experiments/yoyodyne-ifd-205-review-prompt-cache.md)
is the finding it was built for.

Naming an item says the same thing per run, under each attempt:

```text
yoyodyne-ifd.1.5: $49.43 across 4 run(s)
  development $29.18 from 4 invocation(s), review $5.78 from 4, repair $14.47 from 3; waited 3h37m for the provider
  cache-read share 68.4% of 41905311 input token(s) over 11 invocation(s): 28663234 cached, 12984077 fresh, 258000 written to the cache; 194422 output
  cache-read share by phase: development 71.2% over 4 invocation(s), review 0.0% over 4 invocation(s), repair 69.8% over 3 invocation(s)
  run-c25525d6…  started 2026-08-18T14:31:34Z [cancelled, developing] $26.93 from 3 invocation(s)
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
the ifd.92 experiment**, to its own log under `branch-reviews/` rather than under
`runs/`. So the closed shadow experiment polluted no run's phase data, and there
are no affected runs to name: not because its invocations announced themselves,
but because none of them was ever written into a run's log at all. The sweep in
`internal/execution/terminal_test.go` is what keeps that set of writers closed.

### What the spend accomplished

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
verdict](configuration.md#the-reviewers-model-by-kind-of-change), is not counted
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

The first baseline is October 17 to 24, 2026, read from the records as they stood
on October 25: $2,074.12 spent, of which management took $1,122.51.
Of the Lead Product Manager's 301 passes, 29% unblocked delivery ($98.37); of
the development manager's 286, 28% ($121.07) and 17% changed nothing ($74.72);
of the program managers' 314, 3% ($11.18) and 91% changed records only; of the
architect's 246, none, with 24% ($43.56) repeating an earlier pass. Of 376
reviews, 45 prevented a defect ($60.13) and 322 approved unchanged ($318.32). The
80 items completed cost $14.69 each in full — $150.52 in all for first attempts,
$407.19 for retries, $344.10 for review, and $273.42 for management — and 632
management passes costing $546.46 named no item. 135 invocations ended without
the provider reporting their cost, so every figure is a floor.

### Weekly cost per closed item and per landed code change

`yoyo status` prints, under the four lines, what this week and last week cost
and what that came to per work item closed and per code change landed, with the
same split by role:

```text
Weekly cost, Monday to Sunday in America/Los_Angeles:
  This week, from 2026-11-16: $412.30 known spend across 380 provider calls; 9 items closed, $45.81 per item; 7 code changes landed, $58.90 per change; management roles 38% of known spend
    by role: developer runs $200.00 ($22.22 per closed item, $28.57 per landed change); reviewers $55.00 (...); Lead Product Manager $90.00 (...)
    conflicts cost at least $21.00 across 6 provider calls, at least $3.00 per landed code change; 2 calls after a conflict ($4.10 known) cannot be told apart from other work
    files in conflict: changes handed back for a conflict 3 times, 41 conflicting lines; files named most: internal/cli/status.go in 2, from Show the conflict figures (yoyodyne-x1), Shorten the status (yoyodyne-x2)
  Last week, 2026-11-09 to 2026-11-15: ...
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

#### What conflicts cost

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

### Every provider spend, one line

Beside all of that there is an append-only cost log, one line per provider
invocation, written the moment the provider says what that invocation cost. It
lives at `<state root>/projects/<product id>/state/spend.jsonl`, and every process the
harness runs appends to it: the developer's first attempt and every repair after
it, every review including a branch review, every management-conversation turn,
and every round of an inter-role exchange.

Each line carries the role and the configured agent that spent it, the phase, the
amount and its classification, the account alias and the configuration revision
that applied, the revision the harness binary that made the call was built from,
the one thing the invocation belonged to — and the work item, where the invocation was
made for one — the backend, the adapter version that reached it, the requested and
resolved models, and when it happened.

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

That one thing is a run, a conversation, an exchange, or a branch review, and a
line names exactly one of the four. A branch review has a field of its own rather
than borrowing the run's: it is not a run and nothing ever made one for it, so a
line that carried its identifier as a run id would hand anything joining these
lines back to run records an id naming no run.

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
2026-09-22.

Three things it does deliberately. An invocation the provider ended without
pricing is classified `unknown` rather than recorded as zero or left out, because
a zero meaning "nobody was told" understates every total it enters by however
much was really spent. Nothing here aggregates: adding the lines up is yours, and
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

## Every work item with its priority, labels, and title

A work item a person reads is shown with its priority, its labels, and its
title, read from the tracker when the page or message is made, so the priority
is the current one and a role only has to cite the id. Wherever the harness puts
text in front of a person — the four lines of `yoyo status` and the
needs-a-human line among them, the dashboard, a program manager's lane report
and the card the dashboard opens on it, a pass's account in `yoyo sweeps`, the
report pile and what became of each report (`yoyo reports` and `/reports`), and
every message the Slack sink posts — each work item reference in it is shown
this way. How a reference is kept, found, and shown is the "Work item
references" section of
[the observability design](designs/observability-and-dashboard.md#work-item-references),
and one renderer in the read model (`internal/readmodel/titles.go`) does it for
every surface.

Where the harness lists items itself — a run on the running line, a held item,
an entry of a lane report's opening lists, a card on the dashboard, a work
item's Slack thread — each is named in the operator's form, priority and labels
first, then the title, then the id:

```text
(P1, reliability) A factory stall reaches the operator and a role at once (yoyodyne-ifd.428.59)
(P2) Say the provider's reset in local time (yoyodyne-ifd.434.3)
```

An item with no label shows only its priority, and labels are shown in
alphabetical order. In text a role or the harness wrote, each id stays where it
was written and is followed by the item's state, and every other byte is kept
as written, including a title the writer put beside the id:

```text
Blocked by yoyodyne-ifd.434.9 (P1, reliability: Price a resumed session at what it moved by); see yoyodyne-ifd.434.3 (P2: Say the provider's reset in local time).
```

A full id — the tracker's prefix, a hyphen, the item's hash, and any dotted
children — is always read as a reference. A short id such as `434.9` or
`ifd.434.9` is read as one only when the text is recorded, against the tracker
as it stood then, and only where exactly one item ends in it: a report —
from a conversation, a developer's or reviewer's run, a branch review, or an
exchange that closed unresolved — what became of a report, a lane report, and a
recurring pass's account keep the references found when they were written, as
each id and the bytes that named it, and show the short id as the full id it
named. Text recorded before references were kept, and text recorded while the
tracker could not be listed, is read for full ids only; a short id in it is
left as written, because whether it named exactly one item when it was written
cannot be known now, and `yoyo reports` and `yoyo sweeps` count such ids under
what they show. A report and a lane report record whether their references were
looked for (`references_kept`), so one recorded against a listing is never
counted that way, and the lane report the dashboard's card reads says
`found_when_read` where its references were found by reading it now rather
than kept when it was written. So `Go 1.22` is never
shown as whichever item happens to end in `1.22`. Nothing in a path, a link,
between backticks, or in a fenced code block is read as a reference, because a
state put into the middle would break what somebody is meant to read or type
exactly. A name in the operator's form is never searched again either: an id
inside an item's title is the title's. Words in parentheses after an id are the
writer's own and are kept as written, with the item's state put in before
them; the one thing left alone is a state exactly as this reading would put
it, which is text that already passed through the same renderer, with the same
reading, on its way to the surface.

An id the tracker does not hold is shown as `(not in the tracker)`. When the
tracker cannot be read, every reference is shown as
`(tracker unreadable at 09:40 PDT)`, the time the reading was made in this
machine's zone, and a surface that knows an id is a work item — a run's item,
an entry's item, the item a Slack message is about — marks it whatever its
shape. Nothing is dropped and no page or message fails over it.

The Slack sink renders nothing twice. The lines saying where the harness
stands — in the hourly message, in a message about a stopped line, and in the
answer to an @mention — reach it already rendered by the read model, and are
posted as they are. What it renders itself is only text no rendering has
passed through: a record's own words and the sentences recorded about it in a
notification, before the message is composed; every answer the conversation
gives in a thread, whether the Lead Product Manager's own words or the
harness's account of a decision carried out there, which names the item the
decision created; the answer to a decision asked of a person and a question put
to a person directly; and a work item's thread heading. For those it lists the tracker at
most once a minute rather than once a message, so an item admitted in the last
minute can reach the channel marked as not in the tracker until the next
listing. A posted message is not edited when the tracker changes later.

Closed items are shown too. Most of what a report or a pass names has closed by
the time anybody reads it, and `bd list` given no status leaves closed work out,
so the titles are read from a listing that asks for every status; a test against
`bd` itself holds that a closed item comes back with its title.

The records themselves are not changed. A lane report, a report, and a pass's
account are kept exactly as their author wrote them, with any references beside
the text, and `yoyo reports --json` and `yoyo sweeps --json` carry them that
way. What the read model hands a surface is rendered: a program manager's
blockers and lane entries in `yoyo status --json` and the lane report the
dashboard's card reads, `work_item_names` beside the standing and the
throughput, `named` on a work item's card, and the attention entries, which
carry the rendered sentences beside the derived ones as `said_what` and
`said_whose`.

## The words roles write for a person

What a role writes for a person is held to [the terms register](terms.md),
just as the documents and the strings in the code are. A digest and its
handling in `yoyo reports`, a sweep or pass account in `yoyo sweeps`, a
conversation's replies and the reports they file, and every message the Slack
sink posts, including replies and direct messages, are checked as they are
shown. A word the register permits is left alone; a known coined word with no
entry, or one listed as replaced, is flagged beside the text:

```text
The provider's posture changed. [wording: "posture" was replaced; write tool access, meaning the tools a role may use]
```

What the dashboard and `yoyo status` show of where the harness stands carries
no flag: not the attention line, the Blocked list, the summary, the epics, or a
program manager's lane report. There the operator is reading where the harness
stands, and a flag added at the end of a block of lines lands on a heading the
harness wrote. The role is still told: a pass's findings, below, include the
words of its lane reports.

The flag names the word and the wording to write instead, using the register's
replacement where it gives one. It stays readable without colour or emphasis.
The author’s text stays as written: the check adds the flag at render time,
and changes no lane report, collected report, or pass account. The raw accounts
in `yoyo reports --json` and `yoyo sweeps --json` remain the author’s words.

A recurring pass records its language findings beside its account, under
`wording`, including those from the lane reports and digests its turns wrote.
The next pass of that task that takes a turn is told which words to correct.
A firing that takes no turn does not consume that reminder, and a language
finding stops no work and asks no person to approve anything.

The register is read from the product's repository when text is rendered, so
changing a row takes effect on the next reading without rebuilding the harness.
A project with no `docs/terms.md` has no register to apply; a register that exists
but cannot be read is named beside the text as a check that could not be made.
The vocabulary and spelling rules are the document check's: fenced code is
left alone, and words broken by a line wrap or joined by a hyphen are read the
same way. The check catches known words; a word coined this morning still needs
a reviewer to notice it.

## What agents report, and where it reaches you

The review summary records whether the item's criteria were met and names each
standing goal the reviewer checked beside the item's own goal, with any
limitation in the evidence. A change that breaks a standing goal is refused as
a major finding naming the goal and the place it is broken, even when its own
criteria are met. That finding returns to the developer for repair within the
item's grant; it is part of the verdict, separate from the reports below.

An agent used to be able to reach you only by failing. A spent repair budget
becomes a durable blocker, a failed run is reported where you are already
looking — and everything an agent noticed while its work *succeeded* survived
only as prose in a run summary copied into an item's notes, where nothing
surfaces it. Two real examples from a single session reached the operator only
because a person happened to be reading: a reviewer's observation that the
built-in bundle's declared version had gone inert, and a developer's report that
`bd lint` could not run in its sandbox.

Every role can say such a thing without stopping: the developer, the
reviewer, and the Lead Product Manager each end what they say with one small block,
and the harness collects it. `/reports` shows you the pile, newest last, with
the twenty most recent listed and the rest counted.

`yoyo reports` shows the same pile without opening a conversation, which is what
a run finishing overnight needs: it says it reported something, and reading it
must not cost an interactive conversation with a provider behind it. It prints
the whole pile rather than the most recent twenty, because a command's output
can be paged and piped where a listing beside a conversation cannot, and
`--json` hands a script the collected records themselves. Both listings are
read-only, and both say which reports somebody has already decided about: a
report is written once and never revised, and neither of them retires one,
handles one, or decides anything at all.

```sh
./bin/yoyo reports                 # the whole pile, oldest first
./bin/yoyo reports --json          # the collected records, for triage or a script
```

A report is deliberately not a blocker, and nothing about it behaves like one.
The run carries on exactly as it would have: an approving verdict that mentions
something still approves, a developer that reports something still finishes, and
a report the harness cannot read or cannot store costs its run nothing at all —
it is named on the outcome instead, because a report nobody kept would otherwise
be silence. That is the property worth relying on, since a channel that could
cost an agent its run is one agents learn not to use.

Each collected report carries the role and the configured agent that made it,
the run or conversation it came from, the work item where there is one, a
severity — `critical`, `warning`, or `note` — and the text. That is enough
structure to filter the pile later without deciding now how it should be
filtered; an agent that judges which of its own observations are worth your
attention is a later question, and nothing here does it. The severities are
deliberately not the reviewer's `blocker`/`major`/`minor`: a finding decides
whether a change is repaired, and a report decides nothing.

### A report that says again what a standing one says

Runs in a project nobody triages tend to file the same fact again and again. So
a report a run files is kept as a repeat of a standing report, rather than as a
new one, when all of these hold:

- the standing report is in the same project and nobody has handled it;
- both name the same role, or both name none;
- the new report is no more severe than the standing one, so a critical report
  is never hidden in a count;
- the run named the standing report as the one it repeats, or the two messages
  are equal once both are lower-cased, every run of whitespace is one space, and
  each harness identifier (beginning `report-`, `run-`, `mqe-` or `exchange-`),
  hexadecimal string of 7 to 40 characters, date, time and other number is one
  marker.

The work item and the role that filed it are not compared. Every developer and
reviewer run is handed at its start the unhandled reports standing in its
project — at most ten, the most repeated first and then the newest, each with
its identifier, the role it is for, its severity and the first 160 bytes of its
message, in at most 2 KiB, saying how many more stand — and a report of its own
may name one of them with `"repeats"`. A name that was not on that list, or that
fails one of the conditions above, files the report as a new one, and the run's
closing lines say why.

A repeat is its own record, in `report-repeats.jsonl` beside the reports and the
handlings. It keeps everything the report would have — the run, item, role,
agent, build, severity, time and the whole message — and the standing report is
never edited. Reports, repeats and handlings are written under one lock, and the
check that the standing report is unhandled is made again under it, so a
handling recorded in between sends the report in as a new one. A repeat a
restart cut short is dropped when read.

`yoyo reports`, `/reports`, and a role's pass show the standing report once,
with a line under it such as `repeated 16 times, the latest by run run-… on
yoyodyne-ifd.66 at 14:02 PST on Nov 27`, in your local time; `yoyo reports
--json` carries the repeat records under the report, as `repeats`. A run's
closing lines say it repeated that report and give the new count. A handling of
the standing report covers its repeats; a matching report filed after it is a
new report. Reports filed before repeats were kept are not folded together.

### Whom a report is for

A report may also name the role it is for, with `"for"` in its block: the Lead
Product Manager, the architect, the development manager, or the program
manager. That is the role whose move it asks for, and the report is that
role's whatever its severity. It is listed under that role on `yoyo status` and
the dashboard as a `report for a role` entry (`addressed-report` in `--json`,
with the report whole under `report`), and the role's next scheduled pass lists
it under `Reports addressed to you` — for the program manager, every instance's
next pass. A report that names no role is the Lead
Product Manager's, since she handles the pile; a critical one is listed under
her by name as well as reaching her pass at once. Either way it leaves the list
when a handling of it is recorded.

Where more than ten wait on a role, its pass lists the ones its passes have been
shown least often first, so a new report is not kept off the list by old ones.
Where a report names a work item the pass lists as waiting in the role's
conversation, or a work item the architect's needs-design pass lists, it is
shown again under that item. Every pass records which of these reports it was
shown, and its closing account says for each one what it decided (`"decision"`) or why it left it for now
(`"left"`), under `"reports"`. A pass whose account says neither about a report
it was shown has that written on its record, which `yoyo sweeps` shows. Once
three of the role's passes have done that, the report's entry on `yoyo status`
and the dashboard says so, with when the latest of those passes started in your
local time (`passed_over` in `--json`):

> report-…, a warning report from the Lead Product Manager about
> yoyodyne-ifd.435.59: … — 3 of the architect's passes were shown it and
> recorded neither a decision about it nor that they left it, the latest
> starting 2026-11-11 18:07 PST

The architect or the development manager, when a report is addressed to it,
records that handling itself once it has acted on the report or decided
nothing is to be done, with the same `handle` action the Lead Product Manager
uses and the same mapping of each request to
the item that covers it, an admission, or a reason it is declined. The handling
names the role that recorded it, and the report is then offered neither to that
role nor to the Lead Product Manager again. A role other than hers may handle
only a report addressed to it by name: one addressed to another role, or to
none, is refused and nothing is recorded. A report addressed to the program
manager is still handled by the Lead Product Manager.

A report is never addressed to you, and a critical report is never shown to you
as needing your hand. A critical one still reaches the channel, so you see it,
and it says whose it is:

> :rotating_light: Critical — Noticed while watching the line, about
> yoyodyne-ifd.420: Four ready P0 fixes have no run. Next: the development manager's — the report is addressed to the
> development manager and is with that role, not the operator; a handling of
> the report records what became of it.

Only a handling of a report can make it yours — the Lead Product Manager's of
any report, or the architect's or the development manager's of one addressed to
it — and only for a reason on your closed list: see
[a finding that needs your hand](#a-finding-that-needs-your-hand).

### Which build a report is about

A report is a claim about the build that filed it, not about the tree as it is
when you read it. So each one also carries the harness revision its invocation
executed: a run's report carries the build that run's record pins — the same one
`yoyo status <id>` prints on the run's `ran under ... harness ...` line — a
conversation's report carries the build holding the conversation, a branch
review's the build that made the review, and an exchange's escalation the build
its latest round ran under. Without it a report about a defect fixed since reads
exactly like one about a live defect. That is how the invariants-index gap, fixed
on 2026-08-23, was admitted as fresh work twice more — `yoyodyne-ifd.201` and
`yoyodyne-ifd.380` — each costing a run to find the fix already on main.

Every listing prints the build beside the run, and says how far it is behind the
target branch's tip:

```text
  !  report-… [warning] 2026-09-22T09:14:02Z from the developer on yoyodyne-ifd.380 (No run's invariant delivery names the invariants README as an unreadable invariant) (run-…, build 0123456789ab, 31 change(s) behind the target branch)
     report-… [note] 2026-09-22T11:02:41Z from the reviewer on yoyodyne-ifd.402 (A docket entry names the open publication and how to arm it, …) (run-…, build fedcba987654, the target branch's tip)
     report-… [note] 2026-08-25T18:30:00Z from the developer on yoyodyne-ifd.201 (The invariant loader skips the directory README, as everything else already documents) (run-…, no build recorded)
```

`yoyo reports` and `/reports` print it that way, each item
[with its priority, labels, and title](#every-work-item-with-its-priority-labels-and-title), and the reports carried into
the Lead Product Manager's turn are printed the same way, with the instruction to
check whether a fix has landed before admitting work from a report whose build
is behind. A build behind the tip is not a verdict. It says the fix may already
be there and is worth checking, and the report's own run is where to start. The
count is the one the channel uses for a watch session's build: the commits the
product's checkout holds past the build, counted by Git (`rev-list --count
<build>..HEAD`), where HEAD is the target branch every run is written against.
`yoyo reports --json` carries it as data, under `builds`, keyed by the build.

Reports filed before reports carried a build have none, and neither does one
filed by a binary that recorded no revision of its own. Both say `no build
recorded` rather than being read as current. A build the product's repository
does not hold is not counted either: the builds are the harness's own revisions,
so the count means something only where the product is the harness's own source,
and nothing assumes that. Such a report says its build was `not counted against
the target branch`, and the listing says why once, under the reports.

The severity is the one recorded signal of importance, so every surface that
shows you a report renders it rather than merely printing the word. In a listing
it is a mark in the column before the identifier — `!!` for critical, `!` for
warning, nothing for a note — and a colour where the terminal permits one, red
and bold for critical and orange for warning. The mark is the part that always
holds: piped to a file, read under `NO_COLOR`, or shown on a terminal that says
it is `dumb`, a critical report still does not read like a note. `--json` carries
none of it, because there the severity is a field.

A run's closing lines carry the same signal without listing the pile. Instead of
"reported 3 thing(s)" they say how many of what and mark themselves by the worst
of them — `!! reported 3 thing(s) without stopping the run (critical 1, note 2)`
— which is the difference between a line an operator can skip and one they
cannot. What became of a report is printed under it undressed, whatever it was
filed at: a plain line beneath a loud one is what says somebody has already dealt
with that one.

Volume is the risk this design has, and the answer to it is in the role
contracts rather than in a filter. Every contract says what merits a report — a
risk worked around, an assumption that may not hold, a defect or a stale
document outside the assigned work, something in the environment that stopped a
check being run — and says plainly that most replies should carry none, because
a channel full of routine observations is worse than nothing: it looks like
coverage. That guidance is in Go, alongside the rest of each contract, so no
persona can loosen it.

The pile lives outside the repository under the operating system's state
directory, beside the run and conversation records rather than among them. It
outlives them: a run is settled and its worktree and branch are removed, and
what it reported is still there for you to read.

One entry in the pile is filed by the harness rather than by an agent: an
[inter-role ask exchange](guides/conversation/the-other-agents.md#roles-asking-each-other-things) that reached the
round limit it was opened with closes as unresolved and escalates itself here, at
`warning` severity, naming the two roles, the question, the rounds it spent, and
what it cost. It is a report rather than a blocker for the same reason everything
else here is — nothing was stopped, and two roles simply did not settle something
one of them needed — and it is filed at all because an exchange that ended in a
silent limit is exactly the failure nobody would otherwise see.


### Who reads them, and what became of each one

A report that only you can read is a report that reaches triage when you happen
to be reading. That was the whole of it until recently — you read the channel,
noticed something, and repeated it to the Lead Product Manager yourself — which routes
an agent's escalation through you rather than through the role the goals put in
front of it. The Lead Product Manager could not have read the pile if it wanted to:
its evidence is the specifications, Beads state, and the documentation of what
ships, and the pile is none of those.

So the reports nobody has decided about are carried into its conversation, the
way changes proposed to its documents already are. Each names itself, the role
and agent that filed it, the work item where there was one, the run or
conversation it came out of, and
[the build that filed it and how far that build is behind](#which-build-a-report-is-about).
That is enough to act on without going and fetching anything, including
checking whether a fix has already landed before work is admitted.

They arrive as a walk through the pile rather than as its worst slice. The
conversation carries a durable position in the order the pile was filed; a turn
is offered what that position has not passed, oldest first, and the position
advances over what was actually shown, so the next turn resumes rather than
starting over. Anything filed at `critical` jumps the walk, because something
already costing somebody has to be read today rather than when the walk reaches
it.

**A critical report does not wait for a turn to come round.** The pull after it
is filed — within a minute on a watching session — the harness wakes the Lead
Product Manager for it as a turn of its own: a firing of her report task out of
its cadence, ahead of anything else her own cadence has due, with the critical
report in the message rather than somewhere in the pile. It holds her
conversation and nobody else's, so other roles' passes are taken beside it; and
where every firing a session takes at once is in flight, a pass that fell due
before the report was filed goes first — a missed pass reported at critical
cannot wake her into the place of the pass it was about. Each critical is
delivered that way once, and the pass records which it carried. From then on the
pass holds her to it: an account that says the pass is complete while any
critical it was shown — in that message, or carried into a turn ahead of the
walk — stands unhandled is refused as complete, naming the reports, and she is
asked for another turn; a pass that spends every turn without handling it is
recorded as partial. A critical is ended the way every report is, by a
handling, and one that has already resolved is handled by saying so. Her own
critical reports are not delivered back to her this way, because she filed them
in the conversation it would go into. It needs a task that wakes her — the one
[working the pile on a cadence](#whether-the-pile-is-draining) is — and a
project with none delivers a critical to her only in the next conversation
somebody opens, as it did before.

The bar was set by the night of 2026-09-27. A program manager's critical,
"Nothing is landing on the protected main", filed at 23:22 Pacific, was shown at
the head of the 03:40 sweep's slice and passed over while the sweep handled
other reports, and waited more than eight hours.

A program manager's warnings and notes have a softer version of the same
guarantee. One that has stood unhandled through two of her passes is named on
the next pass's message under **Overdue reports**, with how many passes it has
stood through, so a report about a whole lane cannot sit behind a pass that
keeps choosing others.

The overdue list previews at most 240 bytes of each message after joining
whitespace. Every cut is declared beside the preview, with the full message's
size in bytes. A role can read that report, or a report cited inside another
report, in the same turn through its existing tracker block:

```yoyodyne-tracker
{"actions":[{"action":"read","report":"report-00000000000000000000000000000001"}]}
```

On a report read, `report` replaces the work item's `id`; the two cannot be
given together. The harness reads the existing report store, records the
request and its result like other reads, and returns the whole message before
the role finishes answering. Messages are limited to 4 KiB when filed, and the
result uses the same 8 KiB bound as an item read: the message is kept whole,
with any cut to its attribution declared. The existing action-count and round
limits still apply. A handled report remains readable, and an identifier the
store does not hold is refused with that reason. Reading changes no report's
handling and no work item's state.

That ordering is the difference between a bound and a bottleneck, and this
project learned it the expensive way. Delivering the worst ten of a worst-first
listing takes the same ten every turn until somebody decides about one of them,
so everything filed behind them is invisible however long it waits: 564 of 1313
reports sat unhandled with the oldest three weeks old, while every turn showed a
full listing and a reviewer's report of a real defect aged in the pile with it.

The bound itself is still a bound — a pile nobody has worked through must not
become the whole of a turn — but it scales with the pile. A turn carries ten
while the pile is shallow and forty while it is deeper than fifty, and either
way it is cut to a fixed number of bytes, so what a turn actually holds is
limited by size rather than by a count. Whatever is not carried is counted, and
the count is of the whole unhandled pile: a role told the pile is five hundred
deep works at it differently from one told it is twelve.

Deciding what becomes of one is a product decision and it is the Lead Product
Manager's: work to admit, a proposal to put to you, a concern to raise, or
nothing at all — a report that asks for nothing is handled by saying so. It
records the decision with a `handle` action, the same bounded, recorded mechanism
it acts on the queue through, and that record is the only thing that takes a
report out of the pile. A report it read and did not handle is not listed again
on that conversation's ordinary turns; it comes back at the start of the
conversation's next recurring pass, and to any new conversation. Each turn's
closing lines count the reports the conversation has not been shown yet apart
from those it was shown and left undecided, and name the second kind, so a
pass is told it has more only when its next turn will carry some. The architect
and the development manager have the action too, but only for the reports
addressed to them by name (see [whom a report is for](#whom-a-report-is-for));
neither of them is shown the pile.

What is recorded is a second file beside the pile rather than a change to it. The
report stays exactly as its author wrote it — that is what makes the pile evidence
rather than a worklist somebody has been editing — and the handling beside it
carries who decided, when, in which conversation, and why. Deciding twice is two
records and the later one is what is read. There is no vocabulary of outcomes:
"admitted as ifd.150", "already fixed", "not worth doing" are the same fact to
everything that reads this, and the reason says which.

The one structure a handling does carry is for a report handled as covered by
work. A report can ask for two things, and a reason naming one covering item
answers for both whether that item covers both or not: on 2026-09-05 a
development manager report asking the docket to consume recorded decisions *and*
closed status was handled as covered by `yoyodyne-ifd.269`, which did the
decisions, and the closed-status half lapsed silently until it surfaced three
weeks later as 125 dead docket entries. So such a handling lists the report's
requests in `requests`, and gives each exactly one answer: `covered_by` names the
item that already covers it, `admitted` names a creation earlier in the same
block that admits it, and `declined` says why nothing is being done. A request
with no answer refuses the whole block, and the refusal quotes the request; so
does a reason that says "covered by" an item with no mapping beside it. An
admission the block asked for that did not happen fails the handling, and the
report stays in the pile. The harness notes on every item that answers a request
which of the report's requests it answers, and records the mapping on the
handling — with each admission by the identifier it was assigned — so the
development manager or a program manager can check later that each covering item
actually covered what it was said to.

One handling is not a closing. A report whose answer is a change only you can
make by hand — a file the harness may not write, a credential, a workspace
setting — is handled with `"needs": "operator"`, `"operator_reason"` naming
which reason on your closed list it is, and a reason saying what you have to
do. The closed list has seven reasons, and the harness accepts no other:

- `fundamental-intent`: a change to what the goals admit or refuse;
- `credential`: a credential or account only a person holds;
- `repository-setting`: a forge or repository setting the harness's token
  cannot change;
- `protected-file`: a file beyond every grant, such as Claude Code's settings
  files or a role definition under `.yoyodyne/roles`;
- `human-gate`: a step the work item reserves for a person;
- `own-hold`: lifting a hold or pause you placed yourself, or, while epic mode
  is on, an act only your epic command makes, such as adding work to an epic you
  named;
- `diverged-history`: saying which history is right when a target branch has
  diverged from the forge.

A handling that names you for anything else is refused, records nothing, and
names the rung to use instead: a report whose remedy is a role's stays that
role's, whatever its severity, and an acknowledgement is not a reason. A
handling under `credential` also says which with `"credential"`:
`{"needs": "secret" or "account", "what": "..."}`, naming the password, token,
key, or account only you hold; one that says nothing is refused, because the
harness cannot tell that from access a role merely lacks. A check that needs
only to read an outside system — a ticket tracker, a service that switches features on and off,
another repository — is never yours: a role could do it with read access, so
the Lead Product Manager handles it with
`"missing_capability": {"role": "...", "system": "..."}` instead, which records
it as a capability the harness lacks, keeps it off your list, and leaves it
with her as a defect to admit. The architect and the development manager may
not record one, because a report they handle is not offered to her; they file a
report addressed to her about it instead. A handling that does name you is [a finding that needs your hand](#a-finding-that-needs-your-hand):
said to you once, directly, and named on `yoyo status` until a later handling of
the same report records the change made. A report whose answer is the
handling role's own decision that only your keyboard can carry out — a
configuration value it decided for `.yoyodyne/config.yaml` — is handled with
`"hand": "operational-configuration"` instead: it is said to you the same way,
but it stays that role's, listed under **A role's decision that needs your hand**
rather than as yours to decide. It is a field the harness reads rather
than a sentence in the reason, because a sentence is what six such reports were
for a month. A report filed at `critical` is the same kind of finding on its
own, until somebody handles it. A report handled as yours counts as handled and
is not offered to any role again. So the Lead Product Manager's turns list every
finding handed to you, each with its identifier, until it is recorded done, and
the architect's and the development manager's turns list the ones that role
recorded itself. Tell her, or the role that recorded it, when the change is
made, and that role handles the same report once more, without `needs`.

For a [repeatedly failing product pass](operations.md#the-supervisors-maintenance-pass),
the handling also requires `person_only` with a closed reason, a specific
target, and the exact physical step. For example:

```json
{"action":"handle","report":"report-id","needs":"operator","reason":"a provider-refused settings file needs changing","person_only":{"reason":"protected-file","target":".claude/settings.json","step":"add the notes-writer hook to .claude/settings.json by hand"}}
```

The reasons `person_only` permits are `credential`, `repository-setting`,
and `protected-file`. Name the credential or login (and give `"credential"`
beside it, as for any handling under that reason), the setting only a person can
change, or the file; a protected file must be a provider-refused settings file
or under `.yoyodyne/roles/`. An ordinary repair or delegated decision has no
person-only reason. The ownership resolver validates this account before
naming the operator, and the report retains the exact step. Handling the
report does not clear a product-pass finding; the affected pass must succeed.

Where the decision is work, the admission can name the report it came from, and
the item then records it. That citation is not bookkeeping: it is what a later
admission citing the same report is checked against, and where one is found
nothing is created and the result names the item that report already produced.
`yoyodyne-ifd.274` and the closed `yoyodyne-ifd.229` were both admitted from one
developer report, the second after the first had landed, and it cost a run that
could not have succeeded — see [the conversation](guides/conversation/the-conversation.md) for what else
a creation is refused for.

That is what `/reports` and `yoyo reports` are showing you when they count the
unhandled ones and print what was decided under the rest, with each mapped
request and what answered it on a line of its own. It is also the honest
limit of it: the harness carries reports to the role that decides, and nothing
here judges whether it decided well.

### A program manager's digest

A [program manager](designs/program-manager.md) files nothing per finding.
Everything one of its passes has to say outside its lane goes to the Lead
Product Manager as **one digest per pass**. It is an ordinary report in the same
pile: it arrives in her walk of the pile beside every other report, and she
decides it with the same `handle` action. What makes it a digest is its fixed
shape, so a run of them reads alike:

- the lane and the pass, which the harness stamps rather than the instance;
- the items the pass admitted in its lane;
- each request outside the lane: the work, the goal it would serve, the
  recommended priority, and why;
- each objection to a new admission: the item and the concern;
- one line for each repeated stop cause the pass counted, naming the report that
  already stands for it, where the pass counted any;
- the instance's open requests from earlier passes, restated by id rather than
  repeated.

The instance writes it as one entry of its report block, with a `digest` in
place of the message:

```text
{"reports":[{"severity":"warning","digest":{"admissions":["yoyodyne-ifd.500"],
 "requests":[{"work":"a check on the build cache","goal":"Run development nearly autonomously.","priority":1,"why":"three runs stopped on it"}],
 "objections":[{"item":"yoyodyne-ifd.501","concern":"it repeats yoyodyne-ifd.480"}],
 "stop_causes":["check-time-limit/bound/checking: 4 stops, report report-…"],
 "open_requests":["report-…"]}}]}
```

The pile shows it as text, so `yoyo reports`, `/reports`, and the walk read it
without knowing it is a digest:

```text
  !  report-… [warning] 2026-09-28T16:00:00Z from the factory-flow (program-manager) (…)
      Digest of the lane "factory-flow", from pass factory-flow#12.
      Admitted in the lane this pass: yoyodyne-ifd.500.
      Requests outside the lane:
      - a check on the build cache — would serve: Run development nearly autonomously.; recommended priority 1; why: three runs stopped on it
      Objections to new admissions:
      - yoyodyne-ifd.501: it repeats yoyodyne-ifd.480
      Repeated stop causes:
      - check-time-limit/bound/checking: 4 stops, report report-…
      Open requests from earlier passes: report-….
```

`yoyo reports --json` carries the shape itself under `digest`.

A digest is filed at `note`, or at `warning` where it carries an objection or a
blocker of the instance's own. It is never `critical`, because something
already costing somebody is a report of its own. A pass with nothing to say
files no digest, and a digest with nothing in it is refused. So is a reply
carrying two, a second digest in a pass that already filed one, a digest from a
turn no pass woke, and a digest that does not hold to the shape. Each list holds
at most 20 entries. A refused digest is not filed; anything else in the same
report block still is. The reason is written on the pass's record, which `yoyo
sweeps` reads, and the instance is told on its next turn.

Only a program manager may file one. A digest in any other role's report block
is refused as that report is collected.

### Whether the pile is draining

Neither the walk nor the bound is worth anything if nobody talks to the Lead Product
Manager, and nothing in the harness talks to it on your behalf unless you have
said it should. **The pile is worked on a cadence only once you configure a
recurring task to do it**, the way the development manager's sweep is
configured; the harness ships the task as a commented example in the file `yoyo
init` writes and enables nothing by itself, because which roles are woken and
how often is a project's judgement rather than a release's.
[Working the report pile on a cadence](configuration.md#working-the-report-pile-on-a-cadence)
is the entry and what it should say. A project that has not added it works the
pile only when somebody opens a conversation with the Lead Product Manager, which for
a pile of hundreds is not often enough — that is the state this project was in
when 564 of 1313 reports were unhandled with the oldest three weeks old.

Once the task is configured, nothing about the turns it takes is special — the
same persona, the same authority, the same `handle` action — and what each pass
decided is on the record twice over, as a handling beside each report and as the
pass's own durable account in `yoyo sweeps`.

**A finding has to leave a trace outside the pass's account.** The account in
`yoyo sweeps` is read by a person; the role never reads it back, and its
conversation is compacted. So a pass of any role that reports findings has to
leave, on the same pass, at least one of four traces: a memory written, its lane
report changed where it keeps one, a report filed, or work admitted. Every sweep
and pass message says so. After each pass the harness reads whether the account
reported findings of the role's own — the forge's open pull requests the harness
lists on a development manager's pass are not hers — and whether any of the four
happened. A pass that found something and left none is recorded as untraced:
`yoyo sweeps` marks it `UNTRACED`, and `--json` carries `untraced` beside the
traces it counted, `saved`, `reports_filed`, and `admitted`. The task's next pass
that takes a turn is told which findings they were, so the role can leave the
trace then, and until that pass the untraced pass is an entry on the attention
line with the role as the one to move, under `Waiting on the development
manager` or whichever role's pass it was. It asks nothing of a person. The
dashboard's [problems section](operations.md#watching-from-a-browser-the-dashboard) shows it as a
broken entry with the role as the one to move.

**The Lead Product Manager's sweep report carries its audit of closed work.**
Her sweep checks the work closed since its last pass against the standing goals
([the operations guide](operations.md#reading-what-the-recurring-tasks-found)
says what it is handed and how it corrects a violation), and its durable report
says what the audit found, item by item. `yoyo sweeps` shows how many closed
items the pass audited, then one line for each — `BROKEN` or `MET`, the item,
and the standing goals it was checked against — with where a broken goal is
broken under it, and the correction admitted for it (`corrected by …`) or that
it is deferred to a later pass because this one had already admitted its three.
`--json` carries the same under `audits` on the pass's account, each with its
`item`, `goals`, `finding`, `detail`, and `correction` or `deferred`. A
correction the audit admitted is also among the pass's `admitted` work, which is
the trace the finding leaves outside the account. A program manager instance
whose lane is a standing goal reports its own audits the same way on its passes,
and those are the audits her sweep is handed rather than repeating.

**A factory stall is reported by the harness itself.** When no work has been
pulled and no recurring pass has succeeded for longer than
`execution.factory_stall_after`, the supervisor files a critical report in the
harness's own voice, naming how long, the last success, and what each pass
failed on; it files it once per stall, and files a note when a pull or a
successful pass ends it. While the stall stands it is an entry on the attention
line with the harness as the one to move. It is read by the supervisor rather
than by any role's pass because the roles that would notice are the ones
failing — see [saying when the factory has
stalled](configuration.md#saying-when-the-factory-has-stalled). The
dashboard's problems section shows it too, as a stalled entry.

Whether it is keeping up, or whether there is no cadence at all, is a question
about a week rather than about a moment, so every listing of the pile leads with
the two numbers that answer it:

```text
reports: 564 of 1313 collected report(s) are unhandled, the oldest filed 22d ago, 3 of them critical
```

Where any unhandled report was filed at `critical`, the line counts them in
place of naming the worst severity, because each one is somebody having to act
and "worst critical" reads the same for one as for five. Every number on it
comes from one derivation, so the terminal and the channel cannot disagree
about them. While any report stands unhandled, `yoyo status` and the dashboard
also show the count for each addressee (described below), whether or not the
pile is draining. Once the oldest undecided report has been waiting more
than a week the pile is named on `yoyo status`'s "needs a human" line as the
Lead Product Manager's, and reports that no pass reads at all are named there
at once (see [a report always reaches a
reader](#a-report-always-reaches-a-reader-and-none-is-lost-to-a-refusal)). That line is what
catches both failures a single reading cannot tell apart: a cadence that has
stopped keeping up, and no cadence configured at all. The queue of proposed
amendments has the same line as a sibling, on the same threshold and for the
same reason — see [working the amendment queue on a
cadence](configuration.md#working-the-amendment-queue-on-a-cadence).

**`yoyo status` counts the unhandled reports for each addressee, and says
which no pass reads.** Whenever any report stands unhandled, it prints one line
under the four, in every project:

```text
reports: 34 unhandled (development manager 27, Lead Product Manager 4, no role named 3); no pass reads them; read them with yoyo reports
```

The total, and the number critical where any is, come from the same count as
the opening line of `yoyo reports`, so the two cannot disagree. A report that
named no role is counted under "no role named" rather than in the Lead Product
Manager's figure, so the figures match what the runs filed. A pass reads an
addressee's reports when an enabled recurring task in the project's
configuration is for the role that handles them; the Lead Product Manager
handles the reports naming no role and the reports for a program manager. Where
no addressee's reports are read the line says "no pass reads them", where only
some are not it names those ("no pass reads those for the Lead Product Manager
or those naming no role"), and where all are read that part is left out. With
nothing unhandled there is no line. `yoyo status --json` carries the count for
each addressee under `standing.reports.addressees`, each with `role` (absent
for no role named), `unhandled`, `critical`, and `read`, and the line itself as
`standing.reports_says`; the dashboard shows the same line and figures in its
section of reports not yet handled ([design](designs/reports-nobody-reads.md)).

### A report always reaches a reader, and none is lost to a refusal

A report is accepted whether or not any pass will read it, and the role it
names is kept as written. Who reads it is worked out from the configuration
each time reports are listed, and nothing about it is written on the report,
so enabling a pass later sends the reports already waiting to it.

- **Where the Lead Product Manager's pass runs**, a report for a role no pass
  reads here is shown to her with the others, with the line `Addressed to the
  development manager, a role no pass reads here, so it is yours to handle as
  you handle a report naming no role.` She handles it as she handles a report
  naming no role.
- **Where no pass runs at all, hers included**, the line of things needing a
  person on `yoyo status` names these reports at once, without waiting for the
  oldest to be a week old:

  ```text
  3 unhandled report(s) that no pass reads here, the Lead Product Manager's included (development manager 2, no role named 1); read them with yoyo reports
  ```

  `--json` marks that entry with `unread_reports`, and each addressee under
  `standing.reports.addressees` with `reaches_no_pass`. The run that filed each
  such report prints it whole when it ends, with its severity and the role it
  is for, and writes the same text into the work item's notes.

A report is refused only for what the harness cannot accept as written: a
message past the 4096-byte limit, a severity not on the list, or a `"for"` that
is not one of the roles above. One entry refused no longer costs the entries
beside it in a developer's or reviewer's block. Each refusal is said in the
run's closing lines, with what was wrong and that what it said is kept, and the
message is copied, cut to 4096 bytes with the cut said, into what the run
prints when it ends and into the work item's notes:

```text
a developer report was refused: for "operator" must be one of [product-manager architect development-manager program-manager]; a report is never addressed to the operator; what it said is kept in this run's summary and in the work item's notes
Reports this run filed that no pass reads here, the Lead Product Manager's included; nobody but a person will read them:
- warning report report-…, for the development manager, which no pass reads here: the test server is left running after the suite
Reports this run gave that were refused, kept here so what they said is not lost:
- refused note report from the developer, for "operator": the temporary folder is refused
```

`yoyo run`, `yoyo review`, and a run reported in a conversation print that
block after the outcome, the reports no pass reads first and the refused
messages after them; `--json` carries them as `unread_reports` and
`refused_reports`. A conversation's own report block is still refused whole
when any entry in it is refused.

## What agents propose changing, and who decides

The canonical documents each belong to one role, and that boundary is enforced
rather than asked for. A role that meets it and has nothing else to say has two
moves left, both bad: build against intent it believes is wrong, or edit the
document anyway. So it has a third — it proposes the change, in one small block
like the report block, and the harness carries it to the role that owns the
document, which decides it, and tells you. The developer carries that block today, being the role that
meets the boundary while implementing against a document; the reviewer says what
is wrong with a change as a finding instead, and the Lead Product Manager stops and
asks you.

```sh
yoyo amendment list                       # what is waiting to be decided
yoyo amendment show <id>                  # one proposal and what became of it
yoyo amendment approve <id> --reason ...  # record the change as authorized
yoyo amendment decline <id> --reason ...  # turn it down, keeping why
```

Who is being asked follows from the document rather than from anything the agent
says: the harness resolves the artifact it names to its kind, and the kind to its
owner. A proposal about a document nobody records is refused, because there is
nobody to decide it, and a proposal from the role that owns the document is
refused too — that role amends it.

**A proposal is never a deferred edit.** It carries what should become true and
why, not replacement prose, and nothing in one ever reaches the document —
approved or not. Approving records that the owner's authority came down in
favour of the change; the change is then made by the owner, in the document, in
a revision recorded under that role. That is what keeps this from becoming the
slow path by which a downstream role redefines upstream intent: the only thing a
proposal can produce on its own is a decision.

Like a report, it costs the run nothing. The run integrates exactly as it would
have, and a proposal the harness cannot read or cannot keep is named on the
outcome rather than failing the attempt it arrived with. It is durable in the
same place and for the same reason: the run that argued the design was wrong is
long finished before anybody decides what to do about it. A developer that makes
the same argument again on a repair attempt raises one proposal rather than one
per attempt.

That naming reaches the agent as well as you **when the same role is invoked
again on the same run**, and reaches you alone when it is not. A refusal used to
reach you alone in every case, which is how a developer whose proposal named a
document nobody records went on to write into a checked-in file that it had
raised one — a false claim durable in prose, which only `yoyo amendment list`
disproved. So the refusal is carried on the run's own state, tagged with the role
that proposed it, and that role's next invocation on the run — a repair attempt,
a continuation triage granted, the re-ask an interim reply earns — opens with it
in the harness's own words: nothing was recorded, nobody was asked, do not
describe it as raised, take the claim back out of anything already written, and
propose it again if it is still worth proposing. That role's next reply spends
it, so a refusal is carried once and no further, and it is never shown to a role
that did not earn it. The developer carries the block today, so the developer is
the role this runs for; the tagging is what keeps it correct when another role
gets the block.

The condition matters because the ordinary run fails it: a developer invoked
once, whose only reply carried the refused block, is asked nothing afterwards and
is never told. The harness cannot read the block before the reply that carries
it, and there is no later invocation to open with the refusal. What covers that
run is the contract rather than the carry-back — every developer is told in
advance that writing the block is not the proposal being recorded, that the
harness can only answer after the reply, and that nothing it writes may therefore
claim a proposal has been raised. The carry-back repairs a claim the contract did
not stop; the contract is what stops it where nothing can carry anything back.

**What could not be kept is on the run's record, not only on the outcome.** A
proposal the harness could not read or record, and a report it could not read or
collect, are each written onto the run's state in the harness's own words —
`amendment_problem` and `report_problem`, the same two fields the outcome carries
— and `yoyo status <beads-id>` prints them under the run as `proposal not kept:`
and `report not kept:`. They were for a long time on the outcome alone, which
`yoyo run` prints once and which is gone with the process, so a refused proposal
and one made on a run that died before it reported both read afterwards as a
proposal never made; one run's three lost proposals went unnoticed for four runs
on exactly that account. The carried refusal above is spent by the developer's
next reply and this is not: it is what an auditor reads once the run is over.

The owner hears it where it works, and decides it there. Proposals against the
product home are carried into the Lead Product Manager's conversation and
proposals against the designs, the specifications, and the decision records into
the architect's, and each decides the ones against its own documents with its
`amendment` action — approve or decline, with the reason — recorded on the
proposal under its own authority and said to you afterwards, in the thread of
the work that raised it. What is yours is a change of fundamental intent: a
proposal against the brief or the goals that does not say it is
consistent with their intent, which the Lead Product Manager argues and you
decide. `yoyo amendment` records your decisions, and decides any other proposal
nobody has decided yet when you want to override the owner — the same override
path `yoyo invariant` takes — and the record says you exercised the owner's
authority rather than that the owner answered.

## Reporting into Slack

Everything above needs you at the terminal, which is the wrong requirement for
work that runs while you are not. `yoyo slack` is the same account of the work in
a Slack workspace: one thread per work item, one message per milestone, and every
report an agent filed beside the item it was filed on. The backlog moving is a
milestone too — work admitted with the goal it serves, decomposed, attributed, or
reordered — so the queue changing is as visible as the runs it feeds. What the
top of the channel carries out of all that is what is important or needs you, and
nothing else; the rest is in the threads and in the durable records, and
[`docs/slack/setup.md`](slack/setup.md#what-it-posts) says which is which. Each
role speaks under its own name and in its own voice, and what no persona did — a
promotion, a merge, your own holds — arrives from the harness itself. It is a process you
start and leave running, and it needs your project to have opted in:

```yaml
# .yoyodyne/config.yaml
slack:
  enabled: true
  channel: C0123456789
```

```sh
export SLACK_BOT_TOKEN=xoxb-...   # this process's environment, and nowhere else
export SLACK_APP_TOKEN=xapp-...
./bin/yoyo slack                  # or --once to make a single pass and exit
```

That is the shape of it, and it is not the shape to leave running. Tokens
exported into a shell are inherited by everything started from it — the agents
the harness starts excepted, since every run's environment is built from an
allowlist rather than inherited — and on a machine running more than one
harness the sink you start second reads whichever pair that shell happened to
have: it connects, authenticates, and posts this project's work into another
project's channel. So the supported arrangement is a
launcher that reads **this project's own** secrets, stored under names that carry
the product, into exactly one process:

```sh
SLACK_BOT_TOKEN="$(security find-generic-password -s yoyo-slack-bot.<product id> -a yoyo -w)" \
SLACK_APP_TOKEN="$(security find-generic-password -s yoyo-slack-app.<product id> -a yoyo -w)" \
YOYO_SLACK_SECRET_NAMESPACE=<product id> \
exec yoyo slack
```

`YOYO_SLACK_SECRET_NAMESPACE` is not read as a credential and is not one: it is
how the sink records whose secrets it was launched with, so
[`yoyo doctor`](operations.md#checking-the-installation) can tell a sink that is merely
running from one that is running for this project. Leave it out and the sink
still works; what is lost is anything being able to notice when it is wrong.

On macOS, `yoyo slack ensure` is that launcher done by the harness: it starts a
sink only if nothing is reporting for this product, reading this product's own
keychain items into that one process. It is safe to run on a schedule — an
unattended pass every few minutes meets a running sink and does nothing — and it
is safe on a machine running several harnesses, because whether a sink is
running is asked of this product's lease rather than of the process table, where
one project's `yoyo slack` answers for every project's. With the Slack service
enabled in the [`services`](configuration.md#services) section, the product's
supervisor makes that same start for you:
[`yoyo start`](operations.md#starting-the-product-and-stopping-it) starts the
sink with the rest of the product and starts it again whenever it dies, within
the supervisor's bounds, so the timer is no longer yours.
[`docs/slack/setup.md`](slack/setup.md#6-start-the-sink) has the rest of it.

**What each severity means in the channel.** `critical` is what reaches you
wherever you are, so it is kept for what is yours to act on or already costing
somebody: a line stopped for hours, the provider holding every role, a stoppage
whose cause only a person can fix on the machine — a target branch that diverged
from the remote's, a credential the remote refused, a primary checkout carrying
state the harness does not own. `warning` is a real risk or a real decision that
belongs to one of the roles: a stoppage the work caused — findings nobody
repaired, a check that kept failing, paths the item never granted — is the
development manager's, and is said as one at the top of the channel. `note` is
the ordinary course of things: a stoppage the environment caused and a role or
the harness moves next — a lost race for the target, a replay the harness's
budget killed, a tracker read that timed out, a usage window — is said as a note
in the item's thread, because nothing was judged and nobody but that role has
anything to do. A stoppage's next mover is the read model's, the one the
docket, the pull's hold, and `yoyo status` read, and its `Next:` clause names
the same move they do. A cause only a person clears does not change that
mover — the harness's resume or the development manager's decision still
follows — and it is what makes the message `critical`, because neither can
happen until somebody has cleared it. It used to be `critical` for every
stoppage whoever decided it; on 2026-09-25 that paged the operator for an
approved change that lost its race for main twice and waited on the development
manager to re-run it.

**The top of the channel reads as a status board.** Each thread's opening message
carries one reaction saying what that item is doing now — working, with the
reviewer, blocked, or landed — replaced as the record moves and taken off when it
stops being true. So which threads need you is answerable by scanning the channel
rather than by opening them. Those four are the whole vocabulary: a status is
about the item where a severity is about one message, and the two never share a
symbol. It needs the `reactions:write` scope the checked-in manifest asks for, and
a workspace that refuses it costs the board and not one message.

One message there is a state rather than an event, and it is the one an overnight
asked for. A line that is **choosing nothing while work is ready** — intake held,
everything held, a target branch the harness will not catch up to the remote's,
the watch session unable to start work, the watch session idle, or no session running — says so again
every `--heartbeat`, an hour by default, naming what stopped it, how long that has
been true, how much ready work is behind it, and how many promotions are waiting
on the forge to publish them. That count is what a developer
run could actually be started for rather than everything the tracker calls ready:
the tracker's readiness is about dependencies alone, so its answer includes work
marked for a conversation and work the Lead Product Manager parked, neither of which
any pull will ever take. Counting those sent an operator three times to a line
that had not stopped. Everything else is a
transition and is said once, which is right for a thread and wrong for a night:
"intake is held" posted at 00:02 is ten hours stale by the time anybody reads it,
and the silence after it is indistinguishable from a healthy queue or a dead sink.
A session unable to start work repeats the cause recorded by the watch, such as
`runs cannot start: uncommitted changes in the primary checkout (<file>); commit or stash to release`.
That names the refusing file and what clears it, rather than describing the
session as idle over an empty queue.

It stops the moment the state clears, says nothing while a run is in flight, and
stays completely silent on an idle line with nothing a run could take and nothing
waiting on the forge — silence has to keep
meaning nothing to do, which is what makes the times it does not worth reading.

A [diverged target](operations.md#unwedging-a-target-branch-that-diverged-from-the-forge)
is said louder than the rest: at `warning`, tagged to the operators every time,
with the recovery steps named as the operator's move. It is the one of these
nothing but a person ends, and the only thing that said it before was the
`critical` blocker on the one item whose promotion first met it.

The provider's usage window is deliberately not one of the states it repeats. It
has its own message below, which opens with the cause rather than saying it after
the fact that choosing stopped, and two messages about one silence — one of them
wording it the way the operator asked not to be told — is worse than one.

The promotions are counted for the sake of the one message a reader cannot afford
to miss. A **merge the forge will not make** — refused while the run watched
because the remote target moved under it, or dropped after the forge had queued
it — is recorded as it happens and said as a `warning` in that item's thread, and
like every other crossing it is said once. Nothing else would ever mention it
again: the change is promoted, the item reads as landed, and the pull request
waits on somebody who does not know it is theirs. So the count of promotions the
forge has not published rides with the hourly line while any of them stands, and
it is why a line with nothing at all ready still says something.

Under that sentence it carries [the four lines](operations.md#where-the-harness-stands-the-four-lines)
— Running, Working, Not startable, Needs a human, with the fourth line's head
for each other mover under it, such as `Waiting on the development manager (30)` —
from the same derivation `yoyo status` prints them from, so the channel and the terminal answer one
question one way. It carries them counted rather than listed: nobody asked for
this message, it arrives again every hour the state stands, and an enumerated
queue under every line is a screen of detail in front of the one sentence that
says the line has stopped. The entries are what `yoyo status` prints for somebody
who typed it, and what @-mentioning the app is answered with — both of those are
asks.

Under the four lines it counts the [program managers that are
stale](operations.md#where-the-harness-stands-the-four-lines) — `Program managers
stale: 1 of 2 (factory-pgm)` — where any is. That count rides on this message
and on nothing else: a stale instance is something you review when you choose,
so it never causes a message of its own.

Before this the message said that choosing had stopped and
nothing whatever about what the machine was doing instead, which is exactly what
somebody woken by it at three in the morning then had to reconstruct. A sink
assembled without a way to read them says so in the message rather than leaving
them out: a message that simply lacked the lines is indistinguishable from a
harness with nothing in any of them.

Beside it is the **session's own age**, which is the same shape of message about
the opposite situation. A `yoyo work --watch` session runs whatever binary it was
started with, so a fix that lands after it started is not in it until that build
is installed over it — and nothing else says so, because the session goes on
choosing work and the runs it starts go on looking ordinary. What it actually
produces is rounds spent against defects that were fixed on the main line hours
earlier, which reads as agents failing rather than as a process running an old
build. So the session records the revision it was built from, and the sink
counts how far the main line has moved past it in **landings that change the
build**: landings on the main line, each counted once however many commits it
carries, and only those touching what the supervisor rebuilds for (`cmd`,
`internal`, `go.mod`, `go.sum`). Commits are not counted, and neither are
landings of documents, which build nothing and move no part.

Being behind is usually by design, and then nothing is said. The supervisor
builds and installs each such landing by itself, and
[the session moves onto the installed build itself](work.md#letting-the-harness-choose-the-work),
between the runs it is carrying, within 15 minutes of falling behind or past
the time limit of a merge queue check it waits out. So the sink reads the
supervisor's record beside the count, and is silent while the session runs the
installed build (the next one being made, if any), and while it moves onto a
newer installed build within that limit. It says something, every `--heartbeat` while it
stands, only where something has stopped:

- a landing that changes the build has stood unbuilt and uninstalled for twenty
  minutes, past the time a build takes: a warning that the main line's build is
  failing, or that the checkout holds uncommitted changes to what gets built,
  which the supervisor will not build over;
- the move is past its limit: a note while what holds it is named on the
  supervisor's record, or the supervisor is about to restart the session, and
  a warning once the limit is twenty minutes past with nothing named;
- no supervisor is running, so nothing builds or installs a landing: a note,
  and a warning from six landings behind.

Who moves each is [the ownership registry's](designs/ownership-and-the-operator.md)
answer, and the message ends on it. None of these is on the operator's closed
list, so none is sent to the operators directly or tagged to them: a stuck move
and a failing build are the development manager's, a move the supervisor is
about to make and a missing supervisor are the harness's, and uncommitted
changes in the checkout, which only whoever made them should commit or set
aside, are the Lead Product Manager's to classify. Unlike the waiting line it is
said the first time it is seen rather than armed silently — nothing else said it
as it happened. It is silent on a session running what is deployed, and on one
whose binary recorded no revision at all, which is a comparison nobody can make
rather than a session that is current.

Two records answer which build that is, and they are asked in that order. The
watch log is the direct one: that process is the resident, and it stamps what it
was started with on every transition it writes. Where no live session names one,
the **runs still in flight** do — a run's record pins the harness that reserved
it, so a resident whose own log predates the stamping is still visible through the
work it is dispatching, and so is a dispatcher that is not a watch session at all.
Neither is inferred from anything else: both are stamps the process wrote about
itself.

A live session's stamp settles it outright, and the runs are consulted only where
no live session carries one — including where a run in flight was reserved by a
different binary and started later. That is a precedence rather than a contest of
which record is newer, because a live watch session is the resident by definition
while a run reserved by some other binary is usually an operator's `yoyo run` or a
triage carry-out: a process that has already ended or is about to, whose build is
not the one that will go on choosing work. Within each source the most recent is
taken — the newest live session that recorded a build, and the latest-started run
still in flight. A run that has ended says which build made it and is no longer
evidence about what is running now.

**It is a self-hosting line, and it says so rather than assuming it.** The
revision is the one the `yoyo` binary was built from, and the repository it is
counted against is the product's — the same one the tracker and the worktrees use.
Those are one history only where the product under management is the harness's own
source, which is how Yoyodyne develops itself and is not true of any other
product. Nothing asserts it: the sink asks the repository whether it holds that
revision before it counts anything, and where it does not there is no number to
say, so the channel hears nothing and the sink's log says why once per build. A
count taken from an unrelated history would be a number an operator would act on,
which is worse than the silence. Measuring a resident against a harness repository
that is not the product's would need that repository named in configuration, and
nothing names it today.

A sink given no way to read the supervisor's record says the state by the count
alone: a note, and a warning from six landings behind, in the channel only.

The third of these states is the one the other two structurally cannot see: **the
harness having stopped doing anything at all**. Everything above is read from
something a process wrote down about itself — a hold somebody placed, a session
saying it is idle, a build a session stamped — which works exactly as long as
that process is alive to write it. On 2026-09-01 a watch session died on a
transient tracker read at 06:05 and wrote nothing further: no stop, no idle poll,
no run, no hold. For seven and a half hours every surface here was correct and
silent, and the operator found it by noticing.

So something reads the absence. When nothing has started for ten minutes, the
tracker reports work ready, and no hold, no full machine, no still-moving run and
no provider usage window accounts for it, that is a stall: it is recorded durably
against the product, and each one is sent as a direct message to every person the
project granted direct-work and tagged to them by member id in the channel — and
sent again, louder, for as long as it stands. What it says is how long nothing
has happened, how much was waiting, the four lines, and — the fact that decides
what to do about it — what the thing that chooses work last said before it went
silent, because a session whose last word was `stopped` wants starting and one
still claiming to be watching wants killing first.

"Nothing has started" is measured from the last moment anything held a
developer slot: the later of the last run start and the last run end. The
message's "for one hour" counts from that moment. A batch of runs ending a few
seconds before the pull that refills the slots is therefore not a stall. Until
yoyodyne-ifd.428.19 the measure was the last start alone, and the watch read a
stall in exactly that gap every time a batch of long runs ended. On 2026-09-24
the last twenty alarms were all that false alarm. A line whose slots stay free
for the whole threshold is still one. An end the harness wrote while settling a
run whose process was already gone is not counted: that run held its slot only
until its record last moved.

Ready work also has to have waited that long. The tracker keeps no time for an
item becoming ready — one waiting on another becomes ready the moment that one
closes — so the wait is dated from the scheduler's own records on the watch
log: when the newest running session began its current stretch of leaving a
slot empty beside ready work, or when that session started where it has no
such stretch standing. The watching session's own reading, taken before each
pull, also dates it no earlier than its previous pull, which left nothing
waiting. The stall is counted from the later of that moment and the last held
slot. Work that became ready a minute after an idle night has
waited a minute, and a scheduler that restarts just after work became ready is
not a stall at its first reading.
[The operations guide](operations.md#when-nothing-happened-at-all) has the rest.

**The sink says it and does not notice it.** What notices is the harness's own
loop — [`yoyo work --watch`](work.md#letting-the-harness-choose-the-work), on
every pull and at most once per `--stall-after` — and
[`yoyo reconcile`](operations.md#recovering-interrupted-runs), which takes the
same reading on every sweep for the case the loop cannot see: itself being dead.
The product's supervisor runs that sweep on its
[maintenance pass](operations.md#the-supervisors-maintenance-pass), every
`services.maintenance.every`; scheduling `yoyo reconcile` yourself is needed
only where that part is off or no supervisor is running.
Both take the threshold under that name. That division is `yoyodyne-ifd.295` and
it exists because everything on this page is opt-in: reporting is an observation
and never a gate, so while the sink was the only thing taking this reading, a
product that never started one recorded no stalls at all and its
[`yoyo status` history](operations.md#when-nothing-happened-at-all) was
permanently empty — the instrument that exists so silence is impossible, absent
for exactly the installations least able to notice. The sink says where the
reading is taken every time it starts, so an installation that had it cannot lose
it quietly. `yoyo slack --stall-after` is still accepted so a launcher passing it
starts a sink, and it decides nothing; the sink says that too.

**Ten minutes is a default.** It used to be half an hour, and half an hour was
not what it cost: the tracker read this turns on was taken once an hour, so the
number an operator could set was not the number that decided when they were told,
and a harness that stopped could be quiet for ninety minutes before anybody
heard. That is what happened on 2026-09-05, and what the operator said about it
is that their bar is minutes rather than an hour. A watching session holds to that
number exactly, because it takes the reading itself as it polls. Where the
session is the thing that died, what decides the latency is the number and how
often the sweep runs — a sweep every half hour makes a ten-minute threshold mean
half an hour — which is why the two want setting together. Every legitimate
reason for a quiet line is named and read first,
which is what makes a margin measured in minutes safe: the two switches, a run in
flight and still moving, a product nobody watches, and the provider's own usage
window.

**It is deliberately not a model-based watcher, and nothing on this path may
become one.** Every watcher the harness has that asks a model something — the
development manager's sweep, any role turn — pauses with the provider's usage
window, so a watchdog built on one goes to sleep at exactly the moment the thing
it watches goes quiet. Both halves are plain Go reading durable files, and
neither makes a provider call directly or transitively. The other half of that
boundary is that noticing is all either of them does: restarting whatever died
belongs to the session's own exit and to the supervisor that starts it.

A run in flight quiets it only while that run is still moving, which is what
keeps a killed one from silencing it: a run whose process is gone leaves a record
saying it is in flight until `yoyo reconcile` settles it, and that is the crash
this exists to catch. A working run stamps every provider event onto its own
record, so a record that has not moved for an hour is what separates the two.

The provider's usage window quiets it too, and says so rather than only going
quiet. A run that comes back parked on an exhausted limit hands the watch session
the time the provider named, the session records that on entering the window —
one entry, not one per poll, since a run of unchanged polls is one account — and
the sink says one note in the channel instead of the alarm, at note severity and
to nobody's phone. The note opens with the cause and nothing else:

> Paused on the provider's usage limit until 2026-09-05 06:43 PDT. Nothing has been chosen on
> this product for 30 minutes; nothing has stopped and nothing is waiting on
> anybody, and the harness asks again when the window lifts.

That opening is the operator's own acceptance rather than a house style: when the
system is paused on a provider usage window, the cause is the first words of any
message that reaches them. It was bought the same way the rest of this was: on
2026-09-05 ninety minutes of a window read as a machine that had quietly stopped,
and somebody was paged for the provider behaving normally, with the cause left to
archaeology. It quiets the alarm
only until the time the provider named, for the reason a run's record does: a
session still choosing nothing after its own window lifted is a session that has
stopped working. A window the provider named no time for — the monthly overage
allowance reports that way — is bounded by the hour a session's last word stands
as evidence instead, which is the same hour a run's own record gets and
deliberately not the alarm bar: a session that died inside an untimed wait must
not go on accounting for every hour after it. `yoyo status` opens with the same
sentence while the window
stands, above [the summary](operations.md#where-things-stand-in-five-answers-the-summary)
and [the four lines](operations.md#where-the-harness-stands-the-four-lines).

**It gets louder as it stands, not quieter.** It used to be said once per stall
and then nothing while the stall stood, on the reasoning that a stopped machine
is either acted on or it is not. On 2026-09-07 it was not: the alarm fired at
02:48Z, said nothing more by design, and a line fully stopped for over four
hours had produced one message, four hours old, by the time anybody read it. The
operator's direction inverted the design — a line that is completely stopped is
the most serious thing the harness can report — so the message is **said again
every `--heartbeat` while the stall stands**, to the operators directly and
tagged to them by member id every time; it is a **`warning` while the stall is
young and `critical` once nothing has started for two hours** — two heartbeats,
so the warning is said and said once more before it is raised — and each
repetition re-reads the cause and who it is waiting on, so a louder message is also a
more current one. Four silent hours replayed produce a rising sequence rather
than one message:

> :warning: Warning — Nothing at all has started on this product for 10 minutes …
> :warning: Warning — Nothing at all has started on this product for one hour …
> :rotating_light: Critical — Nothing at all has started on this product for 2 hours …
> :rotating_light: Critical — Nothing at all has started on this product for 3 hours …

The age is the stall's rather than the sink's, so a stall a sink first sees hours
old is critical from its first word, and a restarted sink over a standing stall
says it again rather than reading it past as history: the stall is the present
state of the line, and a sink silent over it would be silent over the one thing
it exists to say. A session and a sweep both reading the same standing stall
still open nothing, because one stall at a time is the record's rule. Each
reading checks for an open stall and records one under a single lock shared
across processes, so the two readers cannot both open a stall at the same
moment. The tracker
behind it is asked once per reading and only where nothing else already accounts
for the quiet — once per `--stall-after` in a watching session, once per sweep in
`yoyo reconcile` — so an idle product spawns no `bd` storm; the waiting line above
keeps its own hourly read and this surface spends none of its own on stalls. When
it clears the record closes, saying what accounted for it, and the channel hears
nothing — what cleared it said so itself, as the run that started. The whole history is
read back afterwards by
[`yoyo status`](operations.md#when-nothing-happened-at-all), which is the only
place it exists: a stall leaves no other trace, because the process that would
have left one is the process a stall means has died.

The brake's hold is the same shape one layer over, and is said the same way.
A hold [the brake placed](operations.md#pausing-everything-and-resuming-it) asks a
person for nothing while the development manager is deciding about it or a
probe is running under it, and the hourly line says so at note severity, naming
her move and where the summons-and-probe loop stands — which cycle it is, and
at what cycle the harness stops asking — so a note repeated through a night
says how much longer the loop goes on. Once it has left that loop — she
escalated it, the harness escalated it at that bound, or it was written before
the brake summoned anybody, which is the hold that stood for two hours on
2026-09-19 with a free slot idle — the hourly line gets louder as it stands: **a
`warning` while it is young, and `critical` once it has stood two hours**,
until intake is released. It names the owner the ownership registry gives the
hold — the Lead Product Manager for an escalated hold, the development manager
for one written before the brake kept a record of its own — and it is tagged to
the operators only where the registry names him, which for a brake hold it never
does: the brake summons the development manager to decide, never the operator,
and the operator is told of an escalation once, by the message below. The
operator's own intake hold is a state they chose to sit with and stays the
hourly note it was.

### A brake hold the harness escalates

The one message about a brake hold the operators are told of directly. On a
machine that stays broken the brake's loop goes round — each blocked probe
summons her again and restarts the cooldown — and nothing about it got louder
unless she escalated it. After
[`execution.brake_escalation_cycles`](configuration.md#watching-instead-of-draining)
of those cycles with no escalation of hers, the harness escalates the hold
itself. An escalated hold is the Lead Product Manager's to decide, never the
operator's — the ownership registry's rule for the hold, under the operating
rule that the brake never summons him — and the operators are told and may
release it. The harness says so **once, the moment the record shows it, sent to
them directly and tagged to them by member id**, at `warning` severity:

> :warning: Warning — The brake's hold on intake is escalated to the Lead
> Product Manager by the harness, and you are told: the harness's own brake
> placed it after 3 run(s) blocked in a row with nothing landing between them,
> which is the configured brake at 3, and the harness escalated it to the Lead
> Product Manager after 4 summons-and-probe cycles with the development manager
> not escalating it (the last probe run, of yoyodyne-ifd.405 (Every yoyo verb
> runs from inside a harness-managed worktree), blocked: the checks failed on
> main), and the operator is told, so it stays held until somebody releases it.
> Next: the Lead Product Manager's — the harness has stopped probing, and she
> decides whether intake reopens; you may release it, and nothing new is chosen
> until `yoyo release` lifts it.

It is never said again on a later pass: the hourly line above carries the hold
from there, in the channel, and the release says the hold lifted. `yoyo status`
reads the same record and names the hold once, under "Waiting on the Lead
Product Manager", by the harness's escalation.

This and the development manager's escalation are one message, not two. A
brake hold is said to the operators as escalated once, whichever of the two
escalated it first: her escalating a hold the harness already escalated, the
harness reaching its bound on a hold she escalated, and her deciding to
escalate it a second time all say nothing more. Her escalation is said in the
hold's own account of who decided it rather than in the words above, and where
both stand, `yoyo status` names her escalation. A hold the channel first sees
already escalated is said once, by
[the trip's own message](#a-finding-that-needs-your-hand), which already names
the Lead Product Manager as the one to move.

### The provider holding every role

The window above is a session's own account of a limit it met, and it is only
written when the session choosing work is the thing refused. Between
2026-09-08 and 09-13 it was not: the session was idle over items waiting on a
decision, the role that would have decided was refused twenty times a day, all
five agents were on the one model being refused, and no agent named an
alternate. Each of the 134 refusals was said once in the channel as itself, at
warning severity, and nothing said what they added up to. The operator heard
five days later, from their assistant.

So the sink reads the refusals against the configuration and says the sum. The
refusals are in two records, and it reads both: the usage-limit log, which holds
every refusal met outside a run — a conversation turn, an exchange, a side
thread, a standalone review — and the runs' own records, where a run parked on
a limit writes its deadline and nothing in the log says so. A product with no
recurring task and no open conversation, whose developer runs are all asleep on
the reset, is held exactly as September was, and the log alone would never say
it. When the refusals the provider has not said lifts yet cover the model every
agent's turn ends on — its alternate where it names one, its own model
otherwise — and at least one of them stopped a turn or parked a run rather than
being served through, that is **the provider holding every role**, and it is
said as a state:

> Every role is paused on the provider's usage limit until
> 2026-09-12 20:00 PDT: all 5 agents run on opus and none names an alternate,
> so nothing fails over; 134 turns refused since 2026-09-08 00:38 PDT. Nothing
> has moved on this product for 26 hours: every turn every role would take asks
> a model the provider is refusing, and nothing any of them may fail over to is
> being served either. The window lifts on the provider's clock; failover on
> the agents is what would move the work before it does.
>
> Next: the harness's — the window lifts on the provider's clock, and enabling
> failover on the agents is what would move the work onto another model before
> it does.

It is shaped the opposite way from the window on purpose. The window is the
provider's ordinary behaviour, said once as a note and to nobody's phone. This
is every role stopped at once, so it **reaches the operators directly the first
time it is seen** — the first pass after the window closes, minutes rather than
days — so they are told, and may turn failover on, and is **said again in the
channel every heartbeat it stands**, at warning severity while it is young.
Once it has stood for six hours — the longest a run itself will wait out a
limit, which is where `execution.usage_limit_max_pause` ships — it is said as
**critical**, because a hold that has outlasted every timer is one getting
quieter as it stands would hide. The repetitions stay in the channel: the
ownership registry gives this hold to the harness, which resumes the roles when
the limit resets, so the sink takes a repetition to the operators directly only
where the registry names the operator as its owner, and today it never does. The stall alarm above escalates the same way on a
shorter bar; this is the capacity half, and a line stopped on a known reset is
a different message from a line stopped for reasons nobody can name.

The hold is marked by the reset the provider named, so the same window is one
thing to say and a later one is another; the sweep adding a refusal an hour, or
a parked run probing every half hour, does not restart the clock. It lifts at
the reset — or, for a refusal the provider named no reset for, after
`execution.usage_limit_unknown_reset_pause` with nothing recorded since, which
is the same reading failover takes of the same log — and nothing is said about
that: the turn that is served says it. It lifts sooner on evidence: a turn or
a run the provider served on the same account and model after a refusal was
recorded reads that refusal as lifted, whatever reset it quoted, and a
refusal of a conversation its role has since replaced holds nobody — the
same reading [`yoyo status`](operations.md#where-the-harness-stands-the-four-lines)
and the dashboard take, so the channel never says a hold the terminal has
cleared. A parked run is read on the same rule:
it stands until the reset it is parked on where the provider named that reset,
and for the probe interval from when it parked where the deadline it recorded
is the harness's own next probe, which is never said as a time the provider
named. The hold's age, which is what decides when it becomes critical, runs
from the earliest standing refusal — for a run, from when it parked rather
than from its latest probe, which its record keeps for exactly this reason.
The sentence counts the two records as what they are: turns the log refused,
and runs parked on the limit, a run being one refusal however many probes it
has made. A refusal that names no model, which is every one written before the
model was recorded, counts only where every agent asks for the same thing, and
then only as a refusal of the model they ask for first — never of an
alternate, which is asked only after that model has refused and which a record
naming no model cannot have asked. On a project whose agents differ it cannot
be attributed, and a hold invented over it would send somebody to look at
roles that are being served; on a project that enabled failover after such
refusals were written, the unexpired ones hold nobody while the alternate is
being served, rather than reading as the provider refusing both. A run's park
records the model it was refused on; one recorded before it did is read as a
refusal of the developer's model where the run was developing, which its record
carries already, and as unnamed otherwise. Failover working is the
opposite of a hold: a window that closed and was served through by an
alternate stopped nothing, however many times it is recorded. The condition
that makes a hold possible at all — every agent on one model with nothing to
fail over to — is what [`yoyo doctor`](operations.md#checking-the-installation)
names under `failover` before any window closes.

### A provider nobody can reach

The two states above have a reset. This one has none. From 2026-09-17 18:17
local the Claude Code login on the operator's machine had expired: every
dispatch was refused, every recurring pass recorded 0 turns, the runs already
going spent their relaunch budgets and blocked, and the intake brake tripped
over three of them — which was the one thing that did reach the channel, and it
prescribed `yoyo release`, which lifts nothing here. The operator learned what
had happened by asking, three days later.

So the sink reads the product's own record of the provider answering nobody —
written by whatever met it refusing, a dispatch, a run, a review, or a
conversation turn, and cleared by the first thing it serves again — and says it
**the moment it is seen, in the channel**. Whether the operators are told as
well is the ownership registry's answer for the outage, not the sink's. A
lapsed login is theirs — it is nobody else's to renew, and it stops every
role — so it is **tagged to the operators by member id and sent to each of
them as a direct message**: a channel somebody chooses to look at is not
enough, and the direct message is what reaches them within minutes rather than
after the stall alarm's hours. The message names the provider, the account,
and, for a lapsed login, the exact command that logs that account in again —
the command `yoyo doctor` prints for it, read from the same attention entry
`yoyo status` and the dashboard show first.

> @operator The provider is not authenticated; the operator must log in: every
> role is waiting on it, and the harness asks again on its own until it
> answers; 3 turns refused since 2026-09-17 08:17 PDT (claude-code, account
> default). Every run in flight is waiting on it with its claim, its branch,
> and its worktree kept, no relaunch or repair attempt is being spent, and the
> intake brake is not tripping on it. The harness asks again on its own;
> nothing to release, nothing to restart.
>
> Next: the operator's — log in to the provider by running `claude auth login`
> on the machine the harness runs on; the harness resumes on its own once it
> answers, and nothing is released or restarted.

The other cause reads *The provider cannot be reached*. It is nobody's to act
on — the network coming back ends it — so it is said once in the channel,
naming nobody as the owner, untagged and with no direct message, and the
dashboard and `yoyo status` list it under "Waiting on nobody's move" while it
stands. A lapsed login is **sent to the operators directly again at most once
an hour** while it stands, without tagging the channel a second time: often enough that an operator who missed the first is
reached before morning, and no more often, because a message repeated every
pass is a reason to mute the app. The four lines carry it as their banner in
between, and the stall alarm does not fire over it. When the provider answers
again a short note says so in the channel, and, after a lapsed login, the
operators are told **once more, directly**, because they were told the line
had stopped and are owed being told it carried on by itself:

> The provider is answering again after 3 days: a provider that is not
> authenticated; the operator must log in. Every run that was waiting has
> resumed where it stopped, and the queue is being pulled from again. Nothing
> was released and nothing was restarted.

What the wait does to the runs, the scheduler, the brake, and the recurring
tasks is in [operations](operations.md#waiting-out-a-provider-nobody-can-reach).

### A recurring task failing before its first turn

A provider nobody can reach ends when it answers. This does not end by waiting.
From 06:39Z on 2026-09-26 every development manager sweep was refused before its
first turn — the harness held the message it had composed for the pass to the
bound on what a person may type — six times in a row, and every triage decision
the sweeps would have made waited a day. Nothing reached the channel; the only
account was a line per firing in the sweep log.

So a recurring task whose firings fail before their first turn twice in a row —
a message the harness refused, a conversation that would not open, a turn that
would not assemble — is said here from the same derivation `yoyo status` lists
it from, [on the attention line](operations.md#reading-what-the-recurring-tasks-found):
**once as a `warning`** when it becomes an entry, and **once more as
`critical`**, sent to the operators directly as well, once it has stood two
hours. It is not repeated beyond that, since the attention line carries it
while it stands. The first firing that takes a turn ends these pre-turn messages,
and a later run of failures is said as a new one. After three failed executions,
the [product pass finding](operations.md#the-supervisors-maintenance-pass) also
reaches the factory-flow program manager and remains until the pass next
carries out its work, finished or with more waiting.

> The recurring task development-manager-sweep has failed before its first turn
> 2 times in a row since 2026-09-26T06:39:00Z: the harness refused the message
> it composed for the pass; latest: scheduled pass's message is 47768 bytes,
> limit is 32768 … Each of those is a failed firing rather than a partial pass:
> nothing was asked of the role and nothing was spent, and the next firing meets
> the same refusal until its cause is fixed. It has stood for 1h0m.
>
> Next: the harness's — the harness refuses what it composed for the pass, which
> is a defect in the harness rather than anything waiting it out will end; every
> firing meets the same refusal until the harness is fixed, and the first firing
> that takes a turn clears this

### An item claimed with nothing working on it

The stall reading has a blind spot, and neither state above can see it either:
**an item the tracker calls in progress with nothing working on it**. A stall is
derived from ready work going unstarted, and an item the harness claimed is not
ready — so a machine whose only startable work is sitting under dead claims reads
as a drained queue, and the stall is silent about it by construction. Four
nights of throughput went that way in the week of 2026-09-01.

The audit is the watch loop's rather than the sink's, because giving a claim back
is directing work and this surface does not direct work. What arrives here is
what it did:
[the harness gives the claim back and ends the record of the run that left it](operations.md#claims-with-nothing-working-on-them),
so the developer slot is free, and the item is pullable again unless its run is
the development manager's to decide, which the message then says. The sink says
each release once — in the item's own thread, shown at the top of the channel as
well, and as a direct message to whoever the project granted `direct-work`. Once is the
log's position rather than this process's memory, so a restarted sink re-says
nothing; and it is never repeated, because what follows a release is the item
being pulled again or her decision about its run, and each says so itself.

### A finding that needs your hand

Some of what the roles find is yours alone to act on: a hook that has to go into
`.claude/settings.json`, a credential to renew, a workspace setting, a file the
harness may not write. Six developer reports of that class sat in the pile from
2026-08-17 until the sweep of 2026-09-14 reached them, and the finding that
sweep produced landed on the Lead Product Manager's own checklist, which you saw
when you asked — a month after the first was filed.

So the class is one the harness reads, and **each such finding is said to you
once, directly, tagged by member id** — the communication rule's own test for a
tag, since it is both important and yours — the pass after it is recorded.
[Operations](operations.md#where-a-finding-that-needs-your-hand-goes) says what
makes one: the Lead Product Manager handling a report, or the architect or the
development manager handling one addressed to it, with `"needs": "operator"` and
a reason from the operator's closed list, a stopped run the
development manager escalated to you with such a reason, and the
batch of recommendations an owning role argued on a recurring pass over the
changes to its documents that you decide — changes to the brief or the goals
that do not say they are consistent with their intent — one message per pass,
listing each proposal with what its owner recommends and why, for you to decide
with `yoyo amendment`. A decision the owner made itself is said afterwards, in
the work's thread, and asks nothing of you. The message says what is
needed, who found it, where it is recorded, and what ends it, so you can go and
read the whole of it:

> @operator This needs your hand: add the PreToolUse hook to
> `.claude/settings.json`; the harness may not write that file. Found by the
> Lead Product Manager, handling the report; recorded in the handling of
> report-9f2c… recorded in chat-91253e0e…, over the developer's report from
> run-4f2a…. Nothing here changes it, and this is not said again —
> `yoyo status` names it until it is done, and a later handling of the report
> records it done. Next: the operator's — only a person can act on this, for a
> file beyond every grant, which only a person may edit; a later handling of the
> report records it done.

It is said once and never again while it stands. The sink marks each finding by
name in its own durable cursors, so a second pass, a restarted sink, and every
poll afterwards send nothing more; `yoyo status` names it under `Needs a human`
until it ends, which is the record that says it is done — the report handled,
the change recorded made, the escalated run decided again or its escalation
ended, every proposal in a batch decided, or the step it asks of you failing its
check while it waits, which sends it back to the role that recorded it with the
reason ([where a finding that needs your hand goes](operations.md#where-a-finding-that-needs-your-hand-goes))
— and the mark is
dropped with it, so the same report handled as yours again later is a second
finding, said once more. An escalated stoppage is read here from the runs and
the triage record alone, without asking the tracker whether the item is still
admitted or parked, or the repository whether the run's change is still there.
So an escalation ended by one of those keeps its mark until the next `yoyo
reconcile` records the ending on the run, and the mark is dropped then. It was
said once either way, and `yoyo status` reads the queue and the repository and
drops it at once. One that ended before the channel said it is not said at all
once the sweep has recorded the ending. A
finding whose report was filed before this channel was turned on is history
like every other record from before the watermark, and is marked without being
said; its moment is the record that made it, so a handling made today of a
month-old report is today's news.

The brake's trip is sent to you the same way — directly, tagged, once, the
moment it is recorded — naming what a count did not: each run it counted, with
its item and what stopped it, and the verb that lifts it. It is not yours to
move while the development manager and the harness are working it, and its
closing clause says whose it is; it is the one hold you did not place, so you
are told it happened:

> @operator Intake is held for this product: the harness's own brake placed it
> after 3 run(s) blocked in a row with nothing landing between them, which is
> the configured brake at 3, and the development manager was summoned at … to
> decide what happens to it …; the runs it counted: run run-7c27… of
> yoyodyne-ifd.398 (A draining watch session keeps pulling and running
> recurring tasks until it restarts, …): its reviewer still required repair …;
> run run-a17c… of yoyodyne-ifd.401 (A check stage cannot take hours: …):
> check `make test` failed (exit 1) …; run run-5035… of yoyodyne-ifd.402 (A
> docket entry names the open publication and how to arm it, …): ….
> `yoyo release`, or `/release` in the conversation,
> lifts it sooner. Next: the development manager's — …

When the hold is escalated — by her, in its own account of who decided it, or
by the harness at the bound on its loop — it becomes the Lead Product Manager's
to decide, and it is said to you once more, directly and tagged, so you are
told and may release it, and only once for that hold whichever of the two
escalated it and however many times
([one message, not two](#a-brake-hold-the-harness-escalates)); `yoyo status`
names it once, under `Waiting on the Lead Product Manager`. While a hold stands the [heartbeat](#reporting-into-slack) says intake is held
every hour, runs in flight or not: a held intake is the one state said over a
run, because the runs are the ones that were already going when the line
stopped, and a free slot idle beside one is exactly the shape the 2026-09-19
trip stood in unseen. The release is said once, naming who lifted it —
`released by the operator, at a terminal (`yoyo release`)`, the conversation and
turn, or the harness and what moved it — read from the release the store
records beside the hold's absence. Your own hold is said to the channel alone,
because you placed it.

### What arrives as a direct message

Almost everything above is posted in the channel and nowhere else, because a
channel is somewhere somebody chooses to look and most of what the harness says
can wait until they do. A direct message is the exception, and it is admitted
only by naming its class — the
[slack-reporting design](designs/slack-reporting-design.md) holds the rule, and a
state fitting neither class does not get one:

- **Degraded** — the system is stopped, stale, or choosing nothing over ready
  work: something only a person fixes. The shipped states are the ones
  above — a session running a build the harness has moved well past, the
  harness having started nothing at all while work was ready, the provider
  holding every role with nothing configured to fail over to, a recurring task
  that has failed before its first turn for two hours (its critical message),
  an item that
  sat claimed with nothing working on it until the harness gave it back, the
  brake having held intake (its trip, once), the brake's hold escalated to
  the Lead Product Manager — by the development manager, or by the harness at
  the bound on its summons-and-probe loop, said to you once for the hold
  whichever it was — and
  **the line choosing
  nothing over ready work**, which is the one state that is
  asked rather than reported and is below. The released claim is a fix rather
  than a request, and it is still in this class:
  the line was quietly degraded for as long as it stood, and a second run for an
  item with nothing accounting for the first is the kind of thing a person has
  to be able to read afterwards.
- **Advisory-once** — a fact addressed to a person that speaks exactly once per
  fact, never repeated and never urgent in presentation. Two states ship in it:
  **a value the project's template has improved that this project never
  edited**, and [**a finding that needs your hand**](#a-finding-that-needs-your-hand),
  which is urgent in what it says and is still said exactly once, because
  `yoyo status` carries it from then on.

The stopped line is the hourly state above, put to you personally. At the same
moment the channel first says the line has stopped over ready work, the sink
opens a direct message with each person the project granted `direct-work` with
a bound Slack member id — the same people whose thread replies steer the work,
one conversation each — with a brief top line carrying the ask, and the context
with the answers numbered threaded under it. A line said for a promotion
waiting on the forge alone, with nothing ready to pull, is the channel's to
carry and asks nobody. **The reply in that thread
is the decision**: a number takes the option it names, anything else is recorded
in your own words, and either way it lands as one unscoped operational directive
in the record every run consults, carrying what was asked, what you chose, and
what you said. Nothing is carried out on its own — deciding to release intake
records that you decided to, and the switch stays yours. Each person is asked
once per state, because a direct message repeated hourly is what gets an app
muted, and the channel is where the repetition belongs. A reply typed in the
conversation rather than in the ask's thread — which is what tapping a phone
notification opens — records nothing and is told so, and pointed at the ask
where it is still the live one; where it has since cleared it is told that
instead, so nobody is sent to decide about a line that is already moving; and
where the sink could not read which state stands it says so rather than
claiming either. A message there that @-mentions the app is a question, and is
answered as one.
[`docs/slack/setup.md`](slack/setup.md#deciding-a-stopped-line-from-a-direct-message)
has the whole of it.

The last of those is the comparison
[`yoyo config drift`](configuration.md#extending-a-built-in-bundle)
prints and `doctor` and `config validate` say as an aside — every one of which is
a command somebody has to run. A harness left running for a fortnight runs none
of them, so a fix the template has since made to a persona sits unheard while the
project goes on without it. So the sink says the same thing: **one direct message
per reading that finds something new**. A reading that finds one improvement
names the setting, what this project holds, and what the template supplies now;
a reading that finds several — the first one on a project many template
revisions behind — says them together, how many and the first few by name, with
`yoyo config drift` holding what each one was and is. That is the bound on the
class: an operator joining a project a dozen revisions behind is sent one message
they can read in a sitting, not a dozen. Nothing is adopted for you and nothing
is waiting on you — the message says the move is nobody's, and it is an offer a
project is entitled to decline forever.

Once means once. Each improvement is marked in the sink's own durable cursors as
it is sent — one mark per value, whether it was said alone or among several — so
a restarted sink, a second sink, and every poll for the rest of the project's
life stay silent about it, and a later reading that finds one more says that one
alone. The mark names the value the template
supplies rather than the setting alone, so a template that improves one setting
again later is a second improvement and is said again; and a mark is dropped once
its improvement is no longer offered — adopted, edited, or superseded — which
keeps the record a statement of what stands rather than a list of everything ever
said. The comparison itself is read once per `--heartbeat` rather than once per
poll, so a sink polling every fifteen seconds reads the configuration hourly and
not four times a minute.

All of them need the `im:write` scope the checked-in manifest asks for, and the
ask needs `im:history` and the `message.im` event beside it to read the reply.
A workspace that refuses them costs the direct messages and nothing else: the
provider's hold, the provider nobody is logged into or nobody
can reach, the improvement, the released claim, each finding, and the stopped
line are in the channel either way, and the stall is in the durable
record `yoyo status` reads back.

Every message ends by saying who it waits on next. A thread is a narrative and a
narrative goes quiet — a run takes an hour, an item sits in the queue overnight,
work routed to a role waits on somebody opening a conversation — and the silence
after the last message reads the same whether somebody is working, somebody is
waiting to be asked, or nobody at all holds the ball. So each message closes on
one clause: `Next: the reviewer's — a verdict on the change.` It is the same
clause whoever is speaking, because who a promotion waits on next is a fact about
the state of the work rather than an opinion a persona has about it, and it is on
every message rather than only the ones that look final — which message turns out
to be a thread's last is not knowable when it is written.

The work that most needed it is the work no run ever touches. An item
[marked for a conversation](work.md#letting-the-harness-choose-the-work) is never
selected, so no run reports anything about it, and its thread used to show the run
that could not carry it and then nothing for the rest of the item's life. Three
messages carry that journey now: the item being handed to a role's conversation,
that role's first act on it, and the close that finishes it. The handoff names
which role's conversation, taken from the marker on the item, so the wait between
being handed over and being taken up belongs to somebody by name rather than to
the anonymous role that carries it. Work marked before the marker named a role
still says only that a conversation carries it, because that is all its record
holds and a thread that guessed would name the wrong person. The close is reported
here and nowhere else, because everywhere else the run that landed the work
already says it, and this is the work with no run to say anything.

[`docs/slack/setup.md`](slack/setup.md) takes you from an empty workspace to
live reporting, and the app it asks you to create is the checked-in manifest
beside it rather than a list of checkboxes to work through by hand.

It is an observation and never a gate. Nothing waits on it: a workspace that is
down delays messages rather than losing them, because the sink reads the same
durable records the verbs above read and catches up from its own cursors when it
returns. The moment its history starts from is written down the first time you
ever run it and never taken again, so time the sink itself spent stopped is a gap
it reads across rather than a gap in what it says. It is also half the reason no
run holds a Slack token — one separate process posts, and the harness builds
every run's environment from an allowlist rather than handing down its own, so
no agent's subprocess tree ever has a credential for your workspace in it, even
where the pair was exported in the shell that started the harness.

Replies go the other way, and what a reply is for is read before anything is
written down. An instruction in a work item's thread, from somebody this project
granted `direct-work` with a bound Slack member id, is recorded as a
[directive](guides/conversation/steering-the-work.md#directives-and-the-work-they-pause) against that item
— the same record `yoyo directive record` writes, with the same pause semantics
and the same resolution, so a run meets it whichever way it arrived. A question
in the same thread — one ending with a question mark — is recorded as nothing
and carried to the Lead Product Manager instead, in the same durable conversation
`yoyo chat` holds; the thread gets a one-line receipt saying it was heard as a
question, and then the Lead Product Manager's answer, in the Lead Product Manager's own
name. A reply that is neither outright is asked back in one line rather than
guessed at. The record used to take everything, and on 2026-08-30 it took the
operator's question about a phrase in a receipt as a standing instruction and
acknowledged it with the same phrase: a question in the directive record is a
directive nobody gave, and `yoyo directive list` marks any entry that still
applies and reads as one, so the ones recorded before this can be withdrawn. Every reply is
answered in its own thread, tagging whoever wrote it, with what was recorded or
why nothing was; the reply itself is marked with where its directive stands,
recorded and open or settled; and when the record later says the directive was
settled, that is said in the same thread, tagged the same way, and the mark on
the reply moves with it. A project that has granted nobody is steered by nobody.
What a reply may say is in
[`docs/slack/setup.md`](slack/setup.md#steering-the-work-from-a-thread).

Outside those threads the sink is silent, with two exceptions. The first is a
direct message it opened to ask you something: a reply in that thread is the
decision and is acted on and answered there, and a message typed at the top of
that conversation is answered saying nothing was recorded — see
[what arrives as a direct message](#what-arrives-as-a-direct-message) above.
The second is that **a message that @-mentions the app is always answered**,
wherever it can see one — at the top of the channel, in a thread it never
opened, or in a direct message with the app outside the thread of an ask, where
it is answered as a question rather than as a decision typed in the wrong place. A question about where things stand
is answered with the same four lines `yoyo status` prints, read from the same
place rather than assembled a second way. Everything else reaches **the Lead Product
Manager**, in the [same durable conversation](guides/conversation/the-conversation.md) `yoyo chat` holds
rather than in one this channel keeps of its own: a conversation begun at a
terminal carries on in Slack and back, because both are clients of one record.
The answer comes back in the Lead Product Manager's own name, in the thread it was
asked in, and it is held to the same `direct-work` grant a thread reply is —
talking to the Lead Product Manager admits work and spends money, while asking where
things stand tells a reader nothing the channel was not already telling them.

The wait for it is bounded and the failures are said rather than swallowed: a
turn gets ten minutes unless the Lead Product Manager's `time_limits.slack_turn`
says otherwise ([configuration](configuration.md#how-long-an-agents-turns-and-calls-may-take)),
and the Lead Product Manager being mid-turn with another
client, the wait running out, and a provider out of capacity are each answered
in the thread with what happened. A turn the channel stopped waiting for holds
the conversation until it lands, and the thread says so: `yoyo chat` queues
behind it and continues once it has landed, rather than showing a turn that is
still being written. No directive is recorded from a mention, because a
message at the top of the channel names no item to scope one to — what a mention
changes about the work it changes by speaking to the Lead Product Manager, which is
the Lead Product Manager's own doing and reaches this channel through the ordinary
reporting of its record. Commands are not carried out from here either: a
message that opens with a slash is refused with where to type it, so it costs no
turn. And every message addressed to the app goes into the sink's own log, with
what was asked in it and before the answer is posted, so being heard does not
depend on the workspace carrying the answer. It exists because the alternative
was silence, and a reporting process that answers nothing is indistinguishable
from one that has died.
