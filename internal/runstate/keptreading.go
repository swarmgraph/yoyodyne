package runstate

// Readings a long-running reader keeps between its passes, so a pass over
// records nothing has written since the last one decodes nothing.
//
// The Slack sink reads the product's records every fifteen seconds. Decoding
// every run record, every conversation's event log, and the sweep log on each
// of those passes kept about a third of a core busy on a machine with nothing
// to report. What makes keeping a reading safe is how these files are written:
// a run record is only ever replaced whole, by a rename, and a log is only
// ever appended to. So a file whose identity, size, and modification time are
// the ones a reading saw holds what that reading decoded.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// FileStamp is what says a file is the one an earlier reading saw: the same
// file on disk, of the same size, last changed at the same moment. A file
// replaced by a rename is a different file, and one appended to is larger.
type FileStamp struct {
	info os.FileInfo
}

// StampFile stamps the file at path, reporting false where there is none.
func StampFile(path string) (FileStamp, bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return FileStamp{}, false, nil
	}
	if err != nil {
		return FileStamp{}, false, err
	}
	return FileStamp{info: info}, true, nil
}

// Same reports two stamps of one unchanged file. A zero stamp is the same as
// nothing, so a reading that never stamped a file is never taken for current.
func (s FileStamp) Same(other FileStamp) bool {
	if s.info == nil || other.info == nil {
		return false
	}
	return os.SameFile(s.info, other.info) && s.info.Size() == other.info.Size() && s.info.ModTime().Equal(other.info.ModTime())
}

// KeptRecords is what a kept listing of the run records decoded, so that the
// next listing decodes only the records whose files changed since
// (RecordedKept). A record that would not read is tried again on every
// listing, as RecordedReadable tries it, because what refused it may have
// passed.
//
// Without SetAside it holds every record it decoded for as long as it is kept,
// which is about as much memory as one listing allocates. With it, a record
// the reader has finished with is held as its file's stamp alone, so what is
// held whole is bounded by the records the reader still needs rather than by
// every run the product has had. It is meant for a reader that lists them all
// again every few seconds, and it is not safe for concurrent use.
type KeptRecords struct {
	// SetAside, where set, is shown each record a listing holds whole, and
	// reports the ones the reader has finished with. Each of those is left out
	// of that listing and every later one while its file is unchanged, and is
	// held as its stamp alone; a record whose file changes is decoded and
	// shown again. Whatever the reader keeps of a record it sets aside, it
	// keeps itself, before it answers. It may change from one listing to the
	// next, as what the reader still needs does.
	SetAside func(State) bool

	kept  map[string]keptRecord
	aside map[string]FileStamp
	// decoded is how many records the last listing read from disk.
	decoded int
}

type keptRecord struct {
	stamp FileStamp
	state State
}

// Decoded is how many run records the last listing read from disk rather than
// took from what was kept, and none where nothing has been listed.
func (k *KeptRecords) Decoded() int {
	if k == nil {
		return 0
	}
	return k.decoded
}

// Whole is how many run records are held whole between listings.
func (k *KeptRecords) Whole() int {
	if k == nil {
		return 0
	}
	return len(k.kept)
}

// Aside is every run the last listing left out because SetAside had set it
// aside, by run id in order.
func (k *KeptRecords) Aside() []string {
	if k == nil {
		return nil
	}
	runs := make([]string, 0, len(k.aside))
	for runID := range k.aside {
		runs = append(runs, runID)
	}
	sort.Strings(runs)
	return runs
}

// RecordedKept lists every run record RecordedReadable does, in run order, and
// beside it each record that would not read, decoding only the records whose
// files changed since kept last listed them. A record kept.SetAside set aside
// is left out while its file is unchanged. It still looks at every record's
// file, so it is a reader of every record; what it saves is the decoding, and
// with SetAside the holding. The states share what they hold with kept, so a
// caller must not change them.
func (s *Store) RecordedKept(kept *KeptRecords) ([]State, []Unreadable, error) {
	return s.keptScanning(kept)
}

// keptScanning is scanning, with each record taken from kept where its file is
// the one kept last read, and left out where kept set it aside.
func (s *Store) keptScanning(k *KeptRecords) ([]State, []Unreadable, error) {
	k.decoded = 0
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, os.ErrNotExist) {
		k.kept, k.aside = nil, nil
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read run state directory: %w", err)
	}
	kept := make(map[string]keptRecord, len(k.kept))
	aside := make(map[string]FileStamp, len(k.aside))
	states := make([]State, 0, len(k.kept))
	var unreadable []Unreadable
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		runID := strings.TrimSuffix(entry.Name(), ".json")
		if !runIDPattern.MatchString(runID) {
			continue
		}
		// The stamp is taken before the record is read, so a record replaced
		// between the two is stamped older than what was decoded and is read
		// again next time, never kept past a change.
		stamp, found, err := StampFile(filepath.Join(s.root, entry.Name()))
		if err != nil || !found {
			stamp = FileStamp{}
		}
		if previous, held := k.aside[runID]; held && previous.Same(stamp) {
			aside[runID] = previous
			continue
		}
		var state State
		if previous, held := k.kept[runID]; held && previous.stamp.Same(stamp) {
			state = previous.state
		} else {
			k.decoded++
			state, err = s.Read(runID)
			if err != nil {
				unreadable = append(unreadable, s.unreadableAt(runID, err))
				continue
			}
		}
		if stamp.info != nil && k.SetAside != nil && k.SetAside(state) {
			aside[runID] = stamp
			continue
		}
		if stamp.info != nil {
			kept[runID] = keptRecord{stamp: stamp, state: state}
		}
		states = append(states, state)
	}
	k.kept, k.aside = kept, aside
	sort.Slice(states, func(i, j int) bool {
		return states[i].RunID < states[j].RunID
	})
	return states, unreadable, nil
}

// EventLogStamp stamps one conversation's event log, reporting false where it
// has none. A log is only appended to, so an unchanged stamp is a log holding
// exactly what it held when it was last read.
func (s *ConversationStore) EventLogStamp(conversationID string) (FileStamp, bool, error) {
	path, err := s.eventPathForConversation(conversationID)
	if err != nil {
		return FileStamp{}, false, err
	}
	return StampFile(path)
}

// RecordMemo is what Read decoded of each run record, kept between readings by
// a reader that builds the same picture again every few seconds: the
// dashboard's standing. Every reading still looks at every record's file, as
// often as it did, but decodes only the records whose files changed since an
// earlier reading decoded them, by the rule FileStamp says is enough to tell.
// A record that would not read is kept for no reading, so it is tried again
// every time, because what refused it may have passed.
//
// It holds every record its readings decoded, which is about as much memory as
// one reading allocates. It is safe for concurrent use, and it is for one
// product's run store: a memo handed to two stores would answer one store's
// run from the other's directory.
type RecordMemo struct {
	mu   sync.Mutex
	kept map[string]keptRecord
	// spends is what pricing a run read of each event log, by the log's path:
	// a run's own log and each merge queue review log charged to it. An event
	// log is only appended to, so a log whose stamp is unchanged prices the
	// same.
	spends map[string]keptSpend
	// decoded is how many records readings through the memo have read from
	// disk since it was made.
	decoded int
}

// Remembering is a store over the same records whose Read takes each record
// from memo where its file is the one memo last decoded. Every listing over
// it reads through Read, so they all decode only what changed. The states it
// returns share what they hold with memo, so a caller must not change them;
// the readings it is for show runs and change none.
func (s *Store) Remembering(memo *RecordMemo) *Store {
	remembering := *s
	remembering.memo = memo
	return &remembering
}

// Decoded is how many run records readings through the memo have read from
// disk rather than taken from it, since it was made.
func (m *RecordMemo) Decoded() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.decoded
}

// read is Read through the memo. The stamp is taken before the record is
// read, so a record replaced between the two is stamped older than what was
// decoded and is read again next time, never kept past a change.
func (m *RecordMemo) read(s *Store, runID string) (State, error) {
	path, err := s.statePath(runID)
	if err != nil {
		return State{}, err
	}
	stamp, found, stampErr := StampFile(path)
	stamped := stampErr == nil && found
	m.mu.Lock()
	if previous, held := m.kept[runID]; held && stamped && previous.stamp.Same(stamp) {
		m.mu.Unlock()
		return previous.state, nil
	}
	m.decoded++
	m.mu.Unlock()
	state, err := s.load(runID, true)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil || !stamped {
		delete(m.kept, runID)
		return state, err
	}
	if m.kept == nil {
		m.kept = map[string]keptRecord{}
	}
	m.kept[runID] = keptRecord{stamp: stamp, state: state}
	return state, nil
}

// keepOnly forgets every record a listing of the whole directory did not find,
// so what is kept is bounded by the records there are.
func (m *RecordMemo) keepOnly(listed map[string]bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for runID := range m.kept {
		if !listed[runID] {
			delete(m.kept, runID)
		}
	}
}

type keptSpend struct {
	stamp   FileStamp
	scanned eventSpend
}

// eventSpend is scanEventSpend through the memo, and scanEventSpend itself on
// a nil memo. A log that could not be read is kept for no reading.
func (m *RecordMemo) eventSpend(path string) (eventSpend, error) {
	if m == nil {
		return scanEventSpend(path)
	}
	stamp, found, err := StampFile(path)
	stamped := err == nil && found
	m.mu.Lock()
	if previous, held := m.spends[path]; held && stamped && previous.stamp.Same(stamp) {
		m.mu.Unlock()
		return previous.scanned, nil
	}
	m.mu.Unlock()
	scanned, err := scanEventSpend(path)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil || !stamped {
		delete(m.spends, path)
		return scanned, err
	}
	if m.spends == nil {
		m.spends = map[string]keptSpend{}
	}
	m.spends[path] = keptSpend{stamp: stamp, scanned: scanned}
	return scanned, nil
}
