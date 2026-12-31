---
id: blocked-list-and-problems
kind: guide
title: The Blocked list and the problems list
covers:
    - internal/readmodel/blockedgroups.go
    - internal/readmodel/problems.go
    - internal/readmodel/capacityblocked.go
    - internal/readmodel/capacityevidence.go
    - internal/readmodel/reportsline.go
    - internal/readmodel/addressedreports.go
checked_at: 2978daa42e4643fa002f5329f07f0dced23fedd7
built: built
parent: status-and-factory-health
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-21T01:16:22.912311Z
    reason: 'Brings the guide into line with status-and-factory-health: a wait asks nothing of a role, and the code leaves a forge-queued merge with passing checks off the problems list unless the operator owns it. The sentence saying every needs_human entry is listed is corrected, and three phrases the term check refused are put in plain words; nothing else changes.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-21T01:16:22.912311Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 38, for document-38.1 under the automatic approval policy
---
# The Blocked list and the problems list

Part of: overview > status-and-factory-health

This guide is for an operator, or a script, reading what `yoyo status` and the dashboard carry beside the four lines about what is waiting and what is wrong. It answers what each entry under `standing.needs_human` holds in `yoyo status --json`, what is parked or held on provider capacity under `standing.capacity_blocked` and when such a block clears early, what the one list of problems under `standing.problems` holds and how each entry is classed, and what the Blocked list printed under the four lines says: its groups by who or what each entry waits on, their order and counts, how epic mode changes them, and the list of reports not yet handled printed after it. The fourth line itself, Needs a human, is described in [what waits on you, and who owns it](what-waits-on-you.md#the-fourth-line-needs-a-human).

## What the JSON carries for what waits and what is wrong

Each entry under `standing.needs_human` is the thing waiting rather than a
sentence about it: its `kind`, from a closed set — `amendment`,
`conversation-carried-item`, `report`, `amendment-queue`, `owed-step`,
`publication`, `degraded-service`, `failing-task`, `config-mismatch`, `service-copies`, `hold`, `directive`,
`outage`, `stall`, `held-work`, `operator-action`, `product-decision`,
`human-gate`, `untraced-pass`, `factory-stall`, `tracker-unanswered`, `forge-certificate`,
`check-could-not-run`, `heavy-check-kept`, `blocked-on-a-human`,
`document-approval`, `unreadable-run`, `merge-queue-overdue`, `concern`,
`epic-step-not-taken`, `conversation-turn-too-large`, `unpublished-release-tag`, `low-disk-space`, `test-passed-on-rerun` — the `id`
of the record it is about (an amendment's, a
directive's, a run's, a work item's, a service's name, a recurring task's
name, the name of a step only a person can take, which switch a hold is: `operator`, `intake`, or
`capacity`, and for a `factory-stall` the moment the factory last did anything
and for a `tracker-unanswered` the moment listings began failing, and for a
`forge-certificate` the supervisor's pid and the moment its checks began failing, and for a
`check-could-not-run` the check's command, and for a `heavy-check-kept` the
permit holding the place, and for a `blocked-on-a-human` the work item, or the
record the entry cites where it names none, and for a `document-approval` the
conversation and the document's identifier there, as
`<conversation>/document-<turn>.<n>`, and for an `unreadable-run` the run, and
for a `merge-queue-overdue` the queue entry, as `yoyo status` names it, and
for a `concern` the conversation and the concern's identifier there, as
`<conversation>/c<turn>.<n>`, and for an `epic-step-not-taken` the key of the
step's event in the record of epic events, with the member as the work item, and
for a `conversation-turn-too-large` the conversation, and for an
`unpublished-release-tag` the tag, and for a `low-disk-space` the folders the
disk holds, such as `the state directory and the repository`, and for a
`test-passed-on-rerun` the test and its file, such as
`TestTheWatcherSeesTheWrite (internal/watch/watch_test.go)`), the
`mover`, who acts next, in the same closed vocabulary the
page counts by (`operator`, a role such as `architect`,
`development-manager`, or `program-manager`, `harness`, `forge`, `provider`, `nobody`, or
`unnamed-role`) — the owner the ownership registry (`internal/ownership`)
resolved for the record, never decided by the surface printing it — and
`ownership`, the registry's whole answer: the `owner`, the `reason` from the
operator's closed list where the owner is the operator and absent otherwise,
the `remedy` that ends the entry, and the `capability` that remedy needs, with
`owner_reason` beside it saying that reason in words. An entry the registry
cannot classify is the Lead Product Manager's with the remedy `classify this
entry`, never the operator's. Then comes the record itself, whole, under a
field named for the kind — `amendment`,
`directive`, `outage`, `stall`, `reports`, `service`, `failing_task`, `config_mismatch`, `service_copies`,
`owed_step`, `publication`, `held_work`, `amendment_queue` (with
`oldest_proposal`, whose decider is the one who acts next on the queue), `operator_action`,
`product_decision`, `human_gate`, `untraced_pass`, `factory_stall`,
`tracker_listings`, `unrun_check`, `rerun_passed_test` (the test, its file,
how many times it failed and then passed on its rerun and when it last did,
and the spell of them still going), `kept_heavy_check`, `blocked_on_a_human`
(the program manager's entry and the instance that wrote it),
`document_approval` (the document, the role and agent that wrote it, the
conversation and turn, what the write does and why, whether it states the
product's intent, `written_at`, since when it has waited, `waited`, how long,
and, on one waiting on a person, `room`: how many of its conversation's
places for waiting documents and how many of its bytes the documents there
waiting on a person take, beside how many are taken in all and the limits), and for a hold `operator_hold`, `intake_hold`, or
`capacity_hold`, whichever switch the `id` names. An `amendment` carries the
target document, the proposer's role, agent, run, and work item, the proposed
change, and why, none of it cut to a line. One proposed from a conversation has
that conversation's identifier under `proposed_in_conversation` beside it, and
the same identifier in the proposal's `run_id`. An entry about one admitted work
item — the carried item, the item a run was carrying, the item an amendment's
proposer was working on — names it under `work_item_id` as well; a carried
item carries its `executor` marker rather than a record of its own. A
`human-gate` entry names the item that declared the step under `work_item_id`,
and its `human_gate` carries the step's name and what the person has to do — or,
for a declaration nothing could read, what is wrong with it and no name. Two kinds
carry no `id`, because each is about a set rather than a record: `report` is
the pile, and `held-work` is how many items are in one of the two waits. The
`label` and the `what` and `whose` sentences are there beside them, derived
from those fields at the moment the answer is written rather than
stored, so a record and the line about it cannot disagree; a document whose
`what` says something its fields do not, whose `kind` or `mover` is outside
its vocabulary, or whose `mover` or `ownership` is not the registry's answer for
its record, is refused when the model reads it back. `said_what` and
`said_whose` are the same two sentences as the terminal prints them, with
[every work item with its priority, labels, and title](reporting/names-and-wording.md#every-work-item-with-its-priority-labels-and-title),
and are present only where that changes something; the dashboard shows those.

One thing is carried there that the four lines do not print: what is parked or
held on provider capacity, one run and one conversation at a time, under
`standing.capacity_blocked`. The hold above is every role refused at once; this
is each thing the provider has stopped on its own. `runs` lists each work item's
latest run that is either `waiting` — in flight and asleep on a recorded
deadline, still counted on the running line — or `capacity-blocked`, which is a
run the provider refused and the harness would not wait for. One stopped by a
usage limit resetting later than the maximum pause is on the development manager's
list of stopped runs and names the reset it refused to wait for. A usage-limit stop is listed too:
a run the provider refused on a usage limit naming a reset that is not in the
future, or on an overload that outlasted the pause budget, stopped with a
blocker on its item and its stop cause `usage-pause`, and its record keeps
which of the two refused it so this list can name it. It names no reset,
because the run took no wait. On the attention line it is the stopped item
waiting on the development manager; it does not count toward the hold over
every role, which reads only runs still asleep on a deadline. Each says what refused it, since when, the reset it is
waiting out or none, how much of `execution.usage_limit_max_pause` it has spent
(`waited_seconds`), whether its change is preserved, and what a person can do about it — for a
waiting run, that nothing needs doing. `conversations` lists each conversation
the provider is still refusing, read from
[the refusals recorded outside a run](waiting-out-a-provider-or-network.md#a-provider-refusal-outside-a-run): one
entry per conversation however many turns were stopped, since the earliest
standing refusal, until the latest reset any of them named, with the turns an
alternate served through not counted. **A block clears before its reset on
evidence the limit lifted.** A turn or a run the provider served on the same
account and model after a refusal was recorded clears that refusal, so a
conversation whose every refusal came before such a turn is not listed, and a
run the provider stopped is not listed once its account and model have been
served since it stopped; a run still asleep on its deadline stays listed as
`waiting`, because it is, and `yoyo resume <item>` asks now. A conversation that
is no longer its role's current one — replaced, as the development manager's
once was — is never listed, and its refusals count
toward no hold. [A watch session inside a recorded
window](waiting-out-a-provider-or-network.md#a-watch-session-inside-a-recorded-window) says how the served turn is
recorded; the dashboard's problems section, `yoyo status`, the channel's
provider-hold message, and the watch session's hold on intake all read this one
derivation. Where either the record of what was served or the conversation
records could not be read, nothing is cleared early by either of them, and the
failure is named in `runs_problem` and `conversations_problem` alike — the
evidence clears stopped runs as well as conversations, so both lists may be
longer than they would have been — and on the "Needs a human" line's
`needs_human_problem`, since the hold over every role reads the same evidence.

`standing.problems` is everything broken, stalled, blocked, or degraded as one
list, with the leftovers of finished work listed apart, which the dashboard's
problems section shows: the `needs_human` entries, the `factory_problems`
entries, and each run and conversation above, each said once, except the ones
that ask nothing of anybody. A wait is not a problem: a merge the forge has
queued whose checks are read and not failing is left off the list, unless the
operator is its owner, which keeps the operator's slice whole. Each carries its
`kind` (`broken`, `stalled`, `blocked`, `degraded`, or `leftover`), which the
dashboard says as `not working`, `stalled`, `waiting on a decision`, `slowed`,
or `cleanup after finished work`. A
`leftover` is a finished run's unfinished step or unmerged pull request whose
work item is closed, or whose run has a clean-up the maintenance pass handed
to the development manager and she has not stopped; it is never counted as
`stalled`, and it carries `leftover`, saying why, and `next_try`, when the
harness next tries a clean-up handed to her where it waits for its daily try.
A run whose every clean-up handed to her she stopped is left off the list. The
cleanups handed to her are `standing.handed_on_tasks`, and while one stands
its run's entry is the development manager's. Each entry also carries
the `identity` repeats fold onto, the attention `entry` it came from — whose
`mover` and `ownership` are the ownership registry's answer — `since` and
`latest` where the record keeps them, its `count`, its `cost` (`runs`,
`waiting`, `stood_seconds` where the start is known, and `money`, which reads
`not recorded`), `fixed_by` with `fixed_by_says` where an open item cites its
record, and the identifiers of its `sources`. The entries with `operator` as
their `mover` are exactly the `needs_human` entries with the operator as theirs.
`problems_problem` names every list it could not read whole.

A test that failed and then passed when the check ran it once more is counted
from the runs' own records under `standing.rerun_passed_tests`: each test by
its `name` and `file`, how many `times` the kept records hold it doing so,
when it last did (`last_at`, on `last_run_id`), and the `spell` still going,
from `spell_since`, in which each time was within seven days of the one
before and the latest is within seven days of the reading. A test whose
spell holds three times within seven days is `recurring`: it is a
`test-passed-on-rerun` entry on `needs_human`, the development manager's, and
a `degraded` problem, said as slowed, naming the test, its file, how many
times, and the last time in local time with the zone named. It ends once seven
days pass without the test doing it again, and a later time starts a new
spell rather than bringing back the old one. Nothing yet records a fix as
being for a named test, so a fix landing does not end it sooner. None of this
touches the hold on new work: the check counted as passed, so no run stopped.
A run waiting on a login or a network is
not capacity and is not here; the outage banner says it. Both lists are always
present, and each says under `runs_problem` or `conversations_problem` when
its records could not be read rather than reporting an empty list. It is not
printed as a fifth line: it is the read model's capacity query, carried for the
dashboard's problems section, which lists each entry as slowed, and for scripts.

## The Blocked list in groups

Under the four lines, `yoyo status` prints the Blocked list: the problems of
kind `blocked` other than reports not yet handled, in groups by who or what
each waits on, as
[the dashboard design's section on the Blocked list in groups](../designs/dashboard-design.md#the-blocked-list-in-groups)
rules. It holds only work waiting on a decision or on other work: a report not
yet handled is never in it or its count, in epic mode or out of it, and is in
[the list of reports not yet handled](#reports-not-yet-handled) printed after
it, unless it is yours with a step to take. The groups come in this order, and
each entry is in exactly one:

1. **Waiting on you**: what you can move now. Each entry says what you can
   do: the command to type, whole, and what it does; or, for a question, every
   answer it takes, each with its command and what it causes. An entry leaves
   this group at the first reading after your answer is recorded. This group is
   always printed, and reads `Nothing waits on you` when it is empty. Its count
   is the count of the dashboard's first section and the link to it in its
   header, and of the summary's "Needs your decision", for the entries the
   Blocked list holds, and none of them counts an entry that offers you no
   step. A document a role wrote that waits only on your approval is here
   with its approve and decline, though the decision stays the role's: on the
   "Needs a human" line it is under *A role's decision that needs your hand*
   and counted there rather than in *Yours to decide*, so that line's own
   count is this group's less those documents. Any other decision of a
   role's that needs your hand stays under that role below, counted, and is
   never put outside the open epics.
2. **Waiting on the Lead Product Manager**, **the architect**, and **the
   development manager**, then one group for each program manager instance,
   then one for any other part a record names, such as GitHub. While epic mode
   is on, an entry is under one of these roles only where the list of epic
   events starts that role's pass for it; a program manager is woken for
   nothing then, so its entry is under the Lead Product Manager where she is
   woken for it. Once two passes of a role end without settling an event, no
   more passes of that role start for it: the event moves to the Lead Product
   Manager, and after two of hers it is shown on status and wakes nobody. From
   then on an entry about it is no longer under the role whose passes ran out.
   An entry no role's pass will start for is under **Outside the
   open epics** when it names no member of an open epic, and under **Waiting on
   a fault in the harness** when it does.
3. **Waiting on other work**: one entry for each item whose stopped run the
   development manager decided to wait on another item for, naming that item,
   such as `ex-5 waits on ex-9, which is not finished`. Once it is closed, the
   stopped item goes back to her for a decision.
4. **Waiting on a fault in the harness**: what the harness has to fix; while
   epic mode is on, any entry inside an open epic whose role nothing will wake
   for it, which says `This waits on the <role>, but nothing will start the
   <role>'s pass for it; the harness has to be fixed`; and any
   entry that names you but offers no step you can take, or asks a question and
   offers fewer answers than it takes. Such an entry says `This names you, but
   offers no step you can take; the harness has to be fixed`. It is placed here
   before anything is placed outside the open epics, so a fault is always
   counted. It is also listed among the **broken** problems, carrying that
   sentence as `no_step`, and it is never counted as waiting on you: the "Needs
   a human" line prints it under `Waiting on a fault in the harness`, and the
   summary lists it under "Blocked" as waiting on a fault in the harness. An
   entry here that nothing will wake its role for is likewise listed among the
   **broken** problems on the dashboard and in `yoyo status --json`, carrying
   its sentence as `not_woken`; it leaves that list on the first reading after
   it leaves this group, and with epic mode off it is never listed there.
5. **Outside the open epics**, only while epic mode is on: every entry for
   work in no open epic, and every entry naming no work item that no role's
   pass will start for, except one in your group, with the sentence `Nothing
   here starts until it is added to an open epic, or epic mode is turned off.`
   These are not counted as blocked, here, on the dashboard, or in the
   summary, and their count is said once, beside this group's name. The "Needs
   a human" line leaves them out of every head by owner and prints one line,
   `Outside the open epics (N), not counted as waiting on anybody`, with the
   group's sentence; the dashboard's list of everything waiting leaves them
   out the same way, and each such entry in `needs_human` carries
   `outside_epics: true`. Every place that says how many are outside says this
   group's count, on the dashboard and in `yoyo status` alike, although the
   group can hold entries `needs_human` does not carry. Whether an item is outside is the same rule that decides whether it
   may start, and whether a role will be woken is the list of epic events that
   starts passes. An open epic is never an entry of its own.

Within a group the entry that has waited longest comes first. A terminal cannot
fold a list, so each group is one line with its name and count, and only your
group's entries are printed under it:

```text
Blocked (12, not counting 74 outside the open epics):
  >> Waiting on you: 1 <<
    - all harness activity is held, since 2026-12-02 10:00 PST — the operator's — nothing runs until `yoyo resume` lifts it
      Type `yoyo resume`: lifts your hold, so the harness starts work again
  Waiting on the architect: 10
  Waiting on the development manager: 1
  Outside the open epics: 74 — Nothing here starts until it is added to an open epic, or epic mode is turned off.
Reports not yet handled: 2, not counting 20 outside the open epics
  For the development manager: 2
  Outside the open epics: 20 — These start no pass while epic mode is on: each names no work in an open epic and is not critical. They are read when epic mode is turned off, or when what they name joins an open epic.
```

### Reports not yet handled

After the Blocked list, `yoyo status` prints `Reports not yet handled: N`, then
one line for each of its groups with its name and count: **For the Lead
Product Manager**, which also holds the reports addressed to no role and the
pile's own entry, **For the architect**, **For the development manager**, **For
a program manager**, and, only while epic mode is on, **Outside the open
epics**. With epic mode off every report is under the role it is for and
counted. While epic mode is on, a report is under its role only where the list
of epic events starts that role's pass for it, in practice a report naming
work in an open epic; a critical report starts a pass of its role whatever it
names, so it is always under its role and counted. Every other report is in
the group outside the open epics, under its sentence, and is not counted in N.
Within a group critical reports come first, marked `critical:`, then the rest,
the longest waiting first. A report is never worded or counted as blocked: the
summary's "Blocked" leaves reports out, and the "Needs a human" line prints the
reports outside the open epics as one line of their own, `Reports outside the
open epics (N), not counted as waiting on anybody`.

`yoyo status --blocked` prints every entry of every group of both lists.
`yoyo status --json` carries the reports' groups as `standing.report_groups`,
shaped as the Blocked list's groups are, with `critical: true` on a critical
report, and the Blocked list's groups as `standing.blocked_groups`: each with its `key`,
`name`, `says` where it has a sentence, `count`, `counted` (whether its count
is in the Blocked count), and its `entries`, each naming the problem in
`standing.problems` by its `identity`, with the `step` on an entry of your
group, `decision` where the dashboard's decisions window decides it,
`waits_on` on an entry waiting on other work, `not_woken` on an entry inside
an open epic whose role nothing will wake, and `no_step` on an entry that
names you and offers none, and `on_item_row` on an entry of another group than
yours about one unfinished work item. An entry in `needs_human` that names you and offers
no step carries `no_step: true`. The dashboard draws the same groups from the
same answer, but leaves each entry with `on_item_row` to that item's row and
card, and on an entry of your group that the decisions window decides
it puts that window's controls: **Approve**, **Decline**, and **Ask about it
first**, or, for a question a role asked you, **Answer it** and **Ask about it
first**. Each opens the window on that decision at that step.
