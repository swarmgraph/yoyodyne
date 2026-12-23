package runstate

// One reading of the tracker's two whole-set listings, shared by every status
// reading the product makes, whichever process makes it.
//
// A status reading asks the tracker for every item and for what is ready
// (internal/readmodel, sharedlisting.go). `yoyo status`, the dashboard, Slack,
// the health observation handed to every scheduled pass, and the recurring
// passes each make one, from processes of their own, and every bd process opens
// the whole store under one exclusive lock. So each reading held the store for
// two full listings, the readings did not know about each other, and a write
// arriving behind a few of them waited out its own limit.
//
// So the reading is kept here, and a status reading asks for it rather than for
// the tracker: one begun recently enough is handed over as it is, and only where
// none was does the caller make one, under a lock every caller on the machine
// queues on, so that the callers queued behind it are handed the one it made.
// The caller making one is handed the reading kept before it, however old, so
// that it can carry the closed items forward and list only the unfinished work
// rather than every item again (internal/readmodel, sharedlisting.go).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
)

// TrackerReadingSchemaVersion is 2 from when the document is kept smaller
// (compactTrackerReading): an item's plain notes are left out where its framed
// notes say them, and a listing of what is ready whose every item is the same
// item in the listing of every item is kept as those items' identifiers. A
// document of version 1, which keeps both whole, is still read.
const TrackerReadingSchemaVersion = 2

// maxTrackerReadingBytes bounds the document: the two listings it carries are
// each bounded by what the tracker client keeps of one bd answer.
const maxTrackerReadingBytes = 512 << 20

// TrackerReading is one reading of every item the tracker holds and of what it
// reports ready, and when it began. A listing that failed carries what it said
// beside the last good listing, where there was one, so the callers queued
// behind a reading the tracker did not answer are told so and shown what it
// last answered rather than each asking the tracker again.
type TrackerReading struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	// StartedAt is when the reading began, before either listing was asked for,
	// so every write the tracker finished before it is in what it carries.
	StartedAt    time.Time        `json:"started_at"`
	Every        []beads.WorkItem `json:"every,omitempty"`
	EveryFailure string           `json:"every_failure,omitempty"`
	Ready        []beads.WorkItem `json:"ready,omitempty"`
	ReadyFailure string           `json:"ready_failure,omitempty"`
	// WholeAt is when the last listing of every item, closed work included,
	// began, and ClosedAt when the closed items were last brought up to date,
	// by that listing or by a listing of the closed items changed since. The
	// readings between them list only unfinished work and carry the closed
	// items forward from the reading before (internal/readmodel,
	// sharedlisting.go). Zero is a reading that carries nothing forward.
	WholeAt  time.Time `json:"whole_at,omitzero"`
	ClosedAt time.Time `json:"closed_at,omitzero"`
	// Closed is the closed items carried forward where the reading's own
	// listing failed and Every carries none, so the next reading can still
	// carry them rather than listing every item again.
	Closed []beads.WorkItem `json:"closed,omitempty"`
	// EveryAt and ReadyAt are when the listings Every and Ready carry were
	// taken. Where the reading's own listing succeeded that is StartedAt. Where
	// it failed, the last good listing is carried in its place with the time it
	// was taken, and the failure is said beside it (internal/readmodel,
	// sharedlisting.go). Zero on a reading whose listing succeeded is
	// StartedAt, and zero beside a failure is no listing carried at all.
	EveryAt time.Time `json:"every_at,omitzero"`
	ReadyAt time.Time `json:"ready_at,omitzero"`
	// ReadyIDs is, in a document as kept, the listing of what is ready as the
	// identifiers of the items in Every it is; read back, Ready holds them
	// again and ReadyIDs is empty.
	ReadyIDs []string `json:"ready_ids,omitempty"`
}

// CarriesEvery reports whether the reading carries a listing of every item,
// its own or the last good one kept in place of a failed one, and when it was
// taken.
func (r TrackerReading) CarriesEvery() (time.Time, bool) {
	return carriedAt(r.EveryFailure, r.EveryAt, r.StartedAt)
}

// CarriesReady is CarriesEvery for the listing of what is ready.
func (r TrackerReading) CarriesReady() (time.Time, bool) {
	return carriedAt(r.ReadyFailure, r.ReadyAt, r.StartedAt)
}

func carriedAt(failure string, at, started time.Time) (time.Time, bool) {
	switch {
	case !at.IsZero():
		return at, true
	case failure == "":
		return started, true
	default:
		return time.Time{}, false
	}
}

// TrackerReadingStore is where the product's shared reading is kept, one file
// under the product beside the other records the status reads.
type TrackerReadingStore struct {
	root      string
	productID domain.ProductID
	now       func() time.Time
}

func NewTrackerReadingStore(root string, productID domain.ProductID) (*TrackerReadingStore, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("state root must be an absolute path")
	}
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	return &TrackerReadingStore{
		root:      home.ProductDirectory(root, string(productID)),
		productID: productID,
		now:       time.Now,
	}, nil
}

// Path names the document, so a failure can say where it is.
func (s *TrackerReadingStore) Path() string { return filepath.Join(s.root, "tracker-reading.json") }

// Share hands over a reading that began no more than fresh before it was asked
// for, making one with read where none did. Callers queue on one lock across
// processes, so a caller that arrives while a reading is being made waits for
// it and is handed it, rather than asking the tracker behind it.
//
// ctx bounds only the wait for the lock; read is called with none of it, and is
// what bounds its own listings. read is handed the reading kept before, however
// old, so it can carry forward what has not changed, or nil where none is kept.
// read says whether what it read may be kept for
// others: a reading its own caller abandoned may not. Share fails only where it
// has no reading to hand over: one it made and could not keep is handed over
// all the same, and the next caller makes its own.
func (s *TrackerReadingStore) Share(ctx context.Context, fresh time.Duration, read func(kept *TrackerReading) (TrackerReading, bool)) (TrackerReading, error) {
	asked := s.now()
	release, err := s.lock(ctx)
	if err != nil {
		return TrackerReading{}, err
	}
	defer release()
	var previous *TrackerReading
	if kept, err := s.read(); err == nil {
		if !kept.StartedAt.Before(asked.Add(-fresh)) {
			return kept, nil
		}
		previous = &kept
	}
	started := s.now()
	reading, keep := read(previous)
	reading.SchemaVersion, reading.ProductID, reading.StartedAt = TrackerReadingSchemaVersion, s.productID, started.UTC()
	if reading.EveryFailure == "" {
		reading.EveryAt = reading.StartedAt
	}
	if reading.ReadyFailure == "" {
		reading.ReadyAt = reading.StartedAt
	}
	if keep {
		_ = s.write(reading)
	}
	return reading, nil
}

// KeepSummary makes the summary of the kept reading where none stands for it,
// under the document's lock, so that the first status readings on a new build
// take the summary rather than each decoding the document. The supervisor
// calls it as a new build starts (readmodel.KeepSummaries). No document is no
// failure: there is nothing to summarize.
func (s *TrackerReadingStore) KeepSummary(ctx context.Context) error {
	release, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer release()
	info, err := os.Stat(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect the shared tracker reading: %w", err)
	}
	if _, ok := s.readCopy(FileStamp{info: info}); ok {
		return nil
	}
	// What this process holds of the document is passed over, so that reading
	// it decodes the document and makes the summary.
	s.forgetReading()
	_, err = s.read()
	return err
}

// read is the kept reading. No document, or one this build cannot read, is
// answered as an error, which Share reads as no reading kept. It is called
// only under the document's lock, which is what lets it write the summary.
func (s *TrackerReadingStore) read() (TrackerReading, error) {
	file, err := os.Open(s.Path())
	if err != nil {
		return TrackerReading{}, err
	}
	defer file.Close()
	// The document is only ever replaced whole, by a rename, so the stamp of
	// the file opened is the stamp of what is read from it
	// (savedtrackerreading.go).
	info, err := file.Stat()
	if err != nil {
		return TrackerReading{}, fmt.Errorf("inspect the shared tracker reading: %w", err)
	}
	stamp := FileStamp{info: info}
	if kept, ok := s.keptReading(stamp); ok {
		return kept, nil
	}
	reading, fromCopy := s.readCopy(stamp)
	if fromCopy {
		trackerReadingCopiesRead.Add(1)
	} else {
		encoded, err := io.ReadAll(io.LimitReader(file, maxTrackerReadingBytes+1))
		if err != nil {
			return TrackerReading{}, fmt.Errorf("read the shared tracker reading: %w", err)
		}
		if len(encoded) > maxTrackerReadingBytes {
			return TrackerReading{}, fmt.Errorf("the shared tracker reading is over %d bytes", maxTrackerReadingBytes)
		}
		trackerReadingDecodes.Add(1)
		if err := json.Unmarshal(encoded, &reading); err != nil {
			return TrackerReading{}, fmt.Errorf("decode the shared tracker reading: %w", err)
		}
		// No summary could stand for this document, so this reader, which holds
		// the document's lock, makes one, and the readers after it take that.
		if reading.SchemaVersion == TrackerReadingSchemaVersion && reading.ProductID == s.productID {
			if back, err := s.writeCopy(stamp, reading, encoded); err == nil {
				reading = back
			}
		}
	}
	if reading.SchemaVersion != TrackerReadingSchemaVersion && reading.SchemaVersion != 1 {
		return TrackerReading{}, fmt.Errorf("shared tracker reading schema version %d is not supported", reading.SchemaVersion)
	}
	if reading.ProductID != s.productID {
		return TrackerReading{}, fmt.Errorf("shared tracker reading belongs to product %q, not %q", reading.ProductID, s.productID)
	}
	if err := expandTrackerReading(&reading); err != nil {
		return TrackerReading{}, err
	}
	reading.SchemaVersion = TrackerReadingSchemaVersion
	s.keepReading(stamp, reading)
	return reading, nil
}

// The document is decoded whole by every status reading on the machine, which
// on this repository's own factory is a call a minute from the director alone,
// and on that factory it reached 93 MB: most of it the items' notes, kept twice,
// once with the boundaries between appends (FramedNotes) and once without
// (Notes), and a second copy of every ready item. Both copies are derived from
// what the document keeps once, so it keeps that and derives the rest when it
// is read, which is cheaper than decoding them.

// compactTrackerReading is reading as it is kept: an item's Notes left out
// where FramedNotes is set, since Notes is beads.PlainNotes of it, and Ready
// kept as identifiers where every ready item is the item of that identifier in
// Every. It shares nothing reading's callers change.
//
// Every item's long text is put back in its fields first, where a summary held
// it (savedtrackerreading.go), so what is written is the whole of every item
// whatever the reading was taken from.
func compactTrackerReading(reading TrackerReading) TrackerReading {
	whole := func(items []beads.WorkItem) []beads.WorkItem {
		if items == nil {
			return nil
		}
		filled := make([]beads.WorkItem, len(items))
		for at, item := range items {
			filled[at] = withText(item)
		}
		return filled
	}
	compact := func(items []beads.WorkItem) []beads.WorkItem {
		for at := range items {
			if items[at].FramedNotes != "" {
				items[at].Notes = ""
			}
		}
		return items
	}
	reading.Every, reading.Ready, reading.Closed = whole(reading.Every), whole(reading.Ready), whole(reading.Closed)
	if ids, ok := readyAsIdentifiers(reading.Ready, reading.Every); ok {
		reading.Ready, reading.ReadyIDs = nil, ids
	}
	reading.Every, reading.Ready, reading.Closed = compact(reading.Every), compact(reading.Ready), compact(reading.Closed)
	return reading
}

// readyAsIdentifiers is the identifiers of ready, where each of its items is
// the item of the same identifier in every, unchanged in every field.
func readyAsIdentifiers(ready, every []beads.WorkItem) ([]string, bool) {
	if len(ready) == 0 {
		return nil, false
	}
	byID := make(map[string]int, len(every))
	for at, item := range every {
		byID[item.ID] = at
	}
	ids := make([]string, len(ready))
	for at, item := range ready {
		in, found := byID[item.ID]
		if !found || !reflect.DeepEqual(every[in], item) {
			return nil, false
		}
		ids[at] = item.ID
	}
	return ids, true
}

// expandTrackerReading undoes compactTrackerReading on a reading as it was
// kept. A document naming a ready item its listing of every item lacks is
// refused, as one that will not decode is.
func expandTrackerReading(reading *TrackerReading) error {
	expand := func(items []beads.WorkItem) {
		for at := range items {
			if items[at].FramedNotes != "" && items[at].Notes == "" {
				items[at].Notes = beads.PlainNotes(items[at].FramedNotes)
			}
		}
	}
	expand(reading.Every)
	expand(reading.Ready)
	expand(reading.Closed)
	if len(reading.ReadyIDs) == 0 {
		return nil
	}
	byID := make(map[string]int, len(reading.Every))
	for at, item := range reading.Every {
		byID[item.ID] = at
	}
	ready := make([]beads.WorkItem, len(reading.ReadyIDs))
	for at, id := range reading.ReadyIDs {
		in, found := byID[id]
		if !found {
			return fmt.Errorf("the shared tracker reading lists %s as ready and not among every item", id)
		}
		ready[at] = reading.Every[in]
	}
	reading.Ready, reading.ReadyIDs = ready, nil
	return nil
}

func (s *TrackerReadingStore) write(reading TrackerReading) error {
	compact := compactTrackerReading(reading)
	encoded, err := json.Marshal(compact)
	if err != nil {
		return fmt.Errorf("encode the shared tracker reading: %w", err)
	}
	if len(encoded) > maxTrackerReadingBytes {
		return fmt.Errorf("the shared tracker reading is %d bytes, limit is %d", len(encoded), maxTrackerReadingBytes)
	}
	temporary, err := os.CreateTemp(s.root, ".tracker-reading-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary shared tracker reading: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return fmt.Errorf("secure temporary shared tracker reading: %w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		temporary.Close()
		return fmt.Errorf("write temporary shared tracker reading: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary shared tracker reading: %w", err)
	}
	// The copy is stamped with the new document's file before the document is
	// put in place, so no reader ever finds the copy stamped for a document it
	// was not made from; a rename keeps the file's stamp. A copy that cannot be
	// made costs readers the longer decode, never the document.
	// What this process keeps of the new document is what the copy gives back,
	// so it is handed exactly what another process taking the copy would be.
	var kept *keptTrackerReading
	if info, err := os.Stat(temporaryPath); err == nil {
		if back, err := s.writeCopy(FileStamp{info: info}, compact, encoded); err == nil && expandTrackerReading(&back) == nil {
			back.SchemaVersion = TrackerReadingSchemaVersion
			kept = &keptTrackerReading{stamp: FileStamp{info: info}, reading: back}
		}
	}
	if err := os.Rename(temporaryPath, s.Path()); err != nil {
		return fmt.Errorf("replace shared tracker reading: %w", err)
	}
	if kept != nil {
		s.keepReading(kept.stamp, kept.reading)
	}
	return nil
}

func (s *TrackerReadingStore) lock(ctx context.Context) (func(), error) {
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return nil, fmt.Errorf("create product state directory: %w", err)
	}
	file, err := os.OpenFile(s.Path()+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open shared tracker reading lock: %w", err)
	}
	if err := lockStateFile(ctx, file); err != nil {
		file.Close()
		return nil, fmt.Errorf("wait for the shared tracker reading: %w", err)
	}
	return func() { _ = releaseStateFile(file) }, nil
}
