package runstate

// The record of the supervisor keeping the product's login launch agent
// written (docs/designs/launch-agent-kept-by-the-supervisor.md, "What is
// recorded"): the latest write and why, the writes of the last 24 hours the
// limit of three a day is counted from, the latest failure, the latest keeping
// whatever it came to, and a person's decline where `yoyo setup` recorded one.
//
// It is a reading, not a wait: nothing here holds work or remembers anything
// owed, and the design that names it is the ruling for it. It sits in the
// product's supervision folder beside the supervisor's other records, and is
// written by the confined state writer. The maintenance pass writes the
// keepings, one pass at a time; a decline is kept as it stands across every
// keeping, so a write of one never drops the other.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
)

// LaunchAgentSchemaVersion is 1 and has never changed.
const LaunchAgentSchemaVersion = 1

const launchAgentFile = "launch-agent.json"

// LaunchAgentWindow is how far back the writes counted for the daily limit
// reach.
const LaunchAgentWindow = 24 * time.Hour

// LaunchAgentKeeping is one pass's keeping of the agent: when, what it came to
// (skipped, left, wrote or failed), its reason, and what it said.
type LaunchAgentKeeping struct {
	At      time.Time `json:"at"`
	Outcome string    `json:"outcome"`
	Reason  string    `json:"reason"`
	Says    string    `json:"says"`
	// Path is the agent's file, and Program and Config what the wanted agent
	// names. Previous is what a replaced file named, in words.
	Path     string `json:"path,omitempty"`
	Program  string `json:"program,omitempty"`
	Config   string `json:"config,omitempty"`
	Previous string `json:"previous,omitempty"`
}

// Outcomes a keeping records, as launchd.Keep names them.
const (
	LaunchAgentWrote  = "wrote"
	LaunchAgentFailed = "failed"
)

// LaunchAgentDecline is a person's no to the launch agent, as `yoyo setup`
// records it.
type LaunchAgentDecline struct {
	At time.Time `json:"at"`
	By string    `json:"by"`
}

// LaunchAgentRecord is the whole record.
type LaunchAgentRecord struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	// Latest is the latest keeping, whatever it came to.
	Latest *LaunchAgentKeeping `json:"latest,omitempty"`
	// LatestWrite and LatestFailure are the latest of each.
	LatestWrite   *LaunchAgentKeeping `json:"latest_write,omitempty"`
	LatestFailure *LaunchAgentKeeping `json:"latest_failure,omitempty"`
	// Writes are when the agent was written in the LaunchAgentWindow before
	// the latest keeping, oldest first.
	Writes  []time.Time         `json:"writes,omitempty"`
	Decline *LaunchAgentDecline `json:"decline,omitempty"`
}

// WritesSince counts the writes in the LaunchAgentWindow before now, and
// returns the first of them, zero where there is none.
func (r LaunchAgentRecord) WritesSince(now time.Time) (int, time.Time) {
	count := 0
	var first time.Time
	for _, at := range r.Writes {
		if now.Sub(at) < LaunchAgentWindow && !at.After(now) {
			if count == 0 {
				first = at
			}
			count++
		}
	}
	return count, first
}

// LaunchAgentStore is where the record is kept: one file in the product's
// supervision folder.
type LaunchAgentStore struct {
	stateRoot string
	anchor    string
	productID domain.ProductID
}

func NewLaunchAgentStore(root string, productID domain.ProductID) (*LaunchAgentStore, error) {
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	stateRoot, anchor, err := confinedStateRoot(root)
	if err != nil {
		return nil, fmt.Errorf("resolve the launch agent record's state root: %w", err)
	}
	return &LaunchAgentStore{stateRoot: stateRoot, anchor: anchor, productID: productID}, nil
}

// directory is the supervision folder, relative to the state root, as
// NewSupervisionStore names it.
func (s *LaunchAgentStore) directory() string {
	return filepath.Join(filepath.FromSlash(home.ProductDirectoryWithin(s.stateRoot, string(s.productID))), "supervisor")
}

// Path names the document, so a failure can say where it is.
func (s *LaunchAgentStore) Path() string {
	return filepath.Join(s.stateRoot, s.directory(), launchAgentFile)
}

// Read returns the record. No document is the ordinary answer before the
// first keeping, and reads as an empty record. A field this build does not
// know is stepped over.
func (s *LaunchAgentStore) Read() (LaunchAgentRecord, error) {
	empty := LaunchAgentRecord{SchemaVersion: LaunchAgentSchemaVersion, ProductID: s.productID}
	file, err := os.Open(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return empty, fmt.Errorf("open launch agent record: %w", err)
	}
	defer file.Close()
	encoded, err := io.ReadAll(io.LimitReader(file, maxEncodedStateBytes))
	if err != nil {
		return empty, fmt.Errorf("read launch agent record: %w", err)
	}
	var record LaunchAgentRecord
	if _, err := decodeTolerating(encoded, &record); err != nil {
		return empty, fmt.Errorf("decode launch agent record: %w", err)
	}
	if record.SchemaVersion != LaunchAgentSchemaVersion {
		return empty, fmt.Errorf("launch agent record schema version %d is not supported", record.SchemaVersion)
	}
	if record.ProductID != s.productID {
		return empty, fmt.Errorf("launch agent record belongs to product %q, not %q", record.ProductID, s.productID)
	}
	return record, nil
}

// Record adds one keeping: it becomes the latest, a write is added to the
// writes and becomes the latest write, a failure becomes the latest failure,
// and writes older than the LaunchAgentWindow are dropped. A record that
// cannot be read is an error rather than replaced, so a decline in it is never
// lost to a write.
func (s *LaunchAgentStore) Record(keeping LaunchAgentKeeping) (LaunchAgentRecord, error) {
	record, err := s.Read()
	if err != nil {
		return record, err
	}
	keeping.At = keeping.At.UTC()
	record.Latest = &keeping
	switch keeping.Outcome {
	case LaunchAgentWrote:
		written := keeping
		record.LatestWrite = &written
		record.Writes = append(record.Writes, keeping.At)
	case LaunchAgentFailed:
		failed := keeping
		record.LatestFailure = &failed
	}
	kept := record.Writes[:0]
	for _, at := range record.Writes {
		if keeping.At.Sub(at) < LaunchAgentWindow {
			kept = append(kept, at.UTC())
		}
	}
	record.Writes = kept
	if len(record.Writes) == 0 {
		record.Writes = nil
	}
	return record, s.write(record)
}

// Decline records a person's no to the launch agent, as `yoyo setup` takes it,
// keeping every keeping in the record as it stands. A record that cannot be
// read is an error rather than replaced, as Record's is.
func (s *LaunchAgentStore) Decline(at time.Time, by string) (LaunchAgentRecord, error) {
	record, err := s.Read()
	if err != nil {
		return record, err
	}
	record.Decline = &LaunchAgentDecline{At: at.UTC(), By: by}
	return record, s.write(record)
}

// ClearDecline removes a decline, as `yoyo setup --launch-agent` does, and
// reports whether there was one. Where there was none nothing is written.
func (s *LaunchAgentStore) ClearDecline() (bool, error) {
	record, err := s.Read()
	if err != nil {
		return false, err
	}
	if record.Decline == nil {
		return false, nil
	}
	record.Decline = nil
	return true, s.write(record)
}

func (s *LaunchAgentStore) write(record LaunchAgentRecord) error {
	record.SchemaVersion, record.ProductID = LaunchAgentSchemaVersion, s.productID
	encoded, err := encodeRecord("launch agent record", record)
	if err != nil {
		return err
	}
	root, err := pinStateRoot(s.stateRoot, s.anchor)
	if err != nil {
		return fmt.Errorf("pin the launch agent record's state root: %w", err)
	}
	defer root.Close()
	directory := s.directory()
	if err := root.MakeDirectory(directory, 0o700); err != nil {
		return fmt.Errorf("create the supervision folder: %w", err)
	}
	if err := root.WriteFile(filepath.Join(directory, launchAgentFile), encoded, 0o600, false); err != nil {
		return fmt.Errorf("write launch agent record: %w", err)
	}
	return root.Unchanged()
}
