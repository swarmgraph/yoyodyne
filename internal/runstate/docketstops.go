package runstate

// Docket entries worked out from run records.
//
// A stop of a run that has a run record is listed from that record, one entry
// per stop and kind (docs/designs/stopped-runs-design.md, step 2): a stopped
// run, a run that died before it took its item, and an escalation. The run record keeps
// every stop it made (runstop.go), each written once as the run stopped, so the
// record says which stops there were and when, and the docket's lines say which
// of them were put in front of the development manager. DocketStore.List reads
// the two together through the functions here, and writes nothing to either.

import (
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// stopOfLine is which of the run's recorded stops a line on the docket for a
// stop of the run (docketStopKinds) is about, as an index into the record's
// stops, or -1 where it is about none the record keeps.
//
// A line that carries the stop it was written for names it exactly. One written
// before lines carried their stop is about the latest stop made at or before the
// line was written. A line written before any stop the record keeps is about a
// stop from before stops were kept, and one written after the run ended some
// other way than its last stop is about that ending, such as a merge queue run
// set aside or a change landed with environments still to check: neither is a
// stop on the record, and each is listed from its line. A line marked as a
// merge queue set-aside (triage.Entry.SetAside) is about none of the run's
// stops, whenever it was written; an older set-aside line, written before the
// mark, is told apart by the moment rule above.
func stopOfLine(state State, line triage.Entry) int {
	stops := state.Stops
	if len(stops) == 0 || line.SetAside != nil {
		return -1
	}
	if line.Stop != nil {
		for index, stop := range stops {
			if stop.StoppedAt.Equal(line.Stop.StoppedAt) {
				return index
			}
		}
		return -1
	}
	at := -1
	for index, stop := range stops {
		if !stop.StoppedAt.After(line.RecordedAt) {
			at = index
		}
	}
	if at < 0 {
		return -1
	}
	if at == len(stops)-1 {
		if _, current := state.CurrentStop(); !current && state.CompletedAt != nil &&
			state.CompletedAt.After(stops[at].StoppedAt) && !line.RecordedAt.Before(*state.CompletedAt) {
			return -1
		}
	}
	return at
}

// docketStopKinds are the kinds of docket entry that are a stop of a run, in the
// order one stop's entries are listed: a stopped run, a run that died before it
// took its item, and an escalation. Each is listed from the run's record where
// the record keeps the stop it is about.
var docketStopKinds = []triage.Class{triage.ClassStoppedRun, triage.ClassUnstartedRun, triage.ClassEscalation}

// isDocketStopKind reports a kind of entry that is a stop of a run.
func isDocketStopKind(class triage.Class) bool { return slices.Contains(docketStopKinds, class) }

// runStopEntries is the entries for each stop of a run the docket lists: the
// earliest stop one of its lines is about, and every stop the run made after it.
// Which kinds of entry a stop is comes from its lines and, for the stop the run
// is stopped on now, from the record as well (recordedKinds), so a kind the
// record shows and no line was written for is still listed. Each carries the
// stop as the record keeps it and how long it has waited. The decisions are
// joined afterwards, by key and time.
func runStopEntries(state State, lines []triage.Entry, now time.Time) []triage.Entry {
	covering := make(map[int]map[triage.Class]triage.Entry, len(lines))
	first := len(state.Stops)
	for _, line := range lines {
		at := stopOfLine(state, line)
		if at < 0 {
			continue
		}
		if covering[at] == nil {
			covering[at] = make(map[triage.Class]triage.Entry, 1)
		}
		// Processes that raced to write one stop wrote two lines; the earliest is
		// the one that describes when it was noticed.
		if existing, lined := covering[at][line.Class]; !lined || line.RecordedAt.Before(existing.RecordedAt) {
			covering[at][line.Class] = line
		}
		first = min(first, at)
	}
	var entries []triage.Entry
	current, stopped := state.CurrentStop()
	for index := first; index < len(state.Stops); index++ {
		stop := state.Stops[index]
		isCurrent := stopped && index == len(state.Stops)-1 && stop.StoppedAt.Equal(current.StoppedAt)
		var recorded []triage.Class
		if isCurrent || len(covering[index]) == 0 {
			recorded = recordedKinds(state, isCurrent)
		}
		for _, class := range docketStopKinds {
			line, lined := covering[index][class]
			if !lined && !slices.Contains(recorded, class) {
				continue
			}
			entry := stopEntryOf(state, stop, class, line, lined, isCurrent)
			entry.Stop = docketStopRecord(stop, now)
			entries = append(entries, entry)
		}
	}
	return entries
}

// recordedKinds is which kinds of entry the run's record makes of one of its
// stops. Only the stop the run is stopped on now can be told apart, because
// what says a run died before it took its item, or was escalated, is the run's
// current account of itself; any earlier stop reads as a stopped run. A stop is
// a stopped run as well as an escalation where the run also carries a blocker,
// as the docket's build dockets it.
func recordedKinds(state State, isCurrent bool) []triage.Class {
	switch {
	case !isCurrent:
	case state.DiedBeforeClaiming():
		return []triage.Class{triage.ClassUnstartedRun}
	case state.Escalated() && strings.TrimSpace(state.Blocker) != "":
		return []triage.Class{triage.ClassStoppedRun, triage.ClassEscalation}
	case state.Escalated():
		return []triage.Class{triage.ClassEscalation}
	}
	return []triage.Class{triage.ClassStoppedRun}
}

// stopEntryOf is one kind of entry for one stop of a run.
//
// A stopped run with a line is listed with that line's account. A run that died
// before it took its item, and an escalation, are built from the record where
// the record still says the stop is current (UnstartedRunEntry,
// EscalationEntry); a line written for one keeps only what the record cannot
// say: when the line was written, which the decisions are joined by, the item's
// counters as they were read then, and what the repository was found to hold.
// A stop with no line is listed at the moment it was made, which is when its
// wait began, with its counters marked unread until the docket's build joins
// them. Where the record cannot give a valid entry of the kind — an escalation
// whose raiser wrote no reason, say — the line stands, or, with none, the stop
// is listed as a stopped run, so it is never dropped.
func stopEntryOf(state State, stop RunStop, class triage.Class, line triage.Entry, lined, isCurrent bool) triage.Entry {
	var entry triage.Entry
	switch {
	case class == triage.ClassStoppedRun && lined:
		return line
	case class == triage.ClassStoppedRun || !isCurrent:
		if lined {
			return line
		}
		return stopEntry(state, stop)
	case class == triage.ClassUnstartedRun:
		entry = UnstartedRunEntry(state, stop.StoppedAt)
	default:
		entry = EscalationEntry(state, stop.StoppedAt)
	}
	entry.StopClassUnknown = entry.StopClass != "" && !StopClass(entry.StopClass).Valid()
	if lined {
		entry.RecordedAt = line.RecordedAt
		entry.Counters, entry.CountersProblem = line.Counters, line.CountersProblem
		if class == triage.ClassEscalation {
			entry.Artifacts.Found = line.Artifacts.Found
		}
	} else {
		entry.Counters = triage.Counters{RepairAttempts: state.RepairAttempts}
		entry.CountersProblem = stopCountersUnread
	}
	if err := entry.Validate(); err != nil {
		if lined {
			return line
		}
		return stopEntry(state, stop)
	}
	return entry
}

// stopEntry is a stop worked out from the run record alone, for a stop the
// docket holds no line for: a run that stopped again after its first stop was
// docketed. It is listed at the moment the run stopped, which is when its wait
// began, and carries what the stop itself kept of why: the run's own words, the
// failing check, and the reviewer's summary and findings.
func stopEntry(state State, stop RunStop) triage.Entry {
	evidence := stop.Evidence
	entry := triage.Entry{
		SchemaVersion:    triage.SchemaVersion,
		Key:              triage.Key(triage.ClassStoppedRun, state.RunID),
		Class:            triage.ClassStoppedRun,
		ProductID:        state.ProductID,
		RunID:            state.RunID,
		WorkItemID:       state.WorkItemID,
		WorkItemTitle:    state.WorkItemTitle,
		RecordedAt:       stop.StoppedAt.UTC(),
		StopClass:        stop.Reason.Name(),
		StopClassUnknown: stop.Reason != "" && !stop.Reason.Valid(),
		Failure:          boundRecordedText(evidence.Says, triage.MaxBlockerBytes, stopEvidenceCutNote),
		Summary:          boundRecordedText(evidence.ReviewSummary, triage.MaxMessageBytes, stopEvidenceCutNote),
		Artifacts:        DocketArtifacts(state),
		// The item's budget is its triage record's, which this package reads but
		// cannot measure against the configured limits. The docket's build joins
		// the record onto every entry it lists and clears this; a reader of the
		// bare listing is told the figures were not read rather than shown zeros.
		Counters:        triage.Counters{RepairAttempts: state.RepairAttempts},
		CountersProblem: stopCountersUnread,
	}
	if strings.TrimSpace(evidence.CheckCommand) != "" {
		entry.Check = &triage.Check{
			Command:  evidence.CheckCommand,
			ExitCode: evidence.CheckExitCode,
			Output:   boundRecordedText(evidence.CheckOutput, triage.MaxCheckOutputBytes, stopEvidenceCutNote),
		}
	}
	for _, finding := range evidence.Findings[:min(len(evidence.Findings), triage.MaxFindings)] {
		entry.Findings = append(entry.Findings, triage.Finding{
			Severity: finding.Severity,
			Message:  boundRecordedText(finding.Message, triage.MaxMessageBytes, stopEvidenceCutNote),
			File:     finding.File,
			Line:     finding.Line,
		})
	}
	if strings.TrimSpace(entry.Failure) == "" {
		entry.StopUnrecorded = "the run's record kept no words of its own for this stop beyond its reason, " + string(stop.Reason)
	}
	return entry
}

// stopCountersUnread is what an entry worked out from a run record says of its
// counters until the docket's build joins the item's triage record onto it.
const stopCountersUnread = "this stop was listed from the run's record, and the item's triage record is joined only where the docket is built for the development manager"

// docketStopRecord is a recorded stop in the shape an entry carries it, with how
// long it has waited at the moment the docket is listed.
func docketStopRecord(stop RunStop, now time.Time) *triage.StopRecord {
	record := &triage.StopRecord{
		Attempt:      stop.Attempt,
		StoppedAt:    stop.StoppedAt,
		Step:         string(stop.Step),
		Candidate:    stop.Candidate,
		Kept:         stop.Kept,
		Reason:       stop.Reason.Name(),
		Cause:        stop.Cause.Name(),
		CauseSays:    stop.Cause.Describe(),
		Charged:      stop.Charged,
		Unrecognised: stop.Unrecognised,
	}
	if waited := now.Sub(stop.StoppedAt); waited > 0 {
		record.Waited = waited
	}
	return record
}
