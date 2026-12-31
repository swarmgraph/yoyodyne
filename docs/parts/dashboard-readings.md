---
id: dashboard-readings
kind: part
title: 'Dashboard readings: how often each is built, how long a build may take, and what a page is told while one is late'
covers:
    - internal/dashboard/snapshot.go
checked_at: 49cda25b0e194652fde5b6ccddbb6ebf82447d51
built: built
parent: dashboard
passages:
    - id: p0.1
      at: rules-that-must-hold/1
      words: A request never builds one of these six
      changed: 0
    - id: p0.2
      at: rules-that-must-hold/2
      words: A reading has one build at a time.
      changed: 0
    - id: p0.3
      at: rules-that-must-hold/3
      words: A build still running at its longest time
      changed: 0
    - id: p0.4
      at: rules-that-must-hold/4
      words: A failed build never replaces the last whole
      changed: 0
    - id: p0.5
      at: rules-that-must-hold/5
      words: What the dashboard keeps between builds is used
      changed: 0
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-29T06:41:08.432501Z
    reason: The dashboard part description is within 400 bytes of its size limit, so two changes that each fit can fail together once merged, as the developer of the delivery panel (yoyodyne-9am1y) reported in report-e8aa81c0038c70467d64630b1d2eb18d. This part takes how the readings are built and the traps about them, about 3,300 bytes, read against the code on December 28, 2026. The dashboard part's next revision links here and drops that text. The list of what the readings are stays in the dashboard part, because the work under way on the owner document page is adding to it.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-29T06:41:08.432501Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 29, for document-29.1 under the automatic approval policy
---
Part of: overview > dashboard

## What the part does

This is the part of the dashboard that builds the readings its pages ask for again and again, keeps the latest of each, and says how old it is. What each reading holds, and the addresses that serve them, are in [the dashboard part](dashboard.md).

Six readings are built in the background: the standing (what is running and waiting), the throughput, the spend, the delivery measures, what the spend accomplished, and the documents. Every request is served the latest one, so two open tabs cost one build and a slow build holds no request up. Beside each reading goes its age, how often it is built, how long the latest build took, whether it is stale, and, where a later build failed, what the failure said and when.

| Reading | Wait after one build ends before the next starts | Longest one build may take |
| --- | --- | --- |
| The standing | 10 seconds | 2 minutes, which the read model sets |
| The throughput, the spend, the delivery measures, the documents | 1 minute | 5 minutes |
| What the spend accomplished | 15 minutes | 10 minutes |

This description was written on December 28, 2026 from `snapshot.go` and `workitems.go` in the dashboard folder, the parts of `server.go` that start and serve the readings, and `keptstanding.go` in the read model folder, at main ad4044555.

## Rules that must hold

1. A request never builds one of these six readings. It is served the latest one, and starts the building again where it had stopped.
2. A reading has one build at a time. The next starts only once the one before has ended and its wait has passed, so a build slower than its wait never runs back to back or beside another.
3. A build still running at its longest time is recorded as failed then, naming the step it was on, and is told to stop. What it returns after that is set aside, never served.
4. A failed build never replaces the last whole reading. That reading goes on being served with the failure beside its age, until a later build succeeds.
5. What the dashboard keeps between builds is used again only while the file it came from is unchanged, so every build says what is on disk when it reads.

## What it connects to

- **The read model.** It builds each reading, and each names its steps as it goes through the read model's record of build steps (`internal/readmodel/buildsteps.go`), such as pricing the event logs for the spend. That is how a build that ran too long can say where it was.
- **What is kept between builds of the standing.** What was read of the run records, the sweep log, the cost log, the report pile, the watch log, the docket, and each named epic's run prices (`internal/readmodel/keptstanding.go`, with `keptreading.go` and `keptlogs.go` in `internal/runstate`). A build reads again only what changed: a record whose file changed, the lines added to the sweep log and the cost log, the report pile, watch log or docket whole where its file changed, and a run's price once a file it was priced from changed. [The decision on what the dashboard keeps](../decisions/kept-run-records-are-bounded-by-work-in-flight.md) says how much may be held.
- **The main page's work items.** They are answered from the standing, so they ask nothing of the tracker. Where the latest standing could not place the work items, the page is given the last list that could be worked out, marked stale, with the reason.
- **The sections of the standing.** One that could not be read is served with its last good figures, when they were read, and why nothing newer is shown, under `section_health`; the other sections are this build's (`internal/readmodel/keptsections.go`). They are held in memory only.
- **The owner summary.** It is made from the latest standing, throughput and spend, and is not built on its own. An answer made from an earlier reading, or an out-of-date section, says so.

## Where its code is

`internal/dashboard/snapshot.go` holds the schedule, the longest build times, the building in the background, and the age served beside each reading. `internal/dashboard/server.go` names the six readings and what builds each, and is described in the dashboard part.

## How to test it

Run the Go tests for the dashboard folder, as [the dashboard part](dashboard.md#how-to-test-it) says; `snapshot_test.go` holds the tests of this part. A test can replace the clock, the wait between builds and the wait for a build's longest time, so none of them waits in real time.

## Known traps

- A reader must return an unreadable source as an error, as `readmodel.Spend.Unread` gives it. A reading returned with only a problem inside it counts as a success and replaces the last good one.
- A section made from many records, such as what waits on you, the problems, the program managers and the epics' cards, puts back only what came from a record that could not be read, each entry marked with when it was last read and kept out of the counts (`internal/readmodel/keptentries.go`). A new record that gives entries to what waits on somebody or to the problems has to be named there, with `Standing.readEntries`, or its entries vanish when it cannot be read. A record read only in part puts back every entry missing from it, settled ones included, until it reads whole.
- A reading nobody has asked for in five minutes stops being built. The next request is served the last reading with its age, and starts the building again.
- Until the first build of a reading ends, a request waits at most four seconds and is then refused, saying how long the first build has been under way. That refusal carries `first_reading_under_way` and a `Retry-After` of three seconds, so the page says the reading is in progress and asks again by itself. A first build that failed is refused without them. Only the standing starts building as soon as the dashboard starts.
- A reading is marked stale only when it is older than twice the sum of its wait and its latest build time, so a reading that is slow to build is old without being stale. A build that ran past its longest time counts only up to that time, so it never stretches how old a reading may be before it is stale.
- A build that ignores being told to stop, as one reading a file from disk does, goes on using a processor until it ends, and no other build of that reading starts until then. The longest build time makes the page say the reading failed; it does not stop the work.
- The backlog page's list and a single work item's card are not among these readings. Each request for one reads afresh, and a work item card costs a tracker command.
- An ended run's record, as the standing keeps it, lacks its document text and summaries. Code that needs them reads the run store.
