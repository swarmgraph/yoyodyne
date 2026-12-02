package orchestrator

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// lockedSpendLog is the cost log as a test reads it back, taking lines from a
// review and its shadow at once.
type lockedSpendLog struct {
	mu    sync.Mutex
	lines []runstate.Spend
}

func (l *lockedSpendLog) Append(line runstate.Spend) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, line)
	return nil
}

func (l *lockedSpendLog) ReportedSessionTotal(string) (float64, bool, error) { return 0, false, nil }

func (l *lockedSpendLog) List() ([]runstate.Spend, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]runstate.Spend(nil), l.lines...), nil
}

func (l *lockedSpendLog) Read() (runstate.SpendLog, error) {
	lines, err := l.List()
	return runstate.SpendLog{Lines: lines}, err
}

// shadowedQueue is a queue fixture whose reviewer answers by model: the
// counting review on the configured model, the shadow on sonnet. A shadow
// answer of "" fails the shadow's provider call.
func shadowedQueue(t *testing.T, shadowOn bool, counting, shadow string) (*queueFixture, *orchestratortest.Backend, *lockedSpendLog) {
	t.Helper()
	fixture := newQueueFixture(t)
	provider := &orchestratortest.Backend{DeveloperSession: "developer-session", ReviewerSession: "reviewer-session"}
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role != domain.RoleReviewer {
			return backend.RunResult{}, errors.New("only the reviewer is asked here")
		}
		verdict, session, cost := counting, "counting-session", 1.0
		if request.Model == "sonnet" {
			verdict, session, cost = shadow, "shadow-session", 0.5
		}
		if verdict == "" {
			return backend.RunResult{}, errors.New("the shadow's provider went away")
		}
		last, err := emitTerminal(request, domain.RoleReviewer, cost, false)
		if err != nil {
			return backend.RunResult{}, err
		}
		return backend.RunResult{
			Backend: domain.BackendClaudeCode, SessionID: session, ResolvedModel: request.Model, FinalText: verdict,
			Process: execution.ProcessResult{Status: execution.ProcessSucceeded}, LastEvent: last,
			CostUSD: cost, CostReported: true,
		}, nil
	}
	log := &lockedSpendLog{}
	fixture.worker.Pipeline.Reviewer = review.Reviewer{Backend: provider, Model: testReviewerModel, Spend: log}
	if shadowOn {
		fixture.worker.Pipeline.Config.Execution.ReviewerModels.ShadowMergeQueue = config.ModelKindCheaper
	}
	return fixture, provider, log
}

func reviewerModels(provider *orchestratortest.Backend) []string {
	var models []string
	for _, request := range provider.RequestsForRole(domain.RoleReviewer) {
		models = append(models, request.Model)
	}
	return models
}

func TestAQueueReviewIsNotShadowedWhileTheSettingIsOff(t *testing.T) {
	t.Parallel()

	fixture, provider, log := shadowedQueue(t, false, approveVerdict, repairVerdict)
	verification, err := fixture.work()
	if err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the candidate verified", verification, err)
	}
	if models := reviewerModels(provider); len(models) != 1 || models[0] != testReviewerModel {
		t.Fatalf("reviewer models = %v, want the counting review alone", models)
	}
	generation := fixture.generations()[0]
	if generation.ShadowReview != nil {
		t.Fatalf("shadow = %+v, want none", generation.ShadowReview)
	}
	if lines, _ := log.List(); len(lines) != 1 || lines[0].Comparison {
		t.Fatalf("cost lines = %+v, want the counting review's alone", lines)
	}
}

// The shadow sends back a change the counting review approves. The candidate
// is verified on the counting verdict, and the shadow's verdict, findings,
// session and cost are recorded beside it.
func TestAShadowThatSendsBackAnApprovedCandidateDecidesNothing(t *testing.T) {
	t.Parallel()

	fixture, provider, log := shadowedQueue(t, true, approveVerdict, repairVerdict)
	verification, err := fixture.work()
	if err != nil || !verification.Verified || verification.Refusal != "" {
		t.Fatalf("Work() = %#v, %v; want the candidate verified on the counting approval", verification, err)
	}
	models := reviewerModels(provider)
	if len(models) != 2 || !strings.Contains(strings.Join(models, ","), testReviewerModel) || !strings.Contains(strings.Join(models, ","), "sonnet") {
		t.Fatalf("reviewer models = %v, want the counting review and the shadow on sonnet", models)
	}
	generation := fixture.generations()[0]
	if generation.Review == nil || generation.Review.Decision != "approve" || generation.Review.SessionID != "counting-session" {
		t.Fatalf("counting review = %+v, want the approval", generation.Review)
	}
	shadow := generation.ShadowReview
	if !shadow.Reached() || shadow.Decision != "repair" || shadow.Model != "sonnet" || shadow.Binding != generation.Binding() || len(shadow.Findings) == 0 {
		t.Fatalf("shadow = %+v, want the repair on sonnet with its findings", shadow)
	}
	if len(shadow.Sessions) != 1 || shadow.Sessions[0] != "shadow-session" {
		t.Fatalf("shadow sessions = %v, want the one it ran in", shadow.Sessions)
	}
	// The shadow wrote nothing to the generation's stream, which the counting
	// review numbers.
	fixture.events.mu.Lock()
	for _, event := range fixture.events.events {
		if strings.Contains(string(event.Payload), "sonnet") {
			t.Errorf("the generation's stream carries a shadow event: %s %s", event.Type, event.Payload)
		}
	}
	fixture.events.mu.Unlock()

	lines, _ := log.List()
	if len(lines) != 2 {
		t.Fatalf("cost lines = %+v, want the counting review's and the shadow's", lines)
	}
	for _, line := range lines {
		if line.Comparison != (line.SessionID == "shadow-session") || line.Phase != runstate.SpendPhaseReview || line.RunID != fixture.entry.RunID {
			t.Fatalf("cost line %+v: only the shadow's is marked a comparison, both are the run's reviews", line)
		}
	}

	// The comparison reads the two verdicts and what each cost.
	listing := readmodel.ReadShadowReviews(readmodel.ShadowReviewSources{Queues: fixture.queue, Spend: log, Kind: "cheaper"})
	if listing.Problem != "" || listing.Compared != 1 || listing.Agreements != 0 || listing.ShadowSentBackApproved != 1 || len(listing.Entries) != 1 {
		t.Fatalf("listing = %+v", listing)
	}
	entry := listing.Entries[0]
	if entry.CountingDecision != "approve" || entry.ShadowDecision != "repair" || entry.CountingCostUSD != 1 || entry.ShadowCostUSD != 0.5 {
		t.Fatalf("entry = %+v, want both verdicts and both costs", entry)
	}
}

// The shadow approves a change the counting review sends back. The candidate
// is refused on the counting verdict.
func TestAShadowThatApprovesARefusedCandidateDecidesNothing(t *testing.T) {
	t.Parallel()

	fixture, _, _ := shadowedQueue(t, true, repairVerdict, approveVerdict)
	verification, err := fixture.work()
	if err != nil || verification.Verified || !strings.Contains(verification.Refusal, `"repair"`) {
		t.Fatalf("Work() = %#v, %v; want the refusal for the counting repair", verification, err)
	}
	if shadow := fixture.generations()[0].ShadowReview; !shadow.Reached() || shadow.Decision != "approve" {
		t.Fatalf("shadow = %+v, want its approval recorded", shadow)
	}
}

// A shadow whose provider fails is recorded as reaching no verdict, and the
// candidate goes on on the counting review.
func TestAShadowThatFailsIsRecordedAndTheCandidateGoesOn(t *testing.T) {
	t.Parallel()

	fixture, _, _ := shadowedQueue(t, true, approveVerdict, "")
	verification, err := fixture.work()
	if err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the candidate verified on the counting approval", verification, err)
	}
	shadow := fixture.generations()[0].ShadowReview
	if shadow == nil || shadow.Reached() || shadow.FinishedAt == nil || !strings.Contains(shadow.Problem, "the shadow review failed") {
		t.Fatalf("shadow = %+v, want it recorded as failed", shadow)
	}
}
