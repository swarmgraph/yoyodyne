package runstate

import (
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
