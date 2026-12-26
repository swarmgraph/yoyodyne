package doccheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// LandingRecordKind marks a line of the record of document checks that says
// the check after one landing is finished with, rather than a check. The watch
// (watch.go) reads the latest such line when it starts, so a supervisor moved
// onto a new build carries on from the landing it last finished with instead
// of from wherever the target branch stands then. A line of this kind carries
// no answer, so List, and a build from before the line, skip it.
const LandingRecordKind = "landing checked"

// LandingRecord is one line of the record of document checks saying the check
// after the landing at Commit is finished with.
type LandingRecord struct {
	SchemaVersion int       `json:"schema_version"`
	ProductID     string    `json:"product_id"`
	Kind          string    `json:"kind"`
	Commit        string    `json:"commit"`
	At            time.Time `json:"at"`
}

// KeepLanding adds a line saying the check after the landing at commit is
// finished with.
func (r *Record) KeepLanding(commit string, at time.Time) error {
	if commit == "" || at.IsZero() {
		return errors.New("a line saying a landing was checked needs the landing and a time")
	}
	encoded, err := json.Marshal(LandingRecord{SchemaVersion: RecordSchemaVersion, ProductID: string(r.productID), Kind: LandingRecordKind, Commit: commit, At: at})
	if err != nil {
		return err
	}
	if len(encoded) >= maxRecordLineBytes {
		return fmt.Errorf("the line saying %s was checked is %d bytes, and a line may be %d", short(commit), len(encoded), maxRecordLineBytes)
	}
	return r.appendLine(at, encoded)
}

// LastLanding is the landing the latest such line names, and false where the
// record holds none.
func (r *Record) LastLanding() (string, bool, error) {
	var latest LandingRecord
	err := r.eachLine(func(raw []byte) {
		var line LandingRecord
		if json.Unmarshal(raw, &line) != nil || line.Kind != LandingRecordKind ||
			line.SchemaVersion != RecordSchemaVersion || line.ProductID != string(r.productID) || line.Commit == "" {
			return
		}
		// A later or equal time wins, so of two lines in one instant the one
		// read last, later in its file, is taken.
		if latest.Commit == "" || !line.At.Before(latest.At) {
			latest = line
		}
	})
	if err != nil {
		return "", false, err
	}
	return latest.Commit, latest.Commit != "", nil
}
