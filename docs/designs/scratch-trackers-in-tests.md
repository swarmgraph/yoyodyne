---
id: scratch-trackers-in-tests
kind: design
title: 'Scratch trackers in tests: one made by bd and copied, and few held at a time'
supports:
    - milestone-goals
covers:
    - internal/beads/conformance_test.go
checked_at: 0951d001bc628de6d19180ffd1f8b77aa5866b9a
built: proposed
parent: tracker
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-28T23:01:28.972281Z
    reason: 'yoyodyne-zzmyz: the Lead Product Manager asked on December 28, 2026 for a design of the load that is left once developers stop running whole suites on this machine to meet an item''s conditions. The build now takes one measurement before writing any code, stops where readings are already quick enough, and makes at most four full runs of make test. How a scratch tracker is made and limited is unchanged.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-28T23:01:28.972281Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7612, for document-7612.1 under the automatic approval policy
---
# Scratch trackers in tests

Part of: overview > tracker

This design answers the work item on scratch trackers slowing the harness's readings of the real tracker (yoyodyne-zzmyz). It serves the goal that Yoyodyne is measured by useful software delivered per hour of the owner's attention: a slow tracker leaves the dashboard old and an owner's message looking lost.

## The problem

On December 28, 2026 the operator met slow readings twice while one developer run's tests were going. His assistant measured 14,000 to 18,000 small writes a second to the disk. Readings of the real tracker went from about one second to between 2 and 10 seconds, and waited in line for up to 75 seconds.

What the code shows, read on main at d0556c05:

- `newTracker` in `internal/beads/conformance_test.go` makes a scratch tracker for one test: `git init`, two Git settings, then `bd init`. About 35 tests in `internal/beads` use it.
- Three tests elsewhere make their own the same way: one each in `internal/readmodel/titles_conformance_test.go`, `internal/cli/ground_test.go` and `internal/supervise/trackerserver_test.go`.
- Nearly all of them run in parallel, and nothing limits how many hold a tracker at once beyond Go's own limit on parallel tests, which is one for each core.
- `internal/beads` is not what decides how long the checks take. In the measurement of October 7, 2026 it took 332 seconds under the race check, where `internal/orchestrator` took 1,439. So its tests can run fewer at a time without making the whole check longer.

**The load that is left.** Both slowdowns came while one developer ran whole suites on this machine to meet an item's conditions. A rule admitted the same day stops developers doing that. Read on main at 8d2ddd7c, these still run tests here:

- The harness's own check before review runs `make test-macos`. Of the packages it runs whole, only `internal/supervise` makes a scratch tracker, for one test.
- The merge queue runs `make test` over the whole module for each code change it tries, and the race check over the packages the change touches where the change has no passing race result yet.
- A person may run the full tests themselves.

So the load comes less often, and it has not gone. In the afternoon slowdown one full `make test` was going and no other run's tests were, and the merge queue still starts one like it.

**What is not known.** Nobody has measured which tests make the writes. The harness's own records are written with a sync to the disk each time, and `internal/orchestrator` runs tens of thousands of Git commands, so tests that never touch bd may be a large part of the load. Go also keeps the results of tests whose inputs did not change, which may spare the merge queue many of the tests that use bd. The build measures before it changes anything, and decision 3 says what follows from the figures.

## Decisions

### 1. One tracker is made by the real bd, and each test gets a copy

A new package for tests, in a folder named trackertest under `internal/beads`, holds the only code that makes a scratch tracker. It does not import the tracker client, so the client's own tests can use it.

- The first test in a test program to ask for a tracker has one made exactly as `newTracker` makes it today, in a folder named `tracker`, by the bd that is installed. Once bd has exited, every file in it is read into memory: its path, its permissions and its content, with empty folders kept.
- Every test that asks, the first included, gets that content written out into a folder named `tracker` under its own temporary folder. Copying needs no bd, no Git and no sync to the disk.
- Each test then runs the real bd on its own copy, as it does now. Nothing is shared between tests, and a test that damages its tracker damages only its copy.
- Keeping the content in memory means nothing is left on the disk to clear away. If a fresh tracker turns out to be larger than 64 MiB, the build keeps it in a temporary folder instead, removed when the test program ends.
- No copy may point back at the first folder. bd or Git may write a full path into a file, such as the setting for the hooks folder. A test searches the files of a copy for the path of the folder the tracker was made in, and fails if it finds it. Where bd does write one, the package sets it again for each copy.

Every copy carries the same project identity, where today each has its own. The one test that uses two trackers together merges the exports of two machines working on one project, and those share an identity in real use too. If a test turns out to need an identity of its own, it uses the second way below.

**A test that needs its own `bd init`** asks the same package for it, naming the arguments. The server test in `internal/supervise` does, because it needs another prefix and no hooks. The package runs the real `bd init` in the folder given and counts it under the limit in decision 2.

Where bd is not installed, the package skips the test, or fails it where `YOYODYNE_REQUIRE_BD` is set, as `newTracker` does today.

### 2. Two tests at a time hold a scratch tracker in one test program

Before a test gets a tracker it takes one of two places, and gives it back when it ends.

- **A place belongs to the test, not to the tracker.** A test that asks for a second tracker, or a subtest of one that already holds a place, uses the place already held. Otherwise two tests each holding one tracker and wanting another would wait for each other for ever. The place is given back when the last part of the test using it ends.
- **A test asks for its tracker after it has said it runs in parallel, and before it starts any clock of its own.** A test that held a place while Go had it paused could stop every other test, and time spent waiting for a place must not count against a limit the test sets.
- **The number is one constant, with the measurement that chose it written beside it.** It starts at two. The build may set it from one to four, whichever meets the item's conditions on tracker readings and on the time the checks take, and tries another number only if two does not meet them.

The limit is for one test program. Go runs each package's tests as a separate program, so the three packages with one such test each can add three more, and a second run's checks add their own. The harness already limits how many heavy checks run at once on this machine, so the total stays small. A limit shared by every program would need a lock file that every run's sandbox can write, and none exists today.

### 3. The build measures first, and follows the figures

The order is fixed, because the cause is not proven and little may be left to fix:

1. **Take one measurement before writing any code.** Make a scratch copy of the tracker by importing the committed export, `.beads/issues.jsonl`, into a new tracker in the run's scratch folder. Say its size on disk beside the real one's, because a tracker built from an export holds no history. Time the listing of unfinished items and the ready listing, one call after another with two seconds between rounds, first with no tests going and then through one whole `make test` run with `GOFLAGS=-count=1`. That one run also gives the time `make test` takes and the writes to disk while it goes, less what the machine writes with nothing extra going. `iostat` counts transfers for the whole disk without an administrator password, but I have not tried it inside a developer run's sandbox. Anything else that counts the writes will do. Other runs share the machine, so say what else was going.
2. **Stop there if the readings are already quick enough.** Where the middle reading time during `make test` is at most twice the time with no tests going, the run builds nothing. It ends without a change and gives the figures to the Lead Product Manager, who makes the item smaller or retires it.
3. **Otherwise find which tests write the most.** Run the tests of `internal/beads`, `internal/readmodel`, `internal/cli`, `internal/supervise` and `internal/orchestrator`, each package alone, and count its writes. Measure other packages only if these five do not make up most of the writes counted in step 1. The summary names the method used.
4. **Build decisions 1 and 2, and measure again as in step 1.** If the middle reading time during `make test` is at most twice the time with no tests going, and `make test` takes at most a tenth longer than in step 1, the work is done.
5. **If readings are still too slow, the rest of the load comes from tests that do not use bd.** Then, on macOS only, `make test` starts its `go test` commands under `taskpolicy -d throttle`, which makes their disk use give way to everything else's and leaves their processor time alone. Where the program is missing or refused, the tests start as before. The daily run on main already starts its checks this way with a lower processor priority as well (`internal/checks/yield.go`), and on November 28, 2026 that cut the middle time of one listing from 7.7 to 3.1 seconds while the race tests ran. Measure again as in step 1, and keep this step only if both conditions are met with it.
6. **If the conditions are still not met,** the run keeps its change, does not claim them, and reports the reading times, the check times and the tests that write the most to the architect and the Lead Product Manager. It changes no other test and lowers no condition by itself.

**At most four full runs of `make test` are made for this, and normally two:** one in step 1, one in step 4, one more only if another number of places is tried, and one in step 5 only if it is reached. No whole suite is run here for any other reason. The item's condition that the full checks pass is met by GitHub's run on the pushed commit.

The measurements are the run's own work and stay in its summary. No part of the product reads them.

### 4. A test refuses a scratch tracker made any other way

A test in the new package reads the source of every Go test file in the repository. It fails, naming the file and line, where a call or a list of arguments outside the package holds the word `bd` followed directly by `init`. That is the form every such test uses today. It does not catch a program name held in a variable, and the comment on the test says so.

Two things are not refused: the tracker client's own rebuild of a store, which runs `bd init` from the product's code inside a test that already holds a place, and shell scripts, which are not run by `make test` as Go tests.

## What stays as it is

- Every test that runs the real bd today still runs it, on a real store. No test is removed, skipped or given a stand-in.
- What a run's checks are, and when they run, does not change.
- The order of calls in the tracker's line is a separate item (yoyodyne-77pir).
- Nothing is set up by a person, and nothing asks for an administrator password. GitHub's machines use the same code as a developer's own.

## Alternatives rejected

- **Retiring the item now, because developers no longer run whole suites here.** The merge queue still runs one for each code change, and one was enough to slow the readings in the afternoon of December 28.
- **Building without the first measurement.** Go's kept results and the new rule may leave too little to be worth the change, and one run tells.
- **A disk held in memory for the scratch trackers.** On macOS it has to be made and mounted before the tests and removed after them, which a developer run's sandbox is not granted. A run that died would leave it mounted, and it takes memory on a machine that already runs short while tests go.
- **Only running fewer at a time.** It spreads the same writes over a longer time and leaves every `bd init` in place.
- **Only copying.** Many tests would still write to their stores at once.
- **One tracker shared by many tests.** The tests close, park, import and clean up, and would see each other's items.
- **Turning off bd's sync to the disk.** I found no such setting recorded in this repository, and a test of whether a note survives would no longer test what the harness relies on.
- **Starting with the lower disk priority for all of `make test`.** It is the smallest change, but it hides the load instead of removing it, and could make every check slower. It is kept for the case where the figures ask for it.

## Build piece

One piece, about 450 changed lines, most of them in `internal/beads`: the package, its own tests, the four places that make a tracker today moved onto it, and the test that refuses any other way. Splitting it would leave a limit that some tests go around, which cannot be checked on its own. Step 5 of decision 3 adds about 20 lines to the Makefile, only if it is needed. Where step 2 of decision 3 stops the work, nothing is changed at all.

It also corrects the paragraph on how to test the tracker in [the tracker part description](../parts/tracker.md), saying where a scratch tracker comes from.

## Who owns it, restarts, and what anyone can see

Nothing runs outside a test program, so there is nothing to restart and no record to mend. A test program that is killed leaves only its temporary folder, which the harness already clears for its own checks.

After it lands, the harness's record of tracker calls shows whether it worked: each call's record gives how long it waited and how long it ran, so the calls made while a full `make test` was going can be set against the rest of the hour.

## How a reviewer checks an implementation

- The summary gives the reading times with no tests going and during `make test`, before the change and after it, with the time each `make test` took, the size of the copy and what else was running.
- The readings taken before the change were more than twice as slow during `make test`. If they were not, the work should have stopped.
- The summary names the tests that write the most, with figures and the method, taken before the change.
- No more than four full runs of `make test` were made for the measurements.
- No Go test outside the new package runs `bd init`, and the refusing test fails when one is added.
- A test shows that two tests which each ask for two trackers both finish when there are two places.
- A test shows that at most the set number of tests hold a tracker at once.
- A test shows that a write to one copy is not seen in another, and that no file in a copy names the folder the first was made in.
- The number of tests that run the real bd is the same before and after.
- If the lower disk priority was added, the figures show that decisions 1 and 2 alone did not meet the conditions.
