package releasecut

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var tagMoment = time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)

const (
	commitV7 = "7777777777777777777777777777777777777777"
	commitV8 = "8888888888888888888888888888888888888888"
)

type fakeForge struct {
	mu        sync.Mutex
	tags      []publish.RemoteTag
	published map[string]bool
	runs      map[string][]publish.ReleaseRun
	dates     map[string]time.Time
	runsErr   error
	againErr  error
	askedRuns []int64
}

func (f *fakeForge) RemoteTags(context.Context) ([]publish.RemoteTag, error) { return f.tags, nil }
func (f *fakeForge) PublishedReleases(context.Context) (map[string]bool, error) {
	return f.published, nil
}
func (f *fakeForge) ReleaseRuns(_ context.Context, commit string) ([]publish.ReleaseRun, error) {
	if f.runsErr != nil {
		return nil, f.runsErr
	}
	return f.runs[commit], nil
}
func (f *fakeForge) TagDate(_ context.Context, tag publish.RemoteTag) (time.Time, error) {
	at, ok := f.dates[tag.Name]
	if !ok {
		return time.Time{}, errors.New("no date")
	}
	return at, nil
}
func (f *fakeForge) RunReleaseAgain(_ context.Context, run publish.ReleaseRun) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.askedRuns = append(f.askedRuns, run.ID)
	return f.againErr
}

type listedReports struct{ fakeReports }

func (r *listedReports) List() ([]report.Report, error) { return r.all(), nil }

// forgeWith is v0.7.0 published and v0.8.0 pushed with the given newest run,
// or none.
func forgeWith(run *publish.ReleaseRun) *fakeForge {
	forge := &fakeForge{
		tags: []publish.RemoteTag{
			{Name: "v0.6.0", Commit: "6666666666666666666666666666666666666666"},
			{Name: "v0.7.0", Commit: commitV7},
			{Name: "v0.8.0", Commit: commitV8, Object: "aaaa"},
			{Name: "not-a-release", Commit: commitV8},
		},
		published: map[string]bool{"v0.7.0": true},
		runs:      map[string][]publish.ReleaseRun{},
		dates:     map[string]time.Time{"v0.8.0": tagMoment.Add(-5 * 24 * time.Hour)},
	}
	if run != nil {
		forge.runs[commitV8] = []publish.ReleaseRun{*run}
	}
	return forge
}

func tagCutter(forge *fakeForge, reports *listedReports, now time.Time) *Cutter {
	return &Cutter{Product: "yoyodyne", RepositoryID: "yoyodyne", Remote: "origin", Build: "0123456789abcdef0123456789abcdef01234567",
		Forge: forge, Reports: reports, Now: func() time.Time { return now }}
}

func tagPass(t *testing.T, c *Cutter) *runstate.ReleaseTagReading {
	t.Helper()
	step := c.Pass(context.Background())
	for _, cause := range ownership.UnpublishedTagCauses() {
		if strings.Contains(step.Detail, "("+string(cause)+")") || strings.Contains(step.Detail, ": "+string(cause)) {
			t.Errorf("detail %q carries the stored cause %q rather than words", step.Detail, cause)
		}
	}
	if err := step.Validate(); err != nil {
		t.Fatalf("step does not validate: %v", err)
	}
	if step.ReleaseTags == nil {
		t.Fatalf("step %+v carries no reading of the release tags", step)
	}
	return step.ReleaseTags
}

func cancelled(attempt int) *publish.ReleaseRun {
	return &publish.ReleaseRun{ID: 41, Status: "completed", Conclusion: "cancelled", Attempt: attempt,
		CreatedAt: tagMoment.Add(-5 * 24 * time.Hour), UpdatedAt: tagMoment.Add(-5*24*time.Hour + 18*time.Minute)}
}

// A tag whose first run was cancelled is run again once, by the harness, and
// once that run again has also ended without publishing it is the Lead Product
// Manager's, with no further run again.
func TestACancelledReleaseRunIsRunAgainOnceThenHandedToTheLeadProductManager(t *testing.T) {
	t.Parallel()
	forge, reports := forgeWith(cancelled(1)), &listedReports{}
	reading := tagPass(t, tagCutter(forge, reports, tagMoment))
	if len(reading.Unpublished) != 1 || reading.Unpublished[0].Tag != "v0.8.0" || reading.NewestPublished != "v0.7.0" {
		t.Fatalf("reading = %+v, want v0.8.0 unpublished behind v0.7.0", reading)
	}
	tag := reading.Unpublished[0]
	if tag.Cause != ownership.UnpublishedTagRerunGoing || len(forge.askedRuns) != 1 || forge.askedRuns[0] != 41 {
		t.Fatalf("tag = %+v, asked %v, want run 41 run again once and the harness's", tag, forge.askedRuns)
	}
	says := tag.Says()
	for _, want := range []string{"The v0.8.0 tag was pushed at", "was cancelled", "the install script still gives v0.7.0", "The harness asked GitHub to run it again at"} {
		if !strings.Contains(says, want) {
			t.Errorf("says %q, want %q in it", says, want)
		}
	}
	filed := reports.all()
	if len(filed) != 1 || filed[0].Severity != report.SeverityWarning || filed[0].For != "" || !strings.Contains(filed[0].Message, "v0.8.0") {
		t.Fatalf("filed %+v, want one warning addressed to no role while the harness owns it", filed)
	}
	if strings.Contains(filed[0].Message, "nothing: ") || !strings.Contains(filed[0].Message, "Nothing is asked of anybody yet: the release workflow is running again") {
		t.Errorf("message %q, want the lead-in said once", filed[0].Message)
	}

	// The same reading again files nothing more.
	forge.runs[commitV8] = []publish.ReleaseRun{{ID: 41, Status: "in_progress", Attempt: 2, CreatedAt: cancelled(1).CreatedAt, StartedAt: tagMoment.Add(time.Minute)}}
	reading = tagPass(t, tagCutter(forge, reports, tagMoment.Add(10*time.Minute)))
	if len(reading.Unpublished) != 1 || reading.Unpublished[0].Cause != ownership.UnpublishedTagRerunGoing || len(reports.all()) != 1 || len(forge.askedRuns) != 1 {
		t.Fatalf("reading = %+v, reports %d, asked %v: want the run again shown as the harness's and nothing more filed or asked", reading, len(reports.all()), forge.askedRuns)
	}

	// The run again ended cancelled too.
	forge.runs[commitV8] = []publish.ReleaseRun{*cancelled(2)}
	reading = tagPass(t, tagCutter(forge, reports, tagMoment.Add(time.Hour)))
	if len(reading.Unpublished) != 1 || reading.Unpublished[0].Cause != ownership.UnpublishedTagRerunFailed || len(forge.askedRuns) != 1 {
		t.Fatalf("reading = %+v, asked %v: want the Lead Product Manager's, with no second run again", reading, forge.askedRuns)
	}
	filed = reports.all()
	if len(filed) != 2 || filed[1].For != domain.RoleProductManager || !strings.Contains(filed[1].Message, "replacement version") {
		t.Fatalf("filed %+v, want a second warning, for the Lead Product Manager, saying what she decides", filed)
	}
}

// A run still going inside two hours is not reported; one stuck past them is
// cancelled and run again by the harness.
func TestARunStillGoingIsLeftUntilItIsStuck(t *testing.T) {
	t.Parallel()
	running := &publish.ReleaseRun{ID: 52, Status: "in_progress", Attempt: 1, CreatedAt: tagMoment.Add(-90 * time.Minute)}
	forge, reports := forgeWith(running), &listedReports{}
	reading := tagPass(t, tagCutter(forge, reports, tagMoment))
	if len(reading.Unpublished) != 0 || len(reading.Looked) != 1 || len(reports.all()) != 0 || len(forge.askedRuns) != 0 {
		t.Fatalf("reading = %+v, reports %v, asked %v: want a run inside its time looked at and left", reading, reports.all(), forge.askedRuns)
	}
	reading = tagPass(t, tagCutter(forge, reports, tagMoment.Add(31*time.Minute)))
	if len(reading.Unpublished) != 1 || reading.Unpublished[0].Cause != ownership.UnpublishedTagRerunGoing || len(forge.askedRuns) != 1 {
		t.Fatalf("reading = %+v, asked %v: want a stuck run run again", reading, forge.askedRuns)
	}
	if !strings.Contains(reading.Unpublished[0].Says(), "has not finished") {
		t.Errorf("says %q, want it to say the run has not finished", reading.Unpublished[0].Says())
	}
}

// A failed run is the Lead Product Manager's at once: running it again would
// meet the same fault.
func TestAFailedRunIsTheLeadProductManagersWithNoRunAgain(t *testing.T) {
	t.Parallel()
	failed := &publish.ReleaseRun{ID: 63, Status: "completed", Conclusion: "failure", Attempt: 1, CreatedAt: tagMoment.Add(-time.Hour)}
	forge, reports := forgeWith(failed), &listedReports{}
	reading := tagPass(t, tagCutter(forge, reports, tagMoment))
	if len(reading.Unpublished) != 1 || reading.Unpublished[0].Cause != ownership.UnpublishedTagFailed || len(forge.askedRuns) != 0 {
		t.Fatalf("reading = %+v, asked %v", reading, forge.askedRuns)
	}
	if filed := reports.all(); len(filed) != 1 || filed[0].For != domain.RoleProductManager {
		t.Fatalf("filed %+v, want one warning for the Lead Product Manager", filed)
	}
}

// A tag GitHub holds no run for counts once two hours have passed since it was
// made, and not before.
func TestATagWithNoRunCountsAfterTwoHours(t *testing.T) {
	t.Parallel()
	forge, reports := forgeWith(nil), &listedReports{}
	forge.dates["v0.8.0"] = tagMoment.Add(-time.Hour)
	if reading := tagPass(t, tagCutter(forge, reports, tagMoment)); len(reading.Unpublished) != 0 {
		t.Fatalf("reading = %+v, want nothing an hour after the push", reading)
	}
	reading := tagPass(t, tagCutter(forge, reports, tagMoment.Add(time.Hour)))
	if len(reading.Unpublished) != 1 || reading.Unpublished[0].Cause != ownership.UnpublishedTagNoRun || reading.Unpublished[0].Run != nil {
		t.Fatalf("reading = %+v, want no run, the Lead Product Manager's", reading)
	}
}

// A published tag is not shown, nor is any older tag, and a notice clears by
// itself once its release is published, with one note saying so.
func TestAPublishedTagIsNotShownAndANoticeClearsOncePublished(t *testing.T) {
	t.Parallel()
	failed := &publish.ReleaseRun{ID: 63, Status: "completed", Conclusion: "failure", Attempt: 1, CreatedAt: tagMoment.Add(-time.Hour)}
	forge, reports := forgeWith(failed), &listedReports{}
	if reading := tagPass(t, tagCutter(forge, reports, tagMoment)); len(reading.Unpublished) != 1 {
		t.Fatalf("reading = %+v, want v0.8.0 unpublished", reading)
	}
	forge.published["v0.8.0"] = true
	reading := tagPass(t, tagCutter(forge, reports, tagMoment.Add(time.Hour)))
	if len(reading.Unpublished) != 0 || len(reading.Looked) != 0 || reading.NewestPublished != "v0.8.0" {
		t.Fatalf("reading = %+v, want nothing looked at behind the newest published release", reading)
	}
	filed := reports.all()
	if len(filed) != 2 || filed[1].Severity != report.SeverityNote || !strings.Contains(filed[1].Message, "its release is published") {
		t.Fatalf("filed %+v, want one note saying the notice cleared because the release is published", filed)
	}
	tagPass(t, tagCutter(forge, reports, tagMoment.Add(2*time.Hour)))
	if len(reports.all()) != 2 {
		t.Fatalf("filed %+v, want the clearing said once", reports.all())
	}
}

// GitHub not answering decides nothing about the tag and reports nothing.
func TestGitHubNotAnsweringReportsNothing(t *testing.T) {
	t.Parallel()
	forge, reports := forgeWith(cancelled(1)), &listedReports{}
	forge.runsErr = errors.New("connection reset by peer")
	reading := tagPass(t, tagCutter(forge, reports, tagMoment))
	if len(reading.Unpublished) != 0 || len(reading.Unanswered) != 1 || reading.Unanswered[0].Tag != "v0.8.0" {
		t.Fatalf("reading = %+v, want v0.8.0 unanswered and nothing unpublished", reading)
	}
	if len(reports.all()) != 0 || len(forge.askedRuns) != 0 {
		t.Fatalf("reports %+v, asked %v, want nothing", reports.all(), forge.askedRuns)
	}
}

// GitHub refusing the run again for the token's access names the operator,
// under repository-setting.
func TestARunAgainRefusedForPermissionNamesTheOperator(t *testing.T) {
	t.Parallel()
	forge, reports := forgeWith(cancelled(1)), &listedReports{}
	forge.againErr = fmt.Errorf("ask GitHub to run workflow run 41 again: exit code 1: HTTP 403: %w", publish.ErrForgeAccessRefused)
	reading := tagPass(t, tagCutter(forge, reports, tagMoment))
	if len(reading.Unpublished) != 1 || reading.Unpublished[0].Cause != ownership.UnpublishedTagRerunRefused {
		t.Fatalf("reading = %+v, want the refused run again", reading)
	}
	filed := reports.all()
	if len(filed) != 1 || filed[0].For != "" || !strings.HasPrefix(filed[0].Message, string(ownership.OperatorRepositorySetting)+": ") {
		t.Fatalf("filed %+v, want one warning opening with repository-setting", filed)
	}
}

// The operator's pause holds the run again; the tag is still shown.
func TestTheOperatorsPauseHoldsTheRunAgain(t *testing.T) {
	t.Parallel()
	forge, reports := forgeWith(cancelled(1)), &listedReports{}
	cutter := tagCutter(forge, reports, tagMoment)
	cutter.Holds = fakeHolds{held: true}
	reading := tagPass(t, cutter)
	if len(reading.Unpublished) != 1 || reading.Unpublished[0].Cause != ownership.UnpublishedTagRerunDue || len(forge.askedRuns) != 0 {
		t.Fatalf("reading = %+v, asked %v, want the run again held", reading, forge.askedRuns)
	}
}

// The limit is held in code at four times the release job's own 30 minutes.
func TestUnpublishedAfterIsTwoHours(t *testing.T) {
	t.Parallel()
	if UnpublishedAfter != 2*time.Hour {
		t.Fatalf("UnpublishedAfter = %s, want 2h", UnpublishedAfter)
	}
}
