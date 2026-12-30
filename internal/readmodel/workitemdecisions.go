package readmodel

// What a work item that needs a decision asks: who decides, the question, what
// raised it, and each choice with what follows from it
// (docs/designs/every-work-item-and-its-state.md). The question comes from the
// kind of stop the run's record names, and this file is the one place the words
// are written, so the work items page, its card and `yoyo status` say the same.
//
// A kind of stop with no words here is shown as one, saying what is known and
// that the choices are not recorded, and TestEveryKindOfStopHasItsQuestion fails
// until somebody writes them.

import (
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxHappenedBytes bounds the record's own account on a card.
const maxHappenedBytes = 1500

// WorkItemDecision is one decision an item waits for.
type WorkItemDecision struct {
	// Decider is who decides, as a sentence: "The development manager decides".
	Decider string `json:"decider"`
	// Asks is the question, in one or two sentences.
	Asks string `json:"asks"`
	// Happened is what raised it: the kind of stop, then the record's own words.
	Happened string `json:"happened"`
	// Choices is what can be decided, and ChoicesSay is said where none is recorded.
	Choices    []WorkItemChoice `json:"choices,omitempty"`
	ChoicesSay string           `json:"choices_say,omitempty"`
	// Since is when the decision came to be owed, absent where nothing recorded it.
	Since *time.Time `json:"since,omitempty"`
}

// WorkItemChoice is one thing that can be decided, and what follows from it.
type WorkItemChoice struct {
	Name    string `json:"name"`
	Follows string `json:"follows"`
}

// Says is who decides and the question, as a status line ends on them.
func (d WorkItemDecision) Says() string { return d.Decider + ": " + d.Asks }

// The decisions that no stop class names.
const (
	decisionHandedBack   runstate.StopClass = "handed-back-by-the-queue"
	decisionTwoVersions  runstate.StopClass = "two-versions"
	decisionStillGoing   runstate.StopClass = "recorded-as-going"
	decisionSuperseded   runstate.StopClass = "stopped-as-superseded"
	decisionNotMerged    runstate.StopClass = "published-not-merged"
	decisionNotFinished  runstate.StopClass = "merged-not-finished"
	decisionNotCarried   runstate.StopClass = "decision-not-carried-out"
	decisionPassedOn     runstate.StopClass = "passed-on"
	decisionEndedNoCause runstate.StopClass = "ended-with-no-cause"
)

// decisionKinds is every kind of stop a decision can be about.
func decisionKinds() []runstate.StopClass {
	return append(runstate.StopClasses(), decisionHandedBack, decisionTwoVersions, decisionStillGoing, decisionSuperseded,
		decisionNotMerged, decisionNotFinished, decisionNotCarried, decisionPassedOn, decisionEndedNoCause)
}

var (
	carryOn    = WorkItemChoice{"Carry on with the same run", "The developer goes on from the change the run kept, if it is still there. This uses one of the extra tries the item is allowed."}
	runAgain   = WorkItemChoice{"Run the item again", "A new run starts the item, from the kept change where its branch is still there. An item is allowed few of these."}
	changeItem = WorkItemChoice{"Change or split the item", "The item is rewritten or broken into smaller pieces, and those are done instead."}
	waitFor    = WorkItemChoice{"Wait", "Nothing runs until a set time, or until another item is finished. Then the question is asked again."}
	passOn     = WorkItemChoice{"Pass the question on", "The Lead Product Manager answers what the item is for, or the architect how it is built. The item is held until then."}
	mergeAgain = WorkItemChoice{"Ask for the merge again", "GitHub is asked once more to merge the change already approved. Nothing is written again."}
	closeIt    = WorkItemChoice{"Close or retire the item", "Nothing more is done on it, and the change the run kept is not used."}
)

// decisionWords is what one kind of stop is described in.
type decisionWords struct {
	happened string
	asks     string
	choices  []WorkItemChoice
}

// wordsByKind is the words for each kind of stop. Kinds that leave the same
// question share it.
var wordsByKind = func() map[runstate.StopClass]decisionWords {
	words := map[runstate.StopClass]decisionWords{}
	write := func(happened, asks string, choices []WorkItemChoice, kinds ...runstate.StopClass) {
		for _, kind := range kinds {
			words[kind] = decisionWords{happened, asks, choices}
		}
	}
	cause := func(causes ...runstate.EnvironmentalCause) []runstate.StopClass {
		kinds := make([]runstate.StopClass, 0, len(causes))
		for _, each := range causes {
			kinds = append(kinds, each.StopClass())
		}
		return kinds
	}

	write("The project's checks did not pass on the change.",
		"The checks did not pass. Should the developer try again on this change, or should the item start over or change?",
		[]WorkItemChoice{carryOn, runAgain, changeItem, passOn}, runstate.StopChecks)
	write("The project's checks ran out of time before they finished.",
		"The checks ran out of time. Should they be tried again on this change, or should the item change?",
		[]WorkItemChoice{carryOn, runAgain, waitFor, changeItem},
		append(cause(runstate.CauseCheckStageBound, runstate.CauseCheckTimeLimit), runstate.StopCheckTimeout)...)
	write("The reviewer did not approve the change.",
		"The reviewer did not approve the change. Should the developer answer the findings, or should the item start over or change?",
		[]WorkItemChoice{carryOn, runAgain, changeItem, passOn}, runstate.StopReview)
	write("The developer used every try the run was given, and the change was still not accepted.",
		"Every try the run had is used. Is the change worth another try, or is the item itself wrong?",
		[]WorkItemChoice{carryOn, runAgain, changeItem, passOn}, runstate.StopRepairBudget)
	write("The change is too large for a reviewer to be shown all of it.",
		"The change is too large to review whole. Should the item be split, or should the developer make the change smaller?",
		[]WorkItemChoice{changeItem, carryOn, passOn}, runstate.StopReviewBound)
	write("The approved change could not be put on the target branch, because other changes landed first or clashed with it.",
		"The approved change could not be put on the target branch. Should the run bring it up to date and try again, or should the item start over?",
		[]WorkItemChoice{carryOn, runAgain, waitFor},
		append(cause(runstate.CauseDivergedTarget, runstate.CauseQueuedHeadBehind, runstate.CausePersonMergeBehind, runstate.CauseMergeQueueBehind, runstate.CauseReplayKilled),
			runstate.StopIntegration, runstate.StopIntegrationBudget, runstate.StopIntegrationPolicy, runstate.StopPromotionWait, runstate.StopLostRaces)...)
	write("The change was approved, and it could not be published or merged on GitHub.",
		"The change could not be merged on GitHub. Should the merge be asked for again, or does something have to be put right first?",
		[]WorkItemChoice{mergeAgain, waitFor, runAgain, passOn},
		append(cause(runstate.CauseMergeQueueHeld, runstate.CauseMergeQueueReleased, runstate.CauseMergeQueueFull, runstate.CauseRemoteAuthRefused),
			runstate.StopPublish, runstate.StopForgeQueueRequired, decisionNotMerged)...)
	write("The work was done, and the harness could not finish tidying up or recording it.",
		"The work was done but not tidied up or recorded. Does it stand, or is there more to do on the item?",
		[]WorkItemChoice{closeIt, runAgain, waitFor}, runstate.StopCleanup, runstate.StopRecording, decisionNotFinished)
	write("The AI session or the process doing the work ended before the work was finished. Nobody judged the change.",
		"The run was cut off before its work was judged. Should it carry on from what it kept, or should the item start again?",
		[]WorkItemChoice{carryOn, runAgain, waitFor, changeItem},
		append(cause(runstate.CauseTransportFailure, runstate.CauseProcessVanished, runstate.CauseHandbackMissingChange),
			runstate.StopProvider, runstate.StopProviderIdle, runstate.StopProviderBudget, runstate.StopRelaunchBudget, runstate.StopReviewBudget)...)
	write("The work outgrew a size limit on what one run may read or record.",
		"The run reached a size limit. Should the item be split into smaller pieces, or tried again as it is?",
		[]WorkItemChoice{changeItem, runAgain, passOn}, runstate.StopContextBound, runstate.StopStateBound, runstate.StopEventBound)
	write("The AI provider's usage limit, or the account the run used, stopped it.",
		"The AI provider would not go on with the run. Is there room to carry on now, or should the item wait?",
		[]WorkItemChoice{carryOn, waitFor, runAgain},
		append(cause(runstate.CauseUsageWindow), runstate.StopUsagePause, runstate.StopDeveloperAccount, runstate.StopReviewAccount)...)
	write("The run was stopped, or its process ended, before the work was finished. Nobody judged the change.",
		"The run was stopped before it finished. Should it carry on, start again, or be left?",
		[]WorkItemChoice{carryOn, runAgain, waitFor, closeIt},
		runstate.StopOperator, runstate.StopManager, runstate.StopCancelled, runstate.StopRedeploy, runstate.StopDeadClaim, runstate.StopRecoveryWindow)
	write("Something on the machine stopped the run, not the change it was making.",
		"Something on the machine stopped the run. Is that put right, so that the run can carry on, or should the item wait?",
		[]WorkItemChoice{carryOn, runAgain, waitFor},
		append(cause(runstate.CauseDirtyPrimary, runstate.CauseWorktreeCheckoutKilled, runstate.CauseSandboxSpawnFailure, runstate.CauseStaleBinaryDispatch,
			runstate.CauseDeveloperSettingsNotApplied, runstate.CauseNoCheckRan, runstate.CauseInstallUnavailable, runstate.CauseInstallNeverWorked,
			runstate.CauseGitLockHeld, runstate.CauseEnvironmentsMissing, runstate.CauseEarlierAttemptRunning, runstate.CauseMachineCouldNotStart),
			runstate.StopOutside, runstate.StopHarness)...)
	write("Tests this change did not touch are failing on the target branch too.",
		"The target branch itself is failing its tests. Should the item wait until that is fixed, or carry on now?",
		[]WorkItemChoice{waitFor, carryOn, runAgain}, runstate.StopBaseFailing)
	write("A role said the item cannot be done as it is written.",
		"The item cannot be done as it is written. Should it be changed or split, or go back to the queue as it now reads?",
		[]WorkItemChoice{changeItem, {"Put it back in the queue", "The item starts again from the target branch once it is released, and what the last run left is not used."}, runAgain, passOn},
		runstate.StopEscalated)
	write("The developer stopped because the item needs a design question answered first.",
		"A design question has to be answered first. Should the item wait for the architect's answer, or be changed so that it needs none?",
		[]WorkItemChoice{waitFor, changeItem}, runstate.StopNeedsDesign)
	write("The run's record does not say what stopped it.",
		"The run stopped, and its record does not say why. Should it carry on, or should the item start again or change?",
		[]WorkItemChoice{carryOn, runAgain, changeItem, passOn}, runstate.StopUnknown, decisionEndedNoCause)

	write("The merge queue could not merge the approved change and gave it back.",
		"The merge queue gave the approved change back. Should the run put it right, or should the item start over or wait?",
		[]WorkItemChoice{carryOn, runAgain, waitFor, changeItem}, decisionHandedBack)
	write("Two machines changed this item in ways that cannot be put together.",
		"Two machines hold different versions of this item. Which one stands?",
		[]WorkItemChoice{{"Keep the version on this machine", "The next check of GitHub writes it over the shared one, and the item is free again."},
			{"Keep the shared version", "The next check of GitHub writes it over the one on this machine, and the item is free again."}}, decisionTwoVersions)
	write("The run's record says it is still going, and nothing is working on it.",
		"The run reads as going, and nothing is working on it. Should it be stopped, or left for the harness to take up again?",
		[]WorkItemChoice{{"Stop the run", "The run ends and keeps its change, and what happens to the item is decided from there."}, waitFor}, decisionStillGoing)
	write("The development manager stopped the run because other work takes its place. Its change is still kept.",
		"Other work took this run's place. Should the item be closed, or is there still something to do on it?",
		[]WorkItemChoice{closeIt, runAgain, changeItem}, decisionSuperseded)
	write("The harness could not carry out what was last decided about the run.",
		"The last decision could not be carried out. What should happen to the item instead?",
		[]WorkItemChoice{carryOn, runAgain, waitFor, changeItem}, decisionNotCarried)
	write("The development manager could not settle the stopped run and passed the question on.",
		"The development manager passed this stopped run on. What should happen to the item?",
		[]WorkItemChoice{{"Answer and hand it back", "The development manager decides about the run with that answer."}, changeItem, closeIt}, decisionPassedOn)
	return words
}()

// decisionOf is the decision about one kind of stop: who makes it, the words
// for the kind, and the record's own account under them.
func decisionOf(kind runstate.StopClass, decider ownership.Mover, recorded string, since time.Time) *WorkItemDecision {
	decision := &WorkItemDecision{Decider: moverName(decider) + " decides"}
	if decider.IsOperator() {
		decision.Decider = "You decide"
	}
	if words, written := wordsByKind[kind]; written {
		decision.Asks, decision.Happened, decision.Choices = words.asks, words.happened, words.choices
	} else {
		decision.Asks = "What should happen to the item? No question is written for this kind of stop."
		decision.Happened = "The run stopped. Its record gives the cause as " + runstate.StopCauseShown(kind) + "."
		decision.ChoicesSay = "The choices are not recorded."
	}
	if recorded = oneline.Fold(recorded, maxHappenedBytes); recorded != "" {
		decision.Happened += " The record says: " + recorded
	}
	if !since.IsZero() {
		at := since.UTC()
		decision.Since = &at
	}
	return decision
}

// stopRecorded is a stopped run's own account of its stop, without the stored
// name of the cause, which the words above say.
func stopRecorded(run runstate.State) string {
	for _, words := range []string{run.EscalationReason(), run.Failure, run.Blocker, run.PublishFailure, run.CleanupFailure, run.CompletionRecordingFailure} {
		if words = strings.TrimSpace(words); words != "" {
			return words
		}
	}
	return ""
}

// stopKind is the kind of stop a run ended in, as its record names it.
func stopKind(run runstate.State) runstate.StopClass {
	switch class := run.RecordedStopClass(); {
	case !run.Status.Terminal():
		return decisionStillGoing
	case run.Escalated():
		return runstate.StopEscalated
	case outstandingPublication(run) && mergeConfirmed(run):
		return decisionNotFinished
	case outstandingPublication(run):
		return decisionNotMerged
	case class == "":
		return decisionEndedNoCause
	default:
		return class
	}
}

// decisionAboutHold is the decision an undecided hold waits for. decision is
// the last one recorded about its run, where decided says there is one.
func (p *workItemPlacer) decisionAboutHold(item string, hold backlog.Hold, decision runstate.TriageDecision, decided bool) *WorkItemDecision {
	owner := ownership.Resolve(ownership.KindHeldWork, ownership.Record{}).Owner
	if hold.MergeQueueHandedBack {
		return decisionOf(decisionHandedBack, owner, hold.Reason, hold.Since)
	}
	if hold.RunID == "" {
		// The one hold with no run is over two machines' versions of the item.
		return decisionOf(decisionTwoVersions, owner, hold.Reason, hold.Since)
	}
	run, known := p.run(hold.RunID)
	if !known {
		return decisionOf(runstate.StopUnknown, owner, hold.Reason, hold.Since)
	}
	kind, recorded := stopKind(run), stopRecorded(run)
	if decided {
		if passedTo, passed := p.passedTo(item, decision); passed {
			return decisionOf(decisionPassedOn, passedTo, decision.Reason, decision.DecidedAt)
		}
		if counters, problem := p.triage(item); problem == "" {
			if refused, found := counters.RefusedCarryOutAbout(hold.RunID, decision, true); found {
				return decisionOf(decisionNotCarried, owner, hold.Reason, refused.RefusedAt)
			}
		}
		if decision.Decision == runstate.TriageDecisionStop {
			return decisionOf(decisionSuperseded, owner, hold.Reason, hold.Since)
		}
	}
	if recorded == "" {
		recorded = hold.Reason
	}
	return decisionOf(kind, owner, recorded, hold.Since)
}

// passedTo is who the development manager passed a stopped run to, and false
// where it is still that role's. The operator is named only where the needs
// line already names them for the item, so an escalation that has ended, or
// gave no reason only they can act on, is not said to be theirs.
func (p *workItemPlacer) passedTo(item string, decision runstate.TriageDecision) (ownership.Mover, bool) {
	if decision.Decision != runstate.TriageDecisionEscalate {
		return "", false
	}
	if decision.EscalatedTo.Valid() {
		return ownership.MoverOf(decision.EscalatedTo), true
	}
	for _, entry := range p.standing.NeedsHuman {
		if entry.WorkItemID == item && entry.OperatorAction != nil && entry.Ownership.Owner.IsOperator() {
			return entry.Ownership.Owner, true
		}
	}
	return "", false
}
