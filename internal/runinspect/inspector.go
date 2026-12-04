package runinspect

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// Runs is the run store an inspector reads. *runstate.Store is one.
type Runs interface {
	Read(runID string) (runstate.State, error)
	Holder(runID string) (*runstate.LeaseHolder, error)
	Worker(state runstate.State, now time.Time) runstate.WorkerReading
	Incomplete() ([]runstate.State, error)
}

// Inspector answers both tools for one product.
type Inspector struct {
	Runs Runs
	// Remains is what is asked whether a run's branch and worktree are there;
	// nil reports what the record says, marked as not checked.
	Remains readmodel.Remains
	// RedactValues are removed from everything handed back.
	RedactValues []string
	Now          func() time.Time
	// Invocations is the record of what each developer and reviewer invocation
	// was sent. It supplies the list shown with a run, never the text; nil shows
	// no list. *runstate.InvocationStore is one.
	Invocations InvocationList
}

// InvocationList is the part of the record of what invocations were sent that an
// inspection reads.
type InvocationList interface {
	List(runID string) ([]runstate.InvocationEntry, error)
}

// InvocationPartSummary is one part of one message of an invocation: what it is
// called, how big it is, and where it came from. It carries none of its text.
type InvocationPartSummary struct {
	Message string `json:"message"`
	Name    string `json:"name"`
	Origin  string `json:"origin"`
	Bytes   int    `json:"bytes"`
}

// InvocationSummary is one invocation of the run with its parts, in the order
// sent. `yoyo invocations <run> <number>` shows the text.
type InvocationSummary struct {
	Number  int                     `json:"number"`
	Role    string                  `json:"role"`
	Started time.Time               `json:"started"`
	Backend string                  `json:"backend"`
	Model   string                  `json:"model,omitempty"`
	Bytes   int                     `json:"bytes"`
	Parts   []InvocationPartSummary `json:"parts"`
}

func (i Inspector) now() time.Time {
	if i.Now == nil {
		return time.Now().UTC()
	}
	return i.Now().UTC()
}

// Inspection is one run as it stood when it was read.
type Inspection struct {
	ObservedAt time.Time `json:"observed_at"`
	// Record is the run record as JSON, cut at MaxRecordBytes where it is
	// longer; RecordCut declares the cut and RecordBytes is the whole size.
	Record      string `json:"record,omitempty"`
	RecordBytes int    `json:"record_bytes"`
	RecordCut   bool   `json:"record_cut"`
	// StopReason is the reason the run stopped, whole as the record keeps it,
	// given apart from the record so it is read whole however large the record
	// is and wherever the record is cut. It is empty for a run that has not
	// stopped. StopReasonCut declares a reason longer than MaxStopReasonBytes,
	// and StopReasonBytes is its whole size.
	StopReason      string `json:"stop_reason,omitempty"`
	StopReasonBytes int    `json:"stop_reason_bytes,omitempty"`
	StopReasonCut   bool   `json:"stop_reason_cut,omitempty"`
	// RecordProblem is why the record could not be read, and every answer below
	// that depends on it is then missing or uncertain.
	RecordProblem string          `json:"record_problem,omitempty"`
	Status        runstate.Status `json:"status,omitempty"`
	Phase         runstate.Phase  `json:"phase,omitempty"`
	// LeaseHolder is the stamp beside the run's lease, absent where nothing
	// holds it; LeaseHolderProblem is why it could not be read.
	LeaseHolder        *runstate.LeaseHolder  `json:"lease_holder,omitempty"`
	LeaseHolderProblem string                 `json:"lease_holder_problem,omitempty"`
	Worker             runstate.WorkerReading `json:"worker"`
	// Remains is whether the run's branch and worktree exist, as the repository
	// was asked.
	Remains          *triage.Found `json:"remains,omitempty"`
	Reservation      *Reservation  `json:"reservation,omitempty"`
	Wait             *Wait         `json:"wait,omitempty"`
	LastContinuation *Continuation `json:"last_continuation,omitempty"`
	LastRefusal      *Refusal      `json:"last_refusal,omitempty"`
	// Invocations lists what each developer and reviewer invocation was sent,
	// by part and size and with no text; InvocationsProblem is why the list could
	// not be read.
	Invocations        []InvocationSummary `json:"invocations,omitempty"`
	InvocationsProblem string              `json:"invocations_problem,omitempty"`
}

// Reservation is what the run holds that another run could otherwise take: a
// run in flight holds its work item, and a developer slot or a document
// landing unless it is paused on work its item waits on.
type Reservation struct {
	Held            bool   `json:"held"`
	DeveloperSlot   bool   `json:"developer_slot"`
	DocumentLanding bool   `json:"document_landing"`
	Says            string `json:"says"`
}

// Wait is what a run in flight is parked on and what releases it.
type Wait struct {
	Kind    string     `json:"kind"`
	Since   *time.Time `json:"since,omitempty"`
	Release string     `json:"release"`
}

// Continuation is one time the harness took a stopped run up again.
type Continuation struct {
	Kind   string    `json:"kind"`
	At     time.Time `json:"at"`
	Reason string    `json:"reason,omitempty"`
	// Pending is a continuation recorded and not yet accepted by the pipeline.
	Pending bool `json:"pending,omitempty"`
}

// Refusal is the harness declining to continue a run by itself.
type Refusal struct {
	Kind string `json:"kind"`
	Says string `json:"says"`
}

// Inspect reads one run. It never fails: what could not be read is said where
// the answer would have been.
func (i Inspector) Inspect(ctx context.Context, runID string) Inspection {
	now := i.now()
	inspection := Inspection{ObservedAt: now}
	holder, err := i.Runs.Holder(runID)
	inspection.LeaseHolder = holder
	if err != nil {
		inspection.LeaseHolderProblem = err.Error()
	}
	state, err := i.Runs.Read(runID)
	if err != nil {
		inspection.RecordProblem = err.Error()
		inspection.Worker = runstate.WorkerReading{Liveness: runstate.WorkerUncertain, Says: "the run record could not be read, so its worker cannot be named", ObservedAt: now}
		return i.redactInspection(inspection)
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		inspection.RecordProblem = fmt.Sprintf("encode the run record: %v", err)
	} else {
		inspection.RecordBytes = len(encoded)
		inspection.Record, inspection.RecordCut = cut(string(encoded), MaxRecordBytes)
	}
	if reason := stopReasonOf(state); reason != "" {
		inspection.StopReasonBytes = len(reason)
		inspection.StopReason, inspection.StopReasonCut = cut(reason, MaxStopReasonBytes)
	}
	inspection.Status, inspection.Phase = state.Status, state.Phase
	inspection.Worker = i.Runs.Worker(state, now)
	found := readmodel.Looking(ctx, i.Remains, func() time.Time { return now })(state)
	inspection.Remains = &found
	inspection.Reservation = reservationOf(state)
	inspection.Wait = WaitOf(state)
	inspection.LastContinuation = lastContinuation(state)
	inspection.LastRefusal = lastRefusal(state)
	inspection.Invocations, inspection.InvocationsProblem = i.invocations(runID)
	return i.redactInspection(inspection)
}

// invocations lists what each invocation of the run was sent, without text.
func (i Inspector) invocations(runID string) ([]InvocationSummary, string) {
	if i.Invocations == nil {
		return nil, ""
	}
	entries, err := i.Invocations.List(runID)
	var summaries []InvocationSummary
	for _, entry := range entries {
		summary := InvocationSummary{Number: entry.Number, Role: entry.Role, Started: entry.StartedAt, Backend: entry.Backend, Model: entry.Model, Bytes: entry.WholeSize}
		for _, message := range entry.Messages {
			for _, part := range message.Parts {
				summary.Parts = append(summary.Parts, InvocationPartSummary{Message: message.Role, Name: part.Name, Origin: part.Origin, Bytes: part.Size})
			}
		}
		summaries = append(summaries, summary)
	}
	if err != nil {
		return summaries, err.Error()
	}
	return summaries, ""
}

func (i Inspector) redactInspection(inspection Inspection) Inspection {
	redactor := execution.NewRedactor(i.RedactValues...)
	inspection.Record = redactor.Redact(inspection.Record)
	inspection.RecordProblem = redactor.Redact(inspection.RecordProblem)
	inspection.StopReason = redactor.Redact(inspection.StopReason)
	inspection.LeaseHolderProblem = redactor.Redact(inspection.LeaseHolderProblem)
	inspection.InvocationsProblem = redactor.Redact(inspection.InvocationsProblem)
	for index := range inspection.Invocations {
		for part := range inspection.Invocations[index].Parts {
			inspection.Invocations[index].Parts[part].Origin = redactor.Redact(inspection.Invocations[index].Parts[part].Origin)
		}
	}
	inspection.Worker.Says = redactor.Redact(inspection.Worker.Says)
	if inspection.Remains != nil {
		inspection.Remains.Unchecked = redactor.Redact(inspection.Remains.Unchecked)
	}
	if inspection.Wait != nil {
		inspection.Wait.Release = redactor.Redact(inspection.Wait.Release)
	}
	if inspection.LastContinuation != nil {
		inspection.LastContinuation.Reason = redactor.Redact(inspection.LastContinuation.Reason)
	}
	if inspection.LastRefusal != nil {
		inspection.LastRefusal.Says = redactor.Redact(inspection.LastRefusal.Says)
	}
	return inspection
}

// cut keeps at most limit bytes of text, ending on a whole character.
func cut(text string, limit int) (string, bool) {
	if len(text) <= limit {
		return text, false
	}
	end := limit
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end], true
}

func reservationOf(state runstate.State) *Reservation {
	reservation := &Reservation{Held: state.Status.InFlight(), DeveloperSlot: state.HoldsDeveloperSlot(), DocumentLanding: state.HoldsDocumentLanding()}
	switch {
	case reservation.DeveloperSlot:
		reservation.Says = "the run is in flight: it holds its work item and a developer slot"
	case reservation.DocumentLanding:
		reservation.Says = "the run is in flight: it holds its work item and a document landing"
	case reservation.Held:
		reservation.Says = "the run is in flight and holds its work item, but no developer slot while it waits to be continued"
	default:
		reservation.Says = fmt.Sprintf("the run is %s and holds nothing another run could take", state.Status)
	}
	return reservation
}

// WaitOf is the wait a run in flight records, in the order the sweep reads
// them (DeadRunRemedy in internal/runstate).
func WaitOf(state runstate.State) *Wait {
	if !state.Status.InFlight() {
		return nil
	}
	switch {
	case state.OperatorHeldSince != nil:
		return &Wait{Kind: "the operator's pause", Since: state.OperatorHeldSince, Release: "the operator lifting the pause"}
	case state.EpicWait != nil:
		since := state.EpicWait.Since
		return &Wait{Kind: "its epic", Since: &since, Release: state.EpicWait.Summary()}
	case state.ReadingGuardWait.Waiting():
		since := state.ReadingGuardWait.Since
		return &Wait{Kind: "the reading guard hold", Since: &since, Release: "the hold lifting, which the first reviewer or reading architect started on " + string(state.ReadingGuardWait.Provider) + " does: " + state.ReadingGuardWait.Summary()}
	case state.DependencyPause != nil:
		return &Wait{Kind: "work its item waits on", Release: fmt.Sprintf("that work closing (%s)", state.DependencyPause.Summary())}
	case state.CIWait != nil:
		pushed := state.CIWait.PushedAt
		return &Wait{Kind: "the forge's checks", Since: &pushed, Release: "the forge deciding, or the wait limit passing (" + state.CIWait.Summary() + ")"}
	case state.SpendWait != nil:
		since := state.SpendWait.Since
		return &Wait{Kind: "the shared remote taking its review round", Since: &since, Release: "the remote taking the record, which is asked for again every minute (" + state.SpendWait.Summary() + ")"}
	case state.UsageLimitResetsAt != nil || state.UsageLimitResetUnknown:
		wait := &Wait{Kind: runstate.DescribePause(state.PauseCause, state.UsageLimitKind), Since: state.UsageLimitPausedSince}
		if state.UsageLimitResetsAt != nil {
			wait.Release = "the time passing: " + state.UsageLimitResetsAt.UTC().Format(time.RFC3339)
		} else {
			wait.Release = "the provider accepting work again; no time was given"
		}
		return wait
	case state.DirectivePause != nil:
		return &Wait{Kind: "a directive", Release: fmt.Sprintf("directive %s being resolved: %s", state.DirectivePause.DirectiveID, state.DirectivePause.Unresolved)}
	case state.TrackerPause != nil:
		return &Wait{Kind: "the tracker not answering", Release: "the tracker answering " + state.TrackerPause.Boundary}
	case state.ForgeWait != nil:
		since := state.ForgeWait.Since
		return &Wait{Kind: "GitHub not being reachable at the merge step", Since: &since, Release: "GitHub answering; " + state.ForgeWait.Says()}
	}
	return nil
}

// continuations are every continuation the record names, oldest first.
func continuations(state runstate.State) []Continuation {
	var all []Continuation
	for _, c := range state.SweepContinuations {
		all = append(all, Continuation{Kind: "the sweep continued a wait it served", At: c.ContinuedAt, Reason: c.Reason})
	}
	for _, c := range state.CheckStageContinuations {
		all = append(all, Continuation{Kind: "continued at its checks", At: c.ContinuedAt, Reason: c.Reason})
	}
	for _, c := range state.IntegrationResumptions {
		all = append(all, Continuation{Kind: "integration resumed", At: c.ResumedAt, Reason: c.Reason})
	}
	for _, c := range state.RepairContinuations {
		all = append(all, Continuation{Kind: "repair", At: c.ContinuedAt, Reason: c.Reason, Pending: c.DispatchPending})
	}
	// A continuation the development manager asked for through run.recover is
	// pending until the pipeline takes it up; one the work session refused is
	// not a continuation at all, and is the run's last refusal instead.
	if c := state.RecoveryContinuation; c != nil && c.Refused == "" {
		continuation := Continuation{Kind: "continuation the development manager asked for (" + string(c.Action) + ", request " + c.RequestID + ")", At: c.RequestedAt, Reason: c.Reason, Pending: c.TakenUpAt == nil}
		if c.TakenUpAt != nil {
			continuation.At = *c.TakenUpAt
		}
		// What it is waiting on, and for a finished merge what it came to, are
		// said beside her reasoning so the one entry is the request's whole account.
		if c.Waiting != "" && c.WaitingSince != nil {
			continuation.Reason += fmt.Sprintf(" — waiting since %s: %s", c.WaitingSince.UTC().Format(time.RFC3339), c.Waiting)
		}
		if c.TakenUpAt != nil && c.Action == runstate.RecoverFinishMerge && state.Integration != nil {
			continuation.Reason += fmt.Sprintf(" — merged into %s at %s", state.Integration.TargetBranch, state.Integration.TargetCommit)
		}
		all = append(all, continuation)
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].At.Before(all[b].At) })
	return all
}

func lastContinuation(state runstate.State) *Continuation {
	all := continuations(state)
	if len(all) == 0 {
		return nil
	}
	return &all[len(all)-1]
}

func lastRefusal(state runstate.State) *Refusal {
	switch {
	case state.RecoveryContinuation != nil && state.RecoveryContinuation.Refused != "":
		return &Refusal{Kind: "carrying out the development manager's request (" + string(state.RecoveryContinuation.Action) + ", request " + state.RecoveryContinuation.RequestID + ")", Says: state.RecoveryContinuation.Refused}
	case state.CheckStageContinuationRefused != "":
		return &Refusal{Kind: "continuing at its checks", Says: state.CheckStageContinuationRefused}
	case state.StallContinuationRefused != "":
		return &Refusal{Kind: "continuing after a silent stream", Says: state.StallContinuationRefused}
	}
	return nil
}

// stopReasonOf is the reason a run stopped, in the words every surface uses:
// the reviewer's or the landing's escalation where the run was escalated, and
// otherwise the run's own reason. It is empty for a run that has not ended or
// that ended having succeeded.
func stopReasonOf(state runstate.State) string {
	if !state.Status.Terminal() {
		return ""
	}
	if state.Escalated() {
		if reason := strings.TrimSpace(state.EscalationReason()); reason != "" {
			return reason
		}
	}
	if state.Outcome() == runstate.OutcomeSucceeded {
		return ""
	}
	return strings.TrimSpace(state.Reason())
}
