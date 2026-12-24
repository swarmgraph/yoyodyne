package orchestrator

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// shapeName is a resume shape's function name, which is how the tests below
// key each shape.
func shapeName(shape func(runstate.State) bool) string {
	full := runtime.FuncForPC(reflect.ValueOf(shape).Pointer()).Name()
	return full[strings.LastIndex(full, ".")+1:]
}

// preservedRun is a running run with the worktree, branch, base, target and
// developer session that most shapes need, and nothing on its record saying it
// paused or stopped.
func preservedRun(phase runstate.Phase) runstate.State {
	return runstate.State{
		RunID:             "run-1",
		WorkItemID:        "item-1",
		Status:            runstate.StatusRunning,
		Phase:             phase,
		WorktreePath:      "/worktrees/item-1",
		Branch:            "yoyodyne/item-1",
		BaseCommit:        "abc123",
		TargetBranch:      "main",
		ProviderSessionID: "session-1",
	}
}

// resumableRuns is one run of each shape Pipeline.Run takes up, keyed by the
// predicate that recognizes it.
func resumableRuns() map[string]runstate.State {
	at := time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)
	runs := map[string]runstate.State{}

	usage := preservedRun(runstate.PhaseDeveloping)
	usage.ProviderSessionID = ""
	usage.UsageLimitResetsAt = &at
	runs["pausedForUsageLimit"] = usage

	directive := preservedRun(runstate.PhaseDeveloping)
	directive.DirectivePause = &runstate.DirectivePause{}
	runs["pausedForDirective"] = directive

	dependency := preservedRun(runstate.PhaseDeveloping)
	dependency.DependencyPause = &runstate.DependencyPause{}
	runs["pausedForDependency"] = dependency

	epic := preservedRun(runstate.PhaseIntegrating)
	epic.EpicWait = &runstate.EpicWait{Since: at}
	runs["pausedForEpic"] = epic

	guard := preservedRun(runstate.PhaseReviewing)
	guard.ReadingGuardWait = &runstate.ReadingGuardWait{Provider: "claude-code", Since: at}
	runs["pausedForReadingGuard"] = guard

	ciWait := preservedRun(runstate.PhaseChecking)
	ciWait.CIWait = &runstate.CIWait{}
	runs["pausedForCIWait"] = ciWait

	tracker := preservedRun(runstate.PhaseChecking)
	tracker.TrackerPause = &runstate.TrackerPause{Boundary: runstate.RetryDependencyRead}
	runs["pausedForTracker"] = tracker

	held := preservedRun(runstate.PhaseReviewing)
	held.OperatorHeldSince = &at
	runs["pausedForOperatorHold"] = held

	provider := preservedRun(runstate.PhaseReviewing)
	provider.ProviderStop = "idle"
	runs["stoppedProviderIsResumable"] = provider

	redeploy := preservedRun(runstate.PhaseChecking)
	redeploy.RedeployStop = &runstate.RedeployStop{Phase: runstate.PhaseChecking, At: at}
	runs["stoppedForRedeployIsResumable"] = redeploy

	launch := preservedRun(runstate.PhaseDeveloping)
	launch.Routing = &runstate.RunRouting{
		Developer: &runstate.RoutingSnapshot{Slot: 1, Explicit: true},
		Operations: []runstate.RoutedOperation{{
			ID: "op-1", Role: domain.RoleDeveloper, Kind: runstate.OperationDevelop,
			Attempts: []runstate.InvocationAttempt{{ID: "att-1", State: runstate.AttemptLaunched, LaunchedAt: &at}},
		}},
	}
	runs["launchInterruptedIsResumable"] = launch

	checks := preservedRun(runstate.PhaseChecking)
	checks.CheckStageContinuations = []runstate.CheckStageContinuation{{}}
	runs["continuedAtCheckStage"] = checks

	repair := preservedRun(runstate.PhaseReviewing)
	repair.RepairAttempts = 1
	runs["resumableRepair"] = repair

	recovery := preservedRun(runstate.PhaseDeveloping)
	recovery.RecoveryContinuation = &runstate.RecoveryContinuation{RequestID: "request-1", Action: runstate.RecoverContinue, Reason: "continue it", RequestedAt: at}
	runs["recoveryContinuationDue"] = recovery

	lostHost := preservedRun(runstate.PhaseReviewing)
	lostHost.IntegrationResumptions = []runstate.IntegrationResumption{{Cause: runstate.CauseQueuedHeadBehind, ResumedAt: at}}
	runs["updateLostItsHost"] = lostHost

	return runs
}

// Every shape resumable considers takes up a run of that shape, and a test run
// exists for every shape, so a shape added without one fails here.
func TestResumableTakesUpEveryShape(t *testing.T) {
	t.Parallel()
	runs := resumableRuns()
	listed := map[string]bool{}
	for _, shape := range resumeShapes {
		name := shapeName(shape)
		listed[name] = true
		run, ok := runs[name]
		if !ok {
			t.Errorf("%s is a resume shape with no run in resumableRuns that exercises it", name)
			continue
		}
		if !shape(run) {
			t.Errorf("%s does not recognize its own test run %#v", name, run)
		}
		if !resumable(run) {
			t.Errorf("resumable() = false for a run %s recognizes", name)
		}
	}
	for name := range runs {
		if !listed[name] {
			t.Errorf("resumableRuns has a run for %s, which is not one of resumeShapes", name)
		}
	}
}

// What none of the shapes recognizes is not resumed.
func TestResumableRefusesWhatNoShapeRecognizes(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)

	writePark := preservedRun(runstate.PhaseDeveloping)
	writePark.TrackerPause = &runstate.TrackerPause{Boundary: runstate.RetryTrackerWrite}

	noWorktree := preservedRun(runstate.PhaseDeveloping)
	noWorktree.WorktreePath = ""
	noWorktree.DirectivePause = &runstate.DirectivePause{}

	ended := preservedRun(runstate.PhaseDeveloping)
	ended.Status = runstate.StatusFailed
	ended.UsageLimitResetsAt = &at

	refusedRecovery := preservedRun(runstate.PhaseDeveloping)
	refusedRecovery.RecoveryContinuation = &runstate.RecoveryContinuation{Action: runstate.RecoverContinue, Refused: "no"}

	settledLaunch := preservedRun(runstate.PhaseDeveloping)
	settledLaunch.Routing = &runstate.RunRouting{
		Developer: &runstate.RoutingSnapshot{Slot: 1, Explicit: true},
		Operations: []runstate.RoutedOperation{{
			ID: "op-1", Role: domain.RoleDeveloper, Kind: runstate.OperationDevelop,
			Attempts: []runstate.InvocationAttempt{{ID: "att-1", State: runstate.AttemptEnded, LaunchedAt: &at,
				Ended: &runstate.AttemptEnding{Classification: "served", Termination: runstate.TerminationConfirmed}}},
		}},
	}

	for name, run := range map[string]runstate.State{
		"a run with nothing on its record":             preservedRun(runstate.PhaseDeveloping),
		"a routed run whose every launch has ended":    settledLaunch,
		"a run parked on a tracker write":              writePark,
		"a paused run with no worktree":                noWorktree,
		"an ended run carrying a usage-limit pause":    ended,
		"a run whose continuation request was refused": refusedRecovery,
	} {
		if resumable(run) {
			t.Errorf("resumable() = true for %s: %#v", name, run)
		}
	}
}

// pauseMarkerField matches the names runstate.State gives the fields a pause
// or a stop is recorded in.
var pauseMarkerField = regexp.MustCompile(`(Pause|Stop|HeldSince|Hold|ResetsAt|Continuation|Continuations|Resumptions)$`)

// pauseMarkersTakenUp names, for every pause marker on runstate.State, the
// resume shape that takes up a run carrying it.
var pauseMarkersTakenUp = map[string]string{
	"UsageLimitResetsAt":      "pausedForUsageLimit",
	"DirectivePause":          "pausedForDirective",
	"DependencyPause":         "pausedForDependency",
	"TrackerPause":            "pausedForTracker",
	"OperatorHeldSince":       "pausedForOperatorHold",
	"ProviderStop":            "stoppedProviderIsResumable",
	"RedeployStop":            "stoppedForRedeployIsResumable",
	"CheckStageContinuations": "continuedAtCheckStage",
	"RecoveryContinuation":    "recoveryContinuationDue",
	"IntegrationResumptions":  "updateLostItsHost",
}

// pauseMarkersNotTakenUp are the fields matching pauseMarkerField that
// Pipeline.Run deliberately does not resume from, with why: either a run
// carrying one is continued somewhere else, or the field is a history of what
// already happened rather than a pause of its own.
var pauseMarkersNotTakenUp = map[string]string{
	"IntegrationStop":         "an integration stop is resumed by the integration resumer (integrationresume.go), not by a new dispatch",
	"IdentityStop":            "a run stopped publishing because GitHub would not answer the harness's identity is taken up at its checks by GitHubIdentityStops (githubidentity.go) once GitHub answers, not by a new dispatch",
	"RecoveryHold":            "a hold the development manager left standing waits on that decision; what it orders is a continuation (recoveryContinuationDue)",
	"ContinuedUnderHold":      "why a run was taken up from its wait for the forge's checks while new work was held; the wait itself is CIWait",
	"LateStop":                "the record of a stop that reached the run after its checks passed; the run was not paused, it went on to review",
	"DecidedStop":             "the development manager's request written on the record that ends the run cancelled on it, so its stop carries the request; the run has ended and nothing takes it up",
	"Readopted":               "not a marker but the redeploy stop a resumed run cleared, kept for reading later stalls",
	"RepairContinuations":     "the history of repair grants; a run re-entered in its repair loop is resumed by resumableRepair",
	"SweepContinuations":      "the history of the sweep continuing a usage-limit wait; the wait itself is UsageLimitResetsAt",
	"UnrecordedContinuations": "a count of the maintenance pass's continuations that came back without taking the run up, not a pause: the run is continued by whichever of those paths owes it, and stopped for the development manager at the bound (unrecordedcontinuation.go)",
}

// A pause kind is recorded as a field on the run's state and recognized by a
// predicate in this package. Every one of either must be considered by
// resumable, or be named as deliberately continued somewhere else, so a new
// pause kind cannot be added without deciding whether a dispatch resumes it.
func TestEveryPauseMarkerIsConsideredByResumable(t *testing.T) {
	t.Parallel()
	listed := map[string]bool{}
	for _, shape := range resumeShapes {
		listed[shapeName(shape)] = true
	}

	stateType := reflect.TypeOf(runstate.State{})
	var fields []string
	for i := 0; i < stateType.NumField(); i++ {
		if name := stateType.Field(i).Name; pauseMarkerField.MatchString(name) {
			fields = append(fields, name)
		}
	}
	sort.Strings(fields)
	for _, field := range fields {
		if _, ok := pauseMarkersNotTakenUp[field]; ok {
			continue
		}
		shape, ok := pauseMarkersTakenUp[field]
		switch {
		case !ok:
			t.Errorf("runstate.State.%s looks like a pause marker that resumable does not consider: add the predicate that resumes it to resumeShapes and map it in pauseMarkersTakenUp, or say in pauseMarkersNotTakenUp what continues it instead", field)
		case !listed[shape]:
			t.Errorf("runstate.State.%s is mapped to %s, which is not one of resumeShapes", field, shape)
		}
	}
	for field := range pauseMarkersTakenUp {
		if _, ok := stateType.FieldByName(field); !ok {
			t.Errorf("pauseMarkersTakenUp names runstate.State.%s, which does not exist", field)
		}
	}
	for field := range pauseMarkersNotTakenUp {
		if _, ok := stateType.FieldByName(field); !ok {
			t.Errorf("pauseMarkersNotTakenUp names runstate.State.%s, which does not exist", field)
		}
	}

	// Every pausedFor… predicate declared in this package's own code is one
	// of resumeShapes.
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	files := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(files, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv != nil || !strings.HasPrefix(function.Name.Name, "pausedFor") {
				continue
			}
			if !listed[function.Name.Name] {
				t.Errorf("%s declares %s, a pause kind resumable does not consider: add it to resumeShapes in resumable.go", name, function.Name.Name)
			}
		}
	}
}

// A run whose process died inside a routed launch is taken up again, being one
// of resumeShapes, but nothing written on it says how it is continued, so a
// stop for a process known to be gone is still written on it. Every other
// shape says so itself.
func TestOnlyAnInterruptedLaunchIsResumableWithoutSayingHowItIsContinued(t *testing.T) {
	t.Parallel()
	for name, run := range resumableRuns() {
		want := name != "launchInterruptedIsResumable"
		if got := saysHowItIsContinued(run); got != want {
			t.Errorf("saysHowItIsContinued(%s's run) = %t, want %t", name, got, want)
		}
		if !resumable(run) {
			t.Errorf("resumable(%s's run) = false", name)
		}
	}
}

// resumeStepsWanted is the step each of resumableRuns goes on from, and two
// runs at their promotion that are not one of resumeShapes: an approved change
// the integration resumer made live again, and one a restart stopped there.
func resumeStepsWanted() (map[string]runstate.State, map[string]ResumeStep) {
	at := time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)
	runs := resumableRuns()
	approved := func(state runstate.State) runstate.State {
		state.ReviewDecision = runstate.ReviewApprove
		state.ReviewSessionID = "reviewer-1"
		return state
	}
	integration := approved(preservedRun(runstate.PhaseIntegrating))
	integration.IntegrationResumptions = []runstate.IntegrationResumption{{Cause: runstate.CauseMergeQueueReleased, ResumedAt: at}}
	runs["resumableIntegration"] = integration
	restarted := approved(preservedRun(runstate.PhaseIntegrating))
	restarted.RedeployStop = &runstate.RedeployStop{Phase: runstate.PhaseIntegrating, At: at}
	runs["redeployStoppedAtPromotion"] = restarted
	// A run whose checks all passed and that was stopped at its review, or
	// before its review started, goes on from its checks.
	reviewing := preservedRun(runstate.PhaseReviewing)
	reviewing.RedeployStop = &runstate.RedeployStop{Phase: runstate.PhaseReviewing, At: at}
	reviewing.ChecksPassed = &runstate.ChecksPassed{Content: "content-1", Commands: []string{"make test"}, At: at}
	runs["stopped at its review with its checks passed"] = reviewing
	// An approved change whose merge candidate passed its whole-module check
	// before a restart stopped it there goes back to its approved step.
	checkedWhole := approved(preservedRun(runstate.PhaseChecking))
	checkedWhole.HarnessCommit, checkedWhole.ReviewHeadCommit = "def456", "def456"
	checkedWhole.ChecksPassed = &runstate.ChecksPassed{Content: "content-1", Commit: "def456", Commands: []string{"make test"}, At: at}
	checkedWhole.RedeployStop = &runstate.RedeployStop{Phase: runstate.PhaseChecking, At: at}
	runs["approved and checked whole, stopped at its checks"] = checkedWhole

	wanted := map[string]ResumeStep{
		"pausedForUsageLimit":                               ResumeAtDevelopment,
		"pausedForDirective":                                ResumeAtDevelopment,
		"pausedForDependency":                               ResumeAtDevelopment,
		"pausedForEpic":                                     ResumeAtChecks,
		"pausedForReadingGuard":                             ResumeAtChecks,
		"pausedForCIWait":                                   ResumeAtChecks,
		"pausedForTracker":                                  ResumeAtChecks,
		"pausedForOperatorHold":                             ResumeAtChecks,
		"stoppedProviderIsResumable":                        ResumeAtChecks,
		"stoppedForRedeployIsResumable":                     ResumeAtChecks,
		"launchInterruptedIsResumable":                      ResumeAtDevelopment,
		"continuedAtCheckStage":                             ResumeAtChecks,
		"resumableRepair":                                   ResumeAtChecks,
		"recoveryContinuationDue":                           ResumeAtDevelopment,
		"updateLostItsHost":                                 ResumeAtChecks,
		"resumableIntegration":                              ResumeAtPromotion,
		"redeployStoppedAtPromotion":                        ResumeAtPromotion,
		"stopped at its review with its checks passed":      ResumeAtChecks,
		"approved and checked whole, stopped at its checks": ResumeAtPromotion,
	}
	return runs, wanted
}

// The three paths that resume a run reach the same decision, and the same
// step, for the same saved state: Pipeline.Run, which `yoyo run` and the watch
// session coming back after a restart reach; Pipeline.Continue, which carries
// out a decided continuation; and a continue the development manager asked
// through run.recover, which the record carries to Pipeline.Run.
func TestEveryResumingPathReachesTheSameStepForTheSameRecord(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)
	runs, wanted := resumeStepsWanted()
	for name, want := range wanted {
		run, ok := runs[name]
		if !ok {
			t.Fatalf("no run for %s", name)
		}
		step, ok := resumeFrom(run)
		if !ok || step != want {
			t.Errorf("resumeFrom(%s) = %q, %t, want %q", name, step, ok, want)
			continue
		}
		if !resumable(run) {
			t.Errorf("Pipeline.Run's resumable(%s) = false where resumeFrom takes it up", name)
		}
		// The development manager's continue is written on the record and
		// carried out from there; it is accepted, and goes on from the same step.
		if run.Phase == runstate.PhaseIntegrating {
			continue
		}
		if err := RecoveryContinuable(run); err != nil {
			t.Errorf("RecoveryContinuable(%s) = %v, want a run every other path resumes accepted", name, err)
			continue
		}
		asked := run
		asked.RecoveryContinuation = &runstate.RecoveryContinuation{RequestID: "request-1", Action: runstate.RecoverContinue, Reason: "continue it", RequestedAt: at}
		if !recoveryContinuationDue(asked) {
			t.Errorf("a continue asked of %s is not one the work session carries out", name)
		}
		if step, ok := resumeFrom(asked); !ok || step != want {
			t.Errorf("resumeFrom(%s with a continue asked) = %q, %t, want %q", name, step, ok, want)
		}
	}
	for name := range runs {
		if _, ok := wanted[name]; !ok {
			t.Errorf("%s has a run but no step it is wanted to resume from", name)
		}
	}
}

// No resuming path decides for itself: Pipeline.Run, Pipeline.Continue and
// RecoveryContinuable reach the decision only through resumeFrom and the shapes
// it reads, and name none of those shapes themselves, and resumeRun takes its
// step from resumeStepOf.
func TestNoResumingPathDecidesItsOwnWay(t *testing.T) {
	t.Parallel()
	shapes := map[string]bool{"resumableIntegration": true, "redeployStoppedAtPromotion": false}
	for _, shape := range resumeShapes {
		shapes[shapeName(shape)] = true
	}
	files := token.NewFileSet()
	asks := map[string]string{
		"Run":                 "resumable",
		"Continue":            "resumeFrom",
		"resumeRun":           "resumeStepOf",
		"RecoveryContinuable": "matchesShape",
	}
	found := map[string]bool{}
	for _, name := range []string{"pipeline.go", "recoveryrequest.go"} {
		file, err := parser.ParseFile(files, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok {
				continue
			}
			want, ok := asks[function.Name.Name]
			if !ok || (function.Name.Name == "Run" && name != "pipeline.go") {
				continue
			}
			found[function.Name.Name] = true
			calls := map[string]bool{}
			ast.Inspect(function.Body, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok {
					if ident, ok := call.Fun.(*ast.Ident); ok {
						calls[ident.Name] = true
					}
				}
				return true
			})
			if !calls[want] {
				t.Errorf("%s does not ask %s whether and from which step a run resumes", function.Name.Name, want)
			}
			// resumeRun reads a shape or two for what its notes say, such as
			// which stop put the run down; the step it goes on from is
			// resumeStepOf's alone, which is what is asked of it above.
			if function.Name.Name == "resumeRun" {
				continue
			}
			for shape, listed := range shapes {
				if listed && calls[shape] {
					t.Errorf("%s calls %s itself rather than leaving the decision to resumeFrom", function.Name.Name, shape)
				}
			}
		}
	}
	for name := range asks {
		if !found[name] {
			t.Errorf("found no function %s to check", name)
		}
	}
}
