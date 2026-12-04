package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Every sentence below says its moment as localMoment does, in the reader's
// zone with the zone named, and never as a UTC stamp. The moment is chosen so
// its UTC stamp and its local reading differ in every zone but UTC itself.
func TestSentencesSayTheirMomentsInTheLocalZone(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 3, 22, 5, 0, 0, time.UTC)
	stamp := at.Format(time.RFC3339)
	local := localMoment(at)

	sentences := map[string]string{
		"a recurring task failing before its first turn": FailingTask{Task: "lpm-sweep", Failures: 3, FirstAt: at, Problem: "refused"}.Says(),
		"a claim whose run is gone":                      whatBecameOfIt(runstate.State{RunID: "run-aaaaaaaa"}, at),
		"a carry out refused":                            refusedCarryOut(runstate.TriageCarryOut{Decision: "rerun", Gate: "the hold on new work", Refusal: "held", RefusedAt: at, Clears: "releasing the hold"}),
		"a program manager blocked on a human":           LaneHumanBlock{Agent: "factory-flow", Entry: ProgramManagerHumanBlock{Item: "yoyodyne-1", What: "a login", Since: at}}.Says(),
		"the last word of a live watch session":          LastWord([]runstate.WatchTransition{{SessionID: "watch-one", State: runstate.WatchWatching, At: at}}),
		"the last word of a stopped watch session":       LastWord([]runstate.WatchTransition{{SessionID: "watch-one", State: runstate.WatchStopped, At: at}}),
		"a pass that left no trace":                      UntracedPass{Task: "pm-pass", StartedAt: at, Findings: 2}.Says(),
		"the tracker not answering listings":             runstate.TrackerListings{FailingSince: at, Failures: 2, LatestAt: at, Latest: "timed out"}.Says(),
		"a target branch that will not catch up":         runstate.DivergedTarget{TargetBranch: "main", Held: "held", Refusals: 2, Since: at}.Says(),
	}
	for name, said := range sentences {
		if !strings.Contains(said, local) {
			t.Errorf("%s says %q, want the moment as %q", name, said, local)
		}
		if strings.Contains(said, stamp) {
			t.Errorf("%s says %q, which carries the UTC stamp %q", name, said, stamp)
		}
	}

	wait := DispatchWait{DispatchWait: runstate.DispatchWait{WorkItemID: "yoyodyne-1", Attempt: 2, DelaySeconds: 60, At: at}}
	if want := at.Add(time.Minute).Local().Format("15:04:05 MST"); !strings.Contains(wait.Says(), "asks again at "+want) {
		t.Errorf("a dispatch wait says %q, want its retry at %q", wait.Says(), want)
	}
}
