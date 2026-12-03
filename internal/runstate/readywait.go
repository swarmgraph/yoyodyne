package runstate

// Since when a stall check has seen ready work waiting with nothing starting,
// so the stall is counted from when the work became ready rather than from the
// last run.
//
// The tracker keeps no time for an item becoming ready: an item that waited on
// another becomes ready the moment that one closes, and nothing on the waiting
// item changes. Its own last-changed time is no substitute either, because the
// harness writes onto ready items as it passes them over. So the time is read
// the way the needs-design wait is (needsdesignlabelled.go): the first check
// that finds ready work waiting, with nothing else accounting for the quiet,
// records the moment, and every later check keeps it until a check finds no
// ready work waiting or something that accounts for it. The time is therefore
// when the harness first saw the work waiting, which is later than it became
// ready by at most the gap between two checks.
//
// Every process that takes the stall reading — the watching session, the
// sweep, the Slack sink — reads and writes this one record, so they agree on
// when the wait began. It lives in a file of its own beside the stall log, so
// a build that knows only the stall log reads that log unchanged.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// ReadyWaitSchemaVersion is the shape of the stored record.
const ReadyWaitSchemaVersion = 1

const (
	readyWaitFile     = "ready-waiting.json"
	readyWaitLockFile = ".ready-waiting.lock"
)

// ReadyWait is the record: since when ready work has been seen waiting, or the
// zero time where the last check that could tell found none waiting.
type ReadyWait struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	Since         time.Time        `json:"since,omitzero"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

// Validate reports every contract violation in the record at once.
func (w ReadyWait) Validate() error {
	var problems []error
	if w.SchemaVersion != ReadyWaitSchemaVersion {
		problems = append(problems, fmt.Errorf("ready wait record schema version %d is not supported", w.SchemaVersion))
	}
	if err := domain.ValidateIdentifier("product id", string(w.ProductID)); err != nil {
		problems = append(problems, err)
	}
	if w.UpdatedAt.IsZero() {
		problems = append(problems, errors.New("updated_at is required"))
	}
	if !w.Since.IsZero() && w.Since.After(w.UpdatedAt) {
		problems = append(problems, errors.New("ready work is recorded as waiting since after the record was written"))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("invalid ready wait record: %w", err)
	}
	return nil
}

// ReadyWaitStore keeps the record for one product.
type ReadyWaitStore struct {
	root      string
	productID domain.ProductID
}

// NewReadyWaitStore opens the record kept under a state root.
func NewReadyWaitStore(root string, productID domain.ProductID) (*ReadyWaitStore, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("state root must be an absolute path")
	}
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	return &ReadyWaitStore{root: home.ProductDirectory(root, string(productID)), productID: productID}, nil
}

// Path names the record, so a failure can say where it is.
func (s *ReadyWaitStore) Path() string { return filepath.Join(s.root, readyWaitFile) }

// Since is since when ready work has been recorded waiting, and false where
// none is recorded. It reads past a field it does not know, so a newer build's
// record never stops a reader.
func (s *ReadyWaitStore) Since() (time.Time, bool, error) {
	record, _, err := s.load(false)
	if err != nil {
		return time.Time{}, false, err
	}
	return record.Since, !record.Since.IsZero(), nil
}

// Observe records what one check found at the moment given, and returns since
// when ready work has been waiting, or the zero time where it is not. Work
// found waiting keeps the moment it was first seen, or is recorded as waiting
// from this one; no work waiting ends the wait. Nothing is written where
// nothing changed.
func (s *ReadyWaitStore) Observe(ctx context.Context, waiting bool, at time.Time) (time.Time, error) {
	if at.IsZero() {
		at = time.Now()
	}
	at = at.UTC()
	release, err := s.lock(ctx)
	if err != nil {
		return time.Time{}, err
	}
	defer release()

	// Strictly, because the record is written back: a field this build does
	// not know would otherwise be dropped from it.
	record, _, err := s.load(true)
	if err != nil {
		return time.Time{}, err
	}
	switch {
	case waiting && !record.Since.IsZero():
		return record.Since, nil
	case waiting:
		record.Since = at
	case record.Since.IsZero():
		return time.Time{}, nil
	default:
		record.Since = time.Time{}
	}
	record.SchemaVersion = ReadyWaitSchemaVersion
	record.ProductID = s.productID
	record.UpdatedAt = at
	if err := record.Validate(); err != nil {
		return time.Time{}, err
	}
	encoded, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return time.Time{}, fmt.Errorf("encode the ready wait record: %w", err)
	}
	confined, err := repowrite.NewRoot(s.root)
	if err != nil {
		return time.Time{}, fmt.Errorf("resolve the product's state directory: %w", err)
	}
	if _, err := confined.WriteFile(readyWaitFile, append(encoded, '\n')); err != nil {
		return time.Time{}, fmt.Errorf("record since when ready work has waited: %w", err)
	}
	return record.Since, nil
}

// load reads the record, refusing a field it does not know where strict is
// set. No record is the ordinary answer before any check has seen ready work
// waiting.
func (s *ReadyWaitStore) load(strict bool) (ReadyWait, bool, error) {
	stored, err := os.ReadFile(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return ReadyWait{}, false, nil
	}
	if err != nil {
		return ReadyWait{}, false, fmt.Errorf("read the ready wait record: %w", err)
	}
	var record ReadyWait
	if strict {
		err = decodeStrictly(bytes.TrimSpace(stored), &record)
	} else {
		err = json.Unmarshal(bytes.TrimSpace(stored), &record)
	}
	if err != nil {
		return ReadyWait{}, false, fmt.Errorf("decode the ready wait record at %s: %w", s.Path(), err)
	}
	if err := record.Validate(); err != nil {
		return ReadyWait{}, false, err
	}
	if record.ProductID != s.productID {
		return ReadyWait{}, false, fmt.Errorf("the ready wait record at %s belongs to product %q, not %q", s.Path(), record.ProductID, s.productID)
	}
	return record, true, nil
}

// lock serializes the read-modify-write of the record across every Yoyodyne
// process that takes the stall reading.
func (s *ReadyWaitStore) lock(ctx context.Context) (func(), error) {
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return nil, fmt.Errorf("create the ready wait record's directory: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(s.root, readyWaitLockFile), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the ready wait record's lock: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, StateLockWait)
	defer cancel()
	if err := lockStateFile(ctx, file); err != nil {
		file.Close()
		return nil, fmt.Errorf("lock the ready wait record: %w", err)
	}
	return func() { _ = releaseStateFile(file) }, nil
}
