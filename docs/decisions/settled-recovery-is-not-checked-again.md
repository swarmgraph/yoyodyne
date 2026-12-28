---
id: settled-recovery-is-not-checked-again
kind: decision
title: An approved change whose item has closed is not checked for resumption again
supports:
    - operations-goals
built: proposed
parent: stopped-runs-decisions
passages:
    - id: p0.1
      at: decision/1
      words: No new record is kept. The run's integration_stop
      changed: 0
    - id: p0.2
      at: decision/2
      words: When it is written. Where the harness finds
      changed: 0
    - id: p0.3
      at: decision/3
      words: An open item is unchanged. Where the resumption
      changed: 0
    - id: p0.4
      at: decision/4
      words: The note comes first. The one note on
      changed: 0
    - id: p0.5
      at: decision/5
      words: What people are shown. Today a stop carrying
      changed: 0
    - id: p0.6
      at: decision/6
      words: Who writes, and how it is cleared. The
      changed: 0
    - id: p0.7
      at: decision/7
      words: Where the item or the run cannot be
      changed: 0
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-28T03:26:34.451748Z
    reason: 'Third writing of the ruling on stopped-run recovery already found not to apply (yoyodyne-ifd.428.248), after the independent reviewer refused document-7441.1. The reviewer was right that a run whose record keeps its stop already stops being checked. The two September runs were read this time: both are approved changes stopped by a tracker timeout, with an integration_stop and no stops list. The ruling is narrowed to that case, drops the point about continuations, and gives tests on a run of that older shape. Read at main 2e411c6e.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-28T03:26:34.451748Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7448, for document-7448.1 under the automatic approval policy
---
# An approved change whose item has closed is not checked for resumption again

Part of: overview > stopped-runs > stopped-runs-design > stopped-runs-decisions

This is the architect's ruling on whether the harness keeps a record of stopped-run recovery already found not to apply (yoyodyne-ifd.428.248), asked for by developer report 522e0518. Two earlier writings were refused in review because each ordered some work that already exists. This one rests on the records of the two runs the report is about, read on December 27, 2026, and on the code at main 2e411c6e.

It serves the goal that spend follows the work. The report counted about 115 tracker calls an hour spent on old stopped runs of two items closed in September: the release workflow publishing only the curated notes (yoyodyne-ifd.436.4), and the dashboard's render test failing when Node is absent (yoyodyne-ifd.141.5). Those calls buy nothing, and they slow every other tracker listing.

## What happens today

**Most recoveries already stop being checked once their item closes.**

- A decided repair or re-run found not to apply has that finding on the item's triage record, and `taskFor` offers nothing after it.
- A request to finish a merge is set aside on the run's own record.
- Where the run's record keeps its stop, the harness closes that stop with its item. The closure is written onto the run's record, and each recovery the harness makes by itself reads it as a decision that stands. It offers nothing, before any tracker call.

**The two runs in the report are older than that last rule.** They are `run-b0b6d18d2dd60468ad2b7969c615e092` and `run-921bb79b4dbe70f20d80f70875b5a1c1`. Each holds an approved change that stopped on September 22, 2026 because the tracker did not answer. Each record has `integration_stop`, with the cause `transport-failure`, and has no `stops` list, because the build that wrote it kept none.

So a closure cannot be written onto the record (`closeOnRunRecord` in `internal/runstate/stopdecisionrecord.go` finds no stop to close). One kept only in the older decision log is not read as a decision about the run (`standingInOlderRecords`, same file). `HarnessResumesIntegration` still answers yes, so `resumeTask` offers the resumption on every pass. `recoverySettled` reads the item and finds it closed, and `recordNoLongerApplies` reads it again and finds its note already there. Nothing is written that the next pass could read instead.

The other recoveries the harness makes by itself are continuing a run at its checks and continuing one whose AI session went silent. An old run could in principle meet the same gap there. Neither run in the report is one, and none is known, so this ruling does not reach them.

## Decision

1. **No new record is kept.** The run's `integration_stop` already has a field saying why the harness stopped trying to resume it, `harness_refused`, and a run carrying it is not offered again. The field is the answer, so [the rule on new waiting records](invariants/new-waiting-records-need-a-ruling.md) needs no exception.
2. **When it is written.** Where the harness finds that resuming an approved change no longer applies because the item is closed, it writes that field on the run, through the existing update `HarnessResumeRefused`. The text says that the item is closed and what settled its work.
3. **An open item is unchanged.** Where the resumption does not apply because another item carries the work, and this item is still open, nothing is written and the harness goes on checking. That can still change.
4. **The note comes first.** The one note on the item is written, or found already there, before the field. If the note cannot be written, the field is not written either, and the next pass tries both again. No second note is added saying the stop is the development manager's to decide, because nobody has anything to decide.
5. **What people are shown.** Today a stop carrying this field is shown as one a person can resume, with the command. For a field written under this ruling, no surface offers that as a step for anybody. It says the harness set the resumption aside because the item is closed. The text begins with one fixed phrase held in code, as a set-aside request to finish a merge does, so every surface can tell the two kinds apart.
6. **Who writes, and how it is cleared.** The step that carries out recorded decisions writes it, as it writes the field today. It is not cleared. If the item is reopened, the harness does not take up the old run by itself, which is already so for a run whose record keeps its stop. A new run works the item, or the development manager decides about the old one, and `yoyo triage resume` still resumes the change when somebody asks for it.
7. **Where the item or the run cannot be read, nothing is written.** The harness checks again at the next pass, as it does today.

## Build piece

One piece, about 200 to 300 changed lines, code and tests together, for the development manager to admit under the work on stopped-run recovery (yoyodyne-ifd.428.99). It is a little under the usual range and above the size at which it would be combined with another.

- `recoverySettled` says whether it found the item closed. `recordNoLongerApplies` writes the field for a resumption when it did, after the note.
- The surfaces that read `integration_stop` say what point 5 says: `ResumeSays` in `internal/runstate/integrationresume.go`, the hold in `internal/readmodel/holds.go`, and status in `internal/cli/status.go`.
- The comment at the top of `recoveryapplicability.go`, which says a reopened item keeps every recovery, says what point 6 says.

The tests use a run shaped like the two above, with an `integration_stop` and no `stops`. A run on a current record would pass without the change.

- With the item closed, the first pass leaves one note and the field, and the second pass makes no tracker call for the run. This holds with an entry for the run on the development manager's list, and without one.
- When the note cannot be written, the field stays empty, and the next pass writes both.
- With the item open and another item carrying the work, the field is not written.
- No surface offers a person the resume command for a field written this way, and one written after a failed try is shown as it is today.

After it lands, the development manager reads the records of the two runs named above. Both carry the field, and the calls the report counted have stopped.

## Rejected

- **A new file of settled recoveries.** It would be a second account of what the run's record can already say, and the two would come to disagree.
- **Reading a closure in the older decision log as a decision about the run.** Other readers rely on it not being one, and a run with no entry on the list has no such closure to read.
- **Writing the missing stops into old records.** It would invent history for runs that ended months ago in order to end two resumptions.
- **Keeping item reads from one pass to the next.** A kept copy of the tracker goes out of date without anyone noticing, and the harness would still be asking.