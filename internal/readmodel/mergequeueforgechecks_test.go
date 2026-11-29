package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// forgeGeneration is a candidate whose quick checks passed and whose review
// approved, pushed at pushed for GitHub's required checks test, race and vet.
func forgeGeneration(entry runstate.MergeQueueEntry, pushed time.Time) runstate.MergeQueueGeneration {
	generation := stepGeneration(entry, pushed.Add(-2*time.Minute))
	quick := []string{"make fmtcheck", "make vet"}
	generation.Checks = runstate.NewMergeQueueForgeConfiguration(quick, quick, []string{"test", "race", "vet"})
	binding := generation.Binding()
	generation.Paths.Binding = binding
	checked := pushed.Add(-5 * time.Second)
	generation.CheckRun = &runstate.MergeQueueCheckEvidence{Binding: binding, StartedAt: generation.CreatedAt, FinishedAt: &checked,
		Results: []runstate.MergeQueueCheckResult{passed("make fmtcheck"), passed("make vet")}}
	reviewStarted, reviewed := pushed.Add(5*time.Second), pushed.Add(40*time.Second)
	generation.Review = &runstate.MergeQueueReviewEvidence{Binding: binding, StartedAt: reviewStarted, FinishedAt: &reviewed,
		Decision: "approve", SessionID: "reviewer", Model: "opus"}
	generation.ForgePush = &runstate.MergeQueueForgePush{Binding: binding, Branch: "yoyodyne/merge-queue/" + entry.EntryID,
		Commit: generation.Candidate, PushedAt: pushed, PullRequest: 3357}
	return generation
}

// forgeReading is GitHub's checks on the candidate as read at readAt, each
// given as its result and when GitHub says it started, zero for not started.
func forgeReading(generation runstate.MergeQueueGeneration, readAt time.Time, checks ...runstate.CICheckEvidence) *runstate.MergeQueueCIEvidence {
	for index := range checks {
		if checks[index].Result != "not started" {
			checks[index].Commit = generation.Candidate
		}
	}
	return &runstate.MergeQueueCIEvidence{Binding: generation.Binding(), ReadAt: readAt, Commit: generation.Candidate,
		Base: generation.TargetBase, TargetAtRead: generation.TargetBase, Required: []string{"test", "race", "vet"}, Checks: checks}
}

// A candidate waiting on GitHub says how long GitHub took to start its
// required checks apart from how long they have run: before any starts, the
// step is the wait for GitHub to start them, since the push; once one starts,
// the step is the wait for them to finish, since that start, and the time
// GitHub took to start it is said as a span of its own; once all have ended,
// it is the queue acting on them.
func TestAQueueCandidateShowsTheWaitForGitHubToStartItsChecksApartFromTheirRun(t *testing.T) {
	t.Parallel()
	entry := fixtureEntry(1, "yoyodyne-ifd.429.321", "Start a candidate's checks sooner", runstate.MergeQueueHarness)
	pushed := stepMoment
	generation := forgeGeneration(entry, pushed)

	unread := readQueueOf(t, entry, []runstate.MergeQueueGeneration{generation}, nil, nil)
	if unread.State != QueueEntryVerifying {
		t.Fatalf("candidate waiting on GitHub is %q, want being verified", unread.State)
	}
	assertStep(t, "never read", unread, "waiting for GitHub to start its required checks on pull request 3357", pushed)
	if checks := unread.GitHubChecks; checks == nil || checks.StartedAt != nil || !strings.Contains(checks.Says, "the queue has not read them yet") {
		t.Fatalf("GitHub's checks before any reading = %#v", unread.GitHubChecks)
	}

	queuedAt := pushed.Add(3 * time.Minute)
	generation.CIChecks = forgeReading(generation, queuedAt,
		runstate.CICheckEvidence{Name: "test", Result: "pending"},
		runstate.CICheckEvidence{Name: "race", Result: "pending"},
		runstate.CICheckEvidence{Name: "vet", Result: "not started"})
	queued := readQueueOf(t, entry, []runstate.MergeQueueGeneration{generation}, nil, nil)
	assertStep(t, "queued on GitHub", queued, "waiting for GitHub to start its required checks on pull request 3357", pushed)
	checks := queued.GitHubChecks
	if checks == nil || checks.StartedAt != nil || checks.WaitedToStartSeconds != 180 || strings.Join(checks.NotStarted, ",") != "test,race,vet" {
		t.Fatalf("GitHub's checks while queued = %#v, want three minutes waited and none started", checks)
	}
	if !strings.Contains(checks.Says, "none had started at the reading of "+localMoment(queuedAt)+", 3 minutes after the push") {
		t.Errorf("queued checks said as %q", checks.Says)
	}

	started, readAt := pushed.Add(4*time.Minute), pushed.Add(13*time.Minute)
	generation.CIChecks = forgeReading(generation, readAt,
		runstate.CICheckEvidence{Name: "test", Result: "passed", StartedAt: started.Add(30 * time.Second)},
		runstate.CICheckEvidence{Name: "race", Result: "pending", StartedAt: started},
		runstate.CICheckEvidence{Name: "vet", Result: "pending"})
	running := readQueueOf(t, entry, []runstate.MergeQueueGeneration{generation}, nil, nil)
	assertStep(t, "running on GitHub", running, "waiting for GitHub's required checks on pull request 3357 to finish", started)
	checks = running.GitHubChecks
	if checks == nil || checks.StartedAt == nil || !checks.StartedAt.Equal(started) || checks.WaitedToStartSeconds != 240 || checks.RanSeconds != 540 {
		t.Fatalf("GitHub's checks while running = %#v, want four minutes to start and nine run", checks)
	}
	if strings.Join(checks.Running, ",") != "race" || strings.Join(checks.NotStarted, ",") != "vet" {
		t.Errorf("running = %v and not started = %v, want race running and vet not started", checks.Running, checks.NotStarted)
	}
	for _, want := range []string{"GitHub took 4 minutes to start the first of its required checks on pull request 3357", "they had run 9 minutes at the reading of " + localMoment(readAt), "race still running", "vet not started yet"} {
		if !strings.Contains(checks.Says, want) {
			t.Errorf("running checks said as %q, want %q", checks.Says, want)
		}
	}
	rendered := Standing{MergeQueues: []MergeQueueStanding{{TargetBranch: "main", Entries: []QueueEntryStanding{running}, Open: 1}}}.RenderMergeQueues()
	if !strings.Contains(rendered, "     GitHub's checks: GitHub took 4 minutes to start") {
		t.Errorf("status does not show GitHub's checks on a line of their own:\n%s", rendered)
	}

	finishedAt := pushed.Add(17 * time.Minute)
	generation.CIChecks = forgeReading(generation, finishedAt,
		runstate.CICheckEvidence{Name: "test", Result: "passed", StartedAt: started.Add(30 * time.Second)},
		runstate.CICheckEvidence{Name: "race", Result: "failed", StartedAt: started},
		runstate.CICheckEvidence{Name: "vet", Result: "passed", StartedAt: started.Add(time.Minute)})
	ended := readQueueOf(t, entry, []runstate.MergeQueueGeneration{generation}, nil, nil)
	assertStep(t, "ended on GitHub", ended, "waiting for the queue to act on GitHub's finished required checks on pull request 3357", finishedAt)
	if checks := ended.GitHubChecks; checks == nil || !strings.Contains(checks.Says, "every one had finished") || checks.RanSeconds != 780 {
		t.Errorf("finished checks = %#v, want them said as finished after 13 minutes", ended.GitHubChecks)
	}
}

// A candidate that was not pushed for GitHub's checks, as one the queue checks
// whole on this machine, shows no line for them.
func TestAQueueCandidateCheckedOnThisMachineShowsNoGitHubChecks(t *testing.T) {
	t.Parallel()
	entry := fixtureEntry(1, "yoyodyne-ifd.429.321", "Start a candidate's checks sooner", runstate.MergeQueueHarness)
	generation := stepGeneration(entry, stepMoment)
	if read := readQueueOf(t, entry, []runstate.MergeQueueGeneration{generation}, nil, nil); read.GitHubChecks != nil {
		t.Fatalf("local candidate shows GitHub's checks %#v", read.GitHubChecks)
	}
}
