package runstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// Each time the harness stopped a command of the run because the run held more
// processes than one run may (internal/execution, runwatch.go) is an entry on
// the run (State.ProcessStops), and what the developer is told of it is made
// from the entry.

// RecordPath is the file one run's record is kept in, for the harness's check
// before a developer's shell command, which only reads it (UntoldStopIn).
func (s *Store) RecordPath(runID string) (string, error) { return s.statePath(runID) }

// UntoldStopIn is the oldest stop a run's record file holds that the developer
// has still to be told of, and nil where there is none. It reads the stops and
// nothing else of the record, so a record a newer build wrote is read too.
func UntoldStopIn(path string) (*execution.ProcessStop, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open run state: %w", err)
	}
	defer file.Close()
	var record struct {
		ProcessStops []execution.ProcessStop `json:"process_stops"`
	}
	if err := json.NewDecoder(io.LimitReader(file, maxEncodedStateBytes)).Decode(&record); err != nil {
		return nil, fmt.Errorf("decode the stops in run state: %w", err)
	}
	for index := range record.ProcessStops {
		if record.ProcessStops[index].ToTell {
			return &record.ProcessStops[index], nil
		}
	}
	return nil, nil
}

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

// ProcessStopsTold marks the numbered stops as ones the developer was told of
// at At, and as still to be told where At is zero, which is a prompt that
// carried their words and never reached the developer.
type ProcessStopsTold struct {
	Numbers []int
	At      time.Time
}

func (u ProcessStopsTold) apply(state *State) (bool, error) {
	stops, changed := u.Mark(state.ProcessStops)
	state.ProcessStops = stops
	return changed, nil
}

// Mark is the change made to a list of stops, without changing the list it was
// given, and whether it changed any.
func (u ProcessStopsTold) Mark(stops []execution.ProcessStop) ([]execution.ProcessStop, bool) {
	marked, changed := slices.Clone(stops), false
	for index := range marked {
		stop := &marked[index]
		if !slices.Contains(u.Numbers, stop.Number) || stop.ToTell == u.At.IsZero() {
			continue
		}
		stop.ToTell, stop.ToldAt, changed = u.At.IsZero(), nil, true
		if !u.At.IsZero() {
			at := u.At
			stop.ToldAt = &at
		}
	}
	return marked, changed
}

// UntoldStops is the stops the developer has still to be told of, the oldest
// first.
func (s State) UntoldStops() []execution.ProcessStop {
	var untold []execution.ProcessStop
	for _, stop := range s.ProcessStops {
		if stop.ToTell {
			untold = append(untold, stop)
		}
	}
	return untold
}

// LatestProcessStopSays is the run's latest stop in one line, and empty for a
// run that has had none.
func (s State) LatestProcessStopSays() string {
	if len(s.ProcessStops) == 0 {
		return ""
	}
	return s.ProcessStops[len(s.ProcessStops)-1].Line(LocalStamp)
}

// WithProcessStop is stops with stop added and numbered, without changing the
// list it was given. A stop in a developer's session is one the developer has
// still to be told of. Past MaxProcessStops the oldest the developer knows of
// goes, then the oldest that did not end their session.
func WithProcessStop(stops []execution.ProcessStop, stop execution.ProcessStop) []execution.ProcessStop {
	stop.Number, stop.HandedBack = 1, false
	stop.ToTell, stop.ToldAt = stop.Whose == string(domain.RoleDeveloper), nil
	if len(stops) > 0 {
		stop.Number = stops[len(stops)-1].Number + 1
	}
	kept := append(append([]execution.ProcessStop(nil), stops...), stop)
	for len(kept) > MaxProcessStops {
		older := kept[:len(kept)-1]
		oldest := slices.IndexFunc(older, func(one execution.ProcessStop) bool { return !one.ToTell && !processStopOwed(one) })
		if oldest < 0 {
			oldest = max(slices.IndexFunc(older, func(one execution.ProcessStop) bool { return !processStopOwed(one) }), 0)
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
