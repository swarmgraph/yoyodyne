package chat

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/humangate"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/toolcatalog"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

const (
	readsOnly     = "it reads, and hands nothing over"
	changesItem   = "it changes the item's own record, and nobody is given work by it"
	ordersQueue   = "it says what is pulled or looked at next, and hands nothing over"
	withTheItem   = "the item it leaves is pulled like any other, which is the handoff of the work itself"
	endsIt        = "it ends the matter or leaves it as it is, and nobody gets work from it"
	answersAsking = "it answers what was put to the role, and the one who asked reads the answer"
)

// decisionHandoffs is every decision the development manager's conversation
// accepts.
var decisionHandoffs = map[string]crossing.Member{
	"repair":                   crossing.By(handoffs.RepairDecided),
	"rerun":                    crossing.By(handoffs.RerunDecided),
	"start":                    crossing.By(handoffs.StartDecided),
	"rearm":                    crossing.By(handoffs.MergeAskedAgain),
	"escalate":                 crossing.By(handoffs.StopNeedsPerson, handoffs.IntentQuestioned, handoffs.DesignQuestioned),
	decisionRepairFromFeedback: crossing.By(handoffs.FeedbackRepairDecided),
	decisionGiveBackClaim:      crossing.By(handoffs.ClaimGivenBack),
	decisionRetryDocument:      crossing.By(handoffs.DocumentRetried),
	"rescope":                  crossing.Nothing(withTheItem),
	"retire-raise":             crossing.Nothing(withTheItem),
	decisionRetireDocument:     crossing.Nothing(endsIt),
	"retire-kept-change":       crossing.Nothing(endsIt),
	"wait":                     crossing.Nothing(endsIt),
	"stop":                     crossing.Nothing(endsIt),
	"proceed":                  crossing.Nothing(endsIt),
	"cause-cleared":            crossing.Nothing(endsIt),
	decisionCross:              crossing.Nothing(endsIt),
	decisionLeaveClaimSpent:    crossing.Nothing(endsIt),
	decisionRetryCleanup:       crossing.Nothing("the harness tries its own clean-up again"),
	decisionStopCleanup:        crossing.Nothing(endsIt),
}

// actHandoffs is every act on the tracker a role may ask for.
var actHandoffs = map[string]crossing.Member{
	actionCreate: crossing.By(handoffs.WorkToBuild, handoffs.LaneWorkToBuild, handoffs.LaneWorkToApprove, handoffs.WorkCarriedByRole,
		handoffs.LaneWorkCarriedByRole, handoffs.StepForPerson, handoffs.LaneStepForPerson),
	actionLabel:        crossing.By(handoffs.ItemNeedsDesign, handoffs.LaneItemNeedsDesign),
	actionUpdate:       crossing.By(handoffs.AnsweredByUpdate),
	actionUnpark:       crossing.By(handoffs.AnsweredByRelease),
	actionGrant:        crossing.By(handoffs.AnsweredByGrant),
	actionInFlight:     crossing.By(handoffs.NoLongerWanted),
	actionHandle:       crossing.By(handoffs.ReportNeedsPerson, handoffs.AddressedReportNeedsPerson),
	actionBrake:        crossing.By(handoffs.IntakeQuestioned),
	actionHeldDocument: crossing.By(handoffs.HeldDocumentDecided),
	actionTeamConflict: crossing.By(handoffs.TeamConflictDecided),
	actionFinished:     crossing.By(handoffs.WorkFinished),
	actionTriage: crossing.By(handoffs.RepairDecided, handoffs.RerunDecided, handoffs.StartDecided, handoffs.ClaimGivenBack, handoffs.MergeAskedAgain,
		handoffs.FeedbackRepairDecided, handoffs.DocumentRetried, handoffs.StopNeedsPerson, handoffs.IntentQuestioned, handoffs.DesignQuestioned),

	actionRead:           crossing.Nothing(readsOnly),
	actionSurvey:         crossing.Nothing(readsOnly),
	actionAttribute:      crossing.Nothing(changesItem),
	actionServes:         crossing.Nothing(changesItem),
	actionReparent:       crossing.Nothing(changesItem),
	actionLink:           crossing.Nothing(changesItem),
	actionUnlink:         crossing.Nothing(changesItem),
	actionRepair:         crossing.Nothing(changesItem),
	actionAgree:          crossing.Nothing(changesItem),
	actionOperatorRaised: crossing.Nothing(changesItem),
	actionObserved:       crossing.Nothing(changesItem),
	actionReprioritize:   crossing.Nothing(ordersQueue),
	actionPark:           crossing.Nothing(ordersQueue),
	actionPlace:          crossing.Nothing(ordersQueue),
	actionUnplace:        crossing.Nothing(ordersQueue),
	actionPutFirst:       crossing.Nothing(ordersQueue),
	actionDropFirst:      crossing.Nothing(ordersQueue),
	actionQueue:          crossing.Nothing("it lets the merge queue go on past an entry, and nobody is handed the entry"),
	actionClose:          crossing.Nothing(endsIt),
	actionRetire:         crossing.Nothing(endsIt),
	actionKeepVersion:    crossing.Nothing(endsIt),
	actionWithdraw:       crossing.Nothing(endsIt),
	actionDirective:      crossing.Nothing(endsIt),
	actionAmendment:      crossing.Nothing(answersAsking),
	actionIntakeTest:     crossing.Nothing(answersAsking),
	actionIntakeAnswer:   crossing.Nothing("the harness starts or ends the message by it, and the work it starts is handed over as any a rule admits"),
	actionSendBack:       crossing.Nothing("it gives an item back to the role that already carries it"),
}

func TestEveryDecisionAndActAConversationTakesIsNamed(t *testing.T) {
	t.Parallel()
	for _, problem := range crossing.MemberProblems(triageDecisions, decisionHandoffs) {
		t.Errorf("the development manager's decisions: %s", problem)
	}
	for _, problem := range crossing.MemberProblems(trackerActionNames, actHandoffs) {
		t.Errorf("the acts on the tracker: %s", problem)
	}
}

// The act an entry names is one the conversation checks a permission for, so a
// reader of the list can ask the same tables who may take it, and it is named
// for that act above.
func TestEveryActAnEntryNamesIsOneTheConversationTakes(t *testing.T) {
	t.Parallel()
	blocks := map[string]bool{}
	registry, err := toolcatalog.Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range registry.Names() {
		if declared, ok := registry.Lookup(name); ok && declared.Tool != nil {
			blocks[declared.Tool.Block] = true
		}
	}
	scoped := map[handoffs.Scope]func(string) bool{
		handoffs.InLane:    func(act string) bool { _, ok := laneCapabilities[act]; return ok },
		handoffs.Addressed: func(act string) bool { _, ok := addressedCapabilities[act]; return ok },
	}
	for _, entry := range handoffs.All() {
		act, decision := string(entry.Gives.Act), entry.Gives.Decision
		if act == "" {
			continue
		}
		if strings.HasPrefix(act, "yoyodyne-") {
			if !blocks[act] {
				t.Errorf("%q names block %q, which no conversation takes", entry.ID, act)
			}
			continue
		}
		if trackerCapabilities[act] == capability.Capability("") || !slices.Contains(actHandoffs[act].Entries, entry.ID) {
			t.Errorf("%q names act %q, which is not one that hands this over", entry.ID, act)
		}
		if holds, ok := scoped[entry.Gives.Scope]; ok && !holds(act) {
			t.Errorf("%q names act %q %s, and no permission is for that", entry.ID, act, entry.Gives.Scope)
		}
		if act == actionTriage && !slices.Contains(decisionHandoffs[decision].Entries, entry.ID) {
			t.Errorf("%q names decision %q, which is not one that hands this over", entry.ID, decision)
		}
	}
}

// blockGives is the giver of work handed over in a reply's own block.
func blockGives(fence string) handoffs.Giver {
	return handoffs.Giver{Act: handoffs.Act(strings.TrimPrefix(fence, "```"))}
}

// documentGives is the giver of a document the conversation wrote, whose
// documents it writes being read from who holds the session.
func documentGives(session *Session) handoffs.Giver {
	gives := blockGives(artifact.WriteFence)
	gives.Scope = handoffs.DesignDocuments
	if session.state.Role == domain.RoleProductManager {
		gives.Scope = handoffs.ProductDocuments
	}
	return gives
}

// actionGives is the giver of the reply's first action, which has to have been
// carried out: the act, its decision where the act takes one that the list
// tells apart, and how the role holds it.
func actionGives(t *testing.T, reply Reply, role domain.AgentRole) handoffs.Giver {
	t.Helper()
	if len(reply.Actions) == 0 || !reply.Actions[0].Applied {
		t.Fatalf("actions = %#v, want the first carried out", reply.Actions)
	}
	action := reply.Actions[0].Action
	gives := handoffs.Giver{Act: handoffs.Act(action.Action)}
	if action.Action == actionTriage || action.Action == actionBrake {
		gives.Decision = action.Decision
	}
	authority, known := AuthorityFor(role)
	switch {
	case !known:
		t.Fatalf("the %s holds no conversation", role)
	case authority.LaneScoped(action.Action):
		gives.Scope = handoffs.InLane
	case authority.AddressedOnly(action.Action):
		gives.Scope = handoffs.Addressed
	}
	return gives
}

// itemGoesTo is who takes an item the tracker was given, from the executor it
// was created with.
func itemGoesTo(executor domain.WorkItemExecutor) handoffs.Party {
	if executor.DeveloperRun() {
		return handoffs.Role(domain.RoleDeveloper)
	}
	return handoffs.Of(ownership.Resolve(ownership.KindCarriedItem, ownership.Record{Role: executor.Role()}).Owner)
}

// labelledFor is who an open item waits with once these labels are on it.
func labelledFor(labels []string) handoffs.Party {
	return handoffs.Of(ownership.Resolve(ownership.KindHeldWork, ownership.Record{NeedsDesign: slices.Contains(labels, domain.NeedsDesignLabel)}).Owner)
}

// movedBy is who a waiting entry is for: its owner, or the operator where the
// owner needs the operator's hand.
func movedBy(entry readmodel.Attention) handoffs.Party {
	if entry.Ownership.Hand != nil {
		return handoffs.Operator
	}
	return handoffs.Of(entry.Mover)
}

// waitsWith reads the records a turn left, as every surface reads them, and is
// who the one entry of a kind waits with.
func waitsWith(t *testing.T, sources readmodel.Sources, kind readmodel.AttentionKind) handoffs.Party {
	t.Helper()
	standing := readmodel.ReadStanding(context.Background(), sources)
	entries := slices.Clone(standing.NeedsHuman)
	for _, problem := range standing.Problems {
		entries = append(entries, problem.Entry)
	}
	for _, entry := range entries {
		if entry.Kind == kind {
			return movedBy(entry)
		}
	}
	t.Fatalf("nothing of kind %q waits: %#v", kind, entries)
	return ""
}

// A design waits for the operator's approval where a person approves designs.
func TestADesignIsHandedToTheOperatorToApprove(t *testing.T) {
	t.Parallel()
	options, _ := documentOptions(t, &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1",
		FinalText: documentReply("create", "lending", "design", "docs/designs", "# Lending\\n\\n## Decision\\n\\nA loan is a fortnight.")}}})
	options.Role, options.Agent = domain.RoleArchitect, string(domain.RoleArchitect)
	session := openTestSession(t, options)
	if reply := said(t, session, "Write the design up."); len(reply.Writes) != 1 {
		t.Fatalf("writes = %#v, want one", reply.Writes)
	}
	listed := waitsWith(t, readmodel.Sources{Conversations: options.Store.(readmodel.Conversations)}, readmodel.AttentionDocumentApproval)
	crossing.Crossed(t, handoffs.DesignToApprove, documentGives(session), listed, options.Role)
}

func TestTheOperatorsWordsReachTheLeadProductManager(t *testing.T) {
	t.Parallel()
	provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "I will propose it."}}}
	said(t, openTestSession(t, testOptions(t, provider)), "I want loans to end in ten days.")
	if len(provider.requests) != 1 || !strings.Contains(provider.requests[0].Prompt, "I want loans to end in ten days.") {
		t.Fatalf("requests = %#v, want the operator's words in one", provider.requests)
	}
	crossing.Crossed(t, handoffs.OperatorStates, handoffs.By(handoffs.Operator), handoffs.Role(provider.requests[0].Role))
}

// Who carries an item is read from the item itself, and so is a step in it that
// only a person can take, whoever admits it.
func TestAnItemNamesWhoCarriesItAndWhatWaitsForAPerson(t *testing.T) {
	t.Parallel()
	admit := func(extra, description string) string {
		return trackerReply("Admitting it.", `{"action":"create","kind":"feature","title":"Promote the brief","description":"`+description+`","goal":"`+recordedGoal+`"`+extra+`,"reason":"it serves the goal"}`)
	}
	carried, step := `,"executor":"conversation:architect"`, `Move it over.\n\nhuman-gate: new-token -- only they can make the token`
	person := func(created beads.NewWorkItem) handoffs.Party {
		if !humangate.Read(created.Description).Holds() {
			t.Fatalf("description = %q, want a step that waits for a person", created.Description)
		}
		return handoffs.Of(ownership.Resolve(ownership.KindHumanGate, ownership.Record{}).Owner)
	}

	tracker := &fakeTracker{}
	options := testOptions(t, &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: admit("", "Do it.")}, {SessionID: "session-1", FinalText: "Done."}, {SessionID: "session-1", FinalText: admit("", step)}, {SessionID: "session-1", FinalText: "Done."}}})
	options.Tracker, options.Goals, options.Admission = tracker, recordedGoals(recordedGoal), automatic
	session := openTestSession(t, options)
	reply := said(t, session, "admit it")
	crossing.Crossed(t, handoffs.WorkToBuild, actionGives(t, reply, options.Role), itemGoesTo(tracker.created[0].Executor))
	reply = said(t, session, "and the step")
	crossing.Crossed(t, handoffs.StepForPerson, actionGives(t, reply, options.Role), person(tracker.created[1]))

	tracker = &fakeTracker{}
	session = laneSession(t, tracker, automatic, admit(carried, "Do it."), "Done.", admit("", step), "Done.")
	reply = said(t, session, "admit it")
	crossing.Crossed(t, handoffs.LaneWorkCarriedByRole, actionGives(t, reply, domain.RoleProgramManager), itemGoesTo(tracker.created[0].Executor), domain.RoleArchitect)
	reply = said(t, session, "and the step")
	crossing.Crossed(t, handoffs.LaneStepForPerson, actionGives(t, reply, domain.RoleProgramManager), person(tracker.created[1]))
}

func TestAProgramManagerPutsAnItemInItsLaneToTheArchitect(t *testing.T) {
	t.Parallel()
	tracker := &fakeTracker{items: map[string]beads.WorkItem{"yoyodyne-1": {ID: "yoyodyne-1", Title: "Lend", Status: "open", Labels: []string{testLane}}}}
	reply := said(t, laneSession(t, tracker, automatic,
		trackerReply("Holding it.", `{"action":"label","id":"yoyodyne-1","add":"needs-design","reason":"how long is a loan?"}`), "Held."), "it needs a design")
	gave := actionGives(t, reply, domain.RoleProgramManager)
	crossing.Crossed(t, handoffs.LaneItemNeedsDesign, gave, labelledFor(tracker.updates[0].change.AddLabels))
}

func TestWhatAProgramManagerReportsReachesItsReaders(t *testing.T) {
	t.Parallel()
	const addressed = "report-00000000000000000000000000000041"
	reports := &fakeReports{}
	asked := collectedReport(addressed, report.SeverityWarning, "the hook has to be added by hand", 1)
	asked.For = domain.RoleProgramManager
	seedReports(t, reports, asked)
	options := testOptions(t, &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Only a person can add that.",
			`{"action":"handle","report":"`+addressed+`","needs":"operator","operator_reason":"protected-file","reason":"add the PreToolUse hook to .claude/settings.json; the harness may not write that file"}`)},
		{SessionID: "session-1", FinalText: reportReply("The pass is done.", `{"severity":"note","message":"Two items were admitted, and the move of a third is asked for."}`)},
	}})
	options.Role, options.Agent, options.Lane, options.Reports, options.Tracker = domain.RoleProgramManager, "reliability-pm", testLane, reports, &fakeTracker{}
	writeRepositoryFile(t, options.Repository, ".claude/settings.json")
	reply := said(t, openTestSession(t, options), "deal with what is addressed to you")
	crossing.Crossed(t, handoffs.AddressedReportNeedsPerson, actionGives(t, reply, options.Role), waitsWith(t, readmodel.Sources{Reports: reports}, readmodel.AttentionOperatorAction))

	pile, _ := reports.List()
	filed := pile[len(pile)-1]
	gave := blockGives(report.Fence)
	gave.Only = filed.Role
	crossing.Crossed(t, handoffs.PassReported, gave, waitsWith(t, readmodel.Sources{Reports: reports}, readmodel.AttentionReports))
}

func TestALaneReportHandsWhatOnlyAPersonCanMoveToTheOperator(t *testing.T) {
	t.Parallel()
	store := newChatLaneReportStore(t)
	session, _, _ := programManagerSession(t, store, "A pass.\n\n"+laneReportBlock(`{"blocked_on_a_human":[{"item":"yoyodyne-ifd.9","what":"renew the forge token","reason":"credential","credential":{"needs":"secret","what":"the forge token"},"cites":"report-7","since":"2026-10-12T16:40:00Z"}],"summary":"s","remaining":[],"blockers":[]}`))
	session.ForPass("factory-watch#3")
	said(t, session, "How does the lane stand?")
	current, found, err := store.Current("factory")
	if err != nil || !found || len(current.Report.BlockedOnAHuman) != 1 {
		t.Fatalf("lane report = %#v, %v, %v, want one thing that waits for a person", current, found, err)
	}
	answer := ownership.Resolve(ownership.KindLaneHumanBlock, ownership.Record{Reason: current.Report.BlockedOnAHuman[0].Reason})
	crossing.Crossed(t, handoffs.LaneBlockedOnPerson, blockGives(laneReportFence), handoffs.Of(answer.Owner))
}

func TestAProposedChangeReachesTheRoleThatOwnsTheDocument(t *testing.T) {
	t.Parallel()
	session, _, _ := scripted(t, proposes("Lend for ten days.", "A fortnight is long."))
	said(t, session, "make a loan ten days")
	crossing.Crossed(t, handoffs.ConversationProposesAmendment, blockGives(amendment.Fence),
		waitsWith(t, readmodel.Sources{Amendments: session.options.Amendments.(*fakeAmendmentLog)}, readmodel.AttentionAmendment), domain.RoleArchitect)

	session, _, _ = scripted(t, strings.Replace(proposes("Lend for ten days.", "A fortnight is long."), "lending-design", "lending", 1))
	session.options.Role, session.state.Role = domain.RoleProgramManager, domain.RoleProgramManager
	said(t, session, "make a loan ten days")
	crossing.Crossed(t, handoffs.ConversationProposesIntent, blockGives(amendment.Fence),
		waitsWith(t, readmodel.Sources{Amendments: session.options.Amendments.(*fakeAmendmentLog)}, readmodel.AttentionAmendment), domain.RoleProductManager)
}

func TestAnEscalatedBrakeDecisionReachesWhoeverTheRegistryNames(t *testing.T) {
	t.Parallel()
	at := fixedClock{}.Now().Add(-5 * time.Minute)
	intake := &fakeIntake{held: true, heldAt: at, heldBy: runstate.IntakeHolderBrake, reason: "3 runs blocked in a row",
		brake: &runstate.IntakeBrake{Blocked: []runstate.BrakeBlockedRun{{RunID: stoppedRun, WorkItemID: "yoyodyne-1", Reason: "the checks failed"}}, CooldownEndsAt: at.Add(time.Hour)}}
	options := triageOptions(t, &fakeTracker{items: map[string]beads.WorkItem{}}, nil, trackerReply("I cannot tell.",
		`{"action":"brake","decision":"escalate","reason":"the three stops have nothing in common that I can read"}`))
	options.Reports, options.Intake = &fakeReports{}, intake
	gave := actionGives(t, triageSend(t, options), domain.RoleDevelopmentManager)
	crossing.Crossed(t, handoffs.IntakeQuestioned, gave, waitsWith(t, readmodel.Sources{IntakeHolds: intake}, readmodel.AttentionHold))
}

// runInFlight is one run going, and the decisions docketed about it.
type runInFlight struct{ docketed []InFlightDecision }

func (r *runInFlight) InFlightRun(context.Context, string) (string, bool, error) {
	return stoppedRun, true, nil
}

func (r *runInFlight) Docket(_ context.Context, decision InFlightDecision) (bool, error) {
	r.docketed = append(r.docketed, decision)
	return true, nil
}

func TestWorkNoLongerWantedGoesToTheDevelopmentManager(t *testing.T) {
	t.Parallel()
	options := testOptions(t, &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("It is not wanted any more.", `{"action":"inflight","id":"yoyodyne-1","decision":"retired","reason":"the page it changes is going away"}`)},
		{SessionID: "session-1", FinalText: "Said."},
	}})
	inFlight := &runInFlight{}
	options.Tracker = &fakeTracker{items: map[string]beads.WorkItem{"yoyodyne-1": {ID: "yoyodyne-1", Title: "Lend", Status: "in_progress"}}}
	options.InFlight = inFlight
	gave := actionGives(t, said(t, openTestSession(t, options), "stop that one"), options.Role)
	if len(inFlight.docketed) != 1 || inFlight.docketed[0].RunID != stoppedRun {
		t.Fatalf("docketed = %#v, want the decision about the run that is going", inFlight.docketed)
	}
	crossing.Crossed(t, handoffs.NoLongerWanted, gave, handoffs.Of(ownership.Resolve(ownership.KindProductDecision, ownership.Record{}).Owner))
}

// putTo is who a waiting proposal or document asks, and it has to be waiting in
// the conversation: a proposal is approved by the operator and by nobody else.
func putTo(t *testing.T, session *Session, id string) ownership.Mover {
	t.Helper()
	for _, waiting := range session.Proposals() {
		if waiting.ID == id {
			return ownership.MoverOperator
		}
	}
	t.Fatalf("%s is not waiting for the operator", id)
	return ""
}
