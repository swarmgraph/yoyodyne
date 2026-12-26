package runstate

// The stop record: one entry on the run for every time the run stops.
//
// Step 1 of the stopped runs design (docs/designs/stopped-runs-design.md, section 4)
// asks that every stop write exactly one stop on the run record, carrying the
// attempt, the stop time, the step, the candidate commit, whether the change
// is kept, the evidence, what failed (StopFailure), and one of three causes, and
// that the cause be decided when the run stops and changed by nothing later.
//
// The stop is written by the store rather than by each place that stops a
// run, because a run is stopped in some twenty places and every one of them
// ends by writing the record through save, Update or Create. The store compares
// the record being written with the one stored: a record that is stopped now,
// and was not stopped at the same stop time before, gets a new stop appended.
// The list itself is always the stored one, whatever the caller's copy holds,
// so no later write can change or drop a stop already recorded; a run that is
// picked up again and stops again has a new stop time and gets a new stop.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
)

// StopCause is which of step 1's three causes a stop is.
type StopCause string

const (
	// StopCauseWork is a stop about the change: a failing check, a reviewer's
	// repair verdict, a conflict the developer can resolve, a review refusal, and
	// a budget spent on those.
	StopCauseWork StopCause = "work"
	// StopCauseOutside is a stop on step 1's fixed list of causes outside the
	// work, together with the harness's own failures around the run and any stop
	// reason this build does not recognise. The hold on new work still counts
	// those last two (stopsTheHoldCounts, StopKeptOutOfHold), but neither judged
	// anything about the change, so neither is charged (stopped-runs-design,
	// section 4, step 1, as ruled on November 18).
	StopCauseOutside StopCause = "outside"
	// StopCauseUncertain is a run whose change may have merged with nothing
	// confirming it (MergeDisagreement); only finishing the merge acts on it.
	StopCauseUncertain StopCause = "uncertain"
)

var stopCauses = []StopCause{StopCauseWork, StopCauseOutside, StopCauseUncertain}

// Valid reports one of the three causes.
func (c StopCause) Valid() bool { return slices.Contains(stopCauses, c) }

// Name is the wire name, for the docket, which cannot import this package.
func (c StopCause) Name() string { return string(c) }

// Describe says the cause in the words a person reads.
func (c StopCause) Describe() string {
	switch c {
	case StopCauseWork:
		return "about the work"
	case StopCauseOutside:
		return "outside the work"
	case StopCauseUncertain:
		return "uncertain: the change may have merged and nothing confirmed it"
	default:
		return "stop cause " + UnknownValueShown(string(c))
	}
}

// Charges reports whether a stop of this cause counts against the item's
// repair attempts and review rounds. Only a stop about the work does: one
// outside the work judged nothing about the change, and an uncertain one is
// for finishing the merge to settle.
func (c StopCause) Charges() bool { return c == StopCauseWork }

// StopCauseOf decides a stopped run's cause from the stop reason its record
// names, by the fixed lists in stopcause.go: a cause the hold on new work
// keeps out, one StopSideOf names as outside the work, and a reason this build
// does not recognise are outside it, and everything else — the change's own
// failures and the bounds spent on them — is about the work. An unrecognised
// reason is not evidence about the change, so it charges nothing, while the
// hold on new work, which reads the reason itself rather than this cause, still
// counts it. A run whose merge is in doubt is uncertain whatever its reason. It
// is called once, as the stop is written; nothing reads a recorded stop's cause
// from here again.
func StopCauseOf(state State) StopCause {
	if state.MergeDisagreement != nil {
		return StopCauseUncertain
	}
	class := state.RecordedStopClass()
	if class == "" {
		class = StopUnknown
	}
	if StopKeptOutOfHoldAfter(class, state.Retries) {
		return StopCauseOutside
	}
	side, listed := stopSideListed(class)
	if !listed || side == StopSideOutside {
		return StopCauseOutside
	}
	return StopCauseWork
}

const (
	// MaxRunStops bounds the stops one record keeps. A run that has stopped this
	// often keeps its latest stops and counts the ones it let go
	// (State.StopsDropped), so the record stays inside its size bound.
	MaxRunStops = 16
	// MaxStopFindings bounds the reviewer's findings one stop copies.
	MaxStopFindings = 20
	// MaxStopEvidenceBytes bounds each free-text piece of a stop's evidence.
	MaxStopEvidenceBytes = 4 << 10
	stopEvidenceCutNote  = "\n[cut; the run's own record carried the rest when it stopped]"
)

// RunStop is one stop of the run, written once when it stopped.
type RunStop struct {
	// Attempt is the attempt of the process that stopped the run, as its worker
	// identity numbers it; zero where the record carried no worker.
	Attempt   int       `json:"attempt"`
	StoppedAt time.Time `json:"stopped_at"`
	Step      Phase     `json:"step,omitempty"`
	// Candidate is the commit of the change the run had when it stopped: the
	// last commit the harness made, or the commit last reviewed where it made
	// none.
	Candidate string `json:"candidate,omitempty"`
	// Kept says the change was still on its branch, in its worktree, or on a
	// preserved reference when the run stopped.
	Kept bool `json:"kept"`
	// Reason is the stop reason the run recorded, and Cause the one of three
	// causes decided from it.
	Reason StopClass `json:"reason"`
	Cause  StopCause `json:"cause"`
	// Charged says the stop counts against the item's repair attempts and
	// review rounds (StopCause.Charges).
	Charged bool `json:"charged"`
	// Unrecognised says Reason is one this build does not recognise, which is
	// why it was decided as outside the work and still counts toward the hold on
	// new work. A reader is told so each time.
	Unrecognised bool         `json:"unrecognised,omitempty"`
	Evidence     StopEvidence `json:"evidence"`
	// Listed says the development manager's list finds this stop from the run's
	// record, whether or not a line on the docket names it: the run index names
	// every run keeping such a stop until it is settled for good
	// (runIndexEntry.ListedStops), and the listing
	// starts the run's stops at its earliest one (runStopEntries). It is set only
	// on a stop the development manager has to decide (State.StopGoesOnTheList),
	// only where the store appends the stop (withStopRecorded) and, like the rest of a
	// recorded stop, never changed or cleared afterwards. Stops written by
	// earlier builds carry none and are found through their docket lines alone
	// (docs/designs/stopped-runs-design.md, how the list finds a stopped run).
	Listed bool `json:"listed,omitempty"`
	// Requested is the development manager's request that the run stop, where
	// this stop is the run carrying it out: copied from the record's DecidedStop
	// in the write that records the stop, so the list builds the entry's
	// requested stop from the stop itself rather than from the store of stop
	// requests (docs/designs/stopped-runs-list.md, three more kinds the docket
	// build still writes lines for, point 3).
	Requested *AskedStop `json:"requested,omitempty"`
	// WhatFailed is what failed, in the four parts two stops are compared by
	// (SameFailure). Every stop this build writes carries it; a stop an earlier
	// build wrote has none, and is the same failure as no other stop.
	WhatFailed *StopFailure `json:"what_failed,omitempty"`
}

// StopFailureKind says which of the third part's three forms a stop's failure
// takes, or that it takes none.
type StopFailureKind string

const (
	// FailedCheck is a failing check, named by its command.
	FailedCheck StopFailureKind = "check"
	// FailedTests is a failing check whose failing tests were named, each with
	// its file, by the reading the project declares.
	FailedTests StopFailureKind = "tests"
	// FailedProvider is the kind of error the AI provider's part ended on: the
	// harness stopping it on time, or the environment refusing it.
	FailedProvider StopFailureKind = "provider"
	// FailedNothingNamed is a stop with no failing check and no provider error,
	// such as a review refusal or a stop somebody asked for. The cause and the
	// step are then what tell two such stops apart.
	FailedNothingNamed StopFailureKind = "none"
)

var stopFailureKinds = []StopFailureKind{FailedCheck, FailedTests, FailedProvider, FailedNothingNamed}

// Valid reports one of the four kinds.
func (k StopFailureKind) Valid() bool { return slices.Contains(stopFailureKinds, k) }

// StopFailure is what failed when a run stopped, as four parts: the cause,
// which is the stop reason the run recorded; the step it was at; the failing
// check by name, or the failing tests with their files, or the kind of provider
// error; and the item (docs/designs/stopped-runs-design.md, section 4, "What
// failed"). It carries no output, time or run, so a failure that comes back in
// other words, at another time or in another run is still the same failure.
type StopFailure struct {
	Cause StopClass       `json:"cause"`
	Step  Phase           `json:"step"`
	Kind  StopFailureKind `json:"kind"`
	// Check is the failing check's command, for FailedCheck and FailedTests.
	Check string `json:"check,omitempty"`
	// Tests are the failing tests with their files, for FailedTests, ordered
	// by file and then name so the order the check printed them in is not
	// compared.
	Tests []checks.FailingTest `json:"tests,omitempty"`
	// Provider is the kind of provider error, for FailedProvider.
	Provider string `json:"provider,omitempty"`
	Item     string `json:"item"`
}

// stopFailureOf is what failed on a stopped record. The failing tests are
// preferred to the check that ran them where they were named, because they say
// more exactly what failed; the check comes next, and the provider's error
// only where no check failed.
func stopFailureOf(state State, class StopClass) StopFailure {
	failure := StopFailure{
		Cause: class,
		Step:  state.Phase,
		Kind:  FailedNothingNamed,
		Item:  strings.TrimSpace(state.WorkItemID),
	}
	if check := state.CheckFailure; check != nil && strings.TrimSpace(check.Command) != "" {
		failure.Kind, failure.Check = FailedCheck, boundRecordedText(strings.TrimSpace(check.Command), MaxStopEvidenceBytes, stopEvidenceCutNote)
		if tests := check.FailingTests; tests != nil && tests.Named() {
			failure.Kind = FailedTests
			failure.Tests = slices.Clone(tests.Tests)
			slices.SortFunc(failure.Tests, func(a, b checks.FailingTest) int {
				if order := strings.Compare(a.File, b.File); order != 0 {
					return order
				}
				return strings.Compare(a.Name, b.Name)
			})
			failure.Tests = slices.Compact(failure.Tests)
		}
		return failure
	}
	switch {
	case state.ProviderStop != "":
		failure.Kind, failure.Provider = FailedProvider, "stopped by the harness: "+state.ProviderStop
	case state.Environmental != nil && state.Environmental.Cause != "":
		failure.Kind, failure.Provider = FailedProvider, "refused by the environment: "+string(state.Environmental.Cause)
	}
	return failure
}

// SameFailure reports whether two stops are the same failure: both record what
// failed, and all four parts match. Nothing else about the stops is compared. A
// stop written before what failed was recorded is the same failure as no other
// stop, itself included, because nothing says what failed on it.
func SameFailure(a, b RunStop) bool {
	if a.WhatFailed == nil || b.WhatFailed == nil {
		return false
	}
	x, y := *a.WhatFailed, *b.WhatFailed
	return x.Cause == y.Cause && x.Step == y.Step && x.Item == y.Item &&
		x.Kind == y.Kind && x.Check == y.Check && x.Provider == y.Provider && slices.Equal(x.Tests, y.Tests)
}

// Validate reports a recorded failure missing its cause or its item, or whose
// third part does not match its kind. An unknown kind is State.Validate's to
// report, as an unknown value a reading for showing can keep.
func (f StopFailure) Validate() error {
	var problems []error
	if strings.TrimSpace(string(f.Cause)) == "" {
		problems = append(problems, errors.New("cause is required"))
	}
	if strings.TrimSpace(f.Item) == "" {
		problems = append(problems, errors.New("item is required"))
	}
	for _, text := range []string{f.Check, f.Provider} {
		if len(text) > MaxStopEvidenceBytes {
			problems = append(problems, fmt.Errorf("text is %d bytes, more than %d", len(text), MaxStopEvidenceBytes))
		}
	}
	if !f.Kind.Valid() {
		return errors.Join(problems...)
	}
	named := map[StopFailureKind]bool{
		FailedCheck:        f.Check != "" && len(f.Tests) == 0 && f.Provider == "",
		FailedTests:        f.Check != "" && len(f.Tests) > 0 && f.Provider == "",
		FailedProvider:     f.Check == "" && len(f.Tests) == 0 && f.Provider != "",
		FailedNothingNamed: f.Check == "" && len(f.Tests) == 0 && f.Provider == "",
	}
	if !named[f.Kind] {
		problems = append(problems, fmt.Errorf("kind %q does not match what is named: check %q, %d tests, provider %q", f.Kind, f.Check, len(f.Tests), f.Provider))
	}
	if len(f.Tests) > checks.MaxFailingTests {
		problems = append(problems, fmt.Errorf("%d failing tests, more than %d", len(f.Tests), checks.MaxFailingTests))
	}
	return errors.Join(problems...)
}

// AskedStop is the development manager's request that a run stop, as the run
// that carried it out records it: who asked, when, why, the decision it carries
// out, and the item doing the run's work instead where she named one.
type AskedStop struct {
	By           string    `json:"by"`
	At           time.Time `json:"at"`
	Reason       string    `json:"reason,omitempty"`
	Decision     string    `json:"decision"`
	SupersededBy string    `json:"superseded_by,omitempty"`
}

// AskedStopOf is request as the run carrying it out records it, with the item
// her decision named as doing the run's work instead.
func AskedStopOf(request StopRequest, supersededBy string) AskedStop {
	return AskedStop{
		By:           strings.TrimSpace(request.StoppedBy()),
		At:           request.RequestedAt.UTC(),
		Reason:       strings.TrimSpace(request.Reason),
		Decision:     strings.TrimSpace(request.Decision),
		SupersededBy: strings.TrimSpace(supersededBy),
	}
}

// Validate refuses a request that names nobody, no moment, or a decision other
// than a stop, and one whose words pass their bounds.
func (a AskedStop) Validate() error {
	var problems []error
	if strings.TrimSpace(a.By) == "" {
		problems = append(problems, errors.New("by is required"))
	}
	if len(a.By) > MaxStopRequestedByBytes {
		problems = append(problems, fmt.Errorf("by is %d bytes, more than %d", len(a.By), MaxStopRequestedByBytes))
	}
	if a.At.IsZero() {
		problems = append(problems, errors.New("at is required"))
	}
	if len(a.Reason) > MaxStopReasonBytes {
		problems = append(problems, fmt.Errorf("reason is %d bytes, more than %d", len(a.Reason), MaxStopReasonBytes))
	}
	if strings.TrimSpace(a.Decision) != TriageDecisionStop {
		problems = append(problems, fmt.Errorf("decision is %q, and a stop the development manager asked for carries out %q", a.Decision, TriageDecisionStop))
	}
	if len(a.SupersededBy) > MaxTriageDecisionSupersededBytes {
		problems = append(problems, fmt.Errorf("superseded_by is %d bytes, more than %d", len(a.SupersededBy), MaxTriageDecisionSupersededBytes))
	}
	return errors.Join(problems...)
}

// StopEvidence is what the run carried about why it stopped, copied as it
// stood at the stop, so a later attempt that clears the run's own fields does
// not take it away.
type StopEvidence struct {
	// Says is the failure or blocker the run recorded, in its own words.
	Says string `json:"says,omitempty"`
	// Check is the failing check, with its bounded output.
	CheckCommand  string `json:"check_command,omitempty"`
	CheckExitCode int    `json:"check_exit_code,omitempty"`
	CheckOutput   string `json:"check_output,omitempty"`
	// ReviewSummary and Findings are the reviewer's, including those of a
	// review a later failing check or refused path came after
	// (CheckFailure.ReviewBefore, PathRefusal.ReviewBefore).
	ReviewSummary   string    `json:"review_summary,omitempty"`
	Findings        []Finding `json:"findings,omitempty"`
	FindingsDropped int       `json:"findings_dropped,omitempty"`
	// Provider is how the AI provider's part ended: the harness's stop of it on
	// time, or the environment's refusal, with what it said.
	Provider string `json:"provider,omitempty"`
}

// stoppedNow reports a record that is a stop: ended, with a stop reason. A run
// that integrated and succeeded carries none.
func (s State) stoppedNow() bool {
	return s.Status.Terminal() && s.RecordedStopClass() != ""
}

// stopOf is the stop a stopped record writes.
func stopOf(state State) RunStop {
	class := state.RecordedStopClass()
	if class == "" {
		class = StopUnknown
	}
	cause := StopCauseOf(state)
	stop := RunStop{
		StoppedAt:    state.UpdatedAt.UTC(),
		Step:         state.Phase,
		Candidate:    state.HarnessCommit,
		Kept:         state.Artifacts().Preserved() || state.PreservedWorkRef != "",
		Reason:       class,
		Cause:        cause,
		Charged:      cause.Charges(),
		Unrecognised: !StopRecognised(class),
		Evidence:     stopEvidenceOf(state),
	}
	whatFailed := stopFailureOf(state, class)
	stop.WhatFailed = &whatFailed
	if state.CompletedAt != nil {
		stop.StoppedAt = state.CompletedAt.UTC()
	}
	if state.Worker != nil {
		stop.Attempt = state.Worker.Attempt
	}
	if stop.Candidate == "" {
		stop.Candidate = state.ReviewHeadCommit
	}
	if state.StopCarriesItsRequest() {
		asked := *state.DecidedStop
		stop.Requested = &asked
	}
	return stop
}

func stopEvidenceOf(state State) StopEvidence {
	cut := func(text string) string {
		return boundRecordedText(strings.TrimSpace(text), MaxStopEvidenceBytes, stopEvidenceCutNote)
	}
	evidence := StopEvidence{Says: cut(state.Failure)}
	if evidence.Says == "" {
		evidence.Says = cut(state.Blocker)
	}
	findings, summary := state.ReviewFindingDetails, state.ReviewSummary
	if failure := state.CheckFailure; failure != nil {
		evidence.CheckCommand = cut(failure.Command)
		evidence.CheckExitCode = failure.ExitCode
		evidence.CheckOutput = cut(failure.Output)
		if queued := failure.QueueReview; queued != nil {
			// The queue's review came after the run's own, so its findings are the
			// ones this stop is about.
			findings, summary = queued.Findings, queued.Summary
		} else if before := failure.ReviewBefore; before != nil && len(findings) == 0 {
			findings, summary = before.Findings, before.Summary
		}
	}
	if refusal := state.PathRefusal; refusal != nil && refusal.ReviewBefore != nil && len(findings) == 0 {
		findings, summary = refusal.ReviewBefore.Findings, refusal.ReviewBefore.Summary
	}
	evidence.ReviewSummary = cut(summary)
	if len(findings) > MaxStopFindings {
		evidence.FindingsDropped = len(findings) - MaxStopFindings
		findings = findings[:MaxStopFindings]
	}
	evidence.Findings = slices.Clone(findings)
	switch {
	case state.Environmental != nil:
		evidence.Provider = cut(strings.TrimSpace(string(state.Environmental.Cause) + ": " + state.Environmental.Detail))
	case state.ProviderStop != "":
		evidence.Provider = cut(state.ProviderStop)
	}
	return evidence
}

// stopHistory is what the stored record says about the run's stops, which a
// write keeps rather than taking the caller's copy.
type stopHistory struct {
	stopped     bool
	completedAt *time.Time
	stops       []RunStop
	dropped     int
}

func stopHistoryOf(state State) stopHistory {
	return stopHistory{stopped: state.stoppedNow(), completedAt: state.CompletedAt, stops: state.Stops, dropped: state.StopsDropped}
}

// withStopRecorded is the record about to be written, carrying the stored
// stops and, where it stops the run afresh, one more. A record that was
// already stopped at the same stop time writes no new stop, which is what
// keeps the settling writes after a stop — a note, a cleanup, a reconcile —
// from deciding its cause again.
func (s State) withStopRecorded(prior stopHistory) State {
	s.Stops, s.StopsDropped = slices.Clone(prior.stops), prior.dropped
	if !s.stoppedNow() {
		return s
	}
	if prior.stopped && sameStopTime(prior.completedAt, s.CompletedAt) {
		return s
	}
	stop := stopOf(s)
	// One stop time is one stop, however the stored record's state was read.
	if latest := len(s.Stops) - 1; latest >= 0 && s.Stops[latest].StoppedAt.Equal(stop.StoppedAt) {
		return s
	}
	// The mark rests on this write alone, with the stop's own reading of whether
	// the change is kept, and is never set or cleared by a later one.
	stop.Listed = s.StopGoesOnTheList(stop.Kept)
	s.Stops = append(s.Stops, stop)
	if extra := len(s.Stops) - MaxRunStops; extra > 0 {
		s.Stops = slices.Clone(s.Stops[extra:])
		s.StopsDropped += extra
	}
	return s
}

func sameStopTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

// StopGoesOnTheList reports a stop the development manager has to decide
// about, which is the one rule for which stops her list shows. The store asks
// it as it appends a stop, with the stop's own reading of whether the change is
// kept (RunStop.Kept), and sets the stop's mark from the answer
// (RunStop.Listed). Which kind of entry a marked stop is listed as is not this
// function's question but recordedKinds'
// (docs/designs/stopped-runs-design.md, how the list finds a stopped run, point
// 1, and finding escalations, start failures and publications without their
// lines, point 1).
//
// A run whose stops another route owns is never on it (StopsDecidedElsewhere).
// A run that escalated, or died before it took its item, is always on it,
// whatever was kept: both have always been put to her. So, whatever was kept,
// is a run she stopped herself, whose stop carries her request
// (StopCarriesItsRequest), and a re-run she decided that ended failed or out of
// time with no blocker and no integration (EndedRerunWithNoBlocker): neither is
// read from anything but this one record (docs/designs/stopped-runs-list.md,
// three more kinds the docket build still writes lines for, points 2 and 3).
// Every other stop is on it where StopListedAsStoppedRun says so.
func (s State) StopGoesOnTheList(kept bool) bool {
	if s.StopsDecidedElsewhere() {
		return false
	}
	if s.Escalated() || s.DiedBeforeClaiming() || s.StopCarriesItsRequest() || s.EndedRerunWithNoBlocker() {
		return true
	}
	return s.StopListedAsStoppedRun(kept)
}

// StopCarriesItsRequest reports a run that ended cancelled carrying out the
// development manager's request that it stop (DecidedStop), whose stop the
// store writes with that request on it (RunStop.Requested).
func (s State) StopCarriesItsRequest() bool {
	return s.DecidedStop != nil && s.Status == StatusCancelled && !s.StopsDecidedElsewhere()
}

// EndedRerunWithNoBlocker reports a re-run the harness started from the
// development manager's decision (Selection.RerunOf) that ended failed or out
// of time with no blocker on its item and nothing integrated: no other rule puts
// such a run in front of her, and her decision about the run it answers is
// already carried out by it.
func (s State) EndedRerunWithNoBlocker() bool {
	return s.Selection != nil && strings.TrimSpace(s.Selection.RerunOf) != "" && !s.HarnessAuthored() &&
		strings.TrimSpace(s.WorkItemID) != "" && strings.TrimSpace(s.Blocker) == "" && s.Integration == nil &&
		(s.Status == StatusFailed || s.Status == StatusTimedOut)
}

// StopListedAsStoppedRun reports a stop listed as a stopped run in its own
// right, the part of StopGoesOnTheList that decided which stops were given a
// stopped-run line while lines were written for them. No line is written for a
// stop of a run that has a run record now: each is listed from the record by
// its mark. An escalation and a run that died before it took its item are
// never this: each is listed as its own kind from the record (StopGoesOnTheList,
// recordedKinds).
//
// Otherwise a run is listed this way where it ended carrying a blocker, and,
// only where the change is kept, where it died in its own process, was stopped
// unfinished at its checks, or was cancelled holding its item. A stop at the
// checks is the one deliberate stop listed: it ends a run whose change is
// finished and on its branch, and the entry is what the harness's own
// continuation of it is fired from, and what she decides from once those
// continuations are spent.
func (s State) StopListedAsStoppedRun(kept bool) bool {
	if s.StopsDecidedElsewhere() || s.Escalated() || s.DiedBeforeClaiming() {
		return false
	}
	if s.Blocker != "" && s.Status.Terminal() {
		return true
	}
	if !kept {
		return false
	}
	return s.DiedInItsOwnProcess() || s.StoppedUnfinishedAtChecks() || s.CancelledHoldingItem(kept)
}

// StopsDecidedElsewhere reports a run whose stops are not the development
// manager's list's: a document run not yet handed over to her, which its owning
// conversation retries or hands back to its owner, and a run bringing in an
// outside file, which the harness reports to her once by its own route.
func (s State) StopsDecidedElsewhere() bool {
	if s.Document != nil && (s.DocumentRetry == nil || !s.DocumentRetry.HandedOver) {
		return true
	}
	return s.OutsideFile != nil
}

// earliestListedStop is the index of the run's earliest stop carrying the mark
// that it is listed from the record (RunStop.Listed), or -1 where none does.
func (s State) earliestListedStop() int {
	return slices.IndexFunc(s.Stops, func(stop RunStop) bool { return stop.Listed })
}

// LatestStop is the run's most recent stop, where it has one.
func (s State) LatestStop() (RunStop, bool) {
	if len(s.Stops) == 0 {
		return RunStop{}, false
	}
	return s.Stops[len(s.Stops)-1], true
}

// CurrentStop is the stop the run is stopped on now: its latest, where the run
// is stopped and that stop was written for this stop time. A run picked up
// again after its last stop has none.
func (s State) CurrentStop() (RunStop, bool) {
	stop, ok := s.LatestStop()
	if !ok || !s.stoppedNow() {
		return RunStop{}, false
	}
	if s.CompletedAt != nil && !stop.StoppedAt.Equal(*s.CompletedAt) {
		return RunStop{}, false
	}
	return stop, true
}

// Validate reports every contract violation in a recorded stop but an unknown
// cause, which State.Validate reports as an unknown value.
func (r RunStop) Validate() error {
	var problems []error
	if r.StoppedAt.IsZero() {
		problems = append(problems, errors.New("stopped_at is required"))
	}
	if r.Attempt < 0 {
		problems = append(problems, errors.New("attempt cannot be negative"))
	}
	if strings.TrimSpace(string(r.Reason)) == "" {
		problems = append(problems, errors.New("reason is required"))
	}
	// A cause this build does not know is State.Validate's to report, as an
	// unknown value a reading for showing can keep.
	if r.Cause.Valid() && r.Charged != r.Cause.Charges() {
		problems = append(problems, fmt.Errorf("charged is %t, and a stop %s is charged only when it is about the work", r.Charged, r.Cause.Describe()))
	}
	if r.Candidate != "" && !commitPattern.MatchString(r.Candidate) {
		problems = append(problems, fmt.Errorf("candidate %q is not a full commit id", r.Candidate))
	}
	if len(r.Evidence.Findings) > MaxStopFindings {
		problems = append(problems, fmt.Errorf("evidence carries %d findings, more than %d", len(r.Evidence.Findings), MaxStopFindings))
	}
	for index, finding := range r.Evidence.Findings {
		if err := finding.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("evidence finding %d: %w", index+1, err))
		}
	}
	for _, text := range []string{r.Evidence.Says, r.Evidence.CheckCommand, r.Evidence.CheckOutput, r.Evidence.ReviewSummary, r.Evidence.Provider} {
		if len(text) > MaxStopEvidenceBytes {
			problems = append(problems, fmt.Errorf("evidence text is %d bytes, more than %d", len(text), MaxStopEvidenceBytes))
		}
	}
	if r.Requested != nil {
		if err := r.Requested.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("requested: %w", err))
		}
	}
	if r.WhatFailed != nil {
		if err := r.WhatFailed.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("what_failed: %w", err))
		}
	}
	return errors.Join(problems...)
}
