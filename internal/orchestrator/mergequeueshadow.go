package orchestrator

// A merge queue candidate's review made a second time on another model, beside
// the review that counts (execution.reviewer_models.shadow_merge_queue;
// runstate/mergequeueshadow.go).
//
// With the trial on, each asking of a candidate's review that has no shadow
// verdict yet starts the shadow at the same moment as the counting review, so
// the queue waits for the slower of the two rather than for both one after the
// other. The shadow is the same reviewer — the reviewer role, under its own
// persona and contract, on the same endpoint and account, over the same
// request — asked on the model the setting's kind names for that provider. Its
// verdict, findings and the sessions it ran in are written onto the generation
// beside the counting review, and nothing reads them to decide anything: what
// the queue does with the candidate is the counting review's alone, and a
// shadow that fails is recorded as reaching no verdict.
//
// The shadow writes nothing to the generation's event stream: the counting
// review's events are numbered on that stream as they arrive, and a second
// writer beside it would number over them. What the shadow cost is in the cost
// log, on lines marked as a comparison that name its sessions, which is how
// `yoyo model-trial merge-queue` reads it back (readmodel/mergequeueshadow.go).
// Its process is written onto the generation and holds the review stage's hold
// as the counting review's does, so a later worker sees it running.
//
// A counting review that ends with no verdict stops the shadow, since that
// asking is set aside and made again; the shadow is made again with it.

import (
	"context"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/cost/costevent"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// shadowStoppedProblem is what a shadow stopped because the counting review
// reached no verdict is recorded as.
const shadowStoppedProblem = "the shadow review was stopped because the counting review reached no verdict; it is made again with the next asking"

// shadowAsking is one shadow review under way.
type shadowAsking struct {
	done    chan struct{}
	cancel  context.CancelFunc
	stopped bool
	record  runstate.MergeQueueShadowReview
}

// beginShadowReview starts the candidate's shadow review beside the counting
// one, and is nil where none is to be made: the trial is off, the provider
// names no model of its kind other than the counting review's, or the
// candidate already has a shadow verdict.
func (w MergeQueueWorker) beginShadowReview(ctx context.Context, launched launches, generation runstate.MergeQueueGeneration, reviewer ChangeReviewer, countingModel string, provider domain.Backend, account string, request review.Request) *shadowAsking {
	if generation.ShadowReview.Reached() {
		return nil
	}
	model, on := w.Pipeline.Config.MergeQueueShadowModel(provider, countingModel)
	if !on {
		return nil
	}
	shadow := &shadowAsking{done: make(chan struct{}), record: runstate.MergeQueueShadowReview{
		Binding: generation.Binding(), StartedAt: w.now(), Model: model, Provider: provider, AccountAlias: account,
	}}
	choosing, ok := reviewer.(modelChoosingReviewer)
	if !ok {
		shadow.settleRecord(w.now(), "the shadow review was not made: this reviewer cannot be asked to review on another model")
		close(shadow.done)
		return shadow
	}
	shadowCtx, cancel := context.WithCancel(ctx)
	shadow.cancel = cancel
	request.Reask = nil
	request.LaunchGate = nil
	request.Spend.Comparison = true
	request.EventSink = func(event execution.Event) error {
		if costevent.Carries(event) {
			shadow.record.Sessions = withSession(shadow.record.Sessions, eventSession(event))
		}
		return nil
	}
	go func() {
		defer close(shadow.done)
		gate, err := launched.gate("")
		if err != nil {
			shadow.settleRecord(w.now(), "the shadow review was not made: "+err.Error())
			return
		}
		request.LaunchGate = gate
		result, err := choosing.OnModel(model).Review(shadowCtx, request)
		if gate != nil && gate.Hold != nil {
			_ = gate.Hold.Close()
		}
		shadow.record.Sessions = withSession(shadow.record.Sessions, result.SessionID)
		shadow.record.ResolvedModel = result.ResolvedModel
		switch {
		case err != nil:
			shadow.settleRecord(w.now(), "the shadow review failed: "+err.Error())
		case !result.Decision.Valid():
			shadow.settleRecord(w.now(), "the shadow review returned no verdict the contract accepts")
		case result.RequestedModel != model:
			shadow.settleRecord(w.now(), "the shadow reviewer ran with model "+result.RequestedModel+", not "+model)
		default:
			shadow.record.Decision = string(result.Decision)
			shadow.record.Summary = boundedReviewSummary(result.Verdict.Summary)
			shadow.record.Findings = durableFindings(result.Verdict.Findings)
			shadow.settleRecord(w.now(), "")
		}
	}()
	return shadow
}

// settleRecord ends the record, with why it reached no verdict where it did not.
func (s *shadowAsking) settleRecord(at time.Time, problem string) {
	finished := at.UTC()
	s.record.FinishedAt = &finished
	if problem = strings.TrimSpace(problem); problem != "" {
		s.record.Decision, s.record.Summary, s.record.Findings = "", "", nil
		s.record.Problem = boundedEvidence(problem)
	}
}

// settle waits for the shadow and answers its record. A counting review that
// reached no verdict stops it first. It is nil where no shadow was started.
func (s *shadowAsking) settle(countingReached bool) *runstate.MergeQueueShadowReview {
	if s == nil {
		return nil
	}
	if !countingReached && s.cancel != nil {
		s.stopped = true
		s.cancel()
	}
	<-s.done
	if s.cancel != nil {
		s.cancel()
	}
	if s.stopped && !s.record.Reached() {
		s.settleRecord(*s.record.FinishedAt, shadowStoppedProblem)
	}
	record := s.record
	return &record
}
