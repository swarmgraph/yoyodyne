package readmodel

// Which step a reading is on, for whoever is waiting on it.
//
// The dashboard bounds every reading it builds by a deadline, and a reading
// past it is recorded as a failure. A failure that says only "too slow" sends
// whoever reads it through the whole standing to find what was slow, so the
// standing says where it is as it goes, and the failure names the step.

import (
	"context"
	"sync/atomic"
	"time"
)

// StandingDeadline is the longest one reading of the standing is given. Over a
// busy product's records a reading takes about half a minute, so one four times
// that has stopped making the progress a reading makes, and what it would show
// is already older than the dashboard should present as current.
const StandingDeadline = 2 * time.Minute

// BuildSteps is the step a reading is on, written by the reading and read by
// whoever waits on it.
type BuildSteps struct {
	current atomic.Pointer[string]
}

type buildStepsKey struct{}

// WithBuildSteps is a context whose readings record which step they are on in
// the steps returned.
func WithBuildSteps(ctx context.Context) (context.Context, *BuildSteps) {
	steps := &BuildSteps{}
	return context.WithValue(ctx, buildStepsKey{}, steps), steps
}

// Current is the step the reading last said it was on, and empty where it has
// said none.
func (s *BuildSteps) Current() string {
	if s == nil {
		return ""
	}
	if step := s.current.Load(); step != nil {
		return *step
	}
	return ""
}

// Step records that the reading under ctx is now on the step named, in words
// that finish "it was ...", such as "reading the named epics". Nothing is
// recorded where nobody asked for the steps.
func Step(ctx context.Context, name string) {
	if ctx == nil {
		return
	}
	if steps, ok := ctx.Value(buildStepsKey{}).(*BuildSteps); ok {
		steps.current.Store(&name)
	}
}
