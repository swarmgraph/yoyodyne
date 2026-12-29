package orchestrator

// A conflict counts the same for the next turn and for the holds on files,
// whether the queue found it or the change's own run did before it joined
// (mergequeuelastconflict.go).

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ownConflict records that name's run found a conflict itself ago before now,
// with a change to files, and is live bringing it up to date.
func (s *holdScene) ownConflict(name string, ago time.Duration, files ...string) string {
	at := s.now.Add(-ago)
	state, found := s.runs.states["run-"+name]
	if !found {
		state = runstate.State{RunID: "run-" + name, WorkItemID: "item-" + name, WorkItemTitle: "The change " + name, BaseCommit: "base-" + name}
	}
	number := len(state.ConflictHandbacks) + 1
	back := runstate.ConflictHandback{ID: fmt.Sprintf("run-%032x-conflict-%d", len(s.runs.states)+1, number), Number: number,
		From: runstate.ConflictFromLanding, At: at, TargetBranch: "main", TargetCommit: "target", HeadCommit: fmt.Sprintf("own-%s-%d", name, number)}
	s.paths[back.HeadCommit] = files
	state.ConflictHandbacks = append(state.ConflictHandbacks, back)
	state.Status, state.Reconciliation = runstate.StatusRunning, &runstate.Reconciliation{UsedAt: at, Handback: back.ID}
	s.runs.states[state.RunID] = state
	return back.ID
}

// attempt puts name's run live for the conflict its latest entry was handed
// back for, the conflict recorded on the run as of the attempt's start, as
// records made before the hand-back's own time was kept there have it.
func (s *holdScene) attempt(name string, ago time.Duration) {
	at, entry := s.now.Add(-ago), s.latest[name]
	state := s.runs.states[entry.RunID]
	state.ConflictHandbacks = append(state.ConflictHandbacks, runstate.ConflictHandback{ID: entry.EntryID, Number: len(state.ConflictHandbacks) + 1,
		From: runstate.ConflictFromMergeQueue, At: at, TargetBranch: "main", TargetCommit: "target", HeadCommit: entry.Head()})
	state.Status, state.Reconciliation = runstate.StatusRunning, &runstate.Reconciliation{UsedAt: at, Handback: entry.EntryID}
	s.runs.states[entry.RunID] = state
}

// joins queues the change of a run that was live, whose run then ends waiting.
func (s *holdScene) joins(name string, files ...string) runstate.MergeQueueEntry {
	entry := s.admit(name, 0, 2, files...)
	state := s.runs.states[entry.RunID]
	state.Status = runstate.StatusSucceeded
	s.runs.states[entry.RunID] = state
	return entry
}

// December 29, 2026: the state labels met a conflict at 7:06, before they
// joined at 7:32; the queue handed the verification panel back at 7:27 for a
// conflict in one guide, and the panel held the files the two share.
func TestAConflictFoundBeforeJoiningGoesAheadOfALaterHandBack(t *testing.T) {
	pst := time.FixedZone("PST", -8*60*60)
	clock := func(hour, minute int) time.Time { return time.Date(2026, 12, 29, hour, minute, 0, 0, pst) }
	shared := []string{"docs/guides/shared.md", "internal/dashboard/assets/dashboard.js", "internal/readmodel/a.go", "internal/readmodel/b.go"}
	s := newHoldScene(t)

	s.now = clock(7, 6)
	s.ownConflict("labels", 0, append([]string{"labels.go"}, shared...)...)
	s.now = clock(7, 27)
	s.returned("panel", 0, append([]string{"panel.go"}, shared...)...)
	if holding, waits := s.holders(); holding != "labels" || waits != "panel>labels" {
		t.Fatalf("at 7:27 holding %q, waiting %q; want the labels, whose conflict came first, holding", holding, waits)
	}
	s.now = clock(7, 32)
	labels := s.joins("labels", append([]string{"labels.go"}, shared...)...)
	choice, chosen := s.choose()
	if !chosen || choice.Entry.EntryID != labels.EntryID || choice.Rule != MergeQueueRuleReturned || len(choice.Held) != 0 {
		t.Fatalf("chose %s (%s), %t, held %v; want the state labels taken first and not held", choice.Entry.EntryID, choice.Rule, chosen, heldIDs(choice))
	}
	if !choice.HandedBackAt.Equal(clock(7, 6)) {
		t.Fatalf("conflict at %s, want 7:06", choice.HandedBackAt)
	}
}

func TestAConflictFoundBeforeJoiningHoldsItsFiles(t *testing.T) {
	s := newHoldScene(t)
	s.ownConflict("own", 10*time.Minute, "f.go")
	other := s.admit("other", time.Hour, 2, "f.go", "g.go")
	urgent := s.admit("urgent", time.Hour, 0, "f.go")
	check := func(when string) {
		t.Helper()
		choice, _ := s.choose()
		if !slices.Equal(heldIDs(choice), []string{other.EntryID}) {
			t.Fatalf("%s held %v, want %s and never %s, priority 0", when, heldIDs(choice), other.EntryID, urgent.EntryID)
		}
		if held := choice.Held[0]; held.ForRunID != "run-own" || held.ForTitle != "The change own" || !slices.Equal(held.Files, []string{"f.go"}) || !held.Until.Equal(s.now.Add(110*time.Minute)) {
			t.Fatalf("%s held = %#v, want it held for the change own on f.go until two hours from its conflict", when, held)
		}
	}
	check("before it joined")
	// A file only the resolution changes is not held.
	resolution := s.admit("resolution", time.Hour, 2, "resolution.go")
	joined := s.joins("own", "f.go", "resolution.go")
	check("once it joined")
	if choice, _ := s.choose(); choice.Entry.EntryID != joined.EntryID || slices.Contains(heldIDs(choice), resolution.EntryID) {
		t.Fatalf("chose %s, want the change that met the conflict", choice.Entry.EntryID)
	}
	s.land("own")
	if choice, _ := s.choose(); len(choice.Held) != 0 {
		t.Fatalf("held %v once it landed", heldIDs(choice))
	}
}

// A conflict recorded before its head was kept holds the files of the change
// as it joined.
func TestAConflictRecordedWithoutItsHeadHoldsTheFilesTheChangeJoinedWith(t *testing.T) {
	s := newHoldScene(t)
	s.ownConflict("own", 10*time.Minute, "f.go")
	s.runs.states["run-own"].ConflictHandbacks[0].HeadCommit = ""
	other := s.admit("other", time.Hour, 2, "g.go")
	if choice, chosen := s.choose(); !chosen || len(choice.Held) != 0 {
		t.Fatalf("held %v for a change whose files are not known", heldIDs(choice))
	}
	s.joins("own", "g.go")
	if choice, _ := s.choose(); !slices.Equal(heldIDs(choice), []string{other.EntryID}) {
		t.Fatalf("held %v, want %s", heldIDs(choice), other.EntryID)
	}
}

func TestAHoldForAConflictFoundBeforeJoiningEndsAfterTwoHoursThroughARestart(t *testing.T) {
	s := newHoldScene(t)
	began := s.now
	id := s.ownConflict("own", 0, "f.go")
	s.now = began.Add(30 * time.Minute)
	joined := s.joins("own", "f.go")
	// The joined change waits on an entry its item depends on, so it holds on.
	s.admit("dep", time.Hour, 2, "d.go")
	s.dependsOn("own", "dep")
	other := s.admit("other", time.Hour, 2, "f.go")
	// Every choice is made as a process that has just started makes it.
	for _, step := range []struct {
		at   time.Duration
		held bool
	}{{30 * time.Minute, true}, {2*time.Hour - time.Second, true}, {2 * time.Hour, false}, {3 * time.Hour, false}} {
		s.now = began.Add(step.at)
		choice, _ := s.choose()
		if held := slices.Contains(heldIDs(choice), other.EntryID); held != step.held {
			t.Fatalf("%s after the conflict held = %t, want %t", step.at, held, step.held)
		}
		if slices.Contains(heldIDs(choice), joined.EntryID) {
			t.Fatalf("%s after the conflict the change itself was held", step.at)
		}
		wait := s.runs.states["run-own"].ConflictWait
		if wait == nil || wait.EntryID != id || (wait.HoldingSince != nil) != step.held || (step.held && !wait.HoldingSince.Equal(began)) {
			t.Fatalf("%s after the conflict the record is %#v, want a spell begun at the conflict", step.at, wait)
		}
	}
	if used := s.runs.states["run-own"].ConflictWait.HoldUsed; used != 2*time.Hour {
		t.Fatalf("hold used = %s, want two hours", used)
	}
}

// A conflict the queue found keeps its time when the attempt begins, after
// another change sharing a file was handed back.
func TestAConflictTheQueueFoundKeepsItsPlaceWhenItsAttemptBegins(t *testing.T) {
	s := newHoldScene(t)
	began := s.now
	s.returned("a", 0, "f.go")
	s.now = began.Add(10 * time.Minute)
	s.returned("b", 0, "f.go")
	check := func(when string) {
		t.Helper()
		if holding, waits := s.holders(); holding != "a" || waits != "b>a" {
			t.Fatalf("%s holding %q, waiting %q; want a holding and b waiting for it", when, holding, waits)
		}
	}
	check("before the attempt")
	s.now = began.Add(20 * time.Minute)
	s.attempt("a", 0)
	check("as the attempt begins")
	s.now = began.Add(30 * time.Minute)
	s.joins("b", "f.go")
	joined := s.joins("a", "f.go")
	check("once both rejoined")
	if choice, _ := s.choose(); choice.Entry.EntryID != joined.EntryID || !choice.HandedBackAt.Equal(began) {
		t.Fatalf("chose %s, handed back at %s; want a, handed back at %s", choice.Entry.EntryID, choice.HandedBackAt, began)
	}
}

// Both rules give the same answer for each kind of conflict: the change takes
// the next turn, holds its files, and is not held for one handed back later.
func TestTheNextTurnAndTheHoldCountTheSameConflicts(t *testing.T) {
	kinds := map[runstate.ConflictHandbackFrom]func(s *holdScene){
		runstate.ConflictFromMergeQueue: func(s *holdScene) {
			s.returned("a", 20*time.Minute, "f.go")
			s.attempt("a", 5*time.Minute)
		},
		runstate.ConflictFromLanding: func(s *holdScene) { s.ownConflict("a", 20*time.Minute, "f.go") },
	}
	for kind, conflicts := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			s := newHoldScene(t)
			conflicts(s)
			joined := s.joins("a", "f.go")
			s.returned("later", 10*time.Minute, "f.go")
			plain := s.admit("plain", time.Hour, 1, "f.go")
			choice, _ := s.choose()
			if choice.Entry.EntryID != joined.EntryID || choice.Rule != MergeQueueRuleReturned {
				t.Errorf("chose %s (%s), want the next turn given", choice.Entry.EntryID, choice.Rule)
			}
			if holding, waits := s.holders(); holding != "a" || waits != "later>a" {
				t.Errorf("holding %q, waiting %q; want it holding", holding, waits)
			}
			if !slices.Equal(heldIDs(choice), []string{plain.EntryID}) {
				t.Errorf("held %v, want only %s", heldIDs(choice), plain.EntryID)
			}
		})
	}
	// A change owed the next turn is not held even where its own hold cannot be
	// worked out, because its record will not read.
	s := newHoldScene(t)
	s.ownConflict("a", 5*time.Minute, "f.go")
	joined := s.joins("a", "f.go")
	state := s.runs.states["run-a"]
	state.ConflictWait = &runstate.ConflictWait{Unreadable: "damaged"}
	s.runs.states["run-a"] = state
	s.returned("b", 10*time.Minute, "f.go")
	if choice, _ := s.choose(); choice.Entry.EntryID != joined.EntryID || len(choice.Held) != 0 {
		t.Fatalf("chose %s, held %v; want the change owed the next turn never held", choice.Entry.EntryID, heldIDs(choice))
	}
}

// A pass whose every waiting change is held says which, for what, over which
// files and until when, and never that nothing can move.
func TestAPassNamesEachHeldChangeAndNeverSaysNothingCanMove(t *testing.T) {
	t.Parallel()

	r := newReturnedRun(t)
	held := r.admitBehindTarget("touching", "feature.txt", "yoyodyne-other")
	driver := r.catchUpDriver()
	driver.Promoter.Repair = r.handback()
	// With every developer slot taken, the change handed back waits for one.
	busy := r.state()
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	busy.RunID, busy.WorkItemID, busy.Branch, busy.Status, busy.MergeQueue, busy.CompletedAt = runID, "yoyodyne-busy", "busy", runstate.StatusRunning, nil, nil
	if err := r.runs.Create(busy); err != nil {
		t.Fatal(err)
	}
	r.look()
	pass := driver.Pass(context.Background(), r.entry.Key())
	if strings.Contains(pass.Says, "nothing in the queue can move") {
		t.Fatalf("Pass() = %q, which says nothing can move while a change is held", pass.Says)
	}
	wait := r.state().ConflictWait
	if wait == nil || wait.HoldingSince == nil {
		t.Fatalf("hold = %#v, want the change handed back holding its files", wait)
	}
	for _, said := range []string{
		fmt.Sprintf("The change on touching (yoyodyne-other, entry %d) is approved and held", held.Order),
		fmt.Sprintf("%s (%s, run %s)", r.entry.WorkItemTitle, r.entry.WorkItemID, r.entry.RunID),
		"feature.txt", wait.Until.Local().Format("2006-01-02 15:04 MST"),
	} {
		if !strings.Contains(pass.Says, said) {
			t.Errorf("Pass() = %s: %q, want it to say %q", pass.Outcome, pass.Says, said)
		}
	}
	if pass.Outcome != runstate.MergeQueuePassWaiting {
		t.Errorf("outcome = %s, want a pass that waits, so the queue looks again within the minute", pass.Outcome)
	}
}
