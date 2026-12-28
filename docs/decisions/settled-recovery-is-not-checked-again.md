---
id: settled-recovery-is-not-checked-again
kind: decision
title: A recovery already found not to apply is not checked against the tracker again
supports:
    - operations-goals
built: proposed
parent: stopped-runs-decisions
passages:
    - id: p0.1
      at: decision/1
      words: No new record is kept. Records that exist
      changed: 0
    - id: p0.2
      at: decision/2
      words: Resuming an approved change ends on the stop
      changed: 0
    - id: p0.3
      at: decision/3
      words: The two continuations end on the closed entry.
      changed: 0
    - id: p0.4
      at: decision/4
      words: The note comes first. For a resumption, the
      changed: 0
    - id: p0.5
      at: decision/5
      words: Who writes. The harness's existing step for carrying
      changed: 0
    - id: p0.6
      at: decision/6
      words: How it is cleared. It is not cleared.
      changed: 0
    - id: p0.7
      at: decision/7
      words: An item that is open is unchanged. Where
      changed: 0
    - id: p0.8
      at: decision/8
      words: Where a record cannot be read, nothing is
      changed: 0
    - id: p0.9
      at: decision/9
      words: 'Why the resumption needs its own answer: a'
      changed: 0
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-28T02:50:59.453614Z
    reason: 'Corrects the refused ruling on stopped-run recovery already found not to apply (yoyodyne-ifd.428.248). The reviewer found that a decided repair or re-run already stops at its recorded finding before the tracker is read, so the first ruling and part of its build piece ordered work that exists. Read again at main 7cc18c7ed: only recoveries the harness makes by itself keep asking. The ruling now ends those on two existing records and names one smaller build piece.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-28T02:50:59.453614Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7441, for document-7441.1 under the automatic approval policy
---
# A recovery already found not to apply is not checked against the tracker again

Part of: overview > stopped-runs > stopped-runs-design > stopped-runs-decisions

This is the architect's ruling on whether the harness keeps a record of stopped-run recovery already found not to apply (yoyodyne-ifd.428.248), asked for by developer report 522e0518. It was first written on December 25, 2026, and corrected on December 27 after a reviewer found that part of it ordered work that already exists. The code was read at main 7cc18c7ed, in `internal/orchestrator/recoveryapplicability.go`, `carryout.go`, `transportresume.go` and `triage.go`, and in `internal/runstate/integrationresume.go`.

It serves the goal that spend follows the work. The report counted about 115 tracker reads an hour spent on stopped runs of two items closed in September, the items yoyodyne-ifd.436.4 and yoyodyne-ifd.141.5. Those reads buy nothing, and they slow every other tracker listing.

## What happens today

On each pass the harness goes over every recovery of a stopped run it could still make. Before it offers one, it reads the work item from the tracker to see whether the recovery still applies.

**Three kinds already stop asking.**

- A decided repair or a decided re-run found not to apply has that finding written on the item's triage record. The next pass reads the finding in `taskFor` and offers nothing, before any tracker read.
- A request to finish a merge is set aside on the run's own record, which ends it.

**The recoveries the harness makes by itself do not stop.** Nobody decided them, so there is no decision to write a finding against. The harness adds one note to the item, and on every later pass it reads the item again, twice: once to find that it is closed, and once to find that its note is already there. There are three of these:

- resuming an approved change that a service outage, or the merge queue letting it go, stopped short of landing;
- continuing a run whose checks ran out of time;
- continuing a run whose AI session went silent, spent its total budget, or stopped for something outside the work.

## Decision

No new record is kept. Records that exist already hold the answer, so [the rule on new waiting records](invariants/new-waiting-records-need-a-ruling.md) needs no exception. This ruling applies only where the item is closed.

1. **Resuming an approved change ends on the stop itself.** The stop on the run's record already has a field for why the harness stopped trying to resume it (`HarnessRefused`), and a run that carries it is not offered again. Where the harness finds the resumption no longer applies because the item is closed, it writes that field, saying the item is closed. It uses the existing update, `HarnessResumeRefused`. It does not add the note that says the stop is now the development manager's to decide, because nobody has anything to decide.
2. **The two continuations end on the closed entry.** The reconcile sweep already closes every entry on the development manager's list of stopped runs whose item is closed, with the word `item-closed`. Before the harness offers either continuation, it looks at the entry in hand. Where a closure by the harness that settles the entry stands on it, as `harnessSettlement` reads one, the harness offers nothing and reads nothing from the tracker. A closure by which the harness took the work on, such as continuing a run, is not one of those, so a run that stops again is still continued.
3. **The note comes first.** For a resumption, the item's one note is written, or found already there, before the field on the stop. If the note cannot be written, the field is not written either, and the next pass tries both again.
4. **Who writes.** The harness's existing step for carrying out decisions writes the field, and the reconcile sweep closes the entries, as each does today. Neither record gains a second writer.
5. **How it is cleared.** It is not cleared. If the item is reopened, the harness does not take up the old run by itself. The item is worked by a new run, or the development manager decides about the old one, and `yoyo triage resume` still resumes an approved change. This is a small change from today, when a reopened item's old run could be picked up unasked.
6. **An item that is open is unchanged.** Where another open item has taken over the run's work, the harness goes on checking each pass, because that can still change. It ends when the item closes.
7. **Where a record cannot be read, nothing is settled.** The harness checks as it does today.

Why the resumption needs its own answer: a run whose stops are all settled leaves the list of stopped runs, and the harness also looks for resumptions among all the run records. A closed entry would not be in hand there, so the answer has to be on the stop.

## Build piece

One piece, about 250 to 350 changed lines, code and tests together, admitted by the development manager under the stopped-run recovery work (yoyodyne-ifd.428.99):

- point 1 in `recordNoLongerApplies`, for a resumption on a closed item, through the interface the harness's resumptions already use;
- point 2 in `checkStageTask`, `stallTask` and the continuation the harness asked for itself;
- the comment at the top of `recoveryapplicability.go`, which says a reopened item keeps every recovery, reworded to say this.

Tests, each on a closed item and counting tracker reads:

- a resumption: the first pass writes one note and the field, and the second pass reads the tracker zero times for it, whether or not the list holds an entry for the run;
- a resumption whose note cannot be written leaves the field empty, and the next pass writes both;
- each continuation: with its entry closed because the item closed, a pass reads the tracker zero times for it;
- a run the harness continued once, which stopped again on an open item, is still offered;
- a decided repair and a decided re-run behave as they do today.

It is done when those tests pass and, on this product's own records, the second pass after the first makes no tracker read for either September item. The run records of those two items were not available when this was written, so the developer first confirms which of the three recoveries each one is. If either is none of them, the developer says so and does not widen the piece.

## Rejected

- **A new file of settled recoveries.** It would be a second account of what the run's stop and the closed entry already say, and the two would come to disagree.
- **Checking the recorded finding before the tracker for decided repairs and re-runs.** The first writing of this ruling ordered it. It is already how the harness works.
- **Recording a harness closure on the run for every recovery found not to apply.** The first writing ordered this too. The reconcile sweep already makes that closure for an entry whose item is closed, and it cannot be written for a run whose record keeps no stop, as an old run's may not.
- **Keeping item reads from one pass to the next.** A kept copy of the tracker goes out of date without anyone noticing, and the harness would still be asking.
