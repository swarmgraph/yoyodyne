---
id: checks
kind: part
title: 'Checks: how the project''s declared checks are run, and the run on the main branch'
supports:
    - design-document-upkeep
covers:
    - internal/checks
    - internal/maincheck
checked_at: f0a811d9f7b8119497d8d22f5349ecd63d2e5c25
status: active
revisions:
    - action: created
      by: architect
      at: 2026-12-03T18:20:46.071834Z
      reason: 'Third part description for the part descriptions work: checks, the next in section 3 of the design document upkeep design. Written from the runner, the narrowing of Go packages and the main branch run read at main eff68b3b92e5. Covers the checks and main branch check folders; the forge check belongs to the integration part. Lists the unread rest of the checks folder as not yet covered.'
    - action: amended
      by: architect
      at: 2026-12-04T19:44:53.521326Z
      reason: Rules 10 to 16 read as covering every run of main's checks. The reviewer of the forge reading of main's head (yoyodyne-ifd.429.306) found that the forge reading keeps its schedule in code, never reruns failing tests, and does not hold back a new build, so it would read as breaking these rules. The rules now say they cover the run on this machine and point to the forge design, written from main f0a811d9. Rules 1 to 9 are unchanged.
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-12-03T18:20:46.071834Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4727, for document-4727.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-12-04T19:44:53.521326Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5151, for document-5151.1 under the automatic approval policy
---
# Checks: how the project's declared checks are run, and the run on the main branch

## What the part does

A project declares its checks as lines of shell. The harness knows nothing about what they do: it runs the lines the project lists, in order, and records how each one ended. This part is the one runner every list of checks goes through. That covers a developer run's checks, a landing's checks, and the supervisor's regular run on the head of the target branch.

It does five things:

- Runs one list of checks in one directory, each under a time limit, and records what each spent against what it was given.
- Tells every check which Go packages the change touches, so a check that wants to can run only those.
- Reads what a failing check printed, for the names of its failing tests, where the project declares how its checks name them.
- Runs the checks the project lists for the main branch on the head of that branch, on a schedule, and reports what it finds.
- Where the project names `main_forge_checks`, reads the forge's result for those checks on the head of the branch every ten minutes instead of running them here, and keeps it in the same record, marked as from the forge ([main's checks from the forge](../designs/main-checks-from-the-forge.md)). The branch's standing is worked out for each source separately, and `yoyo status` shows a line for each source in use.

## Rules that must hold

1. Every check runs through the shell in the directory it was given. Its environment is built from a fixed list of allowed variables, not from the harness's own environment. The Go build cache is pointed inside the repository being checked, and the run the check belongs to is named in it, so anything it leaves running is found and stopped when the run ends.
2. The provider programs are hidden from every check's search path. The exception is a check the project marks as needing them.
3. Each check gets the smallest of three limits: its own, what the list's whole limit has left, and what the deadline of the work that started it has left. The record names which of the three it was. A list's limit that is scaled for the machine's load only ever rises, so it never takes back time a check was already given.
4. A check that the list's limit has nothing left for is recorded as stopped without being started. A check that would be given no time would be killed as it began and read as a check that ran.
5. A run asked to stop between two checks starts no further check. The next one is recorded as not started, which judges nothing.
6. The list stops at the first check that fails. Some checks exit with an error and say they could not run, by the project's convention or because the machine refused to start their tool. Such a check judged nothing, and the list goes on. If its output also names a failing test, it did run something that failed, and it is judged a failure.
7. Checks the project marks as heavy wait for a place among the machine's heavy checks before they launch. Time spent waiting for a place is never counted against the list's limit. The place is given back once every process the check started is gone, whatever the check came to.
8. Known secret values are masked in every command and every line of output before anything is recorded. Every line a check prints goes to the run's event log. The copy kept for the failure report is cut to size, and the cut is said in the stream, naming the log that has the rest.
9. Reading failing test names describes a failure and judges nothing. A check that failed has failed, whether or not its tests could be named.
10. The run of main's checks on this machine never works in the operator's checkout and never moves a branch. It checks the head of the branch out, detached, in a worktree of its own under the product's state folder, and removes that worktree afterwards however the run ended.
11. The run on this machine reads the head of the branch from the remote and fetches it. Where the remote cannot be read, it checks the local branch and says so in the record. A branch that has not moved since the last result runs nothing and records nothing.
12. A check that fails in the run on this machine, and whose output names failing tests, has those tests run once more on the same commit. A test that passes on that second run is reported as a warning: it fails when the machine is busy. A test that fails again, or a failure that names no test, is reported as critical. A critical report names the commit, the failing tests from both runs, the last commit the checks passed on, and the commits between, up to twenty, and says it is reliability work at priority 0.
13. In the run on this machine, each failing test's output from both runs is kept, masked, in one file per run, and that file is written before any report, so the record and the report can name it.
14. A run on this machine that could not run files one warning report for each stretch of such runs on one commit. The next try comes ten minutes after it ended, or after the full interval if that is shorter.
15. The schedule for the run on this machine is kept in its record, not in memory. The next run is due one interval after the latest one started. A supervisor that restarts onto a new build neither starts a run early nor forgets one is due.
16. A run on this machine that is under way holds back the supervisor's move onto a new build until it ends. A whole race suite takes longer than the gap between two landings.

Rules 10 to 16 cover only the checks a project lists under `main_checks`, which run on this machine. Reading the forge's result for the checks a project names under `main_forge_checks` follows [main's checks from the forge](../designs/main-checks-from-the-forge.md) instead, and differs from these rules on purpose: its 10-minute schedule is held in code rather than kept in the record, a failure the forge reports is never run a second time, and it never holds back the supervisor's move onto a new build, because nothing runs here. Both write to the same record of checks on main, which keeps each source's results apart.

## What it connects to

- Developer runs and landings, which hand it their lists of checks and keep each result as it ends, so the checks that already passed survive a list stopped part way.
- The record of heavy check places, which it asks for a place before each heavy check.
- The run's event log, which receives every start, every line of output and every ending.
- The report pile, which receives the main branch run's warnings and critical reports.
- The supervisor, which runs the main branch run as one of the things it keeps going, and asks it whether a run is under way before moving onto a new build.
- Git, through which the main branch run reads, fetches and checks out the head of the branch, and from which the forge reading takes the head commit's time.
- The forge adapter (`internal/publish`), through which the forge reading asks for the named checks on one commit, reads a failing check's output, and asks the forge once to run again a check that ended without judging the commit.

## Where its code is

The runner, and how the changed Go packages are worked out, are in the checks folder, `internal/checks`. The main branch run and the keeping of its failing test output are in the main branch check folder, `internal/maincheck`; the forge reading is `forge.go` there. Every file in both folders has a test file beside it, apart from the file holding the checks folder's time limits.

The checks folder also holds code this description does not yet cover:

- the restrictions a developer session's checks run under, and the macOS sandbox profile;
- checking a run's environment;
- installing;
- how a check's own limit is scaled for the machine's load;
- the record of heavy check places and its measurements;
- how failing test names are read from output;
- the paths a change touches;
- the one rerun given to a failure confined to tests the change did not touch;
- the convention a check uses to say it could not run;
- how the provider programs are hidden;
- how a check is started at a lower priority.

A developer changing any of those reads the code first, and adds what it does here in the same change.

## How to test it

Run the project's Go tests for the checks folder and the main branch check folder. A change to how limits are worked out needs a test where the list's limit, the check's own limit and the caller's deadline each turn out to be the smallest. A change to the main branch run needs a test of a restart between two runs.

## Known traps

- **Two sources write one record.** The run here and the forge reading each run off the supervisor's goroutine and both save to the record of checks on main, so the save is made one at a time inside the check of main. Read the standing with the source you mean: `runstate.ReadMainCheckStanding` takes it, and a forge pass never covers a failure here or the other way round. The record keeps its bound of runs for each source, so frequent forge readings never push this machine's last passing run out. The record is ordered by when each run started, and a forge result starts when its earliest check did, so it can be stored ahead of a look on the same commit that could not read the forge; the standing therefore never lets a run that could not run stand as the latest over a result for its own commit. To tell a repeat of the same trouble from a new one, read the latest stored run (`runstate.LatestMainCheckRun`), not the standing.
- **The forge reading's waiting is not written down.** Its wait limit is counted from the head commit's own commit time, and only which checks were asked to run again is held in memory. A commit is settled once it has a forge result that passed or failed, or a could not run recorded after the wait limit; a could not run recorded earlier, for a forge that could not be read, is tried again at the next look.

- **Elapsed time alone does not say which limit stopped a check.** The list's limit or the caller's deadline can leave a check far less than its own. Keep the fields that record the limit given, whose limit it was, and whether the list or the caller stopped the check. They are how a slow suite is diagnosed before it starts failing work that was passing.
- **Waiting for a heavy check place must stay outside the time a check is given.** The wait happens before any limit is worked out. Moving it after would count the machine's queue against the change.
- **Working out the changed packages is built in for Go.** It reads the tree and the import lines instead of running the Go command, because a full package listing would cost more than narrowing saves on a small change. It also adds the packages that import a changed one, directly or through other packages, reading every Go file whatever its build constraints. Test files count only for their own package.
- **When narrowing gives way to the whole module.** A root that is not a Go module, a change to the module or workspace files, a change to vendored code, or imports that cannot be read all give the whole module, with the reason recorded on the check's start event.
- **What narrowing leaves to other checks.** A file above every package, such as a document or a workflow, belongs to no package. It is left to the checks that run whole, and the check of the merge candidate covers what narrowing does not name.
- **The Go reading is due to move.** On November 27, 2026 the architect ruled that it move behind a reading the project declares, under the goal that the harness supports any language. Until that is built, a check that never reads the variable naming the changed packages runs as it always did.
- **The second run on main narrows only through an environment variable.** The harness cannot narrow a check itself. It names the failing tests in that variable, one to a line. A check that reads it runs only those tests; one that does not runs whole again, which still answers the same question.
- **Clearing up after an interrupted main branch run.** It removes only that run's own directory inside the work folder, held open so nothing outside it can be reached. It unlocks and force removes a worktree an interrupted checkout left locked, which Git otherwise refuses to remove.
