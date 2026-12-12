package runstate

// How much processor time each long-running part of the product uses.
//
// The scheduler, the dashboard and the Slack connection each run for days, and
// a part that rebuilds more than it needs to while nothing is happening shows
// up only as a warm machine. So each of them reads its own processor time
// (user and system time together, as the operating system counts it for the
// process) once a minute and keeps the last quarter of an hour of readings in
// one small file under the product's state directory:
//
//	cpu-use/<part>-<pid>.json
//
// One file per process rather than per part, because two copies of a part can
// run at once while one replaces the other, and each has its own counter. The
// file is rewritten whole at each reading through the confined writer, and a
// file whose newest reading is more than an hour old is removed by the next
// copy of the same part that records. The share of a core each reading comes
// to is worked out by the read model (readmodel/cpuuse.go), not here.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
)

// CPUUseSchemaVersion is 1 and has never changed.
const CPUUseSchemaVersion = 1

const cpuUseDirectory = "cpu-use"

const (
	// CPUUseEvery is how often a part reads its own processor time.
	CPUUseEvery = time.Minute
	// CPUUseKeep is how far back a part keeps its readings: the ten minutes a
	// share is worked out over, with room for a late reading.
	CPUUseKeep = 15 * time.Minute
	// cpuUseForgetAfter is how old a file's newest reading is before the next
	// copy of the same part to record removes it.
	cpuUseForgetAfter = time.Hour
	// maxCPUUseReadings bounds one file, whatever a clock did.
	maxCPUUseReadings = 64
)

// CPUReading is one reading of a process's own processor time: how much it
// had used in all, since it started, at the moment it was read.
type CPUReading struct {
	At  time.Time     `json:"at"`
	CPU time.Duration `json:"cpu_ns"`
}

// CPUUse is one process's recent readings of its own processor time, oldest
// first.
type CPUUse struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	// Service is the part, as the services section names it.
	Service  string       `json:"service"`
	PID      int          `json:"pid"`
	Readings []CPUReading `json:"readings"`
}

// Newest is the latest reading, and false where there is none.
func (u CPUUse) Newest() (CPUReading, bool) {
	if len(u.Readings) == 0 {
		return CPUReading{}, false
	}
	return u.Readings[len(u.Readings)-1], true
}

func (u CPUUse) fileName() string {
	return u.Service + "-" + strconv.Itoa(u.PID) + ".json"
}

func (u CPUUse) Validate() error {
	var problems []error
	if u.SchemaVersion != CPUUseSchemaVersion {
		problems = append(problems, fmt.Errorf("cpu use schema version %d is not supported", u.SchemaVersion))
	}
	if err := domain.ValidateIdentifier("product id", string(u.ProductID)); err != nil {
		problems = append(problems, err)
	}
	if err := domain.ValidateIdentifier("service", u.Service); err != nil {
		problems = append(problems, err)
	}
	if u.PID <= 0 {
		problems = append(problems, errors.New("pid must be positive"))
	}
	if len(u.Readings) > maxCPUUseReadings {
		problems = append(problems, fmt.Errorf("a cpu use record holds at most %d readings", maxCPUUseReadings))
	}
	return errors.Join(problems...)
}

// CPUUseStore is one product's records of its parts' processor time.
type CPUUseStore struct {
	root      string
	stateRoot string
	anchor    string
	productID domain.ProductID
}

func NewCPUUseStore(root string, productID domain.ProductID) (*CPUUseStore, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("state root must be an absolute path")
	}
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	root, anchor, err := confinedStateRoot(root)
	if err != nil {
		return nil, fmt.Errorf("resolve the cpu use record's state root: %w", err)
	}
	return &CPUUseStore{
		root:      filepath.Join(home.ProductDirectory(root, string(productID)), cpuUseDirectory),
		stateRoot: root,
		anchor:    anchor,
		productID: productID,
	}, nil
}

// Root is the directory the records are kept in.
func (s *CPUUseStore) Root() string { return s.root }

// Record writes one process's readings whole, and removes any record of the
// same part whose newest reading is older than an hour before now.
func (s *CPUUseStore) Record(use CPUUse, now time.Time) error {
	use.SchemaVersion, use.ProductID = CPUUseSchemaVersion, s.productID
	if err := use.Validate(); err != nil {
		return err
	}
	encoded, err := json.Marshal(use)
	if err != nil {
		return fmt.Errorf("encode cpu use record: %w", err)
	}
	root, err := pinStateRoot(s.stateRoot, s.anchor)
	if err != nil {
		return fmt.Errorf("pin the cpu use record's state root: %w", err)
	}
	defer root.Close()
	directory := filepath.Join(filepath.FromSlash(home.ProductDirectoryWithin(s.stateRoot, string(s.productID))), cpuUseDirectory)
	if err := root.MakeDirectory(directory, 0o700); err != nil {
		return fmt.Errorf("create cpu use directory: %w", err)
	}
	if err := root.WriteFile(filepath.Join(directory, use.fileName()), encoded, 0o600, false); err != nil {
		return fmt.Errorf("record cpu use: %w", err)
	}
	others, _ := s.List()
	for _, other := range others {
		newest, ok := other.Newest()
		if other.Service != use.Service || other.PID == use.PID || (ok && now.Sub(newest.At) < cpuUseForgetAfter) {
			continue
		}
		if err := root.Remove(filepath.Join(directory, other.fileName())); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove an old cpu use record: %w", err)
		}
	}
	return root.Unchanged()
}

// Load is one process's record, and false where it has none.
func (s *CPUUseStore) Load(service string, pid int) (CPUUse, bool, error) {
	use, err := s.load(filepath.Join(s.root, CPUUse{Service: service, PID: pid}.fileName()))
	if errors.Is(err, os.ErrNotExist) {
		return CPUUse{}, false, nil
	}
	if err != nil {
		return CPUUse{}, false, err
	}
	return use, true, nil
}

// List is every record, ordered by part and then process. A record that
// cannot be read is left out and named in the error, so the rest are still
// read.
func (s *CPUUseStore) List() ([]CPUUse, error) {
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list cpu use records: %w", err)
	}
	var uses []CPUUse
	var problems []error
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		use, err := s.load(filepath.Join(s.root, entry.Name()))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			problems = append(problems, err)
			continue
		}
		uses = append(uses, use)
	}
	sort.Slice(uses, func(i, j int) bool {
		if uses[i].Service != uses[j].Service {
			return uses[i].Service < uses[j].Service
		}
		return uses[i].PID < uses[j].PID
	})
	return uses, errors.Join(problems...)
}

func (s *CPUUseStore) load(path string) (CPUUse, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return CPUUse{}, err
	}
	var use CPUUse
	if err := json.Unmarshal(raw, &use); err != nil {
		return CPUUse{}, fmt.Errorf("decode cpu use record %s: %w", filepath.Base(path), err)
	}
	if use.ProductID != s.productID {
		return CPUUse{}, fmt.Errorf("cpu use record %s belongs to product %q, not %q", filepath.Base(path), use.ProductID, s.productID)
	}
	if err := use.Validate(); err != nil {
		return CPUUse{}, fmt.Errorf("cpu use record %s: %w", filepath.Base(path), err)
	}
	return use, nil
}

// CPURecorder is one process reading its own processor time on a clock and
// keeping the readings in its record.
type CPURecorder struct {
	Store   *CPUUseStore
	Service string
	PID     int
	// Read is the process's own processor time so far; OwnCPUTime where nil.
	Read func() (time.Duration, error)
	// Now is the clock; time.Now where nil.
	Now func() time.Time

	readings []CPUReading
	loaded   bool
}

// Take reads once and writes the record. The first reading picks up what the
// same process recorded before it, which is what a scheduler that replaced
// its own program in place (keeping its process) finds; readings from a
// different process under a reused number are told apart by a counter that
// went backwards, and dropped.
func (r *CPURecorder) Take() error {
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	read := OwnCPUTime
	if r.Read != nil {
		read = r.Read
	}
	if !r.loaded {
		r.loaded = true
		if earlier, found, err := r.Store.Load(r.Service, r.PID); err == nil && found {
			r.readings = earlier.Readings
		}
	}
	used, err := read()
	if err != nil {
		return err
	}
	at := now().UTC()
	if last := len(r.readings) - 1; last >= 0 && (r.readings[last].CPU > used || !r.readings[last].At.Before(at)) {
		r.readings = nil
	}
	r.readings = append(r.readings, CPUReading{At: at, CPU: used})
	kept := r.readings[:0]
	for _, reading := range r.readings {
		if at.Sub(reading.At) <= CPUUseKeep {
			kept = append(kept, reading)
		}
	}
	if len(kept) > maxCPUUseReadings {
		kept = kept[len(kept)-maxCPUUseReadings:]
	}
	r.readings = kept
	return r.Store.Record(CPUUse{Service: r.Service, PID: r.PID, Readings: append([]CPUReading(nil), r.readings...)}, at)
}

// Run takes a reading now and then every CPUUseEvery until ctx ends. A reading
// that fails is said once, through say, and the clock goes on: the recording
// is a measurement of the part and never stops it.
func (r *CPURecorder) Run(ctx context.Context, say func(error)) {
	ticker := time.NewTicker(CPUUseEvery)
	defer ticker.Stop()
	failed := false
	for {
		if err := r.Take(); err != nil && !failed && say != nil {
			failed = true
			say(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
