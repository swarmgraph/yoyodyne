---
id: checks-on-the-forge
kind: part
title: 'Checks on the forge: a developer run waits for the forge''s required checks instead of running them here'
supports:
    - design-document-upkeep
covers:
    - internal/config/cichecks.go
    - internal/publish/cichecks.go
    - internal/orchestrator/cichecks.go
    - internal/orchestrator/ciconflict.go
checked_at: e9019bfe27c139cea847d8194298b2a356076d25
built: built
parent: checks
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-22T04:28:33.554782Z
    reason: 'The checks part is at about 16,300 of its 16,384-byte limit once the live check runner is listed (report 4b01dc36, filed for each factory saying how to tell a landed change is live, yoyodyne-l174n), so its next correction would be refused. This splits out checks on the forge: rules 17 to 23 of that part move here unchanged as rules 1 to 7, with its one trap. It covers the four checks-on-the-forge files by name. The parent''s next revision replaces those rules with one line linking here, keeps rules 1 to 16 numbered as they are, and drops those four files from its code list, so no file is covered twice once both land.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-22T04:28:33.554782Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6599, for document-6599.1 under the automatic approval policy
---
# Checks on the forge: a developer run waits for the forge's required checks instead of running them here

Part of: overview > checks

## What the part does

Where a project turns on `execution.ci_checks`, a developer run does not run its full checks on this machine before review. It runs a short local check, pushes the commit, keeps a draft pull request for it, and waits for the forge's required checks on exactly that commit. Review starts once they have passed. Where the forge cannot answer, the run falls back to running the full checks here.

The runner every list of checks goes through, and the run of checks on the head of the main branch, are in [the checks part](checks.md). These rules were rules 17 to 23 of that part until December 21, 2026, when they moved here because that part had nearly reached its size limit. Their wording is unchanged. Every decision about checks that still applies is in [the checks design](../designs/checks-design.md).

## Rules that must hold

1. The run takes this flow only when the switch is on, a forge is wired, and the run is a developer's change before review. It runs the short local check, pushes the exact commit, opens or updates its draft pull request, records the wait on the run, and gives its developer slot back. A later process reads the forge for that commit from the record and carries on; it never pushes a different commit or starts the wait again.
2. Review starts only once every required check has passed on exactly the pushed commit. A result for an earlier commit is never carried forward. A passing result is recorded with a digest of the forge's workflow files at that commit, so a change to them withdraws it.
3. Where the wait ends any other way, because a required check was cancelled or skipped, never started within the wait limit (60 minutes unless configured), the forge cannot be read, or the switch was turned off, the run runs the full declared checks here over the same commit and goes on from their result. None of that spends a repair round.
4. A required check that failed on the forge is a failed check, not an outage. It goes back to the developer with the failing checks, the failing tests and the end of each check's output (the last 200 lines, at most 16 KiB), secrets and terminal control characters removed, and spends one repair round. A failed check whose log cannot be read still goes back, saying why, and is never a reason to run the full checks here.
5. After the full checks ran here instead, the forge is read again for the same commit once they pass and once more before an approved change is promoted. An answer found then is recorded on the run, and a failure from the forge counts even though the checks here passed.
6. Every look at a waiting run first asks the forge whether the pull request conflicts with its target, because GitHub starts no checks on one it cannot merge. A conflict ends the wait before anything the checks say: the run brings the target in and replays its change. A clean replay is checked by the short local check, pushed, and waited on at its new head. One that does not replay goes to the same run's developer as its next conflict attempt, from the same allowance used when the merge queue hands a conflict back. Neither spends a repair round or a review round, and neither the full checks nor a review runs on the conflicting head.
7. The setting chooses where checks run and grants nothing. It is refused when read if it names checks the project does not declare, and refused once turned on if the project's forge adapter lacks a capability the flow needs. The adapter's list of capabilities is written by hand and each one is tested against a fake forge command beside the adapter, so a capability cannot be claimed in the configuration and missing in the adapter.

## What it connects to

- The runner in [the checks part](checks.md), which runs the short local check and, where the wait gives way, the full declared checks.
- The forge adapter (`internal/publish`), through which the wait pushes the run's branch, keeps its draft pull request, reads the required checks and the workflow digest, and asks whether the request conflicts.
- The run record (`internal/runstate`), which holds the wait, how it ended, and any later answer from the forge.
- The merge queue, whose allowance for conflicts a conflict during the wait draws on, and before whose promotion the forge is read once more.

## Where its code is

The setting and its refusals are `internal/config/cichecks.go`; what the flow asks of GitHub is `internal/publish/cichecks.go`; the wait is `internal/orchestrator/cichecks.go`, and a conflict during it is `internal/orchestrator/ciconflict.go`. These rules were written from those four files' comments and function lists at main e2734190, not from their function bodies. Each file has a test file beside it.

## How to test it

Run the project's Go tests for the four files. A change to the wait needs a test where a second process picks the wait up from the record.

## Known traps

- **The wait is written down, unlike the forge reading of main.** Anything that decides the wait reads the run record, never memory, or a restart would push again or wait twice.
