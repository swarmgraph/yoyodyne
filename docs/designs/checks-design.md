---
id: checks-design
kind: design
title: 'Checks: what runs where, when a check waits, and when one may be narrowed or kept'
supports:
    - v1-goals
covers:
    - internal/checks
    - internal/maincheck
    - internal/runstate/maincheck.go
    - internal/readmodel/maincheck.go
    - internal/config/mainforgechecks.go
    - internal/config/cichecks.go
    - internal/config/heavychecks.go
    - internal/publish/cichecks.go
    - internal/orchestrator/cichecks.go
    - internal/orchestrator/ciconflict.go
    - internal/orchestrator/heavychecks.go
    - internal/orchestrator/heavychecksqueued.go
checked_at: fe42ef98cd48a861886f5cfa85aa9568b229784c
built: partly built
parent: checks
status: active
revision: 7
changed:
    action: amended
    by: architect
    at: 2027-01-01T20:37:16.365385Z
    reason: Sent again after the reviewer refused document-549.1. It records the decision of January 1, 2027 that checks on CI are refused when the configuration is read where approvals.publishing is human. The lists of what is built, not built and still owed now carry that decision, with its build piece. The text says that the change drawing the steps of a run (yoyodyne-ifd.436.30) waits in the merge queue instead of describing it as landed, and names the one guide that describes the pair. Sentences that waited on the release step taking its turn among heavy checks (yoyodyne-y4xba), which landed on December 30, 2026, now say it is built. Read at main fe42ef98c and at that change's commit 284aab846. No test was run.
approved:
    policy: approvals.designs
    revision: 7
    by: harness
    at: 2027-01-01T20:37:16.365385Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 554, for document-554.1 under the automatic approval policy
---
# Checks: what runs where, when a check waits, and when one may be narrowed or kept

Part of: overview > checks

A project declares its checks as lines of shell, and the harness runs what it declares without knowing what any of it does. This design states every decision about those checks that still applies: which checks run on this machine and which on the forge, how a run waits for the forge, how the checks on the head of the target branch are run or read, how many heavy checks may run at once, when a run's checks may be narrowed to what its change touches, and when a run that repeats an earlier one may be left out. For how the code does each of these today, read [the checks part](../parts/checks.md).

It serves the v1 goal of a traceable chain from the brief through work, code changes and verification: every check that runs, waits, is narrowed or is left out is recorded with its reason, so the record of what verified a change stays complete. It serves the goal to isolate implementation in managed worktrees and integrate successful work automatically, because fewer checks stopped by machine load means fewer runs stopped for reasons outside their work. And it keeps the goal that the harness supports any language: verification is whatever the project declares, and the harness learns no build system, workflow file or language.

## Where this came from, and what stays elsewhere

This design merges five designs, under merging the designs into one per subject (yoyodyne-lssw.3): checks on CI, main's checks from the forge, capacity for heavy checks, choosing checks by what a change touches, and repeated checks. Every rule they held that still applies is stated here, corrected where the code or this repository's configuration at main fdb7c07c says otherwise. The five are retired into the history folder once every link to them points here, and each names this one.

Three related documents are not merged:

- [One owner for each guarantee](one-owner-for-each-guarantee.md) owns the checks as its guarantee 9: one plan decides whether each check runs whole, narrowed or not at all, and one runner in `internal/checks` launches what the plan names. Every decision this design describes about the checks of a run, of a merge candidate and of main is made there, by that component, and no execution path decides one for itself. The checks of a release are outside it, as the next paragraphs say. That design covers every guarantee, not only checks, so it stays whole.
- The merge queue's design, under [the merge queue part](../parts/merge-queue.md), owns what the queue runs on a candidate and when GitHub's required checks stand as the candidate's full check. This design states only what the queue's checks mean for the rules here.
- [The document landing route](document-landing-route.md) runs only the declared document checks for a change confined to documents. Nothing here changes that.

**A release's checks are not a change's checks.** Guarantee 9 decides what a change's checks are, and what their results prove about that change before it lands. A release is cut from a commit that has already landed. Its checks decide one thing, whether that commit is tagged, and no result of theirs counts towards a review, a merge or the standing of main. They are named by the repository's own release script and the list beside it, not by a run's plan, and the release step of the maintenance pass launches that script. So the part of [the rule on one owner for each guarantee](../decisions/invariants/each-guarantee-has-one-owner.md) that forbids launching a configured check outside `internal/checks` is not about them: a configured check there is one the project's configuration declares for a change or for main, launched to judge it. The release step may not use this to run a check for a run, a candidate or main, or to record a release's result as evidence about one.

What a release does share with those checks is the machine. So it takes its places among heavy checks from the same record and by the same limits, as section 3 says.

One design sits under this one:

- [Tests that read the whole checkout run in every change's checks before review](whole-source-tests-during-development.md): how this repository runs its list of tests that read the whole checkout for every change before review, applying section 4's rules on narrowing before the one narrowing policy is built.

## 1. Where checks run: the switch for checks on CI

The operator directed on October 5, 2026 that most of a run's testing move to CI. Without it, every change was tested in full on this machine before review, 15 to 30 minutes or more when four runs went at once, and then again by CI. This repository's CI is public and costs nothing.

```yaml
execution:
  ci_checks:
    enabled: true
    local: [make fmtcheck, make vet, make build, make test-macos]
    required: [test, race, vet]
    wait_limit: 60m
```

That is this repository's setting at main d08a969a6.

- `enabled` is false by default. False means no push before review, no wait, and the full declared checks on this machine before review. Turning it off at any time restores that.
- `local` names the declared checks that make up the short local check, each written exactly as the project's `checks` list writes the command. An entry that matches no declared command is refused when the configuration is read.
- `required` names the forge's checks that must pass on the candidate commit, exactly as the forge shows them; on GitHub that is the job name. It must not be empty. Only these count: another check on the pull request neither blocks nor passes a change.
- `wait_limit` is how long the harness waits for the required checks, measured from the push.

The configuration is refused when it is read if `enabled` is true and the project's forge adapter cannot push a branch, open a draft pull request, and read check results and their output for a named commit. The adapter's list of capabilities is written by hand, and each is tested against a fake forge command beside the adapter, so a capability cannot be claimed in the configuration and missing in the adapter. The setting chooses where checks run and grants nothing. It is the development manager's to change, through the reviewed path.

### What runs where, with the switch on

1. **The developer's first check is unchanged.** Before any edit the developer runs the declared checks' entry point, as [the rule on developers verifying before submitting](../decisions/invariants/developer-verifies-before-submitting.md) requires. Where the full checks run on CI before review, that rule names the short local check as the submission evidence, and the CI result the harness reads for the same commit as the full suite's.
2. **The short local check.** When the developer submits, the harness runs the checks named in `local` on the candidate commit, here. A failure goes back to the developer as any failed check does. These checks take a place among heavy checks only if the project declares them heavy.
3. **The push.** When the short check passes, the harness pushes the run's branch and opens or updates its draft pull request. No agent pushes. The pushed commit is the candidate commit, recorded by its identity.
4. **The wait.** The run waits for every required check on that exact commit, shown as waiting for CI with the time waited, on the dashboard and in `yoyo status`. The developer slot is given back when the push succeeds, and the wait holds no slot and no place among heavy checks: a slot held through an eight minute wait sits idle while ready work waits for it. The forge is read at most once a minute for one waiting run.
5. **Review.** Review starts only when every required check has passed on that commit. A reviewer never sees a change CI rejected, and the reviewer's evidence includes each required check's name, result and the commit it ran on.
6. **After approval.** The pull request is marked ready, and integration goes on as configured.

This repository's `local` list holds formatting, vet, a build, and the tests only macOS exercises (the keychain, launchd, file system and process handling). CI runs on Ubuntu and cannot stand in for those tests, so they stay local unless the CI workflow gains a macOS job.

### The switch needs a project that publishes

Decided on January 1, 2027, and not built (piece 11 under "Build pieces still owed"). The configuration is to be refused when it is read if `enabled` is true while `approvals.publishing` is `human`. The refusal names both settings and the two ways out: set `approvals.publishing` to `automatic`, or turn the switch off and run the full checks on this machine.

At main fe42ef98c nothing refuses that pair. A run then pushes its branch and opens a draft pull request before review, although the project chose not to publish. Publishing is a choice of its own because it puts work where other people see it, as [the harness design](v1-harness-design.md) says, and this switch chooses where checks run and grants nothing. So the switch may not publish on its own.

The refusal belongs beside the others for this setting, in `ciCheckProblems` in `internal/config/cichecks.go`. A project that holds the pair today is refused the next time its configuration is read, and the message tells it what to change.

One other change describes the pair as it works until then. The steps of a run, drawn on the Workflow page (yoyodyne-ifd.436.30), had passed review and was in the merge queue on January 1, 2027. With it, the step that runs the checks says that a draft pull request is opened only for these checks, and the guide to the Workflow page says the same. Once the refusal is built, no configuration that loads can reach those words, so the change that builds it takes them out of both.

Two other answers were rejected:

- **Running the full checks here and ignoring the switch.** The project asked for checks on CI and would never learn that it was not getting them.
- **Keeping the draft pull request and only describing it.** A person who left publishing off would still find unreviewed work on the forge.

### The wait is written down

Waiting for CI is a recorded state of the run, with the commit, the push time and the required checks. Anything that decides the wait reads the run record, never memory. After a restart the harness reads CI for that commit and carries on: it never pushes a different commit and never starts the wait again from zero. Turning the switch off takes effect at each run's next check stage; a run waiting when it goes off stops waiting and runs the full checks here on the same commit.

### A conflict during the wait

GitHub starts no checks on a pull request it cannot merge. So every look at a waiting run first asks the forge whether the pull request conflicts with its target, and a conflict ends the wait before anything the checks say. The run brings the target in and replays its change. A clean replay is checked by the short local check, pushed, and waited on at its new head. One that does not replay goes to the same run's developer as its next conflict attempt, from the same allowance the merge queue uses for a conflict it hands back. Neither spends a repair round or a review round, and neither the full checks nor a review runs on the conflicting head.

### A failure on CI goes back to the developer

A required check that failed on the forge is a failed check, not an outage. Because a developer's session has no network, the harness fetches through the forge adapter the name and result of each failing check, the failing tests where the output names them, and the end of each failing check's output: its last 200 lines, at most 16 KiB for one check. Secrets and terminal control characters are removed before it is written anywhere. It is recorded on the run in the same shape as a local failed check, spends one repair round, and reaches the developer the same way. After the repair the cycle starts again at the short local check, and the new commit needs its own CI result.

The earlier wording of this rule held the output of all failing checks together to 8 KiB. The forge reading at main fdb7c07c bounds it for each check, as above; whether the run record cuts it further was not read for this revision.

A failed check whose log still cannot be read goes back to the developer all the same, naming the check, why its log could not be read and where it is, and is reported once as a warning for the development manager. The full checks do not run here for it. The commonest cause was terminal colour codes, which the harness has removed since November 22. The cost is known: a repair made from the check's name alone can be a guess, and on November 21 and 22 one run spent four repair attempts that way. The warning is what makes a repeated case visible. If such failures recur, running the full checks here for that case is the change to make, recorded here first.

### When CI is down or slow

These are outside the work, and none spends a repair round: a required check not finished within `wait_limit`; one ended cancelled, skipped, or in any other state that judges nothing; one never started for the commit; and a forge that cannot be read. In each, before the review that precedes integration, the run falls back to the full declared checks here on the same commit, recorded with the reason, and the fallback's heavy checks take places like any local check. At the merge queue stage, a required check that was cancelled, skipped or never started is first asked to run again once, and the full local checks run only if it still has not passed.

After a fallback, the forge is read again for the same commit once the checks here pass, and once more before an approved change is promoted. A result found then is recorded on the run, and a failure from the forge counts even though the checks here passed. A push the forge refuses for something the change itself contains, such as a secret its push protection found or a file over its size limit, is recorded on the run with the forge's own words and goes back to the developer as a failing check, spending one repair round. The repaired change is pushed as one new commit made onto the last commit the forge accepted from the run, or onto the run's starting commit where it accepted none, because the forge reads every commit a push carries and would refuse the old one again. A run the harness wrote itself, such as a document's publication, has no developer to repair it and stops as before. Any other refused push holds the run for the development manager with the forge's refusal, and spends no repair round, because integration would need the same forge.

When the same required check has never started on three runs in a row, the harness is to file one warning report for the development manager naming it, until it starts on a run again. A name that matches no job, or a job that does not run on pull requests, otherwise sends every run to the local checks with only a recorded reason on each. This warning is not built.

### Evidence bound to the reviewed revision

The rule that [integration requires evidence bound to the revision](../decisions/invariants/integration-requires-revision-bound-evidence.md) holds unchanged. A CI result counts only when the harness's own action reads it from the forge for the exact candidate commit, for every check in `required`, each passed, with the digest of the workflow files at that commit recorded. A later change to the candidate, to `required`, or to those files withdraws it. A result for a pull request's head that is not the candidate counts for nothing. Whether integration outside the merge queue relies on that record, rather than on the full local checks before promotion, has not been read, and until it is, nothing on that path may treat the reviewer's text alone as that evidence.

## 2. Main's checks: on this machine, or read from the forge

The supervisor keeps a record of the checks on the head of the target branch. It has two sources, and a project may use either or both.

### Run on this machine

The commands under `main_checks` run on the head of the branch every `execution.main_check_interval`, when the branch has moved. In this repository that is `make race-macos`, the race check over the code built only on macOS, every 24 hours, at main d08a969a6.

- The run never works in the operator's checkout and never moves a branch. It checks the head out, detached, in a worktree of its own under the product's state folder, and removes it afterwards however the run ended.
- It reads the head from the remote and fetches it, falling back to the local branch and saying so where the remote cannot be read. A branch that has not moved since the last result runs nothing and records nothing.
- A failing check whose output names failing tests has those tests run once more on the same commit. One that passes then is reported as a warning: it fails when the machine is busy. One that fails again, or a failure naming no test, is reported as critical, naming the commit, the failing tests from both runs, the last commit the checks passed on and the commits between, up to twenty, and saying it is reliability work at priority 0. Each failing test's output from both runs is kept, masked, before any report.
- A run that could not run files one warning for each stretch of such runs on one commit, and the next try comes ten minutes after it ended, or after the full interval where that is shorter.
- The schedule is kept in the record, not in memory, and the next run is due one interval after the latest started. A run under way holds back the supervisor's move onto a new build until it ends.

### Read from the forge

On November 24, 2026 the operator asked that the harness read GitHub's result for main instead of running the same work here, and on December 4 he decided again to stop running the whole race check on main here. This repository's configuration at main d08a969a6 applies that: GitHub's race, test and vet jobs are read for main, and only the race check over the code built only on macOS, which GitHub does not run, still runs here.

```yaml
main_forge_checks: [race, test, vet]
execution:
  main_forge_wait_limit: 2h
```

- `main_forge_checks` names checks as the forge shows them on the branch's commits. Empty, the default, reads nothing from the forge. The harness never pairs a forge check with a local command: a project that wants the forge to stand for a local check takes that command off `main_checks` itself, and whatever stays there still runs here.
- `execution.main_forge_wait_limit`, measured from the head commit's own commit time, is how long the harness waits for every named check to finish. The default is 2 hours and the shortest allowed is 30 minutes.
- A non-empty list is refused where the forge adapter cannot read check results for a named commit, the same test the switch for checks on CI uses. A blank name is refused.

The reading is a second source inside the existing check of main, not a service of its own. Every 10 minutes, a time held in code, it reads the head as the run here does. It stops if the record already holds a final forge result for that commit. Otherwise it asks the forge, in one call, for the named checks on that exact commit, and records the commit once every named check has passed or failed. While any is still queued or running inside the wait limit, it records nothing and looks again.

A check that ended cancelled, skipped, or in any state that judges nothing is asked once to run again, on the current head. A check the forge has not started is asked the same way, but only once 30 minutes have passed since the head's commit time, because the forge may simply not have queued it yet. Once the wait limit passes without every check passing or failing, the commit is recorded as final: failed if any finished check failed, otherwise could not run, with one warning saying it is not taken as passed and will not be read again. A forge that cannot be read is recorded as could not run with its error; before the wait limit that is not final and the next look tries again, and after it the commit is settled. A head that moves on before its checks finish is passed over, because the newer head holds everything it held.

A failure on the forge is read through the forge adapter, its failing tests recorded and its masked output kept, and it files the same critical report as a failure here, naming each failing check with a link to its result. It is not run a second time: the forge runs each job on a machine of its own, so a test that fails there has failed on that commit. The reading holds no developer slot and no place among heavy checks, and never holds back a move onto a new build, because nothing runs here. Waiting is not written down: the wait limit and the 30 minutes are measured from the commit's time, which Git holds. Only which checks were asked to run again is held in memory, so after a restart one may be asked once more, at the cost of one extra run on the forge.

### One record, with a standing for each source

Both sources write to the same record of checks on main, through its one way of saving, made one at a time inside the check of main. A run holds results from one source only, marked by a `from` field that is empty for this machine and `forge` for a reading; a forge result carries a `url`. The standing of the branch is worked out for each source separately, so a forge pass never covers a failure here or the other way round, and a failure stands until a later commit passes that source's checks. The record keeps its bound of runs for each source, so frequent forge readings never push this machine's last passing run out. A final forge result for a commit counts as the forge's latest for that commit over any could not run result recorded earlier for it, whatever order the two were stored in. `yoyo status` and every surface reading the same summary show one line for each source in use, naming it.

The forge reading adds a schedule that checks something again, so it falls under [new waiting records need a ruling](../decisions/invariants/new-waiting-records-need-a-ruling.md). This is the ruling: nothing waits on that schedule. It holds back no work, run, item or intake; it records results about commits that have already landed, into the existing record through its existing way of saving; and nothing in progress is written down.

## 3. Heavy checks: how many run at once

Some declared checks take most of the machine for many minutes. When several runs reach them at once, each takes longer than its limit allows and runs stop for reasons outside their work. So the number of each heavy check, and of heavy checks in all, that run at once on one machine home is bounded separately from the number of developer runs.

`execution.heavy_checks` maps a declared command, exactly as the project writes it, to how many copies may run at once. A key may match any declared command: checks, landing checks, document checks, checks on main, intent checks, path checks or install steps. Each count is a whole number of at least one, and a key that matches no declared command is refused, naming it. Changing a count never changes developer slots, and a check waiting for a place counts as neither an idle slot nor a busy one.

`execution.heavy_checks_total` is how many heavy checks of any kind may run at once. Unset, it is the sum of the counts. It must be at least one and no more than that sum, and it is refused where no heavy check is named, because it would limit nothing.

This repository's settings, read at main d08a969a6, are two places for `make race`, two for `make test`, one for `make race-macos`, one for the browser suite (`make dashboard-browser`), and a total of three. The total is what makes the two race places and two test places safe: an ordinary race check does not wait hours behind one other, and the machine never runs four heavy checks at once. A project that raises its counts without a total allows the overload this section exists to prevent.

### Places, and how they are taken and given back

Today the places are kept in one record per machine home under the state root, read and written only under a file lock beside it, so two harness processes can never each believe they hold the last place. Once the guarantees design's migration item 6 lands, they move into the reservation store `internal/runstate` owns, as a count of their own beside the slots under the shared reservation lock, and their own record and lock are removed. Taking a place never takes or frees a slot, and the other way round.

Each entry records the check, the run and work item, its process group, its state, and when it entered each state: waiting, running, exited (the main process ended but other processes may remain), or released. A running or exited entry counts against the limits.

- For the checks of a run, a merge candidate or main, only the runner in `internal/checks` asks for a place, just before it launches a heavy check. The one other thing that asks is a release the harness cuts, described under the next heading.
- The lock is held only to check a place is free and record it taken. No run holds it while waiting.
- A run holds at most one place at a time, so no run waits on itself and no two runs each hold what the other needs.
- A waiting run keeps the developer slot it holds and is shown as waiting for a place, with the time waited, never as idle.
- A landing run takes the landing lease first and its place second, never the other way round.
- Each place has a lock file opened at launch and inherited by every process the check starts. The place is released only when that file can be taken, which shows no process of the check is left, and the release is written in the same act. A check whose child outlives its main process keeps its place and is shown as a problem naming the check, the run and the process group. Success, failure and interruption are treated alike.
- A waiting entry whose run has stopped asking for six hours is released.
- A check's time limit starts when it launches with its place, never while it waits, and scaling for machine load still applies at launch.
- While the product's hold on new work for low disk space stands, none of its checks is given a place, a landing check included. The entry keeps its place in the order with the hold written on it, and keeps no other product's check waiting behind it.

Places are granted to landing and promotion checks first (including the merge queue's checks on a candidate), then to checks for a decided repair or a run again holding kept work, then to every other check, the scheduled check on main included. Within each group the order is the order of asking. The same order holds across the total: a place freed in it goes to the first in the order that can use it, and a check waiting only on its own count never holds up a check of another kind.

### A release the harness cuts takes its turn too

The release step of the maintenance pass runs some of a release's checks on this machine: the ones GitHub gave no result for, and the ones that always run here. They have taken their turn in this line since December 30, 2026 (yoyodyne-y4xba).

The release step asks for each place itself. It is not a run, and its checks are not a change's checks, for the reason given at the start of this design. A command the project names as heavy takes a place under that name. Anything else takes one under the name `release`, which has one place for the whole machine. Both count in the total. A release asks in the last of the three groups, and once it has waited half an hour in line, over all its places, it waits with the landing checks. It is still given only a place that is free.

A release in line is not like a run in line. The supervisor does not move onto a new build until the release step ends, so a release that waited without limit would also hold back a fix waiting in that build. Three rules prevent that. They were decided on December 30, 2026, after the reviewer of the release step's item reported the case, and they are not built yet (piece 3 under "Build pieces still owed"):

1. **No start while the disk is low.** Before it makes its checkout, the release step reads whether [the hold on new work for low disk space](low-disk-space.md#4-the-hold-on-new-work-below-the-lower-level) stands. If it does, the step ends for this pass and says so.
2. **It leaves the line when the hold is placed.** A release waiting for a place reads the hold each time it looks for one. When it finds the hold standing, it releases its waiting entry, removes its checkout and ends for this pass. A check of the release that is already running is not stopped, because what it writes is already on the disk. The release step asks for no further place after it.
3. **It waits at most two hours in line in all.** This is counted over every place one release asks for. After that it ends for this pass in the same way. The limit covers a place that is never given back, which no order in the line can help.

In each case the release is not refused and nothing is written on its work item, because nothing about the release is wrong. The pass record gives the reason. A later maintenance pass starts it again from the beginning, so checks it had already finished here run again; what GitHub had passed is still accepted. A build that is waiting is taken up first, because the pass that records a finished release step starts no other release. A restart needs nothing extra: the waiting entry of a process that has gone is passed over as any other is, and the next pass starts the release again.

### A place kept for a landing check

Order helps only among checks already waiting, so one place is kept free ahead of time. While the merge queue holds an entry whose landing checks include a heavy check that has not yet passed on its candidate, ordinary checks are granted at most one fewer place for that check than its count, and one fewer in the total. Landing checks are granted up to the full count and the full total. The harness reads the queue's record on every request, before taking the places lock and never while holding it, so the two locks are never taken in opposite orders; the cost is that at most one ordinary check takes the kept place in that moment, and the next place released then goes to the landing check. Nothing extra is stored. Where a count or the total is one, no place is kept in it, because keeping its only place would stop every ordinary copy whenever the queue held an entry. No running check is ever stopped to free the kept place. With checks on CI, a candidate keeps a place only for whichever of its local checks the project declares heavy; in this repository none of the short local checks is declared heavy, so while GitHub's required checks stand for the full run a candidate keeps no place.

### Restarts, and what the count does not cover

At start the harness reads the places before granting anything. A running or exited entry with a process still alive is kept and its run reattached; one with none left is released, and its run recovered as stopped from outside the work, spending no repair attempt; waiting entries keep their place in the order. A restart never resets a count, grants a place twice, or loses a waiting run's place.

The count covers the heavy checks the runner launches and what a release the harness cuts runs here, because only those are started by the harness with a place. A full suite a developer runs in its own session is outside it, and so is a release a person cuts by hand. The full suite on CI takes no place; a fallback to local checks takes places like any local check.

## 4. Narrowing a run's checks to what its change touches

A developer run's checks may be narrowed to what a change can affect, but a change must never land on less verification than it needs. This was ruled on October 12, 2026 for choosing checks by change (yoyodyne-ifd.429.44).

### What narrows today

Three separate filters, each of its own:

- **The Go packages a change touches**, in the checks package. Every check is given `YOYODYNE_CHANGED_GO_PACKAGES`: the packages touched, separated by spaces; the whole module as `./...`; or nothing, for a change touching no Go package. A changed file belongs to the nearest directory above it holding Go source, so test data and embedded files select their package. Packages importing a selected one, directly or through others, are added, and so are packages whose tests import one. Imports are read from the source rather than by running the Go command, every file counting whatever its build constraints, so neither platform's files are missed. The whole module is given where the root is no Go module, where `go.mod`, `go.sum`, `go.work`, `go.work.sum` or the vendor folder changed, or where imports could not be read, with the reason on the check's start event. A check that never reads the variable runs exactly as it would without it.
- **Path checks**: `path_checks` runs a check only when a changed path matches the pattern file it names, read in the form of a gitignore file. In this repository they are the getting started walk and the Codex resume test.
- **The race target's own skip script.**

The Makefile also widens to the whole module for a change touching only files outside every Go package, other than Markdown and the tracker export. A change touching Go packages and also the Makefile, a workflow or the check configuration is not widened; the policy below closes that.

The Go reading is code in the harness's own checks package and runs for every project with a Go module at its root. That departs from the goal that the harness supports any language, and the policy below moves it out.

### One policy

One typed policy in the checks package is to decide every check for a run. Its inputs are the base and candidate commits, every changed path (a deleted file counts, a renamed one under both paths), the project's path rules, and the result of the analyser command the project declares, if any. Once it is built, no other surface filters checks on its own:

- the Go reading becomes this repository's declared Go analyser, run as a command the project names, returning the same packages and importers and saying whole module in the same cases; the yoyo program may offer it as a command so another Go project can declare it;
- the path checks become path rules, in the same pattern form;
- the race skip script's decision becomes a rule or an analyser result the policy records.

None is removed before the policy makes the same selections, because removing one early would widen every run with nothing more checked. The harness's selection code knows only path rules and an analyser command; a project with neither gets every check run whole. Tests that read documents, templates or scripts are declared by the paths they read. Tests that guard code outside their own package are declared by the paths they guard: in this repository any changed Go file selects the tests of `internal/runstate`, which hold the check that refuses a whole save of a run's record from any package. Today a change to Go files elsewhere alone skips them before review; they still run on the merge candidate.

Every check is told what it is narrowed to through one environment variable. The build that moves the Go reading behind the analyser gives it a name that says nothing about a language, and keeps setting the old name to the same value.

### When everything runs, and what is never narrowed

Once the policy is built, the whole suite runs, with nothing narrowed, when a module, dependency or toolchain file changed; when the Makefile, a CI workflow or the check configuration changed; when a changed path is claimed by no rule and no analyser result; when the analyser failed, timed out or could not tell; or when the base is not an ancestor of the candidate. When in doubt, everything runs. Formatting and vet always run. A check is left out as having nothing to check only when every changed path is claimed by a rule that says so.

Narrowing applies to a developer run's checks before review. Checks before promotion, and CI on pull requests and on main, are never narrowed, with one exception: the race check on a merge candidate in the harness's own queue, below. Running a check whole on GitHub rather than here is not narrowing.

### The race check on a merge candidate

Every other check before promotion runs whole on the candidate, the change combined with the current target branch. The full race check on the candidate depends on which of four cases holds at that landing:

1. **No merge queue.** Every check before promotion runs whole here, the full race check included.
2. **The harness's own queue**, as in this repository since November 8, 2026. The local full race check is left out only when all of these hold: the queue is on; the candidate's full check is shown, either by the queue's declared `merge_queue_checks` all passing whole on it, or by GitHub's required checks standing as its full check under the merge queue's conditions with the quick local checks passed; one race result is shown, either a race check GitHub requires that passed on the exact candidate commit, a passing full race result on the approved head, or the narrowed `merge_queue_race_check` passing on the candidate; and the commit checked is exactly the commit that lands. The run's record names, in `checks_passed.whole_by`, the run that verified the candidate and which race result it relied on. This repository requires `race` on GitHub, so its full race check does run on the combined change, there. Where the approved head's result or the narrowed check is relied on instead, a race that appears only when the change meets what landed after its head was checked is caught only by the race check on main, after landing. That cost is accepted because a full race check on every candidate held the queue to about one landing an hour.
3. **The forge's own queue.** The local full race check is left out only when the forge's required check runs the full suite under the race detector, on the change combined with current main, through the forge's queue. The project declares both, because the forge's settings cannot say what a check runs, and the harness confirms both from the forge at that landing. Neither declaration is built, so this case cannot yet be shown.
4. **A queue is on but its conditions are not shown.** Any condition of case 2 or 3 unmet, undeclared, shown false or unreadable; a GitHub result read for any commit other than the candidate; a required check missing, pending, failed or neutral; or a commit checked other than the one that lands. The local full race check runs, and the record says which condition could not be confirmed. Where the full local checks already ran because a required GitHub check never passed after one more request, that run meets this case.

The drop in cases 2 and 3 is the Lead Product Manager's decision of October 25, 2026, effective only once integration through a merge queue is on. The independent review is unchanged in every case.

### What is recorded, and how narrowing is switched on

Every run is to record, for each check, whether it ran whole, narrowed or was left out, and why; for a merge candidate, which case applied and what it relied on. The case record, `checks_passed.whole_by`, is built; the record for each check is not, and today a run records only what the Go narrowing told its checks.

The policy is switched on in three steps. First, alongside the narrowed checks, the whole suite runs too, and any failure the narrowed run missed is recorded as a miss with its change; those extra whole runs take places among heavy checks. Second, the policy is used for real only after 50 such runs with no miss, spanning narrow, broad and concurrent changes and changes outside Go. Third, a setting turns it off at any time and restores the earlier behaviour exactly, and any miss found later turns it off and is reported to the development manager. Moving the Go reading behind the analyser changes no selection and needs no such period: a test shows the analyser returns exactly what the narrowing returns today.

## 5. Runs that repeat an earlier run

The operator asked on October 3, 2026 which repeated runs are true duplicates and which only look alike. Removing a check that was covering something is how an unverified change lands, so a run is left out only when recorded evidence proves an identical run already passed, or that nothing it covers changed since one did. Anything uncertain runs.

Two runs are the same run only when all five match: the exact commit, by its identity; the check's definition, its command and the digest of the workflow or configuration that declares it; the toolchain versions; the operating system and architecture; and any setting or variable the check declares it reads. A run whose record lacks any of these is the same as nothing.

A passed result may also be kept for a later commit, without running again, when the project's declared analyser says with complete evidence that nothing the check covers changed between the two, the other four still match, and, where the target branch moved, the comparison is made on the change combined with the new target. It is measured first, recorded beside a run that goes ahead anyway, and switched on only after 50 such runs show no case where the analyser said nothing changed and the check then failed. No analyser is declared in this repository yet. This is not built.

### The stages that run checks in this repository

| Stage | Where | Commit |
| --- | --- | --- |
| A developer's own probes in its session | macOS, here | the working state |
| The short local check before review | macOS, here | the candidate commit |
| The required checks before review | Ubuntu, GitHub | the pull request's head |
| The merge queue's quick local checks on a candidate | macOS, here | the candidate on current main |
| The required checks on the candidate's pull request | Ubuntu, GitHub | the candidate branch's head |
| CI on the push to main | Ubuntu, GitHub | main after the landing |
| The race check on main over the code built only on macOS, every 24 hours | macOS, here | main |

Only one pair is a possible duplicate: the required checks on the candidate's pull request, and CI on the push to main, where main after the landing is the candidate's own commit under the same workflow digest and runner image. Where the landing makes a new commit, the two check different commits and are not duplicates. Which of the two happens in this repository has not been read. Every other pair differs in commit, platform or purpose; a developer's own probes are never counted as evidence, and macOS and Ubuntu runs are both required.

### The first removal

Not built. The push run on main is to be left out only when main after the landing is the very commit whose candidate pull request passed every required check, under the same workflow digest on the same runner image. For one week the push run still runs, and the harness records beside it whether it would have been left out and whether the results agreed. Only if every such case agreed is the removal switched on; a setting restores today's behaviour, and any later disagreement switches it off and is reported to the development manager. If the week finds no landing where main is the checked commit, the removal saves nothing and is dropped. It is not widened to comparing the files of two commits without a new decision recorded here first.

Two things now read the push run's results, and the removal has to give each of them the candidate's passing results in its place, or it is not switched on: the reading of main's checks from the forge in section 2, and a release, which takes only the results of the push that left main at its commit.

The two rules of this kind that are built run a check again rather than leave one out, so they add evidence: a failure confined to tests the change does not touch runs once more on the same commit before any repair attempt is spent (`internal/checks/untouchedrerun.go`, described in [the runs configuration guide](../guides/configuration/runs.md#naming-a-failed-checks-failing-tests)), and the checks on main that run here run their failing tests once more. Neither is counted as leaving a run out.

Every decision to leave a run out falls back to running the check when anything is missing or different, and is recorded with the evidence it relied on. A required check always reaches a final state, and nothing merges on one left without one. Before and after the first removal, CPU time, wall time, coverage and landings a day are measured for representative changes; no claim of benefit is made before them.

## What is built and what is not

The total across heavy checks was checked at main 4898111a by reading `internal/config/heavychecks.go` and `internal/runstate/heavycheck.go`. This repository's configuration was read at main d08a969a6. How a release takes its turn was read at main e9a669b8c on December 30, 2026, after it landed, in `internal/releasecut/github.go`, `internal/releasecut/releasecut.go` and `internal/orchestrator/heavychecks.go`. What is refused when the switch for checks on CI is read, and that its push does not look at `approvals.publishing`, was read at main fe42ef98c on January 1, 2027, in `internal/config/cichecks.go` and `internal/orchestrator/cichecks.go`. The rest was checked at main fdb7c07c by reading the forge reading's limits, and is otherwise carried from the five merged designs, each of which says which code it read.

Built: the switch for checks on CI with its refusals, except the one for a project with publishing off; the push, the draft pull request and reading results for a commit, the wait as a recorded state with the slot given back, the conflict check during the wait, a CI failure handed back with its output, an unreadable log handed back with a warning, the fallback and the later reading for the same commit, passing results recorded with their workflow digest, the queue stage with the narrowed race check where owed, this repository's settings for it; the run of main's checks here with its second run of failing tests; the forge reading of main's checks, its record fields and its status lines, and this repository's settings for it; places for heavy checks with their own record and lock, the release rule, the order of granting, the kept place for a landing check in each check's own count, limits measured from launch, recovery after a restart and the waiting state on surfaces; `execution.heavy_checks_total`, which is the sum of the counts when unset, is refused below one, above that sum, or when no heavy check is named, gives a place only while fewer than the total hold one, and keeps a place in the total free for a landing check while an entry in the merge queue still has a heavy check to pass; this repository's counts and its total of three; the Go narrowing and the path checks as separate filters; the merge candidate's cases 1, 2 and 4 and the `checks_passed.whole_by` record; and the second run of a failure in untouched tests.

Also built, and on main since December 30, 2026: a release taking its turn among heavy checks (yoyodyne-y4xba). Everything a release runs here waits for a place, under the project's own name for a heavy check or under `release`, and waits with the landing checks after half an hour in line. A project that names no heavy check has no line, so its release waits for nothing.

Not built: refusing the switch for checks on CI where `approvals.publishing` is `human`, decided on January 1, 2027; the warning for a required check that never starts on three runs; whether integration outside the merge queue relies on the recorded CI evidence; the flow at the replay stage with the queue off; the three rules that stop a waiting release holding back a new build, which are no start while the disk is low, leaving the line when the hold is placed, and at most two hours in line; places held in the shared reservation store; listing a long wait for a place as a problem; the one narrowing policy, the analyser interface, the path rule for `internal/runstate`, the record for each check, the rollout and its switch; case 3's declarations; keeping a result for a later commit; and the first removal.

## Build pieces still owed

Each is sized to the operating rule on work item size, and the development manager decomposes them. The numbers are names and not an order.

1. The warning for a required check never started on three runs in a row, filed once for each check until it starts again. Expected under the range, so it goes with piece 2.
2. The replay stage with the queue off: the short local check, the push and the wait before review, with nothing run again where the replayed commit is the one already reviewed on an unchanged base.
3. **A release leaves the line for heavy checks instead of holding back a new build.** The three rules in section 3, in `internal/releasecut` and `internal/runstate/heavycheck.go`. About 250 to 350 changed lines with its tests, which show that a release does not start while the hold for low disk space stands; that one waiting in line leaves it when the hold is placed, with no waiting entry and no checkout left; that one stops waiting after two hours; that a run's check waiting beside it keeps waiting as today; that nothing is written on the release's work item in any of these; and that a waiting build is taken up before the release starts again.
4. Places taken through the shared reservation (the guarantees design's migration item 6), removing their own record and lock.
5. Listing a wait for a place longer than the greater of one hour and the check's limit as a problem, with the runs holding the places.
6. The narrowing policy and its records, taking in the path checks and the race skip script without changing what they select, with the `internal/runstate` path rule.
7. The analyser interface, the Go reading moved behind it as this repository's declared analyser, and the variable renamed with the old name still set.
8. The rollout with miss recording, and the switch and the miss report, together.
9. Case 3's two declarations, which have no work item yet.
10. The first removal, with its week of recording.
11. **The switch for checks on CI is refused where the project does not publish.** The refusal in section 1, in `ciCheckProblems` in `internal/config/cichecks.go`. It follows the steps of a run on the Workflow page (yoyodyne-ifd.436.30), because it takes that change's words about a draft pull request out of the step that runs the checks and out of the guide to the Workflow page. It also adds the refusal to the list of refusals in the guide to where checks run. About 150 to 250 changed lines with its tests, and it waits for none of the other pieces here. The tests load four configurations, the switch on and off, each with publishing `human` and `automatic`. They show that only the switch on with publishing `human` is refused, and that the message names both settings and both ways out. It had no work item when this was written, and the Lead Product Manager has been asked for one.

The measurement build for heavy checks (yoyodyne-ifd.429.48) proposes counts from measured waits, run times, load and outcomes; the development manager applies them.

## Alternatives rejected

- **Starting the review before integration while CI runs.** A reviewer would judge changes CI then rejects. The merge queue's second review is different: the change has passed CI and review once.
- **Holding the developer slot during the wait**, because it sits idle while ready work waits.
- **Failing the run when CI is down**, because the cause is outside the work.
- **Counting every check on the pull request**, because checks the project did not name would decide integration.
- **Running the full suite both here and on CI**, because it keeps the load this design removes.
- **Refusing a `required` name the forge has never shown when the configuration is read**, because reading the configuration has no forge access and a new job has not run yet; the warning after three runs catches the same mistake.
- **Treating an unreadable failed log as the forge being down**, which ran the full checks here for every such failure until November 22.
- **Pairing each forge check on main with the local command it replaces**, because the harness cannot know two checks are the same; **reading a workflow by its file name**, because it builds one forge's layout into the harness; **writing down a wait for each head of main**, because the commit's own time already says how long it has waited; and **running a forge failure on main a second time**, because it delays the critical report to draw a line that matters only here.
- **Counting heavy checks within developer slots**, because it ties two different limits together; **a count in one process's memory** or **an operating system semaphore**, because neither survives a restart with its holders known; **short names for checks**, because they need a second list that drifts; **raising the race count with no total**, because it allows the overload; **a place used only by landing checks at all times**, because it sits empty while the queue is empty; **stopping a running check for a landing check**, because it throws away work already paid for; and **reading the queue's record while holding the places lock**, because it puts one lock inside another.
- **Launching a release's checks through the check runner**, because the runner launches what a plan names for a change and records the result as evidence about it, and a release has neither a change nor a plan; the release script has to stay one command a person can also run by hand. **Letting the supervisor move onto a new build while a release waits**, because the release runs inside the supervisor's own process and the move would end it part-way without a record. **Letting a release run its checks while the disk is low**, because a release build and its tests write many gigabytes, which is what the hold exists to stop. **Keeping a release's place in line across passes**, because it would need a record of its own to save at most a repeated wait.
- **A filter for each surface**, because each drifts from the others; **removing today's filters before the policy is built**, because every run would widen with nothing more checked; and **extending the Go reading into the shared policy**, rejected on November 27, 2026, because it builds one language into the harness.
- **Running the Go command to list packages**, because a listing over the whole module costs more than narrowing saves on a small change.
- **Narrowing checks before promotion or in CI**, apart from case 2's race check; **counting GitHub results read for a pull request's head**, because that head is not the candidate; **a full race check on every candidate in the harness's queue**, rejected on November 17 because it held the queue to about one landing an hour; **the approved head's race result alone with no check on the candidate**; **leaving tests that guard other packages to the analyser**; **dropping the full race check before a merge queue is on**, rejected by the Lead Product Manager on October 25; **requiring the forge's queue where the harness's own queue checks the candidate**, rejected on November 8; and **switching narrowing on without the measured period**, because a miss lands an untested change.

## How a reviewer checks an implementation

- With the switch for checks on CI off, a run's checks run in full here before review, with no push and no wait.
- With it on, the review before integration never starts before every required check passed on the candidate commit; a result for any other commit gives no credit; each passing result is recorded with its commit and workflow digest.
- Once piece 11 is built, a configuration with the switch on and `approvals.publishing` set to `human` is refused when it is read, naming both settings.
- A failure on CI reaches the developer with the failing checks, failing tests and at most the last 200 lines and 16 KiB of each check's output, scrubbed, and spends one repair round.
- CI not finishing, cancelled, skipped, never started or unreadable falls back to the full checks here before review, spending no repair round; at the queue stage the check is first asked to run once more.
- A conflict found during the wait ends it before any check result, and spends neither a repair round nor a review round.
- After a restart during the wait, no new commit is pushed and the wait continues.
- With `main_forge_checks` empty, nothing is read from the forge; with it set, a commit is recorded only once every named check has ended, a recorded failure stands until a later commit passes the same source, and status shows one line for each source.
- With a count of one for a heavy check, two runs reaching it run one after the other, and the second shows as waiting; a key matching no declared command is refused.
- A place is released only once no process of the check is left; a check's limit is measured from its launch; a run never holds two places; no code outside `internal/checks` launches a heavy check of a run, a merge candidate or main, or takes a place for one. The release step takes places only for what a release runs, and records none of its results as evidence about a change or about main.
- A release waiting in line ends its step, with nothing written on its work item, when the hold for low disk space is placed or after two hours in line.
- With a count of two and a queue entry needing that check not yet started, an ordinary copy is not granted the second place; the queue's record is read before the places lock is taken.
- No code outside the policy decides which of a change's checks run, and once built the policy holds no code that reads Go.
- Formatting and vet run on every change; checks before promotion and on CI are never narrowed, apart from case 2's race check.
- On a merge candidate, the local full race check is left out only in case 2 or 3 with every condition shown, and the record names the case and what it relied on.
- No run is left out without recorded evidence that all five things match, and any missing or different evidence makes the check run.
- Every switch turned off restores today's behaviour exactly.
