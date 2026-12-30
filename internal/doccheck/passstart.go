package doccheck

// What became of each try to start the scheduled document pass, kept so that a
// pass refused again and again is said on `yoyo status` rather than only in the
// supervisor's log. A try refused adds one line to the record of document
// checks, with why; the first pass that starts after one adds one line saying
// so. The lines say what happened and hold nothing back.

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// PassStartRecordKind marks a line of the record of document checks that says
// whether the scheduled pass started, rather than a check. A line of this kind
// carries no answer, so List, and a build from before the line, skip it.
const PassStartRecordKind = "scheduled pass start"

// maxPassStartReason bounds why a try was refused, as a line keeps it.
const maxPassStartReason = 2 << 10

// PassStart is one line saying what one try to start the pass came to. Refused
// is why it did not start, and empty where it did.
type PassStart struct {
	SchemaVersion int       `json:"schema_version"`
	ProductID     string    `json:"product_id"`
	Kind          string    `json:"kind"`
	At            time.Time `json:"at"`
	Refused       string    `json:"refused,omitempty"`
}

// AppendPassStart records one try to start the pass. A start is written only
// where the try before it was refused, so an ordinary day adds nothing.
func (r *Record) AppendPassStart(at time.Time, refused error) error {
	if at.IsZero() {
		return errors.New("a line saying whether the scheduled pass started needs a time")
	}
	line := PassStart{SchemaVersion: RecordSchemaVersion, ProductID: string(r.productID), Kind: PassStartRecordKind, At: at}
	if refused != nil {
		line.Refused = oneline.Fold(refused.Error(), maxPassStartReason)
	} else if standing, err := r.RefusedStarts(); err != nil || len(standing) == 0 {
		return err
	}
	encoded, err := json.Marshal(line)
	if err != nil {
		return err
	}
	if len(encoded) >= maxRecordLineBytes {
		return fmt.Errorf("the line saying whether the scheduled pass started is %d bytes, and a line may be %d", len(encoded), maxRecordLineBytes)
	}
	return r.appendLine(at, encoded)
}

// RefusedStarts is each try to start the pass refused since it last started,
// oldest first.
func (r *Record) RefusedStarts() ([]PassStart, error) {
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
	for i := len(starts) - 1; i >= 0; i-- {
		if starts[i].Refused == "" {
			return starts[i+1:], nil
		}
	}
	return starts, nil
}

// didNothing says the pass ended before it checked, wrote or landed anything.
func (r PassResult) didNothing() bool {
	return len(r.Settled) == 0 && len(r.Written) == 0 && len(r.Failed) == 0 && !r.Headers.Started
}
