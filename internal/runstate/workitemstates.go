package runstate

// The state each unfinished work item was in when the maintenance pass last
// read them (docs/designs/every-work-item-and-its-state.md, under "The state
// diagram, and keeping it true"), kept so that the next pass can tell which
// items moved.
//
// It holds no waiting work and nothing owed: only the maintenance pass writes
// or reads it, one pass runs at a time, and a file that is lost or cannot be
// read costs one comparison.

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

const (
	workItemStatesSchemaVersion = 1
	workItemStatesFile          = "work-item-states.json"
)

// WorkItemStatesRead is the unfinished items as one reading placed them, in the
// read model's own words for a state and a detail.
type WorkItemStatesRead struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	// ReadAt is when every item in it was read.
	ReadAt time.Time          `json:"read_at"`
	Items  []WorkItemStateWas `json:"items"`
}

// WorkItemStateWas is one unfinished item's state and detail.
type WorkItemStateWas struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

// WorkItemStatesStore is where a product's last states are kept.
type WorkItemStatesStore struct {
	stateRoot string
	anchor    string
	productID domain.ProductID
}

func NewWorkItemStatesStore(root string, productID domain.ProductID) (*WorkItemStatesStore, error) {
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	stateRoot, anchor, err := confinedStateRoot(root)
	if err != nil {
		return nil, fmt.Errorf("resolve the state root of the work items' last states: %w", err)
	}
	return &WorkItemStatesStore{stateRoot: stateRoot, anchor: anchor, productID: productID}, nil
}

func (s *WorkItemStatesStore) directory() string {
	return filepath.FromSlash(home.ProductDirectoryWithin(s.stateRoot, string(s.productID)))
}

// Path names the file, so a failure can say where it is.
func (s *WorkItemStatesStore) Path() string {
	return filepath.Join(s.stateRoot, s.directory(), workItemStatesFile)
}

// Read is the last states kept, and false where there is no file.
func (s *WorkItemStatesStore) Read() (WorkItemStatesRead, bool, error) {
	file, err := os.Open(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return WorkItemStatesRead{}, false, nil
	}
	if err != nil {
		return WorkItemStatesRead{}, false, fmt.Errorf("open the work items' last states: %w", err)
	}
	defer file.Close()
	encoded, err := io.ReadAll(io.LimitReader(file, maxEncodedStateBytes))
	if err != nil {
		return WorkItemStatesRead{}, false, fmt.Errorf("read the work items' last states: %w", err)
	}
	var read WorkItemStatesRead
	if _, err := decodeTolerating(encoded, &read); err != nil {
		return WorkItemStatesRead{}, false, fmt.Errorf("decode the work items' last states: %w", err)
	}
	if read.SchemaVersion != workItemStatesSchemaVersion || read.ProductID != s.productID || read.ReadAt.IsZero() {
		return WorkItemStatesRead{}, false, fmt.Errorf("the work items' last states are version %d of product %q, read at %s, which is not a reading of %q this build knows",
			read.SchemaVersion, read.ProductID, read.ReadAt, s.productID)
	}
	return read, true, nil
}

// Record replaces the states kept with a newer reading's.
func (s *WorkItemStatesStore) Record(readAt time.Time, items []WorkItemStateWas) error {
	encoded, err := encodeRecord("work items' last states", WorkItemStatesRead{
		SchemaVersion: workItemStatesSchemaVersion, ProductID: s.productID, ReadAt: readAt.UTC(), Items: items})
	if err != nil {
		return err
	}
	root, err := pinStateRoot(s.stateRoot, s.anchor)
	if err != nil {
		return fmt.Errorf("pin the state root of the work items' last states: %w", err)
	}
	defer root.Close()
	directory := s.directory()
	if err := root.MakeDirectory(directory, 0o700); err != nil {
		return fmt.Errorf("create the product state directory: %w", err)
	}
	if err := root.WriteFile(filepath.Join(directory, workItemStatesFile), encoded, 0o600, false); err != nil {
		return fmt.Errorf("write the work items' last states: %w", err)
	}
	return root.Unchanged()
}
