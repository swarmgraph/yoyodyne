package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// liftNoteTracker is a tracker that keeps every note written onto an item and
// answers nothing else.
type liftNoteTracker struct {
	WorkTracker
	items []string
	notes []string
}

func (t *liftNoteTracker) RecordOutcome(_ context.Context, id, note string) (beads.WorkItem, error) {
	t.items = append(t.items, id)
	t.notes = append(t.notes, note)
	return beads.WorkItem{ID: id}, nil
}

const liftSkippedFreshRun = "run-fedcba9876543210fedcba9876543210"

// A decided re-run whose kept change cannot be brought in starts from the
// target, and says so: the run's record names why, and the item is told which
// run's change was dropped, why, and that the run starts from main. A kept
// change the target already carries is said too, without calling it dropped.
func TestARerunThatStartsWithoutItsKeptChangeSaysSoOnItsItem(t *testing.T) {
	t.Parallel()

	branch := "yoyodyne/xdj/01234567"
	for _, test := range []struct {
		name string
		err  error
		skip runstate.LiftSkip
		want []string
		not  []string
	}{
		{
			name: "branch-gone",
			err:  fmt.Errorf("%w: %s", gitworktree.ErrLiftBranchGone, branch),
			skip: runstate.LiftSkipBranchGone,
			want: []string{docketedRunID, branch, "was dropped", "no longer in the repository", "starts from main", "Run: " + liftSkippedFreshRun},
		},
		{
			name: "already-on-target",
			err:  fmt.Errorf("%w: %s stands at %s", gitworktree.ErrNothingToLift, branch, strings.Repeat("c", 40)),
			skip: runstate.LiftSkipAlreadyOnTarget,
			want: []string{docketedRunID, branch, "main already has everything", "nothing was dropped", "starts from main"},
			not:  []string{"was dropped:"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			tracker := &liftNoteTracker{}
			run := &activeRun{
				pipeline: Pipeline{Tracker: tracker, Worktrees: refusingLifter{err: test.err}},
				state: runstate.State{
					RunID:        liftSkippedFreshRun,
					WorkItemID:   docketedItem,
					TargetBranch: "main",
					Selection: &runstate.Selection{
						Lift: &runstate.Lift{RunID: docketedRunID, Branch: branch, FallBackToTarget: true},
					},
				},
			}
			if err := run.liftPreserved(context.Background()); err != nil {
				t.Fatalf("liftPreserved() error = %v, want the run started from the target", err)
			}
			if run.state.LiftSkipped != test.skip || run.state.LiftedCommit != "" {
				t.Fatalf("lift skipped = %q, lifted commit = %q; want %q and none", run.state.LiftSkipped, run.state.LiftedCommit, test.skip)
			}
			if len(tracker.notes) != 1 || tracker.items[0] != docketedItem {
				t.Fatalf("notes = %q on %q, want one note on %s", tracker.notes, tracker.items, docketedItem)
			}
			for _, want := range test.want {
				if !strings.Contains(tracker.notes[0], want) {
					t.Fatalf("the item's note does not say %q:\n%s", want, tracker.notes[0])
				}
			}
			for _, not := range test.not {
				if strings.Contains(tracker.notes[0], not) {
					t.Fatalf("the item's note says %q:\n%s", not, tracker.notes[0])
				}
			}
		})
	}
}

// A lift that brought the kept change in, conflicts and all, writes no such
// note and records no reason, and neither does a run selected to lift nothing.
func TestARunThatLiftsItsKeptChangeWritesNoSkippedNote(t *testing.T) {
	t.Parallel()

	store, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	for name, run := range map[string]*activeRun{
		"lifted": {
			state: runstate.State{RunID: liftSkippedFreshRun, WorkItemID: docketedItem, Selection: &runstate.Selection{
				Lift: &runstate.Lift{RunID: docketedRunID, Branch: "yoyodyne/xdj/01234567", FallBackToTarget: true},
			}},
		},
		"no-lift": {state: runstate.State{RunID: liftSkippedFreshRun, WorkItemID: docketedItem}},
	} {
		tracker := &liftNoteTracker{}
		run.pipeline = Pipeline{Tracker: tracker, Store: store, Worktrees: conflictingLifter{conflicts: []string{"README.txt"}}}
		if err := run.liftPreserved(context.Background()); err != nil {
			t.Fatalf("%s: liftPreserved() error = %v", name, err)
		}
		if run.state.LiftSkipped != "" || len(tracker.notes) != 0 {
			t.Fatalf("%s: lift skipped = %q, notes = %q; want neither", name, run.state.LiftSkipped, tracker.notes)
		}
	}
}

// The development manager's docket entry for a run that started without its
// kept change says the same thing the item was told, read from the run's own
// record, which a store saves and reads back.
func TestTheDocketEntryOfARunThatStartedWithoutItsKeptChangeSaysSo(t *testing.T) {
	t.Parallel()

	lift := runstate.Lift{RunID: "run-0123456789abcdef0123456789abcdef", Branch: "yoyodyne/xdj/01234567", FallBackToTarget: true}
	state := stoppedState()
	state.Selection = &runstate.Selection{
		By:     runstate.SelectedByDevelopmentManager,
		Reason: "re-run of the stopped run, decided by the development manager",
		At:     state.StartedAt,
		Lift:   &lift,
	}
	state.LiftSkipped = runstate.LiftSkipBranchGone

	store, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	saved, err := store.Read(state.RunID)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if saved.LiftSkipped != runstate.LiftSkipBranchGone {
		t.Fatalf("saved lift skipped = %q, want it kept", saved.LiftSkipped)
	}

	docket := newStoreDocket(t)
	docketer := docketerOver([]runstate.State{saved}, docket)
	if _, err := docketer.RecordStoppedRun(saved); err != nil {
		t.Fatalf("RecordStoppedRun() error = %v", err)
	}
	built, err := docketer.Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if len(built.Entries) != 1 {
		t.Fatalf("entries = %d, want the one stopped run", len(built.Entries))
	}
	want := runstate.LiftSkipBranchGone.Describe(lift, "main")
	if built.Entries[0].LiftSkipped != want {
		t.Fatalf("entry lift skipped = %q, want %q", built.Entries[0].LiftSkipped, want)
	}
	rendered := built.Entries[0].Render()
	for _, part := range []string{"Started without its kept change", lift.RunID, lift.Branch, "was dropped", "starts from main"} {
		if !strings.Contains(rendered, part) {
			t.Fatalf("the docket entry does not say %q:\n%s", part, rendered)
		}
	}

	// A run that lifted its change says nothing of the kind.
	if got := liftSkippedOf(stoppedState()); got != "" {
		t.Fatalf("liftSkippedOf() with no lift = %q, want nothing", got)
	}
}
