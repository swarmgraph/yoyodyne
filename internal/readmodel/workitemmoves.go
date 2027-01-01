package readmodel

// The moves a work item may make between the states and details of
// workitemstates.go, and what in the code leads to each
// (docs/designs/every-work-item-and-its-state.md, under "How items move" and
// "The state diagram, and keeping it true"). The list is what the page behind
// "What the states mean" says in words, what its picture is held to
// (internal/dashboard/states_test.go), and what the maintenance pass compares
// each item with (workitemmoved.go).

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// WorkItemMoveKey names one move, as the picture marks it.
type WorkItemMoveKey string

// WorkItemMove is one listed move. From and To are the names of the states or
// details it leaves and reaches, and Says what causes it.
type WorkItemMove struct {
	Key  WorkItemMoveKey `json:"key"`
	From string          `json:"from"`
	To   string          `json:"to"`
	Says string          `json:"says"`

	from, to []itemPlace
}

// itemPlace is an end of a move: a main state, or one detail within it where
// Detail is set.
type itemPlace struct {
	State  WorkItemStateKey
	Detail WorkItemDetailKey
}

// workItemCreated is where an item is before it is filed. No item is ever shown
// in it.
const workItemCreated WorkItemStateKey = "created"

var (
	placeCreated    = itemPlace{State: workItemCreated}
	placeHeldBack   = itemPlace{State: WorkItemHeldBack}
	placeReady      = itemPlace{State: WorkItemReady}
	placeWorkedOn   = itemPlace{State: WorkItemWorkedOn}
	placeStopped    = itemPlace{State: WorkItemStopped}
	placeApproved   = itemPlace{State: WorkItemApproved}
	placeMerged     = itemPlace{State: WorkItemMerged}
	placeNotMerged  = itemPlace{State: WorkItemNotMerged}
	placeUnreadable = itemPlace{State: WorkItemHeldBack, Detail: DetailUnreadable}
)

// workItemMoves is the list. A move between two details is listed only within
// one state; an item that cannot be read is a place of its own.
var workItemMoves = func() []WorkItemMove {
	at := func(places ...itemPlace) []itemPlace { return places }
	in := func(state WorkItemStateKey, details ...WorkItemDetailKey) []itemPlace {
		places := make([]itemPlace, 0, len(details))
		for _, detail := range details {
			places = append(places, itemPlace{state, detail})
		}
		return places
	}
	run := func(details ...WorkItemDetailKey) []itemPlace { return in(WorkItemWorkedOn, details...) }
	queue := func(detail WorkItemDetailKey) []itemPlace { return in(WorkItemApproved, detail) }
	anyStep := run(DetailStarting, DetailDeveloping, DetailChecksHere, DetailChecksGitHub, DetailAnswered, DetailInReview, DetailRepair)
	open := at(placeHeldBack, placeReady, placeWorkedOn, placeStopped, placeApproved)
	all := append(append(at(), open...), placeMerged, placeNotMerged)

	moves := []WorkItemMove{
		{Key: "filed-held", from: at(placeCreated), to: at(placeHeldBack), Says: "The item is filed, and something holds it."},
		{Key: "filed-ready", from: at(placeCreated), to: at(placeReady), Says: "The item is filed, and nothing holds it."},
		{Key: "hold-ends", from: at(placeHeldBack), to: at(placeReady), Says: "What held it ends."},
		{Key: "held", from: at(placeReady), to: at(placeHeldBack), Says: "Something holds it."},
		{Key: "started-by-name", from: at(placeHeldBack), to: at(placeWorkedOn), Says: "A person names it for a run although it is held."},
		{Key: "stop-remains", from: at(placeHeldBack), to: at(placeStopped), Says: "It is unparked, or its last smaller piece closes, and its stopped run still needs an answer."},
		{Key: "slot-takes-it", from: at(placeReady), to: at(placeWorkedOn), Says: "A developer slot takes it."},
		{Key: "given-back", from: at(placeWorkedOn), to: at(placeReady), Says: "A start that did not take hold is given back, to be tried again."},
		{Key: "stops", from: at(placeWorkedOn), to: at(placeStopped), Says: "The run stops."},
		{Key: "carried-on", from: at(placeStopped), to: at(placeWorkedOn), Says: "The harness carries the run on, or runs the item again."},
		{Key: "parked-or-split", from: at(placeStopped), to: at(placeHeldBack), Says: "It is parked or split, or something else holds it once the stop is settled."},
		{Key: "settled", from: at(placeStopped), to: at(placeReady), Says: "The stop is settled and nothing else holds it: its design lands, its raise is retired, or the cause of a failed start has cleared."},
		{Key: "approved", from: at(placeWorkedOn), to: at(placeApproved), Says: "The reviewer approves the change."},
		{Key: "lands-directly", from: at(placeWorkedOn), to: at(placeMerged), Says: "The change lands in a project with no merge queue."},
		{Key: "handed-back-and-repaired", from: at(placeApproved), to: at(placeWorkedOn), Says: "The change is handed back and repaired."},
		{Key: "cannot-land", from: at(placeApproved), to: at(placeStopped), Says: "The approved change cannot land, and its run stops."},
		{Key: "lands", from: at(placeApproved), to: at(placeMerged), Says: "The change lands and finishes the item."},

		{Key: "rest-is-left", from: at(placeApproved), to: at(placeHeldBack), Says: "The change lands but does not finish the item, which is parked or waits for the rest; or the change was handed back and the development manager decides to split the item."},
		{Key: "hand-back-remains", from: at(placeHeldBack), to: at(placeApproved), Says: "Its last smaller piece closes, and the change the merge queue handed back still holds it."},
		{Key: "put-back-in-the-queue", from: at(placeStopped), to: at(placeApproved), Says: "An approved change that was set aside is put back in the merge queue."},
		{Key: "marked-by-hand", from: at(placeHeldBack, placeReady), to: at(placeWorkedOn), Says: "Somebody marks it as taken by hand; or, for an item so marked, its last open piece closes, or it is no longer parked, done in a role's conversation, in need of a design, or in need of a step only the operator can take."},
		{Key: "mark-by-hand-gives-way", from: at(placeWorkedOn), to: at(placeHeldBack, placeReady), Says: "The mark that it is taken by hand is cleared, or an item so marked gains an open piece, is parked, is given to a role's conversation, or comes to need a design or a step only the operator can take."},
		{Key: "lands-directly-unfinished", from: at(placeWorkedOn), to: at(placeHeldBack), Says: "In a project with no merge queue, the change lands but does not finish the item, which is parked or waits for the rest."},
		{Key: "done-by-other-work", from: at(placeHeldBack, placeReady, placeStopped), to: at(placeMerged), Says: "Another item's landed change, or a landed document, did its work."},
		{Key: "reopened", from: at(placeMerged, placeNotMerged), to: at(placeHeldBack, placeReady), Says: "Somebody opens it again."},
		{Key: "reopened-still-held", from: at(placeMerged, placeNotMerged), to: at(placeStopped, placeApproved), Says: "Somebody opens it again, and its stopped run or its approved change still holds it."},
		{Key: "cannot-be-read", From: "Any state", from: all, to: at(placeUnreadable), Says: "A record the item's state rests on can no longer be read."},
		{Key: "read-again", To: "any state", from: at(placeUnreadable), to: all, Says: "The record can be read again, and the item is shown where it is."},
		{Key: "retired", From: "Any state but merged (6)", from: open, to: at(placeNotMerged), Says: "It is retired, or done with no merge on record."},

		{Key: "developer-starts", from: run(DetailStarting), to: run(DetailDeveloping), Says: "The run is set up, and the developer begins."},
		{Key: "checked-here", from: run(DetailDeveloping), to: run(DetailChecksHere), Says: "The developer hands the change over, and the project's checks run on this machine."},
		{Key: "sent-to-github", from: run(DetailDeveloping, DetailChecksHere), to: run(DetailChecksGitHub), Says: "The change is pushed for GitHub to check."},
		{Key: "github-answers", from: run(DetailChecksGitHub), to: run(DetailAnswered), Says: "GitHub finishes, or the wait runs past its limit."},
		{Key: "reviewed", from: run(DetailChecksHere), to: run(DetailInReview), Says: "The checks here pass, and a reviewer reads the change."},
		{Key: "answer-passes", from: run(DetailAnswered), to: run(DetailInReview), Says: "GitHub's checks passed, and a reviewer reads the change."},
		{Key: "answer-fails", from: run(DetailAnswered), to: run(DetailRepair), Says: "GitHub's checks did not pass, and the developer puts the change right."},
		{Key: "check-fails", from: run(DetailChecksHere), to: run(DetailRepair), Says: "A check here fails, or the change conflicts with main."},
		{Key: "changes-asked", from: run(DetailInReview), to: run(DetailRepair), Says: "The reviewer asks for changes."},
		{Key: "checked-again", from: run(DetailRepair), to: run(DetailChecksHere, DetailChecksGitHub), Says: "The developer hands over the repaired change, and it is checked again."},
		{Key: "run-takes-over", from: run(DetailByHand), to: run(DetailStarting), Says: "A run takes an item marked as taken by hand."},
		{Key: "pauses", From: "Any step of a run", from: anyStep, to: run(DetailPaused), Says: "The run waits for something outside it."},
		{Key: "goes-on", To: "the step it was at", from: run(DetailPaused), to: anyStep, Says: "What it waited for is over."},
		{Key: "queue-takes-it-up", from: queue(DetailInQueue), to: queue(DetailLanding), Says: "The merge queue reaches the change."},
		{Key: "queue-hands-back", from: queue(DetailLanding), to: queue(DetailHandedBack), Says: "The merge queue could not merge the change, and gives it back."},
	}
	for index := range moves {
		move := &moves[index]
		if move.From == "" {
			move.From = upperFirst(placeNames(move.from))
		}
		if move.To == "" {
			move.To = placeNames(move.to)
		}
	}
	return moves
}()

// WorkItemMoves is every listed move, those between main states first.
func WorkItemMoves() []WorkItemMove {
	return append([]WorkItemMove(nil), workItemMoves...)
}

// placeNames is the ends of a move in words: "held back (1) or ready (2)". A
// detail is given its name as the list has it.
func placeNames(places []itemPlace) string {
	names := make([]string, 0, len(places))
	for _, place := range places {
		names = append(names, place.name())
	}
	if last := len(names) - 1; last > 0 {
		return strings.Join(names[:last], ", ") + " or " + names[last]
	}
	return names[0]
}

func (p itemPlace) name() string {
	switch p {
	case placeCreated:
		return "not filed yet"
	case placeUnreadable:
		return "cannot be read (1)"
	}
	for _, state := range WorkItemStates() {
		if state.Key != p.State {
			continue
		}
		for _, detail := range state.Details {
			if detail.Key == p.Detail {
				return detail.Name
			}
		}
		if state.Number == 0 {
			return state.Short + " with no merge recorded"
		}
		return fmt.Sprintf("%s (%d)", state.Short, state.Number)
	}
	return string(p.State)
}

func upperFirst(words string) string {
	first, size := utf8.DecodeRuneInString(words)
	return string(unicode.ToUpper(first)) + words[size:]
}

// itemLead is where one kind of thing the code can do leaves an item: the
// details it is then shown in, and the moves it makes.
type itemLead struct {
	details []WorkItemDetailKey
	moves   []WorkItemMoveKey
}

// itemLeads is, for each kind the code has a closed list of, where it leads. A
// kind missing here fails TestEveryKindThatMovesAnItemSaysWhereItLeads, so a
// change that adds one has to say which state or move it is, and the list and
// the picture then have to have it.
type itemLeads struct {
	phases     map[runstate.Phase]itemLead
	stops      map[runstate.StopClass]itemLead
	decisions  map[string]itemLead
	landings   map[string]itemLead
	handBacks  map[runstate.MergeQueueContinuation]itemLead
	holds      map[backlog.HoldKind]itemLead
	passedOver map[runstate.PassedOverClass]itemLead
}

var workItemLeads = func() itemLeads {
	shown := func(details ...WorkItemDetailKey) itemLead { return itemLead{details: details} }
	by := func(moves ...WorkItemMoveKey) itemLead { return itemLead{moves: moves} }
	both := func(details, moves itemLead) itemLead { return itemLead{details.details, moves.moves} }

	leads := itemLeads{stops: map[runstate.StopClass]itemLead{
		runstate.StopEscalated:   both(shown(DetailCannotBeMet), by("stops")),
		runstate.StopNeedsDesign: both(shown(DetailDesignFirst), by("stops")),
		// The work landed; only what is left of the run is untidy.
		runstate.StopCleanup: by("lands", "lands-directly"),
	}}
	stop := func(lead itemLead, kinds ...runstate.StopClass) {
		for _, kind := range kinds {
			leads.stops[kind] = lead
		}
	}
	caused := func(lead itemLead, causes ...runstate.EnvironmentalCause) {
		for _, cause := range causes {
			stop(lead, cause.StopClass())
		}
	}
	undecided := both(shown(DetailNeedsDecision), by("stops"))
	stop(undecided, runstate.StopChecks, runstate.StopReview, runstate.StopIntegration, runstate.StopPublish, runstate.StopRecording,
		runstate.StopProvider, runstate.StopOutside, runstate.StopCancelled, runstate.StopHarness, runstate.StopUnknown, runstate.StopCheckTimeout,
		runstate.StopProviderIdle, runstate.StopProviderBudget, runstate.StopRelaunchBudget, runstate.StopRepairBudget, runstate.StopIntegrationBudget,
		runstate.StopPromotionWait, runstate.StopUsagePause, runstate.StopOperator, runstate.StopManager, runstate.StopRedeploy, runstate.StopDeadClaim,
		runstate.StopDeveloperAccount, runstate.StopReviewAccount, runstate.StopContextBound, runstate.StopStateBound, runstate.StopEventBound,
		runstate.StopIntegrationPolicy, runstate.StopRecoveryWindow, runstate.StopReviewBound, runstate.StopLostRaces, runstate.StopReviewBudget,
		runstate.StopBaseFailing, runstate.StopForgeQueueRequired)
	caused(undecided, runstate.CauseHandbackMissingChange, runstate.CauseDirtyPrimary, runstate.CauseWorktreeCheckoutKilled,
		runstate.CauseSandboxSpawnFailure, runstate.CauseStaleBinaryDispatch, runstate.CauseTransportFailure, runstate.CauseProcessVanished,
		runstate.CauseUsageWindow, runstate.CauseReplayKilled, runstate.CauseDivergedTarget, runstate.CauseRemoteAuthRefused,
		runstate.CauseCheckStageBound, runstate.CauseDeveloperSettingsNotApplied, runstate.CauseCheckTimeLimit, runstate.CauseNoCheckRan,
		runstate.CauseInstallUnavailable, runstate.CauseInstallNeverWorked, runstate.CauseGitLockHeld, runstate.CauseEnvironmentsMissing,
		runstate.CauseEarlierAttemptRunning, runstate.CauseMachineCouldNotStart)
	// These stop a change that stood approved.
	caused(both(shown(DetailNeedsDecision), by("cannot-land")), runstate.CauseQueuedHeadBehind, runstate.CausePersonMergeBehind,
		runstate.CauseMergeQueueBehind, runstate.CauseMergeQueueHeld, runstate.CauseMergeQueueReleased, runstate.CauseMergeQueueFull)

	landing := both(shown(DetailLanding), by("approved", "lands-directly"))
	leads.phases = map[runstate.Phase]itemLead{
		runstate.PhaseDeveloping:  shown(DetailDeveloping, DetailRepair, DetailPaused),
		runstate.PhaseChecking:    shown(DetailChecksHere, DetailChecksGitHub, DetailAnswered, DetailPaused),
		runstate.PhaseReviewing:   shown(DetailInReview, DetailPaused),
		runstate.PhaseIntegrating: landing,
		runstate.PhaseCompleting:  landing,
		runstate.PhaseCleaningUp:  landing,
		runstate.PhaseComplete:    landing,
	}
	leads.decisions = map[string]itemLead{
		runstate.TriageDecisionRepair:           both(shown(DetailDecided), by("carried-on", "handed-back-and-repaired")),
		runstate.TriageDecisionRerun:            both(shown(DetailDecided), by("carried-on")),
		runstate.TriageDecisionRescope:          both(shown(DetailCovered), by("parked-or-split", "rest-is-left")),
		runstate.TriageDecisionRearm:            shown(DetailDecided, DetailLanding),
		runstate.TriageDecisionWait:             shown(DetailWaitsDecided, DetailHandedBack),
		runstate.TriageDecisionEscalate:         shown(DetailNeedsDecision),
		runstate.TriageDecisionStop:             by("stops"),
		runstate.TriageDecisionProceed:          shown(DetailDeveloping, DetailChecksHere, DetailInReview),
		runstate.TriageDecisionRetireRaise:      by("settled", "parked-or-split"),
		runstate.TriageDecisionRetireKeptChange: shown(DetailMerged, DetailNotMerged),
		runstate.TriageDecisionStart:            by("slot-takes-it"),
		runstate.TriageDecisionCauseCleared:     by("settled", "parked-or-split"),
	}
	leads.landings = map[string]itemLead{
		runstate.LandingDischarged:  by("lands", "lands-directly"),
		runstate.LandingEvidence:    by("rest-is-left", "lands-directly-unfinished"),
		runstate.LandingEscalate:    both(shown(DetailCannotBeMet), by("stops")),
		runstate.LandingNeedsDesign: both(shown(DetailDesignFirst), by("stops")),
	}
	handed := both(shown(DetailHandedBack), by("queue-hands-back"))
	leads.handBacks = map[runstate.MergeQueueContinuation]itemLead{
		runstate.MergeQueueContinueRepair:      both(handed, by("queue-hands-back", "handed-back-and-repaired")),
		runstate.MergeQueueBudgetExhausted:     handed,
		runstate.MergeQueueMissingPrerequisite: handed,
		runstate.MergeQueueUnattributed:        handed,
		runstate.MergeQueueReleased:            both(handed, by("queue-hands-back", "cannot-land", "put-back-in-the-queue")),
		runstate.MergeQueueLandedOutside:       by("lands"),
	}
	leads.holds = map[backlog.HoldKind]itemLead{
		backlog.HeldForAPerson:     shown(DetailNeedsDecision, DetailWaitsDecided, DetailDecided, DetailHandedBack),
		backlog.HeldForAGate:       shown(DetailPersonStep),
		backlog.HeldParked:         shown(DetailParked, DetailCannotBeMet),
		backlog.HeldForDesign:      shown(DetailNeedsDesign, DetailDesignFirst),
		backlog.HeldWaitingOn:      shown(DetailComesAfter),
		backlog.HeldInherited:      shown(DetailComesAfter),
		backlog.HeldByConversation: shown(DetailConversation),
		backlog.HeldUnread:         shown(DetailUnreadable),
		backlog.HeldCovered:        shown(DetailCovered),
		backlog.HeldByDirective:    shown(DetailInstruction),
		backlog.HeldByStall:        shown(DetailStartsHeld, DetailNotStarting),
		backlog.HeldByScheduler:    shown(DetailNoSlot, DetailSameFiles, DetailTriedAgain),
		backlog.HeldOutsideEpics:   shown(DetailOutsideEpics),
		backlog.HeldByEpicBudget:   shown(DetailOutsideEpics),
	}
	leads.passedOver = map[runstate.PassedOverClass]itemLead{
		runstate.PassedOverCarriedInConversation:   shown(DetailConversation),
		runstate.PassedOverParked:                  shown(DetailParked),
		runstate.PassedOverWaitingOnDesign:         shown(DetailNeedsDesign, DetailDesignFirst),
		runstate.PassedOverHeldForAPerson:          shown(DetailNeedsDecision, DetailDecided),
		runstate.PassedOverAwaitingDecision:        shown(DetailNeedsDecision),
		runstate.PassedOverAwaitingCarryOut:        shown(DetailDecided),
		runstate.PassedOverAwaitingWork:            shown(DetailWaitsDecided, DetailHandedBack),
		runstate.PassedOverAwaitingTime:            shown(DetailWaitsDecided, DetailHandedBack),
		runstate.PassedOverWaitingOnAPerson:        shown(DetailPersonStep),
		runstate.PassedOverWaitingOnOtherWork:      shown(DetailComesAfter),
		runstate.PassedOverAlreadyTried:            shown(DetailTriedAgain),
		runstate.PassedOverAlreadyInFlight:         by("slot-takes-it"),
		runstate.PassedOverOutsideNamedEpics:       shown(DetailOutsideEpics),
		runstate.PassedOverCoveredByChildren:       shown(DetailCovered),
		runstate.PassedOverPausedByDirective:       shown(DetailInstruction),
		runstate.PassedOverSequencedBehindWork:     shown(DetailSameFiles),
		runstate.PassedOverPrerequisiteUnmet:       shown(DetailElsewhere),
		runstate.PassedOverWaitingOnAnotherFactory: shown(DetailElsewhere),
		runstate.PassedOverLeftForAnotherSlot:      shown(DetailTriedAgain),
		runstate.PassedOverWaitingOnUsageWindow:    shown(DetailTriedAgain),
	}
	return leads
}()
