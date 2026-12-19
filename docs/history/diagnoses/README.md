# docs/history/diagnoses

**What is filed here.** Write-ups of things that went wrong in the harness, or
looked as if they had, and what was found when somebody looked: why a run
stopped, why a check failed under load, why work waited, why a record was lost.
Some are sweeps or reviews that read a whole area and listed what they found.
Each was written by the run or person that did the looking, and each is named
after the work item it answered.

**Why they are kept.** A fix in the code says what the code does now. The
write-up says why, what was ruled out, and what the evidence was, so the next
person who meets the same symptom can read the answer instead of finding it
again. Code comments and guides point here rather than repeating the account.

**How they are kept.** These are history: a write-up is never edited after it
lands, even where what it describes has since changed. A later finding is a new
write-up. The few `.json` files are the raw measurements a write-up beside them
was drawn from. Nothing here is a governed document, and no role reads these as
intent or as a description of how the product works now.

## Index

### Runs that stopped, stalled, or ran twice

- [A recovery operation waits on the run inspection it rests on](yoyodyne-06m-run-recover-waits-on-run-inspection.md)
- [A run waiting on a tracker read was ended for sitting still](yoyodyne-06m-tracker-read-park-ended-on-age.md)
- [A resumed program manager run stalled in its own session](yoyodyne-a0s-stall-after-readoption.md)
- [A repair re-entered its developer on the old base](yoyodyne-gle-repair-left-the-change-on-its-old-base.md)
- [Continued Codex runs were launched with no model](yoyodyne-hea-continued-codex-runs-lose-their-model.md)
- [Decided repairs failed because a Codex session went to Claude Code](yoyodyne-hfi-decided-repairs-fail-at-developing.md)
- [Which dispatcher started the runs that stood in for a repair](yoyodyne-ifd-195-repair-dispatch-route.md)
- [The double run that happened before any guard existed](yoyodyne-ifd-273-121-double-run-mechanism.md)
- [Preserved work that was never lost, and the report that said it was](yoyodyne-ifd-275-preservation-claimed-without-a-check.md)
- [How an item meant for a conversation reached a developer run](yoyodyne-ifd-367-conversation-item-dispatched.md)
- [Why the scheduler did not restart itself at its wind-down limit](yoyodyne-ifd-428-192-scheduler-past-its-wind-down-limit.md)
- [The second piece of stopping a run's processes waits on the first](yoyodyne-ifd-428-218-1-waits-on-the-first-piece.md)
- [Whether Claude Code or Codex start shared helper processes in a session](yoyodyne-ifd-428-233-shared-helpers-in-sessions.md)
- [The bootstrap repair did not re-enter its run](yoyodyne-ifd-428-47-bootstrap-repair.md)
- [A waiting run held a developer slot for twenty hours](yoyodyne-ifd-428-49-dead-run-held-its-slot.md)
- [Why ready top-priority fixes went days without a run](yoyodyne-ifd-428-95-ready-p0-fixes-without-a-run.md)
- [A run started before the change it builds on landed](yoyodyne-ifd-429-146-1-started-before-its-base-landed.md)
- [Repair rounds wrote to a worktree the branch never caught up with](yoyodyne-ifd-429-2-uncommitted-repair-rounds.md)
- [What the scheduler would have said about a day of empty slots](yoyodyne-zt5n-november-9-empty-slots.md)
- [Where developer runs' time goes](yoyodyne-5md-where-developer-run-time-goes.md)

### Reviews and the reviewer

- [Why the reviewer's session went silent](yoyodyne-6oi-silent-reviewer-sessions.md), with its [raw measurements](yoyodyne-d2z-first-silent-sessions.json)
- [Why reviewer sessions went silent on one day](yoyodyne-ifd-428-89-reviewer-silences.md)
- [A review of read-model code that merged unreviewed](yoyodyne-ifd-141-4-read-model-review.md)
- [The empty patch a reviewer read as lost evidence](yoyodyne-ifd-236-review-evidence-over-committed-work.md)
- [Reviewers shown a branch and told it was a worktree](yoyodyne-ifd-321-review-evidence-span.md)
- [What second document reviews cost](yoyodyne-ifd-435-95-second-review-costs.md)

### The development manager's decisions and the list she works from

- [Refused re-arms still read as the harness's move](yoyodyne-8ff-refused-decisions-named-the-harness.md)
- [Re-arms that were never carried out](yoyodyne-edi-rearms-never-carried-out.md)
- [Decided entries filled the list's window](yoyodyne-ifd-428-38-decided-entries-filled-the-docket-window.md)
- [Re-runs that named stoppages already re-run](yoyodyne-ifd-428-39-unattempted-carry-outs.md)
- [A re-run refused thirty-nine times with nothing saying so](yoyodyne-ifd-428-52-decision-on-an-undocketed-run.md)
- [Landed changes that came back to the list undecided](yoyodyne-ifd-429-287-landed-entries-came-back.md)
- [A decided re-run that read as refused for full slots](yoyodyne-ifd-428-99-36-decided-rerun-refused-for-slots.md)
- [What starts the development manager's sessions and what fills them](yoyodyne-ifd-430-93-development-manager-sessions.md)
- [Check timeout recovery needs an architectural decision](yoyodyne-ifd-429-41-check-timeout-policy-prerequisite.md)

### Landing, merging and publishing

- [Moving command-line approval onto a reviewed run waits on a fix](yoyodyne-bhb-1-command-line-approval.md)
- [The publish check answered, and the answer was no](yoyodyne-ifd-100-1-publish-shape-answers-no.md)
- [The promotion precondition the team-mode design leans on](yoyodyne-ifd-154-promotion-precondition.md)
- [Every route that closes a work item](yoyodyne-ifd-209-26-closure-routes.md)
- [How a test red on the forge landed locally eight times](yoyodyne-ifd-362-red-check-landed-locally.md)
- [The empty-change rule reads against the base commit](yoyodyne-ifd-399-empty-diff-rule-is-base-relative.md)
- [Neither run lost its pull request](yoyodyne-ifd-402-publication-record-not-lost.md)
- [The landing checks were on a branch](yoyodyne-ifd-422-landing-machinery-is-on-a-branch.md)
- [An approved change lost every landing attempt to a moving main](yoyodyne-ifd-428-99-19-landing-attempts-on-a-moving-main.md)
- [A merge queue check ran for hours past its limit](yoyodyne-ifd-429-170-relaunched-queue-check-and-a-sleeping-laptop.md)
- [Why document publications failed their checks or were cancelled](yoyodyne-ifd-433-36-document-publication-failures.md)
- [Why one fix had not landed while later ones did](yoyodyne-r976-merge-queue-entry-129.md)
- [The forge clean-up reads the whole closed set](yoyodyne-ifd-283-2-forge-hygiene-reads.md)
- [The forge clean-up names the repository as the GitHub tool expects](yoyodyne-ifd-283-3-forge-hygiene-resolution.md)

### The tracker

- [What the tracker timeouts were waiting on](yoyodyne-6u7-tracker-timeouts.md)
- [Attributions recorded earlier stopped counting as naming a goal](yoyodyne-ifd-122-goal-attribution-loss.md)
- [Beads has one home](yoyodyne-ifd-125-6-beads-home.md)
- [Mislabelled questions in the live store of directives](yoyodyne-ifd-215-live-store-cleanup.md)
- [Note writes landed, and the read-back showed the wrong end](yoyodyne-ifd-336-note-read-back-truncation.md)
- [Statuses moved backwards by a script outside the repository](yoyodyne-ifd-392-status-rewrites-by-the-carry-out-queue.md)
- [Why the scheduled reconcile runs out of time](yoyodyne-ifd-428-126-4-14-1-reconcile-tracker-waits.md)
- [Why the tracker store stays large after its clean-up](yoyodyne-ifd-428-126-4-19-store-stays-over-limit.md)
- [Why listings of open and ready work still ran slow](yoyodyne-ifd-428-126-4-24-slow-listings.md)
- [What the tracker store regrew from after its rebuild](yoyodyne-ifd-428-238-store-regrowth.md)
- [Why the clean-up could not read which items are closed](yoyodyne-ifd-428-99-11-clean-up-closed-items-read.md)
- [What timed the tracker's listings out](yoyodyne-ifd-433-20-tracker-listing-timeouts.md)
- [Overlapping writes to one item lose one, silently](yoyodyne-ifd-433-23-concurrent-writes-to-one-item.md)
- [Why open items carry an assignee nobody set](yoyodyne-ifd-433-35-assignees-left-by-claims.md)
- [What closed the parked items, and what each still owes](yoyodyne-ifd-428-149.md)
- [A question in a thread recorded as a directive](yoyodyne-ifd-68-23-question-recorded-as-directive.md)
- [The tracker server's launch, checked against a real Dolt](yoyodyne-real-dolt-check.md)
- [Shared records and the project's own Git remote settings](yoyodyne-ifd-429-168-records-remote-settings.md)

### Checks and tests under load

- [A check verdict that came out of another run's log](yoyodyne-ifd-238-probe-verdict-crosstalk.md)
- [A conversation lock that answered "already held" after release](yoyodyne-ifd-254-conversation-lease-reacquire-flake.md)
- [`make check` repeated under load](yoyodyne-ifd-270-ten-checks-under-load.md)
- [`make race` beside a second `make race`](yoyodyne-ifd-389-race-beside-race.md)
- [Short commands read the build cache they write](yoyodyne-ifd-424-one-shot-cache-reads.md)
- [The suites' Git and tracker steps under load](yoyodyne-ifd-429-11-git-budget-under-load.md), with the [measurements](yoyodyne-ifd-429-45-current-git-profile-attempt.json) and [what they rested on](yoyodyne-ifd-429-45-current-git-profile-prerequisite.json)
- [What the orchestrator's test binary spends its time on](yoyodyne-ifd-429-12-orchestrator-binary-under-load.md)
- [The second group of tests that fail under load](yoyodyne-ifd-429-3-second-tranche-under-load.md)
- [Why a plugin's check skipped its pack comparison](yoyodyne-ifd-429-343-skipped-pack-comparison.md)
- [The orchestrator package's test time limit, measured](yoyodyne-ifd-429-69-orchestrator-test-limit.md)
- [Two document-run tests that failed intermittently](yoyodyne-ifd-429-75-intermittent-document-run-tests.md)
- [The link checker was already among the checks](yoyodyne-ifd-310-link-checker-already-in-the-gate.md)

### Conversations, roles and cost

- [Where the conversation spend goes](yoyodyne-ifd-430-1-where-the-conversation-spend-goes.md)
- [Replies cut in the conversation record](yoyodyne-ifd-430-20-replies-cut-in-the-record.md)
- [Persona changes delivered to the template and not to the roles' copy](yoyodyne-ifd-430-26-template-only-personas.md)
- Raw measurements of [how list continuations reached the development manager](yoyodyne-ifd-430-40-docket-continuation-delivery.json) and [the architect's passes](yoyodyne-ifd-430-43-architect-passes.json)
- [The Slack connection that hung up on itself every ninety seconds](yoyodyne-ifd-431-1-socket-mode-reconnect-churn.md)
- [Why a licence step did not reach the operator](yoyodyne-ifd-432-25-18-license-step-said-once.md)
- [A missing resolver for who owns what](yoyodyne-ifd-432-25-4-missing-ownership-resolver.json)
- [Where the dashboard's standing spends its time](yoyodyne-ifd-432-38-standing-timing.md)
- [One Git call from a developer run through the harness](yoyodyne-ifd-435-50-developer-mcp-call.md)
- [The Gemini probe has nothing to run against on this machine](yoyodyne-ifd-341-gemini-probe-has-no-subject.md)

### Work that turned out to be done already, or not yet doable

- [A work item closed against a guard that was never there](yoyodyne-ifd-180-guard-absent-from-tree.md)
- [A conversion with nothing in the code to convert](yoyodyne-ifd-209-14-conversion-has-no-subject.md)
- [The status script was already retired](yoyodyne-ifd-239-yoyo-status-already-retired.md)
- [A design landed, its machinery was on a branch](yoyodyne-ifd-284-machinery-is-on-a-branch.md)
- [The README's account of how work is pulled was already true](yoyodyne-ifd-289-readme-pull-account-already-true.md)
- [An unknown role was already refused at load](yoyodyne-ifd-291-role-refusal-already-closed.md)
- [The detection had already landed](yoyodyne-ifd-295-detection-already-landed.md)
- [A design landed, the store it needed did not](yoyodyne-ifd-298-memory-surface-has-no-store.md)
- [The gap in the invariants index had already closed](yoyodyne-ifd-380-invariants-index-gap-closed-in-august.md)
- [The list of unpublished pull requests hides what it must show](yoyodyne-9k1y-21-refused-updates-on-the-unpublished-list.md)

### Sweeps and reviews of whole areas

- [Coined terms in open items and governed documents](yoyodyne-ifd-206-coined-terms-sweep.md)
- [Every place that shows a run's status, and what each says](yoyodyne-ifd-226-run-status-renderer-sweep.md)
- The design documents read against the code: [the summary](yoyodyne-ifd-437-84-0.md), [the rules that decide the order of work](yoyodyne-ifd-437-84-rules.md), and nine groups, each read twice:
  core architecture ([first](yoyodyne-ifd-437-84-1.md), [second](yoyodyne-ifd-437-84-1b.md)),
  run recovery ([first](yoyodyne-ifd-437-84-2.md), [second](yoyodyne-ifd-437-84-2b.md)),
  integration and merging ([first](yoyodyne-ifd-437-84-3.md), [second](yoyodyne-ifd-437-84-3b.md)),
  checks and the run sandbox ([first](yoyodyne-ifd-437-84-4.md), [second](yoyodyne-ifd-437-84-4b.md)),
  roles and management ([first](yoyodyne-ifd-437-84-5.md), [second](yoyodyne-ifd-437-84-5b.md)),
  execution, providers and cost ([first](yoyodyne-ifd-437-84-6.md), [second](yoyodyne-ifd-437-84-6b.md)),
  what the operator sees ([first](yoyodyne-ifd-437-84-7.md), [second](yoyodyne-ifd-437-84-7b.md)),
  the machine and configuration ([first](yoyodyne-ifd-437-84-8.md), [second](yoyodyne-ifd-437-84-8b.md)),
  and tools and message intake ([first](yoyodyne-ifd-437-84-9.md), [second](yoyodyne-ifd-437-84-9b.md))
- Whether the factory wastes its time on itself: [the summary](yoyodyne-self-work-0.md), then
  [slow tracker listings](yoyodyne-self-work-1.md),
  [empty developer slots](yoyodyne-self-work-2.md),
  [moving onto new builds](yoyodyne-self-work-3.md),
  [the merge queue](yoyodyne-self-work-4.md),
  [tests that fail under load](yoyodyne-self-work-5.md),
  [the wording shown to people](yoyodyne-self-work-6.md), and
  [how the factory lands its own documents](yoyodyne-self-work-7.md)
