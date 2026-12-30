---
id: recurring-tasks
kind: guide
title: Configuring the roles' recurring tasks
covers:
    - internal/config
    - internal/sweep
built: built
parent: agents
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-08T18:00:00Z
    reason: 'Moved out of the agents configuration guide (agents.md) to bring it under the 60 KB guide limit (splitting the agents guide, second part, yoyodyne-zr90). The recurring tasks section is moved word for word, its subsections raised one heading level, with an opening paragraph added and every link to it repointed.'
---
# Configuring the roles' recurring tasks

Part of: overview > configuration > agents

This guide is for an operator deciding which roles the harness wakes on a
schedule, in `.yoyodyne/config.yaml`, and what those passes cost and hand the
role. It answers how a recurring task is written, when a pass with nothing new
is skipped, which model a task's turns run on, how firings wait for one another
and are paused, what happens when a pass fails or goes unfired, and the two
standing loops worth configuring: working the report pile and the queue of
proposed changes to documents.

[A program manager instance's passes](program-manager-passes.md) covers how an
instance is woken by its own triggers, and [the agents configuration
guide](agents.md) holds the provider accounts, the operators, reporting to
Slack, and the personas.

Everything else the harness starts is reactive: an item is admitted, a run stops,
somebody asks. A recurring task is the other shape — a role woken every so often
to look at its own domain and deal with what it finds — and it is configuration
because what runs and how often is a project's judgement rather than a release's:

```yaml
recurring_tasks:
  development-manager-sweep:
    role: development-manager
    every: 1h
    enabled: true
    max_turns: 4
    prompt: |
      Sweep for unresolved issues: stoppages nobody has decided, claims on work
      nothing is running, deliveries that have stopped moving. Fix what your
      authority allows, ask the architect where a ruling is needed, and file
      root-cause work with the Lead Product Manager for every fix you make.
```

**Configuration decides which role is woken, when, and on which model, and
nothing else.** There is
no key here for a capability, a tool, an account, or an authority of any kind,
and the absence is deliberate rather than an omission to be filled in later: a
role woken on a cadence holds exactly what its role already holds, resolved from
the harness's own registry the same way it is resolved for a conversation you
open by hand. A scheduled turn also reads the role's own persona, so the
personality that answers is the one the project configured and not a second
version of it. The loader is strict about keys, so a `capabilities:` or `tools:`
written under a task fails the configuration rather than being ignored.

A development manager's task is handed one thing no prompt has to ask for: the
[triage docket](../conversation/the-other-agents.md#roles-asking-each-other-things) as it stands,
built for each firing and put in the message that wakes her, ahead of the
prompt. A pass resumes her conversation rather than opening it, so the docket
that conversation opened with is not what is waiting on her now.

A Lead Product Manager's task is handed the work closed since that task's last
completed pass, with what landed for each and the audits program manager
instances made of their own lanes, on its first turn, for the audit of closed
work against the standing goals that `yoyo init`'s commented
`product-manager-sweep` example asks for as its third job.
[The guide on reading what the recurring tasks found](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found)
says what the pass is handed and how a violation is corrected.

Every recurring task turn also receives the live work assigned to that role's
conversation, with each item's priority shown. The harness lists it in backlog
order: highest priority first (P0 before P1), then within each priority the
items the Lead Product Manager placed first, then oldest admitted, using the
same order as a developer pull. Parked and finished items
are excluded. This list is read again for each turn, so an architect's pass
receives a newer P0 design before an older P2 without relying on the prompt to
reorder an old briefing. The role reads each item in full before deciding.
Reports and proposed amendments keep their own ordering, described below.

`yoyo init` includes a commented `architect-pass` example at `every: 1h`, whose
prompt says to take work by priority first, then age within each priority. A
project chooses its own cadence; this repository uses `45m` to keep passes
closer together after the operator observed more cached opening input below
an hour. That observation is a reason for the setting, not a provider guarantee.

The architect is also woken without any recurring task, by the `needs-design`
label. In a project with an agent in the architect's role, a work item
carrying the label that she has not yet been woken for wakes her conversation
at the next pull, with the item named; an item labelled twice wakes her once,
and one that loses the label and gets it again later wakes her again. The
label is read from the tracker as it stands, so it wakes her whichever path
added it: a conversation's label action, an item created with it, or a
developer's raise. If any item still carries the label a day after her last
such pass, she is woken once more with all of them listed, which catches a wake
that was lost; while no item carries it, nothing is taken. While a turn is
going in her conversation, the wake waits for it rather than being refused.
The wake lists the labelled items in the backlog's order, each with its
position and how many ready items stand ahead of it, and asks her to take them
nearest the head first. An item with fewer ready items ahead of it than twice
`execution.max_concurrent_developers` is marked next to be picked, and wakes
her again even if she was woken for it when it was labelled; it does so once
for each time it comes that near the head. The backlog is read only on a pull
where the wake could be taken; where it cannot be read, the items are listed by
when they were labelled and none is marked. No item without the label is held
or delayed by any of this (docs/designs/design-document-upkeep.md, section 6).
These passes are recorded under `architect-needs-design`, which `yoyo sweeps
--task architect-needs-design` reads, and a recurring task may not take that
name. The wake has no key of its own, so nothing here is needed to turn it on,
and an `architect-pass` is not needed to catch labelled work.

The Lead Product Manager's recurring task also carries the daily review of
unmet goals (docs/designs/unmet-goal-review.md), and the architect's recurring
task its first half. At the first pull from 09:00 on this machine's clock,
whether or not any developer is idle, the harness reads every goal in force and
the work items serving it, and records a fingerprint for each goal: its
wording, the open items and those closed in the last seven days that serve it
with their status and priority, and the architect's last entry for it. A goal
whose fingerprint matches the one recorded by the last review that went
through it and finished is one line, "unchanged since" with that review's
time, and costs no provider call. Where none changed, nobody is woken and the
review is still recorded, as the unchanged goals and the items carrying the
`raised-by-operator` label.

Where any goal changed, the architect's recurring task fires first, out of its
cadence, with the changed goals listed. Her pass writes one entry for each in
the `goals` field of its account, saying which holds the goal back: a design
wrong or missing, a design resting on an unchecked assumption about a system
outside the repository with who can check it, every build item a design named
closed with the goal still unmet, or nothing in the designs. The Lead Product
Manager's task fires next, out of its cadence, at the first pull after the
architect's pass ends, or an hour after the review started where it has not:
the review waits no longer than that. Her message lists the changed goals,
each with up to eight unfinished items serving it in priority order and a
count of the rest, fewer where the review would pass 24 KiB; the raised items
apart, up to twenty with a count of the rest, each with its priority, labels
and title, when the operator raised it in his local time with the zone named,
his words, and how many items waiting in the queue it stands ahead of now, as
`yoyo status` and the dashboard show the same items; and the architect's entry under
each goal, up to 16 KiB with a count of what was left out, naming the goals
gone through without one and why. Each pass takes the place of that role's
next ordinary pass rather than going beside it. Where no recurring task of the
architect's is configured, the Lead Product Manager's pass fires at once and is
told so.

Where the Lead Product Manager's pass could not be claimed or did not
complete, the harness files one warning report to her saying why, once for
that review, and the next day's review goes through the same goals again. The
architect's pass failing does not stop the review: it goes on without her
account and says so.

The same review also starts when developers have had nothing to start for
`execution.goal_review_idle_after`, 30 minutes unless set and at least 5
minutes. The harness counts a stretch of idleness from the first moment the
scheduler says a developer slot is free with nothing it may start for it,
whether the queue is empty or every ready item in it is held, and ends it when
a developer run starts. It reads both from what is already recorded: the
scheduler's own account of its empty slots in the watch log, and the run
index's start times. When a stretch reaches the limit, the review is started
once for that stretch, through the same two passes and the same messages,
opened with when developers ran out of work; a stretch that goes on does not
start it again. A stretch in which every goal is unchanged since a review last
went through it starts no pass and spends no provider call, and the record of
it says so and why. The day's review, and any review already under way, go
first. Every goal counts as unmet for this, because no review records a goal
as met yet. The alarm that work has stopped, which fires over ready work that
nothing starts, is separate and unchanged, and both go ahead where both
stand.

Where developers are still idle an hour after a stretch reached its limit and
no review has finished since, the harness files one warning report to the Lead
Product Manager for that stretch, which reaches you in the regular summaries.
It is filed even while the provider is not answering, and not where the
stretch's own review could not run and has already said so. A review started
by idle developers that could not run files its own warning, as the day's
does.

Each review is recorded under the state root, in
`product-manager/goal-reviews.json`, which is what the next one reads; only
the newest three finished reviews keep what they said in full, so the record
read at every pull stays small. A project whose Lead Product Manager has no
recurring task runs no review, daily or idle. `execution.goal_review_idle_after`
is the review's one key, and the development manager may change it. In epic
mode the same limit says when work in the named epics held only by parked items
has stalled the factory ([reading where things stand](../reading-where-things-stand.md)).

| Key | What it says |
| --- | --- |
| `role` | which role is woken. It must be a role this project configures an agent for; a task naming a role nobody fills is refused rather than discovered as silence. |
| `every` | the cadence, measured from the last firing rather than against a wall-clock grid. The shortest accepted is `5m`, which is what keeps `1m` written where `1h` was meant from becoming sixty times the spend. A pass that ended with more to do is followed sooner than this, within the limits below. |
| `enabled` | the switch. It is explicit so a task can be turned off for a week without deleting its prompt and cadence. |
| `prompt` | what the role is told. It is the task, not a personality. |
| `max_turns` | how many work turns one firing may take, defaulting to 3 and capped at 10. Three things are outside this bound: a request for a missing closing report, made once in each turn that leaves it out, one request to correct a closing report the harness refused, and one turn sending the pass back to decide or ask about an item its passes keep leaving ([reading where things stand](../reading-where-things-stand.md#recurring-passes-over-conversation-work)). |
| `model` | the model this task's turns ask for. Optional: leave it out and the turns ask for the role's own configured `model`, which is what every task did before the key existed. See [a task's own model](#a-tasks-own-model). |
| `skip_when_unchanged` | whether a scheduled firing is skipped when nothing its role would be handed has changed since the task's last completed pass. Optional, and on when left out. See [skipping a pass with nothing new](#skipping-a-pass-with-nothing-new). |
| `full_pass_every` | the longest the role goes without a full pass while passes with nothing new are skipped. Optional, defaulting to `4h`; anything under `1h` or over `12h` is refused when the configuration loads. |

## Skipping a pass with nothing new

Before the harness starts a scheduled firing, it checks, without asking any
AI provider, whether anything the pass would be handed has changed since the
task's last completed pass. It looks at:

- the target branch, for a change landed on it;
- the work items the role's conversation carries, is assigned, or, for a
  program manager, that carry its lane's label;
- the unhandled reports addressed to the role (for the Lead Product Manager,
  every unhandled report) and the undecided changes proposed to its documents;
- what is waiting in the role's conversation to be told, which is where a
  question from another role, a message from you, or a document handed back
  arrives;
- the role's documents sent to land, and how each run carrying one stands;
- the follow-ups the role owns whose deadline has passed;
- for the Lead Product Manager, the work other roles recorded finished in their
  own conversations and that waits for her to close it, as soon as it is
  recorded;
- for the architect and the Lead Product Manager, the unpublished documents
  that overlap an open work item and are not yet answered;
- for the development manager, her list of stopped runs; and for her and the
  program manager whose lane is `factory-flow`, the factory's health problems;
- for a program manager, the events in its lane since its last pass.

Where none of these has changed, the pass is not started. `yoyo sweeps` shows
it as `SKIPPED`, with the completed pass nothing changed since and when the next
full pass is owed; it costs nothing and counts as that window's firing, so the
schedule runs on from it. Anything the check cannot read counts as a change, and
so does a task with no completed pass yet. Every role still has a full pass at
least every `full_pass_every`, whatever the check finds, so a change it does not
look at waits no longer than that. For the development manager and the
`factory-flow` program manager, a health problem still present an hour or more
after the last completed pass counts as a change too, so an idle slot with ready
work or a run left waiting is looked at within the hour even though the problem
has not changed.

What the check reads is fixed in the harness for each role and is not
configurable: a list a project could edit could hide a change from the role that
has to act on it. Passes started by anything other than the schedule (a program
manager's events, the intake brake's summons, a request for a pass, a critical
report, work the last pass left) are never skipped. A program manager instance takes the same two keys
under its `triggers` block, applied to its scheduled pass:

```yaml
agents:
  flow-pm:
    role: program-manager
    lane: factory-flow
    triggers:
      every: 1h
      on: [stoppages]
      full_pass_every: 2h
```

## A task's own model

**Model spend follows the work rather than the role.** A routine pass over a
domain and a decision about one stoppage are both the development manager's
turns, in the same conversation, and only the decision needs the role's model.
A task that names a `model` has its turns ask for that one, and every turn the
task does not cover — a message you send, a docket decision, a directive, a
summons delivered some other way — asks for the role's own model as before:

```yaml
recurring_tasks:
  development-manager-sweep:
    role: development-manager
    every: 1h
    enabled: true
    max_turns: 4
    model: sonnet
    prompt: |
      ...
  report-triage:
    role: product-manager
    every: 12h
    enabled: true
    model: sonnet
    prompt: |
      ...
```

It is the operator's direction, taken off the same seven-day reading as
[the developer mapping](run-models.md#a-developer-model-chosen-by-the-items-label): the
management roles on their own model were $317 of $1,431, and most of it was
routine sweep passes. The lines are the operator's to paste into the project's
own configuration by hand, because `.yoyodyne/` is a
[protected path](protected-paths-and-proposals.md#protected-paths-in-a-developers-change) no run may write; a
task whose block does not carry the key runs on the role's model.

**It selects a model for the task's turns and nothing more.** The turn is taken
in the role's own conversation, under the account that role's agent names,
holding the authority the role holds and reading the persona it reads — so
configuration still selects and never widens what a role may do. The
[account pool](agents.md#pooling-work-across-several-accounts) and the
[failover rules](recovery.md#serving-a-turn-from-a-permitted-alternate-model) apply
unchanged: a pass whose model has no capacity is served by the agent's
alternate where it has enabled one. Two things follow from the model being
another one. A [pinned version](agent-models.md#pinning-an-agent-to-a-model-version) is a
version of the agent's own family, so a task naming another model carries no
pin — and a task naming the agent's own model keeps it. And an alternate that
*is* the task's model, on the agent's own provider, is dropped for that pass,
because failing over to the endpoint whose window just closed is a second
refusal rather than an alternate.

**The model is validated exactly as an agent's is**, and refused when the
configuration loads with the same reason: a selector longer than the bound, one
with whitespace in it, and one that begins with `-`. Leaving the key out, or
writing it empty, is not a refusal; it is the role's model.

**Every pass records the model it ran on**, beside its turns and its cost, as a
run's record names its developer's model. It is the model that served — the
task's own, the role's where the task names none, or the alternate where a
failover answered — and [`yoyo sweeps`](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found)
prints it on each pass's header. [`yoyo status --spend`](../following-a-run.md#following-a-run-a-conversation-or-a-branch-review)
reads the same records and adds a table under its totals: each task's passes,
turns, and cost, by the model they ran on. It is a split of the conversations
figure above it rather than an addition to it, since a pass is conversation
turns. A pass recorded before passes named their model is shown as
`(not recorded)`.

**A firing costs what conversation turns cost.** The cadence is therefore the
spending decision: `every: 1h` is a turn an hour for as long as a `yoyo work
--watch` session is running.

**Each turn of a pass starts a provider session of its own.** It does not resume
the conversation's session. It starts from the role's instructions, its
memories, the product briefing with the product intent whole and the other
documents left out to be read on demand, what the previous recurring turn said,
and the pass's message, bounded to a third of the provider's context window. The
conversation's own session is put back for the turns the operator opens. See
[what a recurring turn starts from](../conversation/how-fresh-the-picture-is.md#how-fresh-the-conversations-picture-is-and-how-to-refresh-it).

**Firings of different roles do not wait on one another, and none holds the
pull.** A pull claims the firings that are due and takes their turns beside
itself, each in its role's own conversation — a program manager instance's in
the instance's own — so the queue is read and started from, stopped work is
delivered, and other roles are woken while a pass is still taking its turns. A
multi-turn pass holds its own role's conversation and nothing else: a second
task of the same role waits for it, because a conversation takes one turn at a
time, and a stopped run's delivery to the development manager waits while her
pass is in flight. At most four firings are in flight at once, a bound that is
the harness's and not configured. Where it is reached, the firing that has
waited longest since it fell due goes next, whatever kind it is; a [critical
report's delivery](#working-the-report-pile-on-a-cadence) waits by when the
oldest report it carries was filed, so it never takes a firing from another
role that fell due before it. [`yoyo sweeps`](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found)
says how long each pass waited after it fell due. Before this, a pull made
one firing, tasks first, and took its turns inside the pull: in one day the
Lead Product Manager's several-turn sweep kept the development manager's sweep
and a program manager's pass unfired for more than an hour, four times, and the
critical reports of those misses woke her into the one firing they were waiting
for; the next day one pass that spanned a machine sleep held every pull for
three and a half hours.

**What bounds that spend is the session's own
[`--budget`](watching-and-waiting.md#watching-instead-of-draining)**, which counts a firing's turns
exactly as it counts a run it started or a stopped run it delivered — so a
session given a budget stops on it rather than sweeping past it, and a session
given none is bounded by the cadence, and by the limit on passes that start
without waiting for it because work was left.

**`yoyo pause` is the switch that stops firings**, exactly as it stops runs and
conversation turns. The pause is read at the start of a pass, before anything is
claimed, so a task a held pause was in place for keeps its cadence and fires once
the pause lifts. One narrow case costs a cadence rather than keeping it: a pause
placed in the moment between a task's claim and its turn arrives after the claim
has already moved the clock, so that firing is recorded as one the role could not
be reached for and the task waits for its next cadence rather than firing when
the pause lifts. It costs one pass of one task, and only for a pause that lands
inside that window. **Holding intake does not stop them.**
The hold stops the harness choosing work, and a firing chooses none: it is read
before the hold on every pull, so a task fires under a held intake exactly as it
does under a clear one. That is deliberate — a held queue is often waiting on
exactly the kind of look a sweep takes — but it is the opposite of what an
operator reaching for the hold to stop spending expects, so it is worth saying
plainly: to stop paying for a cadence, pause rather than hold.

**A heavy pass iterates rather than truncating.** A role that has more to do than
one turn holds says so in its account, and the harness gives it another turn up
to `max_turns`. The one work turn past that bound is the turn that sends a pass
back when it ends having left an item it was told to decide or ask about,
because its passes have left that item twice in a row with nothing outside the
role holding it. A pass that still had more to do when the bound ran out is
recorded as partial, so a truncated pass and a finished one are never the same
short report.

**A missing closing report is asked for once in each turn that leaves it out.**
The request quotes the report's shape and asks for the block alone, without
repeating any action. It is not one of the pass's turns, and it spends no
work-item budget. Every turn after a pass's first is told again what its report
must hold. Where the last report given said there is more to do, a turn that
gives none even when asked does not end the pass: the next turn is told to
report what that one found, and the pass goes on to `max_turns`. Two such turns
in a row end it, and it keeps the last account it was given, marked as having
more to do and recorded as partial rather than failed. A later turn, or its
request for the report, that fails at the provider or is cut off keeps the
earlier account the same way. If no turn gave a valid report, the pass fails
with its findings unrecorded. Either way earlier writes and every reply's cost
stand.

A report the harness refuses for its shape, such as a decision under `settled`
with no assumptions, is handed back once a pass with the reason it was refused,
and the corrected report is recorded; one still refused on the pass's only turn
fails the pass with both reasons on its record. That request is outside
`max_turns` too.

**A pass with work left is followed at once.** The role's next pass starts
within a minute, in place of the usual wait, where the last one ended with more
to do, whether before its turn limit or at it. While epic mode is on it also
does where two or more events wait on the role, and it needs at least one event
waiting ([which epics the factory works
on](../epic-mode/which-epics-the-factory-works-on.md)). A pass that failed is
not followed at once for having more to do, because what stopped it would meet
the next one too; while epic mode is on, two or more waiting events still start
the next pass within a minute after a failed one, under the same limits. After three such starts in a row, or one such pass that
carried nothing out, the usual wait applies until a pass has started in the
usual way. Such a start obeys everything an ordinary one does: a pause, the
spending and provider limits, one pass of a role at a time, and which work may
start a pass while only named epics are worked. The limits are the harness's
and are not configured. Every pass opens with what the role's last one had
carried out, its last reply, and why it ended.

After consecutive passes that each gave no valid report on any turn and
published or recorded nothing, the next opens a fresh conversation with the
role's memory and briefing, and the last reply given, and it
[takes over what the old one had not finished](../conversation/how-fresh-the-picture-is.md).
This bound covers all recurring roles,
including program manager instances:

```yaml
execution:
  missing_reports_before_fresh_conversation: 3  # the default; zero also uses three
```

The value must be nonnegative. A pass that gave a valid report on any turn, or
that published or recorded something, resets the count, as does replacing the
conversation. The pass record and `yoyo sweeps` name the old and
new conversations and why the replacement happened. Existing conversations and
their events remain durable. See
[reading the passes](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found).

The development manager's continuation turns also carry the next slice of her
live docket, through the same listing as the first turn. Entries already
delivered on that pass are not repeated, and decisions and closed work are read
again before each slice. The harness continues while live entries remain
undelivered, even if a turn's account says complete. A stoppage she decided to
wait on, while its wait still stands, is listed where there is room but never
counts as undelivered, so a docket whose remaining entries are all standing
waits does not keep the pass going; once a wait runs out the stoppage counts
again. A reply without its report is asked for it once
in that turn, as on any pass. A first turn that still gives none fails the pass.
After an earlier report, entries still undelivered are more to do, so the pass
goes on with the next slice until two turns in a row give none; it then keeps
the last account it was given, recorded as partial. If the turn bound or a provider refusal ends the pass first, its
record counts the entries never delivered and names the oldest; the next pass
puts them ahead of entries already shown.

**A reply with more than one account keeps the last.** The contract is one
sweep block per reply, and a role that answers with two — a `more` and then a
`complete`, which is the shape the slip takes — has slipped rather than failed.
The last block is recorded as the pass's account, and the record notes beside
it that more than one was sent, rather than the pass being thrown away over
the shape of its reply after its decisions were taken. Everything else the
reply asked for is carried out as usual, and the role is told at the start of
its next turn that it wrote more than one, so it writes one next time. A sweep
block that cannot be read is still refused wherever it sits, and a reply with
one block is recorded exactly as before. Any other block the harness cannot
read is refused on its own and named on the pass's record beside what the pass
decided ([one bad block loses only itself](../conversation/the-conversation.md#one-bad-block-loses-only-itself)).

**A firing that failed waits for its next cadence.** It is not retried at once
for the work it left: the next pass looks at everything this one would have, and
retrying immediately would spend turns against whatever was already failing. The
one exception is while epic mode is on, where two or more events waiting on the
role start its next pass within a minute whether or not the last one failed,
under the same limits as any pass followed at once. What stopped it is
recorded against the task, so a schedule that is running and producing nothing is
something you can find.

**A run in flight does not hold the cadence.** A watching session waiting on a
run of its own goes back round to the schedule when the next task falls due,
fires it, and returns to waiting. Before this, the wait ended only when the run
did: once one run took twenty hours and the development manager's hourly
task fired nothing in all of them. A session waiting out a redeploy goes on
firing its tasks on their cadence for as long as it still hosts a run, because
the [drain](watching-and-waiting.md#watching-instead-of-draining) is about the runs it hosts and not
about the schedule. Once it hosts none it starts no new pass — the session that
comes back takes it at its first pull, since the cadence is claimed durably.
Nor does it start one with the bound less than one poll away, or past it,
because a pass begun then would only be cut off part-way; past the bound,
passes go on firing only while the restart waits on a promotion, a document
landing run or a merge queue candidate's check. A pass already under way when
the move falls due finishes the turn it is in and starts no further turn: it
ends there, keeping its account as a partial pass, and the rest waits for the
next firing. That is a pass that ended, not one the restart stopped, so it
counts as a completed pass when the harness judges whether its role is
available. Before this, a pass went on taking turns until the bound stopped it,
and where builds landed more often than a pass took, every pass was stopped
part-way and none completed. The session waits for the turn under way before it restarts, until the
drain bound: a session restarting past the bound stops every pass still taking
its turns, and none is recorded as failed. One that an earlier turn gave its
account keeps it as partial, one with no account yet is recorded as a missed
pass, and either way the task is due again at once, so the session that comes
back tries the pass again at its first pull, ahead of every pass that was not
cut off. The record says how long the pass had run and how long the session
waited for it.

**A task that goes a whole interval unfired is recorded as missed, with what
kept it.** A task is missed once it is a whole interval past the time it fell
due. Anything shorter is the ordinary shape of a cadence: a task waits while
its role's conversation is taking another pass's turns, or while every firing a
session takes at once is in flight. A miss is found at the
first pull that reaches the schedule afterwards. A gap is recorded once, even across a restart:
a session finding a gap already in the sweep log records and reports nothing.
`yoyo sweeps` shows it as a pass that took no turn, spanning the gap, and its
problem names the cause. Each cause is also reported differently:

- **The harness held its own cadence.** The schedule could not be fired, the
  harness could not be read, or the task was kept behind another firing — its
  conversation taking another pass's turns, named, or every firing a session
  takes at once in flight, named. This is filed as the
  harness's own report at `critical`, which puts it in front of the operator.
- **The firing was turned away before it reached the role.** The provider had
  no capacity, the provider was answering nobody, or the role's conversation was
  held by another process. The miss quotes the refusal, including the reset the
  provider named. Where the session's own reading of the provider says more, such
  as the usage window and when it resets, that is added. This is reported at
  `warning`, since the provider's wait already has a notice of its own. In
  practice a refused firing is itself recorded as the pass for that cadence,
  so this cause names a miss only where the cadence was held without moving.
- **No session was running** when the task fell due. This is reported at
  `warning`, since whoever stopped the harness knows. If this session did open
  late but then found the task held by one of the causes above, that cause is
  what gets named. With supervisor history available, a session opening after
  the due time alone does not prove that no earlier session was running.
- **The operator's pause** is recorded and reported to nobody.
- **Nothing recorded.** No cause was found at or after the time the task fell
  due, for example because the session spent the interval somewhere other than
  its schedule. The miss then says the session recorded nothing that kept the
  task, and is reported at `critical`. It never names a hold from before the task
  fell due, because that describes the pass before the gap and not its cause. A
  task's own firing is never named as what kept it.

When supervisor observations are available, a miss names the machine's sleep
from OS power history, an observed interval with the scheduler down, or the
recurring pass it waited behind. More than one may apply to the same gap. Sleep
and observed downtime are warnings; waiting behind another pass is reported at
critical severity. Current scheduler holds, including refusals and capacity
resets, remain named alongside these observations, with the hold's severity
retained unless an observed wait behind another pass makes it critical; an
operator's pause remains quiet. Unavailable history and gaps between supervisor
looks are described separately as incomplete evidence, never as established
causes. An unfinished pass whose ending is missing is identified as uncertain
rather than treated as proof that it held the whole gap. The last
pass's failure is not the cause of a later miss. A stopped provider response
also carries the observations available during that response; absence of sleep
evidence does not turn a transport failure into a claim about the machine.
These observations remain in the run's event log even if a later attempt
recovers and completes the run.

The harness records the interval it adopts and when it first reads a changed
one. A new cadence owes nothing before that observation: its due time is the
later of the last firing plus the new interval and the observation time.
Reading the same interval after a restart retains that time. A missed-pass
account gives the age of the last actual firing separately from time overdue
under this effective schedule. Older records with no adoption evidence say
that earlier timing is unavailable and measure lateness only from the first
observation; the age of an old firing cannot establish missed obligations under
the current interval. This applies to shortening and lengthening intervals and
to program manager instances' schedule triggers. Event triggers keep their own
settling and minimum-interval rules.

The cadence is not moved by a miss. The task is still due, and fires on its own at
the first pull that reaches it once the cause clears.

**A program manager instance's passes are covered by the same detection**,
keyed by the instance and the trigger that owed the pass. Its `triggers.every`
is missed exactly as a task's interval is; its `triggers.on` events are missed
once a wake past its cursor has stood takeable — its streams settled, and the
recurring minimum passed since its last pass — for half an hour with no pass
taken. The causes and their severities are the ones above. A pass that was
taken and cancelled before it completed is a missed pass too: one whose session
was stopped under its turn is recorded as one at once — tried again at once
where what stopped it was a restart into a new build — and one whose process
died carrying it, which records nothing, is recorded by the next pull that
considers the instance once the claim has stood five minutes with no ending and
no turn in flight on its conversation. See
[reading what the recurring tasks found](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found).

**The intake brake summons a development manager's task out of its cadence.**
The first enabled task whose role is `development-manager` is the one the
[failure-storm brake](watching-and-waiting.md#watching-instead-of-draining) fires the moment it trips,
whether or not the task is due: the same conversation, the same turn bound, the
same durable report, with the runs that blocked and the reason each blocked in
the message that wakes her ahead of the task's own prompt. It is a firing like
any other — it counts, it is charged to the session's `--budget`, and the
cadence runs on from it, so the hourly pass does not follow a summons a minute
later over the same ground — and `yoyo sweeps` shows it as summoned, naming
what tripped the brake. A project that schedules no such task gets no summons;
its brake is decided by the cooldown's probe rather than by her, and the hold
says so. The provider answering nobody refuses a summons exactly as it refuses
a scheduled firing, and the pause covers both. The summons is taken the way a
recurring pass is: beside the session's poll, which goes on pulling while she
answers, and holding her conversation so that no pass of hers is started into
it until the summons ends. While it is being taken the cooldown running out
starts no probe. A trip that finds a pass of hers, or any other turn this
session is taking, still in her conversation does not summon her into it — the
summons claims her task's firing before it asks her anything, so it would spend
that claim on a turn the conversation is held against — and summons her at the
first pull after that turn ends, provided the brake's hold still stands and has
not been escalated; a stopped run's delivery to her waits for her pass the same
way. A wake for a tracker block the harness refused is taken beside the poll
too, one at a time: a refusal in a conversation a pass or other turn of this
session is using waits for it to end and is woken for at the next pull after,
and one in a conversation another process is mid-turn with is refused before
anything is claimed and made at a later pass.

**A development manager's pass also reads the forge.** On every firing of a
task whose role is `development-manager`, and only that role's, the harness
itself lists the open pull requests of the repository the project publishes into
and adds a finding for each one the forge is holding open for nothing: a request
whose work item is closed, and a request whose head branch is already contained
in the branch it targets. Which work is closed is read from the tracker whole
rather than from the first page of its listing, so a request superseded long ago
is reported as such and not passed over as live because its item fell past a
page. The finding names the request, the work item, and which
of the two holds, and it is `left` rather than `fixed` — the harness closes
nothing, and neither does the role on its account; the request is there for
somebody to decide about. Each request is reported once, keyed on its number,
however many passes find it still open afterwards: the requests a pass reported
are recorded on its report, and the next pass reads them back before it looks.
The reading is taken beside the role's turns rather than by the role, so it
happens whether or not the role could be reached, and a forge that could not be
read is a problem on the record rather than a lost pass. The reading is taken
under exactly the setting the harness opens requests under:
[`approvals.publishing: automatic`](publishing.md#publishing-without-automatic-integration), which is
the only value that pushes a branch or opens a pull request. Under `human`, the
other value, the harness opens no requests and reads no forge, so a request
somebody opened by hand in such a project is not noticed here.

**A pass of a role that owns documents is put the changes proposed to them.**
On every firing of a task whose role owns artifacts — the architect the designs,
specifications, and decision records; the Lead Product Manager the brief and
the goals — the harness reads the [proposed
amendments](protected-paths-and-proposals.md#proposing-a-change-to-a-document-you-do-not-own) nobody has
decided against that role's documents and puts them in the message that wakes
it, ahead of the task's own prompt: oldest first, at most ten a pass, and never
one the role already argued on an earlier pass while the operator has not
decided it, so the pass moves on to what has not been argued rather than
re-arguing the same ten every cadence. The wake says how many wait behind the
batch and how many already carry a recommendation. The role's account then
carries a `recommendations` entry for each — `approve`, `decline`, or `merge`
with another, with the reason — and that batch is on the durable report. A role
that owns no documents, or has nothing undecided against them, is told nothing
about any of this. See [working the amendment queue on a
cadence](#working-the-amendment-queue-on-a-cadence) for the task that exists for
it.

Every firing ends in a durable report, read with
[`yoyo sweeps`](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found). The reports
outlive the session that produced them and are written once and never revised.

## Working the report pile on a cadence

The other standing loop worth configuring is the one that drains the
[collected reports](../reporting/what-agents-report.md#who-reads-them-and-what-became-of-each-one).
Every role files what it noticed into one pile, and the Lead Product Manager is the only
role that can record what became of any report; the architect and the
development manager record it only for reports addressed to that role by name.
Until something wakes the Lead Product Manager for that, the pile is worked only when you happen to open a conversation. Reports
arrive at twenty to forty-five a day in this project, which is more than that
reaches.

`yoyo init` writes this entry into the generated configuration, commented out and
beside the development manager's sweep, so a new project has it to uncomment
rather than to compose. **A project that has not uncommented it has no cadence
over the pile**,
and no part of the harness supplies one on its behalf — the schedule is where a
project says which roles are woken and how often, and a task nobody wrote is a
task that does not fire:

```yaml
recurring_tasks:
  report-triage:
    role: product-manager
    every: 1h
    enabled: true
    max_turns: 4
    prompt: |
      Work the collected reports. The unhandled ones are carried into this turn
      already, oldest first with anything critical ahead of them; decide about
      every one you are shown and record each decision with the "handle"
      action, whether that decision is work to admit, a proposal to make, a
      question to raise, or that it needs nothing. Check anything you would
      admit against the work already admitted first. Say in your pass's summary
      how many you decided and how many are still behind them, and keep the
      findings for what was worth more than a handling; a pass that has more of
      the pile to work than one turn holds says so and takes another.
```

Every decision is on the record twice, which is why the prompt does not ask for
one finding per report: the `handle` action writes what became of each report
beside the pile, and the pass's own account in `yoyo sweeps` is the summary of
the pass — bounded at twenty findings a turn, which a pass working forty reports
would otherwise spend on bookkeeping.

Nothing about that turn is special, which is the point: the same persona, the
same authority, and the same bounded delivery a conversation you open yourself
gets. What makes the loop converge is the delivery being a walk with a durable
position rather than a listing — see
[the walk](../reporting/what-agents-report.md#who-reads-them-and-what-became-of-each-one) — so each
firing takes the next slice of the pile instead of the same worst one. Whether
it is keeping up is answered by the count and the oldest undecided report's age
that every listing of the pile now leads with.

This task is also what a critical report is delivered through. The first
enabled task that wakes the product manager, in name order, is fired out of its
cadence on the pull after a critical is filed, with that report in the message
— a firing of her conversation alone, so it never holds up a pass of another
role that fell due before it; its passes are refused as complete while a critical they were shown stands
unhandled; and they name a program manager's warnings and notes left unhandled
through two passes as overdue. What each of those does is in
[the reporting guide](../reporting/what-agents-report.md#who-reads-them-and-what-became-of-each-one).
A project with no such task has none of the three.

## Working the amendment queue on a cadence

The third standing loop is the one that decides the [proposed
amendments](protected-paths-and-proposals.md#proposing-a-change-to-a-document-you-do-not-own). A developer that
finds a design wrong proposes the change and carries on; the proposal waits on
the architect's decision; and until something woke her for it, that happened
only when somebody opened her conversation. This
project stood at forty-four undecided proposals against the designs, the oldest
weeks old, before the pass existed.

`yoyo init` writes this entry into the generated configuration, commented out
and beside the two above, so a new project has it to uncomment rather than to
compose. **A project that has not uncommented it has no cadence over the
queue**, and no part of the harness supplies one on its behalf:

```yaml
recurring_tasks:
  architect-amendments:
    role: architect
    every: 6h
    enabled: true
    max_turns: 4
    prompt: |
      Work the changes other roles have proposed to your documents. The
      undecided ones are carried into this turn already, oldest first and at
      most ten a pass, and nothing else wakes you to decide them, so a queue
      nobody wakes you for is a queue nothing drains.
      Read the document each one names, and decide every one that is yours
      with the "amendment" action, approve or decline, with your reason. A
      change the wake says the operator decides is a change of fundamental
      intent: recommend approve, decline, or merge with another for it, with
      the reason, in the "recommendations" of your block. Deciding edits no
      document -- an approved change is then yours to make as a revision.
      Say in your summary how many you decided, how many you recommended to
      the operator, and how many wait behind them.
      When nothing is undecided, that is the report.
      Name every work item by what it is, with its identifier after it:
      "retiring the maintenance job (434.9)", never "434.9" on its own. An
      identifier alone is a defect -- nobody reading later knows the item.
```

What the pass produces is the architect's decisions on her own documents, and
recommendations on anything you decide. The harness puts the undecided
proposals in the wake, oldest first and at most ten a pass, and the batch closes
at the first proposal that would take the wake past its size bound. A proposal
she decides is put to her on every pass until she has decided it, whatever an
earlier pass said about it; one you decide that she already argued on an
earlier pass is not put again while it waits on you. Each decision she makes is
recorded on the proposal with the `amendment` action and said to you afterwards;
the firing's report in `yoyo sweeps` lists what she recommended.

**What she recommends to you reaches you once, as one decision list.** Each pass
that argued something you decide that is still undecided is a [finding that
needs your hand](../steps-only-you-can-take.md#where-a-finding-that-needs-your-hand-goes): it is
sent to you directly, tagged by member id, through the same operator-action
message every such finding uses, naming each proposal with what she recommends
and why, and it is not sent again. `yoyo status` names it on the needs-a-human
line — never folded into the count of things not named — until every proposal
in it is decided. A recommendation on a proposal its owner decides is in no
batch, because nothing about it is yours. Deciding the rest is yours, from the
same two verbs as before:

```sh
yoyo status                                     # each pass's batch waiting on you, and each undecided proposal
yoyo sweeps --task architect-amendments         # her reasons, pass by pass
yoyo amendment approve <id> --reason ...        # record the change as authorized
yoyo amendment decline <id> --reason ...        # turn it down, keeping why
```

A `merge` recommendation names the proposal it folds into; the record has no
merge of its own, so it is carried out as one approval and one decline whose
reason names the other. A proposal decided between her pass and your reading is
dropped from the batch wherever the batch is read — `yoyo status` derives it
from the sweep records and the amendment log together — so the batch is always
what you still have to decide rather than what she once said, and a batch whose
every proposal is decided stops being named. The same cadence works for the
Lead Product Manager over the product home, which is where the proposals you
decide arrive: changes to the brief or the goals that do not
say they are consistent with what those documents intend.

Whether the queue is draining is answered the way the pile's is: `yoyo status`
carries the undecided count and the oldest undecided proposal's age on every
reading, and names the queue on the needs-a-human line once that age passes a
week, as the move of whoever decides its oldest proposal — the owning role, or
you where that one is a change of fundamental intent. A queue this old says the
task is not keeping up, or is not enabled.
