package slack

import (
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/notify"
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

// recordedRuns lists the run records the feed still needs whole, decoding only
// the records whose files changed since the last pass.
//
// A run the feed has finished with is set aside: it is over, owes no step, is
// not waiting on the forge, and its stream's cursor is closed, so nothing more
// will be said about it while its record is unchanged. Of such a run the
// listing keeps its file's stamp, to see it change, and the feed keeps the
// little a status mark and an escalation are read from (finishedRun), so what
// is held whole between passes is bounded by the work in flight rather than by
// every run the product has had. Every listing still says which runs it set
// aside, and their streams are kept, so their cursors stay closed.
func (f *HarnessFeed) recordedRuns(cursors Cursors) ([]runstate.State, []runstate.Unreadable, error) {
	if f.runs == nil {
		f.runs = &runstate.KeptRecords{}
	}
	if f.finished == nil {
		f.finished = map[string]finishedRun{}
	}
	f.runs.SetAside = func(state runstate.State) bool {
		if !finishedWith(state, cursors.Streams[runStream(state.RunID)]) {
			return false
		}
		f.finished[state.RunID] = finishedOf(state)
		// A record read again has changed, so what was read back of it for an
		// escalation is read again too.
		delete(f.escalated, state.RunID)
		return true
	}
	states, unreadable, err := f.Runs.RecordedKept(f.runs)
	f.runs.SetAside = nil
	if err != nil {
		return nil, nil, err
	}
	aside := make(map[string]bool, len(f.finished))
	for _, runID := range f.runs.Aside() {
		aside[runID] = true
	}
	for runID := range f.finished {
		if !aside[runID] {
			delete(f.finished, runID)
		}
	}
	return states, unreadable, nil
}

// finishedWith reports a run the feed has nothing left to do with: over, owing
// no step, not counted as waiting on the forge, and with nothing left to say,
// which is what a closed cursor records.
func finishedWith(state runstate.State, cursor Cursor) bool {
	return cursor.Closed && !state.Outstanding() && !state.AwaitingForge()
}

// finishedRun is what the feed keeps of a run it set aside: what a thread's
// status mark is read from, and whether the run is a stoppage triage may have
// escalated to the operator.
type finishedRun struct {
	runID       string
	workItemID  string
	startedAt   time.Time
	updatedAt   time.Time
	completedAt time.Time
	status      notify.Status
	stopped     bool
}

func finishedOf(state runstate.State) finishedRun {
	return finishedRun{
		runID:       state.RunID,
		workItemID:  state.WorkItemID,
		startedAt:   state.StartedAt,
		updatedAt:   state.UpdatedAt,
		completedAt: completion(state),
		status:      notify.StatusOfRun(state),
		stopped:     stoppage(state),
	}
}

// stoppage is a run an escalated stoppage can be read from, by the rule
// readmodel.Escalations reads them by.
func stoppage(state runstate.State) bool {
	return state.WorkItemID != "" && state.Status.Terminal() && strings.TrimSpace(state.Blocker) != ""
}

// summaries is every run the feed knows of, whole or set aside, in run order.
func (f *HarnessFeed) summaries(states []runstate.State) []finishedRun {
	runs := make([]finishedRun, 0, len(states)+len(f.finished))
	for _, state := range states {
		runs = append(runs, finishedOf(state))
	}
	for _, run := range f.finished {
		runs = append(runs, run)
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].runID < runs[j].runID })
	return runs
}

// escalationRuns is the runs an escalated stoppage is read from: the runs held
// whole, with each item's latest stoppage in place of any earlier one. Where
// that latest stoppage was set aside, it is read back from its record only if
// triage escalated it to the operator, since that is the only stoppage the
// reading names, and what was read is kept while the record is unchanged and
// the escalation stands. A record that cannot be read back is read past and
// said once.
func (f *HarnessFeed) escalationRuns(states []runstate.State, unread map[string]bool) []runstate.State {
	if f.Decisions == nil || len(f.finished) == 0 {
		f.escalated = nil
		return states
	}
	// The latest stoppage per item, newest first as readmodel.Escalations
	// orders them: the later start, and the lower run id between equal starts.
	latest := map[string]finishedRun{}
	for _, run := range f.summaries(states) {
		if !run.stopped {
			continue
		}
		if held, found := latest[run.workItemID]; found && !run.startedAt.After(held.startedAt) {
			continue
		}
		latest[run.workItemID] = run
	}
	runs := make([]runstate.State, 0, len(states))
	for _, state := range states {
		if stoppage(state) && latest[state.WorkItemID].runID != state.RunID {
			continue
		}
		runs = append(runs, state)
	}
	items := make([]string, 0, len(latest))
	for item, run := range latest {
		if _, aside := f.finished[run.runID]; aside {
			items = append(items, item)
		}
	}
	sort.Strings(items)
	kept := map[string]runstate.State{}
	for _, item := range items {
		run := latest[item]
		// A triage record that cannot be read is left for the reading to say,
		// so the run is read back for it as if it were escalated.
		if counters, err := f.Decisions.Counters(item); err == nil {
			asked, held := f.escalated[run.runID]
			if !held {
				asked = runstate.State{RunID: run.runID, WorkItemID: item}
			}
			standing, decided := runstate.StandingAboutRunIn(asked, counters, time.Now())
			if decision := standing.TriageDecision(); !decided || !decision.EscalatesToOperator() {
				continue
			}
		}
		state, held := f.escalated[run.runID]
		if !held {
			read, err := f.Runs.Read(run.runID)
			if err != nil {
				f.readPast(unread, "run "+run.runID, err)
				continue
			}
			state = read
		}
		kept[run.runID] = state
		runs = append(runs, state)
	}
	f.escalated = kept
	return runs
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
