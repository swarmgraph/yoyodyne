package runstate

// Docket entries worked out from run records.
//
// A stop of a run that has a run record is listed from that record, one entry
// per stop (docs/designs/stopped-runs-design.md, step 2). The run record keeps
// every stop it made (runstop.go), each written once as the run stopped, so the
// record says which stops there were and when, and the docket's lines say which
// of them were put in front of the development manager. DocketStore.List reads
// the two together through the functions here, and writes nothing to either.

import (
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// stopOfLine is which of the run's recorded stops a stopped-run line on the
// docket is about, as an index into the record's stops, or -1 where it is about
// none the record keeps.
//
// A line that carries the stop it was written for names it exactly. One written
// before lines carried their stop is about the latest stop made at or before the
// line was written. A line written before any stop the record keeps is about a
// stop from before stops were kept, and one written after the run ended some
// other way than its last stop is about that ending, such as a merge queue run
// set aside or a change landed with environments still to check: neither is a
// stop on the record, and each is listed from its line.
func stopOfLine(state State, line triage.Entry) int {
	stops := state.Stops
	if len(stops) == 0 {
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

// runStopEntries is one entry for each stop of a run the docket lists: the
// earliest stop one of its lines is about, and every stop the run made after it.
// A stop with a line is listed with that line's account, the earliest where
// processes raced to write two; a stop with none is worked out from the record
// alone (stopEntry). Each carries the stop as the record keeps it and how long
// it has waited. The decisions are joined afterwards, by key and time.
func runStopEntries(state State, lines []triage.Entry, now time.Time) []triage.Entry {
	covering := make(map[int]triage.Entry, len(lines))
	first := len(state.Stops)
	for _, line := range lines {
		at := stopOfLine(state, line)
		if at < 0 {
			continue
		}
		if existing, lined := covering[at]; !lined || line.RecordedAt.Before(existing.RecordedAt) {
			covering[at] = line
		}
		first = min(first, at)
	}
	entries := make([]triage.Entry, 0, len(state.Stops)-first)
	for index := first; index < len(state.Stops); index++ {
		stop := state.Stops[index]
		entry, lined := covering[index]
		if !lined {
			entry = stopEntry(state, stop)
		}
		entry.Stop = docketStopRecord(stop, now)
		entries = append(entries, entry)
	}
	return entries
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
