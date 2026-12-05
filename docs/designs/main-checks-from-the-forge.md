---
id: main-checks-from-the-forge
kind: design
title: 'Main''s checks from the forge: reading the forge''s result for the target branch''s head instead of running those checks here'
supports:
    - v1-goals
covers:
    - internal/maincheck
    - internal/runstate/maincheck.go
    - internal/readmodel/maincheck.go
checked_at: a588e79669e992e6a21e2f94eadccac5a7d480ad
status: active
revisions:
    - action: created
      by: architect
      at: 2026-12-04T17:33:52.335286Z
      reason: Design for reading the forge's result for main's head instead of running main's checks here (yoyodyne-ifd.429.306), asked for by the operator on November 24 and again on December 4. Read at main a567dc69834b from the code for the check of main, its record and status line, the forge reading and the CI workflow. It also carries the ruling the rule on new waiting records requires for the new 10-minute look. Resent after the word check refused the compound 'main-branch'; nothing else changed.
    - action: amended
      by: architect
      at: 2026-12-04T18:55:38.460764Z
      reason: 'yoyodyne-ifd.429.306: applies the developer''s approved proposal (amendment-d3d66fed). A check the forge has not started is asked to run again only once 30 minutes have passed since the head''s commit time. Only a result where every named check passed or failed, or a commit recorded as could not run after the wait limit, ends the looking for a commit. A commit recorded as could not run because the forge could not be read is read again at the next look. Written from main 70ecf18c; nothing else in the section changes. Resent after the word check refused a hyphenated compound.'
    - action: amended
      by: architect
      at: 2026-12-04T19:24:59.146129Z
      reason: 'yoyodyne-ifd.429.306: applies the developer''s approved proposal (amendment-7a350711). A commit''s final forge result counts as that source''s latest run for the commit, over a ''could not run'' recorded for the same commit because the forge could not be read, whatever order the two were stored in. The warning already filed for that stretch stays in the record and does not stand as the branch''s standing. Written from main b4985cfb; nothing else in the section changes.'
    - action: amended
      by: architect
      at: 2026-12-05T18:45:07.994341Z
      reason: 'Upkeep: the code in internal/maincheck/forge.go records a commit as failed, not could not run, when the wait limit passes and a check that did finish failed; and it settles for good a commit whose forge stayed unreadable past the wait limit, instead of reading it again. Steps 2, 5 and 6 now say so.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-12-04T17:33:52.335286Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5098, for document-5098.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-12-04T18:55:38.460764Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5127, for document-5127.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-12-04T19:24:59.146129Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5149, for document-5149.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-12-05T18:45:07.994341Z
      reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 7, for document-7.1 under the automatic approval policy
---
# Main's checks from the forge

Today the supervisor runs the commands a project lists under `main_checks` on the head of the target branch, on this machine, every `execution.main_check_interval`, whenever the branch has moved ([the checks part](../parts/checks.md), rules 10 to 16). In this repository that list is the whole race check. GitHub already runs build, test, race and vet on every push to main, so the local run repeats work on the operator's machine and slows developer runs' own checks. On November 24, 2026 the operator asked that the harness read GitHub's result instead, that the local run be switched off once that works, and that the interval be 24 hours until then. On December 4 he decided again to stop running the whole race check on main here.

This design says which of a forge's results stand for main's checks, how a project says so, what still runs here, and how the two make one record. It answers the work item for reading GitHub's result for main's head (yoyodyne-ifd.429.306).

It serves the v1 goal of a traceable chain from the brief through work, code changes and verification: main's verification keeps one record saying, for each check, which commit it judged and where the result came from. It keeps the goal that verification is whatever the project declares. The harness learns no workflow file name and no build system. A project names the checks its forge shows, exactly as it already does for `execution.ci_checks.required` ([checks on CI](checks-on-ci.md)).

Read for this design at main a567dc69834b: `internal/maincheck/maincheck.go`, `internal/runstate/maincheck.go`, `internal/readmodel/maincheck.go`, the forge reading in `internal/publish/cichecks.go` and `internal/publish/askagain.go`, `.github/workflows/ci.yml`, and this repository's `.yoyodyne/config.yaml`.

## How a project says so

```yaml
main_forge_checks: [race, test, vet]
execution:
  main_forge_wait_limit: 2h
```

- `main_forge_checks` names checks as the forge shows them on commits of the target branch. On GitHub that is the job name. Empty, the default, reads nothing from the forge, and the project behaves exactly as today.
- The harness never pairs a forge check with a local command. A project that wants the forge to stand for a local check takes that command off `main_checks` itself. Whatever stays in `main_checks` still runs here on `execution.main_check_interval`. This covers a check the forge cannot run, such as tests that only macOS exercises.
- `execution.main_forge_wait_limit` is how long, measured from the head commit's own commit time, the harness waits for every named check to finish on that commit. The default is 2 hours and the shortest allowed is 30 minutes.
- Reading the configuration refuses a non-empty `main_forge_checks` where the project's forge adapter cannot read check results for a named commit. That is the same capability test `execution.ci_checks` uses. A blank name is refused.
- Both keys are the development manager's to change through the reviewed path, as `main_checks` and `execution.main_check_interval` already are.

A project with no forge, or whose forge runs no checks on pushes to its target branch, leaves the list empty and keeps today's behaviour. A name the forge never shows on the branch's commits is never satisfied. Each head then ends as not reported within the limit, which is recorded and reported, never taken as a pass.

## What runs, and when

The forge reading is a second source inside the existing check of main in `internal/maincheck`. It does not get a service of its own. Every 10 minutes, a fixed time held in code, it:

1. Reads the head of the target branch from the remote and fetches it, as the local run already does, falling back to the local branch and saying so where the remote cannot be read.
2. Stops there if the record already holds a final forge result for that commit. A result is final when every named check ended passed or failed, or when it was recorded once the wait limit had passed, as failed or as could not run (steps 5 and 6). A commit recorded as could not run before the wait limit passed, because the forge could not be read (step 6), has no final result, and the next look reads it again.
3. Otherwise asks the forge, in one call, for the named checks on that exact commit, matched by its full identifier.
4. Records the commit when every named check has ended passed or failed. While any is queued or running and the wait limit has not passed, it records nothing and looks again in 10 minutes.
5. Acts as follows on a check that ended cancelled, skipped, or in any other state that judges nothing. On the current head, it asks the forge once to run that check again, as the merge queue already does. A check the forge has not started at all is asked to run again the same way, but only once 30 minutes have passed since the head's commit time. That time is held in code and equals the shortest wait limit allowed. Until then the forge may simply not have queued the check yet, and asking earlier would cancel work it was about to start. Once the wait limit passes without every named check passing or failing, it records the commit, saying which checks and why, and that result is final. It is recorded as failed if any check that did finish failed, with the critical report a failure files (see A failure). Otherwise it is recorded as could not run, with one warning report saying the commit is not taken as passed and will not be read again.
6. Records the commit as could not run, with the forge's error, when the forge cannot be read. Before the wait limit has passed, that result is not final: the next look tries again, and one warning report is filed for each stretch of such results on one commit, as for a local run that could not run. Once the wait limit has passed and the forge still cannot be read, the result is final instead. The commit is settled, is not read again, and the warning says so.

A head that moves on before its checks finish is passed over. Its checks are not waited for, because the newer head holds everything it held. GitHub cancels a queued run on main when a newer push arrives, so a cancelled check on a commit that is no longer the head says nothing and is not recorded.

The forge reading holds no developer slot and no permit for heavy checks. It does not hold back the supervisor's move onto a new build, since nothing runs here.

Restarts lose nothing that matters. Waiting is not written down: the wait limit and the 30 minutes before asking again for an unstarted check are both measured from the head commit's commit time, which Git holds, and the next look after a restart reads the same commit again. The only thing held in memory is that a check was asked to run again on a commit. After a restart it may be asked once more, which costs one extra run on the forge and nothing here.

## A failure

When a named check fails on the head, the harness reads that check's output through the forge adapter, as it does for a run's CI failure. It records the failing tests the output names, keeps the masked output in the run's output file as the local run does, and files the critical report it files today. The report names:

- the commit;
- each failing check, with a link to the forge's result for it;
- the failing tests, where the output names them;
- the last commit on which the forge's named checks all passed, and the commits between, up to twenty;
- that it is reliability work at priority 0.

Where the output cannot be read, the report says so and keeps the link.

The forge's failure is not run a second time to tell a test that fails under load from one that fails on the commit. That distinction exists for this machine, where the checks share the processor with developer runs. The forge runs each job on a machine of its own, so a test that fails there has failed on that commit.

## One record

Both sources write to the record of checks on main that exists today, through its existing way of saving.

- Each run gains a `from` field: empty for this machine, which is what every existing record means, and `forge` for a reading. A run holds results from one source only.
- Each check result gains a `url`, set for a forge result. For a forge result, `command` holds the check's name as the forge shows it. `took` is from the forge's start and end times, which the forge reading gains alongside the start time it already returns.
- The run's start is the earliest check's start and its end is the latest check's end. The time the harness read it is kept in `detail`.
- No schema version changes, because an absent field reads as this machine.

The standing of the branch is worked out for each source separately: the latest run, the latest run with a result, and the latest run that passed. A local run therefore never skips a commit because the forge has a result for it, and the other way round. A failure keeps standing until a later commit's result from the same source passes, whatever the other source says. Because a forge reading records a commit only when every named check has ended, a later head whose checks are still running or ended without judging anything can never cover an earlier failure.

The record is ordered by when each run started, and a forge result starts at its earliest check. So a commit's final forge result can be stored ahead of a look at the same commit that was recorded as could not run because the forge could not be read (step 6), although the final result was read later. A final forge result for a commit always counts as the forge's latest run for that commit, over any such could not run result for the same commit, whatever order the two were stored in. The warning report already filed for that stretch stays in the record as the account of it. It does not stand beside the final result as the branch's standing. No other could not run result can follow a final result on the same commit, because step 2 stops looking at a commit once its result is final.

## Status

`yoyo status`, and every surface that reads the same summary, shows one line for each source in use. The line says when the branch last passed that source's checks, on which commit and at what time, and otherwise gives the latest result as today. For example:

```
Checks on main, from the forge: last passed on main at 1a2b3c4d5e6f, at 09:12 PST
Checks on main, on this machine: last passed on main at 0f9e8d7c6b5a, at 03:00 PST
```

A project using one source sees one line, as it does today, with the source named.

## The ruling on new waiting records

The rule that new records of waiting work carry a ruling first ([new-waiting-records-need-a-ruling](../decisions/invariants/new-waiting-records-need-a-ruling.md)) applies here because the forge reading adds a schedule that checks something again. This is that ruling.

None of the four lists in the design for fewer lifecycle states fits, because nothing waits on this schedule. It holds back no work, run, item or intake, and owes nothing. It records results about commits that have already landed. It writes no new file and no new record: its results go into the existing record of checks on main through that record's existing way of saving, and the check of main stays its only writer. What is in progress is never written down.

## How this fits the other designs

- **Merge queue pace.** The merge queue took the whole race check off each candidate on the condition that it runs on main. A forge race check named in `main_forge_checks` meets that condition, so this repository can move `make race` from `main_checks` to the forge's `race` without changing what the queue runs.
- **Checks on CI.** Nothing changes for a run's own checks. The forge reading code is the same code, asked about a different commit.
- **This repository.** Once this is built, the operator's assistant sets `main_forge_checks: [race, test, vet]` and empties `main_checks`, or keeps any check GitHub cannot run in it. No build piece edits the configuration.

## Alternatives rejected

- **Pairing each forge check with the local command it replaces.** The harness cannot know that two checks are the same. A wrong pair would silently drop a check. Two lists the project keeps itself say exactly what runs where.
- **Reading a workflow by its file name.** It would build one forge's layout into the harness. A check's name, as the forge shows it, is what the project already names for its runs.
- **Writing down a wait for each head.** It would add a record of waiting work for no gain. The head commit's time already says how long it has waited, and a restart reads the same commit again.
- **Waiting for every head's checks, including heads already passed over.** It holds nothing back, but it spends forge calls on commits a newer head already covers. GitHub's own cancelling of queued runs on main would turn most such waits into results that say nothing.
- **Running the forge's failing tests a second time.** It would delay the critical report by a whole job, to draw a line that only matters on this machine.
- **Asking the forge for a result on every look, even for a commit already recorded.** It costs one call every 10 minutes for nothing.

## Build pieces

Each is sized to the work item size rule.

- **Reading the forge for main's head**, about 450 changed lines with tests. It covers:
  - the configuration keys and their checks when the configuration is read;
  - the end times in the forge reading;
  - the `from` and `url` fields and the standing for each source;
  - the forge source inside the check of main, with the 10-minute look, asking once to run again, the wait limit, could not run, and the critical report with its link and kept output.

  Tests cover a pass, a failure, a check not reported in time, a cancelled one asked to run again, an unreadable answer, a head that moved, a later head that does not cover an earlier failure, and a project with an empty list, which behaves as today.
- **Showing it and saying how to set it**, about 200 changed lines. It covers:
  - one status line for each source in the summary every surface reads;
  - wiring the forge source into the supervisor with the product's forge adapter;
  - the configuration guide's section on the checks run on main, saying how to set `main_forge_checks` and the wait limit and what still runs here.

  Built after the first piece.

## How a reviewer checks an implementation

- With `main_forge_checks` empty, nothing is read from the forge, and the record and status are as today.
- With it set, a commit is recorded from the forge only when every named check has ended, and only for the commit the forge says each check ran on.
- No local command runs for a forge result. The commands left in `main_checks` still run here on their own interval, and their standing is not changed by a forge result.
- A failure files one critical report naming the commit, the failing check, its link, the last passing commit and the commits between.
- A check not reported within the limit, cancelled or skipped after one request to run again, or unreadable, is recorded as could not run with the reason and is never shown as passed. A recorded failure stays the standing until a later commit passes that source's checks.
- A restart neither records a commit twice nor starts any wait from zero.
- Status shows one line for each source in use, naming it.
- The configuration is refused for a forge adapter that cannot read check results.