package runstate

import (
	"io/fs"
	"strings"
	"testing"
	"time"
)

// When a week's header landing is made again follows from its runs alone: at
// once where fewer than three started that day, the next day after the third,
// and never past the week's end, after one lands, or after a failed check.
func TestWhenAWeeksHeaderLandingIsMadeAgain(t *testing.T) {
	t.Parallel()

	zone := time.FixedZone("PST", -8*3600)
	week := time.Date(2026, 12, 28, 0, 0, 0, 0, zone)
	handedBack := func(try int, started time.Time) State {
		landing := HeaderLanding{Week: week, Try: try}
		ended := started.Add(time.Hour)
		return State{RunID: landing.RunID(), Headers: &landing, Status: StatusFailed, StartedAt: started.UTC(), CompletedAt: &ended,
			ReplayConflict: &ReplayConflict{TargetBranch: "main", TargetCommit: strings.Repeat("a", 40), Paths: []string{"docs/designs/queue.md"}}}
	}
	evening := time.Date(2026, 12, 29, 18, 0, 0, 0, zone)
	one := handedBack(0, evening)
	three := []State{one, handedBack(1, evening.Add(time.Hour)), handedBack(2, evening.Add(2*time.Hour))}
	landed := handedBack(0, evening)
	landed.Status, landed.ReplayConflict, landed.Integration = StatusSucceeded, nil, &Integration{}
	failed := handedBack(0, evening)
	failed.ReplayConflict, failed.CheckFailure = nil, &CheckFailure{Command: "make doccheck", ExitCode: 1}
	for name, each := range map[string]struct {
		tries []State
		at    time.Time
	}{
		"none made":          {nil, time.Time{}},
		"one handed back":    {[]State{one}, evening.Add(time.Hour)},
		"three in a day":     {three, time.Date(2026, 12, 30, 0, 0, 0, 0, zone)},
		"after midnight":     {[]State{handedBack(0, evening), handedBack(1, evening), handedBack(2, evening.Add(5*time.Hour+30*time.Minute))}, time.Date(2026, 12, 30, 0, 30, 0, 0, zone)},
		"the week has ended": {[]State{handedBack(0, time.Date(2027, 1, 3, 23, 30, 0, 0, zone))}, time.Time{}},
		"one landed":         {[]State{landed}, time.Time{}},
		"a check failed":     {[]State{failed}, time.Time{}},
	} {
		at, due := HeaderWeek{Week: week, Tries: each.tries}.NextTry()
		if due != !each.at.IsZero() || due && !at.Equal(each.at) {
			t.Errorf("%s: next try = %v, %v; want %v", name, at, due, each.at)
		}
	}

	read := func(tries ...State) func(string) (State, error) {
		return func(runID string) (State, error) {
			for _, state := range tries {
				if state.RunID == runID {
					return state, nil
				}
			}
			return State{}, fs.ErrNotExist
		}
	}
	said := HeaderHandbackSays(one, read(one))
	for _, want := range []string{"handed back because it no longer merges onto main", "docs/designs/queue.md", "within ten minutes of " + evening.Add(time.Hour).Local().Format("Mon Jan 2 15:04 MST")} {
		if !strings.Contains(said, want) {
			t.Errorf("status says %q, want %q", said, want)
		}
	}
	if said := HeaderHandbackSays(one, read(three...)); !strings.Contains(said, "made again as run "+three[1].RunID) {
		t.Errorf("status says %q of a landing already made again", said)
	}
	if said := HeaderHandbackSays(failed, read(failed)); said != "" {
		t.Errorf("status says %q of a landing its checks stopped", said)
	}
}
