package testharness

import (
	"errors"
	"sync"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// RebuildingRuns is a run store that records, in order, each rebuild of its
// index and each listing of the runs in flight, and fails the first rebuilds
// it is told to.
type RebuildingRuns struct {
	*ScheduleHarness
	Log *AskedOf
}

type AskedOf struct {
	sync.Mutex
	Asked []string
	Fail  int
}

func (r RebuildingRuns) RebuildRunIndex() error {
	r.Log.Lock()
	defer r.Log.Unlock()
	r.Log.Asked = append(r.Log.Asked, "rebuild")
	if r.Log.Fail > 0 {
		r.Log.Fail--
		return errors.New("the index lock could not be taken")
	}
	return nil
}

func (r RebuildingRuns) Incomplete() ([]runstate.State, error) {
	r.Log.Lock()
	r.Log.Asked = append(r.Log.Asked, "incomplete")
	r.Log.Unlock()
	return r.ScheduleHarness.Incomplete()
}

func (a *AskedOf) Said() []string {
	a.Lock()
	defer a.Unlock()
	return append([]string(nil), a.Asked...)
}
