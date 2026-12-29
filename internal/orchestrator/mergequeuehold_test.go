package orchestrator

// The list of changes handed back for a conflict and the files they hold
// (mergequeuehold.go): section 4.2 of
// docs/designs/merge-queue-design.md, as section 13's checks for a reviewer
// list it.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// holdRuns is the run records in memory, changed as the store changes them.
type holdRuns struct {
	StateStore
	mu     sync.Mutex
	states map[string]runstate.State
}

func (r *holdRuns) Load(runID string) (runstate.State, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, found := r.states[runID]
	if !found {
		return runstate.State{}, errors.New("no such run")
	}
	return state, nil
}

func (r *holdRuns) Incomplete() ([]runstate.State, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var inFlight []runstate.State
	for _, state := range r.states {
		if state.Status.InFlight() {
			inFlight = append(inFlight, state)
		}
	}
	return inFlight, nil
}

func (r *holdRuns) Update(_ context.Context, runID string, update runstate.RunUpdate) (runstate.State, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	next, _, err := runstate.ApplyUpdate(r.states[runID], update)
	if err == nil {
		r.states[runID] = next
	}
	return next, err
}

// holdRecords is the queue's records.
type holdRecords struct {
	runstate.MergeQueueAdmitter
	entries  []runstate.MergeQueueEntry
	landings map[string]runstate.MergeQueueLanding
}

func (r *holdRecords) Entries(runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error) {
	return r.entries, nil
}

func (r *holdRecords) Generations(runstate.MergeQueueKey, string) ([]runstate.MergeQueueGeneration, error) {
	return nil, nil
}

func (r *holdRecords) Landing(_ runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error) {
	landing, found := r.landings[entryID]
	return landing, found, nil
}

// holdPaths answers the files each head changes, and refuses a head it does
// not know.
type holdPaths struct {
	MergeQueueLander
	paths map[string][]string
}

func (p holdPaths) CandidatePaths(_ context.Context, _, head string) ([]string, error) {
	changed, found := p.paths[head]
	if !found {
		return nil, errors.New("git will not list it")
	}
	return changed, nil
}

func (holdPaths) TargetCommit(context.Context, string) (string, error) { return "target", nil }

// holdScene is a queue on main with its runs and items.
type holdScene struct {
	t       *testing.T
	now     time.Time
	runs    *holdRuns
	records *holdRecords
	paths   map[string][]string
	items   map[string]beads.WorkItem
	latest  map[string]runstate.MergeQueueEntry
}

func newHoldScene(t *testing.T) *holdScene {
	return &holdScene{t: t, now: orderNow, runs: &holdRuns{states: map[string]runstate.State{}}, records: &holdRecords{landings: map[string]runstate.MergeQueueLanding{}},
		paths: map[string][]string{}, items: map[string]beads.WorkItem{}, latest: map[string]runstate.MergeQueueEntry{}}
}

// admit queues an entry for run name, admitted age ago, changing files; an
// entry admitted for a run already queued rejoins it.
func (s *holdScene) admit(name string, age time.Duration, priority int, files ...string) runstate.MergeQueueEntry {
	order := uint64(len(s.records.entries) + 1)
	entry := runstate.MergeQueueEntry{
		EntryID: fmt.Sprintf("mqe-%032x", order), Order: order, TargetBranch: "main", WorkItemID: "item-" + name, WorkItemTitle: "The change " + name,
		RunID: "run-" + name, ApprovedHead: fmt.Sprintf("head-%s-%d", name, order), AdmittedAt: s.now.Add(-age),
	}
	if earlier, found := s.latest[name]; found {
		entry.Supersedes = earlier.EntryID
	}
	if files != nil {
		s.paths[entry.ApprovedHead] = files
	}
	s.records.entries = append(s.records.entries, entry)
	s.latest[name] = entry
	state, found := s.runs.states[entry.RunID]
	if !found {
		state = runstate.State{RunID: entry.RunID, WorkItemID: entry.WorkItemID, BaseCommit: "base-" + name, Status: runstate.StatusSucceeded}
	}
	state.MergeQueue = &runstate.MergeQueueAdmissionRecord{EntryID: entry.EntryID, Order: order, TargetBranch: "main", ApprovedHead: entry.ApprovedHead}
	s.runs.states[entry.RunID] = state
	item := s.items[entry.WorkItemID]
	item.ID, item.Priority = entry.WorkItemID, priority
	s.items[entry.WorkItemID] = item
	return entry
}

// returned queues a change and hands it back for a conflict ago before now.
func (s *holdScene) returned(name string, ago time.Duration, files ...string) runstate.MergeQueueEntry {
	entry := s.admit(name, ago+time.Minute, 2, files...)
	s.handBack(name, ago, true)
	return entry
}

// handBack hands back the run's latest entry ago before now, for a conflict or
// not.
func (s *holdScene) handBack(name string, ago time.Duration, conflict bool) {
	back := &runstate.MergeQueueHandback{At: s.now.Add(-ago)}
	if conflict {
		back.Conflict = &runstate.MergeQueueConflict{TargetBase: "target"}
	}
	s.records.landings[s.latest[name].EntryID] = runstate.MergeQueueLanding{Handback: back}
}

func (s *holdScene) land(name string) {
	s.records.landings[s.latest[name].EntryID] = runstate.MergeQueueLanding{Completion: &runstate.MergeQueueCompletion{}}
}

func (s *holdScene) dependsOn(name, on string) {
	item := s.items["item-"+name]
	item.Dependencies = append(item.Dependencies, beads.Dependency{ID: "item-" + on, Type: beads.BlocksDependency, Status: "open"})
	s.items["item-"+name] = item
}

func (s *holdScene) order() queueOrder {
	var cfg config.Config
	cfg.Product.Specifications, cfg.Product.Designs, cfg.Product.Decisions, cfg.Product.Invariants = "docs/product", "docs/designs", "docs/decisions", "docs/decisions/invariants"
	return queueOrder{
		pipeline: &Pipeline{Config: cfg, Store: s.runs, Tracker: orderTracker{items: s.items}},
		paths:    holdPaths{paths: s.paths}.CandidatePaths, now: s.now, records: s.records,
	}
}

// choose is the queue's choice among the entries still waiting, as a process
// that has just started makes it.
func (s *holdScene) choose(started ...string) (MergeQueueChoice, bool) {
	var waiting []runstate.MergeQueueEntry
	for _, entry := range s.records.entries {
		if landing, found := s.records.landings[entry.EntryID]; (!found || landing.Waiting()) && s.latest[strings.TrimPrefix(entry.RunID, "run-")].EntryID == entry.EntryID {
			waiting = append(waiting, entry)
		}
	}
	under := map[string]bool{}
	for _, id := range started {
		under[id] = true
	}
	return s.order().pickOn(context.Background(), runstate.MergeQueueKey{TargetBranch: "main"}, waiting, under)
}

// holders is the names of the returned changes that hold, in list order, and
// of those that wait, with the one each waits for.
func (s *holdScene) holders() (string, string) {
	choice, _ := s.choose()
	var holding, waits []string
	for _, c := range choice.holds.list {
		name := strings.TrimPrefix(c.run.RunID, "run-")
		switch {
		case c.holding:
			holding = append(holding, name)
		case c.waitsFor != nil:
			waits = append(waits, name+">"+strings.TrimPrefix(c.waitsFor.run.RunID, "run-"))
		}
	}
	return strings.Join(holding, " "), strings.Join(waits, " ")
}

func heldIDs(choice MergeQueueChoice) []string {
	var ids []string
	for _, held := range choice.Held {
		ids = append(ids, held.EntryID)
	}
	return ids
}

func TestAReturnedChangeHoldsItsFilesFromEveryOtherWaitingEntry(t *testing.T) {
	s := newHoldScene(t)
	s.returned("a", 10*time.Minute, "f.go", "g.go")
	aged := s.admit("aged", 5*time.Hour, 2, "f.go")
	other := s.admit("other", time.Hour, 2, "h.go")
	choice, chosen := s.choose()
	if !chosen || choice.Entry.EntryID != other.EntryID {
		t.Fatalf("chose %s (%s), want %s: an entry waiting four hours is held like any other", choice.Entry.EntryID, choice.Rule, other.EntryID)
	}
	if len(choice.Held) != 1 || choice.Held[0].EntryID != aged.EntryID || choice.Held[0].ForRunID != "run-a" || !slices.Equal(choice.Held[0].Files, []string{"f.go"}) || !choice.Held[0].Until.Equal(s.now.Add(2*time.Hour)) {
		t.Fatalf("held = %#v, want %s held for run-a on f.go until two hours from now", choice.Held, aged.EntryID)
	}
	for _, said := range []string{aged.EntryID, "The change a (item-a, run run-a)", "f.go", s.now.Add(2 * time.Hour).Local().Format("15:04 MST")} {
		if !strings.Contains(choice.Why(), said) {
			t.Fatalf("Why() = %q, want it to name %q", choice.Why(), said)
		}
	}
	if order := choice.Order; order[len(order)-1] != aged.EntryID {
		t.Fatalf("order = %v, want the held entry last", order)
	}
	if wait := s.runs.states["run-a"].ConflictWait; wait == nil || wait.HoldingSince == nil || !wait.HoldingSince.Equal(s.now) {
		t.Fatalf("wait = %#v, want the spell of holding recorded as begun now", wait)
	}
	// With nothing else waiting, nothing is chosen, and the choice says why.
	s.land("other")
	if choice, chosen := s.choose(); chosen || choice.Rule != MergeQueueRuleAllHeld || !slices.Contains(choice.Order, aged.EntryID) {
		t.Fatalf("choose() = %s, %t, rule %q; want nothing chosen and the held entry named", choice.Entry.EntryID, chosen, choice.Rule)
	}
	// A candidate already under way is never stopped by a hold.
	if choice, chosen := s.choose(aged.EntryID); !chosen || choice.Entry.EntryID != aged.EntryID {
		t.Fatalf("chose %s, %t; want the entry already under way", choice.Entry.EntryID, chosen)
	}
}

func TestFourKindsOfEntryAreNeverHeld(t *testing.T) {
	s := newHoldScene(t)
	s.returned("a", 10*time.Minute, "f.go")
	dependency := s.admit("dep", time.Hour, 2, "f.go")
	s.dependsOn("a", "via")
	via := s.admit("via", time.Hour, 2, "other.go")
	s.dependsOn("via", "dep")
	urgent := s.admit("urgent", time.Hour, 0, "f.go")
	unread := s.admit("unread", time.Hour, 2)
	plain := s.admit("plain", time.Hour, 2, "f.go")
	choice, _ := s.choose()
	if held := heldIDs(choice); !slices.Equal(held, []string{plain.EntryID}) {
		t.Fatalf("held %v, want only %s: not %s, which the change's item depends on through %s, nor %s, priority 0", held, plain.EntryID, dependency.EntryID, via.EntryID, urgent.EntryID)
	}
	if !slices.Equal(choice.FilesUnread, []string{unread.EntryID}) || !strings.Contains(choice.Why(), "could not be read") {
		t.Fatalf("files unread %v, why %q; want %s named", choice.FilesUnread, choice.Why(), unread.EntryID)
	}
	// A change that rejoined is never held; here it waits for the entry its
	// item depends on, as any entry does.
	rejoined := s.admit("a", 0, 2, "f.go", "resolution.go")
	if choice, _ := s.choose(); slices.Contains(heldIDs(choice), rejoined.EntryID) || !slices.Contains(heldIDs(choice), plain.EntryID) {
		t.Fatalf("held %v, want %s held and the rejoined change never", heldIDs(choice), plain.EntryID)
	}
}

func TestAFileOnlyTheResolutionChangesIsNotHeld(t *testing.T) {
	s := newHoldScene(t)
	s.returned("a", 10*time.Minute, "f.go")
	s.admit("a", 0, 2, "f.go", "resolution.go")
	other := s.admit("other", time.Hour, 2, "resolution.go")
	choice, _ := s.choose()
	if slices.Contains(heldIDs(choice), other.EntryID) {
		t.Fatalf("held %v, want %s, which changes only a file the resolution changed, left alone", heldIDs(choice), other.EntryID)
	}
	// The rejoined change, which holds, takes the next turn.
	if choice.Entry.EntryID != s.latest["a"].EntryID || choice.Rule != MergeQueueRuleReturned {
		t.Fatalf("chose %s by %q, want the rejoined change by its next turn", choice.Entry.EntryID, choice.Rule)
	}
}

func TestTwoReturnedChangesThatShareAFileNeverHoldAtOnce(t *testing.T) {
	s := newHoldScene(t)
	s.returned("a", 20*time.Minute, "f.go")
	s.returned("b", 10*time.Minute, "f.go", "g.go")
	other := s.admit("other", time.Hour, 2, "g.go")
	if holding, waits := s.holders(); holding != "a" || waits != "b>a" {
		t.Fatalf("holding %q, waiting %q; want a holding and b waiting for it", holding, waits)
	}
	if choice, _ := s.choose(); choice.Entry.EntryID != other.EntryID {
		t.Fatalf("chose %s, want %s, whose file nobody holds while b waits", choice.Entry.EntryID, other.EntryID)
	}
	s.admit("a", 0, 2, "f.go")
	s.land("a")
	if holding, waits := s.holders(); holding != "b" || waits != "" {
		t.Fatalf("holding %q, waiting %q; want b holding once a has landed", holding, waits)
	}
	if choice, chosen := s.choose(); chosen {
		t.Fatalf("chose %s, want %s held for b", choice.Entry.EntryID, other.EntryID)
	}
}

func TestThreeReturnedChangesHoldInTheOrderTheyWereHandedBack(t *testing.T) {
	s := newHoldScene(t)
	s.returned("a", 30*time.Minute, "one.go")
	s.returned("b", 20*time.Minute, "one.go", "two.go")
	s.returned("c", 10*time.Minute, "two.go")
	for _, step := range []struct{ holding, waits, lands string }{
		{"a", "b>a c>b", "a"},
		{"b", "c>b", "b"},
		{"c", "", ""},
	} {
		if holding, waits := s.holders(); holding != step.holding || waits != step.waits {
			t.Fatalf("holding %q, waiting %q; want %q holding and %q waiting", holding, waits, step.holding, step.waits)
		}
		if step.lands != "" {
			s.admit(step.lands, 0, 2)
			s.land(step.lands)
		}
	}
}

func TestADependencyPutsAReturnedChangeBehindOneHandedBackLater(t *testing.T) {
	s := newHoldScene(t)
	s.returned("a", 30*time.Minute, "f.go")
	s.returned("b", 20*time.Minute, "f.go")
	s.dependsOn("a", "c")
	if holding, waits := s.holders(); holding != "a" || waits != "b>a" {
		t.Fatalf("holding %q, waiting %q; want a holding while c is not returned", holding, waits)
	}
	// Half an hour later C is handed back: the list is B, C, A.
	s.now = s.now.Add(30 * time.Minute)
	s.returned("c", 0, "f.go")
	if holding, waits := s.holders(); holding != "b" || waits != "c>b a>b" {
		t.Fatalf("holding %q, waiting %q; want b holding and c and a behind it", holding, waits)
	}
	if wait := s.runs.states["run-a"].ConflictWait; wait.HoldingSince != nil || wait.HoldUsed != 30*time.Minute {
		t.Fatalf("a's hold = %#v, want it ended with half an hour used", wait)
	}
	for _, step := range []struct{ lands, holding string }{{"b", "c"}, {"c", "a"}} {
		s.admit(step.lands, 0, 2)
		s.land(step.lands)
		if holding, _ := s.holders(); holding != step.holding {
			t.Fatalf("holding %q once %s landed, want %q", holding, step.lands, step.holding)
		}
	}
	// A holds again with the time it had left.
	choice, _ := s.choose()
	if c, _ := choice.holds.find(s.latest["a"].EntryID); c == nil || c.left != 90*time.Minute {
		t.Fatalf("a = %#v, want it holding with an hour and a half left", c)
	}
}

func TestADependencyCircleAmongReturnedChangesStillMakesOneList(t *testing.T) {
	s := newHoldScene(t)
	s.returned("a", 20*time.Minute, "f.go")
	s.returned("b", 10*time.Minute, "f.go")
	s.dependsOn("a", "b")
	s.dependsOn("b", "a")
	choice, _ := s.choose()
	if len(choice.holds.list) != 2 || choice.holds.list[0].run.RunID != "run-a" {
		t.Fatalf("list = %d changes, want both with a, handed back first, first", len(choice.holds.list))
	}
	if holding, waits := s.holders(); holding != "a" || waits != "b>a" {
		t.Fatalf("holding %q, waiting %q; want a holding", holding, waits)
	}
}

func TestAHoldLastsTwoHoursOfHoldingCountedThroughARestart(t *testing.T) {
	s := newHoldScene(t)
	s.returned("a", 10*time.Minute, "f.go")
	other := s.admit("other", time.Hour, 2, "f.go")
	if _, chosen := s.choose(); chosen {
		t.Fatal("the entry on the held file was chosen")
	}
	// Every choice below is made as a process that has just started would make
	// it, from the records alone.
	began := s.now
	s.now = began.Add(2*time.Hour - time.Second)
	if _, chosen := s.choose(); chosen {
		t.Fatal("the hold ended before its two hours")
	}
	s.now = began.Add(2 * time.Hour)
	if choice, chosen := s.choose(); !chosen || choice.Entry.EntryID != other.EntryID || len(choice.Held) != 0 {
		t.Fatalf("chose %s, %t, held %v; want the hold ended after two hours", choice.Entry.EntryID, chosen, heldIDs(choice))
	}
	if wait := s.runs.states["run-a"].ConflictWait; wait.HoldingSince != nil || wait.HoldUsed != 2*time.Hour {
		t.Fatalf("hold = %#v, want it ended with its two hours used", wait)
	}
	// A new hand-back gives two new hours.
	s.admit("a", 0, 2, "f.go")
	s.handBack("a", 0, true)
	if _, chosen := s.choose(); chosen {
		t.Fatal("a new hand-back for a conflict did not hold the file again")
	}
}

func TestAHoldEndsWhenItsChangeNoLongerWaitsToLand(t *testing.T) {
	for _, end := range []struct {
		name string
		make func(*holdScene)
	}{
		{"it lands", func(s *holdScene) { s.admit("a", 0, 2, "f.go"); s.land("a") }},
		{"its candidate fails", func(s *holdScene) { s.admit("a", 0, 2, "f.go"); s.handBack("a", 0, false) }},
		{"its run ends or is put to the development manager", func(s *holdScene) {
			state := s.runs.states["run-a"]
			state.Status = runstate.StatusFailed
			s.runs.states["run-a"] = state
		}},
	} {
		t.Run(end.name, func(t *testing.T) {
			s := newHoldScene(t)
			s.returned("a", 10*time.Minute, "f.go")
			other := s.admit("other", time.Hour, 2, "f.go")
			if _, chosen := s.choose(); chosen {
				t.Fatal("the entry on the held file was chosen")
			}
			end.make(s)
			if choice, chosen := s.choose(); !chosen || choice.Entry.EntryID != other.EntryID {
				t.Fatalf("chose %s, %t; want %s once the hold ended", choice.Entry.EntryID, chosen, other.EntryID)
			}
		})
	}
}

func TestAChangeWhoseRunIsLiveHoldsAndIsChargedFromTheHandBack(t *testing.T) {
	s := newHoldScene(t)
	s.returned("a", 20*time.Minute, "f.go")
	s.returned("b", 10*time.Minute, "f.go")
	other := s.admit("other", time.Hour, 2, "f.go")
	state := s.runs.states["run-a"]
	state.Status = runstate.StatusRunning
	s.runs.states["run-a"] = state
	if holding, waits := s.holders(); holding != "a" || waits != "b>a" {
		t.Fatalf("holding %q, waiting %q; want a holding while its run is live and b waiting for it", holding, waits)
	}
	choice, chosen := s.choose()
	if chosen || !slices.Equal(heldIDs(choice), []string{other.EntryID}) {
		t.Fatalf("chose %s, held %v; want %s held for a", choice.Entry.EntryID, heldIDs(choice), other.EntryID)
	}
	if c, _ := choice.holds.find(s.latest["a"].EntryID); c.left != 100*time.Minute {
		t.Fatalf("a has %s left, want two hours less the twenty minutes since its hand-back", c.left)
	}
}

// The change ahead loses its hold, its attempt starts, and the change that came
// ahead of it lands while the attempt runs: it holds again at once, live, and
// once its run waits on the queue again the spell is written from the attempt's
// start.
func TestAChangeThatLostItsHoldHoldsAgainWhileItsAttemptRuns(t *testing.T) {
	s := newHoldScene(t)
	s.returned("a", 30*time.Minute, "f.go")
	s.dependsOn("a", "b")
	s.choose()
	s.now = s.now.Add(10 * time.Minute)
	s.returned("b", 0, "f.go")
	if holding, waits := s.holders(); holding != "b" || waits != "a>b" {
		t.Fatalf("holding %q, waiting %q; want b ahead of a, which its item depends on", holding, waits)
	}
	wait := s.runs.states["run-a"].ConflictWait
	if wait.HoldingSince != nil || wait.HoldEndedAt == nil || wait.WaitsToHold == nil || wait.WaitsToHold.EntryID != s.latest["b"].EntryID || !slices.Equal(wait.WaitsToHold.Paths, []string{"f.go"}) {
		t.Fatalf("a's record = %#v, want its spell ended and b named as the change it waits for, on f.go", wait)
	}
	if said := wait.Says(); !strings.Contains(said, "The change b (item-b)") || !strings.Contains(said, "f.go") {
		t.Fatalf("Says() = %q, want b and the shared file named", said)
	}
	// A's attempt starts five minutes later, and b lands while it runs.
	started := s.now.Add(5 * time.Minute)
	state := s.runs.states["run-a"]
	state.Status, state.Reconciliation = runstate.StatusRunning, &runstate.Reconciliation{UsedAt: started, Handback: s.latest["a"].EntryID}
	s.runs.states["run-a"] = state
	s.now = started.Add(20 * time.Minute)
	s.admit("b", 0, 2)
	s.land("b")
	other := s.admit("other", time.Hour, 2, "f.go")
	choice, chosen := s.choose()
	if chosen || !slices.Equal(heldIDs(choice), []string{other.EntryID}) {
		t.Fatalf("chose %s, held %v; want %s held for a while its attempt runs", choice.Entry.EntryID, heldIDs(choice), other.EntryID)
	}
	// Ten minutes held before, and charged since the attempt started.
	if c, _ := choice.holds.find(s.latest["a"].EntryID); c == nil || !c.holding || c.left != 90*time.Minute {
		t.Fatalf("a = %#v, want it holding with an hour and a half left", c)
	}
	// Its run waits on the queue again: the spell is written from the attempt.
	s.admit("a", 0, 2, "f.go")
	state = s.runs.states["run-a"]
	state.Status = runstate.StatusSucceeded
	s.runs.states["run-a"] = state
	s.choose()
	if wait := s.runs.states["run-a"].ConflictWait; wait.HoldingSince == nil || !wait.HoldingSince.Equal(started) || wait.WaitsToHold != nil {
		t.Fatalf("a's record = %#v, want a spell begun when its attempt started", wait)
	}
}

func TestTheAttemptWaitsOnlyForACandidateUnderWayAndAnEntryItsItemDependsOn(t *testing.T) {
	s := newHoldScene(t)
	returned := s.returned("a", 10*time.Minute, "f.go")
	under := s.admit("under", time.Hour, 2, "f.go")
	s.admit("plain", time.Hour, 2, "f.go")
	dependency := s.admit("dep", time.Hour, 2, "f.go")
	s.dependsOn("a", "dep")
	s.records.landings[under.EntryID] = runstate.MergeQueueLanding{Attempts: []runstate.MergeQueuePromotionAttempt{{}}}
	returns := MergeQueueReturns{Pipeline: s.order().pipeline, Queue: s.records, Git: holdPaths{paths: s.paths}}
	hold, err := returns.Hold(context.Background(), returned, s.now)
	if err != nil || !hold.listed || !hold.holding {
		t.Fatalf("Hold() = %#v, %v; want the change holding", hold, err)
	}
	var ahead []string
	for _, entry := range hold.ahead {
		ahead = append(ahead, entry.EntryID)
	}
	if !slices.Equal(ahead, []string{under.EntryID, dependency.EntryID}) {
		t.Fatalf("waits for %v, want %s, under way, and %s, which its item depends on", ahead, under.EntryID, dependency.EntryID)
	}
	// A later change on the same file waits to hold.
	later := s.returned("b", 5*time.Minute, "f.go")
	if hold, err := returns.Hold(context.Background(), later, s.now); err != nil || hold.holding || hold.waitsToHold == nil || hold.waitsToHold.EntryID != returned.EntryID || !slices.Equal(hold.waitsToHold.Paths, []string{"f.go"}) {
		t.Fatalf("Hold() = %#v, %v; want b waiting to hold for a on f.go", hold, err)
	}
}

// An entry a hold keeps back never shares another entry's candidate.
func TestAHeldEntryDoesNotShareACandidate(t *testing.T) {
	s := newHoldScene(t)
	s.returned("a", 10*time.Minute, "f.go")
	first := s.admit("first", 2*time.Hour, 2, "x.go")
	held := s.admit("held", time.Hour, 2, "f.go")
	other := s.admit("other", time.Hour, 2, "y.go")
	o := s.order()
	o.pipeline.Config.Execution.MergeQueueCodeBatch = 4
	o.sizes = func(_ context.Context, base, head string, _ gitworktree.DiffLimits) (gitworktree.BranchChange, error) {
		change := gitworktree.BranchChange{BaseCommit: base, HeadCommit: head}
		change.Changes.Patch = "+"
		return change, nil
	}
	waiting := []runstate.MergeQueueEntry{first, held, other}
	choice, chosen := o.pickOn(context.Background(), runstate.MergeQueueKey{TargetBranch: "main"}, waiting, map[string]bool{})
	if !chosen || choice.Entry.EntryID != first.EntryID {
		t.Fatalf("chose %s, %t; want %s", choice.Entry.EntryID, chosen, first.EntryID)
	}
	var shared []string
	for _, entry := range choice.SharedWith {
		shared = append(shared, entry.EntryID)
	}
	if !slices.Equal(shared, []string{other.EntryID}) {
		t.Fatalf("shared with %v, want only %s and never the held %s", shared, other.EntryID, held.EntryID)
	}
	if reason := notSharedReason(choice, held.EntryID); !strings.Contains(reason, "held for the returned change The change a (item-a, run run-a)") {
		t.Fatalf("the held entry's reason = %q, want the change it is held for named", reason)
	}
}
