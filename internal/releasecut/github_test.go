package releasecut

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// fakeGitHub answers for the jobs of one commit of one branch.
type fakeGitHub struct {
	commit string
	jobs   map[string]publish.CheckResult
	err    error
	asked  int
}

func (g *fakeGitHub) WorkflowJobs(_ context.Context, workflow, commit, branch string, _ []string) (map[string]publish.WorkflowJobResult, error) {
	g.asked++
	if g.err != nil {
		return nil, g.err
	}
	results := map[string]publish.WorkflowJobResult{}
	if workflow != "ci.yml" || commit != g.commit || branch != "main" {
		return results, nil
	}
	for name, result := range g.jobs {
		results[name] = publish.WorkflowJobResult{Result: result, Link: "https://example.invalid/" + name}
	}
	return results, nil
}

// listedFixture is a fixture whose named commit carries a list giving
// "make test" and "make race" to GitHub, where both passed.
func listedFixture(t *testing.T) (*fixture, *fakeGitHub) {
	t.Helper()
	f := newFixture(t, false)
	list := "# what GitHub answers for\n\nmake test | ci.yml | test\nmake race | ci.yml | race\n"
	if err := os.WriteFile(filepath.Join(f.repository, filepath.FromSlash(ChecksList)), []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, f.repository, "add", "-A")
	git(t, f.repository, "commit", "-qm", "the checks GitHub answers for")
	f.named = f.head(t)
	f.renameNotes(t, f.named)
	github := &fakeGitHub{commit: f.named, jobs: map[string]publish.CheckResult{"test": publish.CheckPassed, "race": publish.CheckPassed}}
	f.cutter.GitHub = github
	return f, github
}

// launched is each launch of the script, as the settings that say what it runs:
// "listed:" for the gates GitHub cannot stand in for, ":" and a check for one
// check, and ":" alone for everything.
func (f *fixture) launched(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(f.mode + ".ran")
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Join(strings.Split(strings.TrimSpace(string(content)), "\n"), ", ")
}

// Checks that passed on GitHub are not run here; the gates it cannot stand in
// for are, and the record and the item's note name each result with its link.
func TestAReleaseTakesGitHubsPassingResults(t *testing.T) {
	t.Parallel()
	f, _ := listedFixture(t)
	step := f.cutter.Pass(context.Background())
	if step.Outcome != runstate.StepRan || f.originTag(t) != "refs/tags/v0.6.0 "+f.named {
		t.Fatalf("step = %+v, tags %q; want the release cut", step, f.originTag(t))
	}
	if got := f.launched(t); got != "listed:" {
		t.Errorf("launched %q, want only the gates GitHub cannot stand in for", got)
	}
	record := f.records(t)[0]
	want := []runstate.ReleaseCheckResult{{Check: "make test", Link: "https://example.invalid/test"}, {Check: "make race", Link: "https://example.invalid/race"}}
	if len(record.GitHubResults) != 2 || record.GitHubResults[0] != want[0] || record.GitHubResults[1] != want[1] {
		t.Errorf("results recorded = %+v, want %+v", record.GitHubResults, want)
	}
	ran := strings.Join(record.Gates, "; ")
	for _, gate := range []string{"the release's notes", "release readiness", "the release build", "the macOS tests", "the tests GitHub's machines skip"} {
		if !strings.Contains(ran, gate) {
			t.Errorf("gates recorded = %q, want %s among them", ran, gate)
		}
	}
	if strings.Contains(ran, "make ") {
		t.Errorf("gates recorded = %q, want no check GitHub answered for", ran)
	}
	note := f.tracker.noted()[0]
	if !strings.Contains(note, "make race (https://example.invalid/race)") || !strings.Contains(note, "Run here: ") {
		t.Errorf("note = %q, want the accepted results with links and what ran here", note)
	}
}

// A check GitHub never ran, cancelled or skipped for the commit runs here, and
// so does one whose only result is another commit's or under another name.
func TestACheckGitHubHasNoResultForRunsHere(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*fakeGitHub){
		"no result":        func(g *fakeGitHub) { delete(g.jobs, "race") },
		"cancelled":        func(g *fakeGitHub) { g.jobs["race"] = publish.CheckCancelled },
		"skipped":          func(g *fakeGitHub) { g.jobs["race"] = publish.CheckSkipped },
		"under other name": func(g *fakeGitHub) { delete(g.jobs, "race"); g.jobs["race again"] = publish.CheckPassed },
		"another commit":   func(g *fakeGitHub) { g.commit = strings.Repeat("a", 40) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, github := listedFixture(t)
			change(github)
			want := "listed:, :make race"
			if name == "another commit" {
				want = "listed:, :make test, :make race"
			}
			if step := f.cutter.Pass(context.Background()); step.Outcome != runstate.StepRan || f.originTag(t) == "" {
				t.Fatalf("step = %+v, want the release cut", step)
			}
			if got := f.launched(t); got != want {
				t.Errorf("launched %q, want %q", got, want)
			}
			record := f.records(t)[0]
			if !strings.Contains(strings.Join(record.Gates, "; "), "make race, because GitHub") {
				t.Errorf("gates = %q, want the check run here with why", record.Gates)
			}
			for _, result := range record.GitHubResults {
				if result.Check == "make race" {
					t.Errorf("a result was accepted for make race: %+v", result)
				}
			}
		})
	}
}

// A check still running, or a GitHub that does not answer, is asked about again
// by each later pass whether or not main moves, says nothing on the item, and
// runs here once the limit is reached.
func TestACheckGitHubHasNotFinishedIsWaitedForUpToTheLimit(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		change func(*fakeGitHub)
		want   string
	}{
		"still running": {func(g *fakeGitHub) { g.jobs["race"] = publish.CheckPending }, "listed:, :make race"},
		"no answer":     {func(g *fakeGitHub) { g.err = errors.New("HTTP 502") }, "listed:, :make test, :make race"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, github := listedFixture(t)
			test.change(github)
			for range 2 {
				step := f.cutter.Pass(context.Background())
				if step.Outcome != runstate.StepSkipped || !strings.Contains(step.Detail, "waits for GitHub") {
					t.Fatalf("step = %+v, want the pass to wait", step)
				}
				f.now = f.now.Add(GitHubWaitLimit / 3)
			}
			if github.asked != 2 || f.launched(t) != "" || len(f.tracker.noted()) != 0 || len(f.reports.all()) != 0 {
				t.Fatalf("while waiting GitHub was asked %d times, %q ran and %q was said; want two asks and nothing else", github.asked, f.launched(t), f.tracker.noted())
			}
			f.now = f.now.Add(GitHubWaitLimit)
			if step := f.cutter.Pass(context.Background()); step.Outcome != runstate.StepRan || f.originTag(t) == "" {
				t.Fatalf("past the limit step = %+v, want the release cut", step)
			}
			if got := f.launched(t); got != test.want {
				t.Errorf("launched %q, want %q", got, test.want)
			}
		})
	}
	t.Run("finished in time", func(t *testing.T) {
		t.Parallel()
		f, github := listedFixture(t)
		github.jobs["race"] = publish.CheckPending
		f.cutter.Pass(context.Background())
		github.jobs["race"] = publish.CheckPassed
		if step := f.cutter.Pass(context.Background()); step.Outcome != runstate.StepRan || f.launched(t) != "listed:" {
			t.Errorf("step = %+v, launched %q; want GitHub's result taken with main where it was", step, f.launched(t))
		}
	})
}

// A check that failed on GitHub stops the release with nothing run here, is
// said once on the item, and holds through GitHub not answering or the check
// being cancelled there, however long that lasts. A later pass of it on GitHub
// lets the release go on.
func TestACheckThatFailedOnGitHubStopsTheRelease(t *testing.T) {
	t.Parallel()
	f, github := listedFixture(t)
	github.jobs["race"] = publish.CheckFailed
	stopped := func(when string) {
		t.Helper()
		step := f.cutter.Pass(context.Background())
		if !strings.Contains(step.Detail, "failed on that commit: make race (https://example.invalid/race)") {
			t.Errorf("%s: step = %+v, want it stopped naming the check and its link", when, step)
		}
		if f.launched(t) != "" || f.originTag(t) != "" {
			t.Fatalf("%s: launched %q and tagged %q, want nothing run and nothing tagged", when, f.launched(t), f.originTag(t))
		}
		f.now = f.now.Add(2 * GitHubWaitLimit)
	}
	stopped("failed")
	stopped("asked again")
	github.err = errors.New("HTTP 502")
	stopped("GitHub not answering")
	github.err = nil
	github.jobs["race"] = publish.CheckCancelled
	stopped("cancelled there since")
	if notes := f.tracker.noted(); len(notes) != 1 || !strings.Contains(notes[0], "never runs them here to overrule GitHub") {
		t.Errorf("notes = %q, want one", notes)
	}
	github.jobs["race"] = publish.CheckPassed
	if step := f.cutter.Pass(context.Background()); step.Outcome != runstate.StepRan || f.launched(t) != "listed:" || f.originTag(t) == "" {
		t.Errorf("once it passed there, step = %+v and launched %q; want the release cut", step, f.launched(t))
	}
}

// A commit with no list has no GitHub checks, so everything runs here in one
// launch and GitHub is not asked.
func TestAProjectWithNoGitHubChecksRunsEverythingHere(t *testing.T) {
	t.Parallel()
	f := newFixture(t, true)
	github := &fakeGitHub{commit: f.named}
	f.cutter.GitHub = github
	if step := f.cutter.Pass(context.Background()); step.Outcome != runstate.StepRan || f.originTag(t) == "" {
		t.Fatalf("step = %+v, want the release cut", step)
	}
	if f.launched(t) != ":" || github.asked != 0 {
		t.Errorf("launched %q and asked GitHub %d times, want everything here and no question", f.launched(t), github.asked)
	}
	if gates := strings.Join(f.records(t)[0].Gates, "; "); !strings.Contains(gates, "make check") || !strings.Contains(gates, "the getting-started walkthrough") {
		t.Errorf("gates = %q, want every check a person's cut runs", gates)
	}
}

// storeTurns is the line kept in the machine's own record of heavy checks, one
// place in all.
type storeTurns struct {
	store *runstate.HeavyCheckStore
	mu    sync.Mutex
	asks  []string
	waits []time.Duration
	at    chan struct{}
}

type storePermit struct {
	checks.Permit
	grant *runstate.HeavyCheckGrant
	extra time.Duration
}

func (p storePermit) Waited() time.Duration { return p.extra }
func (p storePermit) Hold() *os.File        { return p.grant.Hold() }
func (p storePermit) Register(process execution.StartedProcess) error {
	return p.grant.Register(process)
}
func (p storePermit) Finish(result execution.ProcessResult, _ time.Duration) error {
	_, err := p.grant.Finish("ended " + string(result.Status))
	return err
}

func (s *storeTurns) AcquireForRelease(ctx context.Context, ask checks.PermitAsk, nextAfter time.Duration) (checks.Permit, error) {
	s.mu.Lock()
	s.asks, s.waits = append(s.asks, ask.Command), append(s.waits, nextAfter)
	s.mu.Unlock()
	grant, err := s.store.Acquire(ctx, runstate.HeavyCheckAsk{
		Product: "calc", RunID: ask.RunID, Commit: ask.Commit, Check: "release", Command: ask.Command,
		Limit: 1, Total: 1, Priority: domain.HeavyCheckOrdinary, NextAfter: nextAfter,
	}, func(runstate.HeavyCheckPermit) { s.at <- struct{}{} })
	if err != nil {
		return nil, err
	}
	return storePermit{grant: grant, extra: 20 * time.Minute}, nil
}

// The release waits behind another run's heavy check, launching nothing until
// that check gives its place back, takes a place for each thing it runs and
// gives it back. Its time in line is counted once over all of them.
func TestTheReleaseTakesItsTurnBehindOtherRunsHeavyChecks(t *testing.T) {
	t.Parallel()
	f, github := listedFixture(t)
	delete(github.jobs, "test")
	delete(github.jobs, "race")
	store, err := runstate.NewHeavyCheckStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	turns := &storeTurns{store: store, at: make(chan struct{}, 8)}
	f.cutter.Turns = turns
	other, err := store.Acquire(context.Background(), runstate.HeavyCheckAsk{
		Product: "calc", RunID: "run-other", Check: "make race", Command: "make race", Limit: 1, Total: 1, Priority: domain.HeavyCheckOrdinary,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan runstate.SweepStep, 1)
	go func() { done <- f.cutter.Pass(context.Background()) }()
	select {
	case <-turns.at:
	case step := <-done:
		t.Fatalf("step = %+v, want the release waiting in line", step)
	}
	if got := f.launched(t); got != "" {
		t.Errorf("launched %q while another run's heavy check held the place", got)
	}
	if _, err := other.Finish("done"); err != nil {
		t.Fatal(err)
	}
	if step := <-done; step.Outcome != runstate.StepRan || f.originTag(t) == "" {
		t.Fatalf("step = %+v, want the release cut once its turn came", step)
	}
	if got := strings.Join(turns.asks, ", "); got != "scripts/cut-release.sh v0.6.0, make test, make race" {
		t.Errorf("asked for places for %q, want one for each thing run", got)
	}
	if turns.waits[0] != TurnWait || turns.waits[1] != TurnWait-20*time.Minute || turns.waits[2] != time.Nanosecond {
		t.Errorf("time in line allowed = %v, want one release's %v counted down over its places", turns.waits, TurnWait)
	}
	record, err := store.Record()
	if err != nil {
		t.Fatal(err)
	}
	if holding := record.Holding(""); len(holding) != 0 {
		t.Errorf("places still held after the release: %+v", holding)
	}
}

// A pause placed while the release waited in line stops it before it launches
// anything, and its place is given back.
func TestAPausePlacedInLineStopsTheRelease(t *testing.T) {
	t.Parallel()
	f, _ := listedFixture(t)
	store, err := runstate.NewHeavyCheckStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f.cutter.Holds = &lateHold{}
	f.cutter.Turns = &storeTurns{store: store, at: make(chan struct{}, 8)}
	step := f.cutter.Pass(context.Background())
	if step.Outcome != runstate.StepSkipped || !strings.Contains(step.Detail, "operator's pause") || f.launched(t) != "" {
		t.Errorf("step = %+v, launched %q; want it stopped on the pause", step, f.launched(t))
	}
	if record, err := store.Record(); err != nil || len(record.Holding("")) != 0 {
		t.Errorf("record = %+v, %v; want the place given back", record, err)
	}
}

// lateHold is a pause placed after the step first looked.
type lateHold struct{ looks int }

func (h *lateHold) Held() (runstate.OperatorHold, bool, error) {
	h.looks++
	return fakeHolds{held: h.looks > 1}.Held()
}

// A list that does not say plainly which job answers for which check is
// refused.
func TestAChecksListThatCannotBeFollowedIsRefused(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"", "# nothing\n", "make test | ci.yml\n", "make test | a/ci.yml | test\n", "make test | ci.yml | test\nmake test | ci.yml | race\n", "make test | ci.yml | test\nmake race | ci.yml | test\n"} {
		if listed, err := ParseChecksList(text); err == nil {
			t.Errorf("ParseChecksList(%q) = %+v, want it refused", text, listed)
		}
	}
}
