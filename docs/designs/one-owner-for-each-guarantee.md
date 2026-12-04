---
id: one-owner-for-each-guarantee
kind: design
title: 'Guarantees the whole system relies on: one owning component and one way in for each, checked in make test, moved onto one path at a time'
supports:
    - v1-goals
covers:
    - internal/runstate
    - internal/budget
    - internal/cost
    - internal/followup
    - internal/beads
    - internal/checks
    - internal/maincheck
    - internal/developerslot
checked_at: 6d16a72a449539af0e845dce29c5ea9dcea61bdf
status: active
revisions:
    - action: created
      by: architect
      at: 2026-10-25T16:01:05.958007Z
      reason: 'yoyodyne-ifd.428.127: the operator''s direction of October 25 that the guarantees the whole system relies on become one coherent system. Names eight guarantees, each with one owning component and one way in; the check in make test for each, with a list of bypasses that may only shrink; fourteen migration items in the outside review''s order; how forward progress fits; how each of the five items waiting on design is built; and the invariant this warrants. Written from reads at main 8a4317dd.'
    - action: amended
      by: architect
      at: 2026-10-25T17:58:45.787484Z
      reason: 'yoyodyne-ifd.428.127: adds checks as guarantee 9 at the operator''s direction of October 25 (owner, way in, check in make test, and the five things it takes in) and places its seven migration items second, after storage and admission; heavy check permits move into the same reservation as developer slots. Records the ruling on the race check policy (yoyodyne-ifd.428.126.6.1.1) as this repository''s application of guarantee 9, including the macOS race coverage and where it runs. Existing migration numbers are kept so items citing them stay right. Written from reads at main 0ef00fa8.'
    - action: amended
      by: architect
      at: 2026-10-25T19:34:50.476511Z
      reason: 'Brings race point 3 into line with the revision of choosing checks by change sent for the race-check item (yoyodyne-ifd.428.126.6.3): the local full race check on the merge candidate is dropped only once integration through the merge queue is on, as the Lead Product Manager decided on October 25; only the forge''s merge queue meets the second condition; and forge settings that cannot be read run the check locally. Names the three cases for what verifies the merge candidate in full, the same as that design. Points 1, 2 and 4 are unchanged. Written from a read at main 08be9d12.'
    - action: amended
      by: architect
      at: 2026-11-09T12:24:07.492529Z
      reason: 'Brings race point 3 into line with choosing checks by change as revised on November 8 (document-2501.1, answering amendment-ce54085e): the harness''s own merge queue''s whole run over exactly the commit that lands now verifies the merge candidate for the race check, read from the harness''s own records, and point 3 names the same four cases as that design. Points 1, 2 and 4, the macOS paragraphs and the weekly measures are unchanged. Three passages elsewhere in this design that still name only the forge''s queue follow with the design for the queue''s pace. Read whole at main bbdc919a.'
    - action: amended
      by: architect
      at: 2026-11-19T19:32:40.572051Z
      reason: 'Ruling on the run on main every four hours (race point 4), asked for by yoyodyne-fgkk: a failure runs only its failing tests once more on the same commit; a test that then passes is reported at warning with both results, one that fails again at critical as before, and a test that does this twice in seven days at critical. Every other paragraph of the section is unchanged. The merge-queue pace design''s decision 1 and this design''s reviewer line follow in their own revisions. Read whole at main 035882f4d009.'
    - action: amended
      by: architect
      at: 2026-11-19T22:50:31.304144Z
      reason: 'Brings the reviewer''s line on the run on main into line with race point 4 as revised on November 19: only the failing tests run once more on the same commit; a second failure, unnamed tests, or a second run that cannot run is critical; a pass the second time is a warning with both results; the same test doing this twice in seven days is critical; and a second-try pass leaves the last clean commit where it was. The other lines are unchanged. Migration item 21 follows in its own revision. Read whole at main 9783c9d5f.'
    - action: amended
      by: architect
      at: 2026-11-20T00:17:21.567336Z
      reason: 'yoyodyne-fgkk: brings the last two passages into line with race point 4 as ruled on November 19, 2026: the reviewer line in ''What a reviewer can check'' (also sent alone as document-3140.1, which this whole revision carries and supersedes) and migration item 21, which now names the single rerun of the failing tests on the same commit and the warning or critical report. Every other paragraph is copied unchanged from main 0b147f184ea0. Sent whole so the reviewer line cannot be lost if 3140.1 has not started.'
    - action: amended
      by: architect
      at: 2026-11-20T21:16:47.277639Z
      reason: 'yoyodyne-ifd.429.254: race point 4, the run on main every four hours, narrows to the race detector over the packages built only on macOS, because GitHub''s required race job already runs the whole make race on every commit that lands and on every push to main. Its schedule, the condition that main moved, its permit and its single rerun and reports are unchanged; it returns to the whole make race if GitHub''s race job stops being required or whole, and stops once the macOS CI job takes over. One build piece named. Read whole at main fc616859e.'
    - action: amended
      by: architect
      at: 2026-11-22T16:08:09.136141Z
      reason: 'From the design review against the code at main 828db957: race point 3''s harness queue case now matches choosing checks by change (declared list or GitHub''s required checks on the exact candidate, plus one of three race results), since the pace design moved the full race check out of the queue. Point 4 says the November 20 narrowing is not built, the whole make race runs until the parked build item lands, and the supervisor runs it itself. Points 1 and 2 say what is built. Read whole at 828db957.'
    - action: amended
      by: architect
      at: 2026-11-22T19:39:43.863862Z
      reason: 'From the architect''s review of every design against the code, read at main 697f81f62: each migration item now says what is built. Items 1, 5, 11 and 21 are built; 2, 7, 9 and 19 partly; 3, 6, 13 and 15 to 18 not built; the rest were not checked and say so. Item 13 names the guards found and why none of them is its check. Every item''s wording is otherwise unchanged. Read whole at main 1c494e218.'
    - action: amended
      by: architect
      at: 2026-11-22T20:27:30.770181Z
      reason: 'Brings the section on the invariant up to date: the invariant each-guarantee-has-one-owner was recorded on November 22, 2026, so the section points to it, says what it adds, and says the design and the invariant are revised together. The wait on recording invariants from the architect''s conversation and the ''until then'' line are removed. Every other section is unchanged. Read whole at main caed7e958.'
    - action: amended
      by: architect
      at: 2026-11-22T21:54:48.036746Z
      reason: 'From the architect''s review of every design against the code: the section on what this design rests on said no code was read, though the November 22 revisions read the code at 828db957 for the race check points and at 697f81f62 for migration statuses. It now lists those reads, the whole read of this design and its recorded invariant at caed7e958, and narrows what was not read to what nobody has read. Every other section is unchanged.'
    - action: amended
      by: architect
      at: 2026-11-23T16:56:46.184818Z
      reason: 'From the architect''s review of every design against the code, read at main 4e6572cd9: item 3''s check is built beside item 2''s and only its one function is not; a listed save made while holding the run''s lease is not a defect, and the list stays if only such saves and the test stores remain; item 13 names the shared listing files now in internal/beads; items 17 and 21 match the race check points as ruled; three differences in order, not two. Every other sentence is unchanged.'
    - action: amended
      by: architect
      at: 2026-11-23T22:33:28.592922Z
      reason: 'From the design review against the code, read at main e4ebef1ccbe7, answering the review that returned document-3708.1: the sharing of listings is built in the tracker client and the scheduler''s layer within one pull stays. The section now names the two passages that still say otherwise, migration item 13 and the list of what was not read, decides over both, and says what remains of item 13; each follows in its own revision. Adds the ruling that optional tracker abilities are methods of one interface with a not supported error.'
    - action: amended
      by: architect
      at: 2026-11-24T01:32:30.100238Z
      reason: 'Answers the review that returned document-3791.1. Guarantee 7 no longer describes what migration item 13 and the list of what was not read say: it decides over any passage about tracker listings that differs, which is true before and after each is corrected. It names the three things left of item 13, and says the status reading was looked for and not settled. Item 13 follows in the next revision, then the list of what was not read. Read whole at main b991d2000319; no code was read again.'
    - action: amended
      by: architect
      at: 2026-12-03T23:30:00.915758Z
      reason: 'yoyodyne-ihd7.8: adds the list of code this design describes, the packages that own its guarantees as read at main 11140936a4: run records and the reservation, the budget for each message, cost, follow-ups, the tracker client, checks, the main branch check, and developer slots. The section''s text is copied unchanged.'
    - action: amended
      by: architect
      at: 2026-12-04T19:20:32.53443Z
      reason: 'Point 13 of the design corrections item (yoyodyne-jaxl), reviewer report ea703ac0. Read at main cdd64b82: since yoyodyne-ifd.429.221 (November 27) the harness itself adds the packages that import a changed one, by reading Go import lines in internal/checks/narrow.go, so point 1''s ''not built'' was stale and the section''s claim that it adds nothing about Go to the harness is not true of today''s code. The macOS race target and its drift test are built (yoyodyne-ifd.429.256); the configuration change is not. Rulings unchanged; only what is built is corrected.'
    - action: amended
      by: architect
      at: 2026-12-04T20:11:55.275922Z
      reason: 'yoyodyne-jaxl: item 21''s status line said the narrowing of point 4 is not built; at main 233d0496 the make race-macos target is built (yoyodyne-ifd.429.256) and only main_checks still names make race, as the race check section above already says. Only that line changes.'
    - action: amended
      by: architect
      at: 2026-12-04T21:27:55.395356Z
      reason: 'yoyodyne-jaxl, report 385276ab: point 4 said the run on main happens every four hours and that whether its interval is a setting was not read. At main 6d16a72a it is the setting execution.main_check_interval, four hours by default, and this repository sets it to 24 hours at the operator''s direction of November 24, 2026. The passage also now says that reading GitHub''s result for main''s head (yoyodyne-ifd.429.306) is built, and that this repository names no such check yet. Nothing else in the section changes.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-10-25T16:01:05.958007Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1714, for document-1714.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-10-25T17:58:45.787484Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1728, for document-1728.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-10-25T19:34:50.476511Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1738, for document-1738.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-11-09T12:24:07.492529Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2526, for document-2526.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 4
      by: harness
      at: 2026-11-19T19:32:40.572051Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3131, for document-3131.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 5
      by: harness
      at: 2026-11-19T22:50:31.304144Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3140, for document-3140.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 6
      by: harness
      at: 2026-11-20T00:17:21.567336Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3142, for document-3142.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 7
      by: harness
      at: 2026-11-20T21:16:47.277639Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3235, for document-3235.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 8
      by: harness
      at: 2026-11-22T16:08:09.136141Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3469, for document-3469.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 9
      by: harness
      at: 2026-11-22T19:39:43.863862Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3530, for document-3530.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 10
      by: harness
      at: 2026-11-22T20:27:30.770181Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3539, for document-3539.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 11
      by: harness
      at: 2026-11-22T21:54:48.036746Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3541, for document-3541.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 12
      by: harness
      at: 2026-11-23T16:56:46.184818Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3703, for document-3703.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 13
      by: harness
      at: 2026-11-23T22:33:28.592922Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3749, for document-3749.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 14
      by: harness
      at: 2026-11-24T01:32:30.100238Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3793, for document-3793.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 15
      by: harness
      at: 2026-12-03T23:30:00.915758Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4992, for document-4992.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 16
      by: harness
      at: 2026-12-04T19:20:32.53443Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5146, for document-5146.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 17
      by: harness
      at: 2026-12-04T20:11:55.275922Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5154, for document-5154.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 18
      by: harness
      at: 2026-12-04T21:27:55.395356Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5159, for document-5159.1 under the automatic approval policy
---
# Guarantees the whole system relies on: one owning component and one way in for each

## What this is for

Serves the autonomy goal. On October 25 the operator asked for the guarantees the whole system relies on to become one coherent system (yoyodyne-ifd.428.126). The same day he added checks to them, and asked that checks move second, right after storage and admission, because they are the largest lever on throughput and machine load.

The product leadership review of October 14 and the outside code review of October 25 found the same thing: a guarantee meant to hold everywhere is implemented separately in each execution path, and the copies now disagree. The review traced, among others:

- four paths that load a run record, do other work, and save the whole record back, so a field another writer changed in between is lost (yoyodyne-ifd.428.116);
- fresh dispatch reserving a developer slot under a lock, while recovery paths read the free slots and mark a run live later, so two starts can take one slot (yoyodyne-ifd.428.117);
- the log, run and health tools ending a conversation when their limit is spent, while the repository read, research and recovery tools let it take another paid turn (yoyodyne-ifd.428.118);
- checks decided across four designs and about ten files in `internal/orchestrator`, each with its own rule for what runs, how long it may take and when a result is kept.

Each copy was right where it was written and wrong as a whole, because nothing said which code owns the guarantee. This design names, for each guarantee:

- the one component that owns it and the one way in;
- the check run by `make test` that refuses code going around it;
- the order the execution paths move onto it;
- for each item waiting on design, how it is built.

## What it rests on, and what was not read

The design was first written from reads at two commits, and later revisions read more. Each list below says when its reads were made.

Read whole at commit 8a4317dd, when the design was first written:

- [fewer lifecycle states](fewer-lifecycle-states.md);
- [follow-ups](follow-ups.md);
- [forward progress](forward-progress.md);
- [how internal/orchestrator is split](orchestrator-boundaries.md);
- the items for this design and its parent, and for the run record (yoyodyne-ifd.428.116), the reservation (yoyodyne-ifd.428.117), the message budget (yoyodyne-ifd.428.118), bounded reads (yoyodyne-ifd.428.119) and the priced ending (yoyodyne-ifd.428.121);
- the names of the files in `internal`, `internal/runstate`, `internal/workflow`, `internal/developerslot` and `internal/execution`.

Read whole at commit 0ef00fa8, for guarantee 9:

- [checks on CI](checks-on-ci.md);
- [choosing checks by change](choosing-checks-by-change.md);
- [repeated checks](repeated-checks.md);
- [capacity for heavy checks](heavy-check-capacity.md);
- the item for the race check policy (yoyodyne-ifd.428.126.6.1.1), with its measurements of October 20 to 25.

Code read on November 22, 2026, in the architect's review of every design against the code:

- at commit 828db957, for the four race check points: what runs before review, what verifies the merge candidate in the harness's own merge queue, and what runs on main every four hours and who starts it;
- at commit 697f81f62, for what is built of each migration item: the run store and the check that lists the places still saving a whole run record, the reservation that makes a run live, the record and lock that hold permits for heavy checks, the parsing of cost events in `internal/cost`, the index of run records, and the guards and tests in the scripts directory, the run store, the conformance and separation packages and `internal/beads` that migration item 13 describes.

Read whole at commit caed7e958, on November 22, 2026: this design, and the invariant recorded from it, [each guarantee has one owner](../decisions/invariants/each-guarantee-has-one-owner.md).

Not read:

- the code behind the migration items whose status says it was not checked: items 4, 8, 10, 12, 14 and 20, and whether the shared listings of item 13 have moved into `internal/beads`;
- the files in `internal/orchestrator` that run checks today, beyond what the race check points needed;
- the tools of the conversation loop one by one, so which still keep a limit of their own;
- `internal/developerslot` and the provider adapters.

Where this design says how the code behaves today and no read above covers it, it takes that from the items, which cite the outside review at revision ddef0b1e. Each build item reads the code it changes first. Where the code holds a copy of a guarantee this design does not name, the item stops and the architect is asked.

## The rule

A guarantee here is a rule that has to hold whichever path is running: a fresh run, a continuation, the carrying out of a decision, a reconciliation, a conversation, a surface. For each one:

1. One component owns it, and the rule is written once, there.
2. Code outside the component reaches it only through its way in. Where a type can make going around it impossible, the way in is a type. Otherwise it is a function, and a check in `make test` refuses calls that go around it.
3. A change that needs the guarantee to behave differently changes the component, never a copy beside it.

No new package collects the guarantees. Each lives with the records it protects, in the packages [how internal/orchestrator is split](orchestrator-boundaries.md) already names, so a guarantee is never kept apart from its data.

The guarantees are numbered in the order they were written down. The numbers name them and do not set the order of migration, which is its own section below.

## The guarantees

### 1. A run record has one writer at a time, and no change is lost

Owner: the run store in `internal/runstate`.

Way in: narrow updates. Each changes only its own fields, under the run's write lock, against the record as stored at that moment. Examples: record integration evidence, record cleanup progress, mark a pull request superseded, record a merge queue retirement, record a transfer, record a stop, record a decision. The migration finds the rest.

A save of the whole record stays only for the holder of the run's lease, and carries the version it loaded. The store refuses a save whose version is no longer current, naming the run and the fields that differ. A refused save returns an error the caller must handle; discarding it is a defect the check below finds.

Decided: both, as the item asked. A version check alone would turn every lost update into a refusal and leave each caller to retry by hand, which is the copied logic this design ends. Narrow updates alone would leave the whole save open to the next path that reaches for it. Narrow updates make the common case safe, and the version check catches what is left.

The same rule covers every other store in the harness's state directory that replaces whole records, each moved by its own migration item: the merge queue records, the list of stopped runs waiting on the development manager, and triage decisions. The follow-up store is built to this rule from its first piece.

### 2. A run moves between states only through one function

Owner: `internal/runstate`, in the functions that read meaning from the record.

Way in: one function. It takes the run's saved status and step and the change asked for, refuses a change that is not allowed, and writes an allowed one as a narrow update under guarantee 1. The one function that chooses where a stopped run resumes, which slice 5 of [stopped run recovery](stopped-run-recovery.md) builds (yoyodyne-ifd.428.99.6), is part of it. The states it moves between are the ones [fewer lifecycle states](fewer-lifecycle-states.md) leaves; it adds none.

The workflow graph binds to this function. Until the graph runs the pipeline, its position is worked out from the run record and never kept beside it as a second answer. The ruling on whether the graph runs the pipeline (yoyodyne-ifd.428.123) is recorded in [configurable workflows](configurable-workflows.md) against this.

### 3. Every start, and every heavy check, takes capacity through one reservation

Owner: `internal/runstate`, where counting what is free moves under [how internal/orchestrator is split](orchestrator-boundaries.md), beside `Store.ReclaimSlot` and `CapacityError`.

Way in: one reservation, taken under the shared reservation lock, that checks a place is free and records it as taken by a named run in the same act.

- Making a run live takes the reservation as an argument, so a start without one does not compile.
- A start refused after reserving gives the reservation back in the same act.
- Fresh dispatch, every continuation, the carrying out of every decision, integration resumption and the limited reclaim all go through it. None of them reads the free slots and acts later.

`internal/developerslot` keeps describing the slots and their tags. If it already counts what is free, the first build item moves that count into the reservation and says so.

This changes operation 4 of the shared continuation operations in [how internal/orchestrator is split](orchestrator-boundaries.md): it reserves the slot rather than reading it. A slot that is not free is still a wait, not a refusal.

Permits for heavy checks are taken through the same reservation, under the same lock, as developer slots (migration item 6). The two stay separate counts with separate limits, as [capacity for heavy checks](heavy-check-capacity.md) says, and everything else in that design is unchanged: its four states of a permit, its release only once the process group is empty, its order of granting, and its recovery after a restart. A run waiting for a permit keeps its developer slot, so the two are never asked for in the same act. Until item 6 lands, permits keep their own lock.

### 4. Every further paid call or recovery act is decided by one budget

Owner: a new package, `internal/budget`, created by the first item that uses it.

Way in: one decision. It takes what has been spent and the limits that apply, and says whether one more may be taken, with the reason in ordinary words when it may not. It keeps no store of its own: what has been spent stays on the records that hold it today.

It decides three kinds of thing:

- **A paid conversation turn.**
  - Each message has one budget: provider turns and elapsed time, and spend where the provider reports it.
  - After any tool's limit is spent, the message ends with one closing turn and no more. That is what the log, run and health tools already do. The repository read, research and recovery tools, and every tool added later, go through the same decision.
  - The limits are numeric limits the development manager sets under section 6 of [portable agent configuration](portable-agent-configuration.md).
  - The conversation loop takes a provider turn only with a permission the decision returns, so a turn taken without asking does not compile.
- **A repair, a rerun, a merge armed again, and the harness's own continues.**
  - The item's recovery budget stays on the run record.
  - The decision whether one more may be spent moves here, with a grant and an attempt counted in one unit (yoyodyne-ifd.428.86).
  - The rule in [forward progress](forward-progress.md) that the same act is not taken a third time on the same failure is one of its limits, and so is the limit on the harness's own continues each hour.
- **A retry in place at a boundary.** Each boundary's window stays as [recoverable and terminal failures](recoverable-and-terminal-failures.md) sets it. The decision to retry inside it moves here, one boundary at a time, last.

A rerun of a check is not a recovery act and is not decided here. When a check is run again is guarantee 9's.

### 5. A step counts as done only on its recorded evidence, and cost is known by one rule

Owner: for steps, the narrow update that records the step, under guarantee 1. For cost, `internal/cost`.

Way in:

- A step is done when its narrow update has been written and read back. Integration still needs evidence bound to the reviewed revision, as the invariant on that says. This guarantee adds only that the evidence is written by one update, not assembled by each path.
- A check result is evidence of this kind. What a result proves, and the record it is written into, is guarantee 9's; this guarantee writes it, and nothing else assembles it.
- Each provider adapter returns the best result it has together with any error, so a priced ending is kept when later output is malformed. This is a change to the adapter contract in [provider adapters and endpoints](provider-adapters-and-endpoints.md).
- `internal/cost` alone parses cost events and decides whether a total is complete. Stream spend reporting and the pricing of each item both call it. A total missing evidence is marked incomplete and says what is missing. No event is skipped silently.

### 6. Every wait, every hold and the brake are follow-ups

Owner: the follow-up store, as [follow-ups](follow-ups.md) and [fewer lifecycle states](fewer-lifecycle-states.md) already rule.

Way in: the act that leaves something waiting writes its follow-up in the same act.

- Holds and the brake become follow-ups in the order of folding that fewer lifecycle states sets. The brake keeps only its count of stops and the spacing of trial runs.
- Re-checking a hold whose cause a command can confirm (yoyodyne-ifd.432.25.19) is piece 2 of follow-ups.
- The one registry of waiting entries (yoyodyne-ifd.432.25) is how each is shown.

Nothing here changes those designs. Their build pieces are the migration for this guarantee and are not repeated below.

### 7. The tracker is reached through one client

Owner: `internal/beads`.

Way in: the client, which is the only code that runs the tracker's command. It:

- carries each call's time limit;
- records how long a call that ran past its limit took and what held the store (yoyodyne-ifd.433.49);
- shares a listing between its users.

The sharing is built, in `internal/beads/sharedlistings.go`, as read at main e4ebef1ccbe7 on November 23, 2026:

- Each process keeps, for each store, one listing of the unfinished items and one of what is ready. A caller is answered from a listing while it is younger than 30 seconds and nothing the process wrote has cleared it. A caller that arrives while a listing is being read waits for that read.
- A listing of one or several unfinished statuses is read out of the first. A listing that names closed work, or every status, is made afresh.
- Every command that is not a read clears both listings, before it runs and again once it has ended.
- A listing that fails is handed to the callers that waited for it and is not kept.

A write made by another process does not clear this process's listings, so nothing on the way to a write is decided from a shared listing. Code about to change an item reads that item, or lists, afresh first. This is a rule for every caller, and not only for the ones that keep it today.

The scheduler keeps a second layer of its own, in `internal/orchestrator/cyclelistings.go` (yoyodyne-ifd.433.45), read at the same commit. It gives every part of one pull the same answer, failures included, so a listing that failed is not asked for again in the same pull. That is a different question from the client's, which is how old an answer may be, so the layer stays. It makes its listings only through the client. This replaces the statement in an earlier revision of this section that the layer would move into the client.

Wherever another passage of this design about tracker listings differs from this section, migration item 13 and the list of what was not read included, this section decides. Three things remain for migration item 13 to settle:

- the check that nothing outside the client runs the tracker's command;
- the ruling below on optional abilities;
- whether the status reading makes its listings only through the client. This was looked for on November 23, 2026 and not settled, and the build item reads it first.

**A tracker's optional abilities are methods of one interface.** The scheduler finds out whether a tracker can list several statuses at once by testing whether it also satisfies a second interface. A wrapper around the client that leaves the method out loses the ability, and nothing says so. So each ability a tracker may lack becomes a method of the one interface its callers hold, and a tracker that lacks it returns an error saying it is not supported. The caller reads that error and takes its other way, such as asking once for each status. Any other error is a failure, as it is now. A wrapper that leaves a method out then does not compile. Ruled on November 23, 2026; not built at main e4ebef1ccbe7. Keeping the second interface and testing each wrapper for it was rejected, because the next wrapper has to remember the test.

### 8. Routine reads never walk all kept history

Owner: for run records, the run store. For event streams, `internal/cost`.

Way in:

- **A durable index of run records:** active runs, outstanding work, and the runs of each item.
  - The run store writes it in the same act as every narrow update under guarantee 1, and rebuilds it from the records when it is missing or older than the store.
  - The scheduler, the reservation, the read model and the health observation read the index, never every record.
  - The reservation lock never covers reading a record outside the index's answer, so an unreadable old record cannot hold it. An unreadable record is reported and skipped, as yoyodyne-6d1 builds.
- **Spend for completed event streams is added up once,** when a stream completes, and kept. The spend query reads only what its date window needs.
- **A dashboard reading builds one index of records,** and every section reads it.

Decided: this index does not also serve the tracker side (yoyodyne-ifd.432.46). The two read different records written by different writers, and one index over both would need two writers, which [fewer lifecycle states](fewer-lifecycle-states.md) refuses. They follow the same rule: each is kept up to date by the one writer of what it indexes, and neither is rebuilt on every read.

All history is kept. Where ownership of a run is uncertain, the harness stays conservative, as [fresh factory health](fresh-factory-health-and-preserved-run-recovery.md) says.

### 9. What a change's checks are, and what their results prove, is decided in one place

Owner: `internal/checks`.

Way in: two things, and nothing else launches a configured check or decides about one.

- **One plan.** For a run at a stage, the plan says which declared checks run, whether each runs whole, narrowed or not at all, and where: on this machine, or on the forge as [checks on CI](checks-on-ci.md) says. Each choice carries its reason. The selection policy of [choosing checks by change](choosing-checks-by-change.md) is how the plan narrows, and its list of when the whole suite runs still holds: when in doubt, everything runs.
- **One runner.** The runner launches only what a plan names, in its own process group, with a permit taken under guarantee 3 where the check is heavy. It applies the time limit, starting at launch and scaled for machine load as the capacity design says. The stage limit is a numeric limit the development manager sets under section 6 of [portable agent configuration](portable-agent-configuration.md). The limit returns to 60 minutes once the narrowed race check below has landed (yoyodyne-g9g).

What a result proves:

- A result is evidence only as the checks component records it, through a narrow update under guarantee 5. It names the commit, the check's definition and the digest of what declares it, the toolchain, the platform and the relevant settings, which are the five things [repeated checks](repeated-checks.md) requires for two runs to be the same run. A result read from the forge is recorded the same way, for the exact commit.
- A revision none of whose configured checks ran is not integrated. A check that could not run counts only beside at least one that ran and passed. This takes in the rule from yoyodyne-44j and the ruling on checks that could not run (yoyodyne-1m3).
- A check whose finish record failed to save is reported, and counts as not finished until its record is written. It is never dropped (yoyodyne-ifd.429.77).

When a result is kept, and when a check runs again:

- A result is kept for a later commit only where the commits are the same run under repeated checks. It is also kept where the project's analyser says, with complete evidence, that nothing the check covers changed between the commit that passed and the later one. When the target branch has moved, the comparison is made on the change combined with the new target branch. Any doubt runs the check.
- A failure confined to tests the change does not touch is run once more on the same commit, before any repair attempt is spent, with both results kept (yoyodyne-ifd.429.87).
- A check stopped by its time limit is unfinished, not failed, and is run again at most twice within three times its limit, each run with its own permit, as the capacity design says.
- Every other rerun is the plan's to decide, never a path's.

The measured limits for heavy checks (yoyodyne-ifd.429.48) apply on every execution path because every path launches checks through the runner. They are set by the development manager under section 6.

Keeping a result across commits by the analyser's answer is new. It rolls out through the same shadow period and switch as narrowing does under choosing checks by change: the result is computed and the check runs anyway until 50 shadow runs show no miss.

#### How this repository applies it: the race check

This is the ruling on the race check policy (yoyodyne-ifd.428.126.6.1.1). It is this repository's declaration under the rules above, and as ruled it adds nothing about Go to the harness. Today's code does not yet meet that: the packages a change touches and the packages that import them are worked out by Go-specific code inside the harness, as point 1 says, and moving that out is a build piece of [choosing checks by change](choosing-checks-by-change.md).

Measured October 20 to 25, the single `make race` permit was busy 72% of 130 hours, 80 of 249 race checks waited more than 10 minutes, and each item ran the full race check about 4.2 times on this machine. Each of the four points below is decided. What of each is built today is said with it; where this section and [choosing checks by change](choosing-checks-by-change.md) differ about what runs today, that design's section on what runs today is the account, and this section is to be brought into line with it.

1. **Before review: accepted.** `make race` runs only on the packages the change touches and the packages that depend on them, from the module's import graph, through the Go analyser this repository declares. It runs only when Go code changed. Go code changed means any of these:
   - a `.go` file;
   - `go.mod` or `go.sum`;
   - a file built only for some platforms or build tags;
   - any file a test reads by embedding it or as test data.
   A path the analyser cannot place runs the whole race check. Formatting and vet still run on every change.
   Built in effect, but not where this point puts it. Since November 27, 2026 (yoyodyne-ifd.429.221) the race check before review runs over the packages the change touches, every package that imports one of them directly or through others, and every package whose tests import one. The harness works these out itself, in `internal/checks/narrow.go` (`NarrowGoPackages` and `WithImporters`), by reading the import lines of every Go file whatever its build constraints, and hands them to the check as `YOYODYNE_CHANGED_GO_PACKAGES`. A file under a package's folder, its test data included, counts as that package's. A change to `go.mod`, `go.sum`, `go.work`, `go.work.sum` or the vendor folder, or imports that cannot be read, gives the whole module. This repository's `scripts/check-scope.sh` then adds any package the change touches that the list leaves out, and `scripts/race-skip.sh` skips the check for a change that is only Markdown or tracker exports outside every Go package. So the packages that depend on a change are covered today, but by Go knowledge built into the harness rather than by an analyser this repository declares. Moving that reading out of the harness into the declared Go analyser, and the declaration of what counts as Go code changing, are build pieces of choosing checks by change, which says what runs today.
2. **After a repair, or when main moves: accepted.** The race check runs again only where the change's own Go code, or code it depends on, changed since the result that passed. When main has moved, this is worked out on the change combined with the new main. Otherwise the earlier result is kept, with the commit it passed on and the analyser's answer recorded beside it. Not built yet: it needs the analyser of point 1, and is built in migration item 19.
3. **The merge candidate: accepted, once integration through a merge queue is on.** The Lead Product Manager decided on October 25 that this takes effect only once integration through a merge queue is switched on in this project (yoyodyne-ifd.429.59.7). That happened on November 8, 2026, with the harness's own merge queue, and this repository took the forge's merge queue rule off main for it.
   The merge candidate is always verified in full. Which run does that for the full race check is one of four cases, the same four that [choosing checks by change](choosing-checks-by-change.md) states, and that design's wording of each case decides where the two differ:
   - **No merge queue.** The full race check runs on this machine on every merge candidate, with every other check before promotion.
   - **The harness's own merge queue.** The local full race check on the merge candidate does not run when all of these hold at that landing: integration through the harness's own queue is on; the candidate's full check is shown, either by the queue running the project's declared list of queue checks, `merge_queue_checks`, whole over the candidate with every check passing, or, with checks on CI switched on, by GitHub's required checks read for the exact candidate commit under the conditions the merge queue design sets, with the quick local checks the queue still runs passing too; one of three race results is shown, namely a race check the target requires on GitHub passing on the exact candidate commit, a passing full race result on the approved head of the change, or the project's narrowed race check, `merge_queue_race_check`, passing on the candidate; and the commit the queue checked is exactly the commit that lands. The harness reads these from its own records, and GitHub's results from what it read itself for that commit. The run's record names the run that verified the candidate for the race check in `checks_passed.whole_by`, with the race result it relied on. This is the case that applies in this repository, where `race` is a required check on GitHub, so the full race check does run on the combined change, on GitHub.
   - **The forge's merge queue.** For a project that integrates through the forge's queue rather than the harness's own, the local full race check on the merge candidate does not run when both of these hold: the forge's required check runs the full suite under the race detector; and it runs on the change combined with current main, through the forge's merge queue. A forge rule that a branch be current before it merges does not meet the second condition. The project declares both in its configuration, and at each landing the harness reads the forge's settings and records, for each condition, whether it was confirmed, shown false, or could not be read. The two declarations are not built, so until they are this case cannot be shown and the next one applies.
   - **A queue is on, but its conditions are not shown to hold.** Where a condition of either queue case is not met, not declared, shown false or could not be read, where neither way of showing the full check or none of the race results is shown, or where the queue checked a commit other than the one that lands, the local full race check runs on the merge candidate, as with no queue, because when in doubt, everything runs. The record names the condition that was not shown, and why.
   Every other check before promotion runs whole on the candidate in every case: on this machine, in the queue, or on GitHub through its required checks.
   The harness's queue no longer runs the full race check on every candidate. [The merge queue's pace](merge-queue-pace.md), ruled under yoyodyne-ifd.429.132 and landed on November 17, 2026, moved it out, because at about an hour each it held the queue to about one landing an hour. Where the race result relied on is the approved head's or the narrowed one, the candidate is accepted on less than a full race check on the combined change, and the run on main in point 4 is what catches a race that appears only when the change meets what landed after its head was checked.
   This differs from the answer I gave in exchange 9bb52ecf, which only recorded a failed condition; from this point as first written in this design, which also accepted a forge rule that a branch be current and did not say what a setting that could not be read meant; from its October 25 revision, which let only the forge's merge queue stand in for the local run; and from its November 8 revision, which required the queue's own run to include the full race check.
4. **A race run on main: accepted, and since November 20, 2026 ruled narrowed to the code built only on macOS.** With checks on CI switched on, GitHub's required race job runs the whole `make race` on Ubuntu on the exact commit every merge queue candidate lands as, and again on every push to main. So the race detector over everything Ubuntu builds has already passed on every commit that lands, and a whole run here repeats it: 19 to 32 minutes of the one race permit each time from November 19, on a machine whose median load during check stages was 16.6 on 16 cores. What GitHub's Ubuntu runners cannot cover is the code built only on macOS. So the run on main is to be the race detector over the packages the Makefile lists for the tests only macOS exercises, and over nothing else.
   What runs today: the whole `make race`. The Makefile target is built: `make race-macos`, from yoyodyne-ifd.429.256 on November 23, 2026, with the check in `internal/composition` that its packages stay the Makefile's list. The configuration change below is not: at commit cdd64b82 this repository's `main_checks` still names `make race`, and its reading of failing tests does not list the new target. The item that points the run on main at the target (yoyodyne-ifd.429.279) was parked when this point was last revised, and its state was not read again for this revision. Until it lands, the run on main stays the whole `make race`, and that is correct, not a defect.
   The run happens once every `execution.main_check_interval`, only when main has moved since the last clean run, and takes a permit like any other check. The setting is four hours by default; this repository sets it to 24 hours, so the run here happens at most once a day, at the operator's direction of November 24, 2026. The supervisor runs it itself; it is not one of the recurring tasks of the scheduler. The harness can now read GitHub's result for main's head in place of running a check here (yoyodyne-ifd.429.306): a check named in `main_forge_checks` is read from GitHub, and whatever stays in `main_checks` still runs here on the interval. At commit 6d16a72a this repository names no check in `main_forge_checks`, so the whole local run continues. Where GitHub's race job stops being a required check, or stops running over the whole module, the run on main goes back to the whole `make race` until it is again. When it fails, the harness does this:
   - The tests that failed, and only those, are run once more on the same commit, under the race detector, with the same settings and a permit of their own. Nothing else is run again, and no test is run a third time.
   - If any of them fails again, if the failing tests cannot be named from the check's output, or if the second run cannot run, the harness files a critical report naming the failing tests, the commit, the last clean commit and the commits between them. That is admitted at priority 0 with the reliability label, as the operating rules require for anything that blocks reliable execution, so work enters through admission like any other.
   - If every one of them passes the second time, the harness files a warning report instead of a critical one. It names each test that failed under load and then passed on the same commit, and keeps and shows both results.
   - If the same test fails and then passes in two runs on main within seven days, the harness files the critical report above, naming both runs. A test that keeps doing this is either a race or a test that cannot be trusted, and either blocks reliable execution.
   - A run that passed only on the second try is not a clean run. The last clean commit named in later reports stays the last commit whose run passed the first time, so a race that comes back is still traced to every commit it could have come from. The next run still waits for main to move.
   A failure is still never run again to make it pass: the first result is kept, shown beside the second, and reported, and only its severity depends on the second run. This is the same single second run that a developer run's failure in tests the change does not touch already gets (yoyodyne-ifd.429.87). It was ruled on November 19, 2026 (yoyodyne-fgkk) because three of five runs on main that day raised critical alarms for tests that GitHub's race job passed on the same commit, and each alarm cost the operator's attention. The risk accepted is that a real race appearing only now and then is reported at warning the first time; the seven day rule and the unchanged last clean commit limit it.
   Narrowing the run was ruled on November 20, 2026 (yoyodyne-ifd.429.254), because the whole run repeated coverage GitHub already gives every landing. Running the whole module less often was rejected because it still repeats that coverage and only finds a problem in the code built only on macOS later. Stopping the run was rejected because nothing else would run the race detector over that code. The risk accepted, once the narrowing is in effect, is that a race which shows only under this machine's load, in code Ubuntu also builds, is no longer looked for on a schedule. Such failures raised the false alarms of November 19, and a real one is still looked for by the narrowed race checks a developer run and the merge queue run on the code a change touches.

**Race coverage on macOS is required.** This repository has code built only on macOS: the keychain, launchd, file system and process handling. The tests only macOS exercises keep running on this machine on every change, in the short local check that [checks on CI](checks-on-ci.md) keeps. The race detector over that code runs in point 4's run on main, on this Mac; once the narrowing is in effect, that code is all point 4 runs. When the macOS CI job (yoyodyne-ifd.428.122) runs the race detector over that code on each pull request, it takes over that coverage, and point 4's run stops.

**Building the narrowing.** One build piece, admitted as the item that points this repository's run on main at the macOS race target (yoyodyne-ifd.429.279):

- a Makefile target that runs the race detector, under the test time limit, over exactly the packages the Makefile lists for the tests only macOS exercises; that says so and passes on a system other than macOS; and that, when the harness runs a failure once more, runs only the failing tests through the same rerun script `make race` uses;
- this repository's `main_checks` names that target in place of `make race`, and its reading of failing tests lists the target beside `make race`, so the single rerun and the reports above work for it;
- a test in `make test` that the target's packages are the Makefile's list for the tests only macOS exercises, so the two cannot drift apart.

At commit cdd64b82 the first and third are built, as `make race-macos` and its check in `internal/composition`, from yoyodyne-ifd.429.256. The second is not: `main_checks` and `failing_tests` in `.yoyodyne/config.yaml` name only `make race`.

Changing `main_checks` is the development manager's setting under section 6 of [portable agent configuration](portable-agent-configuration.md). When this piece lands, the statement in choosing checks by change that the full race check runs on main every four hours follows in its own revision.

**What is measured afterwards.** Each week, the race permit's busy share and the number of race checks that waited more than 10 minutes are recorded (yoyodyne-ifd.428.126.6.2). The target is about one narrowed race run per item on this machine. Whether a second race permit or a fourth developer slot then raises throughput is the development manager's to decide from those figures, under section 6.

## How forward progress fits

[Forward progress](forward-progress.md) adds no component. It reads and uses these guarantees:

- each item's state is worked out from the run store through the index (guarantees 1, 2 and 8) and from the follow-up store (guarantee 6);
- the reason ready work was not started comes from the reservation's answer (guarantee 3);
- the harness's own acts while the development manager is unavailable go through the recovery tool. That tool takes capacity through the reservation (guarantee 3), writes through narrow updates (guarantee 1), and asks the budget before each act (guarantee 4).

## Checks run by make test

Each check goes in with its component's first item.

Where today's code already goes around a component, the check carries a list of the places that still do. The list may only shrink: the check fails if an entry is added, and each migration item removes the entries it moves. When the list is empty, it is deleted.

Where `internal/runstate` already has an audit test of the same kind, the check extends it rather than adding a second.

| Guarantee | The check |
| --- | --- |
| 1. Run record | No package outside `internal/runstate` saves a whole run record except through the versioned save of the lease holder, and no caller discards the error a save returns. |
| 2. State changes | No code outside `internal/runstate` assigns a run's saved status or step. |
| 3. Capacity | Making a run live requires a reservation, by its type, and so does launching a heavy check once item 6 lands. A test races two starts, one fresh and one recovery, for the last slot, and exactly one gets it. |
| 4. Budget | A provider turn in a conversation requires the decision's permission, by its type. A test drives a model that never stops asking after every limit and shows the message ends within its budget, with the stop recorded in ordinary words. |
| 5. Evidence and cost | No package outside `internal/cost` decodes a cost event. Each adapter, fed a priced ending followed by malformed output, keeps the cost. |
| 6. Waits and holds | The tests [follow-ups](follow-ups.md) and [fewer lifecycle states](fewer-lifecycle-states.md) already name. |
| 7. Tracker | No package outside `internal/beads` runs the tracker's command. |
| 8. Bounded reads | No routine reader calls the reading of every run record or every event stream. Only rebuilding an index and maintenance may, and the check names them. |
| 9. Checks | No package outside `internal/checks` launches a configured check command, decides which checks run or are narrowed, or decides that a result is kept. A check result counts as evidence only when the checks component recorded it. |

## The order of migration

Each step is an ordinary work item that leaves the factory running and moves one execution path or adds one component. The groups run in this order: storage and admission first, then checks, then one invocation policy, then bounded reads, then tests across component boundaries. Turning these into work items, and their order inside each group, is the development manager's. The Lead Product Manager sets the pull order.

The items keep the numbers they were first given, so work already citing an item stays right. The checks group was added later and is numbered 15 to 21, but it comes second.

What is built of each item was read from the code at main 697f81f62 on November 22, 2026, in the architect's review of every design against the code, and is said after each item. Items 2, 3 and 13 were looked at again at main 4e6572cd9 on November 23, 2026. Where an item says its status was not checked, nothing here claims it either way, and its build item reads the code first as before.

**Storage**

1. The run store refuses a stale whole save, and the four paths the review traced move onto narrow updates: merge queue retirement, transfer (which stops discarding the save's error), admission, and reconciliation's cleanup progress. This is yoyodyne-ifd.428.116 as written.
   Built.
2. Each other whole save outside the run store moves onto narrow updates, one execution path an item, shrinking the check's list. The paths are the pipeline's completion, each continuation path as it moves into `internal/continuation`, the carrying out of decisions, and triage.
   Partly built: the check is in place, in `internal/runstate/runrecordwriters_audit_test.go`, and fails both on a place that is not listed and on a listed place that no longer saves. Its list, which also holds item 3's places and the places that throw away a save's error, still had more than 150 entries on November 23. Nearly all are in `internal/orchestrator`; the rest are in `internal/runrecover` and in the test stores of `internal/orchestrator/testharness`.
   The check counts every whole save outside the run store. It does not tell whether the code saving holds the run's lease, which guarantee 1 allows. Decided: a listed save made while holding the run's lease is not a defect by being listed. The item that moves a path decides entry by entry, and moves the entry wherever a narrow update can replace it. If the only entries left are saves made while holding the lease and the test stores that stand in for the run store, the list is not deleted: it stays as the account of those saves, each with its reason, and a new entry is still refused.
3. Run state changes go through one function, with its check. It is built with the function that chooses where a run resumes (yoyodyne-ifd.428.99.6, and yoyodyne-0rm, which asks for the same).
   Partly built: the check is in place, as part of the same check and list as item 2, and refuses a new place outside `internal/runstate` that assigns a run's saved status or step. The one function is not built.
4. The merge queue records, the list of stopped runs and triage decisions each refuse a stale whole save, one store an item.
   Status not checked in the review.

**Admission**

5. One reservation for every start, and making a run live requires it. This is yoyodyne-ifd.428.117 as written, covering every path in one item, because a path left outside it can still overrun the slots, and that is the defect.
   Built: making a run live goes through one reservation in the run store, and a save that would make a stopped run live without it is refused.
6. Permits for heavy checks are taken through the same reservation, under the same lock, as developer slots, kept as a separate count. This is the capacity part of checks.
   Not built: permits for heavy checks are still kept in their own record for the whole machine, under a lock of their own, in `internal/runstate`, as guarantee 3 allows until this item lands.

**Checks**

15. The runner in `internal/checks` becomes the only way a configured check is launched, with guarantee 9's check and its list of places still going around it. The check stages, with their continuation and recovery, move onto it first.
   Not built.
16. Each other path that runs checks moves onto the runner, one an item, shrinking the list: heavy checks, kept checks, landing checks, path checks, queued checks on the forge, the harness's check of its own build, and the repair of a forge check.
   Not built.
17. One plan decides which checks run, whether each is whole or narrowed, and whether it runs here or on the forge, with the reason for each. The selection policy of choosing checks by change and the switch of checks on CI are both read there. This repository's race check points 1 and 3 are built on it: its declaration of what counts as Go code changing, the narrowed race before review, and the four cases for what verifies the merge candidate, with what each case has to show and the local run where it is not shown.
   Not built as one plan. What runs today is described in choosing checks by change.
18. What a result proves: the result record with the five things that make two runs the same run, written through one narrow update. It includes the rule that a revision none of whose checks ran is not integrated, and the report for a finish record that failed to save (yoyodyne-ifd.429.77).
   Not built.
19. When a result is kept or a check runs again: kept results, the single rerun of failures in untouched tests (the pieces of yoyodyne-ifd.429.87), reruns of a check stopped by its time limit, and keeping a result across commits by the analyser's answer, in shadow first. This repository's race check point 2 is built on it.
   Partly built. Keeping a result across commits by the analyser's answer is not built, and the build items read which of the rest is.
20. Time limits in one place: from launch, scaled for load, the stage limit as a numeric limit, and the stage limit back to 60 minutes once item 17's narrowed race check has landed (yoyodyne-g9g). The measured limits for heavy checks then apply on every path (yoyodyne-ifd.429.48).
   Status not checked in the review.
21. The recurring run on main, with its single rerun of the failing tests on the same commit and its warning or critical report, as this repository's race check point 4 says, run as a plan of the same runner.
   Built, in `internal/maincheck`, and run by the supervisor itself rather than as a plan of the runner, which does not exist yet. The narrowing of point 4 is half built: the `make race-macos` target exists (yoyodyne-ifd.429.256), but at commit 233d0496 `main_checks` in `.yoyodyne/config.yaml` still names `make race`, so the whole `make race` runs.

**One invocation policy**

7. `internal/budget` and the budget for each message, with the conversation loop and every tool on it. This is yoyodyne-ifd.428.118 as written.
   Partly built. The build item reads which tools still keep a limit of their own.
8. The recovery budget's decisions move onto `internal/budget`, with a grant and an attempt counted in one unit. This takes in yoyodyne-ifd.428.86.
   Status not checked in the review.
9. The rule for cost evidence: adapters return the best result they have with any error, and `internal/cost` alone parses cost events and decides completeness. This is yoyodyne-ifd.428.121 as written.
   Built for cost: `internal/cost` parses cost events and decides whether a total is complete.
10. Retries in place, one boundary an item, decided by `internal/budget` inside each boundary's window.
   Status not checked in the review.

**Bounded reads**

11. The index of run records, written with every narrow update and read by the scheduler, the reservation, the read model and the health observation. This is the first half of yoyodyne-ifd.428.119, and it depends on item 1.
   Built.
12. Spend added up once for each completed stream, the spend query reading only its window, and one index for each dashboard reading. This is the second half of yoyodyne-ifd.428.119. Whether that item is built as one change or two is the development manager's.
   Status not checked in the review.
13. The tracker client: shared listings move from the scheduler into `internal/beads`, the status reading uses them once yoyodyne-ifd.432.46 has landed, and the check that nothing else runs the tracker's command goes in.
   The check is not built. The review looked in the scripts directory, the run store, the conformance and separation packages, and the tests in `internal/beads`. The two guards there refuse, in the text of a command an agent is about to run, a status change with no note saying why and a wholesale replacement of an item's notes. Two more tests name what held the store when a call ran out of time, and count calls. None of them refuses code that runs the tracker's command outside the client. On November 23 `internal/beads` held `sharedlistings.go` and `listingshare.go`, known by name only; whether the scheduler and the status reading both use them was not read, and the build item reads it first.

**Tests across component boundaries**

14. A suite drives a completion, an admission, a reconciliation, a recovery start and a reservation race against one run in fixed orders, through the components' ways in only. It shows no field lost, no slot or permit taken twice, no check launched outside the runner, and no budget passed.
   Status not checked in the review.

Guarantee 6 moves by the build pieces of follow-ups and fewer lifecycle states, in their order.

This order differs from the outside review's in three places. Item 3 goes with the function that chooses where a run resumes rather than first, because slice 5 of stopped run recovery rewrites the same code. Checks come second, at the operator's direction, because they are the largest lever on throughput and machine load. Item 18 writes results through guarantee 5's one update before item 9 settles cost evidence, because the step half of guarantee 5 needs only guarantee 1, which storage has already built.

## The items waiting on design

| Item | Built as |
| --- | --- |
| A run's record never overwritten by an older copy (yoyodyne-ifd.428.116) | the first item of guarantee 1, migration item 1, as written |
| One atomic reservation for every start (yoyodyne-ifd.428.117) | the first item of guarantee 3, migration item 5, as written |
| One budget for each paid message (yoyodyne-ifd.428.118) | the first item of guarantee 4, migration item 7, as written; its one central decision is `internal/budget` |
| Durable indexes for routine reads (yoyodyne-ifd.428.119) | the first items of guarantee 8, migration items 11 and 12; depends on yoyodyne-ifd.428.116; not one index with the tracker |
| A priced ending kept when later output is malformed (yoyodyne-ifd.428.121) | the first item of the cost half of guarantee 5, migration item 9, as written |
| The race check policy (yoyodyne-ifd.428.126.6.1.1) | ruled under guarantee 9; built in migration items 17, 19 and 21, measured by yoyodyne-ifd.428.126.6.2 |

Each of the first five is ruled by this design, and its label saying it waits on design is to be lifted. The architect cannot change a label from her conversation until writing an item's design field from there (yoyodyne-2kr.6) is built, so the development manager lifts them.

## The invariant this warrants

A change that is correct for its own path can still add a copy of a guarantee beside its component, so the rule has to bind work that never mentions it. It is recorded as the invariant [each guarantee is kept by its one owning component](../decisions/invariants/each-guarantee-has-one-owner.md), recorded on November 22, 2026, with this design's wording:

> Each guarantee named in the design for one owner for each guarantee is kept by its one owning component, and code outside that component reaches it only through its way in. A change that needs a guarantee to behave differently changes the component, never a copy beside it.

The invariant also names, as things no code outside the owner adds, the same ways in that a reviewer checks below, and says that the list of places still going around a component only ever shrinks. The harness hands it to developers and reviewers with the other invariants that apply to their work, so it binds a change that never cites this design.

The design and the invariant say the same thing and are kept that way. A change to a guarantee's owner, its way in, or the list of what no code outside it adds is a revision of this design and of the invariant together, made by the architect. Where the two are found to differ before that, the invariant's wording holds.

## Designs this changes

- **[How internal/orchestrator is split](orchestrator-boundaries.md):** operation 4 reserves a slot rather than reading one. That revision follows this one.
- **[Provider adapters and endpoints](provider-adapters-and-endpoints.md):** the adapter contract returns the best result it has together with any error.
- **[Configurable workflows](configurable-workflows.md):** the graph binds to the function of guarantee 2, as its ruling for yoyodyne-ifd.428.123 now says.
- **[Recoverable and terminal failures](recoverable-and-terminal-failures.md):** a retry in place is decided by `internal/budget`; the windows are unchanged.
- **[Choosing checks by change](choosing-checks-by-change.md):** its statement that the checks before promotion always run whole changes. They may be met by the forge's required checks on the change combined with the current target branch, under the two conditions of guarantee 9. The selection policy is read by guarantee 9's plan.
- **[Repeated checks](repeated-checks.md):** a result may also be kept across commits by the analyser's answer, in shadow first, under guarantee 9.
- **[Capacity for heavy checks](heavy-check-capacity.md):** permits are taken through guarantee 3's reservation. Nothing else in it changes.
- **[Checks on CI](checks-on-ci.md):** unchanged; its switch is read by guarantee 9's plan.
- **[Follow-ups](follow-ups.md), [fewer lifecycle states](fewer-lifecycle-states.md) and [forward progress](forward-progress.md):** unchanged.

Until each named design is revised, this design decides where they differ.

## Alternatives rejected

- **One package that holds every guarantee.** Each guarantee would sit away from the records it protects, and the package would import nearly everything.
- **Moving every path at once.** The Lead Product Manager decided against a standalone rewrite when the orchestrator was split, and the same holds here: it would conflict with every priority-0 change in these files.
- **Checks by searching the source alone.** Where a type can make going around a component impossible, a search is the weaker guard. Searches are used only where no type can do it.
- **A version check alone, or narrow updates alone, for the run record.** See guarantee 1.
- **One index over run records and the tracker.** It would need two writers for one record. See guarantee 8.
- **Each tool keeping its own limit on paid turns.** That is how they came to disagree.
- **A list of places going around a component that may grow.** The next fix made in a hurry would add to it.
- **Checks folded into the evidence guarantee.** Evidence is only one of the six things checks decide. Folding them in would leave what runs, where, for how long and how often with no owner.
- **Renumbering the migration items to put checks second.** Items already admitted cite the numbers, and the order is stated by the groups.
- **Keeping the local full race on every merge candidate.** It is about three of the 4.2 full race runs each item costs here, and the forge's required check already runs the same suite on the combined change. It stays only where those two conditions are not shown to hold.
- **Recording only that a merge candidate's conditions failed, without running locally.** A combined race would then be caught at best four hours later, after it landed.

## What a reviewer can check

- Each guarantee's way in exists once, and no copy of its rule is left on a path that has moved.
- The list of places still going around a component only shrinks.
- No new code adds a whole save of a run record outside the lease holder's versioned save, a slot read followed by a later start, a paid turn without the budget's permission, a cost event parsed outside `internal/cost`, a tracker command run outside `internal/beads`, a configured check launched outside `internal/checks`, or a routine read of all history.
- With the race check rules on, a change with no Go code changed runs no race check before review; a path the analyser cannot place runs the whole race check; and the local full race on the merge candidate is skipped only with both conditions recorded.
- The run on main happens only when main moved since the last clean run. A failure reruns only its failing tests, once, on the same commit. A test that then passes files a warning report with both results. A test that fails again, failing tests that cannot be named, a second run that cannot run, or the same test failing and then passing twice in seven days files one critical report naming the commits between. A run that passed only on the second try does not move the last clean commit.
- A fix admitted to one of these areas names the parent item (yoyodyne-ifd.428.126) and is written against the component, as the Lead Product Manager's rule says.
