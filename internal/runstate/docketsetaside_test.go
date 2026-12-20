package runstate

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// A merge queue run the development manager set aside is listed through the
// docket's one listing function as an entry of its own, keyed on the run, never
// folded into an earlier stop of the same run, and with nothing written on the
// run's record (docs/designs/stopped-runs-design.md, section 5).

const setAsideBy = "the development manager in conversation chat-set-aside"

// The queue entries a run's change was set aside from: the first, and the one it
// was readmitted as.
var (
	firstQueueEntry  = "mqe-" + strings.Repeat("a", 32)
	secondQueueEntry = "mqe-" + strings.Repeat("b", 32)
)

// succeed ends the run as a merge queue run ends once its change is admitted:
// succeeded and waiting in the queue, with no blocker and no stop of its own.
func (r *listedRun) succeed(t *testing.T, at time.Time) {
	t.Helper()
	succeeded := r.state
	succeeded.Status = StatusSucceeded
	succeeded.Phase = PhaseComplete
	succeeded.StopClass = ""
	succeeded.Blocker, succeeded.CheckFailure = "", nil
	succeeded.UpdatedAt = at
	succeeded.CompletedAt = &at
	succeeded.MergeQueue = &MergeQueueAdmissionRecord{EntryID: firstQueueEntry, Order: 7, TargetBranch: "main", Repository: "/repo", Mode: MergeQueueHarness, ApprovedHead: strings.Repeat("d", 40), AdmittedAt: at}
	if err := r.runs.Save(succeeded); err != nil {
		t.Fatalf("Save() of the success error = %v", err)
	}
	r.state = reload(t, r.runs, r.state.RunID)
}

// setAsideEntry is the line the queue's report of a set-aside writes, for the
// queue entry named, set aside at a moment; marked says whether it carries the
// mark lines carry from this build on, or is shaped as lines written before it.
func (r *listedRun) setAsideEntry(entryID string, at time.Time, marked bool) triage.Entry {
	queued := MergeQueueEntry{
		EntryID: entryID, Order: 7, TargetBranch: "main", RunID: r.state.RunID, WorkItemID: r.state.WorkItemID,
		ApprovedHead: strings.Repeat("d", 40),
	}
	handback := MergeQueueHandback{SetAside: "its run's record refuses every hand-back", SetAsideAt: &at, SetAsideBy: setAsideBy, ApprovedHead: queued.ApprovedHead}
	entry := SetAsideRunEntry(r.state, at, queued, handback)
	entry.Counters = triage.Counters{ReviewRounds: 1, ReviewRoundsCap: 4}
	if !marked {
		entry.SetAside = nil
	}
	return entry
}

func (r *listedRun) recordSetAside(t *testing.T, entry triage.Entry) bool {
	t.Helper()
	recorded, err := r.docket.RecordOnce(entry)
	if err != nil {
		t.Fatalf("RecordOnce() of the set-aside error = %v", err)
	}
	return recorded
}

func setAsidesOf(listed []triage.Entry) []triage.Entry {
	var found []triage.Entry
	for _, entry := range listed {
		if strings.Contains(entry.Failure, "set aside entry") {
			found = append(found, entry)
		}
	}
	return found
}

// A run that stopped, whose stop nobody has decided yet, and that then went on
// to succeed and was set aside in the merge queue is two entries: the stop,
// worked out from its record, and the set-aside, listed from its line. The
// undecided stop does not keep the set-aside's line from being written, and a
// decision made after the set-aside is the set-aside's alone.
func TestARunWithAnEarlierStopAndALaterSetAsideIsTwoEntries(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	first := run.state.StartedAt.Add(time.Hour)
	run.stop(t, first, StopChecks)
	run.line(t, first.Add(time.Minute))
	run.resume(t)
	succeeded := first.Add(2 * time.Hour)
	run.succeed(t, succeeded)
	setAt := succeeded.Add(time.Hour)
	if !run.recordSetAside(t, run.setAsideEntry(firstQueueEntry, setAt, true)) {
		t.Fatal("the set-aside's line was not written; an undecided earlier stop of the run took it for the same stop")
	}

	now := setAt.Add(time.Hour)
	listed := stopsOf(run.list(t, now), run.state.RunID)
	if len(listed) != 2 {
		t.Fatalf("listed %d entries for the run, want the stop and the set-aside: %+v", len(listed), listed)
	}
	setAside, stop := listed[0], listed[1]
	if setAside.SetAside == nil || setAside.SetAside.EntryID != firstQueueEntry || setAside.Stop != nil || !setAside.Undecided(now) ||
		setAside.Key != triage.Key(triage.ClassStoppedRun, run.state.RunID) {
		t.Fatalf("set-aside = %+v, want its own entry, keyed on the run, carrying no stop, and undecided", setAside)
	}
	if stop.SetAside != nil || stop.Stop == nil || !stop.Stop.StoppedAt.Equal(first) || !stop.Undecided(now) {
		t.Fatalf("stop = %+v, want the earlier stop worked out from the record, still undecided", stop)
	}

	run.decide(t, TriageDecisionWait, setAt.Add(30*time.Minute), "the development manager in conversation chat-1", nil)
	listed = stopsOf(run.list(t, now), run.state.RunID)
	if len(listed) != 2 || listed[0].Closed == nil || listed[0].Closed.Decision != TriageDecisionWait || listed[1].Closed != nil {
		t.Fatalf("after a wait on the set-aside: %+v, want the wait on the set-aside and the earlier stop still undecided", listed)
	}
}

// A set-aside reported twice is one entry, and a change readmitted and set
// aside again, from a new queue entry, is a second.
func TestASetAsideReportedTwiceIsOneEntryAndASecondSetAsideIsAnother(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	succeeded := run.state.StartedAt.Add(time.Hour)
	run.succeed(t, succeeded)
	setAt := succeeded.Add(time.Hour)
	if !run.recordSetAside(t, run.setAsideEntry(firstQueueEntry, setAt, true)) {
		t.Fatal("the first set-aside's line was not written")
	}
	if run.recordSetAside(t, run.setAsideEntry(firstQueueEntry, setAt.Add(time.Minute), true)) {
		t.Fatal("the same set-aside, reported again, wrote a second line")
	}
	readmitted := setAt.Add(10 * time.Minute)
	run.close(t, "readmit", readmitted)
	if run.recordSetAside(t, run.setAsideEntry(firstQueueEntry, readmitted.Add(time.Minute), true)) {
		t.Fatal("the same set-aside, reported again after its readmission, wrote a second line")
	}
	secondAt := readmitted.Add(time.Hour)
	if !run.recordSetAside(t, run.setAsideEntry(secondQueueEntry, secondAt, true)) {
		t.Fatal("the change set aside again from its new queue entry was not written")
	}

	now := secondAt.Add(time.Hour)
	setAsides := setAsidesOf(run.list(t, now))
	if len(setAsides) != 2 || setAsides[0].SetAside.EntryID != secondQueueEntry || !setAsides[0].Undecided(now) ||
		setAsides[1].SetAside.EntryID != firstQueueEntry || setAsides[1].Closed == nil || setAsides[1].Closed.Decision != "readmit" {
		t.Fatalf("set-asides = %+v, want the second undecided first and the first settled by its readmission", setAsides)
	}
}

// close records a closure the harness makes, as the readmission does.
func (r *listedRun) close(t *testing.T, decision string, at time.Time) {
	t.Helper()
	closure := testDocketClosure(testDocketEntry(r.state.RunID, r.state.WorkItemID), decision)
	closure.ClosedAt, closure.DecidedBy = at, setAsideBy
	if _, err := r.docket.Close(closure); err != nil {
		t.Fatalf("Close(%s) error = %v", decision, err)
	}
}

// A decision or a wait recorded on a set-aside line written before the mark
// still settles that entry: the line keeps its key, and the listing still reads
// it as an entry of its own after an earlier, decided stop of the run, so the
// entry does not come back undecided. The same holds of a marked line.
func TestADecisionRecordedOnASetAsideBeforeTheMarkStillSettlesIt(t *testing.T) {
	t.Parallel()
	for _, marked := range []bool{false, true} {
		run := newListedRun(t)
		first := run.state.StartedAt.Add(time.Hour)
		run.stop(t, first, StopChecks)
		run.line(t, first.Add(time.Minute))
		run.decide(t, TriageDecisionRepair, first.Add(2*time.Minute), "the development manager in conversation chat-1", nil)
		run.resume(t)
		succeeded := first.Add(2 * time.Hour)
		run.succeed(t, succeeded)
		setAt := succeeded.Add(time.Hour)
		if !run.recordSetAside(t, run.setAsideEntry(firstQueueEntry, setAt, marked)) {
			t.Fatalf("marked %t: the set-aside's line was not written", marked)
		}
		run.close(t, "readmit", setAt.Add(20*time.Minute))

		now := setAt.Add(48 * time.Hour)
		listed := stopsOf(run.list(t, now), run.state.RunID)
		if len(listed) != 2 {
			t.Fatalf("marked %t: listed %d entries for the run, want the stop and the set-aside: %+v", marked, len(listed), listed)
		}
		setAside, stop := listed[0], listed[1]
		if !strings.Contains(setAside.Failure, "set aside entry") || setAside.Stop != nil || setAside.Closed == nil ||
			setAside.Closed.Decision != "readmit" || setAside.Undecided(now) {
			t.Fatalf("marked %t: set-aside = %+v, want it settled by the readmission recorded on it", marked, setAside)
		}
		if stop.Stop == nil || stop.Closed == nil || stop.Closed.Decision != TriageDecisionRepair {
			t.Fatalf("marked %t: stop = %+v, want the earlier stop keeping its repair", marked, stop)
		}
	}
}

// Writing a set-aside's line and listing it write nothing on the run's record.
func TestASetAsideLeavesTheRunsRecordUnchanged(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	succeeded := run.state.StartedAt.Add(time.Hour)
	run.succeed(t, succeeded)
	path, err := run.runs.statePath(run.state.RunID)
	if err != nil {
		t.Fatalf("statePath() error = %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the run's record: %v", err)
	}
	run.recordSetAside(t, run.setAsideEntry(firstQueueEntry, succeeded.Add(time.Hour), true))
	run.list(t, succeeded.Add(2*time.Hour))
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the run's record changed under a set-aside (read error %v)", err)
	}
	if state := reload(t, run.runs, run.state.RunID); state.Status != StatusSucceeded || len(state.Stops) != len(run.state.Stops) || state.Blocker != "" {
		t.Fatalf("run = %+v, want it still succeeded with no stop added", state)
	}
}
