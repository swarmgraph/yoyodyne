---
id: kept-run-records-are-bounded-by-work-in-flight
kind: decision
title: What the dashboard keeps of run records and logs is limited by the runs still in progress, not by age or size
supports:
    - v1-goals
covers:
    - internal/runstate/keptreading.go
    - internal/runstate/keptlogs.go
    - internal/readmodel/keptstanding.go
    - internal/runstate/endedsince.go
    - internal/runstate/savedrunrecords.go
    - internal/runstate/savedtrackerreading.go
    - internal/beads/heldtext.go
    - internal/doccoverage/savedanswers.go
checked_at: f59f2314954c2814eeeebdeb9b45acfd5da151d5
built: built
parent: dashboard
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-26T07:15:51.659567Z
    reason: 'Document tree catch-up (yoyodyne-wk3ma.3): every rule is now built on main at f59f2314. Rules 6 to 14 were built by the status speed piece (yoyodyne-wk3ma.3''s twelve-document list, item 9; built under yoyodyne-wy1zt on December 23). Marks the decision built, adds the five files that build rules 6 to 14 to what it covers, and adds a section naming where each rule is built. No rule''s wording changes.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-26T07:15:51.659567Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7208, for document-7208.1 under the automatic approval policy
---
# What the dashboard keeps of run records and logs is limited by the runs still in progress, not by age or size

Part of: overview > dashboard

Decided on December 13, 2026 by the architect, from the reviewer's note on the fix that makes rebuilding the dashboard's status picture cheap (yoyodyne-y5ses). Read from main at commit 7f675f84 and from that fix's change at commit a1310b7c. Rule 2 was restated on December 14, 2026, when the follow-up that builds these rules (yoyodyne-evor6) was reviewed: see "How rule 2 was built" below. Rules 6 to 9, on a command that runs once, such as `yoyo status`, were added on December 23, 2026, from the developer's and the reviewer's reports on the status speed piece (yoyodyne-wy1zt), read from main at commit 22b16009. Rules 10 and 11, on the saved tracker reading in such a command, were added later the same day from the developer's second report on that piece, read from main at commit 6d0c22c5. Rules 12 to 14, on the answers the document coverage reading gets from Git, were added the same day from the developer's third report on that piece, read from main at commit 5896456c. On December 26, 2026 every rule was checked against main at commit f59f2314 and found built: see "Where the rules are built" below.

## What was found

The fix keeps, between the dashboard's builds of the status picture, every run record it decoded (`RecordMemo` in `internal/runstate/keptreading.go`), the price of every run of every named epic, and the decoded sweep log and cost log (`KeptReadings` in `internal/readmodel/keptstanding.go`). Each is kept while its file is unchanged, and nothing else limits it. The reviewer puts it at about 450 to 600 MB on the operator's machine, and it grows with every run the product has had, not with the work in progress.

The ruling that limits saved readings of conversation logs ([kept-log-readings-are-bounded](kept-log-readings-are-bounded.md)) covers only conversation logs, so it says nothing about these.

On December 23, 2026 the status speed piece found a second cost these rules did not reach. `yoyo status` is a command that runs once and ends, so nothing it decodes is kept for its next call, and every call reads and decodes every run record the product has kept: 17,651 records, 125 MB, about 13 of the 32 processor seconds each call uses on this factory (through `Store.Recorded` in the run history, the weekly cost figures at `internal/cli/status.go` and the pricing listings). The director reads every factory's status once a minute, so this is most of what status costs and what keeps it near its ten seconds.

The same piece then found that each call also decodes the whole saved tracker reading, about 93 MB and 1.9 processor seconds, the largest single cost left once the run records are read under rules 6 to 9. The status picture reads the long text of closed items today: the bug citations in `internal/readmodel/delivery.go` search a bug's title, description and notes; the epic joining check takes `TextDigest` in `internal/epicprogress/epicprogress.go` of a piece's title, description and acceptance criteria; the epic code gives the text of the piece a member was split from; and goal attribution reads item text. So leaving long text of closed items out of what status reads would change its answer.

With the tracker summary built, the piece found the largest cost left is the document coverage reading: on every call it asks Git, once for each covered document, which commits since the document's last check changed its covered code (`changesSince` in `internal/doccoverage/git.go`). That is about 1.5 seconds in the process and about 6 seconds in Git processes, most of the 7 to 20 seconds of system time a call uses, and it keeps status at about 8 seconds at a load of 20 and near 10 at a load of 37. The answers are already kept within one call (`gitAnswers` in the same file), but not between calls.

## Decision

The fix lands as it is: a dashboard that keeps a core busy all day and shows a picture minutes old costs more than memory that grows slowly. A follow-up limits what is kept, under these rules.

1. The age and size limits of the conversation log ruling do not apply here. Every build of the status picture reads every run record, so a record is never unused for 30 minutes and an age limit drops nothing. A size limit below what one build reads drops records that the same build then decodes again, so every build would decode nearly everything, which is the fault the fix repaired.
2. What is kept whole is limited by the runs the picture still needs whole, as the Slack reader's kept records already are (`KeptRecords.SetAside` in the same file). A run that has ended, whose record nothing writes again, is kept as its file's stamp and its record without the long text no part of the status picture reads: the text of the document the run published, the developer's summaries, and the reviewer's summary except where it is the account an escalation was raised with. Every other field is kept as it was decoded. It is decoded again only if its file changes. Because an ended record is kept without that text, the kept records serve the status picture and nothing else; any reader that needs the text reads the run store itself, as the run index does.
3. The sweep log and the cost log are kept as what the status picture reads from them, not as every decoded line. Where the picture sums entries, the sum is kept and only new lines are added to it. Where the picture needs every entry of a log, the follow-up says so in its change and in a note on its work item, and that log is kept whole.
4. The answer is unchanged: any build through what is kept gives the same picture as a build that reads every file from the start.
5. Once an hour at most, the dashboard writes one line to its own log saying how many run records are kept whole and how many as stamps only, so growth that comes back is visible.

The follow-up also covers every other process that keeps these readings for its whole life, under the same rules.

### A command that runs once

6. A reading in a command that runs once, such as `yoyo status`, whose answer covers a period, such as the weekly cost figures' count of changes landed this week, chooses its records through the run index (`internal/runstate/runindex.go`) by when each run ended, which the index already holds, and decodes only those, together with every run the index gives no end for. It never decodes every record to answer a question about one week.
7. A reading that needs every ended run, such as a total over all history, reads a saved copy of the ended records on disk instead of decoding the records. The copy is one file beside the run index, holding for each ended run its file's stamp and its record less the long text rule 2 leaves out. A record whose stamp still matches is taken from the copy; any other is decoded from its own file and the copy is brought up to date. The copy is written whole under its own lock, by whichever reader finds it out of date, so an interrupted write leaves the earlier copy. A copy that is missing, cut short, or written in a format this build does not read is rebuilt from the records and never trusted.
8. Rule 4 holds for both: a command answering through the index or the copy gives the same answer as one that decodes every record. The copy only saves decoding; every answer is still about the records, and a run still in progress is always decoded from its own file.
9. The copy is a saved reading and nothing else. Nothing waits on it and nothing is owed through it, so it adds no waiting record and [the waiting records invariant](invariants/new-waiting-records-need-a-ruling.md) asks nothing of it; deleting it costs one slow call. History is never removed to make it smaller.

### The saved tracker reading in a command that runs once

10. A smaller summary of the saved tracker reading leaves out no field of any item, open or closed. It saves decoding, not content. Each item's short fields (its id, status, kind, priority, labels, dependencies and dates) are decoded on every call. Its long text (description, design, acceptance criteria and notes) is held undecoded, either in place or in a second file beside the summary, and is decoded only when a reader asks for that item's text. A reader that asks gets exactly the text the full reading holds.
11. Each reader that needs long text asks for it by item, for the items it needs and no others: the bug citations only for bugs filed within the 48 hours after a merge the picture reports, the joining check only for the pieces it judges, and the text of the piece a member was split from only for that piece. Where the change finds a reader that needs every item's text on every call, it says so in its change and in a note on its work item, and the time that costs is in the timed run. The summary is made from the saved tracker reading and rebuilt when that reading's file changes, written whole under its own lock, and a summary that is missing, cut short, or in a format this build does not read is rebuilt and never trusted. It is a saved reading under rule 9, and rule 4 holds for it: status through the summary gives the same answer as status decoding the whole tracker reading.

### The document coverage reading in a command that runs once

12. What Git says about two commits never changes. The answers the document coverage reading gets from Git, which commits between two commits changed some paths (`ChangesSince`) and whether one commit is in another's history (`OnBranch`), may be kept between calls in one saved file beside the other saved readings, keyed by the full ids of both commits and the exact list of paths asked about. An answer is saved only where both are full commit ids and the repository holds both commits. Anything else, such as a branch name, a short id, or a commit the repository does not hold, is asked of Git on every call and never saved, because a commit missing today may be fetched tomorrow. A shallow checkout saves no answers.
13. When the target branch has moved since the answers were saved, a saved answer about the old tip is carried to the new tip without asking Git only where both of these hold: the old tip is on the new tip's line of first parents (`FirstParents`), and one listing of the commits between the two tips, each compared against every one of its parents, shows that none of them changed any path the answer is about. That listing is one Git process for all documents, and its file names are matched against each answer's paths by the same rule the covers check uses (`artifact.CoverSpecificity`, with a folder matching every file below it). Every other answer is asked of Git as today. The saved file holds answers about one tip only, the newest, so it grows with the number of documents and never with history.
14. Rule 4 holds: status through the saved answers gives the same answer as status asking Git for every document. The file is a saved reading under rule 9, written whole under its own lock by whichever reader finds it out of date, and a file that is missing, cut short, or in a format this build does not read is rebuilt from Git and never trusted.

## How rule 2 was built

Rule 2 first said an ended run is kept as only its price and the fields the picture's lists read. The follow-up (yoyodyne-evor6) keeps instead the whole record less three long text fields (`shownOf` in `internal/runstate/keptreading.go`). That reading was accepted on December 14, 2026. The three fields are most of an ended record's bytes, so what is kept still grows with the runs in progress rather than with every run the product has had. Keeping every other field means no field the picture reads can be left out by mistake, which is what rule 4 needs. Choosing only the fields the lists read would save little more and would have to be kept in step with every change to the picture.

## Where the rules are built

Checked against main at commit f59f2314 on December 26, 2026. Every rule is built.

- Rules 1 to 4: `RecordMemo` and `shownOf` in `internal/runstate/keptreading.go`, the kept logs in `internal/runstate/keptlogs.go`, and `KeptReadings` in `internal/readmodel/keptstanding.go`, from the follow-up that builds these rules (yoyodyne-evor6).
- Rule 5: the count of records kept whole and kept as stamps in `internal/readmodel/keptstanding.go`, written at most once an hour to the dashboard's own log.
- Rule 6: `RunsEndedOrStartedSince` in `internal/runstate/endedsince.go`, which chooses runs through the run index by when they ended.
- Rule 7: the saved copy of ended records in `internal/runstate/savedrunrecords.go`.
- Rules 10 and 11: the tracker summary in `internal/runstate/savedtrackerreading.go`, with each item's long text held undecoded until a reader asks for it in `internal/beads/heldtext.go`.
- Rules 12 to 14: the saved answers from Git in `internal/doccoverage/savedanswers.go`.

Rules 6 to 14 were built by the status speed piece (yoyodyne-wy1zt) on December 23, 2026.

## Rejected

- **Applying the conversation log limits.** For the reason in rule 1: they would drop nothing, or make every build slow again.
- **Limiting the number of kept records.** The same problem as a size limit: every record is read on every build.
- **Keeping nothing.** The dashboard would decode eight thousand run records every ten seconds again.
- **Keeping only the fields the picture's lists read.** Rule 2's first wording, set aside for the reason under "How rule 2 was built".
- **Having `yoyo status` ask the running dashboard for its kept reading.** Status would then depend on another process being up, and a status that cannot answer while the dashboard is down is the wrong way round: status is how the operator and the director learn that something is down.
- **Widening the run index to carry every field status reads.** The index is the small file every scheduler pass and reservation reads; putting prices and landed changes in it would make every one of those reads larger to save one command's work, and the index would have to change with every change to the status picture.
- **Showing only recent history in `yoyo status`.** It would change the answer, which rule 4 refuses.
- **A list of fields closed tracker items may drop from the summary.** The readers named under "What was found" read closed items' text today, so any such list changes the answer, and it would have to be kept in step with every change to the picture, for the reason rule 2's first wording was set aside.
- **Leaving out closed items older than some age.** It changes the answer, which rule 4 refuses, and a bug citation, or the piece a member was split from, can be an item of any age.
- **One listing of history from the oldest last checked commit, matched against every document in the process, in place of each document's own question to Git.** When Git lists history for some paths it leaves out commits on side lines a merge brought in where the merge did not change those paths, so matching every listed commit's files in the process can count commits Git does not, and the answer would change. Rule 13 uses such a listing only to show that nothing changed, where the answer is the same either way.
- **Saving each document's standing and refreshing it after some time.** A standing saved by time can be out of date after a landing, which changes the answer; one keyed by commits cannot be.

## How it is checked

- With many ended runs and a few in progress, the number of records kept whole stays at about the runs in progress, and ended runs are kept as stamps with their long text left out.
- A build through what is kept equals a build that reads every file from the start, including after an ended run's file changes.
- A test over a cost log and a sweep log grown by appending gives the same totals as reading them whole.
- The line in rule 5 is written at most once an hour.
- The run index reads each record it indexes from the run store, never through the kept records.
- With many ended runs, a second `yoyo status --json` decodes only the runs in progress and the records whose files changed, and gives the same answer as one that decodes every record.
- The weekly figures, read through the index, equal the same figures read from every record, including for a run the index gives no end for.
- A saved copy that is missing, cut short or in another format is rebuilt, and the answer is the same as with no copy.
- With many closed items carrying long text, `yoyo status --json` through the tracker summary gives the same answer as one decoding the whole tracker reading, including a bug citation in a closed bug's notes and a member split from a closed piece, and decodes long text only for the items its readers asked for.
- A tracker summary that is missing, cut short, in another format, or older than the tracker reading is rebuilt, and the answer is the same as with no summary.
- A second `yoyo status --json` with no landing between the two calls starts no Git process for any document's covered code, and gives the same document standings as the first.
- After a landing that changed one document's covered code, the next call asks Git again only about the documents whose paths the landing touched, and every standing equals what asking Git for every document gives. The test repository holds a merge whose second parent changed covered code, a merge whose first parent is not the old tip, and a covers pattern.
- An answer about a commit the repository does not hold is not saved, and once the commit is fetched the next call answers from Git.
- A saved answers file that is missing, cut short or in another format is rebuilt, and the answer is the same as with no file.
