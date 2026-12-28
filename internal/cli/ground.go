package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/contextbundle"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runinspect"
	"github.com/mason-bryant/yoyodyne/internal/runrecover"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// maxInteractionsBytes bounds how much of the tracker's own log is read to
// count what has changed. It is generous for a log of work-item changes and
// bounded for the same reason every other read here is: an operator asking how
// fresh a conversation is must get an answer, not a command that reads until it
// runs out of memory.
const maxInteractionsBytes = 16 << 20

// interactionsLog is where the tracker records what has happened to work items.
// It is the tracker's own file rather than something the harness maintains, and
// it is read rather than asked for because the question — how much has moved
// since a moment — is one line count and no process at all.
const interactionsLog = ".beads/interactions.jsonl"

// conversationGround is where a conversation's picture of the product comes
// from, and what that picture is compared against to say how old it is. It is
// the same specifications and the same tracker the conversation opened with,
// reachable again so a running conversation can be brought up to date instead of
// being thrown away and started over.
//
// None of it is reachable by the product manager. Gathering and comparing are
// the harness's own actions on the operator's instruction, exactly like running
// a work item.
type conversationGround struct {
	runner     execution.ProcessRunner
	repository string
	// intentRepository is where the specifications and the role's own documents
	// are read from: the companion intent repository where the project keeps
	// one, and repository otherwise (config.Product.IntentRoot).
	intentRepository string
	specifications   string
	// shippedDocumentation is the operator-facing documentation this project
	// says it ships, from product.shipped_documentation. It comes from the
	// configuration rather than from a set the harness holds, because the
	// harness's own set names this repository's documents and would describe an
	// adopting project with paths that are only coincidentally there.
	shippedDocumentation []string
	// roleDocuments are the directories this role reads beyond the
	// specifications. The product manager has none by design, and every other
	// role is answering for documents it would otherwise have to be told the
	// contents of by the operator.
	roleDocuments []contextbundle.DocumentSet
	// withheld are the rules documents the project's intake queries name, which
	// the message reader reads and no conversation is given.
	withheld []string
	// docket is the work that has stopped moving. It is wired for the
	// development manager alone, because that is the role that decides what
	// becomes of a stoppage, and gathering it is what puts the docket in front of
	// that role without an operator carrying it there. Every other role leaves it
	// nil and gathers no docket at all.
	docket *orchestrator.Docketer
	// docketWindow is where the docket window last stopped, so each picture
	// resumes the walk past what the last one showed. It is wired beside the
	// docket and for the same role; nil starts every window at the oldest
	// stoppage.
	docketWindow docketWindow
	// conversations lists the recorded conversations, for the documents held for
	// the development manager. It is wired beside the docket and for the same role.
	conversations func() ([]runstate.Conversation, error)
	// keptDecisions reads the decisions kept on held documents while their
	// writers were mid-turn, which take those documents off her list.
	keptDecisions func() ([]runstate.KeptDocumentDecision, error)
	gitBinary     string
	clock         execution.Clock
	timeout       time.Duration
	// slowCalls is where the briefing's tracker calls that run out of time are
	// kept, beside every other harness call's (runstate, trackerslowcall.go);
	// nil keeps none.
	slowCalls *runstate.TrackerSlowCallStore
}

func newConversationGround(parts components, role domain.AgentRole) conversationGround {
	return conversationGround{
		runner:               parts.runner,
		repository:           parts.repository,
		intentRepository:     parts.config.Product.IntentRoot(parts.repository),
		specifications:       parts.config.Product.Specifications,
		shippedDocumentation: parts.config.Product.ShippedDocumentation,
		roleDocuments:        roleDocumentSets(role, parts.config.Product),
		withheld:             parts.config.Intake.RulesPaths(),
		docket:               conversationDocket(parts, role),
		docketWindow:         conversationDocketWindow(parts, role),
		conversations:        conversationHeldDocuments(parts, role),
		keptDecisions:        conversationKeptDecisions(parts, role),
		gitBinary:            "git",
		clock:                execution.RealClock{},
		timeout:              chatTrackerTimeout,
		slowCalls:            parts.trackerSlowCalls,
	}
}

// tracker is the briefing's tracker client, which keeps each call that runs
// out of time in the product's record of slow calls.
func (g conversationGround) tracker() beads.Client {
	return withTrackerRecords(chatTracker(g.runner, g.repository), nil, g.slowCalls)
}

// conversationDocket wires the triage docket for the role that decides about
// what it carries, and for no other. A development manager is the only role
// that can act on stopped work, and a docket delivered to a role that cannot is
// a section every conversation pays for and reads past.
func conversationDocket(parts components, role domain.AgentRole) *orchestrator.Docketer {
	if role != domain.RoleDevelopmentManager {
		return nil
	}
	return docketerFrom(parts)
}

// docketWindow is where the development manager's docket window last stopped.
// It is satisfied by runstate.DocketStore.
type docketWindow interface {
	WindowPosition() (triage.WindowPosition, error)
	RecordWindowPosition(triage.WindowPosition) error
}

// conversationDocketWindow wires the docket window's position for the role the
// docket is wired for, and for no other.
func conversationDocketWindow(parts components, role domain.AgentRole) docketWindow {
	if role != domain.RoleDevelopmentManager || parts.docket == nil {
		return nil
	}
	return parts.docket
}

// conversationTriage wires the durable per-item triage budget for the role that
// spends it, and for no other. It is the same record `yoyo status` reports and
// the same caps the docket reports against, so a decision the development
// manager records and the figure an operator reads afterwards can never be
// working from different numbers.
func conversationTriage(parts components, role domain.AgentRole) chat.TriageBudgets {
	if role != domain.RoleDevelopmentManager {
		return nil
	}
	return triageBudgetsOf(parts)
}

// triageBudgetsOf is the development manager's triage budgets, which record
// her decisions whichever way she makes them: the triage action, and run.recover
// where a request answers a stop on the list.
func triageBudgetsOf(parts components) conversationTriageBudgets {
	return conversationTriageBudgets{
		store:  parts.store.Triage(),
		runs:   parts.store,
		caps:   orchestrator.TriageCaps(parts.config.Execution, parts.config.Triage),
		rounds: orchestrator.TriageRepairGrantRounds(parts.config.Triage),
		clock:  execution.RealClock{},
		// How long a wait naming no work item holds on the run's own record: the
		// same age the list's decision log holds one for
		// (conversationDocketEntries).
		revisitAfter: parts.config.Triage.StuckMergeAge.Duration(),
	}
}

// conversationTriageBudgets is what a conversation supplies that the role does
// not get to assert: what the project configured an item may be given, when the
// giving happened, and which publication a re-arm is about. The role decides;
// the sizes, the clock, and the identity of what a decision spends are the
// harness's.
type conversationTriageBudgets struct {
	store *runstate.TriageStore
	// runs is where a re-arm's publication is resolved from. A conversation names
	// the run its docket entry is about, and the budget a re-arm spends is keyed
	// to the publication that run made, so the run's own record is what says which
	// publication that is rather than anything the conversation asserted.
	runs   *runstate.Store
	caps   runstate.TriageCaps
	rounds int
	clock  execution.Clock
	// revisitAfter is how long a wait naming no work item holds before the stop
	// is put to her again.
	revisitAfter time.Duration
}

// GrantRepair records the development manager's repair of the attempts she
// stated, or of the configured size where she stated none, and refuses one
// larger than the item has left rather than cutting it.
func (b conversationTriageBudgets) GrantRepair(ctx context.Context, workItemID string, decision runstate.TriageDecision, attempts int) (runstate.RepairGrant, error) {
	if attempts < 1 {
		attempts = b.rounds
	}
	return b.store.GrantRepairExactly(ctx, workItemID, decision, attempts, b.clock.Now(), b.caps)
}

func (b conversationTriageBudgets) RecordRerun(ctx context.Context, workItemID string, decision runstate.TriageDecision) (runstate.TriageCounters, error) {
	return b.store.RecordRerun(ctx, workItemID, decision, b.clock.Now(), b.caps)
}

// RecordMergeRearm spends the re-arm budget of the publication the decision's
// run made. The publication is resolved from that run's own record rather than
// from the decision, because the decision names a run and the budget is the
// publication's: a run that published nothing has no merge for anybody to
// re-arm, and recording the decision against the item anyway is what made the
// counter mean the wrong thing.
func (b conversationTriageBudgets) RecordMergeRearm(ctx context.Context, workItemID string, decision runstate.TriageDecision) (runstate.MergeRearmDecision, error) {
	runID := strings.TrimSpace(decision.RunID)
	state, err := b.runs.Load(runID)
	if err != nil {
		return runstate.MergeRearmDecision{}, fmt.Errorf("read the publication run %s made, whose re-arm budget this decision spends: %w", runID, err)
	}
	if state.PullRequest == nil {
		return runstate.MergeRearmDecision{}, fmt.Errorf("run %s published nothing, so it has no dropped merge to re-arm and no budget to spend for one", runID)
	}
	publication := triage.PublicationKey(runID, state.PullRequest.Number)
	// How many re-arms the harness has made is read off the same record, so a
	// re-arm decided and never made is decided again without a second spend.
	counters, err := b.store.RecordMergeRearmOf(ctx, workItemID, publication, state.PullRequest.MergeRearms, decision, b.clock.Now(), b.caps)
	if err != nil {
		return runstate.MergeRearmDecision{}, err
	}
	return runstate.MergeRearmDecision{Publication: publication, Counters: counters}, nil
}

// RecordDecision records through the run store rather than the ledger alone, so
// a wait naming no work item leaves a repair or re-run that is still to be
// carried out standing (runstate.Store.RecordTriageDecision).
func (b conversationTriageBudgets) RecordDecision(ctx context.Context, workItemID string, decision runstate.TriageDecision) (runstate.TriageCounters, error) {
	decision = b.lapsing(decision)
	if b.runs == nil {
		return b.store.RecordDecision(ctx, workItemID, decision, b.clock.Now())
	}
	return b.runs.RecordTriageDecision(ctx, workItemID, decision, b.clock.Now())
}

// lapsing gives a wait naming no work item, kept on the run's own record, the
// time it lapses at, as the list's decision log gives one
// (conversationDocketLog.Close). Where no age is configured, which the
// configuration's own validation refuses, it lapses at once, so the stop is put
// to her again rather than settled for good.
func (b conversationTriageBudgets) lapsing(decision runstate.TriageDecision) runstate.TriageDecision {
	if decision.Answer == nil || strings.TrimSpace(decision.Decision) != runstate.TriageDecisionWait || strings.TrimSpace(decision.WaitsOn) != "" {
		return decision
	}
	answer := *decision.Answer
	wait := b.revisitAfter
	if wait <= 0 {
		wait = time.Second
	}
	answer.RevisitAfter = b.clock.Now().UTC().Add(wait)
	decision.Answer = &answer
	return decision
}

// conversationStarts wires the development manager's decision to start an item
// directly, for her role and no other.
func conversationStarts(parts components, role domain.AgentRole) chat.StartDecisions {
	if role != domain.RoleDevelopmentManager || parts.store == nil {
		return nil
	}
	return conversationStartDecisions{
		check: startCheckFrom(parts),
		store: parts.store.Triage(),
		slots: parts.config.Execution.MaxConcurrentDevelopers,
		clock: execution.RealClock{},
	}
}

// conversationStartDecisions asks the harness's own refusals of the item before
// the decision is recorded, the same ones the carry-out asks again, and holds
// it to the limit of as many standing as there are developer slots.
type conversationStartDecisions struct {
	check orchestrator.StartCheck
	store *runstate.TriageStore
	slots int
	clock execution.Clock
}

func (d conversationStartDecisions) RecordStart(ctx context.Context, workItemID string, decision runstate.TriageDecision) error {
	refusal, err := d.check.Refuse(ctx, workItemID, time.Time{})
	if err != nil {
		return err
	}
	if refusal != nil {
		return refusal
	}
	_, err = d.store.RecordStartDecision(ctx, workItemID, decision, d.clock.Now(), d.slots)
	return err
}

// conversationHeldWork wires what the harness is holding for a person into the
// conversation that corrects backlog state, so a repair is refused by the same
// hold that keeps the item out of the queue.
//
// It is the shared derivation rather than a reading of its own, which is the
// whole point of wiring it here: a conversation that worked out for itself which
// work is held would be a second opinion about it, in front of the role that
// acts on the answer. A run store this process has none of leaves it unwired,
// and an unwired conversation corrects nothing rather than correcting whatever
// it cannot see a hold on.
func conversationHeldWork(parts components) chat.HeldWork {
	if parts.store == nil {
		return nil
	}
	return conversationHolds{store: parts.store, remains: remainsOf(parts), tracker: parts.tracker()}
}

// remainsOf is the repository the hold derivation asks whether a stopped run's
// change is still there, where these parts have one. A nil manager is kept as
// no observer rather than as an interface holding nil, so a derivation wired
// from parts built without one falls back to the record and says so instead of
// failing on the first stopped run.
// conversationRunInspector is the run.inspect and run.verify hand, or nil
// where there is no run store to read, which the conversation refuses plainly.
func conversationRunInspector(parts components) chat.RunInspector {
	if parts.store == nil {
		return nil
	}
	return runinspect.Inspector{Runs: parts.store, Remains: remainsOf(parts), RedactValues: parts.redactValues, Invocations: parts.store.Invocations()}
}

// conversationRunRecoverer is the run.recover hand, or nil where there is no
// run store to act on, which the conversation refuses plainly. It acts through
// the run store under each run's lease, checks requests against the health
// observations kept under the product's state, reads what an item waits on from
// the tracker as it acts, and takes the pipeline's own rules for what can be
// continued or finished.
func conversationRunRecoverer(parts components) chat.RunRecoverer {
	if parts.store == nil {
		return nil
	}
	recoverer := runrecover.Recoverer{
		Runs:        parts.store,
		Continuable: orchestrator.RecoveryContinuable,
		Finishable:  orchestrator.RecoveryFinishable,
		Waitable:    orchestrator.RecoveryWaitable,
		SameAct:     parts.store.SameActRefusal,
		// A request answering a stop on the list is checked and recorded as her
		// decision on it by the same check and the same recording the triage
		// action uses, so either way writes one record.
		StopDecisions: recoveryStopDecisions{runs: parts.store, budgets: triageBudgetsOf(parts)},
		Blockers: func(ctx context.Context, workItemID string) ([]string, error) {
			item, err := parts.tracker().Show(ctx, workItemID)
			if err != nil {
				return nil, err
			}
			return orchestrator.BlockingDependenciesAfterTeamMerges(parts.store, item), nil
		},
	}
	// An interface holding a nil store is not nil, so it is set only where there
	// is one; a request is then refused for want of the observation it names.
	if store, err := runstate.NewHealthObservationStore(parts.stateRoot, parts.config.Product.ID); err == nil {
		recoverer.Observations = store
	}
	return recoverer
}

// recoveryStopDecisions is the run store's one check on decisions about a stop
// beside the triage budgets' recording of one, which is what run.recover takes.
type recoveryStopDecisions struct {
	runs    *runstate.Store
	budgets conversationTriageBudgets
}

func (d recoveryStopDecisions) CheckStopDecision(request runstate.StopDecisionRequest) (runstate.State, error) {
	return d.runs.CheckStopDecision(request)
}

func (d recoveryStopDecisions) RecordDecision(ctx context.Context, workItemID string, decision runstate.TriageDecision) (runstate.TriageCounters, error) {
	return d.budgets.RecordDecision(ctx, workItemID, decision)
}

func (d recoveryStopDecisions) GrantRepair(ctx context.Context, workItemID string, decision runstate.TriageDecision, attempts int) (runstate.RepairGrant, error) {
	return d.budgets.GrantRepair(ctx, workItemID, decision, attempts)
}

func (d recoveryStopDecisions) RecordRerun(ctx context.Context, workItemID string, decision runstate.TriageDecision) (runstate.TriageCounters, error) {
	return d.budgets.RecordRerun(ctx, workItemID, decision)
}

func remainsOf(parts components) readmodel.Remains {
	if parts.worktrees == nil {
		return nil
	}
	return parts.worktrees
}

// conversationHolds reads the held work through the read model, on demand: what
// is held changes as runs stop, as triage decides, and as the sweep retires what
// a run left behind, so a repair asks now rather than at the moment the
// conversation opened — and it asks the repository whether a stopped run's
// change is still there rather than the run's record, which is what a hold on a
// preserved change is decided from.
type conversationHolds struct {
	store   *runstate.Store
	remains readmodel.Remains
	// tracker is what says whether the work a decision to wait names is closed.
	tracker readmodel.WaitedOn
}

func (h conversationHolds) HeldForAPerson(ctx context.Context) (backlog.Holds, error) {
	return readmodel.HeldForAPerson(ctx, h.store, h.store.Triage(), h.remains, h.tracker)
}

func (h conversationHolds) ItemHeldForAPerson(ctx context.Context, workItemID string) (backlog.Holds, error) {
	return readmodel.ItemHeldForAPerson(ctx, h.store, h.store.Triage(), h.remains, h.tracker, workItemID)
}

// conversationDocketEntries wires the docket itself for the role that decides
// about what is on it, and for no other. It is the same log the docket in that
// role's context was built from, so a decision recorded in the conversation and
// the entry it settled are one record rather than two accounts of one stoppage.
func conversationDocketEntries(parts components, role domain.AgentRole) chat.TriageEntries {
	if role != domain.RoleDevelopmentManager {
		return nil
	}
	return conversationDocketLog{
		store: parts.docket,
		clock: execution.RealClock{},
		// How long a decision to wait leaves an entry alone, a publication or a
		// stopped run: as long again as a publication takes to become docketable. The role decides to wait;
		// what waiting means in hours is the operator's number, and it is the same
		// one that put the entry on the docket.
		revisitAfter: parts.config.Triage.StuckMergeAge.Duration(),
	}
}

// conversationClosedItems wires the docket for every role that may close or
// retire an item, so the entries standing for an item leave the docket with it.
// A product whose parts carry no docket wires nothing, and the reconcile sweep
// closes those entries instead.
func conversationClosedItems(parts components) chat.ClosedItemEntries {
	if parts.docket == nil {
		return nil
	}
	return conversationClosedItemLog{docketer: orchestrator.Docketer{Docket: parts.docket}}
}

// conversationEscalationAnswers wires the hand-back of a stop escalated to the
// Lead Product Manager, for her conversation and for no other: her note, update,
// release from parking or grant on the item puts the stop back on the
// development manager's list. A product whose parts carry no docket or run store
// wires nothing.
func conversationEscalationAnswers(parts components, role domain.AgentRole) chat.EscalationAnswers {
	if role != domain.RoleProductManager || parts.docket == nil || parts.store == nil {
		return nil
	}
	return conversationEscalationAnswerer{answers: orchestrator.EscalationAnswers{
		Docket:    parts.docket,
		Runs:      parts.store,
		Decisions: parts.store.Triage(),
	}}
}

// conversationEscalationAnswerer hands an answered escalation back through the
// orchestrator, which is where the harness's own closures of docket entries are
// made.
type conversationEscalationAnswerer struct {
	answers orchestrator.EscalationAnswers
}

func (a conversationEscalationAnswerer) ReturnAnswered(_ context.Context, answer chat.EscalationAnswer) (int, error) {
	return a.answers.Return(orchestrator.LeadAnswer{WorkItemID: answer.WorkItemID, Act: answer.Act, Where: answer.Where, At: answer.At})
}

// conversationClosedItemLog closes the entries of one closed item through the
// docketer, which is the one place the harness closes an entry with its item.
type conversationClosedItemLog struct {
	docketer orchestrator.Docketer
}

func (l conversationClosedItemLog) CloseForItem(_ context.Context, workItemID, reason string) (int, error) {
	return l.docketer.SettleClosedItem(workItemID, reason)
}

// conversationDocketLog closes the entries one recorded decision settled. What the
// conversation supplies is the decision and the reasoning; which entries those
// answer, when the closing happened, and how long a decision to wait holds, are
// the harness's.
type conversationDocketLog struct {
	store        *runstate.DocketStore
	clock        execution.Clock
	revisitAfter time.Duration
}

// Close settles the run's open entries of the classes the decision answers, and
// with them every other open entry of the same run.
//
// The second half is what one live entry per stopped run means for a decision.
// The docket the development manager reads folds a run's open entries into one
// (triage.Fold), so the decision she records is about that one entry and all it
// carries beneath it. Closing only the classes the decision names would leave
// the rest standing, and the same stoppage would be put to her again as the
// entry that was folded under the one she answered. A decision whose classes the
// run has no open entry of still closes nothing, which is the safe direction.
//
// Every entry it can close is attempted rather than stopping at the first
// failure, and what failed is reported: a run with two open entries where one
// closure fails leaves the other one settled, which is a docket closer to right
// than one that gave up on both.
func (d conversationDocketLog) Close(_ context.Context, closure chat.DocketClosure) (int, error) {
	entries, err := d.store.List()
	if err != nil {
		return 0, fmt.Errorf("read the triage docket to close what was decided: %w", err)
	}
	decidedAt := d.clock.Now().UTC()
	revisit := time.Time{}
	waitsOn := strings.TrimSpace(closure.WaitsOn)
	// A wait naming the work it depends on lasts until that work closes, so it
	// takes no window; see orchestrator's endWaitOnClosedWork for what ends it.
	if closure.Revisit && waitsOn == "" {
		// A decision that means "not yet" leaves the entry alone for as long again
		// as the wait that docketed it. Where the project configured no such age —
		// which its own validation refuses — nothing is closed at all rather than a
		// stuck merge being closed for good: the entry stands and is asked about
		// again, which is what it did before decisions closed anything.
		if d.revisitAfter <= 0 {
			return 0, nil
		}
		revisit = decidedAt.Add(d.revisitAfter)
	}
	// What is recorded on each entry, less its key and whose it is.
	decided := triage.Closure{
		Decision:     closure.Decision,
		Reason:       closure.Reason,
		DecidedBy:    closure.DecidedBy,
		ClosedAt:     decidedAt,
		RevisitAfter: revisit,
		WaitsOn:      waitsOn,
	}
	// The run's open entries: one whose decision has lapsed is, because that
	// entry is a question again and this is the answer to it. So is one a decision
	// of hers still holds over, because the latest decision recorded about a stop
	// is the one the docket shows and the harness acts on: a later wait replaces
	// an earlier one, whatever that one waited on (runstate.RoleDecisionReplaces
	// says when one does not). An entry the harness settled is not this one's.
	//
	// A decision naming no run is about an item's entries that name none, and
	// answers only those of its classes: there is no run whose other entries it
	// could settle, and an item's runless entries are not folded together.
	var open []triage.Entry
	answers := false
	for _, entry := range entries {
		if entry.RunID != closure.RunID || (entry.Closed != nil && entry.Closed.Holds(decidedAt) && !runstate.RoleDecisionReplaces(decided, *entry.Closed)) {
			continue
		}
		if closure.RunID == "" && (entry.WorkItemID != closure.WorkItemID || !slices.Contains(closure.Classes, entry.Class)) {
			continue
		}
		open = append(open, entry)
		// A decision that answers none of the run's kinds of stoppage closes
		// nothing, which leaves the entry standing rather than taking a question off
		// the docket that nobody answered.
		answers = answers || slices.Contains(closure.Classes, entry.Class)
	}
	if !answers {
		return 0, nil
	}
	closed := 0
	var problems []error
	for _, entry := range open {
		recorded := decided
		recorded.SchemaVersion = triage.ClosureSchemaVersion
		recorded.Key = entry.Key
		recorded.ProductID = entry.ProductID
		recorded.RunID = entry.RunID
		recorded.WorkItemID = entry.WorkItemID
		took, err := d.store.Decide(recorded)
		if err != nil {
			if entry.RunID == "" {
				problems = append(problems, fmt.Errorf("close the docket entry of an attempt at %s: %w", entry.WorkItemID, err))
				continue
			}
			problems = append(problems, fmt.Errorf("close the docket entry of run %s: %w", entry.RunID, err))
			continue
		}
		if took {
			closed++
		}
	}
	return closed, errors.Join(problems...)
}

// CrossCap records a crossing under the one role the delegation belongs to. The
// role is named here rather than by the conversation for the same reason the caps
// and the clock are: whose authority a record is written under is a fact about
// the wiring, and a conversation that could state it could state any of them.
func (b conversationTriageBudgets) CrossCap(ctx context.Context, workItemID, budget, reason string) (runstate.TriageCrossing, error) {
	return b.store.CrossCap(ctx, workItemID, domain.RoleDevelopmentManager, budget, reason, b.clock.Now(), b.caps)
}

// conversationCapGrants wires the Lead Product Manager's grant of a further raise
// of an item's limit, for her conversation and for no other. It writes to the same
// triage record and measures against the same configured caps the development
// manager's crossings do, so the two roles' raises are counted together against
// the limit of ten.
func conversationCapGrants(parts components, role domain.AgentRole) chat.CapGrants {
	if role != domain.RoleProductManager {
		return nil
	}
	return conversationCapGrantor{
		store:  parts.store.Triage(),
		prices: parts.store,
		caps:   orchestrator.TriageCaps(parts.config.Execution, parts.config.Triage),
		clock:  execution.RealClock{},
	}
}

// conversationCapGrantor is what the Lead Product Manager's conversation
// supplies that she does not get to assert: the configured caps, the clock, the
// item's cost so far read from its run records, and that the grant is recorded
// under her role.
type conversationCapGrantor struct {
	store  *runstate.TriageStore
	prices itemPricer
	caps   runstate.TriageCaps
	clock  execution.Clock
}

// itemPricer is the one read of the run records a grant needs: what the item's
// runs have cost so far, found through the run index.
type itemPricer interface {
	PriceFromIndex(workItemID string) (runstate.ItemPrice, error)
}

// GrantCap prices the item before it records the grant, because every grant
// carries the item's cost so far. A cost that cannot be read refuses the grant
// with nothing recorded, rather than recording a judgement without the figure it
// is meant to be made against.
func (g conversationCapGrantor) GrantCap(ctx context.Context, workItemID, budget, reason string) (runstate.TriageCrossing, error) {
	price, err := g.prices.PriceFromIndex(workItemID)
	if err != nil {
		return runstate.TriageCrossing{}, fmt.Errorf("what %s has cost so far could not be read from its run records, so the grant was not recorded; asking again once they can be read records it: %w", workItemID, err)
	}
	return g.store.GrantCap(ctx, workItemID, budget, reason, runstate.GrantCostOf(price), g.clock.Now(), g.caps)
}

// conversationStoppages wires the durable run records a triage decision is
// checked against, and that a decomposition's substrate gate is decided from,
// for the role that does both and for no other. It is the same store the docket
// was built from, so what a decision says it is about and what the entry it came
// from said can never be two different accounts of one run.
func conversationStoppages(parts components, role domain.AgentRole) chat.Stoppages {
	if role != domain.RoleDevelopmentManager {
		return nil
	}
	return conversationStoppedRuns{store: parts.store}
}

// conversationStopDecisions wires the check every decision answering a stop
// passes before it is recorded (runstate.Store.CheckStopDecision).
func conversationStopDecisions(parts components) chat.StopDecisions {
	if parts.store == nil {
		return nil
	}
	return parts.store
}

// conversationStops wires the hand that carries out a stop the development
// manager decides, for her conversation and for no other. It writes the same
// request beside the run the operator's stop writes, so the run stops the same
// way whichever of them asked; what it adds is her name and the decision, which
// no other conversation is given the means to write.
func conversationStops(parts components, role domain.AgentRole) chat.DecidedStops {
	if role != domain.RoleDevelopmentManager {
		return nil
	}
	return conversationDecidedStops{store: parts.store, productID: parts.config.Product.ID, clock: execution.RealClock{}}
}

// conversationClaims wires the record of re-run claims her decision about a
// spent claim is written to, for the development manager's conversation and no
// other.
func conversationClaims(parts components, role domain.AgentRole) chat.RerunClaims {
	if role != domain.RoleDevelopmentManager || parts.store == nil {
		return nil
	}
	return parts.store.Reruns()
}

// conversationPublications wires the hand that retries or retires a stopped
// document publication, for the development manager's conversation and no
// other. Its pull request is closed through the same forge client the re-run
// and the convergence sweep close one with, and the branch it carried is deleted
// through the same manager that created it.
func conversationPublications(parts components, role domain.AgentRole) chat.StoppedPublications {
	if role != domain.RoleDevelopmentManager || parts.store == nil {
		return nil
	}
	return documentDecider(parts)
}

// documentDecider is the hand that retries or retires a stopped document
// publication and retires a stopped weekly header landing, for the development
// manager's conversation and for the weekly header landing's own retirement of
// an earlier week's stopped landing.
func documentDecider(parts components) orchestrator.DocumentDecider {
	decider := orchestrator.DocumentDecider{
		Runs:      parts.store,
		StateRoot: parts.stateRoot,
		Factory:   factoryIdentities(parts),
		Publications: publish.GitHub{
			Runner:       parts.runner,
			Dir:          parts.repository,
			Remote:       parts.config.Execution.Remote,
			PushRemote:   parts.config.Execution.PushRemote,
			RedactValues: parts.redactValues,
		},
		Branches: parts.worktrees,
		Clock:    execution.RealClock{},
	}
	// A nil manager is kept as no reader rather than as an interface holding
	// nil, for the reason remainsOf gives.
	if parts.worktrees != nil {
		decider.Copies = parts.worktrees
		decider.Checkouts = parts.worktrees
	}
	if parts.intentWorktrees != nil {
		decider.IntentCopies = parts.intentWorktrees
	}
	return decider
}

// conversationHeldDocuments wires the list of documents held after returned runs
// for the role that decides them, and for no other.
func conversationHeldDocuments(parts components, role domain.AgentRole) func() ([]runstate.Conversation, error) {
	store := heldDocumentStore(parts, role)
	if store == nil {
		return nil
	}
	return store.Recorded
}

// conversationKeptDecisions wires the reading of every decision kept on a held
// document while its writer was mid-turn, for the same role.
func conversationKeptDecisions(parts components, role domain.AgentRole) func() ([]runstate.KeptDocumentDecision, error) {
	store := heldDocumentStore(parts, role)
	if store == nil {
		return nil
	}
	return store.AllKeptDecisions
}

// conversationReturnedDocuments wires the record of her decision about one.
func conversationReturnedDocuments(parts components, role domain.AgentRole) chat.ReturnedDocuments {
	store := heldDocumentStore(parts, role)
	if store == nil {
		return nil
	}
	return store
}

func heldDocumentStore(parts components, role domain.AgentRole) *runstate.ConversationStore {
	if role != domain.RoleDevelopmentManager || parts.stateRoot == "" || parts.config.Product.ID == "" {
		return nil
	}
	store, err := runstate.NewConversationStore(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		return nil
	}
	return store
}

// conversationInFlight wires the hand that dockets the Lead Product Manager's
// decision about an item whose run is in flight, for her conversation and for no
// other. The run is found from the harness's own records rather than taken from
// anything she typed, and the entry is written to the same docket the
// development manager's context is built from.
func conversationInFlight(parts components, role domain.AgentRole) chat.InFlightDecisions {
	if role != domain.RoleProductManager || parts.store == nil || parts.docket == nil {
		return nil
	}
	return conversationInFlightDecisions{
		store:    parts.store,
		docketer: orchestrator.ProductDecisionDocketer{Docket: parts.docket, Clock: execution.RealClock{}},
	}
}

// conversationInFlightDecisions finds an item's run in flight and dockets a
// decision about it.
type conversationInFlightDecisions struct {
	store    *runstate.Store
	docketer orchestrator.ProductDecisionDocketer
}

// InFlightRun reports the item's run in flight. Capacity lets one item have at
// most one, since a pull never starts an item that has a run already in flight;
// were there two, the one started last is the one named.
func (d conversationInFlightDecisions) InFlightRun(_ context.Context, workItemID string) (string, bool, error) {
	running, err := d.store.Incomplete()
	if err != nil {
		return "", false, fmt.Errorf("read the runs in flight: %w", err)
	}
	var latest *runstate.State
	for index := range running {
		state := &running[index]
		if state.WorkItemID != workItemID {
			continue
		}
		if latest == nil || state.StartedAt.After(latest.StartedAt) {
			latest = state
		}
	}
	if latest == nil {
		return "", false, nil
	}
	return latest.RunID, true, nil
}

func (d conversationInFlightDecisions) Docket(_ context.Context, decision chat.InFlightDecision) (bool, error) {
	state, err := d.store.Read(decision.RunID)
	if err != nil {
		return false, fmt.Errorf("read run %s: %w", decision.RunID, err)
	}
	if state.WorkItemID != decision.WorkItemID {
		return false, fmt.Errorf("run %s was made for %s, not %s", decision.RunID, state.WorkItemID, decision.WorkItemID)
	}
	return d.docketer.RecordProductDecision(state, decision.Decision)
}

// conversationDecidedStops asks a run in flight to stop on the development
// manager's behalf. Like the operator's stop it never adopts the run and never
// takes its lease: the process working on the run is the only thing entitled to
// end it, and it reads the request at its next boundary.
type conversationDecidedStops struct {
	store     *runstate.Store
	productID domain.ProductID
	clock     execution.Clock
}

// Stoppable refuses a run that has already ended, saying how, since a stop
// recorded against one would stop nothing and read as a stoppage it never had.
func (s conversationDecidedStops) Stoppable(_ context.Context, runID string) error {
	state, err := s.store.Read(runID)
	if err != nil {
		return fmt.Errorf("run %s could not be read, so nothing says it is in flight; nothing was recorded: %w", runID, err)
	}
	if !state.Status.InFlight() {
		return fmt.Errorf("run %s is not in flight — it ended %s — so there is nothing to stop; nothing was recorded, and what becomes of a run that has ended is decided about its stoppage instead",
			runID, state.Status)
	}
	return nil
}

func (s conversationDecidedStops) Stop(_ context.Context, stop chat.DecidedStop) error {
	return s.store.RecordStop(runstate.StopRequest{
		SchemaVersion: runstate.StopSchemaVersion,
		ProductID:     s.productID,
		RunID:         stop.RunID,
		WorkItemID:    stop.WorkItemID,
		RequestedAt:   s.clock.Now().UTC(),
		Reason:        boundStopReason(stop.Reason),
		RequestedBy:   stop.RequestedBy,
		Decision:      runstate.TriageDecisionStop,
	})
}

// boundStopReason cuts a reason to what a stop request may carry. Her reasoning
// is bounded where the decision is recorded; what can take it past the request's
// bound is the superseding item named after it, and a stop refused for a few
// bytes of that is a run that goes on.
func boundStopReason(reason string) string {
	return oneline.Bound(reason, runstate.MaxStopReasonBytes)
}

// conversationStoppedRuns answers two questions from the run records: which
// work item a run was made for, and where a work item's own change actually is.
// The records are the harness's own, written as the run went, so both are
// evidence rather than anything the conversation asserted.
type conversationStoppedRuns struct {
	store *runstate.Store
}

func (r conversationStoppedRuns) WorkItemOf(_ context.Context, runID string) (string, error) {
	state, err := r.store.Read(runID)
	if err != nil {
		return "", err
	}
	return state.WorkItemID, nil
}

// Raised reports the run having ended by raising its item as unmeetable, read
// from the run's own record, which is where each role writes the verb.
func (r conversationStoppedRuns) Raised(_ context.Context, runID string) (bool, error) {
	state, err := r.store.Read(runID)
	if err != nil {
		return false, err
	}
	return state.Escalated(), nil
}

// CauseClearedRefusal says why a decision that a start failure's cause has
// cleared cannot answer the run, read from the run's own record.
func (r conversationStoppedRuns) CauseClearedRefusal(_ context.Context, runID string) (string, error) {
	state, err := r.store.Read(runID)
	if err != nil {
		return "", err
	}
	return runstate.CauseClearedRefusal(state), nil
}

// UnlandedChange reports the change an item's own work produced that never
// reached the integration target, which is the substrate a child decomposed out
// of that item would be written against.
//
// The walk over the item's runs is runstate.Unlanded, which the scheduler's
// substrate hold reads too, so what a creation records about a parent and what
// the pull holds a child for are one answer. A run still going is walked past:
// holding a decomposition against work in flight would hold it against a state
// that resolves itself, while stopping there would report an older stopped run's
// branch as though nothing were being done about it. A run that produced nothing
// is walked past too; reading it as "nothing is missing" is exactly the hole
// that let a child be carved against a previous run's branch while a re-run that
// wrote no code sat in front of it.
//
// An item whose every run falls through — never run, only ever in flight, only
// ever empty — has nothing off the target branch, which is nearly every
// decomposition and every item whose execution is a conversation rather than a
// run at all.
func (r conversationStoppedRuns) UnlandedChange(_ context.Context, workItemID string) (chat.UnlandedChange, bool, error) {
	runs, err := r.store.Runs(workItemID)
	if err != nil {
		return chat.UnlandedChange{}, false, err
	}
	state, found := runstate.Unlanded(runs)
	if !found {
		// Work the harness has never run, and work whose runs left nothing behind,
		// are both a plain answer about the item rather than a failure to look.
		return chat.UnlandedChange{}, false, nil
	}
	// The branch is named whether or not the harness has since removed it. A
	// removed branch does not make the change any more findable, and a reader
	// deciding which vehicle lands it is owed the name either way.
	unlanded := chat.UnlandedChange{
		RunID:        state.RunID,
		Branch:       state.Branch,
		Commit:       state.HarnessCommit,
		TargetBranch: state.TargetBranch,
	}
	if state.PullRequest != nil {
		unlanded.PullRequest = state.PullRequest.Number
	}
	return unlanded, true, nil
}

// roleDocumentSets names the documents a role reads beyond the specifications.
//
// The product manager reads none of them, and that is a decision rather than an
// omission: its evidence is product intent and a description of what ships, and
// giving it the designs would let how the product is built argue about what it
// is for. Every other role is the opposite case — an architect that cannot see
// the designs it owns is answering from memory.
//
// The invariants are listed before the decision records they are extracted from
// so they arrive labelled as the constraints they are; a directory nested inside
// another is carried once, under the label it was first read as.
func roleDocumentSets(role domain.AgentRole, product config.Product) []contextbundle.DocumentSet {
	designs := contextbundle.DocumentSet{Label: "Design", Directory: product.Designs}
	invariants := contextbundle.DocumentSet{Label: "Architectural invariant", Directory: product.Invariants}
	decisions := contextbundle.DocumentSet{Label: "Decision record", Directory: product.Decisions}
	switch role {
	case domain.RoleProductManager:
		return nil
	case domain.RoleArchitect:
		return []contextbundle.DocumentSet{designs, invariants, decisions}
	default:
		return []contextbundle.DocumentSet{designs, invariants}
	}
}

// Gather assembles the product context and records what it was assembled
// against: the moment, and the commit the repository was on. A tracker that
// cannot be read is reported in the context and in the problems rather than
// silently rendered as a product with no work in flight, and a specification
// that does not follow the required structure is reported the same way rather
// than dropped.
func (g conversationGround) Gather(ctx context.Context) (chat.Briefing, error) {
	trackerCtx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	items, listErr := g.tracker().List(trackerCtx, chatWorkItemStatus)
	briefing := chat.Briefing{GatheredAt: g.now()}
	unavailable := ""
	if listErr != nil {
		unavailable = listErr.Error()
		briefing.Problems = append(briefing.Problems, fmt.Sprintf("Beads state is unavailable, continuing without it: %v", listErr))
	}
	docket, docketUnavailable, docketProblem := g.triageDocket()
	if docketProblem != "" {
		briefing.Problems = append(briefing.Problems, docketProblem)
	}
	window := g.docketWindowFor(trackerCtx, docket, &briefing)
	bundle, err := contextbundle.AssembleProduct(contextbundle.ProductRequest{
		RepositoryRoot:               g.repository,
		IntentRoot:                   g.intentRepository,
		SpecificationsDirectory:      g.specifications,
		ShippedDocumentation:         g.shippedDocumentation,
		RoleDocuments:                g.roleDocuments,
		Withheld:                     g.withheld,
		WorkItems:                    items,
		WorkItemsUnavailable:         unavailable,
		TriageDocket:                 docket,
		TriageDocketUnavailable:      docketUnavailable,
		TriageDocketItems:            window.items,
		TriageDocketItemsUnavailable: window.itemsUnavailable,
		TriageDocketPosition:         window.position,
		TriageDocketAt:               briefing.GatheredAt,
		CommandHelp:                  commandHelp(),
	})
	if err != nil {
		return chat.Briefing{}, fmt.Errorf("assemble product context: %w", err)
	}
	// The walk advances once the window it walked is in the picture. A picture
	// that is then not delivered at once is carried until it is, so what this
	// records as shown is what the role is shown.
	if bundle.TriageDocketPosition != nil && g.docketWindow != nil {
		if err := g.docketWindow.RecordWindowPosition(*bundle.TriageDocketPosition); err != nil {
			briefing.Problems = append(briefing.Problems,
				fmt.Sprintf("where the docket window stopped could not be recorded, so the next docket starts from the same place: %v", err))
		}
	}
	for _, problem := range bundle.SpecificationProblems {
		briefing.Problems = append(briefing.Problems, "specification "+problem.String())
	}
	if bundle.SpecificationsIncluded == 0 {
		briefing.Problems = append(briefing.Problems,
			fmt.Sprintf("no specification was found under %s; this conversation has no recorded product intent to reason over", g.specifications))
	}
	// The set's size is recorded on every picture, and where it stands inside
	// the margin under its ceiling is said here as well as in the picture: the
	// operator opening the conversation is who edits the documentation, and the
	// warning is what they get for the length of the margin before the gate on
	// the set fails.
	briefing.ShippedDocumentationBytes = bundle.ShippedDocumentationBytes
	if standing := contextbundle.ShippedDocumentationStanding(bundle.ShippedDocumentationBytes); standing != "" {
		briefing.Problems = append(briefing.Problems, standing)
	}
	briefing.Text = bundle.Text
	if g.conversations != nil {
		recorded, err := g.conversations()
		if err != nil {
			briefing.Problems = append(briefing.Problems, fmt.Sprintf("the documents held for your decision could not be read: %v", err))
		} else if kept, err := g.readKeptDecisions(); err != nil {
			briefing.Problems = append(briefing.Problems, fmt.Sprintf("the decisions already made on documents held for your decision could not be read, so the held documents are not shown: %v", err))
		} else if held := readmodel.RenderHeldDocuments(readmodel.HeldDocuments(recorded, kept)); held != "" {
			briefing.Text += "\n" + held
		}
	}
	// The commit is evidence rather than a requirement: a repository that will
	// not say what it is on still yields a usable picture, and the comparison
	// that needs the commit reports itself as unknown when the time comes.
	commit, err := g.head(ctx)
	if err == nil {
		briefing.Commit = commit
	}
	return briefing, nil
}

// docketWindowInputs is what the docket window is chosen from beside the docket
// itself: every work item the tracker holds, which says whose work is closed, and
// where the last window stopped.
type docketWindowInputs struct {
	items            []beads.WorkItem
	itemsUnavailable string
	position         triage.WindowPosition
}

// docketWindowFor gathers what the window needs, and only where there is a
// docket to window. The listing is every item rather than the open slice the
// conversation is briefed from, because a stopped run's item is usually blocked
// rather than open, and one missing from an open listing is not thereby closed.
//
// Neither half can fail the picture. A listing that cannot be read leaves every
// entry live and the window says so; a position that cannot be read starts the
// walk at the oldest stoppage, which re-shows what the last window showed rather
// than skipping anything.
func (g conversationGround) docketWindowFor(ctx context.Context, docket []triage.Entry, briefing *chat.Briefing) docketWindowInputs {
	var inputs docketWindowInputs
	if len(docket) == 0 {
		return inputs
	}
	read, err := readDocketItems(ctx, g.tracker(), "", docketItemIDs(docket))
	switch {
	case err != nil:
		inputs.itemsUnavailable = err.Error()
		briefing.Problems = append(briefing.Problems,
			fmt.Sprintf("which docket entries are on closed work could not be read, so the docket lists them all: %v", err))
	default:
		inputs.items = read.items
		inputs.itemsUnavailable = docketItemsUnknown(read)
		if read.cut != "" {
			briefing.Problems = append(briefing.Problems, "which docket entries are on closed work: "+read.cut)
		}
	}
	if g.docketWindow != nil {
		position, err := g.docketWindow.WindowPosition()
		if err != nil {
			briefing.Problems = append(briefing.Problems,
				fmt.Sprintf("where the last docket window stopped could not be read, so this one starts at the oldest stoppage: %v", err))
		} else {
			inputs.position = position
		}
	}
	return inputs
}

// triageDocket builds the docket and reports what it found: the entries, why
// there are none when reading them failed, and a problem to tell the operator
// about. Building it is a scan rather than an event, which is the whole reason
// it happens here — the harness has no scheduled process, so a publication the
// forge quietly never merged is found when somebody who can act on it opens a
// conversation, and the configured stuck-merge age is a floor rather than a
// promise about when that happens.
//
// A docket that could only be built in part still reaches the conversation. The
// entries that were found are exactly the ones somebody needs, and the problem
// is reported beside them rather than instead of them.
func (g conversationGround) triageDocket() (entries []triage.Entry, unavailable, problem string) {
	if g.docket == nil {
		return nil, "", ""
	}
	built, err := g.docket.Build()
	err = errors.Join(err, built.Incomplete())
	listed := built.Listed()
	if err == nil {
		return listed, "", ""
	}
	if len(listed) == 0 {
		return nil, err.Error(), fmt.Sprintf("the triage docket could not be read, continuing without it: %v", err)
	}
	return listed, "", fmt.Sprintf("the triage docket is incomplete: %v", err)
}

// Movement reports what the repository and the tracker have done since a
// picture was taken. Neither half can fail the answer: a comparison that could
// not be made is named, because an operator told "0 commits" by a broken
// comparison is worse off than one told the comparison did not work.
func (g conversationGround) Movement(ctx context.Context, since chat.Briefing) chat.Movement {
	movement := chat.Movement{}
	commits, err := g.commitsSince(ctx, since.Commit)
	if err != nil {
		movement.RepositoryProblem = err.Error()
	} else {
		movement.Commits = commits
	}
	changes, err := trackerChangesSince(g.repository, since.GatheredAt, maxInteractionsBytes)
	if err != nil {
		movement.TrackerProblem = err.Error()
	} else {
		movement.TrackerChanges = changes
	}
	return movement
}

// commitsSince counts the commits the repository has taken on since a picture
// was taken. It counts against the recorded commit rather than against a time,
// because that is the exact question — what does HEAD hold that the picture did
// not — and a commit's own date answers a different one.
//
// HEAD here is the target branch. The repository is the primary checkout, whose
// current branch is what every automatic run is written against and promoted
// into, so what this counts is landings on the integration target — which is
// the unit the conversation's refresh threshold is measured in. A checkout
// somebody has left on another branch counts what that branch holds past the
// picture's commit instead, which is the same answer a run started from it
// would be given for its target.
func (g conversationGround) commitsSince(ctx context.Context, commit string) (int, error) {
	if strings.TrimSpace(commit) == "" {
		return 0, errors.New("the commit it was gathered at was not recorded")
	}
	result, err := g.git(ctx, "rev-list", "--count", commit+"..HEAD")
	if err != nil {
		return 0, err
	}
	if result.Status != execution.ProcessSucceeded {
		return 0, fmt.Errorf("git rev-list failed: %s", singleLine(firstNonEmpty(result.Stderr, result.Stdout)))
	}
	count, err := strconv.Atoi(strings.TrimSpace(result.Stdout))
	if err != nil {
		return 0, fmt.Errorf("git rev-list did not answer with a count: %s", singleLine(result.Stdout))
	}
	return count, nil
}

func (g conversationGround) head(ctx context.Context) (string, error) {
	result, err := g.git(ctx, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	if result.Status != execution.ProcessSucceeded {
		return "", fmt.Errorf("git rev-parse failed: %s", singleLine(firstNonEmpty(result.Stderr, result.Stdout)))
	}
	commit := strings.TrimSpace(result.Stdout)
	if commit == "" {
		return "", errors.New("git rev-parse named no commit")
	}
	return commit, nil
}

func (g conversationGround) git(ctx context.Context, args ...string) (execution.ProcessResult, error) {
	result, err := g.runner.Run(ctx, execution.Command{
		Name:    g.gitBinary,
		Args:    args,
		Dir:     g.repository,
		Env:     execution.GitEnvironment(nil),
		Timeout: g.timeout,
	}, nil)
	if err != nil {
		return execution.ProcessResult{}, fmt.Errorf("run Git command: %w", err)
	}
	return result, nil
}

func (g conversationGround) now() time.Time {
	if g.clock == nil {
		return execution.RealClock{}.Now()
	}
	return g.clock.Now()
}

// trackerChangesSince counts what the tracker recorded after a moment, from the
// tracker's own interactions log. The log is an export rather than the tracker's
// live state, so a change it has not written down yet is not counted: the count
// is a floor on what has moved, which is the safe direction for a number an
// operator uses to decide whether to refresh.
func trackerChangesSince(repository string, since time.Time, limit int) (int, error) {
	if since.IsZero() {
		return 0, errors.New("when it was gathered was not recorded")
	}
	file, err := os.Open(filepath.Join(repository, interactionsLog))
	if errors.Is(err, os.ErrNotExist) {
		// A repository with no tracker at all has recorded nothing, and nothing
		// having changed is an answer. A repository that has a tracker and no
		// log is a different thing: the log is written by the tracker's own
		// export, a project that has not enabled it has one that is missing or
		// behind, and answering "no tracker changes" there would be exactly the
		// false currency this is here to prevent.
		if _, statErr := os.Stat(filepath.Join(repository, filepath.Dir(interactionsLog))); statErr == nil {
			return 0, errors.New("the tracker has not exported its interactions log")
		}
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("open the tracker's interactions log: %w", err)
	}
	defer file.Close()

	changes := 0
	// The log is read to a bound, and how much was actually read is what says
	// whether the bound was reached. Stopping at it silently would drop the
	// newest entries — the only ones this counts — and answer "nothing has
	// moved" from a comparison that was truncated, which is the one answer this
	// must never give without having earned it.
	counted := &countingReader{reader: io.LimitReader(file, int64(limit)+1)}
	scanner := bufio.NewScanner(counted)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var interaction struct {
			CreatedAt time.Time `json:"created_at"`
		}
		if err := json.Unmarshal([]byte(line), &interaction); err != nil {
			// One unreadable entry is not a log that could not be read, and
			// failing the whole count over it would report the tracker as
			// unknown for a single malformed line.
			continue
		}
		if interaction.CreatedAt.After(since) {
			changes++
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("read the tracker's interactions log: %w", err)
	}
	if counted.read > limit {
		return 0, fmt.Errorf("the tracker's interactions log is larger than the %d bytes this reads, so what it holds cannot be counted", limit)
	}
	return changes, nil
}

// countingReader reports how much was actually read, which is what tells a
// bounded read apart from one that stopped at its bound.
type countingReader struct {
	reader io.Reader
	read   int
}

func (c *countingReader) Read(buffer []byte) (int, error) {
	read, err := c.reader.Read(buffer)
	c.read += read
	return read, err
}

// maxSingleLineBytes bounds a folded line. It is what keeps a listing a listing:
// a reviewer's verdict and a Git failure are both as long as whoever wrote them
// made them, and neither is allowed to wrap across a terminal.
const maxSingleLineBytes = 160

// singleLine folds a command's own output into one line and bounds it, so a Git
// failure stays a clause inside the freshness line rather than becoming several
// lines of its own, and a recorded reason stays one row of a listing. The cut
// falls on a rune boundary and is marked, because what is folded here is prose
// somebody wrote — this repository's own em dashes among it — and half a rune is
// not a shorter reason but a broken one.
func singleLine(value string) string {
	return oneline.Fold(value, maxSingleLineBytes)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// feedbackRepairBudget spends the attempt a repair from feedback costs, against
// the same per-item record and the same configured caps as every other triage
// spend, so what the development manager records and what `yoyo status` reports
// can never be two numbers.
type feedbackRepairBudget struct {
	store *runstate.TriageStore
	caps  runstate.TriageCaps
}

func (b feedbackRepairBudget) RecordFeedbackRepair(ctx context.Context, workItemID, runID string, at time.Time) (runstate.TriageCounters, error) {
	return b.store.RecordFeedbackRepair(ctx, workItemID, runID, at, b.caps)
}

// feedbackRepairerFrom is the decision to repair an item from feedback on a
// tracked pull request, and the carrying out of it, over the parts the rest of
// the harness uses: the same run store, the same tracker, the same forge client
// the forge check reads feedback with, the same intake hold, and the pipeline a
// run starts through.
func feedbackRepairerFrom(parts components) orchestrator.TeamFeedbackRepairer {
	return orchestrator.TeamFeedbackRepairer{
		Runs:  parts.store,
		Items: parts.tracker(),
		Feedback: publish.GitHub{
			Runner:       parts.runner,
			Dir:          parts.repository,
			Remote:       parts.config.Execution.Remote,
			PushRemote:   parts.config.Execution.PushRemote,
			RedactValues: parts.redactValues,
		},
		Budget:   feedbackRepairBudget{store: parts.store.Triage(), caps: orchestrator.TriageCaps(parts.config.Execution, parts.config.Triage)},
		Intake:   parts.intake,
		MayStart: parts.mayStart(),
		Gates:    parts.store,
		Capacity: parts.config.Execution.MaxConcurrentDevelopers,
		Start: func(ctx context.Context, workItemID string, selection runstate.Selection) (orchestrator.Outcome, error) {
			pipeline := pipelineFrom(parts)
			pipeline.Selection = selection
			return pipeline.Run(ctx, workItemID)
		},
		Clock: execution.RealClock{},
	}
}

// conversationFeedbackRepairs wires her decision to repair an item from feedback
// on a tracked pull request, for the development manager's conversation and no
// other.
func conversationFeedbackRepairs(parts components, role domain.AgentRole) chat.FeedbackRepairs {
	if role != domain.RoleDevelopmentManager || parts.store == nil {
		return nil
	}
	return conversationFeedbackRepairer{repairer: feedbackRepairerFrom(parts)}
}

type conversationFeedbackRepairer struct {
	repairer orchestrator.TeamFeedbackRepairer
}

func (c conversationFeedbackRepairer) Decide(ctx context.Context, request chat.FeedbackRepairRequest) (chat.FeedbackRepairDecided, error) {
	decided, err := c.repairer.Decide(ctx, orchestrator.TeamFeedbackRepairRequest{
		PullRequest: request.PullRequest, FeedbackID: request.FeedbackID, WorkItemID: request.WorkItemID, Reason: request.Reason,
		DecidedBy: request.DecidedBy, Conversation: request.Conversation, Turn: request.Turn,
	})
	if err != nil {
		return chat.FeedbackRepairDecided{}, err
	}
	return chat.FeedbackRepairDecided{RunID: decided.RunID}, nil
}

// readKeptDecisions is every decision kept on a held document while its writer
// was mid-turn, or none where nothing is wired to read them.
func (g conversationGround) readKeptDecisions() ([]runstate.KeptDocumentDecision, error) {
	if g.keptDecisions == nil {
		return nil, nil
	}
	return g.keptDecisions()
}
