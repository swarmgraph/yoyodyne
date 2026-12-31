---
id: live-sandbox-checks
kind: design
title: The harness runs the live provider sandbox checks itself, as a step of its maintenance pass
supports:
    - v1-goals
built: partly built
parent: provider-adapters-and-endpoints
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-31T00:28:16.754349Z
    reason: 'yoyodyne-hczrn: the design was still marked proposed and said the live checks existed only as opt-in tests that nothing runs. Build pieces 1 and 2 landed on December 27, 2026 (yoyodyne-ifd.435.32). Read against main 7cbf0e1cd: internal/backend/claudecode/sandboxchecks.go, internal/maintain/sandboxchecks.go, internal/cli/sandboxcheck.go and the supervisor passes guide. The mark becomes partly built, and pieces 3 and 4 are named as not built with their open items. No decision changes.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-31T00:28:16.754349Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 233, for document-233.1 under the automatic approval policy
---
# The harness runs the live provider sandbox checks itself, as a step of its maintenance pass

Part of: overview > provider-adapters > provider-adapters-and-endpoints

Written December 25, 2026, for the item asking the harness to run the live Claude Code sandbox checks itself (yoyodyne-ifd.435.32), and for developer report 28d39d2a on that item. Read at main 4008b0fb: `internal/backend/claudecode/conformance_test.go`, `internal/backend/claudecode/subagentcheck.go`, `internal/maintain/maintain.go`, `internal/maintain/trackersecrets.go`, `internal/maintain/buildcache.go`, and `runstate.SweepStep` in `internal/runstate/sweep.go`.

It serves the goal that development runs nearly autonomously: no person is asked to run a check the harness can run. It also keeps the goal that safety invariants hold whatever the configuration says, because these checks are what notices when a provider release changes what a session may read or write.

## What is there today

Read at main 7cbf0e1cd on December 30, 2026. No test was run for this reading. Before this design, the live checks against the installed Claude Code program existed only as tests that ran when `YOYODYNE_CLAUDE_CONFORMANCE=1` was set. Nothing set it, so none had run against a real program.

Build pieces 1 and 2 landed on December 27, 2026 with the item asking the harness to run these checks itself (yoyodyne-ifd.435.32).

Built:

- **The Claude Code checks as harness code** (`internal/backend/claudecode/sandboxchecks.go`). There are six: a developer session starts; a reviewer session starts; a developer reads a file outside its worktree; a developer writes in its repository's Git directory and not beside it; `mktemp -d` lands in the run's own scratch folder, which is checked on macOS only; and a developer cannot write the install cache. The opt-in tests call the same function.
- **The maintenance step**, named `sandbox` (`internal/maintain/sandboxchecks.go`, with the provider, model and spending check it uses in `internal/cli/sandboxcheck.go`): when it is due, the spending check, the reading kept on the step's own entry, and one warning report to the development manager for each version and set of failing checks. A round that could not be taken, such as one where nobody is logged in, is recorded as failed and tried again an hour later. [What the supervisor's passes do](../guides/supervisor-passes.md) describes the step and how to read the last result.

Not built:

- **The checks of the services folder**, build piece 3, which [the keychain decision](../decisions/harness-secrets-out-of-the-keychain.md), point 3, asks for: that a session is refused a listening socket, a file and a keychain entry the harness made for the check. Its item is open (yoyodyne-ifd.435.113). Until it lands no report from this step is critical, because the checks that would make one so do not exist.
- **The same checks for Codex**, build piece 4. Its item is open (yoyodyne-ifd.435.114). Until it lands the step checks Claude Code only, and is skipped, saying why, in a project where no agent runs on it.

Before every developer invocation, the harness also asks the installed CLI whether it applies the settings a run is launched with (`settingscheck.go`, `subagentcheck.go`). That check sends no prompt, so it costs no model call. What it cannot show is how the sandbox behaves when a session actually tries something. The live checks show that, and each one costs a model call.

## The decisions

1. **The checks are code built into the harness, not tests.** `go test` needs the yoyo source and a Go toolchain, and an installed harness running on someone else's project has neither. Each live check becomes a function in the provider's adapter package, such as `internal/backend/claudecode`, beside the existing check of the settings a run is launched with. It returns, for each check, its name, passed or failed, and one line saying what was tried and what came back. The existing opt-in tests stay as thin callers of the same functions, so a person working on yoyo can still run them by hand. Nothing depends on anyone doing that.
2. **They run as a step of the supervisor's maintenance pass.** That pass runs outside any session, which is what the checks need. Each check runs in a throwaway repository and worktree the step makes under the harness's temporary folder for checks, and the step removes them afterwards. Each check starts a session through the adapter's ordinary run, with the developer's or the reviewer's own settings, so what is checked is what a real run gets. Where it can, a check judges by what the session actually did: whether a file appeared, or whether a planted random line came back. It does not take the session's word for it.
3. **When the step is due.** For each provider the step reads the newest result it recorded in earlier maintenance passes. It is due when there is none, when the installed program's version differs from the version on that result, or when that result is 24 hours old or more. Otherwise the step records itself as skipped, saying when it is next due. A pass record that has been pruned only makes the step due one pass early.
4. **What it costs.** About six model calls for each provider, once a day or when the version changes. Each call uses the lightest model the adapter offers, at its lowest effort, with a two-minute limit. Before each call the step asks the harness's spending check. If spending is paused, the step records itself as skipped with that reason and takes no reading, so it is due again at the next pass.
5. **Where the result is kept.** It is a new optional field on the step's own entry in the maintenance pass record, `runstate.SweepStep`, as the release step's reading of release tags already is. It holds the provider, the installed version, the yoyo build, the time, and each check's name, outcome and line. It is written only when the pass record is saved, as it is today. A step that could not take a reading at all, such as one where the provider could not be reached, is recorded as failed with the reason, and has no reading. The maintenance pass's existing handling of failed steps covers it.
6. **Who is told about a failing check.** The development manager. Where a reading has a failing check, the step files one report addressed to the development manager, naming the provider, the version, and each failing check with its line. It is a warning, or critical when a check of the services folder or the keychain entry failed. Each report is filed once for each provider, version and set of failing checks, and is known again by a short fingerprint carried in the report's run id, as the secrets step's reports are. It is never addressed to the operator. Deciding what to do about a provider release that changed the sandbox is her work: admitting a fix, or holding intake through the existing brake. A failing check does not stop runs by itself. Stopping runs would be a new decision about what may start, and nothing here needs one.
7. **How to read the last result.** `yoyo status` and the health reading already show the maintenance pass's steps. The step's line there says when it last took a reading, on which version, and how many checks passed. The supervisor's maintenance pass guide gains one paragraph saying so.

## The rule on new waiting records

This is the ruling that [the rule on new waiting records](../decisions/invariants/new-waiting-records-need-a-ruling.md) asks for before this is built.

None of the four lists fits, because nothing here waits:

- the recoverable failures of a boundary are about a call that failed and is tried again, and a check that took its reading did not fail;
- the stop causes of stopped run recovery are about runs that stopped, and no run stops;
- the follow-ups' list of checks is about one role waiting on another, with an owner and deadlines, and nobody waits on anybody here;
- the reasons a pull records are about ready work it did not start, and nothing ready is held back.

What this adds is a schedule that checks something again: the due rule in point 3. That is ruled here. It adds no file, queue, list on a surface, overdue setting or decision. The result is a field on an existing record, written only by that record's existing way of saving, which the rule says is not a new record. Failures go into the existing report store, through the same kind of filing the maintenance pass's other steps already do. The step is the only writer of its own field.

## Alternatives rejected

- **Keep the checks as `go test` and have the harness run them.** That works only where yoyo is built from a checkout with Go installed, which is not true of a harness running on someone else's project.
- **A file of its own holding the last result.** It would need its own ruling and its own writer, and it would say what the maintenance pass record already holds.
- **Run them before every developer run.** That costs six model calls a run to learn something that changes only when the provider is updated.
- **Run them on a schedule of their own beside the maintenance pass, as the forge check runs.** The forge check runs separately because it must not wait behind slow maintenance. A daily check has no such need.
- **Stop runs when a check fails.** A run that can no longer read outside its worktree, or write in its Git directory, already fails loudly on its own. Stopping every run would also be a new decision about what may start.

## Build pieces

Each can be checked on its own. Turning them into work items is the development manager's, and their order is the Lead Product Manager's.

1. **The Claude Code checks as harness code.** The five checks above move from the test file into a function in `internal/backend/claudecode` that returns each check's outcome and line. The opt-in tests call it. Tests use a fake process runner, and show a pass and a failure for each check, judged by what the session did rather than by its reply. About 400 to 500 changed lines.
2. **The maintenance step.** The due rule of point 3, the spending check of point 4, the reading on the step's entry of point 5, the report of point 6 filed once for each fingerprint, the status line and the guide paragraph of point 7. Tests show: a version change makes the step due; a reading under 24 hours old on the same version makes it skipped; a paused spend makes it skipped with no reading; a failing check files one report addressed to the development manager and a second pass on the same version files none; and nothing is addressed to the operator. About 400 to 500 changed lines.
3. **The checks of the services folder from the keychain decision.** The step makes a listening socket and a file in the services folder, each holding no secret, and a keychain entry made as setup used to make one, and removes all three afterwards. It records what connecting, reading and reading the keychain password returned, in a developer session and a reviewer session. A missing path counts as a failure, and so does any answer from the keychain entry. About 400 to 500 changed lines.
4. **The same checks for Codex.** The checks of pieces 1 and 3 that apply to a Codex session, in `internal/backend/codex`, run by the same step. About 400 to 500 changed lines.

Pieces 2 to 4 build on piece 1. The item for the harness running the live Claude Code checks itself (yoyodyne-ifd.435.32) is done when pieces 1 and 2 have landed and one recorded reading on this machine's installed Claude Code is shown.

## What a reviewer can check

- No check runs from inside a session, and every throwaway repository, socket, file and keychain entry is removed afterwards.
- The step is skipped unless the version changed, the last reading is 24 hours old or more, or there is no reading.
- Every model call is preceded by the spending check.
- The reading is kept only on the step's entry in the maintenance pass record, and no new file is written.
- A failing check is reported to the development manager once for each provider, version and set of failures, and never to the operator.
