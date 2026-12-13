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
// It holds every record it decoded for as long as it is kept, which is about
// as much memory as one listing allocates; it is meant for a reader that lists
// them all again every few seconds. It is not safe for concurrent use.
type KeptRecords struct {
	kept map[string]keptRecord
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

// RecordedKept lists every run record RecordedReadable does, in run order, and
// beside it each record that would not read, decoding only the records whose
// files changed since kept last listed them. It still looks at every record's
// file, so it is a reader of every record; what it saves is the decoding. The
// states share what they hold with kept, so a caller must not change them.
func (s *Store) RecordedKept(kept *KeptRecords) ([]State, []Unreadable, error) {
	return s.keptScanning(kept)
}

// keptScanning is scanning, with each record taken from kept where its file is
// the one kept last read.
func (s *Store) keptScanning(k *KeptRecords) ([]State, []Unreadable, error) {
	k.decoded = 0
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, os.ErrNotExist) {
		k.kept = nil
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read run state directory: %w", err)
	}
	kept := make(map[string]keptRecord, len(k.kept))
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
		if previous, held := k.kept[runID]; held && previous.stamp.Same(stamp) {
			kept[runID] = previous
			states = append(states, previous.state)
			continue
		}
		k.decoded++
		state, err := s.Read(runID)
		if err != nil {
			unreadable = append(unreadable, s.unreadableAt(runID, err))
			continue
		}
		if stamp.info != nil {
			kept[runID] = keptRecord{stamp: stamp, state: state}
		}
		states = append(states, state)
	}
	k.kept = kept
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
