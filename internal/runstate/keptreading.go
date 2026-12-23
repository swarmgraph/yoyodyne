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
	// saved is a stamp taken by another process and kept on disk with the
	// saved copy of ended run records (savedrunrecords.go), where info is nil.
	saved *savedStamp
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
	if s.info != nil && other.info != nil {
		return os.SameFile(s.info, other.info) && s.info.Size() == other.info.Size() && s.info.ModTime().Equal(other.info.ModTime())
	}
	// A stamp kept on disk is compared on what os.SameFile compares, the file's
	// device and number, beside its size and when it last changed.
	mine, ok := s.identity()
	theirs, theirsOK := other.identity()
	return ok && theirsOK && mine == theirs
}

// identity is the stamp as it is kept on disk, reporting false where there is
// no stamp or the platform gives no file number.
func (s FileStamp) identity() (savedStamp, bool) {
	if s.saved != nil {
		return *s.saved, true
	}
	if s.info == nil {
		return savedStamp{}, false
	}
	device, inode, ok := identityOf(s.info)
	if !ok {
		return savedStamp{}, false
	}
	return savedStamp{Device: device, Inode: inode, Size: s.info.Size(), Modified: s.info.ModTime().UnixNano()}, true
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
	// shown is a record of an ended run kept as RecordMemo keeps one: without
	// the text the status picture never reads (shownOf).
	shown bool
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
// What it holds whole is bounded by the runs still in progress, not by every
// run the product has had (docs/decisions/kept-run-records-are-bounded-by-work-in-flight.md).
// A run that has ended is kept as its file's stamp and the record without the
// text the status picture never reads (shownOf), and every reading through the
// memo is answered with that shortened record while the file is unchanged, so
// what a reading says does not depend on whether the record was decoded just
// now. It is safe for concurrent use, and it is for one product's run store: a
// memo handed to two stores would answer one store's run from the other's
// directory.
//
// Because of that shortening, a remembering store is for the status picture
// and nothing else: a reader of the document text or of a developer's or
// reviewer's summary reads the store itself. The run index is one such reader,
// and reads each record it indexes without the memo (indexRecord).
type RecordMemo struct {
	mu   sync.Mutex
	kept map[string]keptRecord
	// spends is what pricing a run read of each event log, by the log's path:
	// a run's own log and each merge queue review log charged to it. An event
	// log is only appended to, so a log whose stamp is unchanged prices the
	// same.
	spends map[string]keptSpend
	// prices is what each run was priced at, by run, with a stamp of every
	// file the price was read from (PriceRun).
	prices map[string]keptPrice
	// priced is how many runs readings through the memo have priced from
	// their files rather than taken from it.
	priced int
	// decoded is how many records readings through the memo have read from
	// disk since it was made.
	decoded int
	// changed says what the memo holds of ended runs has changed since it was
	// taken up from, or last saved to, the saved copy on disk
	// (savedrunrecords.go), so the copy is out of date.
	changed bool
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

// Holding is how many run records the memo holds whole, which are the runs not
// yet ended, and how many as their file's stamp with only what the status
// picture reads of them, which are the runs that have ended.
func (m *RecordMemo) Holding() (whole, shown int) {
	if m == nil {
		return 0, 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, record := range m.kept {
		if record.shown {
			shown++
		} else {
			whole++
		}
	}
	return whole, shown
}

// shownOf is what the memo keeps of a run that has ended: the record without
// the text no part of the status picture reads, which is most of what an ended
// run's record holds. A document publication's confirmed text is about four
// tenths of all run records' bytes, and the developer's and reviewer's
// summaries most of the rest of what is long. What is left out:
//
//   - the confirmed text of the document a run published, read only by the
//     run that publishes it, the wake for a landed design's build pieces, and
//     the run index (which reads without the memo);
//   - the developer's summaries, read only when a record is written;
//   - the reviewer's summary, except where it is the account an escalation was
//     raised with (State.EscalationReason), which surfaces do read.
//
// Everything else is kept as it was decoded, so every other field and every
// method over them answers exactly what the whole record does. A run whose
// record is written again is decoded again, and kept whole while it is not
// ended.
func shownOf(state State) State {
	if !state.Status.Terminal() {
		return state
	}
	if state.Document != nil && state.Document.Candidate.Content != "" {
		document := *state.Document
		document.Candidate.Content = ""
		state.Document = &document
	}
	state.DeveloperSummary, state.EarlierDeveloperSummaries = nil, nil
	if state.ReviewDecision != ReviewEscalate {
		state.ReviewSummary = ""
	}
	return state
}

// read is Read through the memo. The stamp is taken before the record is
// read, so a record replaced between the two is stamped older than what was
// decoded and is read again next time, never kept past a change. A run that
// has ended is answered as the memo keeps it (shownOf), the first time as
// every time after.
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
	if err != nil {
		m.forget(runID)
		return state, err
	}
	state = shownOf(state)
	if !stamped {
		m.forget(runID)
		return state, nil
	}
	if m.kept == nil {
		m.kept = map[string]keptRecord{}
	}
	shown := state.Status.Terminal()
	if previous, held := m.kept[runID]; shown || (held && previous.shown) {
		m.changed = true
	}
	m.kept[runID] = keptRecord{stamp: stamp, state: state, shown: shown}
	return state, nil
}

// forget drops what the memo keeps of one run, under the memo's lock.
func (m *RecordMemo) forget(runID string) {
	if previous, held := m.kept[runID]; held && previous.shown {
		m.changed = true
	}
	delete(m.kept, runID)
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
			m.forget(runID)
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

// keptPrice is one run's price and the files it was read from, each stamped
// before it was read: the run's record, its own event log, the merge queue's
// files its share of its reviews was read from, and each review log it was
// charged. A file that was not there is kept as absent, and must still be
// absent for the price to hold.
type keptPrice struct {
	files []keptFile
	price RunPrice
}

type keptFile struct {
	path  string
	stamp FileStamp
	found bool
}

// FileStamps stamps each file once for one reading, however many kept prices
// were read from it: every run admitted to a merge queue was priced from that
// queue's one index file. It is for one reading and nothing longer, since a
// stamp kept past its reading would hide a change. It is safe for concurrent
// use.
type FileStamps struct {
	mu      sync.Mutex
	stamped map[string]stampedFile
}

type stampedFile struct {
	stamp FileStamp
	found bool
	err   error
}

// NewFileStamps is a reading's stamps, none taken yet.
func NewFileStamps() *FileStamps { return &FileStamps{stamped: map[string]stampedFile{}} }

// stamp is StampFile, taken once per path for the reading. A nil FileStamps
// stamps every time.
func (f *FileStamps) stamp(path string) (FileStamp, bool, error) {
	if f == nil {
		return StampFile(path)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if taken, held := f.stamped[path]; held {
		return taken.stamp, taken.found, taken.err
	}
	stamp, found, err := StampFile(path)
	f.stamped[path] = stampedFile{stamp, found, err}
	return stamp, found, err
}

// StampingWith is a store over the same records whose kept prices are checked
// against stamps taken once for the reading (FileStamps).
func (s *Store) StampingWith(stamps *FileStamps) *Store {
	stamping := *s
	stamping.stamps = stamps
	return &stamping
}

// stillHolds reports every file a kept price was read from unchanged.
func (k keptPrice) stillHolds(stamps *FileStamps) bool {
	for _, file := range k.files {
		stamp, found, err := stamps.stamp(file.path)
		if err != nil || found != file.found || (found && !file.stamp.Same(stamp)) {
			return false
		}
	}
	return true
}

// Priced is how many runs readings through the memo have priced from their
// files rather than taken from it, since it was made.
func (m *RecordMemo) Priced() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.priced
}

// keptPrice is the price kept for a run whose files are all unchanged.
func (m *RecordMemo) keptPrice(s *Store, runID string) (RunPrice, bool) {
	if m == nil {
		return RunPrice{}, false
	}
	m.mu.Lock()
	kept, held := m.prices[runID]
	m.mu.Unlock()
	if !held || !kept.stillHolds(s.stamps) {
		return RunPrice{}, false
	}
	return kept.price, true
}

// stampAll stamps each file before it is read. A file that could not be
// stamped is left out, and keepPrice then keeps nothing.
func (m *RecordMemo) stampAll(paths []string) []keptFile {
	if m == nil {
		return nil
	}
	files := make([]keptFile, 0, len(paths))
	for _, path := range paths {
		stamp, found, err := StampFile(path)
		if err != nil {
			return nil
		}
		files = append(files, keptFile{path: path, stamp: stamp, found: found})
	}
	return files
}

// keepPrice keeps a run's price beside the stamps of the files it was read
// from: the record and the logs as this memo stamped them before reading
// them, and the queue's files stamped by stampAll. A price any of whose files
// this memo holds no stamp for is not kept, and is read afresh next time.
func (m *RecordMemo) keepPrice(s *Store, state State, price RunPrice, queueFiles []keptFile, logs []string) {
	if m == nil {
		return
	}
	queued := len(s.queueReviewFiles(state))
	eventLog, err := s.eventPath(state.RunID)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.priced++
	if _, had := m.prices[state.RunID]; had || state.Status.Terminal() {
		// An ended run's price is saved with the ended run records
		// (savedrunrecords.go), so the saved copy is out of date.
		m.changed = true
	}
	delete(m.prices, state.RunID)
	if err != nil || len(queueFiles) != queued {
		return
	}
	record, held := m.kept[state.RunID]
	if !held {
		return
	}
	files := append([]keptFile{{path: "", stamp: record.stamp, found: true}}, queueFiles...)
	path, _ := s.statePath(state.RunID)
	files[0].path = path
	for _, log := range append([]string{eventLog}, logs...) {
		if spent, held := m.spends[log]; held {
			files = append(files, keptFile{path: log, stamp: spent.stamp, found: true})
			continue
		}
		// A log that was not read is kept only as absent, and only while it
		// still is: a log that appeared since may hold what was not priced.
		if _, found, err := StampFile(log); err != nil || found {
			return
		}
		files = append(files, keptFile{path: log})
	}
	if m.prices == nil {
		m.prices = map[string]keptPrice{}
	}
	m.prices[state.RunID] = keptPrice{files: files, price: price}
}
