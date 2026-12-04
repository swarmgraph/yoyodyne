package readmodel

import (
	"encoding/json"
	"os"
	"path/filepath"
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

// The saved dashboard sample that carries a sentence from each swept file
// (internal/dashboard's TestTheMomentsSampleCarriesASentenceFromEverySweptFile)
// carries the hold of a refused carry out as the hold code writes it, so the
// sample cannot keep a moment the code no longer writes. The sample is said in
// the operator's zone, Pacific time, so this test reads it in that zone; it is
// not parallel, so no parallel test reads the zone while it is changed.
func TestTheMomentsSampleSaysARefusedCarryOutAsTheHoldsWriteIt(t *testing.T) {
	zone, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Skipf("the samples' zone cannot be loaded: %v", err)
	}
	was := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = was })

	body, err := os.ReadFile(filepath.Join("..", "dashboard", "testdata", "fixtures", "standing-moments.json"))
	if err != nil {
		t.Fatal(err)
	}
	var sample struct {
		NotStartable []Refused `json:"not_startable"`
	}
	if err := json.Unmarshal(body, &sample); err != nil {
		t.Fatal(err)
	}
	refused := runstate.TriageCarryOut{RunID: "run-5035c832b1e04d7fa9c3e2b8d1f06a11", Decision: "rerun", Gate: "the hold on new work",
		Refusal: "intake is held by the operator", RefusedAt: time.Date(2026, 12, 3, 21, 40, 0, 0, time.UTC),
		Clears: "the operator releasing the hold on new work with `yoyo intake release`"}
	want := heldFor(refused.RunID, "run run-5035c832 stopped on it and its change is preserved, so a fresh run would start over on top of work that is still there",
		decidedStanding{refused: &refused}, time.Date(2026, 12, 3, 20, 15, 0, 0, time.UTC))
	if len(sample.NotStartable) != 1 || sample.NotStartable[0].Reason != want.Reason || sample.NotStartable[0].RunID != want.RunID {
		t.Fatalf("standing-moments holds %+v, want the one held item the hold code writes: %q", sample.NotStartable, want.Reason)
	}
}
