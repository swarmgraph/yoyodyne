package runstate

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// maxEncodedDocketEntryBytes bounds one encoded entry, including the trailing
// newline. The writer and the reader share it, so an entry that was written is
// always one that can be read back.
const maxEncodedDocketEntryBytes = 128 << 10

// closureReasonCutNote says a decision's reasoning was cut to what the record
// carries, and where the whole of it is. The decision was recorded on the work
// item before the entry was closed, so there is somewhere to send a reader.
const closureReasonCutNote = "\n[cut; the work item's own notes carry the whole of this reasoning]"

// DocketStore is where the work that has stopped moving is collected, in the
// same operating-system state root as the runs and the reports and beside them
// rather than among them. It is append-only per product, for the reason the
// report log is: an entry outlives the run that produced it, and a run whose
// state is settled and whose artifacts are cleaned up leaves a stoppage that is
// still the development manager's to decide.
//
// There are two logs and not one. The first is what stopped, written where it
// stopped; the second is what was decided about it, written where somebody
// decided. Keeping them apart is what lets a decision take an entry off the
// docket without rewriting the record of the stoppage — which is a record every
// scan re-derives, so an edited one would either be undone by the next build or
// have to be defended against it.
//
// It is also the one place the docket is listed (List), and so the one place an
// entry a reader is shown is built: a stop of a run that has a run record is
// worked out from that record, and every other entry is read from its line.
type DocketStore struct {
	root      string
	productID domain.ProductID
	// runs is the product's run records, which List works stops out from.
	runs *Store
	// now is the listing's clock, for how long each stop has waited.
	now func() time.Time
	// stuckMergeAge is how long a publication may wait on the forge before the
	// listing works it out from its run's record as stuck (triage.stuck_merge_age).
	// Zero is a store opened without the configuration, which works out only the
	// publications stuck whatever their age, and those an earlier build already
	// lined (recordedPublication).
	stuckMergeAge time.Duration
}

func NewDocketStore(root string, productID domain.ProductID) (*DocketStore, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("state root must be an absolute path")
	}
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	runs, err := NewStore(root, productID)
	if err != nil {
		return nil, err
	}
	return &DocketStore{
		root:      home.ProductDirectory(root, string(productID)),
		productID: productID,
		runs:      runs,
		now:       time.Now,
	}, nil
}

// WithClock is the store listing against another clock, for a test that says
// how long a stop has waited.
func (s *DocketStore) WithClock(now func() time.Time) *DocketStore {
	copied := *s
	copied.now = now
	return &copied
}

// WithStuckMergeAge is the store listing a publication waiting on the forge as
// stuck once it has waited the configured age (triage.stuck_merge_age). No
// docket line is written for one: this age is what puts it on the list.
func (s *DocketStore) WithStuckMergeAge(age time.Duration) *DocketStore {
	copied := *s
	copied.stuckMergeAge = age
	return &copied
}

func (s *DocketStore) Root() string { return s.root }

// Path names the log itself, so a failure can say where the docket actually is.
func (s *DocketStore) Path() string { return filepath.Join(s.root, "docket.jsonl") }

// ClosurePath names the log of decisions that settled entries. It is a second
// append-only log beside the first rather than a rewrite of it, for the reason
// the first is append-only: an entry is written once as the work stops, and a
// record that is never revised is one no interrupted process can leave
// half-written. What a closure changes is what a reader is shown, and that is a
// join rather than an edit.
func (s *DocketStore) ClosurePath() string { return filepath.Join(s.root, "docket-closed.jsonl") }

// WindowPath names where the development manager's docket window last stopped.
func (s *DocketStore) WindowPath() string { return filepath.Join(s.root, "docket-window.json") }

// docketWindow is the one record at WindowPath.
type docketWindow struct {
	Position triage.WindowPosition `json:"position"`
}

// WindowPosition reads where the last docket window stopped, which is where the
// next one resumes. A product whose window has never been recorded stands at the
// oldest end of the docket, which is not a failure to read.
//
// It is kept per product beside the docket rather than on a conversation,
// because the docket is per product and so is the role that decides it: a fresh
// conversation for that role resuming the walk is the point, since a window that
// restarted at every `--new` would show the same oldest few forever.
func (s *DocketStore) WindowPosition() (triage.WindowPosition, error) {
	data, err := os.ReadFile(s.WindowPath())
	if errors.Is(err, os.ErrNotExist) {
		return triage.WindowPosition{}, nil
	}
	if err != nil {
		return triage.WindowPosition{}, fmt.Errorf("read the docket window: %w", err)
	}
	var recorded docketWindow
	if err := json.Unmarshal(data, &recorded); err != nil {
		return triage.WindowPosition{}, fmt.Errorf("decode the docket window: %w", err)
	}
	return recorded.Position, nil
}

// RecordWindowPosition records where a docket window stopped. It replaces the
// record whole, since only the latest position means anything, and it is written
// the way every replaced record here is — whole, synced, and named by a rename —
// so an interrupted write leaves the last position rather than half of one.
func (s *DocketStore) RecordWindowPosition(position triage.WindowPosition) error {
	if len(position.Key) > triage.MaxKeyBytes {
		return fmt.Errorf("docket window key is %d bytes, limit is %d", len(position.Key), triage.MaxKeyBytes)
	}
	return replaceJSONFile(s.root, s.WindowPath(), "docket window", docketWindow{Position: position})
}

// RecordOnce records one entry and reports whether this call is what created
// it. Docketing is idempotent because the thing it describes is one event: a
// run stops once, and the process that stopped it and the sweep that settles it
// afterwards must between them produce one entry rather than two. So the entry's
// key decides, and an entry whose key is already on the docket changes nothing
// and is not an error — asking twice about one stoppage means the same thing the
// second time.
//
// A key whose entry a decision settled is different, and is recorded again. What
// the key names is a run or a publication rather than one moment of it, so the
// same key can carry a second stoppage: a repair continues the run that stopped,
// under the run's own identifier, and a run that dies again after being repaired
// derives exactly the key its settled entry carries. Refusing that would make a
// live blocker on live work invisible — the entry the reader is shown is the
// settled one, and nothing else would ever mention the new death. So a stoppage
// recorded after the decision that settled the last one opens the key again, and
// one recorded before it is that same settled stoppage arriving twice.
//
// Recording it is not the same as deciding it is new: this compares the moment
// the entry was made, which every caller stamps as now, so a caller re-deriving
// an old stoppage from a durable record must ask whether the stoppage itself is
// newer than the decision. Docketer.Build is where that question is asked; the
// callers that record a death as it happens are new by construction.
//
// Two processes appending at the same instant can still both see an absent key
// and both write, which is why List collapses duplicates rather than trusting
// this check alone. Taking a lock here instead would put the docket behind a
// lock every conversation open and every sweep contends for, to prevent a
// duplicate that costs a reader one repeated paragraph.
func (s *DocketStore) RecordOnce(entry triage.Entry) (bool, error) {
	if err := s.validate(entry); err != nil {
		return false, err
	}
	// Whether this line is already written is a question about the lines, so it
	// is asked of them alone: a stop the listing works out from a run record is
	// still given its line, until writing those lines ends.
	listed, err := s.listedLines()
	if err != nil {
		return false, err
	}
	for _, existing := range listed {
		if lineIdentity(existing) != lineIdentity(entry) {
			continue
		}
		// A merge queue set-aside is one event, the queue entry she set aside, so
		// a second line for it is the same set-aside written twice, decided or
		// not.
		if entry.SetAside != nil {
			return false, nil
		}
		// An entry nobody has decided about is this stoppage already docketed.
		if existing.Closed == nil {
			return false, nil
		}
		// A settled one is too, unless this stoppage was recorded after the
		// decision that settled it.
		if !entry.RecordedAt.After(existing.Closed.ClosedAt) {
			return false, nil
		}
	}
	encoded, err := encodeDocketEntry(entry)
	if err != nil {
		return false, err
	}
	if err := s.append(s.Path(), "docket entry", encoded); err != nil {
		return false, err
	}
	return true, nil
}

// Close records the decision that settled one docketed stoppage and reports
// whether this call is what closed it. Closing is idempotent for the reason
// docketing is: an entry is settled once, and a decision recorded twice about
// one stoppage means the same thing the second time. The first decision is the
// one that stands, because it is what took the entry off the docket and every
// later reader was reading a settled entry.
//
// A decision that no longer holds is not that. Waiting takes an entry off the
// docket until a moment it names, and the entry is a question again after it, so
// a decision recorded once that moment has passed is a second decision about a
// stoppage nobody has settled — it is recorded, and it is what stands from then
// on.
//
// The entry has to be on this docket. A closure naming nothing is a record about
// a stoppage nobody can look at, and it would be indistinguishable from one whose
// key was mistyped — which is a settled entry still on the docket and a closure
// nothing ever joins. So is a decision made before the stoppage it claims to
// settle was docketed: nothing would ever join that either.
//
// A closure of an entry about a stop of a run that has a run record, which is
// every entry the listing works out from a run record for one of its stops, is
// recorded on that run record (Store.RecordHarnessClosure) and not in the
// decision log: the listing reads it back from there (closedOnRunRecord), and
// so does the one reading of which decision stands for the stop
// (StandingStopDecision). Every other entry's closure, and every closure
// written before this, is in the log, and is still read there
// (docs/designs/stopped-runs-decisions.md, section 3, points 4 and 5).
func (s *DocketStore) Close(closure triage.Closure) (bool, error) {
	return s.recordClosure(closure, triage.Closure.Supersedes, true)
}

// Decide records a decision a role made about one docketed stoppage, in the
// conversation it was made in, and reports whether this call recorded it. It is
// Close for a role's decision rather than the harness's own closure, and differs
// in one thing: the latest decision a role records about a stop is the one the
// docket shows and the harness acts on (docs/designs/stopped-runs-design.md,
// step 2), so it replaces a role's decision already standing over the entry
// rather than being dropped beside it (RoleDecisionReplaces says when). A wait
// recorded over an earlier wait is the case this is for: the earlier one, and
// whatever it named to wait on, is what the docket would otherwise go on
// showing.
//
// A closure the harness made stands against it, as it does against Close: the
// harness settling or taking on a stoppage is not a decision a later one
// answers, and replacing it would put a settled stoppage back on the docket
// once the new decision lapsed.
func (s *DocketStore) Decide(closure triage.Closure) (bool, error) {
	return s.recordClosure(closure, RoleDecisionReplaces, false)
}

// RoleDecisionReplaces reports a role's decision taking the place of the
// decision standing over the same stoppage. Only a role's own decision is
// replaced, never a closure the harness made, and three cases leave the standing
// one where it is:
//
//   - the same decision recorded again, with the same reason, the same work
//     waited on, by the same conversation, which says nothing new;
//   - a wait naming no work, recorded over a repair or a re-run, which the
//     item's own record keeps standing in the same case
//     (TriageDecision.KeepsStanding): it is what is being waited for, and the
//     docket showing the wait would say the harness is not about to act when it
//     is;
//   - a closure the harness may supersede anyway (Closure.Supersedes), which is
//     answered as Close answers it.
func RoleDecisionReplaces(decided, standing triage.Closure) bool {
	if decided.Supersedes(standing) {
		return true
	}
	if !isStopDecisionWord(standing.Decision) {
		return false
	}
	if strings.TrimSpace(decided.Decision) == TriageDecisionWait && !decided.WaitsOnWork() {
		switch strings.TrimSpace(standing.Decision) {
		case TriageDecisionRepair, TriageDecisionRerun:
			return false
		}
	}
	return !sameRoleDecision(decided, standing)
}

// sameRoleDecision reports two closures saying the same thing: the same word,
// reason, work waited on, and the same one deciding.
func sameRoleDecision(a, b triage.Closure) bool {
	return strings.TrimSpace(a.Decision) == strings.TrimSpace(b.Decision) &&
		strings.TrimSpace(a.Reason) == strings.TrimSpace(b.Reason) &&
		strings.TrimSpace(a.WaitsOn) == strings.TrimSpace(b.WaitsOn) &&
		strings.TrimSpace(a.DecidedBy) == strings.TrimSpace(b.DecidedBy)
}

// recordClosure is Close and Decide: it records one closure against the entry
// its key names, unless a decision still holding over that entry is one the new
// closure does not replace. byHarness is Close, whose closure of a stop of a run
// that has a run record goes onto that record (closeOnRunRecord).
func (s *DocketStore) recordClosure(closure triage.Closure, replaces func(decided, standing triage.Closure) bool, byHarness bool) (bool, error) {
	// The reasoning is a role's own prose and nothing bounds what a role writes,
	// so it is cut to what a record may carry rather than refused. A settled
	// stoppage left on the docket because the decision behind it was wordy is the
	// one failure this must not have, and the whole of the reasoning is on the work
	// item, where the decision itself was recorded.
	closure.Reason = boundRecordedText(closure.Reason, triage.MaxMessageBytes, closureReasonCutNote)
	if err := s.validateClosure(closure); err != nil {
		return false, err
	}
	listed, err := s.List()
	if err != nil {
		return false, err
	}
	// One key can stand for several stops of one run, each its own entry. The
	// decision is about the latest of them listed by the moment it was made, which
	// is the one the listing joins it to; one made before any of them is about some
	// earlier stoppage.
	var target, earliest *triage.Entry
	for index := range listed {
		entry := &listed[index]
		if entry.Key != closure.Key {
			continue
		}
		if earliest == nil || entry.RecordedAt.Before(earliest.RecordedAt) {
			earliest = entry
		}
		if !closure.ClosedAt.Before(entry.RecordedAt) && (target == nil || entry.RecordedAt.After(target.RecordedAt)) {
			target = entry
		}
	}
	if target == nil && earliest != nil {
		return false, fmt.Errorf("the stoppage keyed %s was docketed at %s, after this decision was made at %s, so the decision is about some earlier stoppage",
			closure.Key, earliest.RecordedAt.UTC().Format(time.RFC3339), closure.ClosedAt.UTC().Format(time.RFC3339))
	}
	for _, entry := range []*triage.Entry{target} {
		if entry == nil {
			continue
		}
		// A decision still holding over this entry has already settled it. One that
		// has lapsed has not, and what is being recorded is the next decision. A wait
		// on named work is the one holding decision a later closure may end: the
		// harness ends it when that work, or the entry's own item, is closed.
		if entry.Closed != nil && entry.Closed.Holds(closure.ClosedAt) && !replaces(closure, *entry.Closed) {
			return false, nil
		}
		if byHarness {
			if took, onRecord, err := s.closeOnRunRecord(*entry, closure); onRecord || err != nil {
				return took, err
			}
		}
		encoded, err := encodeDocketClosure(closure)
		if err != nil {
			return false, err
		}
		if err := s.append(s.ClosurePath(), "docket closure", encoded); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, fmt.Errorf("no docket entry keyed %s is recorded, so there is no stoppage to close", closure.Key)
}

// List is the one function that lists the docket: every entry anybody reads
// about stopped work comes from here, built here, and no caller builds one
// (docs/designs/stopped-runs-design.md, step 2). It writes nothing, to the logs
// or to a run record.
//
// A stop of a run that has a run record is worked out from that record, one
// entry per stop and kind, named by its run and the moment it stopped. The kinds
// are a stopped run, a run that died before it took its item, and an
// escalation. Which stops of a run are listed starts from the docket's lines:
// the earliest stop a line was written for, and every stop the run has made
// since. A stop that has a line is listed once for each kind, and a kind the
// record shows for it with no line is listed from the record alone
// (runStopEntries). Earlier stops nobody docketed stay off the list, as they
// always have.
//
// A document run handed to the development manager, or whose pull request its
// conversation is not going to land, is worked out from its record where no
// line was written for it, for a run the run index names for it
// (runIndexEntry.DocumentListed, unlinedDocuments).
//
// A run's unfinished publication, stuck or recorded as merged while its target
// branch was not found to carry it, is worked out from the run's record in the
// same way, one entry for the publication (recordedPublication): with the
// account of its line where one was written, and from the record alone where
// none was, for a run the docket's lines name or the run index names for its
// publication (runIndexEntry.Publication).
//
// Every other entry is read from its line: a stop of a run the store holds no
// record for, or whose record no longer keeps it, a publication whose run's
// record no longer shows it unfinished, an item dispatch declined as not ready,
// an attempt that never became a run, the Lead Product Manager's decision about
// a run in progress, a merge queue run set aside. Lines under one
// key with no decision between them are one event written twice, and the first
// is listed; a line written after the decision that settled the last one is a
// new event (listedLines).
//
// Decisions and waits are read from the decision log and joined by key and
// time: each entry carries the latest one made since it was listed and before
// the next entry under the same key.
//
// The order is the lines' order, with each run's stops at the place of its
// first line and newest first, so a reader looking for what a key stands at
// finds its latest stop first, as it found the one entry a key had before.
//
// A run whose record cannot be read keeps the entries its lines give it, marked
// unreadable (Entry.RunUnreadable), rather than being dropped. A docket that
// does not exist yet is a product where nothing has stopped, which is not a
// failure to read.
func (s *DocketStore) List() ([]triage.Entry, error) {
	var records itemRecords
	if s.runs != nil {
		records = itemRecords{runs: s.runs.itemRunsOnce(), claims: claimsOnce(s.runs.Reruns())}
	}
	return s.listWith(s.Closures, records)
}

// ListReading is List with the decision log read through reading, so a caller
// that goes on to ask reading which decision stands about each stopped run reads
// docket-closed.jsonl once in all rather than once for the list and once more
// for the runs. A reading over another product's log, which no caller builds,
// reads the log itself as List does.
func (s *DocketStore) ListReading(reading *StopDecisionReading) ([]triage.Entry, error) {
	if reading == nil || !reading.readsLogOf(s) {
		return s.List()
	}
	records := itemRecords{claims: reading.Claimed}
	if s.runs != nil {
		records.runs = s.runs.itemRunsOnce()
	}
	return s.listWith(reading.closures, records)
}

// listWith is the listing with the decision log read through closures and each
// stopped run's item's runs and re-run claims through records, each of which
// reads what it needs once for the whole listing rather than once an entry.
func (s *DocketStore) listWith(closures func() (map[string][]triage.Closure, error), records itemRecords) ([]triage.Entry, error) {
	recorded, err := s.records()
	if err != nil {
		return nil, err
	}
	decisions, err := closures()
	if err != nil {
		return nil, err
	}
	runs, unreadable, unreadableListed, err := s.stoppedRuns(recorded)
	if err != nil {
		return nil, err
	}
	now := s.clock()
	// The lines for a stop of a run (a stopped run, a run that died before it took
	// its item, an escalation) whose record keeps the stop they are about are
	// listed from that record; every other line is listed as itself.
	stopLine := make([]bool, len(recorded))
	byRun := make(map[string][]triage.Entry)
	var lines []triage.Entry
	var lineAt []int
	for index, entry := range recorded {
		if state, known := runs[entry.RunID]; known && isDocketStopKind(entry.Class) && stopOfLine(state, entry) >= 0 {
			stopLine[index] = true
			byRun[entry.RunID] = append(byRun[entry.RunID], entry)
			continue
		}
		lines = append(lines, entry)
		lineAt = append(lineAt, index)
	}
	standing := make(map[int]triage.Entry, len(lines))
	for _, at := range standingIndexes(lines, decisions) {
		standing[lineAt[at]] = lines[at]
	}
	// The publication entry each run's record makes (a stuck publication, or a
	// merge whose record and target branch disagree) is listed from that record:
	// for the line written for it where there is one, and on its own, at the
	// place of the run's first line, where there is none.
	publicationLine := make(map[string]bool)
	for _, entry := range recorded {
		if entry.Class == triage.ClassPublication && !disagreementLine(entry) {
			publicationLine[entry.RunID] = true
		}
	}
	publications := make(map[string]triage.Entry)
	for run, state := range runs {
		if publication, made := recordedPublication(state, now, s.stuckMergeAge, publicationLine[run]); made {
			publications[run] = publication
		}
	}
	publicationLined := make(map[string]bool, len(publications))
	for _, entry := range recorded {
		if publication, made := publications[entry.RunID]; made && publicationCovers(entry, publication) {
			publicationLined[entry.RunID] = true
		}
	}
	var listed []triage.Entry
	placed := make(map[string]bool, len(byRun))
	publicationPlaced := make(map[string]bool, len(publications))
	for index, entry := range recorded {
		switch {
		case stopLine[index]:
			if !placed[entry.RunID] {
				placed[entry.RunID] = true
				listed = append(listed, runStopEntries(runs[entry.RunID], byRun[entry.RunID], now)...)
			}
		default:
			if line, kept := standing[index]; kept {
				if publication, made := publications[line.RunID]; made && publicationCovers(line, publication) {
					line = publicationFromRecord(publication, line)
				}
				listed = append(listed, line)
			}
		}
		if publication, made := publications[entry.RunID]; made && !publicationLined[entry.RunID] && !publicationPlaced[entry.RunID] {
			publicationPlaced[entry.RunID] = true
			listed = append(listed, publication)
		}
	}
	// A run the run index names for a stop listed from its record, and no line
	// placed, is listed after the lines, from its record alone; one whose record
	// will not read and that no line for a stop names is listed as unreadable
	// rather than dropped.
	listed = append(listed, unlinedStopEntries(runs, placed, now)...)
	// A publication the record makes that no line placed, of a run the run
	// index names for it, is listed after them, from its record alone.
	listed = append(listed, unlinedPublications(publications, publicationLined, publicationPlaced)...)
	// A document run the run index names as one the list may show, that no line
	// for a stopped run names, is listed after them, from its record alone.
	listed = append(listed, s.unlinedDocuments(runs, recorded, placed, now)...)
	listed = append(listed, unreadableStopEntries(s.productID, unreadableListed, recorded)...)
	listed = joinedByKey(listed, decisions)
	for index := range listed {
		run := strings.TrimSpace(listed[index].RunID)
		if run == "" {
			continue
		}
		if says, unread := unreadable[run]; unread {
			listed[index].RunUnreadable = says
		}
		if state, known := runs[run]; known {
			closedOnRunRecord(&listed[index], state, s.productID)
			s.bindAnswer(&listed[index], state, records)
		}
	}
	if len(listed) == 0 {
		return nil, nil
	}
	return listed, nil
}

// bindAnswer puts on an entry the stop a decision on it names and the
// decisions that stop accepts, read from the run's record by the same function
// that refuses the others when one is recorded (Store.CheckStopDecision). An
// entry about a stop a later one replaced is marked so, and offers nothing.
// A document run is decided through its own two decisions and is left alone.
//
// records answers the item's runs and re-run claims, read once for the whole
// listing.
func (s *DocketStore) bindAnswer(entry *triage.Entry, state State, records itemRecords) {
	if entry.Document != nil || entry.Class == triage.ClassProductDecision {
		return
	}
	binding, stopped := BindingOf(state)
	if !stopped {
		return
	}
	if entry.Stop != nil && (entry.Stop.Attempt != binding.Attempt || !entry.Stop.StoppedAt.Equal(binding.StoppedAt)) {
		entry.Stop.Superseded = true
		return
	}
	var accepted []string
	var refused map[string]string
	if s.runs != nil {
		accepted, refused = s.runs.decisionsAcceptedWith(state, records)
	} else {
		accepted, refused = DecisionsAccepted(state)
	}
	// Every entry but a publication is settled by the harness once its item
	// closes (orchestrator closesWithItem), so one still listed is about an open
	// item, on which clearing the kept change is refused when it is recorded.
	if entry.Class != triage.ClassPublication {
		accepted, _ = withoutKeptChangeClearing(state, accepted, refused)
		// A re-arm answers the publication's own entry and no other: carrying
		// one out looks for that entry on the list (orchestrator
		// Rearmer.docketed), and recording one is refused on a run with no
		// such entry open.
		accepted = slices.DeleteFunc(accepted, func(decision string) bool { return decision == TriageDecisionRearm })
	}
	// The entry offers what the triage decision takes. Continue and finish-merge
	// are run.recover's, which asks the same check of a request naming the stop.
	accepted = slices.DeleteFunc(accepted, IsRecoveryStopDecision)
	entry.Binding = &triage.Binding{Attempt: binding.Attempt, StoppedAt: binding.StoppedAt, Status: string(binding.Status), Step: string(binding.Step)}
	entry.Accepts = accepted
}

// joinedByKey puts each entry's decision on it and orders the entries of one
// key together, newest first, at the place the key was first listed.
//
// A key carries one entry for each stop of its run, so a decision is joined to
// the entry it was made about: the latest decision made since that entry was
// listed and before the next entry under the same key was. That is the entry a
// decision is recorded against (recordClosure), and it is why a wait on a run's
// first stop leaves its second listed.
func joinedByKey(listed []triage.Entry, decisions map[string][]triage.Closure) []triage.Entry {
	groups := make(map[string][]triage.Entry, len(listed))
	var keys []string
	for _, entry := range listed {
		if _, seen := groups[entry.Key]; !seen {
			keys = append(keys, entry.Key)
		}
		groups[entry.Key] = append(groups[entry.Key], entry)
	}
	joined := make([]triage.Entry, 0, len(listed))
	for _, key := range keys {
		group := groups[key]
		slices.SortStableFunc(group, func(a, b triage.Entry) int { return a.RecordedAt.Compare(b.RecordedAt) })
		for index := range group {
			var until time.Time
			if index+1 < len(group) {
				until = group[index+1].RecordedAt
			}
			group[index].Closed = nil
			if settled, decided := decisionWithin(decisions[key], group[index].RecordedAt, until); decided {
				group[index].Closed = &settled
			}
		}
		slices.Reverse(group)
		joined = append(joined, group...)
	}
	return joined
}

// decisionWithin is the latest decision made at or after one moment and, where
// until is set, before it.
func decisionWithin(decisions []triage.Closure, from, until time.Time) (triage.Closure, bool) {
	var latest triage.Closure
	found := false
	for _, decision := range decisions {
		if decision.ClosedAt.Before(from) || (!until.IsZero() && !decision.ClosedAt.Before(until)) {
			continue
		}
		if !found || decision.ClosedAt.After(latest.ClosedAt) {
			latest = decision
			found = true
		}
	}
	return latest, found
}

// Lines is the docket as its lines alone stand, one entry per key, each joined
// to its decision. It is not a listing of the docket, which is List's: it is
// what a writer asks whether a stop already has its line, so a stop the listing
// works out from a run record is still given one while lines are written.
func (s *DocketStore) Lines() ([]triage.Entry, error) { return s.listedLines() }

// listedLines is the docket as its lines alone stand, one entry per key, each
// joined to its decision: what RecordOnce asks whether a line is already
// written against.
func (s *DocketStore) listedLines() ([]triage.Entry, error) {
	recorded, err := s.records()
	if err != nil {
		return nil, err
	}
	decisions, err := s.Closures()
	if err != nil {
		return nil, err
	}
	listed := make([]triage.Entry, 0, len(recorded))
	for _, at := range standingIndexes(recorded, decisions) {
		entry := recorded[at]
		if settled, decided := decisionOver(decisions[entry.Key], entry.RecordedAt); decided {
			entry.Closed = &settled
		}
		listed = append(listed, entry)
	}
	return listed, nil
}

// standingIndexes is which of the lines given stand, one per key, in the order
// they were written.
//
// One per key, because a key read from lines alone names one event. Two lines
// under one key are either the same stoppage written twice by processes that
// raced — and the first of them is the one that describes when it was noticed —
// or the same run or publication having stopped again after a decision settled
// the last one, and then the later stoppage is what the key stands at. What
// tells those apart is the decision between them: a line written after it is a
// stoppage that decision was not about.
//
// A line marked as a merge queue set-aside stands apart from the stops written
// under its run's key (lineIdentity), so neither is ever taken for the other
// written twice.
func standingIndexes(recorded []triage.Entry, decisions map[string][]triage.Closure) []int {
	standing := make(map[string]int, len(recorded))
	for index, entry := range recorded {
		identity := lineIdentity(entry)
		held, found := standing[identity]
		if !found {
			standing[identity] = index
			continue
		}
		if decidedBetween(decisions[entry.Key], recorded[held].RecordedAt, entry.RecordedAt) {
			standing[identity] = index
		}
	}
	indexes := make([]int, 0, len(standing))
	for index, entry := range recorded {
		if standing[lineIdentity(entry)] == index {
			indexes = append(indexes, index)
		}
	}
	return indexes
}

// lineIdentity is which event a line on the docket is about, for telling a line
// written twice from a line about something else. It is the line's key, except
// for a merge queue set-aside, which shares its run's key so that decisions are
// recorded and joined against it as before, and is told apart by the queue
// entry it set aside: a set-aside is never one of its run's stops, and a change
// readmitted and set aside again is set aside from a new queue entry.
func lineIdentity(entry triage.Entry) string {
	if entry.SetAside == nil {
		return entry.Key
	}
	return entry.Key + "\x00set-aside\x00" + entry.SetAside.EntryID
}

// stoppedRuns reads the run record of every run whose stops or publication can
// be listed: the runs the run index names as keeping a stop listed from the
// record or for a publication the record may list (runsForTheDocket), and the
// runs the docket's lines name, each read once.
// Nothing here reads every record the store holds: the index and the lines name
// the runs needed. A run with no record left is simply not known, and its lines
// are listed as they are; one whose record is there and will not read is named
// with why, and those the index named are returned as well so that they are
// listed even with no line.
func (s *DocketStore) stoppedRuns(recorded []triage.Entry) (runs map[string]State, unreadable map[string]string, unreadableListed []unreadableListedRun, err error) {
	runs = make(map[string]State)
	unreadable = make(map[string]string)
	if s.runs == nil {
		return runs, unreadable, nil, nil
	}
	listedRuns, unreadableListed, err := s.runs.runsForTheDocket()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list the docket: %w", err)
	}
	for _, state := range listedRuns {
		runs[state.RunID] = state
	}
	for _, left := range unreadableListed {
		unreadable[left.RunID] = left.Says
	}
	s.namedRuns(recorded, runs, unreadable)
	return runs, unreadable, unreadableListed, nil
}

// namedRuns reads the run record of every run the docket's lines name that is
// not already read or refused, one by one, by run.
func (s *DocketStore) namedRuns(recorded []triage.Entry, runs map[string]State, unreadable map[string]string) {
	for _, entry := range recorded {
		run := strings.TrimSpace(entry.RunID)
		if run == "" {
			continue
		}
		if _, read := runs[run]; read {
			continue
		}
		if _, refused := unreadable[run]; refused {
			continue
		}
		state, err := s.runs.Read(run)
		switch {
		case err == nil:
			runs[run] = state
		case errors.Is(err, os.ErrNotExist):
			// The record is gone, which says nothing about the stop the line records.
		default:
			unreadable[run] = unreadableRecordSays(run, err.Error())
		}
	}
}

// unreadableRecordSays is what an entry says of a run whose record would not
// read.
func unreadableRecordSays(runID, reason string) string {
	return fmt.Sprintf("the run record %s could not be read: %s", runID, reason)
}

func (s *DocketStore) clock() time.Time {
	if s.now == nil {
		return time.Now()
	}
	return s.now()
}

// decidedBetween reports a decision made about the stoppage a key stood at
// before another was recorded under it, which is what makes the later one a
// stoppage of its own rather than the first arriving twice.
func decidedBetween(decisions []triage.Closure, held, recorded time.Time) bool {
	for _, decision := range decisions {
		if !held.After(decision.ClosedAt) && recorded.After(decision.ClosedAt) {
			return true
		}
	}
	return false
}

// decisionOver is the decision recorded about the stoppage a key stands at: the
// latest one made since it was docketed. A decision older than the entry belongs
// to a stoppage this one replaced and says nothing about it.
func decisionOver(decisions []triage.Closure, recorded time.Time) (triage.Closure, bool) {
	var latest triage.Closure
	found := false
	for _, decision := range decisions {
		if decision.ClosedAt.Before(recorded) {
			continue
		}
		if !found || decision.ClosedAt.After(latest.ClosedAt) {
			latest = decision
			found = true
		}
	}
	return latest, found
}

// closureLogCache keeps each decision log as this process last read it, by
// path, with the file's identity when it was read. The log is only ever added
// to (append), so every write makes it longer: a log whose path still holds the
// same file, of the same size and modification time, is the log already read.
// The same reasoning keeps the run index (runIndexCache) and the re-run records
// (rerunCache). A sweep over every stopped run reads the log once, and every
// later reading in the pass reads it again only where somebody wrote to it.
var closureLogCache = struct {
	sync.Mutex
	by    map[string]cachedClosures
	reads map[string]int
}{by: make(map[string]cachedClosures), reads: make(map[string]int)}

type cachedClosures struct {
	info      os.FileInfo
	productID domain.ProductID
	closures  map[string][]triage.Closure
}

// cloneClosures is the decisions with nothing shared with the original, so a
// reader appending to one key's decisions cannot change the cache's.
func cloneClosures(closures map[string][]triage.Closure) map[string][]triage.Closure {
	cloned := make(map[string][]triage.Closure, len(closures))
	for key, decided := range closures {
		cloned[key] = slices.Clone(decided)
	}
	return cloned
}

// ClosureLogReads is how many times this process has read the decision log from
// disk, for a test that has to show a pass reads it once.
func (s *DocketStore) ClosureLogReads() int {
	closureLogCache.Lock()
	defer closureLogCache.Unlock()
	return closureLogCache.reads[s.ClosurePath()]
}

// Closures reports the decisions recorded about each key, in the order they were
// made. There is more than one where a decision lapsed and the entry it held was
// decided again, and where a key carries a stoppage that happened after an
// earlier one was settled; which of them stands over the entry a reader is shown
// is List's question.
//
// The log is read from disk only where it changed since this process last read
// it (closureLogCache); otherwise the decisions read then are given again.
func (s *DocketStore) Closures() (map[string][]triage.Closure, error) {
	path := s.ClosurePath()
	// The file's identity is taken before it is read, so a line appended in
	// between is kept under the older identity and read again next time, never
	// kept as current while it is not.
	before, statErr := os.Stat(path)
	if statErr == nil {
		closureLogCache.Lock()
		known, seen := closureLogCache.by[path]
		closureLogCache.Unlock()
		if seen && known.productID == s.productID && sameFileAsRead(known.info, before) {
			return cloneClosures(known.closures), nil
		}
	}
	closed := make(map[string][]triage.Closure)
	err := s.eachLine(path, "docket closures", func(line []byte) error {
		decoded, err := decodeDocketClosure(line)
		if err != nil {
			return err
		}
		if err := s.validateClosure(decoded); err != nil {
			return err
		}
		closed[decoded.Key] = append(closed[decoded.Key], decoded)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if statErr == nil {
		closureLogCache.Lock()
		closureLogCache.by[path] = cachedClosures{info: before, productID: s.productID, closures: cloneClosures(closed)}
		closureLogCache.reads[path]++
		closureLogCache.Unlock()
	}
	return closed, nil
}

// records is the log alone, every line of it, with nothing joined on and nothing
// collapsed. What one key stands at is decided in List, where the decisions that
// settled entries can be read beside them.
func (s *DocketStore) records() ([]triage.Entry, error) {
	var entries []triage.Entry
	err := s.eachLine(s.Path(), "docket", func(line []byte) error {
		decoded, err := decodeDocketEntry(line)
		if err != nil {
			return err
		}
		if err := s.validateRecorded(decoded); err != nil {
			return err
		}
		entries = append(entries, decoded)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

// eachLine reads one of the two logs a record at a time. A log that does not
// exist yet is a product nothing has been recorded in, which is not a failure to
// read; anything else is, because a log nobody can read must never be read as
// empty.
func (s *DocketStore) eachLine(path, what string, record func([]byte) error) error {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %s: %w", what, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 8*1024), maxEncodedDocketEntryBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if err := record([]byte(line)); err != nil {
			return fmt.Errorf("decode %s: %w", what, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read %s: %w", what, err)
	}
	return nil
}

// append adds one record to one of the two logs, durably: the bound the reader
// shares is checked first, so a record that was written is always one that can be
// read back, and the directory is synced where the log itself is new.
func (s *DocketStore) append(path, what string, encoded []byte) error {
	if len(encoded) > maxEncodedDocketEntryBytes {
		return fmt.Errorf("encoded %s is %d bytes, limit is %d", what, len(encoded), maxEncodedDocketEntryBytes)
	}
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return fmt.Errorf("create docket directory: %w", err)
	}
	_, statErr := os.Stat(path)
	created := errors.Is(statErr, os.ErrNotExist)
	if statErr != nil && !created {
		return fmt.Errorf("inspect %s log: %w", what, statErr)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open %s log: %w", what, err)
	}
	written, err := file.Write(encoded)
	if err != nil {
		file.Close()
		return fmt.Errorf("append %s: %w", what, err)
	}
	if written != len(encoded) {
		file.Close()
		return fmt.Errorf("append %s: %w", what, io.ErrShortWrite)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("sync %s log: %w", what, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close %s log: %w", what, err)
	}
	if created {
		return syncDirectory(s.root)
	}
	return nil
}

func decodeDocketEntry(data []byte) (triage.Entry, error) {
	var decoded triage.Entry
	if err := json.Unmarshal(data, &decoded); err != nil {
		return triage.Entry{}, err
	}
	if decoded.StopClass == "" && (decoded.Class == triage.ClassStoppedRun || decoded.Class == triage.ClassUnstartedRun || decoded.Class == triage.ClassEscalation) {
		decoded.StopClass = StopUnknown.Name()
	}
	// A stop class this build does not know is most often one a newer build
	// writes. The docket is read to be shown and to be decided, and nothing here
	// decides from the class, so the entry is kept with the class marked unknown
	// rather than the whole docket refused for one line; recording an entry still
	// refuses it (DocketStore.validate).
	decoded.StopClassUnknown = decoded.StopClass != "" && !StopClass(decoded.StopClass).Valid()
	if err := decoded.Validate(); err != nil {
		return triage.Entry{}, err
	}
	if err := validateResumesAt(decoded); err != nil {
		return triage.Entry{}, err
	}
	return decoded, nil
}

// validateResumesAt holds the step a resumable stall is continued at to the
// phases StallResumeStep accepts. It is asked here rather than by the entry,
// because the entry cannot name a phase and this package owns them.
func validateResumesAt(entry triage.Entry) error {
	if entry.ResumesAt == "" {
		return nil
	}
	if _, ok := StallResumeStep(entry.ResumesAt); !ok {
		return fmt.Errorf("invalid triage docket entry: resumes_at: %q is not a step a stall is continued at past its developer attempt; only %q and %q are",
			entry.ResumesAt, PhaseChecking, PhaseReviewing)
	}
	return nil
}

func encodeDocketEntry(entry triage.Entry) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(entry); err != nil {
		return nil, fmt.Errorf("encode docket entry: %w", err)
	}
	return buffer.Bytes(), nil
}

func decodeDocketClosure(data []byte) (triage.Closure, error) {
	var decoded triage.Closure
	if err := json.Unmarshal(data, &decoded); err != nil {
		return triage.Closure{}, err
	}
	if err := decoded.Validate(); err != nil {
		return triage.Closure{}, err
	}
	return decoded, nil
}

func encodeDocketClosure(closure triage.Closure) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(closure); err != nil {
		return nil, fmt.Errorf("encode docket closure: %w", err)
	}
	return buffer.Bytes(), nil
}

// validate holds an entry about to be recorded to everything this build knows,
// a stop class among it: a build never writes a value it does not know.
func (s *DocketStore) validate(entry triage.Entry) error {
	if entry.StopClass != "" && !StopClass(entry.StopClass).Valid() {
		return UnknownValueError{Field: "stop_class", Value: entry.StopClass}
	}
	return s.validateRecorded(entry)
}

// validateRecorded is validate for an entry already on the docket, which keeps
// a stop class this build does not know (decodeDocketEntry).
func (s *DocketStore) validateRecorded(entry triage.Entry) error {
	if entry.ProductID != s.productID {
		return fmt.Errorf("docket entry product %q does not match store product %q", entry.ProductID, s.productID)
	}
	if err := entry.Validate(); err != nil {
		return err
	}
	return validateResumesAt(entry)
}

func (s *DocketStore) validateClosure(closure triage.Closure) error {
	if closure.ProductID != s.productID {
		return fmt.Errorf("docket closure product %q does not match store product %q", closure.ProductID, s.productID)
	}
	return closure.Validate()
}
