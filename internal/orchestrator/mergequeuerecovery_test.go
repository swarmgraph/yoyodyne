package orchestrator

// The merge queue's withdrawal and failure recovery: a queued merge is taken
// back and confirmed before the change is handed anywhere, a merge that lands
// first is completed once and never replayed, a process stopped around any
// request or record is finished from what the record and the forge show, a
// failed candidate keeps its evidence and is read for what it says, and only a
// defect of the change spends anything — out of the run's own budget, which no
// restart refills.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/protectedpath"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// withdrawingForge withdraws the fixture forge's queued merge, answering each
// call as a test says first.
type withdrawingForge struct {
	mu     sync.Mutex
	forge  *orchestratortest.Forge
	calls  int
	answer func(call int) error
}

func (w *withdrawingForge) DisableAutoMerge(_ context.Context, number int) error {
	w.mu.Lock()
	w.calls++
	call := w.calls
	w.mu.Unlock()
	if w.answer != nil {
		if err := w.answer(call); err != nil {
			return err
		}
	}
	if number != w.forge.Number {
		return fmt.Errorf("pull request %d is not the one the forge holds", number)
	}
	w.forge.DropQueuedMerge()
	return nil
}

func (w *withdrawingForge) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.calls
}

// recordingRepair is the run's repair loop, recording each hand-back and
// refusing the first fail of them.
type recordingRepair struct {
	mu       sync.Mutex
	given    []runstate.MergeQueueHandback
	reported []runstate.MergeQueueHandback
	fail     int
	entity   string
}

func (r *recordingRepair) Report(_ context.Context, _ runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reported = append(r.reported, handback)
	return nil
}

func (r *recordingRepair) HandBack(_ context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) (runstate.MergeQueueHandbackBecame, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fail > 0 {
		r.fail--
		return runstate.MergeQueueHandbackBecame{}, errors.New("the repair loop could not be reached")
	}
	r.entity = entry.RunID
	r.given = append(r.given, handback)
	return runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackToDevelopmentManager}, nil
}

func (r *recordingRepair) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.given)
}

// queuedMergeFixture is a protected target whose verified candidate's merge the
// forge holds queued.
func queuedMergeFixture(t *testing.T) (*promotionFixture, *withdrawingForge, runstate.MergeQueueGeneration) {
	t.Helper()
	f := newPromotionFixture(t, landProtected)
	withdrawer := &withdrawingForge{forge: f.forge.Forge}
	f.promoter.Withdrawer = withdrawer
	f.forge.QueueMerge = true
	generation := f.verify()
	waiting, err := f.promote()
	if err != nil || waiting.Waiting == "" {
		t.Fatalf("Promote() = %#v, %v; want the merge queued with the forge", waiting, err)
	}
	return f, withdrawer, generation
}

func (f *promotionFixture) withdraw() (MergeQueuePromotion, error) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.promoter.Withdraw(ctx, queueKey, f.entry.EntryID, "the change is to be repaired")
}

func (f *promotionFixture) recover() (MergeQueueRecovery, error) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.promoter.Recover(ctx, queueKey)
}

// assertStillArmed checks a withdrawal left standing refuses every rewrite of
// the change and asked the forge for nothing new.
func (f *promotionFixture) assertStillArmed() {
	f.t.Helper()
	landing := f.landing()
	if refusal := landing.HeadRewriteRefusal(); refusal == "" {
		f.t.Fatal("an unconfirmed withdrawal lets the change's head be rewritten")
	}
	if landing.Handback != nil || landing.Completion != nil {
		f.t.Fatalf("landing = %#v, want neither a handback nor a completion while the merge may land", landing)
	}
	if len(f.forge.MergeRequests()) != 1 {
		f.t.Fatal("the merge was asked for again while it was being withdrawn")
	}
}

func TestAConfirmedWithdrawalSetsTheQueuedMergeAsideAndAsksForNothingMore(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := queuedMergeFixture(t)
	base := f.local("main")
	if refusal := f.landing().HeadRewriteRefusal(); refusal == "" {
		t.Fatal("a queued merge lets the change's head be rewritten")
	}
	withdrawn, err := f.withdraw()
	if err != nil || !withdrawn.Withdrawn || withdrawn.Landed || withdrawn.stopped() {
		t.Fatalf("Withdraw() = %#v, %v; want the merge withdrawn", withdrawn, err)
	}
	if f.forge.Queued || withdrawer.count() != 1 {
		t.Fatalf("forge queued %v after %d withdrawals, want one withdrawal that took the merge back", f.forge.Queued, withdrawer.count())
	}
	attempt, _ := f.landing().Current()
	if !attempt.Withdrawn() || attempt.SetAside == nil || attempt.Withdrawal.PullRequest != attempt.PullRequest || attempt.Withdrawal.Pinned != attempt.Candidate {
		t.Fatalf("attempt = %#v, want its pinned merge confirmed withdrawn and the attempt set aside", attempt)
	}
	if refusal := f.landing().HeadRewriteRefusal(); refusal != "" {
		t.Fatalf("HeadRewriteRefusal() after confirmation = %q, want none", refusal)
	}
	// A withdrawal asked for outside a recovery releases the entry: its turn
	// ends with the harness named as who moves next, and nothing asks for the
	// merge again or builds the entry again.
	released := f.landing().Handback
	if released == nil || released.Continuation != runstate.MergeQueueReleased || released.Mover != ownership.MoverHarness || released.Class != "" {
		t.Fatalf("handback = %#v, want the entry released to the harness", released)
	}
	// An entry admitted behind it is the next one promoted, not held behind it.
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	behind, _, err := f.queue.Admit(context.Background(), runstate.MergeQueueAdmission{
		Key: queueKey, WorkItemID: "yoyodyne-later", WorkItemTitle: "Later work", RunID: runID,
		ApprovedHead: f.head, IntegrationPolicy: "automatic", Mode: runstate.MergeQueueHarness, ModeEvidence: harnessModeEvidence(),
	})
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.promote()
	if err != nil || again.Entry.EntryID != behind.EntryID || len(f.forge.MergeRequests()) != 1 || len(f.landing().Attempts) != 1 {
		t.Fatalf("Promote() after the withdrawal = %#v, %v; want the entry behind it taken up and nothing asked again", again, err)
	}
	if recovered, err := f.recover(); err != nil || recovered.Entry.EntryID == f.entry.EntryID {
		t.Fatalf("Recover() after the release = %#v, %v; want the released entry left alone", recovered, err)
	}
	// The worker moves on to the entry behind it, whose run this fixture never
	// made, so reading that run is the error it stops on.
	if verification, _ := f.work(); verification.Entry.EntryID != behind.EntryID {
		t.Fatalf("Work() after the withdrawal = %#v; want the entry behind the released one taken up", verification)
	}
	if f.local("main") != base || f.run.saveCount() != 0 {
		t.Fatal("a withdrawal moved the target or wrote to the run")
	}
	// Asked again, the withdrawal is already done and the forge is not asked.
	if repeated, err := f.withdraw(); err != nil || !repeated.Withdrawn || withdrawer.count() != 1 {
		t.Fatalf("Withdraw() again = %#v, %v after %d forge calls; want it done without asking", repeated, err, withdrawer.count())
	}
}

// failingFixture is a target whose entry's candidate failed its checks.
func failingFixture(t *testing.T, budget, spent int) (*promotionFixture, *recordingRepair) {
	t.Helper()
	f := newPromotionFixture(t, landLocally)
	// The second check passes on the target and fails only with the change on
	// it, so the failure is the change's: the queue runs it on the base as well.
	f.worker.Pipeline.Config.Checks = []string{"test -f feature.txt", "! grep -q implemented feature.txt"}
	f.worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = budget
	f.run.admittedRun.state.Branch = "change"
	f.run.admittedRun.state.RepairAttempts = spent
	repair := &recordingRepair{}
	f.promoter.Repair = repair
	verification, err := f.work()
	if err != nil || verification.Verified || verification.Refusal == "" {
		t.Fatalf("Work() = %#v, %v; want the candidate refused", verification, err)
	}
	return f, repair
}

// The queue's records keep a bounded summary that never names the findings, so a
// finding past that bound reaches the repair only by being carried whole.
func TestARepairOfAQueueReviewIsGivenEveryFindingWhole(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("the sentence says the change waits when it does not; ", 160) + "the end of the long finding"
	verdict := fmt.Sprintf(`{"decision":"repair","summary":%q,"findings":[{"severity":"major","message":%q,"location":{"file":"docs/operations.md","line":1880}},{"severity":"minor","message":"the second finding","location":{"file":"feature.txt","line":1}}]}`,
		strings.Repeat("one statement is false. ", 100)+"the end of the summary", long)
	f := newPromotionFixture(t, landLocally, verdict)
	f.run.admittedRun.state.Branch = "change"
	f.run.admittedRun.state.Status = runstate.StatusSucceeded
	f.run.admittedRun.state.ProductID = "yoyodyne"
	f.run.admittedRun.state.TargetBranch = "main"
	f.run.admittedRun.state.WorktreePath = f.repository
	f.run.admittedRun.state.BaseCommit = f.local("main")
	f.worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = 2
	f.promoter.Repair = MergeQueueRunHandback{Store: f.run, Tracker: f.tracker}
	if verification, err := f.work(); err != nil || verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the repair verdict refused", verification, err)
	}
	if recovered, err := f.recover(); err != nil || recovered.Handback == nil || strings.Contains(recovered.Handback.Reason, "second finding") {
		t.Fatalf("Recover() = %#v, %v; want a hand-back whose reason holds only the cut summary", recovered, err)
	}
	// Read back as the repair reads it, through the record on disk.
	encoded, err := json.Marshal(f.run.latest())
	if err != nil {
		t.Fatal(err)
	}
	var saved runstate.State
	if err := json.Unmarshal(encoded, &saved); err != nil {
		t.Fatal(err)
	}
	if err := saved.CheckFailure.Validate(); err != nil {
		t.Fatalf("the recorded hand-back is not valid: %v", err)
	}
	if stops := saved.CheckFailure.QueueReview; stops == nil || stops.ReviewedCommit != f.generations()[0].Candidate {
		t.Fatalf("queue review = %#v, want the candidate's", stops)
	}
	prompt, err := resumedDeveloperPrompt(saved, "", "", "", "/scratch", nil, gitworktree.DiffLimits{}, shippedDeveloperTools(), protectedpath.Set{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{long, "the second finding", "docs/operations.md", "the end of the summary", "The merge queue's review: repair required"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("the repair's prompt is missing %q", want)
		}
	}
	// A check the repair then fails keeps the same findings.
	run := &activeRun{state: saved}
	if before := run.reviewBeforeCheck(); before == nil || len(before.Findings) != 2 {
		t.Fatalf("review before the failed check = %#v, want the queue's findings kept", before)
	}
}

// A send-back over a review keeps every finding whole on the run, and each place
// that cannot hold them all — the hand-back's reason, the item's note, the
// development manager's list — says so between words and names where they are.
func TestASentBackReviewsLongFindingsCanEachBeReadWholeFromTheRun(t *testing.T) {
	t.Parallel()

	multiPart := "finding a: " + strings.Repeat("the guide docs/guides/work/landing-a-change.md says the queue waits; ", 90) +
		"finding b: " + strings.Repeat("the design docs/designs/merge-queue-design.md says it does not; ", 20) + "the end of finding b"
	second := strings.Repeat("the part description contradicts the change; ", 120) + "the end of the second finding"
	third := "the third finding"
	summary := strings.Repeat("finding a and finding b are both about one contradicted document. ", 40) + "the end of the summary"
	verdict := fmt.Sprintf(`{"decision":"repair","summary":%q,"findings":[{"severity":"major","message":%q,"location":{"file":"docs/guides/work/landing-a-change.md","line":12}},{"severity":"major","message":%q},{"severity":"minor","message":%q,"location":{"file":"feature.txt","line":1}}]}`,
		summary, multiPart, second, third)
	f := newPromotionFixture(t, landLocally, verdict)
	f.run.admittedRun.state.Branch = "change"
	f.run.admittedRun.state.Status = runstate.StatusSucceeded
	f.run.admittedRun.state.ProductID = "yoyodyne"
	f.run.admittedRun.state.TargetBranch = "main"
	f.run.admittedRun.state.WorktreePath = f.repository
	f.run.admittedRun.state.BaseCommit = f.local("main")
	// The run's own approving review had a finding of its own, which is not the
	// one the send-back is about.
	f.run.admittedRun.state.ReviewFindingDetails = []runstate.Finding{{Severity: runstate.SeverityMinor, Message: "the approval's own remark"}}
	f.worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = 2
	f.promoter.Repair = MergeQueueRunHandback{Store: f.run, Tracker: f.tracker}
	if verification, err := f.work(); err != nil || verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the repair verdict refused", verification, err)
	}
	recovered, err := f.recover()
	if err != nil || recovered.Handback == nil {
		t.Fatalf("Recover() = %#v, %v; want a hand-back", recovered, err)
	}
	item, run := f.entry.WorkItemID, f.entry.RunID
	where := queueReviewReadAt(item, run)

	// The reason is shortened between words and names where the rest is.
	reason := recovered.Handback.Reason
	if len(reason) > maxHandbackReasonBytes || !strings.HasSuffix(reason, oneline.Shortened+where+"]") {
		t.Fatalf("hand-back reason = %q, want it shortened and ending on where the whole review is", reason)
	}
	kept := strings.TrimSpace(strings.TrimSuffix(reason, oneline.Shortened+where+"]"))
	if last := kept[strings.LastIndexByte(kept, ' ')+1:]; !strings.Contains(" "+summary+" ", " "+last+" ") {
		t.Fatalf("hand-back reason is cut inside a word, ending on %q", last)
	}

	// Each finding is read whole from the run's record, as it is saved.
	encoded, err := json.Marshal(f.run.latest())
	if err != nil {
		t.Fatal(err)
	}
	var saved runstate.State
	if err := json.Unmarshal(encoded, &saved); err != nil {
		t.Fatal(err)
	}
	queued := saved.CheckFailure.QueueReview
	if queued == nil || len(queued.Findings) != 3 || queued.Summary != summary {
		t.Fatalf("queue review on the run = %#v, want the summary and all three findings", queued)
	}
	for index, want := range []string{multiPart, second, third} {
		if queued.Findings[index].Message != want {
			t.Fatalf("finding %d on the run is %d bytes, want the %d the reviewer wrote", index+1, len(queued.Findings[index].Message), len(want))
		}
	}

	// The item's note carries what fits whole, never a part of a finding, and
	// says where the rest is.
	notes := f.tracker.BlockReason + f.tracker.Notes
	if !strings.Contains(notes, multiPart) || !strings.Contains(notes, "the end of finding b") {
		t.Fatalf("the item's note does not carry the first finding whole:\n%s", notes)
	}
	if strings.Contains(notes, "the end of the second finding") || strings.Contains(notes, third) {
		t.Fatalf("the item's note carries findings past the first that does not fit:\n%s", notes)
	}
	if !strings.Contains(notes, "The reviewer's summary and 2 of the 3 findings do not fit in this note and are not written here; "+where) {
		t.Fatalf("the item's note does not say what it left out and where it is:\n%s", notes)
	}
	if blocker := saved.Blocker; strings.Contains(blocker, multiPart) || !strings.Contains(blocker, "written whole on the work item's note; "+where) {
		t.Fatalf("the run's blocker = %q, want it to point at the note and the record rather than repeat the findings", blocker)
	}

	// The development manager's list takes the queue's review, not the approval's,
	// and a finding longer than an entry carries is shortened between words with
	// where it is whole.
	docketed := runstate.StoppedRunEntry(saved, time.Now(), "").Findings
	if len(docketed) != 3 || docketed[2].Message != third {
		t.Fatalf("docket findings = %#v, want the queue review's three", docketed)
	}
	for index, want := range []string{multiPart, second} {
		got := docketed[index].Message
		if len(got) > triage.MaxMessageBytes || !strings.HasSuffix(got, oneline.Shortened+where+"]") ||
			!strings.HasPrefix(want, strings.TrimSuffix(got, " "+oneline.Shortened+where+"]")) {
			t.Fatalf("docket finding %d = %q, want the start of the finding and where it is whole", index+1, got)
		}
	}
	if got := runstate.DocketSummary(saved); got != summary {
		t.Fatalf("docket summary = %q, want the queue reviewer's", got)
	}
	entry := triage.Entry{SchemaVersion: triage.SchemaVersion, Key: triage.Key(triage.ClassStoppedRun, run), Class: triage.ClassStoppedRun,
		ProductID: "yoyodyne", RunID: run, WorkItemID: item, RecordedAt: time.Now().UTC(), Blocker: saved.Blocker, Summary: runstate.DocketSummary(saved), Findings: docketed}
	if err := entry.Validate(); err != nil {
		t.Fatalf("a docket entry carrying the findings is refused: %v", err)
	}
}

func TestAQueueReviewRecordedWithoutItsFindingsSaysSo(t *testing.T) {
	t.Parallel()

	prompt := checkRepairPrompt("", "/scratch", nil, gitworktree.DiffLimits{}, shippedDeveloperTools(), runstate.CheckFailure{
		Command: queueReviewCommand, ExitCode: 1, Output: `the independent reviewer decided "repair" on generation 1's candidate: one false statement`,
	}, 1, 2)
	if !strings.Contains(prompt, "the findings themselves are left out") {
		t.Fatalf("prompt does not say the findings are missing:\n%s", prompt)
	}
	if cut := boundedReviewSummary(strings.Repeat("é", 4<<10)); len(cut) > queueReviewSummaryBound || !strings.HasSuffix(cut, queueReviewSummaryCut) || !utf8.ValidString(cut) {
		t.Fatalf("summary of %d bytes does not say it was cut", len(cut))
	}
}

func TestOnlyADefectOfTheChangeIsChargedAndHandedBack(t *testing.T) {
	t.Parallel()

	t.Run("target drift", func(t *testing.T) {
		t.Parallel()
		f := newPromotionFixture(t, landLocally)
		f.promoter.Repair = &recordingRepair{}
		f.verify()
		moveTarget(t, f.repository, "elsewhere.txt")
		if promoted, err := f.promote(); err != nil || !promoted.Drift {
			t.Fatalf("Promote() = %#v, %v; want drift", promoted, err)
		}
		f.assertNotHandedBack(runstate.MergeQueueTargetDrift)
	})
	t.Run("infrastructure", func(t *testing.T) {
		t.Parallel()
		f := newPromotionFixture(t, landLocally)
		f.promoter.Repair = &recordingRepair{}
		f.checks.runner = brokenRunner{}
		if _, err := f.work(); err == nil {
			t.Fatal("Work() with a broken runner = nil, want it reported")
		}
		f.assertNotHandedBack(runstate.MergeQueueInfrastructureFailure)
	})
	t.Run("target failure", func(t *testing.T) {
		t.Parallel()
		f, _ := failingFixture(t, 2, 0)
		filer := &orchestratortest.RecordingFiler{Open: []beads.WorkItem{{
			ID: "yoyodyne-red-7", Status: "open", Notes: "Filed by the harness.\n" + redLandingMarker("main", "! grep -q implemented feature.txt"),
		}}}
		f.worker.Pipeline.Filer = filer
		recovered := f.assertNotHandedBack(runstate.MergeQueueTargetFailure)
		if recovered.Failure.WaitsOn != "yoyodyne-red-7" || len(filer.Filed) != 0 {
			t.Fatalf("Recover() = %#v, filed %d; want it to wait on the existing item and file nothing", recovered, len(filer.Filed))
		}
	})
	t.Run("unreadable evidence", func(t *testing.T) {
		t.Parallel()
		f, _ := failingFixture(t, 2, 0)
		f.promoter.Queue = unreadableGenerations{flakyLandings: f.landings}
		f.assertNotHandedBack(runstate.MergeQueueUnreadableEvidence)
	})
}

// assertNotHandedBack checks a failure of the class given is reported, and
// charges, withdraws, and hands back nothing.
func (f *promotionFixture) assertNotHandedBack(class runstate.MergeQueueFailureClass) MergeQueueRecovery {
	f.t.Helper()
	recovered, err := f.recover()
	if err != nil || recovered.Failure.Class != class || recovered.Handback != nil || recovered.Failure.Mover == ownership.MoverOperator {
		f.t.Fatalf("Recover() = %#v, %v; want a %s handed back to nobody", recovered, err, class)
	}
	if class.Charged() {
		f.t.Fatalf("%s is charged to the change", class)
	}
	landing, _, err := f.queue.Landing(queueKey, f.entry.EntryID)
	if err != nil || landing.Handback != nil || !landing.Waiting() {
		f.t.Fatalf("landing = %#v, %v; want the entry still waiting", landing, err)
	}
	if f.run.saveCount() != 0 || f.promoter.Repair.(*recordingRepair).count() != 0 {
		f.t.Fatal("a failure that is not the change's wrote to the run or handed it back")
	}
	return recovered
}

// brokenRunner is a check runner that fails before judging anything.
type brokenRunner struct{}

func (brokenRunner) Run(context.Context, checks.Request, func(execution.Event) error) ([]checks.Result, uint64, error) {
	return nil, 0, errors.New("the check runner could not start")
}

// unreadableGenerations is the queue's records with the generations record
// unreadable.
type unreadableGenerations struct {
	*flakyLandings
}

func (unreadableGenerations) Generations(runstate.MergeQueueKey, string) ([]runstate.MergeQueueGeneration, error) {
	return nil, errors.New("the generations record is truncated")
}

func TestTheRunHandbackBlocksTheSameRunOnceAndChargesNothing(t *testing.T) {
	t.Parallel()

	f, _ := failingFixture(t, 2, 1)
	// The run as the queue finds it: it ended succeeded once its change was
	// approved, and keeps its branch, checkout, and session.
	f.run.admittedRun.state.Status = runstate.StatusSucceeded
	f.run.admittedRun.state.ProductID = "yoyodyne"
	f.run.admittedRun.state.TargetBranch = "main"
	f.run.admittedRun.state.WorktreePath = f.repository
	f.run.admittedRun.state.BaseCommit = f.local("main")
	store := f.run.admittedRun.StateStore.(*runstate.Store)
	docket, err := runstate.NewDocketStore(stateRootOf(store.Root()), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	docketer := &Docketer{Docket: docket, Runs: latestRun{f.run}, Decisions: store.Triage(), Reruns: store.Reruns()}
	handback := MergeQueueRunHandback{Store: f.run, Tracker: f.tracker, Docket: docketer}
	f.promoter.Repair = handback
	recovered, err := f.recover()
	if err != nil || recovered.Handback == nil || recovered.Handback.Continuation != runstate.MergeQueueContinueRepair {
		t.Fatalf("Recover() = %#v, %v; want a repair handed back", recovered, err)
	}
	if f.landing().Handback.HandedBackAt == nil {
		t.Fatal("the hand-back to the run was not written down")
	}
	saved := f.run.latest()
	if f.run.saveCount() != 1 || saved.RunID != f.entry.RunID || saved.Branch != "change" || saved.ProviderSessionID != "developer-session" {
		t.Fatalf("run saved %d times as %#v, want the same run with its branch and session saved once", f.run.saveCount(), saved)
	}
	if saved.CheckFailure == nil || saved.CheckFailure.Command != "! grep -q implemented feature.txt" || saved.Blocker == "" {
		t.Fatalf("run = %#v, want the failing check and a blocker recorded for its repair", saved)
	}
	if saved.RepairAttempts != 1 || saved.RepairBudget(f.worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan) != 2 || saved.GrantedRepairAttempts() != 0 {
		t.Fatalf("run repair attempts %d of %d, want them as they stood", saved.RepairAttempts, saved.RepairBudget(2))
	}
	if !strings.Contains(strings.Join(f.tracker.Calls, " "), "block") {
		t.Fatalf("tracker calls %v, want the item blocked on the hand-back", f.tracker.Calls)
	}
	// The run is a stopped run now, docketed for the development manager the
	// way the repair continuation takes a stoppage up: failed, with its
	// failing check returned to its developer.
	if saved.Status != runstate.StatusFailed || !saved.HandedBack() {
		t.Fatalf("run status %s, handed back %v; want a failed run whose failure was returned for repair", saved.Status, saved.HandedBack())
	}
	if err := continuableRepair(saved, triage.Found{BranchThere: true, WorktreeThere: true}); err != nil {
		t.Fatalf("the repair continuation refuses the handed-back run: %v", err)
	}
	// Its stop is one the store marks for the development manager's list as it
	// records it, and the list works it out from the run's record: the hand-back
	// writes no line for it. The fixture saves the run through a recording store
	// rather than the real one, so the rule the store marks the stop by is asked
	// directly.
	if !saved.StopGoesOnTheList(true) {
		t.Fatalf("run = %#v, want its stop one the development manager's list shows", saved)
	}
	if lines, err := docket.Lines(); err != nil || len(lines) != 0 {
		t.Fatalf("docket lines = %#v, %v; want none written", lines, err)
	}
	// Asked again for the same candidate — a process that stopped after the
	// hand-back and before writing it down — it makes nothing twice.
	calls := len(f.tracker.Calls)
	if _, err := handback.HandBack(context.Background(), f.entry, *f.landing().Handback); err != nil {
		t.Fatalf("HandBack() again = %v", err)
	}
	if f.run.saveCount() != 1 || len(f.tracker.Calls) != calls {
		t.Fatal("handing the same candidate back again wrote to the run or the item again")
	}
	if again, err := docket.Lines(); err != nil || len(again) != 0 {
		t.Fatalf("docket lines after a second hand-back = %#v, %v; want none", again, err)
	}
}

// latestRun is the docket's view of the fixture's one run as it stands.
type latestRun struct{ run *recordingRun }

func (l latestRun) Recorded() ([]runstate.State, error) {
	return []runstate.State{l.run.latest()}, nil
}

// validatingRun is the fixture's run store refusing what the real store
// refuses: a record that breaks a rule of the run's record, refused as
// runstate.RefusedStateError before anything is written.
type validatingRun struct {
	*recordingRun
	// refuseAll refuses every save, as a record broken in a way no hand-back
	// mends is refused.
	refuseAll bool
}

func (v validatingRun) Save(state runstate.State) error {
	if v.refuseAll {
		return runstate.RefusedStateError{Problem: errors.New("invalid run state: a rule this record breaks")}
	}
	if err := state.Validate(); err != nil {
		return runstate.RefusedStateError{Problem: err}
	}
	return v.recordingRun.Save(state)
}

// releasedRunHandback is a stored code run that ended succeeded with its checks
// passed and its change admitted to the queue, the entry released after its
// forge merge was withdrawn, and the handback that release owes the run.
func releasedRunHandback(t *testing.T) (*promotionFixture, validatingRun, runstate.MergeQueueHandback) {
	t.Helper()
	f := newPromotionFixture(t, landLocally)
	at := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	passed := runstate.ChecksPassed{Content: "content", Commit: strings.Repeat("a", 40), At: at}
	f.run.admittedRun.state = runstate.State{
		SchemaVersion: runstate.StateSchemaVersion, RunID: f.entry.RunID, WorkItemID: f.entry.WorkItemID,
		ProductID: "yoyodyne", RepositoryID: "yoyodyne", Backend: domain.BackendClaudeCode,
		WorktreePath: f.repository, Branch: "change", BaseCommit: strings.Repeat("b", 40),
		TargetBranch: "main", Status: runstate.StatusSucceeded, StartedAt: at, UpdatedAt: at, CompletedAt: &at,
		ChecksPassed: &passed, MergeQueue: &runstate.MergeQueueAdmissionRecord{
			EntryID: f.entry.EntryID, Order: f.entry.Order, Repository: f.entry.Repository, TargetBranch: f.entry.TargetBranch,
			Mode: f.entry.Mode, ApprovedHead: f.head, AdmittedAt: at,
		},
	}
	if err := f.run.admittedRun.state.Validate(); err != nil {
		t.Fatalf("the stored code run is not a valid run state: %v", err)
	}
	handback := runstate.MergeQueueHandback{
		At: at, Continuation: runstate.MergeQueueReleased, Mover: ownership.MoverHarness,
		Reason: "the forge merge was withdrawn", Branch: "change", ApprovedHead: f.head,
	}
	return f, validatingRun{recordingRun: f.run}, handback
}

func TestAHandbackTriedAgainAfterItsRunWriteFailedWritesTheNoteOnce(t *testing.T) {
	t.Parallel()

	f, runs, handback := releasedRunHandback(t)
	f.tracker.Item.Status = "in_progress"
	f.run.failSaves = 1
	given := MergeQueueRunHandback{Store: runs, Tracker: f.tracker}
	if _, err := given.HandBack(context.Background(), f.entry, handback); err == nil {
		t.Fatal("HandBack() = nil, want the failed run write reported")
	}
	// The note follows the run's record, so a run write that failed leaves the
	// item untouched.
	if f.tracker.Blocked || len(f.tracker.NoteRecords) != 0 || f.tracker.Item.Notes != "" {
		t.Fatalf("tracker calls %v, notes %q; want nothing written to the item before the run is saved", f.tracker.Calls, f.tracker.Item.Notes)
	}
	if _, err := given.HandBack(context.Background(), f.entry, handback); err != nil {
		t.Fatalf("HandBack() again error = %v", err)
	}
	if f.run.latest().CheckFailure == nil || f.run.saveCount() != 1 {
		t.Fatalf("run saved %d times, check failure %#v; want the second try to have recorded it", f.run.saveCount(), f.run.latest().CheckFailure)
	}
	marker := mergeQueueHandbackMarker(f.entry, handback)
	if !f.tracker.Blocked || strings.Count(f.tracker.Item.Notes, marker) != 1 {
		t.Fatalf("item notes %q; want it blocked with the hand-back's note once", f.tracker.Item.Notes)
	}
	// A third try finds the hand-back on the run and the note on the item, and
	// writes neither again.
	calls := append([]string(nil), f.tracker.Calls...)
	if _, err := given.HandBack(context.Background(), f.entry, handback); err != nil {
		t.Fatalf("HandBack() a third time error = %v", err)
	}
	if f.run.saveCount() != 1 || strings.Join(f.tracker.Calls, " ") != strings.Join(calls, " ") {
		t.Fatalf("run saved %d times, tracker calls %v; want nothing written again", f.run.saveCount(), f.tracker.Calls)
	}

	// A blocked item whose notes lack this note still gets it.
	other, otherRuns, otherHandback := releasedRunHandback(t)
	other.tracker.Item.Status, other.tracker.Item.Notes = "blocked", "an earlier, different note"
	if _, err := (MergeQueueRunHandback{Store: otherRuns, Tracker: other.tracker}).HandBack(context.Background(), other.entry, otherHandback); err != nil {
		t.Fatalf("HandBack() error = %v", err)
	}
	if len(other.tracker.NoteRecords) != 1 || !strings.Contains(other.tracker.NoteRecords[0], otherHandback.Reason) {
		t.Fatalf("notes recorded %v, want the hand-back's note once", other.tracker.NoteRecords)
	}
}

// passedDeveloperRun makes the fixture's run what the queue finds for a
// developer's change: ended succeeded with its checks passed, keeping its
// branch and session, and a record the real store would save.
func (f *promotionFixture) passedDeveloperRun() {
	f.t.Helper()
	state := &f.run.admittedRun.state
	state.SchemaVersion = runstate.StateSchemaVersion
	state.Status = runstate.StatusSucceeded
	state.ProductID, state.RepositoryID = "yoyodyne", "yoyodyne"
	state.Backend = domain.BackendClaudeCode
	started := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	completed := started.Add(time.Hour)
	state.StartedAt, state.UpdatedAt, state.CompletedAt = started, completed, &completed
	if state.ReviewHeadCommit != "" && state.ReviewBaseCommit == "" {
		state.ReviewBaseCommit = f.local("main")
	}
	state.TargetBranch = "main"
	state.Branch = "change"
	state.WorktreePath = f.repository
	state.BaseCommit = f.local("main")
	state.ChecksPassed = &runstate.ChecksPassed{
		Content: strings.Repeat("c", 40), Attempt: state.RepairAttempts, Commands: []string{"make test"},
		At: time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC),
	}
	if state.HarnessAuthored() {
		f.t.Fatal("the fixture's run is harness-authored, want a developer's run")
	}
	if err := state.Validate(); err != nil {
		f.t.Fatalf("the fixture's run would not be saved before any hand-back: %v", err)
	}
}

func TestADevelopersRunThatPassedItsChecksIsHandedBackForAnyReason(t *testing.T) {
	t.Parallel()

	check := func(t *testing.T, f *promotionFixture, store validatingRun) {
		t.Helper()
		handback := f.landing().Handback
		if handback == nil || handback.HandedBackAt == nil || handback.IsSetAside() {
			t.Fatalf("handback = %#v, want it given to the run", handback)
		}
		saved := f.run.latest()
		if err := saved.Validate(); err != nil {
			t.Fatalf("the run was saved in a state its record refuses: %v", err)
		}
		if saved.ChecksPassed != nil || saved.CheckFailure == nil || !strings.Contains(saved.CheckFailure.Output, handback.Reason) {
			t.Fatalf("run checks passed %#v, failure %#v; want only the failure, saying why it came back", saved.ChecksPassed, saved.CheckFailure)
		}
		if saved.Status != runstate.StatusFailed || !saved.HandedBack() || saved.Blocker == "" {
			t.Fatalf("run status %s, handed back %v; want a stopped run with its change handed back", saved.Status, saved.HandedBack())
		}
		marker := mergeQueueHandbackMarker(f.entry, *handback)
		if count := strings.Count(f.tracker.Item.Notes, marker); count != 1 {
			t.Fatalf("the item carries the hand-back note %d times, want once: %q", count, f.tracker.Item.Notes)
		}
		// Asked again — a process that stopped before writing down that it had
		// handed the change back — it writes nothing a second time.
		saves, calls := f.run.saveCount(), len(f.tracker.Calls)
		if _, err := f.promoter.Repair.HandBack(context.Background(), f.entry, *handback); err != nil {
			t.Fatalf("HandBack() again = %v", err)
		}
		if f.run.saveCount() != saves || len(f.tracker.Calls) != calls {
			t.Fatal("handing the same change back again wrote to the run or the item again")
		}
	}

	t.Run("a check that failed on the candidate", func(t *testing.T) {
		t.Parallel()
		f, _ := failingFixture(t, 2, 1)
		f.passedDeveloperRun()
		store := validatingRun{recordingRun: f.run}
		f.promoter.Repair = MergeQueueRunHandback{Store: store, Tracker: f.tracker}
		if recovered, err := f.recover(); err != nil || recovered.Handback == nil || recovered.Handback.Continuation != runstate.MergeQueueContinueRepair {
			t.Fatalf("Recover() = %#v, %v; want a repair handed back", recovered, err)
		}
		check(t, f, store)
	})
	t.Run("a merge withdrawn after the forge held it, stopped once before this fix", func(t *testing.T) {
		t.Parallel()
		f, _, _ := queuedMergeFixture(t)
		f.passedDeveloperRun()
		store := validatingRun{recordingRun: f.run}
		f.promoter.Repair = MergeQueueRunHandback{Store: store, Tracker: f.tracker}
		// The first pass meets a store it cannot write to: the entry is left owed
		// to its run, as entry 30 was left by the hand-back the record refused,
		// and the item is told nothing yet.
		f.run.failSaves = 1
		withdrawn, err := f.promoter.Withdraw(context.Background(), queueKey, f.entry.EntryID, "the forge held its merge queued for longer than triage.stuck_merge_age (2h0m0s)")
		if err != nil || !withdrawn.Withdrawn {
			t.Fatalf("Withdraw() = %#v, %v; want the merge withdrawn", withdrawn, err)
		}
		if _, err := f.recover(); err == nil {
			t.Fatal("Recover() = nil with the run store unwritable, want it reported")
		}
		if owed := f.landing().Handback; owed == nil || owed.Continuation != runstate.MergeQueueReleased || owed.HandedBackAt != nil {
			t.Fatalf("handback = %#v, want a release still owed to its run", owed)
		}
		if f.tracker.Item.Notes != "" {
			t.Fatalf("the item was told of a hand-back its run never saved: %q", f.tracker.Item.Notes)
		}
		// The next pass takes it up from the records as they stand.
		if recovered, err := f.recover(); err != nil || recovered.Handback == nil {
			t.Fatalf("Recover() = %#v, %v; want the release handed to its run", recovered, err)
		}
		check(t, f, store)
	})
}

func TestAHandbackStoppedBeforeItsNoteWritesTheNoteOnce(t *testing.T) {
	t.Parallel()

	f, _ := failingFixture(t, 2, 1)
	f.passedDeveloperRun()
	f.promoter.Repair = MergeQueueRunHandback{Store: validatingRun{recordingRun: f.run}, Tracker: f.tracker}
	f.tracker.BlockErr = errors.New("the tracker is busy")
	if _, err := f.recover(); err == nil {
		t.Fatal("Recover() = nil with the tracker refusing the block, want it reported")
	}
	if f.run.saveCount() != 1 || f.run.latest().CheckFailure == nil {
		t.Fatal("the hand-back was not saved on the run before the item was written to")
	}
	f.tracker.BlockErr = nil
	if recovered, err := f.recover(); err != nil || recovered.Handback == nil || f.landing().Handback.HandedBackAt == nil {
		t.Fatalf("Recover() = %#v, %v; want the hand-back finished", recovered, err)
	}
	marker := mergeQueueHandbackMarker(f.entry, *f.landing().Handback)
	if f.run.saveCount() != 1 || strings.Count(f.tracker.Item.Notes, marker) != 1 {
		t.Fatalf("run saved %d times, item notes %q; want one save and one note", f.run.saveCount(), f.tracker.Item.Notes)
	}
}
