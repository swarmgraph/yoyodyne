package runstate

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// Each time the harness stopped a command of the run because the run held more
// processes than one run may (internal/execution, runwatch.go) is an entry on
// the run (State.ProcessStops), and what the developer is told of it is made
// from the entry.

// MaxProcessStops is how many stops a run's record keeps.
const MaxProcessStops = 10

// ProcessStopRecorded adds one stop to the run, numbered after the last.
type ProcessStopRecorded struct {
	Stop execution.ProcessStop
	At   time.Time
}

func (u ProcessStopRecorded) apply(state *State) (bool, error) {
	state.ProcessStops = WithProcessStop(state.ProcessStops, u.Stop)
	state.UpdatedAt = u.At
	return true, nil
}

// WithProcessStop is stops with stop added and numbered, without changing the
// list it was given. Past MaxProcessStops the oldest goes, one that is still
// owed to the developer last.
func WithProcessStop(stops []execution.ProcessStop, stop execution.ProcessStop) []execution.ProcessStop {
	stop.Number, stop.HandedBack = 1, false
	if len(stops) > 0 {
		stop.Number = stops[len(stops)-1].Number + 1
	}
	kept := append(append([]execution.ProcessStop(nil), stops...), stop)
	for len(kept) > MaxProcessStops {
		oldest := 0
		for index, one := range kept[:len(kept)-1] {
			if !processStopOwed(one) {
				oldest = index
				break
			}
		}
		kept = append(kept[:oldest], kept[oldest+1:]...)
	}
	return kept
}

// processStopOwed reports a stop that ended a developer's session and has not
// yet been handed to the developer.
func processStopOwed(stop execution.ProcessStop) bool {
	return stop.Whose == string(domain.RoleDeveloper) && stop.EndedTheSession() && !stop.HandedBack
}

// ProcessStopOwed is the latest stop that ended a developer's session and has
// not been handed to the developer, and nil where none is owed.
func (s State) ProcessStopOwed() *execution.ProcessStop {
	for index := len(s.ProcessStops) - 1; index >= 0; index-- {
		if processStopOwed(s.ProcessStops[index]) {
			return &s.ProcessStops[index]
		}
	}
	return nil
}

func validateProcessStops(stops []execution.ProcessStop) []error {
	var problems []error
	if len(stops) > MaxProcessStops {
		problems = append(problems, fmt.Errorf("process_stops holds at most %d stops", MaxProcessStops))
	}
	for index, stop := range stops {
		if stop.At.IsZero() || strings.TrimSpace(stop.Whose) == "" || stop.Limit <= 0 {
			problems = append(problems, fmt.Errorf("process_stops[%d]: %w", index, errors.New("when it was, whose it was, and the limit are required")))
		}
		if stop.Number < 1 || index > 0 && stop.Number <= stops[index-1].Number {
			problems = append(problems, fmt.Errorf("process_stops[%d]: %w", index, errors.New("the stops of a run are numbered in order from 1")))
		}
	}
	return problems
}

func (s *State) processStopTexts(unstated func(key, path string, text *string, limit int)) {
	for index := range s.ProcessStops {
		stop := &s.ProcessStops[index]
		at := fmt.Sprintf("process_stops[%d]", index)
		unstated("process_stops[].command", at+".command", &stop.Command, MaxRecordedTextBytes)
		for program := range stop.Programs {
			unstated("process_stops[].programs[].name", fmt.Sprintf("%s.programs[%d].name", at, program), &stop.Programs[program].Name, MaxRecordedTextBytes)
		}
		for left := range stop.Left {
			unstated("process_stops[].left[].command", fmt.Sprintf("%s.left[%d].command", at, left), &stop.Left[left].Command, MaxRecordedTextBytes)
			unstated("process_stops[].left[].why", fmt.Sprintf("%s.left[%d].why", at, left), &stop.Left[left].Why, MaxRecordedTextBytes)
		}
	}
}
