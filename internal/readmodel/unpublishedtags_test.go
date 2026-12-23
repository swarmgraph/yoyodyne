package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/releasecut"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func unpublishedTagFixture() runstate.UnpublishedReleaseTag {
	return runstate.UnpublishedReleaseTag{
		Tag: "v0.8.0", Commit: "8888888888888888888888888888888888888888",
		PushedAt: time.Date(2026, 12, 18, 23, 2, 0, 0, time.UTC),
		Run: &runstate.ReleaseTagRun{ID: 41, Status: "completed", Conclusion: "cancelled", Attempt: 1,
			CreatedAt: time.Date(2026, 12, 18, 23, 3, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 18, 23, 20, 0, 0, time.UTC)},
		Cause: ownership.UnpublishedTagRerunGoing, Asked: "asked GitHub to run it again",
		AskedAt: time.Date(2026, 12, 23, 17, 40, 0, 0, time.UTC), InstallGives: "v0.7.0",
	}
}

func maintenancePass(at time.Time, reading *runstate.ReleaseTagReading) runstate.Sweep {
	return runstate.Sweep{Task: config.MaintenanceTaskName, StartedAt: at, Steps: []runstate.SweepStep{
		{Name: "provider", Outcome: runstate.StepRan},
		{Name: releasecut.StepName, Outcome: runstate.StepSkipped, Detail: "x", ReleaseTags: reading},
	}}
}

// The newest reading is what is shown; one that could not read anything is
// passed over; a tag GitHub did not answer about keeps what an earlier reading
// said; and a tag the newest reading no longer looks at, because its release
// was published, is not shown.
func TestUnpublishedTagsAreReadFromTheNewestReading(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	tag := unpublishedTagFixture()
	older := tag
	older.Tag = "v0.7.1"
	passes := []runstate.Sweep{
		maintenancePass(at, &runstate.ReleaseTagReading{Looked: []string{"v0.8.0", "v0.7.1"}, Unpublished: []runstate.UnpublishedReleaseTag{tag, older}}),
		maintenancePass(at.Add(time.Hour), &runstate.ReleaseTagReading{Looked: []string{"v0.8.0"}, Unpublished: []runstate.UnpublishedReleaseTag{tag},
			Unanswered: []runstate.UnansweredReleaseTag{{Tag: "v0.7.1", Why: "connection reset"}}}),
		maintenancePass(at.Add(2*time.Hour), &runstate.ReleaseTagReading{Problem: "GitHub's releases could not be read"}),
		maintenancePass(at.Add(3*time.Hour), nil),
	}
	got := UnpublishedTags(passes)
	if len(got) != 2 || got[0].Tag != "v0.8.0" || got[1].Tag != "v0.7.1" {
		t.Fatalf("tags = %+v, want v0.8.0 from the newest reading and v0.7.1 carried from the one before", got)
	}
	entry := unpublishedTagAttention(got[0])
	if entry.Mover != MoverHarness || !strings.Contains(entry.What(), "The v0.8.0 tag was pushed") || !strings.Contains(entry.Whose(), "clears by itself") {
		t.Fatalf("entry = %+v, what %q, whose %q", entry, entry.What(), entry.Whose())
	}

	// Published: the newest reading looks at nothing behind v0.8.0.
	passes = append(passes, maintenancePass(at.Add(4*time.Hour), &runstate.ReleaseTagReading{NewestPublished: "v0.8.0"}))
	if got := UnpublishedTags(passes); len(got) != 0 {
		t.Fatalf("tags = %+v, want the notice cleared once the release is published", got)
	}
}

// The refused run again is the operator's, under repository-setting, and the
// line says only a person can act on it.
func TestARefusedRunAgainIsShownAsTheOperators(t *testing.T) {
	t.Parallel()
	tag := unpublishedTagFixture()
	tag.Cause = ownership.UnpublishedTagRerunRefused
	entry := unpublishedTagAttention(tag)
	if !entry.Mover.IsOperator() || entry.Ownership.Reason != ownership.OperatorRepositorySetting || !strings.Contains(entry.Whose(), "only a person can act on this") {
		t.Fatalf("entry = %+v, whose %q", entry, entry.Whose())
	}
}
