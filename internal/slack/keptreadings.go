package slack

import (
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// What the feed keeps between its passes, so a pass over records nothing has
// written since the last one decodes nothing.
//
// A pass runs every fifteen seconds. Reading every run record, every
// conversation's whole event log, and the sweep log three times on each of
// them kept about a third of a core busy on a machine with nothing to report.
// What each pass says is unchanged: what is kept is exactly what the files
// held, and a file that changed in any way is read again
// (runstate/keptreading.go says why a file's stamp is enough to tell).

// recordedRuns lists every run record as RecordedReadable does, decoding only
// the records whose files changed since the last pass.
func (f *HarnessFeed) recordedRuns() ([]runstate.State, []runstate.Unreadable, error) {
	if f.runs == nil {
		f.runs = &runstate.KeptRecords{}
	}
	return f.Runs.RecordedKept(f.runs)
}

// keptLog is one conversation's event log as the last pass read it: the file,
// and how many positions it held. A log is only appended to, so the same file
// read again holds the same positions.
type keptLog struct {
	stamp     runstate.FileStamp
	positions uint64
}

// logUnchanged reports a conversation's log that holds nothing past the
// cursor: the file the last pass read, unchanged, with the cursor already at
// or past its end. Reading it again would say nothing, so it is not read. Any
// other case — a log never read, one that grew, one replaced, or a cursor
// behind its end because the posts that would have moved it failed — is read
// whole as before.
func (f *HarnessFeed) logUnchanged(conversationID string, cursor Cursor) (runstate.FileStamp, bool) {
	stamp, found, err := f.Conversations.EventLogStamp(conversationID)
	if err != nil || !found {
		return runstate.FileStamp{}, false
	}
	kept, held := f.logs[conversationID]
	return stamp, held && kept.stamp.Same(stamp) && cursor.Position >= kept.positions
}

// keepLog remembers what a pass read of a conversation's log, stamped before
// it was read, so a log appended to while it was read is read again.
func (f *HarnessFeed) keepLog(conversationID string, stamp runstate.FileStamp, positions int) {
	if f.logs == nil {
		f.logs = map[string]keptLog{}
	}
	f.logs[conversationID] = keptLog{stamp: stamp, positions: uint64(positions)}
}

// forgetLogs drops what is kept of every conversation this pass did not list,
// so a conversation that is gone is not remembered for the life of the sink.
func (f *HarnessFeed) forgetLogs(listed map[string]bool) {
	for id := range f.logs {
		if !listed[id] {
			delete(f.logs, id)
		}
	}
}

// passReading is what the feed derives from one listing of the sweep log: the
// tasks failing before their first turn, the product passes that keep
// failing, and the passes that recommended something on a proposed change.
// Each is derived by the read model, from the same listing, and kept instead
// of the listing, which on a product with months of passes is a hundred
// megabytes once decoded.
type passReading struct {
	failing         []readmodel.FailingTask
	failingProblem  string
	failures        []runstate.PassFailure
	failuresProblem string
	// recommending is every pass that recommended anything, in the log's
	// order: the only passes the owners' batches are read from.
	recommending []runstate.Sweep
	err          error
}

// keptPasses is the reading of one sweep log, and the file it was read from.
type keptPasses struct {
	path    string
	stamp   runstate.FileStamp
	reading passReading
}

// pathed is a sweep log that says where it is, which is what lets its reading
// be kept: a log nobody can stamp is read on every pass, as before.
type pathed interface {
	Path() string
}

// passesOf reads the sweep log, or takes what the last pass derived from it
// where the log is the same file, unchanged. A listing that ended on an error
// is never kept, because what stopped it may pass.
func (f *HarnessFeed) passesOf(log readmodel.Passes) passReading {
	var stamp runstate.FileStamp
	var path string
	if named, ok := log.(pathed); ok {
		path = named.Path()
		if stamped, found, err := runstate.StampFile(path); err == nil && found {
			stamp = stamped
			if f.passes.path == path && f.passes.stamp.Same(stamp) {
				return f.passes.reading
			}
		}
	}
	passes, unreadable, err := log.List()
	reading := passReading{err: err}
	reading.failing, reading.failingProblem = readmodel.FailingTasksRead(passes, err)
	reading.failures, reading.failuresProblem = readmodel.PassFailuresRead(passes, unreadable, err)
	for _, pass := range passes {
		if pass.Result != nil && len(pass.Result.Recommendations) > 0 {
			reading.recommending = append(reading.recommending, pass)
		}
	}
	if err == nil && path != "" {
		f.passes = keptPasses{path: path, stamp: stamp, reading: reading}
	}
	return reading
}
