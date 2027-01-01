package runstate

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

func TestARunKeepsItsLastTenStopsAndEveryOneOwed(t *testing.T) {
	t.Parallel()

	owed := execution.ProcessStop{At: time.Now(), Whose: "developer", Limit: 1333, Ended: execution.EndedNotTold}
	went := execution.ProcessStop{At: time.Now(), Whose: "developer", Limit: 1333}
	stops := WithProcessStop(nil, owed)
	for range 14 {
		stops = WithProcessStop(stops, went)
	}
	if len(stops) != MaxProcessStops || stops[0].Number != 1 || stops[1].Number != 7 || stops[9].Number != 15 {
		t.Fatalf("stops = %+v, want the one owed and the last nine", stops)
	}
	if problems := validateProcessStops(stops); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	state := State{ProcessStops: stops}
	if stop := state.ProcessStopOwed(); stop == nil || stop.Number != 1 {
		t.Fatalf("owed = %+v, want the first", stop)
	}
	for _, not := range []execution.ProcessStop{went, {Whose: "reviewer", Ended: execution.EndedThirdTime}, {Whose: execution.StoppedCheck, Ended: execution.EndedWithIt}} {
		if (State{ProcessStops: []execution.ProcessStop{not}}).ProcessStopOwed() != nil {
			t.Errorf("%+v is owed to the developer", not)
		}
	}
}

// A developer's stop is one they have still to be told of until it is marked,
// and a full list loses a told one before it loses that.
func TestAStopIsToldOnceAndKeptUntilItIs(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 31, 14, 2, 0, 0, time.UTC)
	stops := WithProcessStop(nil, execution.ProcessStop{At: at, Whose: "developer", Limit: 1333})
	stops = WithProcessStop(stops, execution.ProcessStop{At: at, Whose: "developer", Limit: 1333})
	stops = WithProcessStop(stops, execution.ProcessStop{At: at, Whose: "reviewer", Limit: 1333})
	if untold := (State{ProcessStops: stops}).UntoldStops(); len(untold) != 2 {
		t.Fatalf("untold = %+v, want the developer's two and not the reviewer's", untold)
	}
	marked, changed := ProcessStopsTold{Numbers: []int{2}, At: at}.Mark(stops)
	if !changed || marked[1].ToTell || marked[1].ToldAt == nil || !marked[1].ToldAt.Equal(at) || !stops[1].ToTell {
		t.Fatalf("marked = %+v, from %+v", marked, stops)
	}
	if _, again := (ProcessStopsTold{Numbers: []int{2}, At: at.Add(time.Hour)}).Mark(marked); again {
		t.Fatal("a stop already told was marked again")
	}
	if back, changed := (ProcessStopsTold{Numbers: []int{2}}).Mark(marked); !changed || !back[1].ToTell || back[1].ToldAt != nil {
		t.Fatalf("put back = %+v", back)
	}
	for range MaxProcessStops {
		marked = WithProcessStop(marked, execution.ProcessStop{At: at, Whose: execution.StoppedCheck, Limit: 1333, Ended: execution.EndedWithIt})
	}
	if len(marked) != MaxProcessStops || marked[0].Number != 1 || !marked[0].ToTell || marked[1].Number != 5 {
		t.Fatalf("kept = %+v, want the untold one and the last nine", marked)
	}
}

// An entry written before it was kept whether the developer was told has no
// mark, and is taken as told.
func TestAnEntryWithNoMarkIsTakenAsTold(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "run.json")
	write := func(record string) {
		if err := os.WriteFile(path, []byte(record), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"process_stops":[{"number":1,"at":"2026-12-28T20:00:00Z","whose":"developer","run_held":9,"limit":5,"user_total":9}]}`)
	if stop, err := UntoldStopIn(path); stop != nil || err != nil {
		t.Fatalf("stop = %+v, %v, want none", stop, err)
	}
	write(`{"a_field_of_a_newer_build":1,"process_stops":[{"number":1,"whose":"developer"},{"number":2,"whose":"developer","to_tell":true},{"number":3,"whose":"developer","to_tell":true}]}`)
	if stop, err := UntoldStopIn(path); err != nil || stop == nil || stop.Number != 2 {
		t.Fatalf("stop = %+v, %v, want the oldest untold", stop, err)
	}
}
