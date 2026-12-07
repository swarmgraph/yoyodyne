package orchestrator

// A run's start reading the GitHub command line tool's login check
// (resolvePublishingAtStart): a check that failed without saying the tool is
// not logged in is asked again within a short bound, a start that still cannot
// tell is put back as the machine's refusal with nothing claimed, and only the
// tool answering that it is not logged in ends the start asking for a login.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// startLoginForge is the test forge with its login check answering from a
// list, in order, and the last answer repeated once the list is spent.
type startLoginForge struct {
	*orchestratortest.Forge
	mu      sync.Mutex
	answers []loginAnswer
	asked   int
}

func (f *startLoginForge) Availability(context.Context) (publish.Availability, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	answer := f.answers[min(f.asked, len(f.answers)-1)]
	f.asked++
	return answer.availability, answer.err
}

func (f *startLoginForge) timesAsked() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked
}

// gitHubTimedOut is gh failing to reach GitHub while it checks the login.
var gitHubTimedOut = loginAnswer{
	availability: publish.Availability{Installed: true},
	err:          fmt.Errorf("%w: `gh auth status` ended with exit code 1 without saying the tool is not logged in: github.com X Timeout trying to log in to github.com account octo (keyring)", publish.ErrLoginUnanswered),
}

var loggedIn = loginAnswer{availability: publish.Availability{Installed: true, Authenticated: true}}

// startLoginPipeline is a publishing pipeline whose forge answers the login
// check as answers say, and whose pauses are recorded rather than spent.
func startLoginPipeline(t *testing.T, answers ...loginAnswer) (Pipeline, *orchestratortest.Tracker, *startLoginForge, *[]time.Duration) {
	t.Helper()
	repository, remote := publishedRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	forge := &startLoginForge{Forge: &orchestratortest.Forge{Remote: remote}, answers: answers}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict)
	pipeline, _ := newPublishingPipeline(t, repository, tracker, provider, forge, []string{"exit 0"})
	var pauses []time.Duration
	var mu sync.Mutex
	pipeline.Sleep = func(_ context.Context, pause time.Duration) error {
		mu.Lock()
		defer mu.Unlock()
		pauses = append(pauses, pause)
		return nil
	}
	return pipeline, tracker, forge, &pauses
}

// A login check that times out once as the run starts is asked again after a
// short pause, and the run goes on to land as if it had answered first time.
func TestARunStartWhoseLoginCheckFailsOnceAsksAgainAndRuns(t *testing.T) {
	t.Parallel()

	pipeline, tracker, forge, pauses := startLoginPipeline(t, gitHubTimedOut, loggedIn)

	outcome, err := pipeline.Run(context.Background(), "yoyodyne-task")
	if err != nil {
		t.Fatalf("Run() error = %v, want the second login check to let the run go on", err)
	}
	if outcome.Status != runstate.StatusSucceeded {
		t.Fatalf("outcome = %#v, want the run to succeed", outcome)
	}
	if !tracker.Claimed {
		t.Error("the item was not claimed, want the run to have started")
	}
	// The run's later steps may ask about the login again; what matters here is
	// that the start asked twice and paused once, for the first of its pauses.
	if forge.timesAsked() < 2 {
		t.Errorf("login check asked %d times, want it asked again after the failure", forge.timesAsked())
	}
	if len(*pauses) == 0 || (*pauses)[0] != startLoginRetryPauses[0] {
		t.Errorf("pauses = %v, want the start to pause %s before asking again", *pauses, startLoginRetryPauses[0])
	}
}

// A login check that keeps failing without saying the tool is not logged in
// is asked within the bound and then puts the item back: nothing is claimed,
// the start is the machine's refusal the scheduler tries again at its next
// poll, and what it says is that GitHub could not be reached, with nobody
// asked to log in.
func TestARunStartThatCannotReachGitHubIsPutBackWithNothingClaimed(t *testing.T) {
	t.Parallel()

	pipeline, tracker, forge, pauses := startLoginPipeline(t, gitHubTimedOut)

	outcome, err := pipeline.Run(context.Background(), "yoyodyne-task")
	if err == nil {
		t.Fatalf("Run() = %#v, want the start refused", outcome)
	}
	var refused EnvironmentRefusedError
	if !errors.As(err, &refused) || !errors.Is(err, publish.ErrLoginUnanswered) {
		t.Fatalf("Run() error = %v, want the machine's refusal carrying the unanswered login check", err)
	}
	var notLoggedIn gitHubNotLoggedIn
	if errors.As(err, &notLoggedIn) || strings.Contains(err.Error(), "gh auth login") {
		t.Fatalf("Run() error = %v, want nobody asked to log in", err)
	}
	if !strings.Contains(err.Error(), "could not reach GitHub") || !strings.Contains(err.Error(), "Timeout trying to log in") ||
		!strings.Contains(err.Error(), fmt.Sprintf("asked %d times", len(startLoginRetryPauses)+1)) {
		t.Errorf("Run() error = %q, want it to say GitHub could not be reached, how often it asked, and what gh said", err)
	}
	if tracker.Claimed || outcome.RunID != "" {
		t.Errorf("claimed = %v, run = %q, want nothing claimed and no run", tracker.Claimed, outcome.RunID)
	}
	if got := forge.timesAsked(); got != len(startLoginRetryPauses)+1 {
		t.Errorf("login check asked %d times, want %d", got, len(startLoginRetryPauses)+1)
	}
	if fmt.Sprint(*pauses) != fmt.Sprint(startLoginRetryPauses) {
		t.Errorf("pauses = %v, want %v", *pauses, startLoginRetryPauses)
	}

	// The scheduler reads it as the machine refusing the start, which keeps
	// only a backoff to the next poll and charges the item nothing.
	reason, byTheMachine := refusedByTheMachine(context.Background(), nil, completed{err: err})
	if !byTheMachine || !strings.Contains(reason, "GitHub could not be reached") || !strings.Contains(reason, "tried again at the next poll") {
		t.Errorf("refusedByTheMachine() = %q, %v, want the start put back saying GitHub could not be reached", reason, byTheMachine)
	}
}

// The tool answering that it is not logged in ends the start at once with the
// instruction to log in, and is not asked again or read as GitHub being away.
func TestARunStartThatIsNotLoggedInEndsAskingForALogin(t *testing.T) {
	t.Parallel()

	pipeline, tracker, forge, pauses := startLoginPipeline(t, notLoggedInAnswer)

	_, err := pipeline.Run(context.Background(), "yoyodyne-task")
	var notLoggedIn gitHubNotLoggedIn
	if !errors.As(err, &notLoggedIn) || !strings.Contains(err.Error(), "run `gh auth login`") ||
		!strings.Contains(err.Error(), "You are not logged into any GitHub hosts") {
		t.Fatalf("Run() error = %v, want the instruction to log in with what gh said", err)
	}
	var refused EnvironmentRefusedError
	if errors.As(err, &refused) {
		t.Errorf("Run() error = %v, want it not read as the machine refusing the start", err)
	}
	if tracker.Claimed {
		t.Error("the item was claimed, want nothing claimed")
	}
	if forge.timesAsked() != 1 || len(*pauses) != 0 {
		t.Errorf("asked %d times with pauses %v, want one ask and no pause", forge.timesAsked(), *pauses)
	}
}
