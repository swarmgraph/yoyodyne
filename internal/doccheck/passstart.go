package doccheck

// What became of each try to start the scheduled document pass, kept so that a
// pass refused again and again is said on `yoyo status` rather than only in the
// supervisor's log. A try refused adds one line to the record of document
// checks, with why; the first pass that starts after one adds one line saying
// so. A pass that starts and whose weekly header landing is refused goes on
// without it, and the same line says why the landing was refused. The lines say
// what happened and hold nothing back.

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// PassStartRecordKind marks a line of the record of document checks that says
// whether the scheduled pass started, rather than a check. A line of this kind
// carries no answer, so List, and a build from before the line, skip it.
const PassStartRecordKind = "scheduled pass start"

// maxPassStartReason bounds why a try was refused, as a line keeps it.
const maxPassStartReason = 2 << 10

// PassStart is one line saying what one try to start the pass came to. Refused
// is why it did not start, and empty where it did. LandingRefused is why its
// weekly header landing was refused or failed, and empty where it was not.
type PassStart struct {
	SchemaVersion int       `json:"schema_version"`
	ProductID     string    `json:"product_id"`
	Kind          string    `json:"kind"`
	At            time.Time `json:"at"`
	Refused       string    `json:"refused,omitempty"`
	// LandingRefused is a field of its own, so a build from before it reads a
	// pass that went on without its landing as one that started.
	LandingRefused string `json:"landing_refused,omitempty"`
	// Paused is why the operator's pause stopped the pass once it had started,
	// Due how many documents it left, and Taken what the day's passes had taken.
	// While the latest line carries it, the pass is still owed.
	Paused string    `json:"paused,omitempty"`
	Due    int       `json:"due,omitempty"`
	Taken  PassTaken `json:"taken,omitzero"`
}

// AppendPassStart records one try to start the pass: why it was refused, and
// why its weekly header landing was, each nil where it was not. A pass with
// neither is written only where a refusal of either stands, or where the
// operator's pause stopped the pass before it, so an ordinary day adds nothing.
func (r *Record) AppendPassStart(at time.Time, refused, landing error) error {
	if at.IsZero() {
		return errors.New("a line saying whether the scheduled pass started needs a time")
	}
	line := PassStart{At: at}
	if refused != nil {
		line.Refused = oneline.Fold(refused.Error(), maxPassStartReason)
	}
	if landing != nil {
		line.LandingRefused = oneline.Fold(landing.Error(), maxPassStartReason)
	}
	if refused == nil && landing == nil {
		starts, err := r.passStarts()
		if err != nil || len(refusedStarts(starts)) == 0 && len(refusedLandings(starts)) == 0 && pausedPass(starts) == nil {
			return err
		}
	}
	return r.appendPassStart(line)
}

// AppendPassPaused records that the operator's pause stopped a pass that
// started at at, with what it came to by then.
func (r *Record) AppendPassPaused(at time.Time, paused budget.PausedError, result PassResult) error {
	if at.IsZero() {
		return errors.New("a line saying the operator's pause stopped the scheduled pass needs a time")
	}
	line := PassStart{At: at, Paused: oneline.Fold(paused.Error(), maxPassStartReason), Due: result.Waiting, Taken: result.Taken}
	if refused := result.Headers.Refused; refused != nil {
		line.LandingRefused = oneline.Fold(refused.Error(), maxPassStartReason)
	}
	return r.appendPassStart(line)
}

func (r *Record) appendPassStart(line PassStart) error {
	line.SchemaVersion, line.ProductID, line.Kind = RecordSchemaVersion, string(r.productID), PassStartRecordKind
	encoded, err := json.Marshal(line)
	if err != nil {
		return err
	}
	if len(encoded) >= maxRecordLineBytes {
		return fmt.Errorf("the line saying whether the scheduled pass started is %d bytes, and a line may be %d", len(encoded), maxRecordLineBytes)
	}
	return r.appendLine(line.At, encoded)
}

// RefusedStarts is each try to start the pass refused since it last started,
// oldest first.
func (r *Record) RefusedStarts() ([]PassStart, error) {
	starts, err := r.passStarts()
	return refusedStarts(starts), err
}

// RefusedLandings is each pass whose weekly header landing was refused since a
// pass last started without that, oldest first. A try refused before it reached
// its landing says nothing about the landing, so it neither counts nor ends
// the row.
func (r *Record) RefusedLandings() ([]PassStart, error) {
	starts, err := r.passStarts()
	return refusedLandings(starts), err
}

// PausedPass is the line of the pass the operator's pause stopped, where no
// try has been made since, and nil otherwise.
func (r *Record) PausedPass() (*PassStart, error) {
	starts, err := r.passStarts()
	return pausedPass(starts), err
}

func pausedPass(starts []PassStart) *PassStart {
	if len(starts) == 0 || starts[len(starts)-1].Paused == "" {
		return nil
	}
	return &starts[len(starts)-1]
}

func refusedStarts(starts []PassStart) []PassStart {
	for i := len(starts) - 1; i >= 0; i-- {
		if starts[i].Refused == "" {
			return starts[i+1:]
		}
	}
	return starts
}

func refusedLandings(starts []PassStart) []PassStart {
	var refused []PassStart
	for _, start := range starts {
		switch {
		case start.LandingRefused != "":
			refused = append(refused, start)
		case start.Refused == "":
			refused = nil
		}
	}
	return refused
}

// passStarts is every line about a try to start the pass, oldest first.
func (r *Record) passStarts() ([]PassStart, error) {
	var starts []PassStart
	err := r.eachLine(func(raw []byte) {
		var line PassStart
		if json.Unmarshal(raw, &line) == nil && line.Kind == PassStartRecordKind &&
			line.SchemaVersion == RecordSchemaVersion && line.ProductID == string(r.productID) {
			starts = append(starts, line)
		}
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(starts, func(i, j int) bool { return starts[i].At.Before(starts[j].At) })
	return starts, nil
}

// didNothing says the pass ended before it checked, wrote or landed anything.
func (r PassResult) didNothing() bool {
	return len(r.Settled) == 0 && len(r.Written) == 0 && len(r.Failed) == 0 && !r.Headers.Started
}
