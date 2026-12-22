package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// stallWords is what a list says only of a stall whose cause is the harness's.
var stallWords = []string{"nothing is choosing work: the watch session", "is a stall rather than a rest", "has found nothing it can start",
	"[stalled]", "[stall]", "[stalled stall]", "Work not starting", "the harness's"}

// Free developer slots over a ready member, each way the one judgment
// (Epics.starts) can settle them: the member refused by its epic's budget, by
// the operator's pause, or parked; nothing in the epic ready; and a member
// nothing refuses beside an idle session, which is the one real stall. Each
// case reads every list of the standing and the running section in status.
func TestFreeSlotsOverAMemberALimitHoldsAreSaidWithTheLimitOnEveryList(t *testing.T) {
	t.Parallel()

	const budgetWhy = "spent $0.05 of its limit of $0.01 in provider reported cost"
	for name, test := range map[string]struct {
		given    func(*stateBench)
		want     map[string][]string
		unwanted []string
	}{
		"out of budget": {
			given: func(b *stateBench) { b.budget = budgetWhy },
			want: map[string][]string{
				"not startable": {stateTwo + " [epic-budget]: held by the budget you set on " + stateEpic + ", which refuses its start: " + budgetWhy +
					"; `yoyo epic budget " + stateEpic + " <dollars>` raises it", stateOther + " [outside-epics]: held by epic mode: " + heldInEpics},
				"not startable groups": {"[epic-budget] 1 is ready in an epic you named and held by the budget you set on it — next: nothing: this is not a stall",
					"[outside-epics] 1 is ready and held by epic mode: " + heldInEpics},
				"summary": {"held by the budget you set on it", stateTwo},
				"status": {"2 developer slots are free because " + heldInEpics + ". This is not a stall; the members wait on:",
					"(" + stateTwo + "): is ready, and the budget you set on its epic refuses its start: " + budgetWhy},
			},
			unwanted: stallWords,
		},
		"the operator's pause": {
			given: func(b *stateBench) {
				b.sources.OperatorHolds = fakeOperatorHolds{held: true, hold: runstate.OperatorHold{SchemaVersion: runstate.OperatorHoldSchemaVersion, HeldAt: moment.Add(-2 * time.Hour)}}
			},
			want: map[string][]string{
				"not startable": {stateTwo + " [stalled]: all harness activity is held by the operator; `yoyo resume` lifts it",
					stateOther + " [outside-epics]: held by epic mode: " + outsideNamedEpics},
				"not startable groups": {"1 is ready and nothing is choosing work: all harness activity is held by the operator — next: `yoyo resume` lifts it; whose: the operator's",
					"[outside-epics] 1 is ready and held by epic mode: " + outsideNamedEpics},
				"needs a human": {"[hold] all harness activity is held"},
				"problems":      {"[blocked hold] all harness activity is held"},
				"blocked list":  {"[yours] blocked:hold:operator"},
				"summary":       {"all harness activity is held by the operator", stateTwo},
				"status": {"2 developer slots are free because " + heldInEpics + ". This is not a stall; the members wait on:",
					"(" + stateTwo + " (P0: Title " + stateTwo + ")) is ready, and nothing starts: all harness activity is held by the operator"},
			},
			unwanted: []string{"is a stall rather than a rest", "has found nothing it can start", "the harness's", "Work not starting",
				"nothing starts: are ready"},
		},
		"parked": {
			given: func(b *stateBench) {
				b.ready = []string{stateOther}
				b.set(stateTwo, func(item *beads.WorkItem) { item.Parking = "later" })
			},
			want: map[string][]string{
				"not startable":        {stateTwo + " [parked]: parked", stateOther + " [outside-epics]: held by epic mode: " + nothingInEpicsReady},
				"not startable groups": {"[parked] 1 is parked by the Lead Product Manager"},
				"summary":              {"1 is parked by the Lead Product Manager", stateTwo},
				"status": {"2 developer slots are free because " + nothingInEpicsReady + ". This is not a problem; the members wait on:",
					"(" + stateTwo + " (P0: Title " + stateTwo + ")) is parked: decide what becomes of it"},
			},
			unwanted: stallWords,
		},
		"nothing ready": {
			given: func(b *stateBench) {
				b.ready = []string{stateOther}
				b.set(stateTwo, func(item *beads.WorkItem) {
					item.Dependencies = []beads.Dependency{{ID: stateOne, Type: beads.BlocksDependency}}
				})
			},
			want: map[string][]string{
				"not startable":        {stateOther + " [outside-epics]: held by epic mode: " + nothingInEpicsReady},
				"not startable groups": {"[outside-epics] 1 is ready and held by epic mode: " + nothingInEpicsReady},
				"status":               {"2 developer slots are free because " + nothingInEpicsReady + ". This is not a problem; the members wait on:"},
			},
			unwanted: stallWords,
		},
		"a real stall": {
			given: func(*stateBench) {},
			want: map[string][]string{
				"not startable": {stateTwo + " [stalled]: the watch session watch-1 has found nothing it can start",
					stateOther + " [outside-epics]: held by epic mode: " + outsideNamedEpics},
				"not startable groups": {"[stalled] 1 is ready and nothing is choosing work: the watch session watch-1 has found nothing it can start",
					"[outside-epics] 1 is ready and held by epic mode: " + outsideNamedEpics},
				"needs a human": {"[stall] "},
				"problems":      {"[stalled stall] "},
				"summary":       {"Work not starting", stateTwo},
				"status":        {"is a stall rather than a rest"},
			},
			unwanted: []string{"held by a limit you set", "[epic-budget]", "2 are ready and nothing is choosing work", "This is not a stall"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newStateBench(t)
			b.status(stateOne, "in_progress")
			b.inFlight = []runstate.State{{RunID: "run-ci", WorkItemID: stateOne, Status: runstate.StatusRunning, StartedAt: hours(1), UpdatedAt: hours(2),
				CIWait: &runstate.CIWait{Commit: "afee2181", Branch: "yoyodyne/ep-1", PushedAt: hours(2), Required: []string{"test"}}}}
			b.ready = []string{stateOther, stateTwo}
			b.sources.Sessions = fakeSessions{transitions: []runstate.WatchTransition{
				{SessionID: "watch-1", State: runstate.WatchWatching, At: moment.Add(-time.Hour)},
				{SessionID: "watch-1", State: runstate.WatchIdle, At: moment.Add(-30 * time.Minute)},
			}}
			test.given(b)
			said := stallSaid(b.standing())
			for list, wants := range test.want {
				for _, want := range wants {
					if !strings.Contains(said[list], want) {
						t.Errorf("%s does not say %q:\n%s", list, want, said[list])
					}
				}
			}
			for list, words := range said {
				for _, unwanted := range test.unwanted {
					if strings.Contains(words, unwanted) {
						t.Errorf("%s says %q:\n%s", list, unwanted, words)
					}
				}
			}
		})
	}
}

// The judgment the running section is made by: an account of empty slots
// over a member its epic's budget refuses is dropped, and the member is named
// with its budget; a member another epic may start keeps the account, counting
// only that member.
func TestAnEmptySlotsAccountOverAMemberItsBudgetRefusesIsSaidAsTheBudget(t *testing.T) {
	t.Parallel()

	held := OpenEpic{WorkItemID: "yoyodyne-ihd7", Ready: 1, readyMembers: []string{"yoyodyne-iv8p"},
		EpicStanding: EpicStanding{State: EpicOutOfBudget, HeldByBudget: &EpicBudgetHold{Why: "spent $3.20 of its limit of $0.01", Members: []string{"yoyodyne-iv8p"}}}}
	standing := Standing{ObservedAt: moment, EmptySlots: outsideEpicsAccount(), Epics: epicModeWith(held)}
	standing.settleEmptySlotsForEpics(2, false)
	if standing.EmptySlots != nil || standing.EmptySlotsForEpics == nil || standing.EmptySlotsForEpics.Held != 1 {
		t.Fatalf("standing = %+v, %+v; want the account dropped and the held member said", standing.EmptySlots, standing.EmptySlotsForEpics)
	}
	rendered := standing.renderRunning()
	for _, want := range []string{
		"2 developer slots are free because " + heldInEpics + ". This is not a stall; the members wait on:\n",
		"    in yoyodyne-ihd7, yoyodyne-iv8p: is ready, and the budget you set on its epic refuses its start: spent $3.20 of its limit of $0.01; `yoyo epic budget yoyodyne-ihd7 <dollars>` raises it\n",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("renderRunning() = %q, want it to contain %q", rendered, want)
		}
	}
	if strings.Contains(rendered, "problem") || strings.Contains(rendered, "no member is ready") {
		t.Fatalf("renderRunning() = %q, want no problem and no claim that nothing is ready", rendered)
	}

	free := OpenEpic{WorkItemID: "yoyodyne-ifd.429", Ready: 1, readyMembers: []string{"yoyodyne-ifd.429.1"}}
	beside := Standing{ObservedAt: moment, EmptySlots: outsideEpicsAccount(), Epics: epicModeWith(held, free)}
	beside.settleEmptySlotsForEpics(2, false)
	if beside.EmptySlots == nil || beside.EmptySlots.Ready != 1 || beside.EmptySlotsForEpics != nil {
		t.Fatalf("standing = %+v, %+v; want the account kept over the 1 member that may start", beside.EmptySlots, beside.EmptySlotsForEpics)
	}

	// The pause holds every ready member, named or only counted.
	paused := Standing{ObservedAt: moment, EmptySlots: outsideEpicsAccount(), Epics: epicModeWith(OpenEpic{WorkItemID: "yoyodyne-ifd.429", Ready: 2})}
	paused.settleEmptySlotsForEpics(2, true)
	if paused.EmptySlots != nil || paused.EmptySlotsForEpics == nil || paused.EmptySlotsForEpics.Held != 2 {
		t.Fatalf("standing = %+v, %+v; want both members said as held by the pause", paused.EmptySlots, paused.EmptySlotsForEpics)
	}
	if rendered := paused.renderRunning(); !strings.Contains(rendered, "    in yoyodyne-ifd.429, 2 members are ready, and "+pauseHeld+"\n") {
		t.Fatalf("renderRunning() = %q", rendered)
	}
}

// The epic records which ready members its budget refuses, whatever its state,
// so the judgment can name them.
func TestAnEpicRecordsTheReadyMembersItsBudgetRefuses(t *testing.T) {
	t.Parallel()

	b := newStateBench(t)
	b.ready = []string{stateOne, stateTwo}
	b.budget = "spent $1 of its limit of $0.01"
	epics := b.read()
	if len(epics.Open) != 1 {
		t.Fatalf("Open = %+v", epics.Open)
	}
	hold := epics.Open[0].HeldByBudget
	if hold == nil || hold.Why != b.budget || len(hold.Members) != 2 || hold.Members[0] != stateOne || hold.Members[1] != stateTwo {
		t.Fatalf("HeldByBudget = %+v, want both ready members with the budget's reason", hold)
	}
	if starts, read := epics.starts(false); !read || starts.startable != 0 || len(starts.held) != 2 {
		t.Fatalf("starts() = %+v, %v; want nothing startable and both held", starts, read)
	}
	unbudgeted := newStateBench(t)
	unbudgeted.ready = []string{stateOne}
	if hold := unbudgeted.read().Open[0].HeldByBudget; hold != nil {
		t.Fatalf("HeldByBudget = %+v, want none where the budget refuses nothing", hold)
	}
}
