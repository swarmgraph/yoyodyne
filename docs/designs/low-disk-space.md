---
id: low-disk-space
kind: design
title: 'Low disk space: the harness reads free space, warns, holds new work below a lower level, and clears its own temporary leftovers'
supports:
    - v1-goals
built: built
parent: status-and-factory-health
passages:
    - id: p1.1
      at: 1-what-the-harness-reads/1
      words: Which disks. The file systems holding the harness's
      changed: 1
    - id: p1.2
      at: 1-what-the-harness-reads/2
      words: How. Free space as the operating system reports
      changed: 1
    - id: p1.3
      at: 1-what-the-harness-reads/3
      words: What the factory holds. The maintenance pass measures,
      changed: 1
    - id: p1.4
      at: 1-what-the-harness-reads/4
      words: Local snapshots. Where the system has tmutil, the
      changed: 1
    - id: p1.5
      at: 2-the-two-levels-and-who-sets-them/1
      words: 'execution.disk_low_free_gib, default 40: below it, the warning in'
      changed: 1
    - id: p1.6
      at: 2-the-two-levels-and-who-sets-them/2
      words: 'execution.disk_hold_free_gib, default 20: below it, the hold in'
      changed: 1
    - id: p1.7
      at: 2-the-two-levels-and-who-sets-them/3
      words: Loading refuses a hold level under 2 or
      changed: 1
    - id: p1.8
      at: 3-the-warning-and-who-owns-it/1
      words: Below the warning level, the health check lists
      changed: 1
    - id: p1.9
      at: 3-the-warning-and-who-owns-it/2
      words: The development manager owns it, through the ownership
      changed: 1
    - id: p1.10
      at: 3-the-warning-and-who-owns-it/3
      words: This is a new kind in the health
      changed: 1
    - id: p1.11
      at: 4-the-hold-on-new-work-below-the-lower-level/1
      words: Below the hold level, the harness places a
      changed: 1
    - id: p1.12
      at: 4-the-hold-on-new-work-below-the-lower-level/2
      words: Who places it. The scheduler, at a pull,
      changed: 1
    - id: p1.13
      at: 4-the-hold-on-new-work-below-the-lower-level/3
      words: What it stops. Everything the hold on new
      changed: 1
    - id: p1.14
      at: 4-the-hold-on-new-work-below-the-lower-level/4
      words: Why ready work is not started. The pull
      changed: 1
    - id: p1.15
      at: 4-the-hold-on-new-work-below-the-lower-level/5
      words: The follow-up. Owned by the development manager, for
      changed: 1
    - id: p1.16
      at: 4-the-hold-on-new-work-below-the-lower-level/6
      words: Lifting it. The hold is one the harness
      changed: 1
    - id: p1.17
      at: 4-the-hold-on-new-work-below-the-lower-level/7
      words: On a restart. The hold and its follow-up
      changed: 1
    - id: p1.18
      at: 4-the-hold-on-new-work-below-the-lower-level/8
      words: This adds one entry to two closed lists
      changed: 1
    - id: p1.19
      at: 5-temporary-folders-the-harnesss-own-checks-leave-behind/1
      words: A test run that is killed, by its
      changed: 1
    - id: p1.20
      at: 5-temporary-folders-the-harnesss-own-checks-leave-behind/2
      words: Each check gets a temporary folder of its
      changed: 1
    - id: p1.21
      at: 5-temporary-folders-the-harnesss-own-checks-leave-behind/3
      words: A maintenance step clears what is left. On
      changed: 1
    - id: p1.22
      at: 6-keeping-the-factorys-churn-out-of-local-snapshots/1
      words: Where the system has tmutil, yoyo setup asks,
      changed: 1
    - id: p1.23
      at: 6-keeping-the-factorys-churn-out-of-local-snapshots/2
      words: The developer confirms the cause before relying on
      changed: 1
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T17:39:03.794672Z
    reason: 'All four build pieces (yoyodyne-ifd.434.51.1 to .4) have been on main since December 25, 2026, so the design is marked built. Two approved changes are written in: status shows the warning under Waiting on the development manager, and a main branch check''s folder and a merge queue candidate''s folder each say how they are judged. Section 6 is corrected to what setup does: it asks first, and leaves a folder that does not exist yet for the next setup. Read against main at 6bfdee27f.'
    outcomes:
        - passage: p1.8
          outcome: existing-work
          names: yoyodyne-ifd.434.51.1
        - passage: p1.21
          outcome: existing-work
          names: yoyodyne-ifd.434.51.3
        - passage: p1.22
          outcome: existing-work
          names: yoyodyne-ifd.434.51.4
    impact:
        passages:
            - passage: p1.8
              answers:
                - item: yoyodyne-hczrn
                  why: This is the correction that item asks for; it asks nothing else of the wording.
                - item: yoyodyne-k6p43
                  why: The epic is about the document tree and its page. It depends on no wording about disk space.
            - passage: p1.21
              answers:
                - item: yoyodyne-0i1dw
                  why: That work places documents in the tree. This design keeps its parent and its place.
                - item: yoyodyne-wk3ma.3
                  why: That work places documents in the tree. This design keeps its parent and its place.
            - passage: p1.22
        follows:
            - 'Nothing is left to build: the three changed passages say what the code on main already does.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T17:39:03.794672Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 110, for document-110.1 under the automatic approval policy
---
Part of: overview > status-and-factory-health

**Status:** Accepted, December 19, 2026. Answers the item for watching free disk space (yoyodyne-ifd.434.51). Serves the goal that development runs nearly autonomously: a full disk stops every check and every checkout, and nothing in the harness noticed. It must not break the goals that the harness supports any language, isolates each run in its own worktree, and runs a week with no ready work waiting behind an idle slot.

## What happened

At 16:54 PST on November 20, 2026 the disk was 99.7% used with 13 GB free, falling to 10 GB by 16:58 PST while several test and check stages ran at once. The 16:43 PST check on main failed part-way through its checkout. Nothing in the harness read free space or said it was low. 163 Go build temporary folders, 25 GB in all, were left behind by test runs from November 12 to 18, in the user's temporary folder and in the sessions' temporary folder, with no process using them. They were removed by hand.

Removing them explains only 25 GB of the roughly 450 GB that came back between 17:23 and 17:45 PST. The likely cause of the rest, not yet confirmed, is macOS's hourly local Time Machine snapshots, each of which keeps every file deleted after it was taken for about a day. The factory writes and deletes many gigabytes an hour, so each hour's churn stays held.

The developer's run on this item stopped with two questions, answered in sections 3 and 4: whether holding new work for low space is a new reason for leaving ready work unstarted, and who owns the warning.

## Decision

### 1. What the harness reads

- **Which disks.** The file systems holding the harness's state directory (run checkouts, scratch folders, the shared build cache, the tracker), the repository, and the temporary folder the harness and its checks write to. Each file system is read once, however many of these it holds. The one with least free space is the one every rule below is judged on, and every message names it by the folders it holds.
- **How.** Free space as the operating system reports it to an ordinary user (the space available, not the space free to the system). This is one call that reads no files, so it is cheap enough for every health observation and every scheduler pull.
- **What the factory holds.** The maintenance pass measures, at most once an hour, the size of the run checkouts, the scratch folders, the run temporary folders of section 5, and the tracker store, and records each with the time. The shared build cache's size is already recorded by its trim (see [the build cache size design](shared-build-cache-size.md)). A measurement that takes longer than 30 seconds stops and records what it found as a lower bound, saying so. The health check never walks the disk; it shows the last recorded figures with their times.
- **Local snapshots.** Where the system has `tmutil`, the reading also says how many local snapshots the disk holds and the date of the oldest, from `tmutil listlocalsnapshotdates`. It says how much space they hold only where the system reports that figure. Where there is no `tmutil`, nothing is said about snapshots.

### 2. The two levels, and who sets them

- `execution.disk_low_free_gib`, default 40: below it, the warning in section 3.
- `execution.disk_hold_free_gib`, default 20: below it, the hold in section 4.
- Loading refuses a hold level under 2 or over 500, and a warning level that is not at least 5 more than the hold level or is over 2000. The bounds are held in Go code. The development manager sets both, as she sets the other numeric limits under section 6 of [portable agent configuration](portable-agent-configuration.md).

### 3. The warning, and who owns it

Below the warning level, the health check lists a condition, low disk space, and `yoyo status` prints it under Waiting on the development manager, where it prints every factory problem a role owns, in plain words: the disk, its free space, the warning level, and what the factory holds. For example: "The disk holding the state directory and the repository has 31 GB free, under the 40 GB warning level. The factory holds 212 GB of it: run checkouts 64 GB, build cache 38 GB, temporary folders 9 GB, tracker 1 GB, measured at 14:05 PST; 6 local snapshots, the oldest from 13:00 PST yesterday." The condition clears itself when free space is back at or above the warning level.

**The development manager owns it**, through the ownership registry, as she owns a failing maintenance step. What she can do is all inside her authority: ask for a maintenance pass so the clearing in section 5 runs now, decide the stopped runs whose kept checkouts can go, lower `execution.build_cache_limit_gib`, or lower the number of heavy checks that run at once. Where the factory's own share is small and the disk stays low, what fills it is not the factory's, and no role may delete files outside the harness's own folders. She says that in her pass, naming the figures. The operator sees the condition in the channel and on status, as every problem is shown, and is not asked anything: freeing his own files is his choice, not a step the factory is waiting on him for, and it is not on his closed list. If low space caused by files outside the factory starts holding work for long periods, that is a question for a later ruling, not this one.

This is a new kind in the health check's closed list of condition kinds. Under the rule that a new waiting record needs a ruling, this section is that ruling: the condition is computed afresh by each observation, keeps no record of its own, and holds no work. It is a reading, not a wait.

### 4. The hold on new work below the lower level

Below the hold level, **the harness places a hold on new work for an environment cause**, the same kind the follow-ups design already lists for a licence not accepted or a tool missing from the search path. It is not a new reason for leaving ready work unstarted.

- **Who places it.** The scheduler, at a pull, when the reading in section 1 is under the hold level. It places the hold through the same code that places the harness's other holds, with a hold identifier made of the kind `disk` and the folder whose disk is low, and in the same act writes the hold's follow-up. Placing it is said in the channel and on `yoyo status`.
- **What it stops.** Everything the hold on new work already stops, asked through the same check beside the hold for design and the epic decision. Also, no permit for a heavy check is granted while it stands. That covers a run's own checks and the merge queue's candidate checks. A run waiting for a permit keeps waiting, keeping its developer slot, exactly as it does when every permit is taken, and status names the hold as what it waits on. Runs already going are not stopped: what they have written is already on the disk, and ending them frees it. Landing changes is not stopped either, because it writes little and removing a landed run's checkout frees space.
- **Why ready work is not started.** The pull records "the hold on new work", already on the closed list in [forward progress](forward-progress.md#recording-why-ready-work-was-not-started). That design's rule that an empty slot beside ready work is a defect already exempts a hold with an open follow-up, so a slot left empty under this hold is not filed as a bug.
- **The follow-up.** Owned by the development manager, for the same reason as section 3: clearing the cause is freeing space, which is not a step only the operator can take. It holds new work, so it counts as priority 0 for its deadlines: back to her after one hour, to the Lead Product Manager after four. Its check is a new environment check the harness supplies, that a folder's disk has enough space free, whose target is the folder named in the hold. It passes when that disk has at least the **warning** level free, not the hold level, so the hold does not open and close every few minutes around one figure.
- **Lifting it.** The hold is one the harness may lift: when the check passes, the follow-up runner releases it, records that and why, and says so in the channel and on status. The development manager may also release it with a reason, as she may any hold the harness placed.
- **On a restart.** The hold and its follow-up are on disk like every other hold. A scheduler that starts finds the hold standing and the follow-up runner checks it as before. Nothing else is kept.

This adds one entry to two closed lists the follow-ups design owns: the holds the harness places for a cause a check confirms, and the environment checks the harness supplies. [Follow-ups](follow-ups.md) is revised to list both. No other list grows.

### 5. Temporary folders the harness's own checks leave behind

A test run that is killed, by its time limit or by a restart, leaves its build tool's temporary folders behind. Two changes end that.

- **Each check gets a temporary folder of its own.** Every declared check the harness starts, for a run or for the merge queue or for main, is given `TMPDIR` set to a new empty folder, `yoyodyne/<first 12 characters of the run or check record id>/` inside the harness's own temporary folder. It is created before the check starts and removed when the check ends, whichever way it ends, through the shared write primitive with the harness's temporary folder as its root. A link inside it is removed as a link. Anything a tool leaves there goes with it, whatever the language or tool. The folder sits under the system temporary folder, not under the state directory, because the state directory's path is long enough on macOS that a test creating a socket file under it would pass the 104-character limit on such paths. The harness's environment for a developer session is unchanged: the provider chooses its session's temporary folder, and the session's scratch folder is already removed when the run is cleaned up.
- **A maintenance step clears what is left.** On every maintenance pass, a new step removes:
  - each folder under `yoyodyne/` in the harness's temporary folder whose run or check is not going. A run is going while its lease is held, as the step that stops leftover processes already judges it. A merge queue candidate's folder is judged by its queue's worker lease. A check of the main branch has no lease, and its folder's name, `main-check-` and the start of the commit, does not say which factory ran it, so its folder is removed only when this harness's own check of main is not running and nothing in the folder has changed for `execution.temp_leftover_age_hours`. A folder whose record cannot be read is left, with the reason;
  - in the harness's temporary folder and in each provider's session temporary folder the harness knows, each folder of the Go command's temporary build work (its name is `go-build` followed by digits) where nothing inside it has changed for `execution.temp_leftover_age_hours` (default 24). The list of such folder names is kept in the harness's code and grows only for a build tool the harness already sets up for, as it sets up Go's build cache. Loading refuses an age under 6 hours, or under twice the longest time limit any configured check has, because a test binary runs from such a folder without changing it for as long as the test runs. The age is what keeps a folder a live process is using safe; the harness does not inspect other processes' open files.
  The step records each folder removed, the space freed, and each folder left with why, in the pass record. It is cut off by a restart harmlessly: the next pass does what is left.

### 6. Keeping the factory's churn out of local snapshots

Where the system has `tmutil`, `yoyo setup` asks, and on a yes marks the run checkouts folder, the scratch folder, the shared build cache folder, and the `yoyodyne/` folder of section 5 as excluded from Time Machine, with `tmutil addexclusion` on each folder (the form that needs no administrator password). A folder that is not there yet is not created only to be marked: setup names it, and the next `yoyo setup` after a run has made it marks it. `yoyo doctor` checks each with `tmutil isexcluded` and says plainly which is not excluded. Where `tmutil` is absent, both say nothing. Where marking a folder is refused, setup says so and goes on; nothing else depends on it.

The developer confirms the cause before relying on it: on this machine, measure free space and the snapshot list before and after an hour of factory work with the folders excluded, and record the result on the item. If snapshots turn out not to be the cause, this section is still correct and costs nothing, and the finding goes on the item.

## Rejected

- **A new reason for leaving ready work unstarted.** The hold on new work for an environment cause already exists, with its follow-up, its owner, its lifting by a check, and its exemption from the rule on empty slots. A second mechanism alongside it would be one more place work could wait.
- **Naming the operator as owner of a low disk.** Most of what the harness can do about it is in the development manager's authority, and his closed list has no reason that fits. He sees it anyway, because every hold and problem is shown.
- **Finding which process has a folder open before removing it.** On macOS an ordinary process cannot reliably see the files other sessions hold open, and the result would be a guess presented as certain. A run's own folder is judged by its lease, and a shared folder by its age against the longest check limit.
- **Putting each check's temporary folder in the state directory.** The path is too long for socket files on macOS, as section 5 says.
- **Deleting local snapshots.** Thinning them needs an administrator, and they are the operator's backups.
- **Measuring the factory's folders on every health observation.** That walks millions of files; the hourly measurement with its time is enough to say what the factory holds.

## Build pieces

Each is sized for one change of about 300 to 600 lines with its tests. The development manager decomposes; these are the seams.

1. **The reading and the warning.** Sections 1 to 3, except snapshots: reading free space on each file system, the two settings with their bounds, the hourly measurement in the maintenance pass, the health condition owned by the development manager, and the status line. Tests: a reading under the warning level shows the condition with the factory's figures and their times; a reading back at the level clears it; settings outside the bounds are refused at load.
2. **The hold.** Section 4: the hold for low disk space placed by the scheduler with its follow-up, the environment check for enough space free, lifting by the harness, no permit for a heavy check while it stands, and the pull's recorded reason. Tests: under the hold level no developer run starts and no permit is granted, and the pull records the hold; a slot left empty meanwhile files no bug; the hold lifts only at the warning level, not at the hold level; a restart finds the hold and its follow-up standing.
3. **Temporary folders.** Section 5: each check's own temporary folder, created and removed, and the maintenance step. Tests: a check's folder is removed after it ends by success, failure and time limit; the step leaves a folder whose run's lease is held and removes one whose run has ended; it leaves a Go build folder changed within the age and removes an older one; a link is removed as a link; an age under the bound is refused at load.
4. **Snapshots and Time Machine.** Section 1's snapshot reading and section 6, with the measured result recorded on the item. Tests run with a stand-in for `tmutil`, and check that nothing is said where it is absent.

Pieces 1 and 3 can land in either order. Piece 2 needs piece 1's reading. Piece 4 is independent. After pieces 2 and 3 land, [follow-ups](follow-ups.md) and the ownership design list the new hold, check and condition, which the architect writes from the code.

## Done when

The item's own five points hold, and a reviewer can check them against this design: the reading names the factory's share; below the hold level nothing new starts and status says why; leftover temporary folders of the harness's own checks are removed with what was freed recorded, and a folder a running check uses is left alone; tests cover each; and `make test` and `make race` pass.