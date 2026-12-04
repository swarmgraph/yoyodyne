package runstate

// The architect's documents that landed naming build pieces, waiting to be put
// in front of the Lead Product Manager.
//
// A design or ruling that names pieces to build is only half delivered when it
// lands: the pieces reach the backlog only when the Lead Product Manager admits
// them, and nothing else wakes her for a landing. So the landing is recorded
// here as it happens, and her next pass is woken for it
// (internal/orchestrator/designlandingwake.go). A landing leaves Pending once a
// pass that named it completed, and is kept under Delivered by its write so a
// second account of the same landing does not wake her for it again.
//
// It lives under the state root beside the other passes' bookkeeping, and never
// in the repository: it is the harness's record about one conversation, not
// anything a person edits.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// DesignLandingsSchemaVersion is the shape of the stored record.
const DesignLandingsSchemaVersion = 1

// DesignLandingKept is how long a delivered landing is remembered, so the same
// landing reported twice wakes nobody twice. A landing reported again after
// that is a month-old repeat nobody would be woken for anyway.
const DesignLandingKept = 30 * 24 * time.Hour

const (
	designLandingsDirectory = "product-manager"
	designLandingsFile      = "design-landings.json"
	designLandingsLockFile  = ".design-landings.lock"
)

// DesignLanding is one architect's document that landed naming build pieces.
type DesignLanding struct {
	// WriteID is the write that landed, which is what the landing is kept under.
	WriteID  string `json:"write_id"`
	Document string `json:"document"`
	Title    string `json:"title,omitempty"`
	Path     string `json:"path,omitempty"`
	// Answers are the work items the document says it answers.
	Answers []string `json:"answers,omitempty"`
	// Pieces are the pieces the document names, each in the document's own
	// words.
	Pieces []string `json:"pieces"`
	// Landed says where it landed, naming the commit.
	Landed   string    `json:"landed,omitempty"`
	LandedAt time.Time `json:"landed_at"`
}

// DesignLandings is the landings waiting for the Lead Product Manager, and the
// ones already put to her.
type DesignLandings struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	Pending       []DesignLanding  `json:"pending,omitempty"`
	// Delivered is each write a completed pass named, with when that pass was
	// taken.
	Delivered map[string]time.Time `json:"delivered,omitempty"`
	UpdatedAt time.Time            `json:"updated_at"`
}

// Validate reports every contract violation in the record at once.
func (d DesignLandings) Validate() error {
	var problems []error
	if d.SchemaVersion != DesignLandingsSchemaVersion {
		problems = append(problems, fmt.Errorf("design landing record schema version %d is not supported", d.SchemaVersion))
	}
	if err := domain.ValidateIdentifier("product id", string(d.ProductID)); err != nil {
		problems = append(problems, err)
	}
	seen := map[string]bool{}
	for _, landing := range d.Pending {
		switch {
		case strings.TrimSpace(landing.WriteID) == "":
			problems = append(problems, errors.New("a landing is recorded with no write"))
		case seen[landing.WriteID]:
			problems = append(problems, fmt.Errorf("write %q is recorded twice", landing.WriteID))
		}
		seen[landing.WriteID] = true
		if strings.TrimSpace(landing.Document) == "" {
			problems = append(problems, fmt.Errorf("write %q names no document", landing.WriteID))
		}
		if len(landing.Pieces) == 0 {
			problems = append(problems, fmt.Errorf("write %q names no pieces", landing.WriteID))
		}
		if landing.LandedAt.IsZero() {
			problems = append(problems, fmt.Errorf("write %q landed at no time", landing.WriteID))
		}
	}
	for write, at := range d.Delivered {
		if strings.TrimSpace(write) == "" || at.IsZero() {
			problems = append(problems, fmt.Errorf("delivered write %q is recorded without its write or its time", write))
		}
	}
	if d.UpdatedAt.IsZero() {
		problems = append(problems, errors.New("updated_at is required"))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("invalid design landing record: %w", err)
	}
	return nil
}

// DesignLandingStore keeps the record for one product.
type DesignLandingStore struct {
	root      string
	productID domain.ProductID
}

// DesignLandings is the record for this run store's product, reached from here
// for the reason the sweeps are.
func (s *Store) DesignLandings() *DesignLandingStore {
	return &DesignLandingStore{root: filepath.Dir(s.root), productID: s.productID}
}

// Path names the record, so a failure can say where it is.
func (s *DesignLandingStore) Path() string {
	return filepath.Join(s.root, designLandingsDirectory, designLandingsFile)
}

// Load reads the record. No record is the ordinary answer before the first
// landing; one that cannot be read is a failure, because reading past it as
// empty would lose the landings waiting in it.
func (s *DesignLandingStore) Load() (DesignLandings, bool, error) {
	stored, err := os.ReadFile(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return DesignLandings{}, false, nil
	}
	if err != nil {
		return DesignLandings{}, false, fmt.Errorf("read the record of designs that landed naming build pieces: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimSpace(stored)))
	decoder.DisallowUnknownFields()
	var record DesignLandings
	if err := decoder.Decode(&record); err != nil {
		return DesignLandings{}, false, fmt.Errorf("decode the record of designs that landed naming build pieces at %s: %w", s.Path(), err)
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return DesignLandings{}, false, fmt.Errorf("decode the record of designs that landed naming build pieces at %s: %w", s.Path(), err)
	}
	if err := record.Validate(); err != nil {
		return DesignLandings{}, false, err
	}
	if record.ProductID != s.productID {
		return DesignLandings{}, false, fmt.Errorf("the record of designs that landed naming build pieces at %s belongs to product %q, not %q", s.Path(), record.ProductID, s.productID)
	}
	return record, true, nil
}

// Add records a landing as waiting for the Lead Product Manager. A write
// already waiting or already put to her is left as it is.
func (s *DesignLandingStore) Add(ctx context.Context, landing DesignLanding) (DesignLandings, error) {
	release, err := s.lock(ctx)
	if err != nil {
		return DesignLandings{}, err
	}
	defer release()
	record, _, err := s.Load()
	if err != nil {
		return DesignLandings{}, err
	}
	if landing.LandedAt.IsZero() {
		landing.LandedAt = time.Now()
	}
	landing.LandedAt = landing.LandedAt.UTC()
	if _, delivered := record.Delivered[landing.WriteID]; delivered {
		return record, nil
	}
	for _, waiting := range record.Pending {
		if waiting.WriteID == landing.WriteID {
			return record, nil
		}
	}
	record.Pending = append(record.Pending, landing)
	return s.write(record, landing.LandedAt)
}

// Settle moves the writes a completed pass named from Pending to Delivered, and
// forgets deliveries older than DesignLandingKept.
func (s *DesignLandingStore) Settle(ctx context.Context, writes []string, at time.Time) (DesignLandings, error) {
	release, err := s.lock(ctx)
	if err != nil {
		return DesignLandings{}, err
	}
	defer release()
	record, _, err := s.Load()
	if err != nil {
		return DesignLandings{}, err
	}
	if at.IsZero() {
		at = time.Now()
	}
	at = at.UTC()
	settled := make(map[string]bool, len(writes))
	for _, write := range writes {
		settled[write] = true
	}
	if record.Delivered == nil {
		record.Delivered = map[string]time.Time{}
	}
	kept := record.Pending[:0]
	for _, landing := range record.Pending {
		if settled[landing.WriteID] {
			record.Delivered[landing.WriteID] = at
			continue
		}
		kept = append(kept, landing)
	}
	record.Pending = kept
	for write, when := range record.Delivered {
		if at.Sub(when) > DesignLandingKept {
			delete(record.Delivered, write)
		}
	}
	return s.write(record, at)
}

// write stores the record as it now stands, under the lock its caller holds.
func (s *DesignLandingStore) write(record DesignLandings, at time.Time) (DesignLandings, error) {
	if len(record.Pending) == 0 {
		record.Pending = nil
	}
	if len(record.Delivered) == 0 {
		record.Delivered = nil
	}
	record.SchemaVersion = DesignLandingsSchemaVersion
	record.ProductID = s.productID
	record.UpdatedAt = at
	if err := record.Validate(); err != nil {
		return DesignLandings{}, err
	}
	encoded, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return DesignLandings{}, fmt.Errorf("encode the record of designs that landed naming build pieces: %w", err)
	}
	confined, err := repowrite.NewRoot(s.root)
	if err != nil {
		return DesignLandings{}, fmt.Errorf("resolve the product's state directory: %w", err)
	}
	if _, err := confined.WriteFile(filepath.Join(designLandingsDirectory, designLandingsFile), append(encoded, '\n')); err != nil {
		return DesignLandings{}, fmt.Errorf("record the designs that landed naming build pieces: %w", err)
	}
	return record, nil
}

// lock serializes the read-modify-write of the record across every Yoyodyne
// process.
func (s *DesignLandingStore) lock(ctx context.Context) (func(), error) {
	directory := filepath.Join(s.root, designLandingsDirectory)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("create the directory of the record of designs that landed naming build pieces: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(directory, designLandingsLockFile), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the lock of the record of designs that landed naming build pieces: %w", err)
	}
	if err := lockStateFile(ctx, file); err != nil {
		file.Close()
		return nil, fmt.Errorf("lock the record of designs that landed naming build pieces: %w", err)
	}
	return func() { _ = releaseStateFile(file) }, nil
}
