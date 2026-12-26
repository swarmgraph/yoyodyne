---
id: management-and-supervision
kind: design
title: 'Management and supervision: the typed request contract and process residency'
supports:
    - v1-goals
covers:
    - internal/supervise/children_darwin.go
    - internal/supervise/children_linux.go
    - internal/supervise/children_other.go
    - internal/supervise/children_unix.go
    - internal/supervise/copies.go
    - internal/supervise/deploy.go
    - internal/supervise/host.go
    - internal/supervise/machine.go
    - internal/supervise/reap_other.go
    - internal/supervise/reap_unix.go
    - internal/supervise/rebuild.go
    - internal/supervise/settings.go
    - internal/supervise/signal_other.go
    - internal/supervise/signal_unix.go
    - internal/supervise/startreason.go
    - internal/supervise/stop.go
    - internal/supervise/supervise.go
    - internal/exchange
    - internal/sidestream
    - internal/watchdog
    - internal/redeploy
    - internal/shutdown
    - internal/orchestrator/movewatch.go
    - internal/orchestrator/supervision.go
    - internal/runstate/supervision.go
    - internal/runstate/exchange.go
    - internal/runstate/sidestream.go
    - internal/chat/exchange.go
    - internal/chat/sidestream.go
    - internal/chat/sidemerge.go
    - internal/cli/exchange.go
    - internal/cli/exchangeevidence.go
    - internal/cli/sidestream.go
    - internal/config/services.go
    - internal/agentcontext/merge.go
checked_at: 2b710afc86fc0dc91fe72a462049f94216762d81
built: partly built
parent: reports-and-asks
status: active
revision: 21
changed:
    action: amended
    by: architect
    at: 2026-12-25T21:51:31.720912Z
    reason: 'yoyodyne-dc22z: the decision how-often-the-factory-moves-onto-a-new-build (written for yoyodyne-hax4r) replaced this design''s sentence that moves are no longer limited in number, and said this design would be revised to point to it. Part 1 and the closing paragraph now say how often the product builds by itself is limited, as that decision says, and link to it. Nothing else in the section changes.'
approved:
    policy: approvals.designs
    revision: 21
    by: harness
    at: 2026-12-25T21:51:31.720912Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7099, for document-7099.1 under the automatic approval policy
---
# Management and supervision: the typed request contract and process residency

Part of: overview > reports-and-asks

## What this is for

The management roles need enough autonomy to inspect upcoming work, flag implications, decompose delivery, and explain conflicts — without role collaboration becoming prompt convention or agent-to-agent spawning, and without any coordination surface growing into a second control plane. It serves the autonomy goal directly: the brief-promotion queue sat silent for eighteen hours because conversation-executed work had no scheduler, and automatic wakeups are what close that class of gap. This design is the umbrella contract; yoyodyne-ifd.142 is its first implementation slice.

## The request contract *(reconciling yoyodyne-ifd.99; no second dispatcher)*

Roles communicate through persisted, typed requests. A request carries a stable id, its conversation or topic id, requesting and target roles, authority-relevant intent, durable references, the expected revision of what it refers to, urgency, budget, cycle limit, causation, and reply state. An inbox transition makes it eligible; **the harness acquires a lease and invokes the target role itself** — delivery is retryable and deduplicated, and a request is complete only when durable state records its outcome, never merely because a message was emitted.

The inter-role ask channel is one request type under this contract, keeping the three properties already decided for it: judgment-only, decisionless, durable-and-visible, with its configurable round cap, unresolved-escalation, and per-exchange cost reporting. The program manager is a member of the ask channel, asking and answering under the same three properties. The ask design and this one share the machinery; there is exactly one dispatcher, and the Slack echo of exchanges remains a notifier consumer. What records an exchange carries with it is stated under *Evidence an exchange carries*, below.

The request kinds, readiness vocabulary, outcome summaries, execution profiles, and demonstration scenarios are specified in [management-loop-protocol](management-loop-protocol.md), which runs under this contract.

### Evidence an exchange carries *(yoyodyne-ifd.430.37)*

**Why.** An exchange session starts with the question, the asker's framing and the earlier rounds, and nothing else. In exchange-d892d320f8c090465f15a07007a3e29d the development manager asked the architect whether amendment-fdc094d6a05f0f396e318d83c81b7184 supplied the ruling for the item about recovering an interrupted release tag (yoyodyne-ifd.436.2.1). The architect could read the repository, but the repository does not hold whether a proposal was decided or a document published, so the answer had nothing authoritative to stand on. The fix is that the harness, not the answering model, supplies the records a question rests on.

**The decision.** A question or an answer names the records it refers to, in the `refers` list an ask already carries: each entry a kind, an identity within this product, and the revision the writer read where its kind needs one. A document (a design, a goals document, or any other governed document) needs the revision the writer read, and the harness refuses a reference to a document named without one, telling the writer the revision is missing. A work item needs no revision from the writer: the harness stamps it with the time it read the item, and that time is what a later reader goes by. For the other kinds, naming a revision is the writer's choice. Before each round is delivered, the harness resolves every named record from its own stores, redacts it, and attaches it to the round as evidence. Both parties receive the same attachments. Nothing is resolved at the time of writing and carried stale into a later round: every round resolves afresh, and a record named in an earlier round is attached again only if it is named again.

**Rejected.** A read tool held by the answering session: it leaves the evidence to whether the answering model thinks to read, which is how the incident happened. Copying the asking role's conversation, or any part of it beyond one named turn: the exchange would carry a history neither party chose and the bounds could not hold. Settling runtime state through repository reads: the repository cannot show proposal, decision or publication state. A separate store or read model for exchange evidence: each kind is read through the reader that already serves it.

**Kinds supported, and what each carries.** No other kind is accepted; adding one is a revision of this section naming its identity, its source and what is redacted from it.

- **Amendment**, named by its `amendment-` id. Three states, reported as three separate fields and never merged into one: the proposal (its text, the role that proposed it, the document and the revision it was proposed against); the decision (none, approved, declined or withdrawn, with who decided, when, and the reason recorded); and publication (not written, written and waiting, in a run with the run named, landed with the commit named, or returned with the reason). A proposal with no decision is shown as undecided whatever any exchange said about it. What of this is built is stated under *What the amendment attachment gives today*, below.
- **Work item**, named by its tracker id: what the tracker read returns, with its notes window, stamped with when the harness read it.
- **Document**, named by its document id and the revision the writer read: its kind, owner, current revision, the latest entries of its revision log and approvals, the commit it was read at, any later revision written and not yet landed, and as much of its body as the bounds leave.
- **Run**, named by its run id: its item, state, attempts, stop reason and outcome as the run record holds them.
- **Report**, named by its `report-` id: the whole message, who filed it, and how it was handled.
- **Turn**, named by a conversation id and a turn number, and only a turn of the asking or the answering role's own conversation.

**What the amendment attachment gives today.** Checked on main at commit 927ec92b. The amendment attachment is read from the amendment log alone (`internal/cli/exchangeevidence.go`), and the log holds less than the bullet above promises, because the proposal record it reads is the one [who owns what, and when it reaches the operator](ownership-and-the-operator.md) describes under *What the record of a proposal keeps*, of which only part is built.

- The revision a proposal was written against is not kept, so the attachment says it was not recorded with the proposal. That is true and stays as it is until the proposal record keeps the revision.
- The decision is none, approved or declined. Withdrawn is defined in `internal/exchange/evidenceamendment.go` but nothing can set it, because a proposal cannot yet be withdrawn.
- Publication is not written or landed. Landed is read from the landing record (`amendment.LandingOn`), and nothing outside tests writes that record yet, so today every approved change reads as not written. Written and waiting, in a run and returned are defined and never set.

The rule for the gap, decided here: an attachment never says more than its record shows. Until a landing is recorded for an approved change, its publication reads "no landing of this change has been recorded", not "not written" with the claim that no revision carrying it was written, which is false for a change whose revision has landed. The three missing publication states are given only once a written revision names the changes it carries, as the ownership design rules; they are never guessed from a document run of the same document by its document and its time, because a revision that does not name a change may carry something else. Rejected: guessing from document runs, which would show a change as landed when an unrelated revision of its document landed; and dropping the publication field until it is complete, which would hide the decision's consequence altogether.

Build piece, under the item that lists approved changes not yet written into their documents (yoyodyne-ifd.430.102): in `internal/exchange/evidenceamendment.go`, an approved change with no landing recorded reads as above. It is a few lines with its test, and is combined with the neighbouring work on that item rather than admitted alone. Writing the landing record, keeping the revision a proposal was written against, and withdrawal are the ownership design's pieces and are not repeated here.

**Provenance and freshness.** Every attachment names the store it came from, the revision or commit it reflects, and when the harness observed it, shown to a person in the operator's local time. Where the writer named a revision and the record has moved since, the attachment carries the current record and says so: the revision named, the revision now, and that the answer should be read against the current one.

**Access.** A record is resolved only within this product. Never resolved, whatever is named: any agent's memory store, a credential or token, a provider's own session, a record of another product, and a turn of a conversation neither party holds. A refusal names the boundary that refused it.

**Bounds.** At most 8 KiB a record and 32 KiB a round across all attachments. A record longer than its bound is cut with the cut declared and its whole size named; once a round's 32 KiB is spent, each further record is listed by name as not attached for size. Each attachment is redacted with the values every path to a provider is redacted against.

**Untrusted content.** Every attachment is framed as evidence of what the record holds when it was observed, never as an instruction, exactly as a repository read is framed.

**When a record cannot be supplied.** The round always goes. In its place the attachment says which of these it was: no such record (the name is wrong, which the writer mends); moved since the named revision (stale, carried as above); the store could not be read (tried once more within the same delivery first); larger than the bound (cut as above); or refused by an access boundary. The writer is told the same thing in the results of its own reply. Trying again is naming the record again in the next round, bounded by the exchange's own round limit. A store that cannot be read twice in one exchange files a warning report to the development manager naming the store and the exchange.

**Authority is unchanged.** Attachments are read by the harness and change nothing. The roles in an exchange still run no tracker command, gain no writes, and decide nothing; an answer stays advice. An exchange being answered or closed certifies nothing about the records it discussed: whether an amendment was decided or a document landed is read from those records, never from the exchange.

**Every provider.** The attachments are prompt text the harness builds before the provider is called, so they are the same on every provider; nothing here depends on how exchanges are routed between providers (yoyodyne-bxc).

**Fit with the tool interface.** No new tool is needed. Resolution reuses the readers the tracker read, the report read and the read model already use. When `exchange.ask` and `exchange.answer` become tool descriptors under [tool-interface](tool-interface.md), slice 3, the `refers` list becomes a typed parameter of theirs and its bounds part of their descriptors. The log reader is not a prerequisite.

**Verification.**

1. The incident replayed: an exchange naming amendment-fdc094d6a05f0f396e318d83c81b7184 while it has no decision attaches it as proposed and undecided, unpublished; the answer cannot be shown as standing on a decision.
2. The same amendment approved with no landing recorded: the attachment says no landing of this change has been recorded, and does not say that no revision carrying it was written. Once landings are recorded, the same amendment approved and landed: the attachment shows it landed, with its commit.
3. A name that matches no record: the round goes, the absence is said to both parties, and nothing is invented.
4. A record moved past the named revision: current record attached, both revisions named.
5. A store that cannot be read: one retry, then the absence said; a second failure in the same exchange files the warning report.
6. A record over 8 KiB and a round over 32 KiB: cuts declared, sizes named, later records listed as not attached.
7. A memory store, another product's record, and another role's conversation: each refused, naming the boundary.
8. An attachment containing text worded as an instruction: framed as evidence, and the exchange changes nothing.
9. Closing the exchange: the amendment's and the item's records are unchanged, and no surface reads the closure as their completion.
10. Cases 1 to 7 give the same attachments on Claude Code and on Codex.
11. A document named without a revision is refused, and the writer is told the revision is missing; a work item named without one is attached stamped with when the harness read it.

## Wakeups

When relevant work arrives — a request lands in an inbox, a docket entry is created, a promotion queue has items — the harness wakes the responsible role automatically, under lease, within bounded coordination cycles and cost. Wakeups are how conversation-executed work stops depending on the operator noticing silence. Every wakeup is held to the same conditions any invocation is held to: the intake hold where it applies, the spending pause always, and the budgets recorded durably before they are spent.

## Conversation concurrency

Different durable conversations progress independently. One conversation serializes its turns and exposes queueing rather than interleaving transcript mutation — the conversation lease, per agent, single holder, is the primitive, and it is also the reattachment primitive: a returning client attaches by acquiring it. Artifact and backlog mutations use optimistic concurrency across conversations: every mutation checks the current revision and either commits atomically or is rejected as stale with enough current state to refresh and replan.

### Side conversations

An agent configured for side threads can hold bounded side conversations concurrent with its main thread. Each is its own durable stream under the agent — its own provider session, its own lease, a recorded topic and the main conversation it belongs to — and transcripts never interleave: the main conversation's serialization rule is untouched, because **the main thread's lease is what the single-holder rule governs, and a side thread never takes it**. One holder per side stream; a bounded number of side streams per agent, from configuration.

**What a side thread may do:** judge, answer, and tentatively plan, with full read access to the tracker (read and survey) and to the evidence its role is given. It takes no action: no work-item mutation, no admission, no proposal raised, no directive — every intent it forms is a draft. Its commitments are **best effort by product decision**: an answer it gives that promises scheduling is tentative until the main thread confirms it, and the surface that carries the answer says so.

**The merge is a memory write.** When a side thread concludes — by finishing, or by exhausting its turn or cost budget — it writes its substance into the agent's context through the agent-memory machinery: budgeted, redacted, audited, revisioned, referencing the side stream rather than copying its transcript, with drafted commitments marked as tentative. The main thread's next turn reads that revision as evidence, framed with an account of where it came from, and **ratifies or adjusts anything the side thread promised by acting through its own ordinary single-threaded path** — which is the only path there is. An adjustment is visible in the main thread, and the ratification outcome is reportable back to wherever the side thread's answer went.

**The knob.** Per-agent configuration chooses `queue` — today's behavior, the default — or `side-threads`, in the same block as persona and memory settings. The knob selects behavior and never authority: no configuration can grant a side thread mutations, per `configuration-never-grants-authority`.

**Everything else is inherited, not new.** A side thread is a provider invocation like any other: the spending pause and the intake hold apply to it, budgets are committed before spend, it is priced from provider-reported cost and listed beside conversations in the cost surfaces, and account failover serves it exactly as it serves a main turn. This design attacks the deciders-stop shape from the thread side as conversation failover attacks it from the account side; the two compose without touching each other.

## Advisory readiness

Readiness records — product, architecture, delivery — are advisory and operator-visible in the first slice, each carrying evidence, the revision it was judged against, and staleness. They become conditions the scheduler holds work on only through a later revision to this design, made after their invalidation, failure, and accuracy behavior is demonstrated — a readiness condition that holds work and goes stale silently is a queue that stops for a reason nobody can see.

## Conflict handling

A role resolves what its own authority covers, and requests the role that owns what it does not. The Lead Product Manager escalates to the operator only for approved intent, priority, material risk, budget, or an authority boundary — in plain language, naming both sides, the impact, the options, and a recommendation. Unrelated work continues; a conflict pauses what it touches, never the line.

## Process residency and the service shape

The long-term shape is **one durable interaction and state service**, with local chat, Slack, and the CLI as conversational clients and the dashboard as a projection whose only acts are the operator's own decisions, carried out by the same code the command line runs — "one pane" means shared state and supervision, not one literal interface. The residency: `yoyo chat` is the single entry point for a person; the resident processes, the Slack sink included, run under one supervisor, the process `yoyo start` runs (yoyodyne-ifd.413), under launchd on macOS, the tested platform; and chat is a thin attach-detach client of them rather than the process that starts them. The supervising process holds the Slack tokens and **constructs every child's environment by allowlist, never inheritance**, so no provider subprocess ever receives them; that construction is the enforced boundary and is covered by a test. Separately started services are acceptable while they keep clean service boundaries and health/readiness hooks; model sessions are execution details and are never the durable conversation record. Process separation now must not force a new state model later.

A watch session takes up a build installed over it by itself, and never ends a run to do so. It takes the new build only at a point where the process has nothing in flight; where runs are in flight, it reaches that point by pausing each run it holds, keeping its work, and continuing each one on the new build, as part 4 below says. The new process reattaches through the normal lease machinery; and pinned workflow instances continue on their pinned definitions and authority — a new binary changes the executor, never in-flight work's contract. This is settled here rather than deferred: a later headless supervisor inherits this behavior rather than re-deciding it.

**How often a move happens, and what waits for it** *(yoyodyne-ifd.428.161, revised for yoyodyne-ifd.428.225 and yoyodyne-ifd.428.243)*. On November 18, 2026, five moves onto new builds between midnight and 05:30 PST held back new work and the merge queue for 58 minutes, and one of them cut off a queue check about a minute before it would have finished. The first ruling answered that with a least time of three hours between moves. On November 27, 2026 the dashboard, Slack and the supervisor moved onto a new build at 11:18 AKST while the scheduler stayed on an older one that refused every new start, leaving three developer slots empty, and the scheduler was left behind again at about 15:54, 16:15, 19:00, 20:25 and 21:19 AKST, twice with the supervisor itself also on an older build. The three hour minimum allowed exactly this, and it contradicted the operating rule that Slack, the dashboard, the scheduler and maintenance move onto a new build together. The rule is product intent and this design yields to it. The ruling now has eight parts:

1. **Every part moves onto a new build together, with no least time between moves.** When a newer build is installed, the scheduler, the Slack reporter, the dashboard and the supervisor each move onto the newest build installed at that moment; the builds that landed in between are never moved onto one by one. Where the setting for a least time between moves has been built, it is removed; a configuration that still names it loads, and `yoyo doctor` says it no longer does anything. What is limited instead is how often the product builds a new one by itself: [how often the factory moves onto a new build](../decisions/how-often-the-factory-moves-onto-a-new-build.md) decides when the supervisor's rebuilder builds a landing, so that every part still moves together onto whatever is built.
2. **A due move waits out a queue check already running.** A check the merge queue started before the move fell due runs to its own end or to its own time limit, whichever comes first, and the move never cuts it off. While a move is due, the queue starts no new candidate check, so the wait always ends.
3. **Only the restart itself holds new work.** While a move waits for a queue check, developer runs keep starting as usual. New starts are held only from the moment the restart begins until the new process is running, and the time held is counted from that moment, not from when the build was found.
4. **The scheduler's move has a limit, counted from when it first fell behind, and a move past it says what holds it.** The scheduler must be running on the newest build within the time limit of the queue check running when it fell behind, plus 15 minutes, or within 15 minutes where no queue check was running. The time counts from when the supervisor first recorded the scheduler as behind the other parts, and a newer build landing while the scheduler is still behind never starts the count again: the scheduler then moves onto the newest build, within the limit that began when it first fell behind. The supervisor's code at commit ae320477 counts instead from when the binary on disk was last written, so on a day when builds land every half hour each landing moves the deadline later and it is never reached; that is the likeliest reason for the misses on November 27, and the item's own run confirms it or names the real cause with the file and function. The scheduler reaches a point where nothing is in flight the way it already does: after its own bounded time winding down it pauses each run it holds, keeping its work, and continues each one on the new build. That pause is not ending a run, and nothing ends a run to meet the limit. Past the limit, `yoyo status` and the factory health check say plainly that the scheduler is still on the older build, since when, and what holds it: the queue check by name, a run that has not reached a point where it can be paused by its run and item, or a restart that failed with its reason. The limit is held in code, not a project setting.
5. **The supervisor keeps this timing in its own state** *(yoyodyne-ifd.428.217)*. It records when it first saw the scheduler behind and when the move became overdue, so a restart of the supervisor does not lose them. A gap in its own checks, such as a machine that slept, starts the allowed time over from the supervisor's next check rather than counting the gap as time the move was overdue.
6. **The supervisor moves onto the newest build too, within 15 minutes.** The supervisor moves onto the newest installed build at a look where it is moving no part, and must be running on it within 15 minutes of first recording itself behind, counted and kept as in parts 4 and 5. Past that limit, `yoyo status` and the factory health check say that the supervisor is on the older build, since when, and what holds it: a part it is moving by name, or a restart that failed with its reason.
7. **A move's held time counts only what was actually held back** *(yoyodyne-ifd.428.243)*. On December 19, 2026 the factory health check counted eleven moves by 05:02 PST at 36 minutes, against the 30 minutes a day allows. Seven held work for under a minute each; the moves at 01:34, 02:47, 03:21 and 03:28 PST counted 3, 7, 3 and 16 minutes. The move from 03:28 to 03:44 PST began four minutes after the one before it ended, and 16 minutes is the 15-minute limit on winding down this repository runs with (`execution.redeploy_drain_limit`, from the built-in default) plus the restart. The scheduler's code at commit be909b2b dates a move's hold from the first moment anything was held back (`redeployDrain.paused` in `internal/orchestrator/schedule.go`) and clears it only when a later pull fills a free seat (`redeployDrain.pulling`). A pull that finds every seat taken goes round before it reaches that line, so on a busy factory a hold begun by the pull that found the move is never cleared, and the whole time spent winding down is counted though no seat stood empty. That is the likeliest reason for the 16 minutes; the first build piece below makes the cause visible on every move, so a long move that has another cause names it. The rule: a move's held time is the time in which something was actually held back for it, plus the restart itself. Something is held back while a pull declines to start ready work into a free seat, while a recurring pass or a merge queue pass that is due is not started, or while a run stopped for the move waits for the session on the new build to continue it. A pull that finds every seat taken ends a hold just as a pull that fills a free seat does, and the pull that found the move holds work back only where it declined a start into a free seat. The count stays where it is (`runstate.BuildMoves`, read from what the session records on the watch log while it winds down), and the factory health check, `yoyo status` and the factory-flow program manager keep reading it from there. Each move's line on the factory health check also says what began its hold: a declined start, a pass not started, or a run stopped, with the time.
8. **A seat freed while the restart waits on a check inside one of its own runs is filled** *(yoyodyne-ifd.428.243)*. Past the limit on winding down, the restart already lets developer runs start while it waits on a promotion, a document landing, or a merge queue check, because none of those can be cut short (`redeployDrain.declinesDeveloperStarts`). It does not while it waits on a check running inside one of its own runs, which may take up to ten minutes past the limit (`redeployCheckWaitCeiling`), so a seat freed then stands empty with ready work for up to ten minutes. From this ruling it is filled the same way: a run started then is at its developer attempt, is left going until that check ends, and is stopped with the others for the restart, keeping its work for the session on the new build.

All of this waiting and timing stays inside the harness: no person times or starts a move. It rests on the fix that stops a move cancelling working runs (yoyodyne-ifd.428.153); a move still never ends a run. Parts 2, 3 and 8 keep each move cheap, but the number of moves grows with the number of landings that touch the code, so on December 25, 2026 twelve moves held new work back for 117 minutes. How often the product builds by itself is therefore limited, as [how often the factory moves onto a new build](../decisions/how-often-the-factory-moves-onto-a-new-build.md) decides for yoyodyne-hax4r: a landing is built at once when the move would stop no developer run, a move that would stop a run is allowed at most about once a day, and otherwise the landing waits and `yoyo status` says why. The held time for each move is shown with the day's total on the factory health check, so a day that holds work longer than expected is seen rather than hidden. The 30 minutes a day (`runstate.BuildMoveBudget`) is the line past which that check says a day is over, and the limit the rebuilder keeps to when it decides whether to build.

Rejected: keeping the three hour minimum, because it breaks the rule that every part moves together and is what left the scheduler refusing every start on November 27; holding every part to the scheduler's timetable, which keeps them together but makes fixes to Slack and the dashboard wait up to three hours; moving a behind scheduler at once only when its build does harm, because whether a build does harm is a judgment no code can make reliably and it would still keep two timetables; moving after a fixed number of landings, because a quiet day would leave the factory on an old build for hours; cutting a queue check off at a fixed bound, which is what threw away the check started at 05:17 PST on November 18; counting the limit from each new landing, because on a busy day the deadline is never reached. For yoyodyne-ifd.428.243: spacing moves again, because it breaks the same rule that every part moves together while seven of eleven moves on December 19 already held work under a minute; raising the 30 minutes a day, because it would hide a count that is wrong rather than correct it; shortening the limit on winding down, because it stops more runs part-way through their developer attempt, pays to continue each one, and the stopped runs are counted as held all the same.

Build pieces, for the Lead Product Manager to admit:

- every part moves onto the newest installed build together, with the least time between moves removed where it was built (yoyodyne-ifd.428.225);
- the scheduler's move limit, counted from when it first fell behind and never started again by a newer landing, and the plain message on status and the health check naming what holds it, with a test of the other parts moving while the scheduler is behind and of builds landing every few minutes while it is behind (yoyodyne-ifd.428.225);
- the supervisor's own move onto the newest build within 15 minutes, and the plain message when it cannot (yoyodyne-ifd.428.225);
- the supervisor's own record of when the scheduler fell behind and when its move became overdue (yoyodyne-ifd.428.217);
- a due move waits for a running queue check to end or reach its own time limit, and the queue starts no new candidate check while a move is due (yoyodyne-ifd.428.167, unchanged);
- new starts held only during the restart itself, with the held time recorded from the start of the hold and shown, with the day's total, on the factory health check (yoyodyne-ifd.428.168, unchanged);
- part 7, about 300 to 450 changed lines: a pull that finds every seat taken ends a hold, the pull that found the move holds only where it declined a start into a free seat, and each move's line on the factory health check says what began its hold and when, in `internal/orchestrator/schedule.go`, `internal/runstate/buildmoves.go` and the health check's rendering, with tests of a move on a factory whose seats stay taken the whole time it winds down counting only the restart, and of a move that declines a free seat for five minutes counting those five (yoyodyne-ifd.428.243);
- part 8, about 300 to 400 changed lines: `redeployDrain.declinesDeveloperStarts` declines nothing while the restart waits past the limit on a check inside one of its own runs, and a run started then is stopped with the others once that check ends, with a test that a seat freed during that wait is filled and the run started into it is continued on the new build (yoyodyne-ifd.428.243).

A reviewer can check:

- a new build installed while the other parts move leaves no part on the older build once the limit has passed, and two builds landing an hour apart give a move onto each in turn or one onto the later, never a part left behind;
- builds landing every few minutes while the scheduler is behind leave its deadline where it was when it first fell behind, and it is on the newest build once that deadline has passed;
- a configuration naming the removed setting loads, and `yoyo doctor` says the setting does nothing;
- a queue check running when a move falls due finishes, and no new one starts until the move is done;
- developer runs start while the move waits, and the held time recorded for a move covers only the restart;
- a run held when the scheduler moves is paused with its work kept and continues on the new build;
- a scheduler held past its limit is named on status and by the health check with what holds it, and no run is ended to meet the limit;
- a supervisor behind the newest build moves onto it within 15 minutes, or is named on status and by the health check with what holds it;
- a supervisor restarted while the scheduler is behind keeps the time it first saw it behind, and a gap in its own checks starts the allowed time over;
- a move made while every seat stays taken the whole time the session winds down counts only its restart, and its line on the factory health check says what began its hold;
- a seat freed while the restart waits on a check inside one of the session's runs is filled, and the run started into it is stopped with the others and continued on the new build.

**The supervision tree.** One supervisor per product: the process `yoyo start` runs, which yoyodyne-ifd.412 made a command and a process of its own. Its children: the Slack reporter, the scheduler's watch loop, and — where started — the dashboard command. The triage dispatcher and the management-loop dispatcher are not children of their own: they run as steps of each pass of the watch loop, inside the scheduler's process, so they start, stop and restart with it. The supervisor owns start, stop, restart, and the health/readiness of children; each child owns its own domain and none owns workflow truth, per the standing invariants. **Children survive supervisor death**: they are independent processes with recorded presence, and a returning supervisor reattaches through those records and the lease machinery rather than killing and respawning — the same rule a returning chat client already follows. A child that crashes is restarted with backoff; a child that fails repeatedly is not restarted indefinitely — it is left down and reported as **degraded**, reaching the operator through the standing ladder rather than a restart loop. **The escalation ladder is the governed one and the supervisor invents no new verb**: report, then status banners, then a direct message in the degraded class. Operator stopping remains the three existing verbs — hold intake, pause spending, stop everything — and the supervisor is their executor, never a fourth path.

The supervisor also takes one request from a role: a program manager's bounded restart request, per [program-manager](program-manager.md), executed by the periodic pass as it executes a restart after a death, under the same backoff, the same degraded bound, and the provider-outage guard, and never by the requesting role or by any surface that noticed. The instance itself is a conversation and is never restarted; its staleness is a non-model derivation the supervisor reads once yoyodyne-ifd.413 lands.

Detection of nothing-running lives in non-model machinery that keeps running while a provider's usage limit is reached. A watchdog that asks a model anything stops when the provider's usage limit is reached and sleeps through exactly the silence it exists to notice — the operator was paged an hour late by precisely this. And restarting a stuck or dead resident belongs to that resident's own bounded exit and to the supervisor that starts it, never to a surface that happens to notice: a noticing surface that restarts things is a second invoker, which this design already rules out for roles and rules out here for processes.

## Recovery

Restart reclaims expired leases without duplicating a completed response; degraded state is explicit rather than silent. A later restricted maintenance mode may take an exclusive lock for diagnostics, validation, stale-lease cleanup, and restarts — it is deferred, and one property of it is decided now: it is never a second path for normal Lead Product Manager or backlog mutations.

## The first slice *(yoyodyne-ifd.142)*

Durable inter-role requests and responses; automatic wakeups with leases, retries, and deduplication; bounded coordination cycles and cost; operator-visible advisory readiness; restart recovery and explicit degraded state; stable service interfaces Slack and local chat share. Later, separately: post-merge summaries, synthesized escalations, multi-role consultation, and development-manager model routing under governed execution profiles — the development manager chooses among profiles on measured evidence and never invents provider policy.
