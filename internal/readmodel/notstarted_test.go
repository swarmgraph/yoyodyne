package readmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var stallWordsAnywhere = []string{"stall", "no run yet", "nothing is choosing work", "has found nothing it can start", "work not starting"}

// notStartedReading is a machine with every developer slot free, two pieces at
// GitHub's checks, one change landing in the merge queue, and the ready items
// given, read by a watch session that began its latest look when looked says.
func notStartedReading(looked time.Duration, account *runstate.EmptySlots, ready ...beads.WorkItem) (Sources, []beads.WorkItem) {
	atGitHub := func(number int, id string) runstate.State {
		run := placedRun(number, id, runstate.StatusRunning, runstate.PhaseChecking)
		run.CIWait = &runstate.CIWait{Commit: strings.Repeat("a", 40), Branch: "yoyodyne/" + id, Required: []string{"test"}, PushedAt: moment.Add(-40 * time.Minute)}
		return run
	}
	sources := placingSources(map[string][]beads.WorkItem{"open": ready, "in_progress": {
		{ID: "work-one", Title: "The first piece", Status: "in_progress"}, {ID: "work-two", Title: "The second piece", Status: "in_progress"},
	}}, atGitHub(1, "work-one"), atGitHub(2, "work-two"))
	entries, queues := threeEntryQueue(nil)
	queues.entries["main"] = entries[:1]
	sources.MergeQueues = queues
	sources.Capacity = 3
	pulled := moment.Add(-looked)
	sources.WatchPulls = fakePulls{session: "watch-1", at: &pulled}
	log := []runstate.WatchTransition{
		{SessionID: "watch-1", State: runstate.WatchWatching, At: moment.Add(-3 * time.Hour)},
		{SessionID: "watch-1", State: runstate.WatchIdle, At: moment.Add(-30 * time.Minute)},
	}
	if account != nil {
		note := emptySlotNote("watch-1", moment.Add(-30*time.Minute), *account)
		note.State = runstate.WatchIdle
		log = append(log, note)
	}
	sources.Sessions = fakeSessions{transitions: log}
	return sources, ready
}

func readyItem(id string, wait *beads.SchedulingWait) beads.WorkItem {
	return beads.WorkItem{ID: id, Title: "Title of " + id, Status: "open", SchedulingWait: wait}
}

// alarmStalled is what the stall alarm makes of the same records: the items it
// counts, and whether it calls the quiet a stall (watchdog.Checker).
func alarmStalled(sources Sources, ready []beads.WorkItem) (int, bool) {
	sessions, _ := sources.Sessions.List()
	pulled := LatestLook(sessions, sources.WatchPulls)
	count := ReadStartReasons(sessions, pulled, moment).Unexplained(ready)
	return count, ReadSilence(Activity{Since: moment.Add(-2 * time.Hour), WaitingSince: ReadyWaitingSince(sessions, pulled),
		Ready: count, Watched: true, Now: moment}).Stalled
}

// surfacesAgree reads the standing and holds every surface to one answer: the items
// named stalled are in the stall's pile, on the attention line and counted by
// the alarm, and where there are none no surface says stall at all, the page's
// own JSON among them.
func surfacesAgree(t *testing.T, sources Sources, ready []beads.WorkItem, stalled ...string) (Standing, map[string]string) {
	t.Helper()
	standing := ReadStanding(context.Background(), sources)
	said := stallSaid(standing)
	encoded, err := json.Marshal([]any{standing.NoDeveloperSays, standing.FreeSlots, standing.EmptySlots, standing.NotStartable, standing.NotStartableGroups, standing.BlockedGroups})
	if err != nil {
		t.Fatal(err)
	}
	said["the page"] = string(encoded)
	var piled []string
	for _, refused := range standing.NotStartable {
		if refused.Kind == backlog.HeldByStall {
			piled = append(piled, refused.WorkItemID)
		}
	}
	if fmt.Sprint(piled) != fmt.Sprint(append([]string(nil), stalled...)) {
		t.Errorf("stalled items = %v, want %v", piled, stalled)
	}
	if count, alarm := alarmStalled(sources, ready); count != len(stalled) || alarm != (len(stalled) > 0) {
		t.Errorf("the alarm counts %d and stalled is %t, want the %d items the lists name", count, alarm, len(stalled))
	}
	if len(stalled) == 0 {
		for surface, words := range said {
			for _, unwanted := range stallWordsAnywhere {
				if strings.Contains(words, unwanted) {
					t.Errorf("%s says %q:\n%s", surface, unwanted, words)
				}
			}
		}
		return standing, said
	}
	if !strings.Contains(said["needs a human"], "[stall]") || !strings.Contains(said["problems"], "[stalled stall]") {
		t.Errorf("the attention line or the problems do not carry the stall:\n%s\n%s", said["needs a human"], said["problems"])
	}
	if standing.EmptySlots == nil && standing.FreeSlots != nil {
		t.Errorf("the free slots are said as no problem beside a stall: %+v", standing.FreeSlots)
	}
	return standing, said
}

func holds(t *testing.T, name, said string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(said, want) {
			t.Errorf("%s does not say %q:\n%s", name, want, said)
		}
	}
}

// The moment at 17:28 PST on December 27, 2026: the three developer slots free,
// two pieces at GitHub's checks and one landing, and the three ready items each
// waiting because they change the same files as one of those pieces. The hour
// their reason has stood is no problem either: it lasts as long as that work.
func TestReadyItemsBehindWorkUnderWayAreNoStall(t *testing.T) {
	t.Parallel()
	behind := "it changes the same files as work-one, which has not landed"
	var ready []beads.WorkItem
	for _, id := range []string{"item-a", "item-b", "item-c"} {
		ready = append(ready, readyItem(id, waiting(runstate.PassedOverSequencedBehindWork, behind)))
	}
	sources, ready := notStartedReading(time.Minute, &runstate.EmptySlots{Cause: ownership.EmptySlotNothingEligible,
		Reason: "no ready item could be started", Slots: []int{1, 2, 3}, Ready: 3}, ready...)
	standing, said := surfacesAgree(t, sources, ready)
	underWay := "No developer is working right now; 2 pieces are at GitHub's checks and 1 is landing"
	holds(t, "status", said["status"], "Running: "+underWay, "The first piece", "The second piece",
		"3 developer slots are free; 3 ready items wait: it changes the same files as work-one",
		"3 are ready and sequenced behind work in flight")
	holds(t, "the page", said["the page"], underWay, behind)
	if standing.EmptySlots != nil || strings.Contains(said["status"], "problem:") {
		t.Errorf("the wait is said as a problem: %+v\n%s", standing.EmptySlots, said["status"])
	}
	_, rows := placedRows(t, sources)
	if row := rows["item-a"]; row.Detail != DetailSameFiles || row.After == nil || row.After.ID != "work-one" {
		t.Errorf("the work items view says %+v, want item-a after work-one", row)
	}
}

// At the limit on open pull requests the scheduler keeps no reason on any item,
// and its account of the slots is the reason: the limit, the count, and that
// the harness moves it.
func TestTheLimitOnOpenPullRequestsIsNamedAsTheReason(t *testing.T) {
	t.Parallel()
	limit := runstate.WaitingPullRequests{Limit: 2, Waiting: []runstate.WaitingPullRequest{
		{Number: 41, WorkItemID: "item-one", Title: "One"}, {Number: 42, WorkItemID: "item-two", Title: "Two"}}}.Says()
	sources, ready := notStartedReading(time.Minute, &runstate.EmptySlots{Cause: ownership.EmptySlotRule, Reason: limit, ReadyUnread: true},
		readyItem("item-a", nil), readyItem("item-b", nil))
	standing, said := surfacesAgree(t, sources, ready)
	for _, surface := range []string{"status", "not startable", "not startable groups", "the page"} {
		holds(t, surface, said[surface], "2 pull requests are waiting", "the limit is 2")
	}
	for _, group := range standing.NotStartableGroups {
		if group.Mover != MoverHarness || group.Count != 2 {
			t.Errorf("group = %+v, want both items the harness's to move", group)
		}
	}
	_, rows := placedRows(t, sources)
	if row := rows["item-a"]; !strings.Contains(row.Says, "the limit is 2") || row.Mover != "The harness" {
		t.Errorf("the work items view says %+v, want the limit and the harness", row)
	}
}

// A reason of a kind this build has never seen is passed on in the scheduler's
// words, with nobody guessed as its mover.
func TestAReasonOfAnUnknownKindIsPassedOnAndIsNoStall(t *testing.T) {
	t.Parallel()
	sources, ready := notStartedReading(time.Minute, nil, readyItem("item-a", waiting("a kind from a later build", "the moon is in the wrong phase")))
	standing, said := surfacesAgree(t, sources, ready)
	for _, surface := range []string{"status", "not startable", "not startable groups", "the page"} {
		holds(t, surface, said[surface], "the moon is in the wrong phase")
	}
	if group := standing.NotStartableGroups[0]; group.Mover != "" || strings.Contains(group.Says(), "whose") {
		t.Errorf("group says %q, want no mover named", group.Says())
	}
}

// A free slot, an item that could start and no reason on record is a stall,
// named over that item and not over the one beside it that has a reason.
func TestAReadyItemWithNoReasonBesideAFreeSlotIsStillAStall(t *testing.T) {
	t.Parallel()
	account := runstate.EmptySlots{Cause: ownership.EmptySlotNotKnown, Reason: "the scheduler could not name why", Slots: []int{1}, Ready: 1}
	sources, ready := notStartedReading(time.Minute, &account, readyItem("item-a", nil),
		readyItem("item-b", waiting(runstate.PassedOverSequencedBehindWork, "it changes the same files as work-one")))
	standing, said := surfacesAgree(t, sources, ready, "item-a")
	holds(t, "status", said["status"], "1 is ready and nothing is choosing work", "problem: developer slot 1 left empty")
	if standing.EmptySlots == nil {
		t.Error("the empty slot is not said as a problem beside an item with no reason")
	}
	// The same where the session's own line reads as choosing work.
	log, _ := sources.Sessions.List()
	log[1].State, log[2].State = runstate.WatchWatching, runstate.WatchWatching
	sources.Sessions = fakeSessions{transitions: log}
	surfacesAgree(t, sources, ready, "item-a")
}

// slotlessRuns is outlinedRuns that also says which runs in flight the
// scheduler counts as holding no developer slot.
type slotlessRuns struct {
	*outlinedRuns
	slotless string
}

func (f slotlessRuns) HoldsDeveloperSlotNow(state runstate.State, _ time.Time) bool {
	return state.HoldsDeveloperSlot() && state.RunID != f.slotless
}

// A run in flight that holds no developer slot does not make the slots full: a
// document being landed, or a run whose worker is gone, beside a slot that is
// free leaves an item with no reason a stall and the empty slot a problem.
func TestARunHoldingNoSlotIsNoReasonAReadyItemHasNotStarted(t *testing.T) {
	t.Parallel()
	developing := placedRun(1, "work-one", runstate.StatusRunning, runstate.PhaseDeveloping)
	other := placedRun(2, "work-two", runstate.StatusRunning, runstate.PhaseDeveloping)
	landing := other
	landing.Document = &runstate.DocumentPublication{}
	notKnown := &runstate.EmptySlots{Cause: ownership.EmptySlotNotKnown, Reason: "the scheduler could not name why", Slots: []int{2}, Ready: 1}
	for name, test := range map[string]struct {
		second   runstate.State
		slotless string
		account  *runstate.EmptySlots
	}{
		"a document landing":                    {second: landing, account: notKnown},
		"a document landing, nothing reported":  {second: landing},
		"a run whose slot is freed":             {second: other, slotless: other.RunID, account: notKnown},
		"a run with its slot freed, unreported": {second: other, slotless: other.RunID},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sources, ready := notStartedReading(time.Minute, test.account, readyItem("item-a", nil))
			// The latest look began too long ago to have left a reason.
			if test.account == nil {
				pulled := moment.Add(-11 * time.Minute)
				sources.WatchPulls = fakePulls{session: "watch-1", at: &pulled}
			}
			runs := sources.Runs.(*outlinedRuns)
			runs.incomplete = []runstate.State{developing, test.second}
			runs.recorded = runs.incomplete
			sources.Runs, sources.Capacity = slotlessRuns{runs, test.slotless}, 2
			standing, said := surfacesAgree(t, sources, ready, "item-a")
			for surface, words := range said {
				if strings.Contains(words, "every developer slot is taken") {
					t.Errorf("%s says the slots are full beside a free one:\n%s", surface, words)
				}
			}
			if standing.FreeSlots != nil || (test.account != nil && standing.EmptySlots == nil) {
				t.Errorf("free slots = %+v, empty slots = %+v; want the problem kept", standing.FreeSlots, standing.EmptySlots)
			}
			// With both slots held, that is the reason, and it is no stall.
			runs.incomplete = []runstate.State{developing, other}
			sources.Runs = slotlessRuns{outlinedRuns: runs}
			if full := ReadStanding(context.Background(), sources); full.WaitingForSlot == nil || full.FreeSlots != nil {
				t.Errorf("with every slot held, waiting for a slot = %+v and free slots = %+v", full.WaitingForSlot, full.FreeSlots)
			}
		})
	}
}

// Before the item and the slot have stood ten minutes the item is ready, with
// nothing said against it.
func TestAReadyItemWithNoReasonIsNotAStallBeforeTenMinutes(t *testing.T) {
	t.Parallel()
	sources, _ := notStartedReading(time.Minute, nil, readyItem("item-a", nil))
	standing := ReadStanding(context.Background(), sources)
	if len(standing.NotStartable) != 0 || standing.Startable != 1 || standing.StartableItems[0].WorkItemID != "item-a" {
		t.Errorf("not startable = %+v, startable = %+v; want the item ready", standing.NotStartable, standing.StartableItems)
	}
	if strings.Contains(standing.Render(), "stall") {
		t.Errorf("status says a stall:\n%s", standing.Render())
	}
}

// A slot a run let go of less than ten minutes ago has not stood long enough to
// be a stall, and one let go of longer ago has. The runs come from a real store,
// whose index chooses the ones the reading asks for.
func TestAStallIsCountedFromWhenARunLastHeldTheSlot(t *testing.T) {
	t.Parallel()
	for ago, want := range map[time.Duration]bool{5 * time.Minute: false, 11 * time.Minute: true} {
		store, err := runstate.NewStore(t.TempDir(), "yoyodyne")
		if err != nil {
			t.Fatal(err)
		}
		ended := moment.Add(-ago)
		run := placedRun(1, "work-done", runstate.StatusFailed, runstate.PhaseDeveloping)
		run.SchemaVersion, run.ProductID, run.RepositoryID = runstate.StateSchemaVersion, "yoyodyne", "yoyodyne"
		run.Backend, run.BaseCommit = domain.BackendClaudeCode, strings.Repeat("a", 40)
		run.StartedAt, run.UpdatedAt, run.CompletedAt = ended.Add(-time.Hour), ended, &ended
		if err := store.Create(run); err != nil {
			t.Fatal(err)
		}
		reasons := StartReasons{waiting: moment.Add(-2 * time.Hour)}
		if stood := reasons.stood(Sources{Runs: store}, moment); stood != want {
			t.Errorf("a slot let go of %s ago has stood = %t, want %t", ago, stood, want)
		}
	}
}

// What a scheduler said before it hung is not why nothing starts now: once its
// latest look began over ten minutes ago, every surface calls a stall over an
// item with a reason kept on it.
func TestAReasonFromASchedulerThatHasStoppedLookingIsAStall(t *testing.T) {
	t.Parallel()
	for _, state := range []runstate.WatchState{runstate.WatchIdle, runstate.WatchWatching} {
		sources, ready := notStartedReading(11*time.Minute, nil, readyItem("item-a", waiting(runstate.PassedOverSequencedBehindWork, "it changes the same files as work-one")))
		log, _ := sources.Sessions.List()
		log[1].State = state
		sources.Sessions = fakeSessions{transitions: log}
		_, said := surfacesAgree(t, sources, ready, "item-a")
		holds(t, "status", said["status"], "began its latest look for work at "+localMoment(moment.Add(-11*time.Minute))+" and has not begun another")
	}
}

// A change GitHub has answered about and nothing has taken up is said as that,
// with when, and counted apart from those still at GitHub's checks.
func TestAChangeGitHubHasAnsweredAboutIsNotSaidAsAtItsChecks(t *testing.T) {
	t.Parallel()
	sources, _ := notStartedReading(time.Minute, nil)
	runs := sources.Runs.(*outlinedRuns)
	answered := moment.Add(-5 * time.Minute)
	runs.incomplete[0].CIWait.Decided = &runstate.CIWaitDecision{At: answered, Passed: true, Says: "every required check passed on the commit pushed"}
	standing := ReadStanding(context.Background(), sources)
	holds(t, "status", standing.Render(),
		"No developer is working right now; 1 piece is at GitHub's checks, 1 is answered by GitHub's checks and next for the harness to take up and 1 is landing",
		"GitHub's checks have answered: every required check passed on the commit pushed; nothing has taken the change up yet, and the harness moves it next; since "+localMoment(answered))
	for _, run := range standing.PausedRuns {
		if run.CIDecided != "" && strings.Contains(run.Waiting, "waiting on GitHub's checks") {
			t.Errorf("the page's wait says %q", run.Waiting)
		}
	}
}

func TestHoursAndMinutesLeavesOutAZeroPart(t *testing.T) {
	t.Parallel()
	for elapsed, want := range map[time.Duration]string{
		2 * time.Hour:                   "2 hours",
		time.Hour:                       "1 hour",
		30 * time.Minute:                "30 minutes",
		2*time.Hour + 14*time.Minute:    "2 hours 14 minutes",
		time.Hour + time.Minute:         "1 hour 1 minute",
		59*time.Minute + 50*time.Second: "1 hour",
		10 * time.Second:                "less than a minute",
	} {
		if said := hoursAndMinutes(elapsed); said != want {
			t.Errorf("hoursAndMinutes(%s) = %q, want %q", elapsed, said, want)
		}
	}
	for limit, want := range map[time.Duration]string{2 * time.Hour: "past the limit of 2 hours", 45 * time.Minute: "past the limit of 45 minutes", 90 * time.Minute: "past the limit of 1 hour 30 minutes"} {
		factory := FactoryStall{Since: moment.Add(-3 * time.Hour), At: moment, Limit: limit}.Says()
		holds(t, "the factory stall", factory, want, "for 3 hours,")
		holds(t, "the parked epic stall", EpicParkedStall{IdleSince: moment, Limit: limit}.Says(), want)
	}
}
