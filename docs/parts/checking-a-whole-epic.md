---
id: checking-a-whole-epic
kind: part
title: 'Checking a whole epic: whether everything its description asks has been delivered'
supports:
    - design-document-upkeep
covers:
    - internal/epiccheck/*.go
checked_at: 488e04f450fc74eba8c9d04fde6e7703e528091c
built: built
parent: epic-mode
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-12T07:16:15.760164Z
    reason: Splits the check of the whole epic out of the epic mode part description, which is about 11 bytes under its 16 KiB limit (reviewer's report on the epic wake fix, yoyodyne-k6af). The text moves unchanged. This part covers internal/epiccheck/*.go, more specific than the epic mode part's folder entry, so it decides for those files and stays within its parent's covers. The epic mode part is revised next to drop the moved text and link down here.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-12T07:16:15.760164Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5840, for document-5840.1 under the automatic approval policy
---
# Checking a whole epic

Part of: epic-mode

## What the part does

When an epic's members are done, a reviewer session that did none of the epic's work reads the declared checks' results on the commit and says, for each thing the epic's description asks, whether it is delivered. This part gathers what that session is given, asks it, and keeps its answer. The rules it carries out are in [the design for checking a whole epic](../designs/epic-mode-whole-check.md); this description says how the code does it now. A member status counts done by a tie to the item that delivered it is given that item's landed change as its own, with the reason the closing role gave, and the sessions of that item's runs count among the member's (`tiedChange` in `internal/cli/epiccheck.go`, `Delivered` in `epiccheck.go`). It was split out of [the epic mode part](epic-mode.md) so that part stays under its size limit, and it is filed under it.

The session is also given the latest check and test of each environment that passed where the harness runs the declared checks, in any run of a member, of an item the operator took out of the epic, or of a child either holds, naming the run; taking an item out does not undo a step taken on the machine, so its pass still counts. A step the description reserves for a person that sets up one of those environments, such as installing something for the whole machine, counts as taken on that pass, because the environment's check cannot pass otherwise. A step with no such pass is still reported as not taken, saying what would settle it. A pass under the developer's restrictions is not given, because it says nothing about the machine.

An environment's test names the commit it ran on, and where that is not the commit the check reads, the session is told whether the pass stands for it: it does where nothing the test covers differs between the two commits, which is every file listed by the path check that runs the same command as the test, and that list itself. A pass stands only for its own commit where no path check runs the test, or the two commits cannot be compared. So a later landing that leaves the test's files alone does not make the check ask for the test again on the newer commit. Where a run of a member, or of an item the operator took out, passed an environment's test and no such pass stands for the commit read, the harness runs that test itself on that commit before the session, after its install steps, reserved in the epic's progress and charged to it; a failure is given as what the epic lacks.

## Rules that must hold

1. The answer to a check of the whole epic is kept only where the session that gave it wrote, reviewed or judged none of the epic's work. Any other answer is refused and nothing of it is kept.
2. Every paid call is reserved in the epic's progress before it is made, and its identifier is written down first, as for every paid call an epic makes; a restart never pays twice for one check.
3. A check of the whole epic that is owed is made past the epic's budget.

## What it connects to

- What is remembered of each naming (`internal/epicprogress`), where each check is reserved and its answer kept.
- The declared checks, taken from merge queue candidates or the scheduled check of the target branch, or run on the commit, and an environment's install steps and test (`internal/maincheck`, `environment.go`).
- The environment results each run recorded (`internal/runstate`, `environment.go`).
- The path checks' lists (`internal/checks`) with Git in the primary checkout, which say whether a pass on one commit stands for another.
- The provider session that checks: fresh, never resumed, allowed to write nothing.

## Where its code is

In `internal/epiccheck`, with a test file beside each file: the check itself in `epiccheck.go`, and what the session is given in `given.go`. The epic mode part still covers the folder; this description covers each of its Go files, because a file pattern is more specific than a folder.

## How to test it

Run the project's Go tests for `internal/epiccheck`. The records are plain files under a state root, so a test makes a state root of its own and writes the records it needs. A change to checking needs a case where the process stops between reserving a call and keeping its answer.

## Known traps

- **A refused answer** is kept as the call's result, marked as one whose result cannot be known and saying why it was refused, so the check is not started again under a new identifier with the same inputs. It goes to the development manager as any such result does, and is made once more under the same identifier when she handles the report. An answer of taken out may begin with the item's identifier and go on with its title; only the identifier is kept, and it must match an item taken out whole.
- **Checks stopped by a restart are not a result.** The project's checks, and an environment's test, run for the check of the whole epic run inside the long-running harness process, so when it stops or restarts, such as to move onto a new build, it stops them part way, and a check cut short reads as failed with exit code -1, naming no failing test. Where the work making the check was stopped, nothing is kept under the checks' reservation, no session is asked, and the check stays under way, so the restarted harness runs the checks again on the same commit (`ErrChecksStopped`). A check stopped for any other reason, such as reaching its time limit or printing nothing for too long, is a result, and its line says what stopped it (`internal/maincheck`, `endedNamingNoTest`).
