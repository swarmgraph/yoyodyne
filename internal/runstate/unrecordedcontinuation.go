package runstate

import (
	"errors"
	"fmt"
	"time"
)

// MaxUnrecordedContinuations is how many continuations in a row a sweep may
// hand a run's pipeline that come back having written nothing to the run
// before the sweep stops trying and stops the run for the development manager.
// Three sweeps is about half an hour at the maintenance cadence: long enough
// for a refusal that clears on its own, such as a store that did not answer
// once, and short enough that a run nothing is working on does not keep ready
// work behind it for an evening.
const MaxUnrecordedContinuations = 3

// UnrecordedContinuations counts the continuations of this run, one after
// another, that a sweep handed to the run's pipeline and that came back without
// the pipeline ever taking the run up: nothing was written to the run, so the
// record still says it is owed the same continuation, and every later sweep
// would hand it over again for good. The record is how the sweeps, each its own
// process, count the row between them.
//
// A row is only those endings with nothing else written to the run between
// them: Last is the moment the sweep wrote this record, which is also the run's
// UpdatedAt at that write, so a run anything else has written to since starts a
// new row (Current).
type UnrecordedContinuations struct {
	// Count is how many endings the row holds, from one.
	Count int `json:"count"`
	// Since is when the first ending of the row was recorded.
	Since time.Time `json:"since"`
	// Last is when the latest ending was recorded.
	Last time.Time `json:"last"`
	// Says is what the latest continuation came to, in words.
	Says string `json:"says,omitempty"`
}

// Validate reports a row the sweep could not have written.
func (u UnrecordedContinuations) Validate() error {
	var problems []error
	if u.Count < 1 {
		problems = append(problems, fmt.Errorf("count %d is not a count of endings", u.Count))
	}
	if u.Since.IsZero() || u.Last.IsZero() {
		problems = append(problems, errors.New("since and last are both required"))
	} else if u.Last.Before(u.Since) {
		problems = append(problems, errors.New("last is before since"))
	}
	if len(u.Says) > MaxSelectionReasonBytes {
		problems = append(problems, fmt.Errorf("says is %d bytes, over the bound of %d", len(u.Says), MaxSelectionReasonBytes))
	}
	return errors.Join(problems...)
}

// UnrecordedContinuationRecorded is the sweep adding one ending to the run's
// row (RecordUnrecordedContinuation), as a narrow update so nothing another
// writer changed on the run is lost. A run no longer in flight has nothing to
// count, and is left as it is.
type UnrecordedContinuationRecorded struct {
	Says string
	At   time.Time
}

func (u UnrecordedContinuationRecorded) apply(state *State) (bool, error) {
	if !state.Status.InFlight() {
		return false, nil
	}
	state.RecordUnrecordedContinuation(u.Says, u.At)
	return true, nil
}

// CurrentUnrecordedContinuations is the row of unrecorded endings still standing
// on the run: present only where nothing has been written to the run since the
// latest of them, which is what makes them one row rather than endings
// separated by work.
func (s State) CurrentUnrecordedContinuations() (UnrecordedContinuations, bool) {
	if s.UnrecordedContinuations == nil || !s.UnrecordedContinuations.Last.Equal(s.UpdatedAt) {
		return UnrecordedContinuations{}, false
	}
	return *s.UnrecordedContinuations, true
}

// RecordUnrecordedContinuation adds one ending to the run's row, or starts a
// row where the standing one has been broken by a later write, and stamps the
// record as written at that moment. It returns the row as it now stands.
func (s *State) RecordUnrecordedContinuation(says string, at time.Time) UnrecordedContinuations {
	at = at.UTC()
	next := UnrecordedContinuations{Count: 1, Since: at, Last: at, Says: says}
	if current, ok := s.CurrentUnrecordedContinuations(); ok {
		next.Count = current.Count + 1
		next.Since = current.Since
	}
	s.UnrecordedContinuations = &next
	s.UpdatedAt = at
	return next
}

// UnrecordedContinuationsSays is the row of unrecorded endings in words for a
// surface, empty where none is standing.
func (s State) UnrecordedContinuationsSays() string {
	current, ok := s.CurrentUnrecordedContinuations()
	if !ok {
		return ""
	}
	says := fmt.Sprintf("%d of the sweep's continuations in a row, since %s, ended without taking the run up or writing anything to it",
		current.Count, current.Since.Local().Format("2006-01-02 15:04 MST"))
	if current.Says != "" {
		says += " (the latest: " + current.Says + ")"
	}
	if current.Count < MaxUnrecordedContinuations {
		says += fmt.Sprintf("; after %d the harness stops the run and hands it to the development manager", MaxUnrecordedContinuations)
	}
	return says
}
