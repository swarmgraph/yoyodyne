package orchestrator

import (
	"reflect"
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// resumeShapes is every shape of in-flight run Pipeline.Run takes up again
// when it adopts one, each a predicate on the run's record alone. A run that
// matches none is reported as already existing rather than resumed.
//
// A new way for a run to pause or stop and be continued later is added here,
// and nowhere else in Pipeline.Run. TestEveryPauseMarkerIsConsideredByResumable
// fails while a pause marker on runstate.State, or a pausedFor… predicate in
// this package, is neither listed here nor named as deliberately taken up
// elsewhere, and TestResumableTakesUpEveryShape fails while a shape listed here
// has no run of its own that the test resumes.
var resumeShapes []func(runstate.State) bool

// The list is filled in at start rather than declared with its value, because
// RecoveryContinuable reads it and a shape below reads RecoveryContinuable.
func init() {
	resumeShapes = []func(runstate.State) bool{
		// The first six are resumable whatever the approval policy, because none
		// of them depends on the repair loop: a usage-limit pause has not had its
		// attempt served yet, and the rest are owed the rest of the step they
		// stopped short of. Nothing reaches the adoption while the hold, the
		// dependency or the refusal is still in force, so a run carrying one is a run whose reason
		// to wait has gone.
		pausedForUsageLimit,
		pausedForDirective,
		pausedForDependency,
		pausedForEpic,
		// A run whose review waits on the reading guard hold is continued once the
		// hold lifts (readingguard.go).
		pausedForReadingGuard,
		// A run that pushed its candidate and waits for the forge's checks is
		// continued once the forge has decided (cichecks.go).
		pausedForCIWait,
		pausedForTracker,
		pausedForOperatorHold,
		// A provider the harness stopped on time is owed the rest of the attempt
		// it was making, and a run its hosting session stopped for a redeploy is
		// owed what it was doing when the drain stopped it.
		stoppedProviderIsResumable,
		stoppedForRedeployIsResumable,
		// A run whose process died inside a developer launch on its slot's pair is
		// owed that launch settled and its operation carried on (developerrouting.go).
		// Nothing was written to say so, so a caller writing a stop for a process it
		// knows is gone still writes it on such a run (saysHowItIsContinued).
		launchInterruptedIsResumable,
		// A run put back at its checks after the check stage's time limit, and a
		// run inside its repair loop, are continued at the step their record names.
		continuedAtCheckStage,
		resumableRepair,
		// A run the development manager asked to have continued through
		// run.recover is resumable on the same terms that request was accepted on
		// (recoveryrequest.go).
		recoveryContinuationDue,
		// A run brought back from its promotion to update its head, whose hosting
		// process ended without stopping it (queuedchecks.go).
		updateLostItsHost,
	}
}

// ResumeStep is the step a run taken up again goes on from.
type ResumeStep string

const (
	// ResumeAtDevelopment makes again the developer attempt the run was owed.
	ResumeAtDevelopment ResumeStep = "developing"
	// ResumeAtChecks puts the change the run holds through its checks and then
	// its review. A run stopped at its checks or at its review goes on from
	// here, and every check that already passed on the same candidate keeps its
	// result (keptchecks.go), so an interrupted review reruns no passed check.
	ResumeAtChecks ResumeStep = "checking"
	// ResumeAtPromotion promotes an approved change, running nothing before it.
	ResumeAtPromotion ResumeStep = "integrating"
)

// resumeFrom is the one decision, over the run's saved state alone, of whether
// a run in flight may be taken up again and from which step. Every path that
// resumes a run asks it: Pipeline.Run, which `yoyo run` and the watch session
// coming back after a restart onto a new build both reach; Pipeline.Continue,
// which carries out a decided repair or continuation and the integration
// resumer's promotion; and run.recover's continue, through RecoveryContinuable
// and the shape recoveryContinuationDue. resumeRun goes on from the step it
// names, so no path picks a step its own way.
//
// A run matches when it is one of resumeShapes, or stands at the promotion the
// integration resumer made it live again for (resumableIntegration). That last
// is not one of resumeShapes because the stop a forced restart writes is what
// carries such a run to the session that comes back (saysHowItIsContinued).
func resumeFrom(state runstate.State) (ResumeStep, bool) {
	if !matchesShape(state) && (state.TeamConflict != nil || !resumableIntegration(state)) {
		return "", false
	}
	return resumeStepOf(state), true
}

// resumeStepOf is the step a run taken up again goes on from: its promotion
// where its approved change stood there, its developer attempt where it was
// owed one, and its checks otherwise — a run stopped at its checks, at its
// review, or at a review that never started.
func resumeStepOf(state runstate.State) ResumeStep {
	switch {
	case resumableIntegration(state) || redeployStoppedAtPromotion(state):
		return ResumeAtPromotion
	case state.Phase == runstate.PhaseDeveloping:
		return ResumeAtDevelopment
	default:
		return ResumeAtChecks
	}
}

// resumable reports whether a run in flight may be taken up from its record
// (resumeFrom).
func resumable(state runstate.State) bool {
	_, ok := resumeFrom(state)
	return ok
}

// saysHowItIsContinued reports whether the run's record carries something
// written to say how it is continued: one of resumeShapes other than
// launchInterruptedIsResumable. A launch interrupted by its process dying left
// nothing written, and a process still working leaves the same record, so a
// caller that writes a stop for a process it knows is gone
// (PreserveRunsOfForcedHost) asks this rather than resumable, and writes its
// stop on such a run.
func saysHowItIsContinued(state runstate.State) bool {
	return matchesShape(state, launchInterruptedIsResumable)
}

// matchesShape reports whether the run matches one of resumeShapes, leaving out
// the shapes named by except.
func matchesShape(state runstate.State, except ...func(runstate.State) bool) bool {
	// A run that resolves a team branch conflict hands its merge to the update
	// and is never a change for the pipeline to promote, so whatever paused it,
	// Run does not take it up (teambranchresolve.go).
	if state.TeamConflict != nil {
		return false
	}
	for _, shape := range resumeShapes {
		if slices.ContainsFunc(except, func(left func(runstate.State) bool) bool {
			return reflect.ValueOf(shape).Pointer() == reflect.ValueOf(left).Pointer()
		}) {
			continue
		}
		if shape(state) {
			return true
		}
	}
	return false
}
