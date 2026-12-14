package readmodel

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// keptBench is a product's run records and sweep log, read as the dashboard
// reads its standing.
type keptBench struct {
	t      *testing.T
	store  *runstate.Store
	sweeps *runstate.SweepStore
	runs   []runstate.State
}

func newKeptBench(t *testing.T, runs int) *keptBench {
	t.Helper()
	root := t.TempDir()
	store, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	sweeps, err := runstate.NewSweepStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	b := &keptBench{t: t, store: store, sweeps: sweeps}
	for index := range runs {
		id, err := runstate.NewRunID()
		if err != nil {
			t.Fatal(err)
		}
		status := runstate.StatusSucceeded
		if index == 0 {
			status = runstate.StatusRunning
		}
		started := noon.Add(-time.Duration(index+1) * time.Hour)
		state := runstate.State{
			SchemaVersion: runstate.StateSchemaVersion, RunID: id, ProductID: "yoyodyne", RepositoryID: "yoyodyne",
			WorkItemID: "yoyodyne-ifd." + string(rune('a'+index)), Backend: "claude-code", Status: status,
			StartedAt: started, UpdatedAt: started,
		}
		if status.Terminal() {
			completed := started.Add(time.Minute)
			state.CompletedAt = &completed
		}
		if err := store.Create(state); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		b.runs = append(b.runs, state)
	}
	b.sweep("a-sweep")
	return b
}

func (b *keptBench) sweep(task string) {
	b.t.Helper()
	if err := b.sweeps.Append(runstate.Sweep{Task: task, Role: "development-manager", StartedAt: noon.Add(-time.Hour), EndedAt: noon.Add(-time.Hour + time.Minute), Problem: "the role could not be reached"}); err != nil {
		b.t.Fatalf("Append() error = %v", err)
	}
}

func (b *keptBench) sources() Sources {
	return Sources{Runs: b.store, Stoppages: b.store, Gates: b.store, Sweeps: b.sweeps, Passes: b.sweeps, Now: func() time.Time { return noon }}
}

// read is one build through kept, which it checks says exactly what a build
// that kept nothing says, and how many run records and sweep log bytes that
// build decoded.
func (b *keptBench) read(kept *KeptReadings) (int, int64) {
	b.t.Helper()
	records, sweepBytes := kept.RunRecordsDecoded(), kept.SweepBytesDecoded()
	through := ReadStanding(context.Background(), kept.Over(b.sources()))
	fresh := ReadStanding(context.Background(), b.sources())
	got, _ := json.Marshal(through)
	want, _ := json.Marshal(fresh)
	if string(got) != string(want) {
		b.t.Fatalf("a build through what was kept says\n%s\nwant what a build that kept nothing says\n%s", got, want)
	}
	return kept.RunRecordsDecoded() - records, kept.SweepBytesDecoded() - sweepBytes
}

// A dashboard building its standing again over records nothing has written to
// reads none of them again: it decodes no run record and no line of the sweep
// log, and once one record changes and a pass is logged it decodes that record
// and that line alone. Each build says what a build that kept nothing says.
// This is what fails if a build goes back to reading every run record.
func TestABuildOfTheStandingDecodesOnlyTheRecordsThatChangedSinceTheLast(t *testing.T) {
	t.Parallel()
	b := newKeptBench(t, 6)
	kept := &KeptReadings{}
	if records, sweepBytes := b.read(kept); records < len(b.runs) || sweepBytes == 0 {
		t.Fatalf("the first build decoded %d run records and %d bytes of the sweep log, want every record and the log", records, sweepBytes)
	}
	for range 2 {
		if records, sweepBytes := b.read(kept); records != 0 || sweepBytes != 0 {
			t.Fatalf("a build over nothing changed decoded %d run records and %d bytes of the sweep log, want none", records, sweepBytes)
		}
	}
	changed := b.runs[0]
	changed.UpdatedAt = changed.UpdatedAt.Add(time.Minute)
	changed.Phase = runstate.PhaseChecking
	if err := b.store.Save(changed); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	b.sweep("b-sweep")
	if records, sweepBytes := b.read(kept); records != 1 || sweepBytes == 0 {
		t.Fatalf("a build after one record changed and one pass was logged decoded %d run records and %d bytes of the sweep log, want the one record and the new line", records, sweepBytes)
	}
}

// A named epic's cost read through what was kept is the cost read afresh. A
// second build over unchanged records decodes none of its run records and
// prices none of its runs again; once one run's log grows, that run alone is
// priced again, and the cost said is the new one.
func TestAnEpicsCostReadThroughWhatWasKeptIsTheCostReadAfresh(t *testing.T) {
	t.Parallel()
	b := costed(t, 1.25, 2.5)
	kept := &KeptReadings{}
	build := func() (decoded, priced int) {
		t.Helper()
		want := b.readCosted()
		records, runs := kept.RunRecordsDecoded(), kept.RunsPriced()
		epics := ReadStanding(context.Background(), kept.Over(b.sources)).Epics
		if epics == nil || len(epics.Open) != 1 {
			t.Fatalf("open epics: %+v", epics)
		}
		got, _ := json.Marshal(epics.Open[0].EpicStanding)
		fresh, _ := json.Marshal(want)
		if string(got) != string(fresh) {
			t.Fatalf("the epic read through what was kept is\n%s\nwant\n%s", got, fresh)
		}
		return kept.RunRecordsDecoded() - records, kept.RunsPriced() - runs
	}
	if _, priced := build(); priced != 2 {
		t.Fatalf("the first build priced %d runs for the epic's cost, want both", priced)
	}
	for range 2 {
		if decoded, priced := build(); decoded != 0 || priced != 0 {
			t.Fatalf("a build over unchanged records decoded %d run records and priced %d runs for the epic's cost, want none", decoded, priced)
		}
	}
	store, err := runstate.NewStore(b.root, "yoyodyne")
	b.must(err)
	runID := strings.TrimPrefix(b.entry.Reservations[0].ID, "run:")
	event, err := execution.NewEvent(runID, 2, hours(1), execution.EventRunCompleted, "claude-code",
		map[string]any{"role": string(domain.RoleDeveloper), "session_id": "session-developer-2", "total_cost_usd": 4.0})
	b.must(err)
	b.must(store.AppendEvent(event))
	if _, priced := build(); priced != 1 {
		t.Fatalf("a build after one run's log grew priced %d runs for the epic's cost, want that run alone", priced)
	}
}

// branchCounter is a repository that counts how often its branches are listed
// and how often one run's branch is asked about on its own.
type branchCounter struct {
	branches map[string]bool
	listings int
	asked    int
	refuse   bool
}

func (c *branchCounter) Survives(_ context.Context, worktree gitworktree.Worktree) (gitworktree.Survival, error) {
	c.asked++
	return gitworktree.Survival{BranchExists: c.branches[worktree.Branch]}, nil
}

func (c *branchCounter) SurvivesAmong(worktree gitworktree.Worktree, branches map[string]bool) (gitworktree.Survival, error) {
	return gitworktree.Survival{BranchExists: branches[worktree.Branch]}, nil
}

func (c *branchCounter) LocalBranches(context.Context) (map[string]bool, error) {
	c.listings++
	if c.refuse {
		return nil, errors.New("git would not list them")
	}
	return c.branches, nil
}

func (c *branchCounter) ContainsCommit(context.Context, string, string) (bool, error) {
	return false, nil
}

func (c *branchCounter) FirstAdded(context.Context, string, string) (string, error) { return "", nil }

func (c *branchCounter) CommitDescendsFrom(context.Context, string, string) (bool, error) {
	return false, nil
}

// One reading looks at every stopped run's branch through one listing of the
// branches rather than a Git command per run, and a listing that fails leaves
// each look to ask on its own, as before.
func TestOneReadingListsTheBranchesOnceForEveryRunItLooksAt(t *testing.T) {
	t.Parallel()
	for _, refuse := range []bool{false, true} {
		repository := &branchCounter{branches: map[string]bool{"yoyodyne/kept/1": true}, refuse: refuse}
		look := Looking(context.Background(), Sources{Remains: repository}.lookingOnce().Remains, nil)
		for _, branch := range []string{"yoyodyne/kept/1", "yoyodyne/gone/2", "yoyodyne/gone/3"} {
			found := look(runstate.State{RunID: "run-1", WorkItemID: "yoyodyne-ifd.1", Branch: branch})
			if found.BranchThere != (branch == "yoyodyne/kept/1") {
				t.Fatalf("branch %s there = %v", branch, found.BranchThere)
			}
		}
		if repository.listings != 1 {
			t.Fatalf("the branches were listed %d times in one reading, want once", repository.listings)
		}
		if wantAsked := map[bool]int{false: 0, true: 3}[refuse]; repository.asked != wantAsked {
			t.Fatalf("with the listing refused = %v, %d runs were asked about on their own, want %d", refuse, repository.asked, wantAsked)
		}
	}
}

// A log read whole is read again only once its file changes: replaced,
// appended to, or gone. A reading that failed is never kept.
func TestALogReadWholeIsReadAgainOnlyOnceItsFileChanges(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	var kept keptFile[string]
	fail := false
	read := func() (string, error) {
		if fail {
			return "", errors.New("the log would not read")
		}
		content, err := os.ReadFile(path)
		return string(content), err
	}
	agree := func(want string, reads int) {
		t.Helper()
		got, err := kept.read([]string{path}, read)
		if err != nil || got != want || kept.reads != reads {
			t.Fatalf("read() = %q, %v after %d reads of the file; want %q after %d", got, err, kept.reads, want, reads)
		}
	}
	if err := os.WriteFile(path, []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	agree("one\n", 1)
	agree("one\n", 1)
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("two\n"); err != nil {
		t.Fatal(err)
	}
	file.Close()
	agree("one\ntwo\n", 2)
	agree("one\ntwo\n", 2)
	replacement := path + ".new"
	if err := os.WriteFile(replacement, []byte("three\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}
	agree("three\n", 3)
	fail = true
	if err := os.WriteFile(replacement, []byte("four\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}
	if _, err := kept.read([]string{path}, read); err == nil {
		t.Fatal("a reading that failed was answered from what was kept")
	}
	fail = false
	agree("four\n", 5)
}
