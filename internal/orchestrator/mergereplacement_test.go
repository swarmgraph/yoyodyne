package orchestrator

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const replacingRunID = "run-1123456789abcdef0123456789abcdef"

// replacedFixture is a run recorded as merged whose change main does not carry,
// listed by a first sweep while its item was open, and whose item has since
// been closed: the shape of the load-scaled check limits and program-manager
// digests runs. landed is the run's record as it stood when its change really
// was on main, which a test copies to make a later run that carried the work.
func replacedFixture(t *testing.T) (*disagreementFixture, runstate.State, string) {
	t.Helper()
	fixture := newDisagreementFixture(t)
	landed, err := fixture.run.store.Load(pipelineRunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	unlanded := fixture.forgetMerge(t)
	if findings := fixture.sweep(t); len(findings) != 1 || !findings[0].Docketed {
		t.Fatalf("first sweep = %#v, want the run listed as a lost change", findings)
	}
	fixture.run.tracker.Closed = true
	fixture.run.tracker.Item.Status = "closed"
	return fixture, landed, unlanded
}

// saveLaterRun records a run of the item filed beneath the fixture's, started
// after it and recorded as merged at commit, as the rebuild of a lost change is.
func (f *disagreementFixture) saveLaterRun(t *testing.T, landed runstate.State, commit string) {
	t.Helper()
	f.run.tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-task.1", Title: "Rebuild", Status: "closed"})
	later := landed
	later.RunID = replacingRunID
	later.WorkItemID = "yoyodyne-task.1"
	later.Revision = 0
	later.StartedAt = landed.StartedAt.Add(time.Second)
	completed := landed.StartedAt.Add(2 * time.Second)
	if landed.CompletedAt != nil && landed.CompletedAt.After(completed) {
		completed = landed.CompletedAt.Add(time.Second)
	}
	later.CompletedAt = &completed
	later.UpdatedAt = completed
	integration := *landed.Integration
	integration.SourceCommit, integration.TargetCommit = commit, commit
	later.Integration = &integration
	published := *landed.PullRequest
	published.Number = landed.PullRequest.Number + 1
	published.HeadCommit = commit
	published.MergeCommit = ""
	later.PullRequest = &published
	if err := f.run.store.Create(later); err != nil {
		t.Fatalf("Save(later run) error = %v", err)
	}
}

func (f *disagreementFixture) findingFor(t *testing.T, findings []MergeDisagreementFinding, runID string) MergeDisagreementFinding {
	t.Helper()
	for _, finding := range findings {
		if finding.RunID == runID {
			return finding
		}
	}
	t.Fatalf("findings = %#v, want one for run %s", findings, runID)
	return MergeDisagreementFinding{}
}

// A run recorded as merged whose change main does not carry, whose item is
// closed and whose work a later run of an item beneath it landed on main, is
// recorded as replaced by that change, naming it: it is no longer counted as
// merged, it leaves the development manager's list, and a later sweep leaves
// it alone. The later run, a genuine merge, is not touched.
func TestARunWhoseWorkLandedThroughALaterChangeIsRecordedAsReplaced(t *testing.T) {
	t.Parallel()

	fixture, landed, _ := replacedFixture(t)
	mainTip := strings.TrimSpace(gitOutput(t, fixture.run.repository, "rev-parse", "main"))
	fixture.saveLaterRun(t, landed, mainTip)
	fixture.sweepEvery(t)
	before, err := fixture.run.store.Load(replacingRunID)
	if err != nil {
		t.Fatalf("Load(later run) error = %v", err)
	}

	finding := fixture.findingFor(t, fixture.sweep(t), pipelineRunID)
	if !finding.Replaced || finding.Failure != "" || !strings.Contains(finding.ReplacedBy, replacingRunID) || !strings.Contains(finding.ReplacedBy, mainTip) {
		t.Fatalf("finding = %#v, want the run recorded as replaced by run %s at %s", finding, replacingRunID, mainTip)
	}
	state, err := fixture.run.store.Load(pipelineRunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	replacement := state.MergeReplacement
	if replacement == nil || replacement.RunID != replacingRunID || replacement.WorkItemID != "yoyodyne-task.1" ||
		replacement.Commit != mainTip || replacement.PullRequest != landed.PullRequest.Number+1 || replacement.TargetBranch != "main" {
		t.Fatalf("replacement = %#v, want the later run's change named", replacement)
	}
	if state.RecordedAsMerged() {
		t.Fatal("a replaced run is still counted as merged")
	}
	if state.MergeDisagreement == nil || state.Integration == nil {
		t.Fatalf("record = %#v, want what the run once claimed kept beside its replacement", state)
	}
	if entries := fixture.entries(t); len(entries) != 0 {
		t.Fatalf("docket = %#v, want the replaced run taken off the list", entries)
	}
	if built, err := fixture.docketer.Build(); err != nil || built.Added != 0 {
		t.Fatalf("docket build added %d, error %v; want the replaced run not listed again", built.Added, err)
	}

	for _, again := range fixture.sweep(t) {
		if again.RunID == pipelineRunID {
			t.Fatalf("second sweep = %#v, want the replaced run left alone", again)
		}
	}
	after, err := fixture.run.store.Load(replacingRunID)
	if err != nil {
		t.Fatalf("Load(later run) error = %v", err)
	}
	if !after.RecordedAsMerged() || after.MergeReplacement != nil || after.MergeDisagreement != nil || after.Revision != before.Revision {
		t.Fatalf("later run = %#v, want the genuine merge untouched", after)
	}
}

// A later run that says it merged is not evidence on its own: where main does
// not carry its change either, the closed item's run is still a lost change,
// still counted as merged by its record and still on the list.
func TestARunWithNoReplacementOnTheTargetStaysALostChange(t *testing.T) {
	t.Parallel()

	fixture, landed, unlanded := replacedFixture(t)
	fixture.saveLaterRun(t, landed, unlanded)
	fixture.sweepEvery(t)

	finding := fixture.findingFor(t, fixture.sweep(t), pipelineRunID)
	if finding.Replaced || finding.OnTarget || finding.Failure != "" || !strings.Contains(finding.Detail, "still a lost change") {
		t.Fatalf("finding = %#v, want the run still a lost change", finding)
	}
	state, err := fixture.run.store.Load(pipelineRunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if state.MergeReplacement != nil || !state.RecordedAsMerged() || state.MergeDisagreement == nil {
		t.Fatalf("record = %#v, want it left as a lost change", state.MergeReplacement)
	}
	if entries := fixture.entries(t); len(entries) != 1 {
		t.Fatalf("docket = %#v, want the lost change still listed", entries)
	}
}

// A run whose dropped merge already keeps it from reading as merged still says
// its change was integrated, as the program-manager digests run did; it is
// recorded as replaced the same way, and leaves the list.
func TestARunWhoseDroppedMergeWasReplacedIsRecordedAsReplaced(t *testing.T) {
	t.Parallel()

	fixture, landed, _ := replacedFixture(t)
	state, err := fixture.run.store.Load(pipelineRunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	state.MergeDrop = &runstate.MergeDrop{At: state.UpdatedAt, Reason: "the forge dropped the queued merge"}
	published := *state.PullRequest
	published.State = "CLOSED"
	state.PullRequest = &published
	if err := fixture.run.store.Save(state); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	mainTip := strings.TrimSpace(gitOutput(t, fixture.run.repository, "rev-parse", "main"))
	fixture.saveLaterRun(t, landed, mainTip)
	fixture.sweepEvery(t)

	finding := fixture.findingFor(t, fixture.sweep(t), pipelineRunID)
	if !finding.Replaced || finding.Failure != "" {
		t.Fatalf("finding = %#v, want the dropped run recorded as replaced", finding)
	}
	after, err := fixture.run.store.Load(pipelineRunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if after.MergeReplacement == nil || after.MergeReplacement.Commit != mainTip || after.RecordedAsMerged() {
		t.Fatalf("replacement = %#v, want the later run's change named", after.MergeReplacement)
	}
	if entries := fixture.entries(t); len(entries) != 0 {
		t.Fatalf("docket = %#v, want the replaced run taken off the list", entries)
	}
}
