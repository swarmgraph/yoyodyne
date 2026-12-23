package runstate

// A saved copy, on disk, of what a RecordMemo keeps of every ended run, so a
// command that runs once, such as `yoyo status`, takes an ended run's record
// from one file instead of decoding the record itself.
//
// A memo lives as long as its process, and `yoyo status` is a new process
// every time it is called: every call decoded every run record the product has
// kept, the largest single part of what a call cost
// (docs/decisions/kept-run-records-are-bounded-by-work-in-flight.md, rules 7
// to 9). The copy is one file beside the run index holding, for each ended
// run, its file's stamp and its record as the memo keeps it (shownOf). A
// record whose file still has that stamp is taken from the copy; any other is
// decoded from its own file, as before, and the copy is written again with it.
// A run still in progress is never in the copy, so it is always decoded.
//
// The copy is written whole, under its own lock, by whichever reader finds it
// out of date, and published by a rename, so an interrupted write leaves the
// earlier copy. A copy that is missing, cut short, for another product, or
// written by another build or in a format this build does not read is
// ignored, and the next save replaces it: what this build keeps of a record,
// and which records it accepts, may differ from another build's. It is a saved
// reading and nothing else: nothing waits on it, nothing is owed through it,
// and deleting it costs one slower call.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"

	harnessbuild "github.com/mason-bryant/yoyodyne/internal/buildinfo"
)

// SavedRunRecordsName is the file name of the saved copy, beside the run
// index. It is exported for internal/home/hometest, which leaves the copy out
// of its search for a test's process number: the copy repeats every ended
// run's record, with the process numbers of many past runs in it.
const SavedRunRecordsName = ".ended-run-records.json"

const (
	savedRunRecordsVersion = 1
	savedRunRecordsName    = SavedRunRecordsName
	savedRunRecordsLock    = ".ended-run-records.lock"
	// maxSavedRunRecordsBytes bounds the copy. An ended record as the memo
	// keeps it is about ten kilobytes, so this is room for about a hundred
	// thousand runs; past it nothing is saved and every record is decoded.
	maxSavedRunRecordsBytes = 1 << 30
)

// savedStamp is a FileStamp as it is kept on disk: what os.SameFile compares,
// the file's device and number, and its size and when it last changed.
type savedStamp struct {
	Device   uint64 `json:"device"`
	Inode    uint64 `json:"inode"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified_ns"`
}

type savedRunRecords struct {
	Version int    `json:"version"`
	Build   string `json:"build"`
	// Shape is a digest of the run record's Go type, so a build whose record
	// has other fields never reads a copy written without them, even where
	// both builds name the same commit.
	Shape   string           `json:"shape"`
	Product string           `json:"product"`
	Records []savedRunRecord `json:"records"`
	// Prices is what each ended run was priced at, with a stamp of every file
	// the price was read from, as the memo keeps it (keptPrice), so a named
	// epic's cost is not read again from its runs' event logs while none of
	// them has changed.
	Prices []savedRunPrice `json:"prices,omitempty"`
}

type savedRunPrice struct {
	Files []savedPriceFile `json:"files"`
	Price RunPrice         `json:"price"`
}

// savedPriceFile is one file a price was read from: its stamp where it was
// there, and none where it was absent and must still be.
type savedPriceFile struct {
	Path  string      `json:"path"`
	Stamp *savedStamp `json:"stamp,omitempty"`
}

type savedRunRecord struct {
	Stamp savedStamp `json:"stamp"`
	State State      `json:"state"`
}

// SavedRunRecordsPath is where the store's saved copy of ended run records is
// kept, beside the run index.
func (s *Store) SavedRunRecordsPath() string {
	return filepath.Join(s.root, savedRunRecordsName)
}

// TakeUpSaved fills the memo with the ended runs the store's saved copy holds,
// for a memo that has decoded nothing yet, and reports how many it took. A
// copy that is missing or that this build cannot use takes nothing and is
// replaced by the next SaveTo; the reason it was not used is returned for a
// caller that wants to say it, and changes no answer.
func (m *RecordMemo) TakeUpSaved(s *Store) (int, error) {
	if m == nil || s == nil {
		return 0, nil
	}
	saved, err := readSavedRunRecords(s)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.changed = true
	if err != nil {
		return 0, err
	}
	if m.kept == nil {
		m.kept = make(map[string]keptRecord, len(saved.Records))
	}
	taken := 0
	for _, record := range saved.Records {
		runID := record.State.RunID
		if _, held := m.kept[runID]; held {
			continue
		}
		stamp := record.Stamp
		m.kept[runID] = keptRecord{stamp: FileStamp{saved: &stamp}, state: record.State, shown: true}
		taken++
	}
	for _, price := range saved.Prices {
		runID := price.Price.RunID
		if _, held := m.prices[runID]; held {
			continue
		}
		files := make([]keptFile, 0, len(price.Files))
		for _, file := range price.Files {
			kept := keptFile{path: file.Path, found: file.Stamp != nil}
			if file.Stamp != nil {
				stamp := *file.Stamp
				kept.stamp = FileStamp{saved: &stamp}
			}
			files = append(files, kept)
		}
		if m.prices == nil {
			m.prices = map[string]keptPrice{}
		}
		m.prices[runID] = keptPrice{files: files, price: price.Price}
	}
	m.changed = taken != len(saved.Records)
	return taken, nil
}

// readSavedRunRecords is the store's saved copy, refused where this build
// cannot trust it.
func readSavedRunRecords(s *Store) (savedRunRecords, error) {
	file, err := os.Open(s.SavedRunRecordsPath())
	if err != nil {
		return savedRunRecords{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return savedRunRecords{}, err
	}
	if info.Size() > maxSavedRunRecordsBytes {
		return savedRunRecords{}, fmt.Errorf("the saved copy of ended run records is %d bytes, limit is %d", info.Size(), maxSavedRunRecordsBytes)
	}
	encoded, err := io.ReadAll(io.LimitReader(file, maxSavedRunRecordsBytes))
	if err != nil {
		return savedRunRecords{}, err
	}
	var saved savedRunRecords
	if err := json.Unmarshal(encoded, &saved); err != nil {
		return savedRunRecords{}, fmt.Errorf("the saved copy of ended run records does not read: %w", err)
	}
	switch {
	case saved.Version != savedRunRecordsVersion:
		return savedRunRecords{}, fmt.Errorf("the saved copy of ended run records is in format %d and this build reads %d", saved.Version, savedRunRecordsVersion)
	case saved.Build != harnessbuild.Commit() || saved.Shape != recordShape():
		return savedRunRecords{}, errors.New("the saved copy of ended run records was written by another build")
	case saved.Product != string(s.productID):
		return savedRunRecords{}, fmt.Errorf("the saved copy of ended run records is for product %q", saved.Product)
	}
	for _, record := range saved.Records {
		if !runIDPattern.MatchString(record.State.RunID) || !record.State.Status.Terminal() || record.State.ProductID != s.productID {
			return savedRunRecords{}, fmt.Errorf("the saved copy of ended run records holds a record it should not: %q", record.State.RunID)
		}
	}
	for _, price := range saved.Prices {
		if !runIDPattern.MatchString(price.Price.RunID) || len(price.Files) == 0 {
			return savedRunRecords{}, fmt.Errorf("the saved copy of ended run records holds a price it should not: %q", price.Price.RunID)
		}
		for _, file := range price.Files {
			if !filepath.IsAbs(file.Path) {
				return savedRunRecords{}, fmt.Errorf("the saved copy of ended run records prices run %s from a file with no full path", price.Price.RunID)
			}
		}
	}
	return saved, nil
}

// SaveTo writes the memo's ended runs to the store's saved copy where they
// have changed since it was taken up or last saved, and reports whether it
// wrote. A run is saved only with a stamp another process can compare. Failing
// to save costs the next process the decoding, not this one its answer.
func (m *RecordMemo) SaveTo(s *Store) (bool, error) {
	if m == nil || s == nil {
		return false, nil
	}
	m.mu.Lock()
	if !m.changed {
		m.mu.Unlock()
		return false, nil
	}
	saved := savedRunRecords{Version: savedRunRecordsVersion, Build: harnessbuild.Commit(), Shape: recordShape(), Product: string(s.productID)}
	for _, record := range m.kept {
		stamp, ok := record.stamp.identity()
		if !record.shown || !ok || len(record.state.UnknownValues) > 0 {
			continue
		}
		saved.Records = append(saved.Records, savedRunRecord{Stamp: stamp, State: record.state})
	}
prices:
	for runID, kept := range m.prices {
		if record, held := m.kept[runID]; !held || !record.shown {
			continue
		}
		price := savedRunPrice{Price: kept.price}
		for _, file := range kept.files {
			entry := savedPriceFile{Path: file.path}
			if file.found {
				stamp, ok := file.stamp.identity()
				if !ok {
					continue prices
				}
				entry.Stamp = &stamp
			}
			price.Files = append(price.Files, entry)
		}
		saved.Prices = append(saved.Prices, price)
	}
	m.changed = false
	m.mu.Unlock()
	sort.Slice(saved.Prices, func(i, j int) bool { return saved.Prices[i].Price.RunID < saved.Prices[j].Price.RunID })
	sort.Slice(saved.Records, func(i, j int) bool { return saved.Records[i].State.RunID < saved.Records[j].State.RunID })

	failed := func(err error) (bool, error) {
		m.mu.Lock()
		m.changed = true
		m.mu.Unlock()
		return false, err
	}
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return failed(fmt.Errorf("create run state directory: %w", err))
	}
	lock, err := os.OpenFile(filepath.Join(s.root, savedRunRecordsLock), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return failed(fmt.Errorf("open the lock of the saved copy of ended run records: %w", err))
	}
	defer lock.Close()
	if err := lockStateFile(context.Background(), lock); err != nil {
		return failed(fmt.Errorf("lock the saved copy of ended run records: %w", err))
	}
	defer func() { _ = releaseStateFile(lock) }()
	if err := replaceIndexFile(s.root, s.SavedRunRecordsPath(), "saved copy of ended run records", saved, maxSavedRunRecordsBytes, false); err != nil {
		return failed(err)
	}
	return true, nil
}

// recordShape is a digest of the run record's Go type: every field's name,
// type and tag, through every type it holds.
var recordShape = sync.OnceValue(func() string { return typeShape(reflect.TypeFor[State]()) })

// typeShape is a digest of a Go type: every field's name, type and tag,
// through every type it holds, so a copy written for one shape of a type is
// never read as another.
func typeShape(of reflect.Type) string {
	var shape strings.Builder
	seen := map[reflect.Type]bool{}
	var describe func(reflect.Type)
	describe = func(t reflect.Type) {
		fmt.Fprintf(&shape, "%s/%s:%s(", t.PkgPath(), t.Name(), t.Kind())
		defer shape.WriteString(")")
		if seen[t] {
			return
		}
		seen[t] = true
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			describe(t.Elem())
		case reflect.Map:
			describe(t.Key())
			describe(t.Elem())
		case reflect.Struct:
			for index := range t.NumField() {
				field := t.Field(index)
				fmt.Fprintf(&shape, "%s `%s` ", field.Name, field.Tag)
				describe(field.Type)
			}
		}
	}
	describe(of)
	sum := sha256.Sum256([]byte(shape.String()))
	return hex.EncodeToString(sum[:])
}
