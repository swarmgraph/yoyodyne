package testharness

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// WithdrawingForge withdraws the fixture forge's queued merge, answering each
// call as a test says first.
type WithdrawingForge struct {
	Mu     sync.Mutex
	Forge  *orchestratortest.Forge
	Calls  int
	Answer func(call int) error
}

func (w *WithdrawingForge) DisableAutoMerge(_ context.Context, number int) error {
	w.Mu.Lock()
	w.Calls++
	call := w.Calls
	w.Mu.Unlock()
	if w.Answer != nil {
		if err := w.Answer(call); err != nil {
			return err
		}
	}
	if number != w.Forge.Number {
		return fmt.Errorf("pull request %d is not the one the forge holds", number)
	}
	w.Forge.DropQueuedMerge()
	return nil
}

func (w *WithdrawingForge) Count() int {
	w.Mu.Lock()
	defer w.Mu.Unlock()
	return w.Calls
}

// RecordingRepair is the run's repair loop, recording each hand-back and
// refusing the first fail of them.
type RecordingRepair struct {
	Mu       sync.Mutex
	Given    []runstate.MergeQueueHandback
	Reported []runstate.MergeQueueHandback
	Fail     int
	Entity   string
}

func (r *RecordingRepair) Report(_ context.Context, _ runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) error {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	r.Reported = append(r.Reported, handback)
	return nil
}

func (r *RecordingRepair) HandBack(_ context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) error {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Fail > 0 {
		r.Fail--
		return errors.New("the repair loop could not be reached")
	}
	r.Entity = entry.RunID
	r.Given = append(r.Given, handback)
	return nil
}

func (r *RecordingRepair) Count() int {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	return len(r.Given)
}

// QueuedMergeFixture is a protected target whose verified candidate's merge the
// forge holds queued.
func QueuedMergeFixture(t *testing.T) (*PromotionFixture, *WithdrawingForge, runstate.MergeQueueGeneration) {
	t.Helper()
	f := NewPromotionFixture(t, LandProtected)
	withdrawer := &WithdrawingForge{Forge: f.Forge.Forge}
	f.Promoter.Withdrawer = withdrawer
	f.Forge.QueueMerge = true
	generation := f.Verify()
	waiting, err := f.Promote()
	if err != nil || waiting.Waiting == "" {
		t.Fatalf("Promote() = %#v, %v; want the merge queued with the forge", waiting, err)
	}
	return f, withdrawer, generation
}

func (f *PromotionFixture) Withdraw() (orchestrator.MergeQueuePromotion, error) {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.Promoter.Withdraw(ctx, QueueKey, f.Entry.EntryID, "the change is to be repaired")
}

func (f *PromotionFixture) Recover() (orchestrator.MergeQueueRecovery, error) {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.Promoter.Recover(ctx, QueueKey)
}

// AssertStillArmed checks a withdrawal left standing refuses every rewrite of
// the change and asked the forge for nothing new.
func (f *PromotionFixture) AssertStillArmed() {
	f.T.Helper()
	landing := f.Landing()
	if refusal := landing.HeadRewriteRefusal(); refusal == "" {
		f.T.Fatal("an unconfirmed withdrawal lets the change's head be rewritten")
	}
	if landing.Handback != nil || landing.Completion != nil {
		f.T.Fatalf("landing = %#v, want neither a handback nor a completion while the merge may land", landing)
	}
	if len(f.Forge.MergeRequests()) != 1 {
		f.T.Fatal("the merge was asked for again while it was being withdrawn")
	}
}

// FailingFixture is a target whose entry's candidate failed its checks.
func FailingFixture(t *testing.T, budget, spent int) (*PromotionFixture, *RecordingRepair) {
	t.Helper()
	f := NewPromotionFixture(t, LandLocally)
	// The second check passes on the target and fails only with the change on
	// it, so the failure is the change's: the queue runs it on the base as well.
	f.Worker.Pipeline.Config.Checks = []string{"test -f feature.txt", "! grep -q implemented feature.txt"}
	f.Worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = budget
	f.Run.AdmittedRun.State.Branch = "change"
	f.Run.AdmittedRun.State.RepairAttempts = spent
	repair := &RecordingRepair{}
	f.Promoter.Repair = repair
	verification, err := f.Work()
	if err != nil || verification.Verified || verification.Refusal == "" {
		t.Fatalf("Work() = %#v, %v; want the candidate refused", verification, err)
	}
	return f, repair
}

// AssertNotHandedBack checks a failure of the class given is reported, and
// charges, withdraws, and hands back nothing.
func (f *PromotionFixture) AssertNotHandedBack(class runstate.MergeQueueFailureClass) orchestrator.MergeQueueRecovery {
	f.T.Helper()
	recovered, err := f.Recover()
	if err != nil || recovered.Failure.Class != class || recovered.Handback != nil || recovered.Failure.Mover.IsOperator() {
		f.T.Fatalf("Recover() = %#v, %v; want a %s handed back to nobody", recovered, err, class)
	}
	if class.Charged() {
		f.T.Fatalf("%s is charged to the change", class)
	}
	landing, _, err := f.Queue.Landing(QueueKey, f.Entry.EntryID)
	if err != nil || landing.Handback != nil || !landing.Waiting() {
		f.T.Fatalf("landing = %#v, %v; want the entry still waiting", landing, err)
	}
	if f.Run.SaveCount() != 0 || f.Promoter.Repair.(*RecordingRepair).Count() != 0 {
		f.T.Fatal("a failure that is not the change's wrote to the run or handed it back")
	}
	return recovered
}

// LatestRun is the docket's view of the fixture's one run as it stands.
type LatestRun struct{ Run *RecordingRun }

func (l LatestRun) Recorded() ([]runstate.State, error) {
	return []runstate.State{l.Run.LatestSaved()}, nil
}

// ValidatingRun is the fixture's run store refusing what the real store
// refuses: a record that breaks a rule of the run's record, refused as
// runstate.RefusedStateError before anything is written.
type ValidatingRun struct {
	*RecordingRun
	// RefuseAll refuses every save, as a record broken in a way no hand-back
	// mends is refused.
	RefuseAll bool
}

func (v ValidatingRun) Save(state runstate.State) error {
	if v.RefuseAll {
		return runstate.RefusedStateError{Problem: errors.New("invalid run state: a rule this record breaks")}
	}
	if err := state.Validate(); err != nil {
		return runstate.RefusedStateError{Problem: err}
	}
	return v.RecordingRun.Save(state)
}

// ReleasedRunHandback is a stored code run that ended succeeded with its checks
// passed and its change admitted to the queue, the entry released after its
// forge merge was withdrawn, and the handback that release owes the run.
func ReleasedRunHandback(t *testing.T) (*PromotionFixture, ValidatingRun, runstate.MergeQueueHandback) {
	t.Helper()
	f := NewPromotionFixture(t, LandLocally)
	at := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	passed := runstate.ChecksPassed{Content: "content", Commit: strings.Repeat("a", 40), At: at}
	f.Run.AdmittedRun.State = runstate.State{
		SchemaVersion: runstate.StateSchemaVersion, RunID: f.Entry.RunID, WorkItemID: f.Entry.WorkItemID,
		ProductID: "yoyodyne", RepositoryID: "yoyodyne", Backend: domain.BackendClaudeCode,
		WorktreePath: f.Repository, Branch: "change", BaseCommit: strings.Repeat("b", 40),
		TargetBranch: "main", Status: runstate.StatusSucceeded, StartedAt: at, UpdatedAt: at, CompletedAt: &at,
		ChecksPassed: &passed, MergeQueue: &runstate.MergeQueueAdmissionRecord{
			EntryID: f.Entry.EntryID, Order: f.Entry.Order, Repository: f.Entry.Repository, TargetBranch: f.Entry.TargetBranch,
			Mode: f.Entry.Mode, ApprovedHead: f.Head, AdmittedAt: at,
		},
	}
	if err := f.Run.AdmittedRun.State.Validate(); err != nil {
		t.Fatalf("the stored code run is not a valid run state: %v", err)
	}
	handback := runstate.MergeQueueHandback{
		At: at, Continuation: runstate.MergeQueueReleased, Mover: ownership.MoverHarness,
		Reason: "the forge merge was withdrawn", Branch: "change", ApprovedHead: f.Head,
	}
	return f, ValidatingRun{RecordingRun: f.Run}, handback
}

// PassedDeveloperRun makes the fixture's run what the queue finds for a
// developer's change: ended succeeded with its checks passed, keeping its
// branch and session, and a record the real store would save. The caller sets
// the run's status to succeeded first: a run's saved status is set outside
// internal/runstate only in test files, which the run store's sweep of writers
// (internal/runstate/runrecordwriters_audit_test.go) leaves to themselves.
func (f *PromotionFixture) PassedDeveloperRun() {
	f.T.Helper()
	state := &f.Run.AdmittedRun.State
	if state.Status != runstate.StatusSucceeded {
		f.T.Fatalf("the fixture's run has status %q; set it to succeeded before PassedDeveloperRun", state.Status)
	}
	state.SchemaVersion = runstate.StateSchemaVersion
	state.ProductID, state.RepositoryID = "yoyodyne", "yoyodyne"
	state.Backend = domain.BackendClaudeCode
	started := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	completed := started.Add(time.Hour)
	state.StartedAt, state.UpdatedAt, state.CompletedAt = started, completed, &completed
	if state.ReviewHeadCommit != "" && state.ReviewBaseCommit == "" {
		state.ReviewBaseCommit = f.Local("main")
	}
	state.TargetBranch = "main"
	state.Branch = "change"
	state.WorktreePath = f.Repository
	state.BaseCommit = f.Local("main")
	state.ChecksPassed = &runstate.ChecksPassed{
		Content: strings.Repeat("c", 40), Attempt: state.RepairAttempts, Commands: []string{"make test"},
		At: time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC),
	}
	if state.HarnessAuthored() {
		f.T.Fatal("the fixture's run is harness-authored, want a developer's run")
	}
	if err := state.Validate(); err != nil {
		f.T.Fatalf("the fixture's run would not be saved before any hand-back: %v", err)
	}
}
