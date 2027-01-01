# internal/chat — code map

Read this before paging through `chat.go` (about 6,900 lines) or `tracker.go`
(about 2,800). It names symbols, not line numbers; find them with
`rg -n 'func \(s \*Session\) takeTurn' internal/chat`.

## What the package does

It runs a conversation between a person (or a recurring pass) and one
management role: the Lead Product Manager, the development manager, the
architect, a program manager. A conversation is not a run: no worktree, no
checks, no reviewer. It shares the backend boundary, the event stream and a
durable record (`runstate.Conversation`, through the `Store` interface), so a
later process continues where the last one stopped.

One message from the person becomes one or more provider turns. The role's
answer is split into prose and typed blocks (tracker actions, proposals,
concerns, document writes, memory writes, research and repository reads,
reports, an ask to another role). The harness checks each block against the
role's authority, carries out what is allowed, and feeds the results back to
the role in a follow-up turn until the role stops asking.

The same `Session.Send` serves an interactive console (`yoyo chat`), a single
message from the command line, and every recurring role pass
(`roleConversation.Wake` in `internal/cli/recurring.go`).

## Map of chat.go, in file order

1. **Package comment and imports.**
2. **Interfaces a session is built from.** `Backend`, `Store`, `Hold` (this
   process's claim on the conversation), `Tracker`.
3. **`Options`** — everything one conversation is opened with: `Role`,
   `Backend`, `Store`, `Hold`, `Tracker`, `Documents`, `Memories`, `Reports`,
   `UsageLimits`, `ProviderOutages`, `Model`, `Effort`, the failover fields,
   `Persona`, `Remit`, `Lane`, `Timeout`, `SessionBudgetBytes`,
   `PassContextBytes`, `Fresh`.
4. **`Session`** — one open conversation: `options`, `state` (the durable
   record), `pass` (set by `ForPass` for a recurring pass), pending
   proposals, concerns, writes, carried results, spend, effort evidence.
   Also `proposalRecord`, `concernRecord`, and `activeRun` (a run started
   with `/work` from the console).
5. **`Evidence`, `Reply`** — what a turn reports back. `Reply.AdmittedWork`.
6. **Opening and the hold.** `Open`, `adopt`, `reload`, `releaseHold`,
   `retakeHold`, `Resumed`, `TurnCostUSD`, `Evidence`, `requestedModel`,
   `servedByAlternate`.
7. **`Send`** — one message, start to finish (see below). `send` and its
   steps: `openMessage` (records a person's message first, through
   `recordAhead` in `messagerecord.go`), `resetMessageAccounts`, `statePictureAge`,
   `messageRounds` (what a message keeps across rounds) and `messageSpent`,
   `nextRound`, `settleTurn`, `closeMessage`; then one round's steps,
   `replyRound`, `carryOutRound`, `judgeReply`, `judgeTrackerBlock`,
   `refuseRoundWrites`, `recordRoundConcerns`, `recordRoundProposals`,
   `recordRoundWrites`, `performRoundTrackerActions`, `gatherRoundEvidence`,
   `performRoundRunTools`, `recordRoundEvaluation`, `performRoundMemories`,
   `recordRoundRequests`, `handBackOrCarry`, `continueMessage`.
   `continueAfterResults`, `closingTurnNotice`, `noteToolLimit`,
   `recordMessageStopped`.
8. **`takeTurn`** — one provider invocation with its waits, failover,
   compaction and recording (see below). Its steps: `conversationTurn` (what
   they share), `assembleTurnPrompt`, `recordTurnOpening`,
   `compactionWithSave`, `buildTurnRequest`, `invokeTurn`,
   `rebuildAfterWait`, `keepFailureOutput`, `settleInvocation`,
   `recordServedTurn`, `settleDelivered`. `recordOperatorMessage` (marks a
   message typed at the console prompt), `typedMessages` (reads those back
   from the event log for up to recall at the prompt), `messagePayload`.
9. **Splitting a reply.** `parsedReply`, `splitReply`, `collectReply`,
   `appendProblem`, `appendProse`, `carryResults`.
10. **Proposals and concerns.** `Proposals`, `Concerns`, `Answer`,
    `recordConcerns`, `Approve`, `createFromProposal`, `Reject`,
    `recordProposals`, `proposalGate`, `admit`, `admissible`, `admitOne`,
    `emit` (appends a harness event to the log).
11. **The console loop.** `Converse` → `converse` (one line in, one answer
    out; lines starting with `/` go to `command` in `steer.go`), `speak`
    (Esc or Ctrl-C stops the turn, which it records and reports as
    `ErrTurnStopped`; on a console that is a `console.Waiting` the keys are
    read by the prompt kept open beside the turn, and anywhere else by
    `WatchForStop`), `speakUntil` (calls `Send` with progress on screen; on a
    `console.Waiting` it runs `Send` on a goroutine of its own and keeps the
    prompt open beside it in `composeDuringTurn`, where a sent message waits
    and a command runs at once through `commandDuringTurn` unless
    `waitsForTurn` in `steer.go` says why it waits; `turncommand.go` carries
    it out on a copy of the conversation, and `speak` writes what it kept
    once the turn ends), `nextMessage` (a waiting message before the
    prompt), `reportSpend`, `awaitOperator`
    (puts the conversation down at the prompt), `takeConversationBack`,
    `AwaitConversation`, `ask`, `choose`, `await`.
12. **Printing what a turn did.** `reportTrackerActions`, `reportResearch`,
    `reportRepositoryReads`, `reportPicture`, `reportEvaluation`,
    `reportAdmitted`. Each is written through `harnessBlock`
    (`shorten.go`), which on a terminal shows a long block shortened and
    keeps it whole for Ctrl-O (`showShortened`, called from `await` and
    `composeDuringTurn` on `console.ErrExpand`).
13. **Deciding in the console.** `raise` / `answerTo` (concerns), `decide`
    (one proposal per question, through `askone.go`), `undecidedCards`,
    `applyDecisions`, `decideOne`.
14. **Deciding from one message.** `Decided`, `Decide`, `answerFromMessage`,
    `refuseUnnamed`, `pendingCards`.
15. **The prompt and the record.** `turnPrompt` (product context on the
    first turn only; harness notices and carried results every turn),
    `renderNotices`, `notice`, `record` (saves the conversation),
    `undecidedProposals`, `unansweredConcerns`.
16. **`Options` helpers.** `providers`, `endpoint`, `validate`, `identity`,
    `sleep`, `askRounds`, `refreshAfterLandings`, `timeout`, `stopGrace`.
17. **Role contracts.** `relevantGoalsClause`, `productManagerContract`
    (long Go string constants).
18. **Effort evidence.** `invocationEffort`, `lastEffort`,
    `lastReportedEffort`, `lastEffortWasReported`.

## Questions developer runs keep asking

### Where is the turn loop?
`Session.Send`, whose body is `send`. It validates the message, records a
person's at once unless the caller already has with `RecordMessage`, and offers
waiting documents (`openMessage`), measures the picture
(`measurePicture`, `freshness.go`, which also gathers the picture a first turn
or a recurring turn's fresh session carries, through `openingBriefing`, and
re-reads rather than hands a recurring turn's fresh session a re-read an
earlier turn left waiting; a
rebuild gathers its own the same way, in `workingBriefing`), readies and holds the architect's clean
checkout for the whole message (`holdReadCheckout`, `readcheckout.go`; nil for
every other role), builds the prompt with `turnPrompt`, then
loops: `takeTurn`, then `settleTurn`, then `carryOutRound`, which runs one
round's steps in order and returns the next round's prompt, or nil when the
message is finished; `closeMessage` ends it. Per-message counters live on
`messageRounds`, per-round state on `replyRound`. Inside a round:
`judgeReply` (`splitReply` → `collectReply` → `judgeTrackerBlock` →
`authorize` in `role.go` → `settleRefusedBlocks` →
`refuseUnreportedEscalations`) → `refuseRoundWrites`
(`refuseWrites`, `document.go`) → `recordRoundConcerns` (`verifyConcernGoals` /
`verifyConcernItems` → `recordConcerns`) →
`recordRoundProposals` (`verifyProposalGoals` / `verifyProposalConditions` /
`verifyProposalReferences` → `recordProposals` → `admit`) →
`recordRoundWrites` (`recordWrites`) → `performRoundTrackerActions`
(`performTrackerActions`, `tracker.go`, at most `maxTrackerRounds`) →
`gatherRoundEvidence`:
`performResearch` → `performRepositoryReads` → `performRepositoryAsk`
(`repositoryask.go`: one question for the reading helper, a session the
harness runs on the lightest model through this conversation's meter) →
`performLogReads` →
`performMCPCalls` (`mcp.go`: MCP calls through `internal/mcpcall`, each
recorded as `tool.requested` then `tool.performed` or `tool.refused`) →
`performRoundRunTools`: `performRunReads` / `performHealthReads` (`tool.go`,
`runinspect.go`, `health.go`) → `performRecoveries` → `performReadModelAsk` →
`recordRoundEvaluation` (`recordEvaluation`) → `performRoundMemories`
(`performMemoryWrites` and `performMemoryLoads`) → `recordRoundRequests`:
`writeLaneReport` → `performRestartRequest` →
`performLandedDefect` (`landeddefect.go`: the development manager's record of
a defect after landing on a run of the cheaper-model trial) →
`performConfigWrite` (`configwrite.go`: the development manager's request to
set one key of the project's configuration, checked by `config.WriteRoleKey`
through `Options.ConfigurationWrites` and handed back within the message) →
`performStopCauses` → `performPassRequest` → `proposeAmendments` → `performObserved`, each result
put beside what the round hands back or written down for the next turn by
`handBackOrCarry` → `continueMessage`, which hands a refused question back or
asks another role with `conductAsk` (`exchange.go`) and decides the next
round. A call the turn made to a tool named after one
of the harness's blocks is handed back ahead of the rest (`blockcalls.go`: the
turn's tool-use observer is wrapped to keep such calls, the next turn's reply
settles whether the block was resent, and `Send` settles whatever the message
leaves unsettled). A call whose block never arrived as text is kept on the
record (`unsentcalls.go`: `keepUnsentCall`, `runstate.UnsentBlockCall`), shown
at the start of every later turn by `renderUnsentBlockCalls`, settled by a
reply writing it (`settleWrittenUnsent`, right after `splitReply`) or by a
`drop-unsent` tracker action (`dropUnsent`), which `authorize` allows any role
whose turns hand calls back. Whatever came back is carried into the next
turn's prompt; the loop ends when a round asks for nothing more, or when
`budget.Decide` (`internal/budget`) refuses the next turn. `takeTurn` requires
the `budget.Permission` that decision grants. Each tool's round counter reports
its limit to the decision through `noteToolLimit`, after which one closing turn
is allowed; a stop is recorded by `recordMessageStopped` as `message.stopped`
and on `Reply.Stopped`.

### What does one provider turn do?
`takeTurn`, whose steps share a `conversationTurn`: asks `attemptPermitted`
(`hold.go`), which reads the operator's
pause and asks `budget.Permission.Attempt`; `assembleTurnPrompt` builds the
system prompt with `SystemPrompt` + `WithRemit` (`role.go`) and the user
prompt with `renderMemories`; `recordTurnOpening` records the
message where nothing recorded it ahead of the turn, and asks `compactionWithSave`, which checks `compactionDue` and, if
due and the role keeps memory, runs `saveBeforeCompaction` and builds the
prompt again after it; `takeTurn` then runs `compact` (`compact.go`) where
one is due and records
what of its memory the turn was given (`recordMemoryBriefing`);
`buildTurnRequest` builds the
`backend.RunRequest` (`resumableSession`, `invocationEffort`,
`options.timeout`) and picks the provider through `failoverPolicy` /
`meteredFailover` (`usagelimit.go`) and `rebuildForOwnEndpoint`
(`rebuild.go`). `requestBounded` (`requestsize.go`) measures the selected
endpoint's actual prompt, shortens replayed history to leave a margin below its
input limit, then fits the briefing (`fitBriefing`, over
`contextbundle.FitProductContext`, whose `GiveWayOrder` is the order sections
give way), refuses with `TurnTooLarge` where what never gives way is too large,
and retries a size refusal once, including the memory-save turn. It asks
`attemptPermitted` again immediately before each provider invocation, so the
first attempt, a fallback, a reissue after a wait and the size retry each stop
on a pause placed after the turn began; failover returns an attempt refused
that way (`modelfailover.ErrNotStarted`) without recording a substitution. The
reading helper's call asks the same way (`usageLimitNoting`,
`repositoryask.go`).
Capacity waits retain the effective prompt and spent size retry; an intervening
turn rebuilds from the latest record with the reduced history allowance
(`rebuildAfterWait`, which asks `compactionWithSave` again).
A failed reconstruction returns its error and keeps the event position after
any recorded session replacement. `invokeTurn` invokes in a loop that
handles other refusals (below); then `keepFailureOutput` keeps the end of what
a failed invocation printed, `settleInvocation` records what the ending says
about the provider and returns the error a turn not served ends with,
`recordServedTurn` moves the record to the endpoint that served it (with
`measureSession`), and `settleDelivered` clears what the turn delivered and
calls `record`.

### What happens when the provider refuses for a usage limit or outage?
Inside `invokeTurn`'s loop: `noteUsageLimit` then `waitOutUsageLimit`
(`usagelimit.go`), or `noteProviderOutage` then `waitOutProviderOutage`
(`providerwait.go`). Both wait through `waitForProvider`, which calls
`releaseHold` before sleeping and `retakeHold` + `reload` after, so another
process (a recurring pass, the console) can use the conversation during the
wait. `Options.waitsOutUsageLimits` decides whether to wait at all;
`UsageLimitPause` bounds it. A turn on another model or account goes through
`rebuildForAlternate` / `replaceSession` (`rebuild.go`).

### What happens when a recurring pass finds the conversation in use?
The hold is taken when the pass opens the session (`roleConversation.opener`
in `internal/cli/recurring.go`). If another process holds it,
`runstate.ErrConversationHeld` comes back, and `Trigger.run` in
`internal/orchestrator/recurring.go` records a miss
(`runstate.MissConversationHeld`) instead of a failure. A recurring pass is
marked with `ForPass` (`lanereport.go`); `readMessage` uses `s.pass` to
pick the message size limit.

### How does a pass that forgot its closing report get asked again?
`roleConversation.Wake` in `internal/cli/recurring.go`: if the reply has no
report block it sends `sweep.ReportRequest()`, once in every turn that leaves
the report out (`ReportRetried`); the request is not counted as one of the
pass's turns. If the block was refused, it sends
`sweep.CorrectionRequest(reason)`, once a pass (`CorrectRefused` /
`RefusalCorrected`). When a pass goes on without a report, and when it ends, is
`Trigger.run`'s to decide (`internal/orchestrator/recurring.go`). Repeated pass failures are written into the next pass's
message by `Trigger.PassFailures`; who they go to is
`ownership.ResolvePassFailureForRole`, and the end of what a failed turn
printed is `Session.FailureOutput`.

### What does a recurring turn start from?
`passcontext.go`. `ForPass` arms it; `Send` calls `startFreshPass` for the
message's first round, which sets the conversation's session aside on the
record and sets `freshPass`, so `resumableSession` and `alternateSession`
offer nothing and no rebuild replays history. `turnPrompt` carries the
briefing and `renderPassStart` (the previous turn's account); `briefingFirst`
puts the briefing ahead of the memories. `takeTurn` leaves the documents other
than product intent out (`contextbundle.PassContext`), moves the briefing's
unchanging opening (`contextbundle.SplitUnchanging`) out of the message to the
end of the instructions block, where every round of the pass sends it
(`withPassBriefing`), except a round resuming a session that keeps its
instructions, as Codex's does (`passInstructionsFor`, called from
`requestBounded`), and the next pass's new session reads it from the
provider's cache, marks the briefing's second part, which then opens the
message, for the provider to cache as a block of its own on the round that
starts the session (`withPassMessageCache`, also called from `requestBounded`,
which sets `backend.RunRequest.CachedPromptBytes`), records each part's digest and the first part that differs
from the previous pass (`PassStartParts` on the record), holds the start to
its bound with `boundPassStart` before anything is recorded, and
records the provider's compactions with `recordProviderCompactions`.
`closeMessage` keeps the account with `carryPassForward`. `EndPass` (called by
`roleConversation.Wake`) puts the conversation's session back, and `Open`
does the same for a pass whose process died. A pass an event of a named epic started is armed with `ForEventPass`
instead, which sets `eventPass`: `boundPassStart` keeps
`contextbundle.EventPassContext` (no work items, docket or shipped
documentation), and `turnPrompt` leaves out the pile of reports, the proposals
waiting on the role and its handed-over reports.

### Where are compaction and memory?
`compact.go`: `compactionDue`, `saveBeforeCompaction` (one turn for the
role to save memories first, built by `memorySaveRequest` and
`compactionSavePrompt`), `compact`, `measureSession`, `sessionBudget`.
A session is compacted when it is unmeasured, over its budget, or owes a
refresh larger than a rebuild's picture (`compactionPictureMoved`, set by
`refreshPrompt` in `refresh.go`). After a turn succeeds, `deliveredPicture`
(`refresh.go`) says what is kept as the picture the agent last received and in
which form: the picture a rebuild carried, in the rebuilt form, or the whole
picture; a recurring pass keeps nothing.
`memory.go`: `extractMemoryBlock` (the writes and, apart from them, the
memories a block asks to load; `extractMemoryWrites`, which the save turn reads,
keeps only the writes), `performMemoryWrites`,
`performMemoryLoads` (a load hands a memory's full text back in the same
message, bounded by `MaxMemoryLoadsPerBlock`, `maxMemoryLoadRounds` and
`maxMemoryLoadRoundBytes`, each recorded as a `memory.loaded` event, rendered by
`renderMemoryLoads` and reported by `reportMemoryLoads`),
`applyMemoryWrite`, `renderMemories` (with `memoryFullness`, how full the
memory is and the warning from `memoryWarnPercent`; `memoryBriefingFor`, which
chooses the list and the memories given in full, matching subjects against the
turn's message with `messageNames`; and `recordMemoryBriefing`, the turn's
`memory.briefed` event), `renderMemoryResults` and
`carryMemoryResults` (a note refused for want of room handed back whole),
`keepsMemory`.

### How is a document write proposed, refused, approved?
`document.go`. A reply's writes are checked by `refuseWrites`, where
`checkDocument` holds each body to the coined-words and link rules
(`internal/documentcheck`) after the filing checks, except that a link
leading nowhere does not refuse a document held for sending: it is kept in
`heldLinks` and said with the answer to its write (`heldLinksSaid`); a refusal is
rendered by `renderDocumentRefusal` and handed back to the role with
`carryResults` in `refuseRoundWrites`. `refuseUnnamedMarks` refuses a revision of the
product's intent marked consistent whose reason opens with no work item, where
that is all that keeps it from being the Lead Product Manager's
(`artifact.Store.UnnamedConsistentMark`). Accepted writes become `PendingWrite` through
`recordWrites`, each answered to the role as it is recorded.
While epic mode is on, `refuseWrites` first refuses a write inside no open
epic (`refuseOutsideEpics` in `epicdocuments.go`, over
`maystart.Scope.Inside`), before any check, listing the epics and members the
role can name, except the document a person's own command asked for and a
revision that only adds links owed to its children (`addsOnlyChildLinks` in
`childlinks.go`); a write inside only through the code it covers keeps the
members it matched as `Covering`, which its handoff carries to the start
decision. `renderEpicModeLine` opens each turn of a role that writes
documents with the open epics, and `tieWrites` ties a confirmed document kept
waiting for the epics to the member it serves.
`waitingdocuments.go` holds the rules on waiting documents: one waiting
revision per document and at most eight waiting documents per role, a
document written while all eight are taken being kept until one is settled
rather than refused (`refuseWriteCount`, `keptForRoom` and `letInForRoom` in
`sendinghold.go`, and a document past what the saved record holds is handed
back to its writer by `handBackPastRecordBounds` in `document.go` rather than
left out unseen); which documents take a place is `runstate.CountWaiting`
over the marks each offer for publication sets (`InMergeQueue`, `OnEpicMode`
in `PublishDocuments`), read through `waitingCount` and `roomFor`, with
`readMergeQueue` reading the merge queue again before a count or a list
(`placeRevision` decides whether a new revision replaces an unstarted one,
waits behind a running one, or follows one a run handed back; `takePlace`
carries that out, reading each run through the publisher's
`DocumentStanding`; across conversations, `holdBehindPublishingCopy` in
`documentpublication.go` keeps a revision unconfirmed while any run of its
document is still going or waiting in a merge queue), the block's `withdraw`, `tie` and `list` requests
(`answerDocumentRequests`, `withdrawWrites`, `tieWrites`, `renderWaitingDocuments`), and
`answerUnanswered`, which reports a write never answered as a harness defect. `documentpublication.go` confirms automatic-policy writes
(`confirmDocument`, which holds a waiting document to the same checks again
with `checkBeforeConfirming`, leaving out a held document's links,
since it may have been written by a build without the check, holds the
confirmed candidate to the document tree check with `checkTreeBeforeConfirming`
in `document.go`, and returns a
refused one to its owner with no run, hands back the same way a saved write
`unnamedConsistentMark` finds short of its directing item, and with `tellMarkOverruled` tells the
owner once why a write it marked consistent with intent still waits for the
operator), saves the complete
candidate, and calls the ordinary delivery pipeline before any prompt, under
the message's cancellation but not its deadline (`withoutDeadline`). Its
`PublishDocuments` also resumes saved handoffs and carries failures to the owner,
with three returns allowed per document per conversation, after which
`documentreturns.go` holds the next revision for the development manager and
carries out her `held_document` decision; only a run that
judged the document counts as one, a run that judged nothing is retried by the
publisher, and `resumeStoppedDocuments` puts back a document an older build
stopped over such runs. It confirms nothing
where the publisher cannot integrate automatically, puts a saved handoff the
publisher refuses outright back to the operator, keeps one whose run could
not start for the next message, and tells the role once of one waiting for a
developer slot, which the scheduler starts as a slot frees
(`internal/orchestrator/scheduledocuments.go`); none of these stops the
operator's message. A watching session also runs `PublishDocuments` with no
turn, for a conversation holding a write that is not yet confirmed, at most
every five minutes (`internal/orchestrator/documentoffers.go`), so a write
something held back is sent once nothing does, without its writer's next
message. A document carrying a hold
on sending (`sendinghold.go`) is kept ready to send, not put to the operator,
and checked at each `PublishDocuments` until the work item the hold names
closes (`liftedHold`); its links are then checked against the target branch's
commit, which the publisher names (`checkHeldLinks`, over
`DocumentTargetCommit` and `documentcheck.CheckLinksAtCommit`; a document
whose item's landing no copy of the target branch holds yet stays held), and
one still leading nowhere hands it back with no run (`returnHeldLinks`); a document's `answers` are noted with its text as it is
written (`noteAnsweredItems`), and `HeldDocuments` is what a recurring pass's
record reads to say an item is held for sending. Other policies retain
the person's decision with `ApproveWrite`, `DeclineWrite`,
`DecideWrites` or, in the console, `decideWrites`; a decision taken on the
dashboard goes through `DecideShownWrite`, which refuses it unless the
conversation and the digest of the text shown (`ShownWrite`,
`runstate.PendingWrite.ShownDigest`) still match the write waiting. `artifactFiling` says
which homes the role may write.

Last of its checks, `refuseWrites` holds a revision to its account of what it
affects (`accountForImpact` in `documentimpact.go`): `artifact.Store.WriteEdits`
says which agreed passages it changes in more than wording,
`readmodel.AffectedByRevision` what depends on each, `Options.OverlappedWork`
the admitted work it overlaps, and `artifact.Impact.AnswerProblems` what the
account leaves out. The accounts of the proposed changes it carries are joined
first (`Impact.Carry`). A revision whose account asks a question is never
confirmed by `PrepareConfirmation`, and `DeclineWrite` hands the operator's
answer back to its role whole.

### What may a role do, and where is that enforced?
`role.go`: `Authority`, `AuthorityFor`, `buildAuthorities` (from
`internal/rolecapability`), `Session.authorize`, `SystemPrompt`.
Per-action checks: `TrackerAction.Validate` and `applyTrackerAction` /
`carryOutTrackerAction` (`tracker.go`); lanes in `lane.go`
(`refuseOutsideLane`); asks to other roles in `exchange.go`
(`refuseUnauthorizedAsk`, and `refuseOperatorAskStep` for the step an ask
naming the operator asks of him); development manager decisions in `triage.go`
(`carryOutTriage`) and `triagestop.go`.

### Which model, effort and account does a turn use?
`Options.Model`, `Options.Effort`, `Options.AccountAlias`; the request gets
`invocationEffort`. What was actually served is read back by `Evidence`,
`lastEffort`, `servedByAlternate`. Failover: `failoverPolicy`,
`meteredFailover`, `servingEndpoint`, `alternateSession`; when it moves a turn
(capacity, a pinned version the provider has not got, or a configured
provider's executable that cannot run) is `internal/modelfailover`.

### Where do tracker results reach the role's next turn?
`carryResults` stores them on the record (`PendingTrackerResults`) so a
later process can deliver them; `turnPrompt` includes them; `settleDelivered`
(in `takeTurn`) removes them from the record once a turn has delivered them.
Kept block calls (`UnsentBlockCalls`) are rendered just before them, and leave
the record only when written or dropped (`unsentcalls.go`).

### How does the operator's answer to a concern reach the role?
`Answer` carries it the same way, with `carryResults`: the concern whole
(subject, goal, detail, question, every option) and the option chosen or the
operator's own words, from `answeredBriefing` (`concern.go`). Where the concern
is missing a part, or would not fit, `unpairedBriefing` says the answer could
not be paired with its concern instead. The dashboard's answer comes in by
`AnswerShownConcern` (`answer.go`), which checks the question is the one shown
and then goes the way `answerFromMessage` goes.

### How are a work item's full text and its runs shown to a role?
`readActionTarget` and `renderWorkItemEvidence` (`tracker.go`);
`inherited.go` adds the block the item is under through a waiting parent, and
`itemruns.go` the runs made for the item, and `roundholds.go` the reading of
what holds each item, made once for a round of tracker actions.

### How does a survey of a long queue reach every item?
`survey.go`: `Session.survey` lists the open queue from `"offset"` a page at a
time (`renderOpenQueuePage`, `renderSurveyPage`), ending each page that stops
early with the survey action that reads on. With `"text"` it searches the open,
in-progress and blocked work and the work closed in the last 30 days for items whose title or
description contains every word (`surveySearch`, `renderSurveySearch`). What
every role is told about both is `surveyClause`, carried in `itemReadClause`.

## Sibling files

| File | What it holds |
|---|---|
| `tracker.go` | `TrackerAction`, `extractTrackerBlock` and `decodeTrackerBlock` (each action decoded and checked on its own; only an unreadable, oversized, empty or over-long block is refused whole), `performTrackerActions` (a refused action gets an outcome in its place, `TrackerOutcome.Refused`, recorded as `tracker.action.refused`), `applyTrackerAction`, `carryOutTrackerAction`, `TrackerOutcome`, `renderTrackerResults` (`refusedLine`), refused-block hand-back (`recordRefusedTrackerBlock`) |
| `survey.go` | the survey action: paging by `"offset"`, searching by `"text"`, `surveyClause` |
| `role.go` | role authority, `SystemPrompt`, `WithRemit` |
| `document.go`, `documentpublication.go`, `documentlanded.go` | document writes, policy confirmation, durable publication and returns to the owner; documents found landed by another route, `/landed`, `/drop` |
| `documentreturns.go` | a revision held after three returned runs, and the development manager's `held_document` action that releases or declines it; `keepReturnedRun` keeps each run counted toward the stop with what it said (`runstate.ReturnedRun`), and `returnedRuns` carries them on the next revision; `renderHeldForDecision` puts the list her pass is given (`readmodel.RenderHeldDocuments`) in front of every ordinary turn of her conversation that carries no whole picture, or says plainly that the list could not be read (`Options.HeldConversations`) |
| `helddecisions.go` | a `held_document` decision made while the writer's conversation is mid-turn: kept in a file of the decider's own, `<agent>.held-decisions` beside her conversation record and never on the record itself (`runstate.KeptDocumentDecision`, `ConversationStore.SaveKeptDecisions`, `keepHeldDocumentDecision`), taken up by the writer at the start of `PublishDocuments` (`settleKeptDecisions`, `adoptKeptDecisions`), and reported back to the decider and dropped once the writer's record answers it (`reportKeptDecisions`) |
| `waitingdocuments.go` | one waiting revision per document, eight waiting documents per role, replacing, withdrawing and listing a role's own, and answering every write; `keepWritesPerMessage`, which refuses a write past `Options.WritesPerMessage` (one, for the architect's document upkeep conversation, `internal/cli/docupkeep.go`), and `Turns` / `WrittenAfter`, which say what one message wrote |
| `epicdocuments.go` | documents while epic mode is on: the refusal of a write inside no open epic, the line naming the open epics, and `tie` |
| `childlinks.go` | the links from a parent document down to its children as a role writes one of them: `linksSaid`, what the answer to a write says of each child it does not link to and of a parent that does not link to it, read from the target branch's tree (`Options.DocumentTree`, `readTargetTree`) with the written text in place; and `addsOnlyChildLinks`, the revision epic mode lets through because all it does is add links an open follow-up of the role's asks for (`Options.FollowUps`), kept as `ForChildLinks` on the write and its handoff |
| `epicchecks.go` | what each check of the whole epic found and the commit it read, given after a read of an epic the operator named (`renderEpicChecks`, read through `Options.EpicChecks`) |
| `epictie.go` | a close naming `delivered_by`: `closeDeliveredBy` checks the named item's own landed change (`Options.ItemLandings`), writes the tie through `Options.EpicTies`, then closes the member, or records the tie alone on a member already closed |
| `epicnofile.go` | a close with `changes_no_file`: `closeChangesNoFile` checks that a role's conversation carries the item and that role recorded it finished (`Options.FinishedWork`), closes it, and records through `Options.EpicNoFile` that this closing was of work that changes no file, or makes the record alone on an item already closed as done |
| `contradictions.go` | the line at the top of every turn counting the documents found contradicting another document (`renderContradictionLine`, read through `Options.DocumentContradictions`) |
| `editsettling.go` | what a role says became of its edits to agreed passages: the work items an outcome names, a settle joined to a revision already waiting (`joinSettles`), and the line in every turn naming the open edits of the role's own documents (`renderOpenEdits`) |
| `passageserving.go` | the agreed passages work serves: `passages` on a creation and the `serves` action (`servedPassages`, `recordServedPassages`), with `ended` on `serves` for the ones an item no longer serves (`endedPassages`), a passage named as served refused while a change to the passage asks a question the operator has not answered (`unansweredQuestion`), and an outcome naming an item that serves other passages of the document (`servesOtherPassages`); the lines themselves are `internal/goal/passages.go` |
| `epicanswer.go` | whether an item counts as an epic: `epic` on a creation and on `serves` (carried out by `recordServedPassages`), and the refusal of a program manager's creation that gives it (`epicAnswerRefusal`) |
| `documentsbuilt.go` | the documents work builds: `builds` on a creation and on `serves`, and `builds_ended` on `serves` (`builtDocuments`, `endedBuilds`, carried out by `recordServedPassages`), the refusal of a creation whose text names a document not wholly built and gives no `builds` (`unansweredBuild`), and the refusal of text holding a line only the harness writes (`writtenLineProblem`); the lines are `internal/goal/builds.go`, and the list of items nobody asked is `internal/readmodel/unansweredbuilds.go` |
| `documentimpact.go` | the account a revision carries of what it affects, checked last of all as a role writes it (`accountForImpact`), starting from the accounts of the proposed changes it carries (`carriedAccounts`) |
| `sendinghold.go` | a hold on sending one document, lifted when its named work item closes, and its links checked against the target branch then; the notes a document leaves on the items it answers |
| `compact.go`, `memory.go` | session compaction and the role's own memory |
| `passcontext.go` | what a recurring turn starts from: a provider session of its own, the product intent with other documents left out, the briefing's unchanging opening sent after the instructions so the provider's cache serves it, and its second part marked as a cached block of the message, bounded to a third of the window, the previous turn's account carried forward, the conversation's session set aside and put back (`EndPass`), and compactions the provider reports |
| `takeover.go` | what a new conversation took over from the one it replaced: the section its first turn opens with (`renderTakeover`), the lines whoever started it is given (`TookOver`), and names nothing held already has (`unusedID`); what is taken over is `internal/runstate/takeover.go` |
| `messagerecord.go` | recording a person's message ahead of its turn, or one sent from a document's page with its identity (`RecordPageMessage`), saying why it was not answered, and one tried again |
| `usagelimit.go`, `providerwait.go`, `provideroutage.go`, `hold.go` | provider refusals, waits that put the conversation down, the operator hold |
| `moving.go` | a message typed at the console, or sent with `yoyo chat --message`, refused with one line while the state is being moved to the new home (`MovingRefusal`, read through `Options.Moving`); a command refused in `dispatch` unless `carriedOutWhileMoving` names it as one that records nothing; waiting questions, proposals and documents left waiting (`leaveForTheMove`) and put once the move has ended (`putWaiting` in `chat.go`) |
| `readingguard.go` | a turn the adapter did not start because the guard in front of its reads was not in force: the product's one hold and one report, `ErrReadingGuardOff`, and lifting the hold when a turn reading its checkout is served |
| `rebuild.go` | continuing on a provider that never held the session; a rebuild starts from the picture as a recurring turn does, other documents left out and listed (`contextbundle.RebuildContext`), and takes a refresh's changes out of the turn behind it (`withoutCarriedChanges`, `refresh.go`), so the picture is sent once; `fitPicture` and `shortestPicture` shorten a rebuild's picture from that start rather than from the whole picture; a rebuild past `MaxTurnInputBytes` beside the turn is shortened, product intent first and then what was said (`fitRebuild`), and refused with `RebuildTooLarge` only where what never gives way is too large; a turn whose own message carries the whole picture has it shortened the same way before the limit is checked (`fitTurnBriefing`) |
| `turntoolarge.go` | a turn refused as too large to send kept on the conversation's record (`noteTurnTooLarge`, `runstate.TurnTooLarge`) for status to list as stopped, cleared by the next turn served |
| `requestsize.go` | measuring the selected endpoint's input, shortening history and then the briefing before sending, and retrying a size refusal once |
| `steer.go`, `work.go`, `milestone.go` | console slash commands: `/work`, `/stop`, `commandMenu` (the list a slash opens at the prompt, read out of `commandHelp`), surveys (`SurveyWork`), `StartWork`, `StopWork` |
| `turncommand.go` | a command typed while a turn is being answered: carried out at once on a copy of the conversation, what it would write kept and written when the turn ends |
| `triage.go`, `triagestop.go`, `repair.go` | development manager decisions on stopped runs; an escalation no report carries, counting reports filed earlier in the message, is taken out of its round and refused alone as a refused block of kind `escalation`, handed back once in the message and written down for the next turn (`(*Session).refuseUnreportedEscalations`, `unreportedEscalations`) |
| `escalationanswer.go` | the Lead Product Manager's note, update, `unpark` or `grant` on an item handing a stop the development manager escalated to her back to the development manager's list (`returnAnsweredEscalation`, called from `performTrackerActions`, through `Options.EscalationAnswers`) |
| `cleanupdecision.go` | the development manager's `retry-cleanup` and `stop-cleanup` on a clean-up of a finished run the maintenance pass handed her, recorded through `Options.Cleanups` (`runstate.MaintenanceTaskStore`) |
| `proposal.go`, `admission.go`, `resemblance.go`, `condition.go`, `conflictsurface.go`, `concern.go`, `decision.go`, `withdraw.go` | proposals, admission without asking, duplicates, the words a conflict-surface line leaves out, concerns, the grammar a single message decides proposals in |
| `askone.go` | the console's one-at-a-time question about each proposal and document: `readOneAnswer` (approve, decline, ask first, or leave waiting), what deciding it unblocks, the question asked before deciding (`followUp`, taken by `converse` as the next message) and the items put again after the next message (`putAgain`) |
| `amendmentpropose.go` | changes this role proposes to documents other roles own: recorded on the amendment log, joined to its own undecided proposal that already asks for the same, or refused, with what the role is told of each |
| `amendment.go`, `amendmentdecision.go`, `amendmentread.go` | changes other roles proposed to this role's documents, delivered into its turns, the `amendment` tracker action that decides one under the owner's authority, and the `read` action naming an `amendment` that returns one proposal whole, at most 8 KiB, in any turn or pass (both carried out without a tracker, from `applyTrackerAction`) |
| `epicwhy.go` | `epic_why` on a creation or an update, the sentence saying why a piece is inside a named epic: what is refused without it (`missingEpicWhy`, `pieceEdit`), the piece joining in the same act (`letCreatedIn`, `decideEdit`), the list the Lead Product Manager's next turn carries once of what the development manager let in (`renderPiecesLetIn`), and what both roles are told of it (`epicWhyClause`) |
| `epicpiece.go` | the `epic-piece` tracker action, by which the Lead Product Manager or the development manager decides a piece in its epic or out of it (`decideEpicPiece`, through `Options.EpicPieces`; the rules are `epicprogress.Store.DecidePiece`), and what both roles are told of it (`epicPieceClause`) |
| `finished.go` | the `finished` tracker action, by which the architect or the development manager records an item carried in her own conversation as finished (`recordFinished`, through `internal/finishedwork.Record` and `Options.FinishedWork`), and `send-back` on such an item, which closes its follow-up as the Lead Product Manager's with her reason (`sendBackFinishedWork`, asked before the epic send-back in `epicsendback.go`) |
| `raised.go` | the `operator_raised` tracker action: checks the quoted turn is a message the operator sent himself and holds his words, then writes the `raised-by-operator` label and its fixed-form note (`domain.OperatorRaising`) in one write; `raisedOrderRefusal`, which `reprioritize`, `place` and `unplace` ask before moving work ahead of a raised item |
| `origin.go` | reading an admission's origin back out of an older item's notes, for `yoyo goals origins`; the origin an admission records is `creationOrigin` in `admission.go` |
| `report.go`, `reportcoverage.go`, `lanereport.go` | reports roles file and read; program manager lane reports; `ForPass` |
| `observed.go` | the `observed` tracker action, by which the role an `outside` evidence entry names records what it found, resting on a read the harness recorded for it here (`recordObserved`, `recordedRead`, through `Options.EvidenceResults`), and the identifier handed over with each such read (`noteRead`, `readsRecorded`) |
| `documentevidence.go` | what a document write's evidence is checked against beside the document: the declared checks, the tracked files, and the already-true outcomes that left the header (`refuseUnfoundEvidence`, `refuseHeldRemovals`, through `Options.Evidence`) |
| `stopcause.go` | a program manager's post-mortems of stopped runs: counting the stops its pass was handed (`HandStops`) and filing each cause's one report, over `runstate/stopcause.go` |
| `carriedout.go` | what a reply's request blocks had carried out — recovery decisions, configuration, restart and pass requests, landed defects, hand steps, post-mortems, evaluations, outside calls that change something — noted a line each on `Reply.CarriedOut` as each round takes effect, for the pass's record (`runstate.Sweep.Acts`); a new block that acts is noted here |
| `refusedblock.go` | a block other than the tracker's that cannot be read, or whose proposal fails its checks, is refused alone (`parsedReply.Refused`, `settleRefusedBlocks`): audited, recorded as `reply.block.refused`, said on `Reply.RefusedBlocks`, and told to the role with the round's results; a role without authority for the kind is still refused whole (`refusedBlockAuthority`) |
| `exchange.go` | one role asking another (`conductAsk`) |
| `freshness.go`, `refresh.go` | how old the role's picture of the product is, and refreshing it |
| `research.go`, `repository.go` | outside research and repository reads at a commit |
| `readcheckout.go` | the architect's clean checkout of the target branch: `ReadCheckouts` readies and holds it for one message, and `holdReadCheckout` records the commit it stood at (`checkout.held`) or why it could not be readied (`checkout.unavailable`); a turn holding it names it as `ReadCheckout`, so an adapter that can confine reads to it runs the turn there with the reviewer's reads (`backend.ReadsCheckout`); `observeToolUse` collects what each turn read and how much its tool results returned, `recordCheckoutReads` records them (`checkout.read`), `renderReadCheckout` writes the section of each message's prompt naming the checkout, its commit, what she may do there (`backend.GivesCheckoutReads`), and that the repository read block remains for exact evidence, and `sessionMovedDirectory` keeps a session opened in the repository from being resumed in the checkout; the checkout itself is `internal/gitworktree/readcheckout.go` |
| `mcp.go` | MCP calls a role asks for in a `yoyodyne-mcp` block, made through `internal/mcpcall` (`performMCPCalls`), and the MCP section of the instructions of an agent holding tools (`mcpInstructions`, read by `systemPrompt` in `role.go`) |
| `tool.go`, `runinspect.go`, `health.go`, `recover.go` | the audit every tool call passes (`auditTool`); `log.read`; `run.inspect` and `run.verify` over `internal/runinspect`; `health.observe` and `health.follow` over `internal/health`; `run.recover` over `internal/runrecover` (`performRecoveries`) |
| `shorten.go` | showing a long block of the harness's output after an answer as its first lines on a terminal, and in full on Ctrl-O |
| `stream.go`, `activity.go`, `wording.go`, `replycut.go` | showing a reply while it arrives; plain-words findings; cut replies |
| `spend.go` | what a turn spends, attributed, under `Options.SpendPhase` where it is set (document upkeep, for the architect's document upkeep conversation) |

## Tests

`chat_test.go` covers `Send`/`Open`; most topics have their own
`<topic>_test.go` beside the file above. Shared helpers such as
`testOptions` are in the test files; find them with `rg -n 'func testOptions'`.
