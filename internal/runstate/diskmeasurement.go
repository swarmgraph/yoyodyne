package runstate

// How much of the disk the factory's own folders hold, as the maintenance pass
// last measured them (docs/designs/low-disk-space.md, section 1).
//
// Measuring the run checkouts, the scratch folders and the rest walks every
// file in them, so the health check never does it: the maintenance pass does,
// at most once an hour, and writes each figure here with the time it was
// taken. The health check and `yoyo status` say the latest figures with their
// times. A figure is a reading, not a wait: nothing here holds work or
// remembers anything owed, and the next measurement replaces the document.
//
// The maintenance pass is the only writer, and one pass runs at a time, so no
// lock is taken.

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

// DiskMeasurementSchemaVersion is 1 and has never changed.
const DiskMeasurementSchemaVersion = 1

const diskMeasurementFile = "disk-measurements.json"

// DiskFigure is one of the factory's folders as it was last measured.
type DiskFigure struct {
	// Name is the folder as a person reads it, such as "run checkouts", and
	// Path where it is.
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
	// Bytes is what the files in it came to, and MeasuredAt when.
	Bytes      int64     `json:"bytes"`
	MeasuredAt time.Time `json:"measured_at"`
	// LowerBound says the measurement stopped at its time limit, so the folder
	// holds at least Bytes.
	LowerBound bool `json:"lower_bound,omitempty"`
	// Problem is why the folder could not be measured; Bytes is then what was
	// counted before that, and is not said as the folder's size.
	Problem string `json:"problem,omitempty"`
}

// Says is the figure in a few words: "run checkouts 64.0 GiB, measured at
// 14:05 PST", with "at least" before a lower bound.
func (f DiskFigure) Says() string {
	at := f.MeasuredAt.Local().Format("2006-01-02 15:04 MST")
	if f.Problem != "" {
		return fmt.Sprintf("%s could not be measured at %s: %s", f.Name, at, f.Problem)
	}
	size := SayDiskBytes(f.Bytes)
	if f.LowerBound {
		size = "at least " + size + " (the measurement stopped at its time limit)"
	}
	return fmt.Sprintf("%s %s, measured at %s", f.Name, size, at)
}

// DiskMeasurements is the latest figure for each of the factory's folders.
type DiskMeasurements struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	Figures       []DiskFigure     `json:"figures,omitempty"`
}

// Latest is when the latest figure was taken, zero where none is recorded.
func (d DiskMeasurements) Latest() time.Time {
	var latest time.Time
	for _, figure := range d.Figures {
		if figure.MeasuredAt.After(latest) {
			latest = figure.MeasuredAt
		}
	}
	return latest
}

// DiskMeasurementStore is where the product's figures are kept, one file in
// the product's state directory.
type DiskMeasurementStore struct {
	stateRoot string
	anchor    string
	productID domain.ProductID
}

func NewDiskMeasurementStore(root string, productID domain.ProductID) (*DiskMeasurementStore, error) {
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	stateRoot, anchor, err := confinedStateRoot(root)
	if err != nil {
		return nil, fmt.Errorf("resolve the disk measurement record's state root: %w", err)
	}
	return &DiskMeasurementStore{stateRoot: stateRoot, anchor: anchor, productID: productID}, nil
}

func (s *DiskMeasurementStore) directory() string {
	return filepath.FromSlash(home.ProductDirectoryWithin(s.stateRoot, string(s.productID)))
}

// Path names the document, so a failure can say where it is.
func (s *DiskMeasurementStore) Path() string {
	return filepath.Join(s.stateRoot, s.directory(), diskMeasurementFile)
}

// Read returns the latest figures. No document is the ordinary answer before
// the first measurement, and reads as none. A field this build does not know
// is stepped over.
func (s *DiskMeasurementStore) Read() (DiskMeasurements, error) {
	empty := DiskMeasurements{SchemaVersion: DiskMeasurementSchemaVersion, ProductID: s.productID}
	file, err := os.Open(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return empty, fmt.Errorf("open disk measurement record: %w", err)
	}
	defer file.Close()
	encoded, err := io.ReadAll(io.LimitReader(file, maxEncodedStateBytes))
	if err != nil {
		return empty, fmt.Errorf("read disk measurement record: %w", err)
	}
	var record DiskMeasurements
	if _, err := decodeTolerating(encoded, &record); err != nil {
		return empty, fmt.Errorf("decode disk measurement record: %w", err)
	}
	if record.SchemaVersion != DiskMeasurementSchemaVersion {
		return empty, fmt.Errorf("disk measurement schema version %d is not supported", record.SchemaVersion)
	}
	if record.ProductID != s.productID {
		return empty, fmt.Errorf("disk measurement record belongs to product %q, not %q", record.ProductID, s.productID)
	}
	return record, nil
}

// Record replaces the figures with a new measurement's.
func (s *DiskMeasurementStore) Record(figures []DiskFigure) error {
	record := DiskMeasurements{SchemaVersion: DiskMeasurementSchemaVersion, ProductID: s.productID, Figures: figures}
	for index := range record.Figures {
		record.Figures[index].MeasuredAt = record.Figures[index].MeasuredAt.UTC()
	}
	encoded, err := encodeRecord("disk measurement record", record)
	if err != nil {
		return err
	}
	root, err := pinStateRoot(s.stateRoot, s.anchor)
	if err != nil {
		return fmt.Errorf("pin the disk measurement record's state root: %w", err)
	}
	defer root.Close()
	directory := s.directory()
	if err := root.MakeDirectory(directory, 0o700); err != nil {
		return fmt.Errorf("create the product state directory: %w", err)
	}
	if err := root.WriteFile(filepath.Join(directory, diskMeasurementFile), encoded, 0o600, false); err != nil {
		return fmt.Errorf("write disk measurement record: %w", err)
	}
	return root.Unchanged()
}

// SayDiskBytes is a size on a disk as a person reads it, in the gigabytes the
// disk levels are set in (a gigabyte here is 1024 megabytes, as the levels are),
// and in megabytes or bytes below one.
func SayDiskBytes(size int64) string {
	switch {
	case size >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(size)/(1<<30))
	case size >= 1<<20:
		return fmt.Sprintf("%d MB", size>>20)
	}
	return fmt.Sprintf("%d bytes", size)
}
