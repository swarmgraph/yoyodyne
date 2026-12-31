---
id: scratch-trackers-in-tests
kind: design
title: 'Scratch trackers in tests: one made by bd and copied, and four held at a time'
supports:
    - milestone-goals
covers:
    - internal/beads/conformance_test.go
    - internal/beads/trackertest
checked_at: 755d820826cd0f000ed352e0cab9e1a2939a6215
built: built
parent: tracker
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-31T00:55:49.227784Z
    reason: 'yoyodyne-hczrn: the design was marked proposed, but all of it landed on December 28, 2026 with the item on scratch trackers slowing tracker readings (yoyodyne-zzmyz). The mark becomes built. The heading and text said two trackers at a time, and the code uses four, within the range the design allowed. The lower disk priority was needed and is now stated as a decision. The plan for measuring is replaced by what was measured, with its thin margin said. The last try at this revision was refused for naming a test by its old name; it now names TestTheTestAndRaceTargetsGiveWayOnDiskUseOnlyWhereTheyCan, read at main 755d820826cd.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-31T00:55:49.227784Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 245, for document-245.1 under the automatic approval policy
---
# Scratch trackers in tests

Part of: overview > tracker

This design answers the work item on scratch trackers slowing the harness's readings of the real tracker (yoyodyne-zzmyz). It serves the goal that Yoyodyne is measured by useful software delivered per hour of the owner's attention: a slow tracker leaves the dashboard old and an owner's message looking lost.

All of it is built. The item landed on December 28, 2026, and this text was read against the code on main at 755d820826cd on December 30. No test was run for that reading. The figures below are the ones the developer run that built it measured; nobody has measured them again.

## The problem

On December 28, 2026 the operator met slow readings twice while one developer run's tests were going. His assistant measured 14,000 to 18,000 small writes a second to the disk. Readings of the real tracker went from about one second to between 2 and 10 seconds, and waited in line for up to 75 seconds.

Before this work, about 35 tests in `internal/beads` and one each in `internal/readmodel`, `internal/cli` and `internal/supervise` made a scratch tracker of their own with `bd init`. Nearly all of them ran in parallel, and nothing limited how many held a tracker at once beyond Go's own limit on parallel tests.

Both slowdowns came while one developer ran whole suites on this machine. A rule admitted the same day stops developers doing that, but the load has not gone: the merge queue runs `make test` over the whole module for each code change it tries, and a person may run the full tests themselves.

## Decisions

### 1. One tracker is made by the real bd, and each test gets a copy

The test package `internal/beads/trackertest` holds the only code that makes a scratch tracker. It does not import the tracker client, so the client's own tests can use it.

- The first test in a test program to ask for a tracker has one made by the bd that is installed, in a folder named `tracker`. Once bd has exited, every file in it is read into memory: its path, its permissions and its content, with empty folders kept. It takes a few megabytes, and nothing is left on the disk to clear away.
- Every test that asks, the first included, gets that content written out into a folder named `tracker` under its own temporary folder. Copying needs no bd, no Git and no sync to the disk.
- Each test then runs the real bd on its own copy. Nothing is shared between tests, and a test that damages its tracker damages only its copy.
- No copy points back at the first folder. bd writes one full path, Git's setting for the hooks folder, and the package sets it again for each copy. A test searches a copy's files for the folder the tracker was made in, and fails if it finds it.

Every copy in a test program carries the same project identity. The one test that uses two trackers together merges the exports of two machines working on one project, and those share an identity in real use too.

**A test that needs its own `bd init`** asks the same package for it with `trackertest.Init`, naming the arguments. The server test in `internal/supervise` does, because it needs another prefix and no hooks. It counts under the limit in decision 2.

Where bd is not installed, the package skips the test, or fails it where `YOYODYNE_REQUIRE_BD` is set.

### 2. Four tests at a time hold a scratch tracker in one test program

Before a test gets a tracker it takes one of four places, and gives it back when it ends.

- **A place belongs to the test, not to the tracker.** A test that asks for a second tracker, or a subtest of one that already holds a place, uses the place already held. Otherwise two tests each holding one tracker and wanting another would wait for each other for ever. The place is given back when the last part of the test using it ends.
- **A test asks for its tracker after it has said it runs in parallel, and before it starts any clock of its own.** A test that held a place while Go had it paused could stop every other test, and time spent waiting for a place must not count against a limit the test sets. For the same reason a test that holds a tracker starts no parallel subtests.
- **The number is one constant, with the measurement that chose it written beside it** (`atOnce` in `places.go`). This design started it at two and let the build choose from one to four. Two left `internal/beads` waiting on itself: in a whole `make test` it took 1,816 seconds, against 1,272 with four, and tracker readings took about as long with either.

The limit is for one test program. Go runs each package's tests as a separate program, so the three packages with one such test each can add three more, and a second run's checks add their own. The harness already limits how many heavy checks run at once on this machine, so the total stays small. A limit shared by every program would need a lock file that every run's sandbox can write, and none exists today.

### 3. On macOS the tests give way on disk use

`make test` starts its `go test` commands under `taskpolicy -d throttle` on macOS, which makes their disk use give way to everything else's and leaves their processor time alone. Where the program is missing or refused, and on any other system, the tests start as they would without it.

This was the last step to try, only if copying and limiting did not make readings quick enough. They did not, so it was needed. The race check gives way in the same way since December 29, 2026 (yoyodyne-hvn8i).

### 4. A test refuses a scratch tracker made any other way

`TestEveryScratchTrackerComesFromThisPackage` reads the source of every Go test file in the repository, and of every test helper package that imports `testing`. It fails, naming the file and line, where a call or a list of arguments outside the package holds the word `bd` followed directly by `init`. It does not catch a program name held in a variable, or a shell line that runs `bd init`, and its comment says so.

The tracker client's own rebuild of a store is not refused. It runs `bd init` from the product's code, inside a test that already holds a place.

## What was measured

The build measured before it changed anything, and followed the figures. A reading here is the middle time of listing the unfinished items and the ready items together, on a scratch copy of the tracker.

| `make test` run | Reading during it | Time it took |
|---|---|---|
| Before the change | 1.52 s | 2,147 s |
| Copies, two at a time | 1.97 s | 2,676 s |
| Copies, four at a time | 2.11 s | 2,615 s |
| Copies, four at a time, giving way on disk use | 1.28 s | 1,668 s |

The condition was that a reading during `make test` takes at most twice as long as one with no tests going. It went from 2.5 times to 1.8.

**That margin is thin.** The quiet reading taken just before the last run was 0.72 s. Another taken just after it was 0.60 s, and against that one the figure is 2.1. Other work ran on the machine throughout, so part of every difference is how busy it was. Whether the readings stay quick enough is seen in the harness's own record of tracker calls, not in these figures.

**What is left.** Before the change, the tests of `internal/orchestrator` wrote at least 919 MB and those of `internal/beads` 579 MB. After it, bd's own writes in `internal/beads` fell from 556 MB to 308 MB. The orchestrator's tests were not changed, so they are now the largest known part of the load. Which single tests there write the most is not known.

## What stays as it is

- Every test that ran the real bd before this work still runs it, on a real store. None was removed, skipped or given a stand-in.
- What a run's checks are, and when they run, does not change.
- Nothing is set up by a person, and nothing asks for an administrator password.

## Alternatives rejected

- **Retiring the item because developers no longer run whole suites here.** The merge queue still runs one for each code change, and one was enough to slow the readings in the afternoon of December 28.
- **A disk held in memory for the scratch trackers.** On macOS it has to be made and mounted before the tests and removed after them, which a developer run's sandbox is not granted. A run that died would leave it mounted, and it takes memory on a machine that already runs short while tests go.
- **Only running fewer at a time.** It spreads the same writes over a longer time and leaves every `bd init` in place.
- **Only copying.** Many tests would still write to their stores at once.
- **One tracker shared by many tests.** The tests close, park, import and clean up, and would see each other's items.
- **Turning off bd's sync to the disk.** I found no such setting recorded in this repository, and a test of whether a note survives would no longer test what the harness relies on.
- **Only giving way on disk use, with no copying and no limit.** It is the smallest change, but it hides the load instead of removing it.

## Who owns it, restarts, and what anyone can see

Nothing runs outside a test program, so there is nothing to restart and no record to mend. A test program that is killed leaves only its temporary folder, which the harness already clears for its own checks.

The harness's record of tracker calls gives how long each call waited and how long it ran, so the calls made while a full `make test` was going can be set against the rest of the hour.

## How a reviewer checks a change to this

- No Go test outside `internal/beads/trackertest` runs `bd init`, and the refusing test fails when one is added.
- `TestTwoTestsThatEachAskForTwoTrackersBothFinish` shows that two tests which each ask for two trackers both finish when there are two places.
- `TestOnlySoManyTestsHoldATrackerAtOnce` shows that at most the set number of tests hold a tracker at once.
- `TestEachCopyIsATrackerOfItsOwn` shows that a write to one copy is not seen in another, and that no file in a copy names the folder the first was made in.
- `TestTheTestAndRaceTargetsGiveWayOnDiskUseOnlyWhereTheyCan` shows that the full tests and the race check start plainly where `taskpolicy` is missing or refused, and on any other system.
- A change to the number of places gives reading times and check times measured before and after it, and corrects the comment beside the constant.

How a test asks for a tracker is in [the tracker part description](../parts/tracker.md).
