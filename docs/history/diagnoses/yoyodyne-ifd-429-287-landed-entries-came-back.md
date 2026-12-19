# yoyodyne-ifd.429.287: landed changes that came back to the list undecided

The finding, as raised: at 14:31 PST on November 22, 2026, thirteen entries came
back undecided on the development manager's list of stopped work, although the
changes most of them were about had already landed on main. She gave each a
two-hour wait, and at 16:50 PST they came back again. She asked whether the
harness's check of GitHub for merged pull requests was still failing to verify
GitHub's certificate (the certificate fix, yoyodyne-ifd.429.172), and why the
fix for settling older runs' entries (yoyodyne-ifd.428.99.31) did not settle
them (reports 4e022612 and 6f3ccc1d).

The short answer: the certificate check was not the cause. Every one of these
entries is a listing of a run's own pull request, made while the run's change
waited in the harness's merge queue or minutes after the queue landed it.
Landing through the queue never closed that listing, and neither did the fix
for older runs' entries, which leaves alone a run that landed its own change.
Only a timed wait took such an entry off the list, so it came back whenever the
wait ran out.

All times are PST. The records read are the product's state directory on this
machine: `docket.jsonl` and `docket-closed.jsonl` (the list and the decisions
on it), the run records under `runs/`, the merge queue's landing records under
`merge-queues/`, `reports.jsonl`, and the development manager's conversation
`chat-9d5975d3dea491428cf7f5882ab19202`.

## What brought them back on November 22

From November 12 to 21 the development manager had tied each of these entries
to the fix for settling older runs' entries, with a wait that ends when that
item closes. The fix landed at 14:20 and its item closed at 14:21. At 14:31 the
harness ended every wait on it, recording `waited-work-landed` on fourteen
entries in `docket-closed.jsonl` (22:31:20 UTC). Ending a wait puts the entry
back undecided, so all fourteen were back on her list. She counted thirteen of
them and decided at 14:50 to 14:52: a re-run for one (run 380d6f6a) and two-hour
waits for the rest, each with a revisit time of 16:50 to 16:52. Those waits ran
out and the entries came back at 16:50. At 17:23 she tied eight of them to the
certificate fix instead, where they still wait, because that item is open.

The scheduler started on a build carrying the fix for older runs' entries at
14:43, after the first return. It was running at 16:50 and settled none of
them, so the fix had its chance and missed. The reason is below.

## Each entry

"Listed" is when the entry was written to the list, "landed" when the merge
queue confirmed the change on main. "By age" means the run's own request was
listed for being older than `triage.stuck_merge_age` (two hours), and
"unasked" means it was listed as a request nothing ever asked GitHub to merge.

| Run | Work item | Joined the queue | Listed | Landed | How listed | Why it came back |
| --- | --- | --- | --- | --- | --- | --- |
| 8526d362 | yoyodyne-ifd.429.146.1 | Nov 12 00:36 | Nov 12 02:42 | Nov 14 20:38, PR #1868 | by age | landed by the queue, listing never closed |
| 59c14641 | yoyodyne-ifd.428.126.4.19 | Nov 17 11:20 | Nov 17 13:20 | merged outside the queue, recorded Nov 18 06:58 | by age | the same |
| 3a9291ba | yoyodyne-ifd.428.126.4.19 | Nov 19 06:23 | Nov 19 06:59 | Nov 19 06:39, PR #2157 | unasked | the same |
| 26c68277 | yoyodyne-ifd.429.14.5 | Nov 19 12:17 | Nov 19 14:33 | Nov 19 21:33, PR #2252 | by age | the same |
| d95b6ebf | yoyodyne-ifd.428.126.4.24 | Nov 19 13:19 | Nov 19 15:39 | Nov 19 15:44, PR #2224 | by age | the same |
| a05c632f | yoyodyne-ifd.428.126.4.24 | Nov 19 21:41 | Nov 19 22:25 | Nov 19 22:23, PR #2259 | unasked | the same |
| d10a6069 | yoyodyne-jn5n | Nov 20 02:08 | Nov 20 04:10 | Nov 20 09:31, PR #2321 | by age | the same |
| b1f7cca5 | yoyodyne-ifd.435.81 | Nov 20 07:40 | Nov 20 09:45 | Nov 20 16:13, PR #2376 | by age | the same |
| 7dacb77f | yoyodyne-ifd.428.126.4.24 | Nov 20 20:15 | Nov 20 22:18 | Nov 20 23:18, PR #2419 | by age | the same |
| 3a2322c0 | yoyodyne-ifd.428.126.4.24 | Nov 21 06:53 | Nov 21 07:39 | Nov 21 07:30, PR #2457 | unasked | the same |
| 856801a1 | yoyodyne-ifd.428.126.4.24 | Nov 21 17:37 | Nov 21 18:16 | Nov 21 18:14, PR #2516 | unasked | the same |
| bef6f571 | yoyodyne-ifd.432.25.15 | Nov 20 08:09 | Nov 20 10:22 | handed back Nov 20 16:36 on a conflict | by age | replaced, but the replacing run had not landed yet |
| 380d6f6a | yoyodyne-ifd.432.25.15 | Nov 20 18:11 | Nov 20 20:12 | handed back Nov 21 02:19 on a conflict | by age | the same; she decided a re-run |
| 9b677bc6 | yoyodyne-ifd.435.60 | Nov 12 10:54 | Nov 12 13:10 | handed back by hand Nov 15 00:33; never landed | by age | a real open question: the item is parked for its design |

Eleven of the fourteen had landed. Two had been handed back by the queue and
replaced by a later run, 3f184e07, which started at 15:06, was approved and
queued at 15:28, and landed at 20:57. The fix for older runs' entries settled
bef6f571's entry at 21:17, once that later run's change was on main. One, the Slack route's old run, never
landed and was rightly hers to decide.

## Why a landed change's listing stayed open

Three things together.

1. **A run waiting in the queue is listed for its own pull request.** A run
   admitted to the merge queue ends succeeded and approved, with its own pull
   request open. `stuckPublication` in `internal/orchestrator/triage.go` reads
   that as a merge the forge has not made. Past `triage.stuck_merge_age` it
   lists it. Nine of the eleven were listed this way while their change waited
   its turn. Run d95b6ebf, for example, was listed at 15:39 and landed five
   minutes later.
2. **A landing through the queue looks like a merge nobody asked for.** The
   queue writes its landing onto the run as a settled integration that is not
   through a pull request (`MergeQueueRunCompletion.RecordRun`). A run with an
   integration, an approval and an open, unmerged request is exactly what
   `runstate.State.PublicationUnasked` describes, and `stuckPublication` lists
   that at once. That is how the other four were listed, between 2 and 20
   minutes after their landing, while the run's own request still read as
   open and unmerged.
3. **Nothing closes the listing once the change has landed.** A publication
   entry is closed by the harness only through `Docketer.SettlePublication`,
   which the sweeps that finish a publication through the run's own request
   call. The queue's landing never calls it. Once written, an entry is never
   written again, so the run's record later saying the request was merged or
   closed changed nothing.

### Why the fix for older runs' entries missed them

`settleSupersededRuns` (`internal/orchestrator/docketsupersededruns.go`) closes
an entry when a *later* run of the same item holds or has landed the approved
change. It deliberately leaves alone a run that integrated its own change
("its entry is about its own landing"). Every one of the eleven landed
entries is that kind of run: the queue recorded the landing on the run itself.
Three of the items (yoyodyne-ifd.429.14.5, yoyodyne-ifd.435.81 and the release
cut yoyodyne-jn5n's run d10a6069) had no later landed run at the time anyway.
So the fix could only ever settle the two replaced copies, and it did, once
their replacement landed.

## Whether the check of GitHub for merged pull requests verified the certificate

It did, as far as the records show, on every run since November 19. The check
itself writes no line of its own that records a pass (the scheduler's log has
no times, and the 100 MB copy on this machine carries only item text where
this error appears). So the answer rests on what the check and the queue
beside it wrote:

- The certificate error (`x509: OSStatus -26276`) appears in no record written
  after November 16, 05:08 UTC (21:08 PST on November 15). Its last appearances
  are in the merge queue's event log for entry mqe-f628c7c5 (the certificate
  fix's own candidate), in the run records of runs 5342247c and 9917af07 on
  November 13, and in three reports on November 12 and 13. Nothing in
  `reports.jsonl`, the run event logs, the merge queue event logs or the
  queue's saved GitHub readings carries it after that.
- The merge queue, run by the same scheduler process, confirmed 343 landings
  through GitHub pull requests from November 19 to 23 (65, 64, 64, 72 and 78 a
  day, counted by UTC day). Each one asked GitHub over HTTPS to open, merge and read back a pull
  request, which verifies the certificate.
- The check for changes merged outside the queue noticed pull request #2098,
  merged by hand, at 02:08 PST on November 19, and recorded run 13060195's
  entry as landed outside the queue. It also noticed run 59c14641's change on
  November 18.

So the certificate fix (yoyodyne-ifd.429.172) holds on the scheduler, and the
entries that came back were not a sign of merges going unnoticed. The slot-count
change (yoyodyne-cfv6) closing proves the same separately: its last note is a
certificate failure from before the operator restarted the product outside the
sandbox, and pull request #1772 was then noticed at 15:56 PST on November 13.

## The fix

- `Docketer.Build` now runs `settleQueueLandedPublications`
  (`internal/orchestrator/docketqueuelanded.go`). It closes the publication
  entry of every run the merge queue landed, as settled by the harness, naming
  the commit and the queue entry. A wait standing over the entry gives way to
  it, as it does for the fix for older runs' entries. A run counts as landed by
  the queue when it was admitted to the queue and carries an integration that
  is not waiting on GitHub, with no unfinished publication recorded.
- `stuckPublication` no longer lists such a run at all, so a landing cannot
  produce a fresh entry in the minutes before the queue closes the run's own
  request.

The first list built on a build carrying this settles the eleven landed
entries above, including the eight now waiting on the certificate fix.

What it leaves as it was: a run waiting in the queue is still listed for its
own request once that request is past `triage.stuck_merge_age`, nine of the
eleven here. Those listings now close themselves when the queue lands the
change, but until then she is asked about a change that is only waiting its
turn. Whether a queued change should be listed at all is a separate question,
recorded as found work in the run's summary.
