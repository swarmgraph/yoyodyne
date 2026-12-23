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
//
// The runs it reads are the ones its lines name, the ones the run index names
// as keeping a stop listed from the record that is not settled for good
// (RunStop.Listed, runIndexEntry.ListedStops, settledforgood.go), and the ones it names for a publication the
// record may list (runIndexEntry.Publication), so a stop or a publication that
// has no line is still found (docs/designs/stopped-runs-design.md, how the
// list finds a stopped run, and finding escalations, start failures and
// publications without their lines). A run found more than one way is read
// once and listed once.

import (
	"errors"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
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
// earlier of the earliest stop one of its lines is about and the earliest stop
// carrying the mark that it is listed from the record, and every stop the run
// made after it.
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
	if marked := state.earliestListedStop(); marked >= 0 {
		first = min(first, marked)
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
		listedAsStopped := false
		for _, class := range docketStopKinds {
			line, lined := covering[index][class]
			if !lined && !slices.Contains(recorded, class) {
				continue
			}
			entry := stopEntryOf(state, stop, class, line, lined, isCurrent)
			// A kind the record cannot give is listed as a stopped run, and a stop
			// is listed as a stopped run once.
			if entry.Class == triage.ClassStoppedRun {
				if listedAsStopped {
					continue
				}
				listedAsStopped = true
			}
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

// stopEntryOf is one kind of entry for one stop of a run, always built from
// the run's record (docs/designs/stopped-runs-decisions.md, section 7, point 1).
//
// The stop the run is stopped on now is built from the record as it stands: a
// stopped run by currentStopEntry, so it says what the record says of it now,
// such as an environment's refusal or a continuation the harness declined; a
// run that died before it took its item, and an escalation, by
// UnstartedRunEntry and EscalationEntry. An earlier stop is built from what the
// stop kept (stopEntry), because only the current stop can be told apart as
// anything but a stopped run (recordedKinds); where its line was written for
// another kind, the line's kind is kept (earlierKindEntry).
//
// A line written for the stop gives only what the record cannot say: when the
// line was written, which the decisions in the docket's decision log are joined
// by, the item's counters as they were read then, and what the repository was
// found to hold. Its account of the stop (failure, check, findings, summary,
// blocker) is not read, so where the record and the line disagree the entry
// says what the record says. A stop with no line is listed at the moment it
// was made, which is when its wait began, with its counters marked unread
// until the docket's build joins them. Where the record cannot give a valid
// entry of the kind, such as an escalation whose raiser wrote no reason, the
// stop is listed as stopEntry builds it, never from the line, so it is never
// dropped.
func stopEntryOf(state State, stop RunStop, class triage.Class, line triage.Entry, lined, isCurrent bool) triage.Entry {
	var entry triage.Entry
	switch {
	case class == triage.ClassStoppedRun && isCurrent:
		entry = currentStopEntry(state, stop)
	case class == triage.ClassStoppedRun || (!isCurrent && !lined):
		return withLine(state, stopEntry(state, stop), line, lined)
	case !isCurrent:
		entry = earlierKindEntry(state, stop, line)
	case class == triage.ClassUnstartedRun:
		entry = UnstartedRunEntry(state, stop.StoppedAt)
	default:
		entry = EscalationEntry(state, stop.StoppedAt)
	}
	if isCurrent {
		entry.StopClassUnknown = entry.StopClass != "" && !StopClass(entry.StopClass).Valid()
	}
	entry = withLine(state, entry, line, lined)
	if err := entry.Validate(); err != nil {
		return withLine(state, stopEntry(state, stop), line, lined)
	}
	return entry
}

// earlierKindEntry is an earlier stop whose line was written for a run that
// died before it took its item, or for an escalation. The record says which
// kind only of the stop the run is stopped on now, so the line's kind, and the
// key the decisions in the docket's decision log are joined by, are kept, and
// so is who raised an escalation and to say what, which the record keeps only
// for its current stop. Everything else comes from what the stop kept
// (stopEntry). An escalation carries no findings or check, as EscalationEntry
// builds one.
func earlierKindEntry(state State, stop RunStop, line triage.Entry) triage.Entry {
	entry := stopEntry(state, stop)
	entry.Class, entry.Key = line.Class, triage.Key(line.Class, state.RunID)
	entry.StopUnrecorded = ""
	if line.Class == triage.ClassEscalation {
		entry.Escalation = line.Escalation
		entry.Findings, entry.Check, entry.Summary = nil, nil, ""
	}
	return entry
}

// withLine puts on an entry built from the run's record what the stop's line
// says and the record cannot: when the line was written, the item's counters
// as they were read then, and what the repository was found to hold. An entry
// with no line has its counters marked unread until the docket's build joins
// them.
func withLine(state State, entry triage.Entry, line triage.Entry, lined bool) triage.Entry {
	if !lined {
		entry.Counters = triage.Counters{RepairAttempts: state.RepairAttempts}
		entry.CountersProblem = stopCountersUnread
		return entry
	}
	entry.RecordedAt = line.RecordedAt
	entry.Counters, entry.CountersProblem = line.Counters, line.CountersProblem
	entry.Artifacts.Found = line.Artifacts.Found
	return entry
}

// currentStopEntry is the stop the run is stopped on now, with no line, worked
// out from the run's record as it stands: what the stop kept, and what the
// record still says about it beside that — the blocker, the environment's
// refusal, a stall or a check stage the harness continues or has declined to
// continue — as a line written when the run stopped carried it. A run that
// carries no blocker gives the reason it ended as its failure, as the stop
// keeps it. Where the record cannot give a valid entry, the caller lists the
// stop as stopEntry builds it.
func currentStopEntry(state State, stop RunStop) triage.Entry {
	failure := ""
	if strings.TrimSpace(state.Blocker) == "" {
		failure = boundRecordedText(strings.TrimSpace(state.Failure), triage.MaxBlockerBytes, stopEvidenceCutNote)
	}
	entry := StoppedRunEntry(state, stop.StoppedAt, failure)
	entry.StopRequested = requestedStopOf(stop)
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
	entry.StopRequested = requestedStopOf(stop)
	return entry
}

// requestedStopOf is the development manager's request that the run stop, as
// the stop that carried it out keeps it (RunStop.Requested), in the shape an
// entry carries it, and nil for any other stop. A cancelled run whose stop
// carries no request has it joined by the docket's build from the store of
// stop requests.
func requestedStopOf(stop RunStop) *triage.RequestedStop {
	asked := stop.Requested
	if asked == nil {
		return nil
	}
	return &triage.RequestedStop{
		By:           oneline.Bound(asked.By, triage.MaxMessageBytes),
		At:           asked.At.UTC(),
		Reason:       oneline.Bound(asked.Reason, triage.MaxMessageBytes),
		Decision:     asked.Decision,
		Landed:       true,
		SupersededBy: asked.SupersededBy,
	}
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

// unreadableListedRun is a run the run index names as keeping a stop listed
// from its record, or for a publication its record may list, whose record would
// not read.
type unreadableListedRun struct {
	RunID      string
	WorkItemID string
	// PublicationOnly is a run the index named for its publication alone, with
	// no stop it keeps listed from its record.
	PublicationOnly bool
	// Says is what the listing says of it (unreadableRecordSays).
	Says string
	// At is the latest moment the index knows of the run: when it ended where
	// it holds that, or else when it started; for a record the index already
	// holds as unreadable, when its file last changed.
	At time.Time
}

// runsForTheDocket is every run the run index names as keeping a stop listed
// from its record (runIndexEntry.ListedStops) or for a publication its record
// may list (runIndexEntry.Publication), read through the store once each, in
// run order, and every such run whose record would not read. It chooses the
// runs through the index rather than reading every record. A record the index
// names that will not read is returned as unreadable rather than left out, and
// so is one the index already holds as unreadable that it still names either
// way.
func (s *Store) runsForTheDocket() ([]State, []unreadableListedRun, error) {
	index, err := s.runIndex()
	if err != nil {
		return nil, nil, err
	}
	var states []State
	var unreadable []unreadableListedRun
	for _, runID := range chosenBy(index, func(entry runIndexEntry) bool {
		return entry.ListedStops || entry.Publication || entry.DocumentListed
	}) {
		state, err := s.Read(runID)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			entry := index.Runs[runID]
			at := entry.EndedAt
			if at.IsZero() {
				at = entry.StartedAt
			}
			unreadable = append(unreadable, unreadableListedRun{RunID: runID, WorkItemID: entry.WorkItemID, PublicationOnly: !entry.ListedStops && !entry.DocumentListed,
				Says: unreadableRecordSays(runID, err.Error()), At: at})
			continue
		}
		states = append(states, state)
	}
	ids := make([]string, 0, len(index.Unreadable))
	for runID, left := range index.Unreadable {
		if left.ListedStops || left.Publication || left.DocumentListed {
			ids = append(ids, runID)
		}
	}
	sort.Strings(ids)
	for _, runID := range ids {
		left := index.Unreadable[runID]
		unreadable = append(unreadable, unreadableListedRun{RunID: runID, WorkItemID: left.WorkItemID, PublicationOnly: !left.ListedStops && !left.DocumentListed,
			Says: unreadableRecordSays(runID, left.Reason), At: left.Modified.UTC()})
	}
	return states, unreadable, nil
}

// unlinedStopEntries is the entries of every run read for the listing that
// keeps a stop listed from its record and that no line has placed, each listed
// from its record alone. The runs go in the order of their earliest such stop,
// then by run.
func unlinedStopEntries(runs map[string]State, placed map[string]bool, now time.Time) []triage.Entry {
	var pending []State
	for runID, state := range runs {
		if !placed[runID] && state.earliestListedStop() >= 0 {
			pending = append(pending, state)
		}
	}
	slices.SortFunc(pending, func(a, b State) int {
		if order := a.Stops[a.earliestListedStop()].StoppedAt.Compare(b.Stops[b.earliestListedStop()].StoppedAt); order != 0 {
			return order
		}
		return strings.Compare(a.RunID, b.RunID)
	})
	var entries []triage.Entry
	for _, state := range pending {
		placed[state.RunID] = true
		entries = append(entries, runStopEntries(state, nil, now)...)
	}
	return entries
}

// unreadableStopEntries is one entry for each run the run index names as
// keeping a stop listed from its record, or for its publication, whose record
// would not read and which no line for a stop, or for a run named for its
// publication alone no publication line, names. It says only that the record
// could not be read (List puts that on it), so the run is never dropped from
// the list. A run such a line names is listed through that line instead; a
// merge queue set-aside is never one of its run's stops (stopOfLine), so its
// line does not stand for them.
//
// It is listed as a stopped run whichever field named it, because a
// publication entry has to name the request or branch the forge is asked by,
// and a record that will not read names neither.
func unreadableStopEntries(productID domain.ProductID, unreadable []unreadableListedRun, recorded []triage.Entry) []triage.Entry {
	var entries []triage.Entry
	for _, left := range unreadable {
		lined := slices.ContainsFunc(recorded, func(line triage.Entry) bool {
			if strings.TrimSpace(line.RunID) != left.RunID {
				return false
			}
			if left.PublicationOnly && line.Class == triage.ClassPublication {
				return true
			}
			return isDocketStopKind(line.Class) && line.SetAside == nil
		})
		if lined {
			continue
		}
		at := left.At
		if at.IsZero() {
			at = time.Unix(0, 0).UTC()
		}
		entries = append(entries, triage.Entry{
			SchemaVersion:  triage.SchemaVersion,
			Key:            triage.Key(triage.ClassStoppedRun, left.RunID),
			Class:          triage.ClassStoppedRun,
			ProductID:      productID,
			RunID:          left.RunID,
			WorkItemID:     left.WorkItemID,
			RecordedAt:     at,
			StopUnrecorded: unreadableRunSays(left.PublicationOnly),
			// The item's budget is joined by the docket's build, as for every
			// entry listed from a record (stopCountersUnread).
			CountersProblem: stopCountersUnread,
		})
	}
	return entries
}

// unreadableRunSays is what an entry for a run whose record would not read says
// was lost with it.
func unreadableRunSays(publicationOnly bool) string {
	if publicationOnly {
		return "the run's record could not be read, so nothing of its unfinished publication " +
			"could be listed from it"
	}
	return "the run's record could not be read, so nothing of why the run stopped " +
		"could be listed from it"
}
