package runstate

// The index of run records.
//
// The routine questions asked of the run store — which runs are in flight,
// which still owe a step, which runs one work item has had — used to be
// answered by decoding every record the product has ever kept. With thousands
// of runs that is hundreds of megabytes read on every scheduler pass, every
// reservation, and every status reading, and the reservation read them while
// holding the lock every fresh start waits on, so one record nobody could
// decode refused every reservation behind it.
//
// The index answers those questions instead. It is one small file beside the
// records holding, for each run, the few fields the questions are asked of. The
// store writes it in the same act as the record, under the index's own lock
// (writeIndexed), so a routine read does not rebuild it. It is rebuilt from the
// records when it is missing or written in a format this build does not read,
// when a record it chose will not read, as a watch session starts, and on every
// maintenance pass (RebuildRunIndex says why); and a record file it does not
// name — one created by something that went round the store — is read and
// added when a reader notices it.
//
// The index only chooses which records to read. Every answer still comes from
// the records themselves, read again and held to the same predicate, so the
// index can say too much without anybody acting on it: what it must never do is
// say too little. That is why a write that widens what the index has to say of a
// run — a run becoming in flight, or owing a step — is written to the index
// before the record, and one that narrows it after: a crash between the two
// leaves the index naming a run the record no longer qualifies, never the other
// way round.
//
// A record that will not decode when the index is built is kept in the index as
// unreadable and reported (UnreadableRuns). Where what is left of it still says
// the run ended, it is an old record and is left out of every answer, so one
// old record nobody can read costs that record rather than every reservation.
// Where it does not — the status says in flight, or cannot be made out at all —
// nobody can say the run is not going, so a listing that would have to count it
// refuses rather than steps over it: a run counted as not there is a run a
// second start can duplicate. History is never removed: the index names every
// run whose record is kept.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// runIndexVersion is the index format this build reads and writes. An index
	// in any other format is rebuilt from the records rather than trusted. Format
	// 3 added the TeamMerge flag: an older index never flagged the runs waiting
	// for the team's merge, so it would name none of them. Format 4 added the
	// KeptCheckout flag for the same reason, format 5 the CheaperFirst flag,
	// format 6 ConflictAt, format 7 SlotAskedAt, and format 8 the ConflictModel
	// flag, format 9 the LeftProcesses flag, format 10 the DesignPieces
	// flag, format 11 the items each document run answers, and format 12 the
	// item an approval a document run recorded names among them
	// (ApprovalAnswers), and format 13 when each finished run ended (EndedAt),
	// with the account and start of a record that will not read. Format 14 added
	// the ListedStops flag: an older index never flagged the runs keeping a stop
	// the development manager's list finds from the record, so the list would
	// find none of them that no docket line names. Format 15 added the
	// Publication flag for the same reason: an older index never flagged the
	// runs whose unfinished publication the list finds from the record, so the
	// list would find none of them that no docket line names. Format 16 added the
	// DocumentListed flag and each document run's write (DocumentWrite) for the
	// same reason: an older index never flagged the document runs the list finds
	// from the record, nor said which run is the latest of a document's writes.
	// Format 17 narrowed ListedStops to the runs keeping a marked stop that is
	// not settled for good (State.keepsUnsettledListedStop): an older index names
	// every run that ever kept a marked stop, so the development manager's list
	// went on reading runs nothing is left to do about. Format 18 added whether
	// and when each run's change landed (Landed): an older index says of no run
	// that it landed.
	runIndexVersion = 18
	runIndexName    = ".run-index.json"
	runIndexLock    = ".run-index.lock"
	// maxEncodedRunIndexBytes bounds what reading the index will take in. An
	// entry is about two hundred bytes, so this is room for some hundreds of
	// thousands of runs; an index past it is rebuilt rather than read whole.
	maxEncodedRunIndexBytes = 256 << 20
)

// runIndexEntry is what the index holds for one run: the fields the routine
// questions are asked of, and nothing an answer is read from.
type runIndexEntry struct {
	WorkItemID string    `json:"item"`
	Status     Status    `json:"status"`
	StartedAt  time.Time `json:"started_at,omitzero"`
	// InFlight and Outstanding are kept as flags rather than worked out from
	// the status, because during a write they may be wider than the record —
	// see the file's opening comment — and an answer reads the record again to
	// narrow them.
	InFlight     bool   `json:"in_flight,omitempty"`
	Outstanding  bool   `json:"outstanding,omitempty"`
	AccountAlias string `json:"account,omitempty"`
	// PersonMerge is a run waiting for a person to merge its pull request
	// (State.WaitingForPersonMerge), kept as a flag for the same reason.
	PersonMerge bool `json:"person_merge,omitempty"`
	// TeamMerge is a run waiting for the team to merge its landed change
	// (State.WaitingForTeamMerge), kept as a flag for the same reason.
	TeamMerge bool `json:"team_merge,omitempty"`
	// KeptCheckout is a finished run whose checkout the harness left standing
	// because it holds files nothing else has (State.KeptCheckout).
	KeptCheckout bool `json:"kept_checkout,omitempty"`
	// Document is the id of the document a document run publishes, which never
	// changes over the run's life. Format 1 did not hold it, which is why the
	// format moved on: an index without it would name none of a document's runs.
	Document string `json:"document,omitempty"`
	// CheaperFirst is a run that took part in the trial of starting developers
	// on the cheaper model (State.CheaperFirst), which a new eligible run reads
	// to find its place in the trial. Format 4 did not hold it.
	CheaperFirst bool `json:"cheaper_first,omitempty"`
	// ConflictAt is when the run was last handed back for a conflict
	// (State.ConflictHandbacks), which only moves forward. Format 5 did not
	// hold it.
	ConflictAt time.Time `json:"conflict_at,omitzero"`
	// SlotAskedAt is when a change handed back for a conflict last asked for a
	// developer slot (conflictSlotAsked). Format 6 did not hold it.
	SlotAskedAt time.Time `json:"slot_asked_at,omitzero"`
	// ConflictModel is a run whose first conflict
	// execution.conflict_resolution_model reached (State.ConflictModel), which
	// a new eligible attempt reads to find its place in the trial. Format 7 did
	// not hold it.
	ConflictModel bool `json:"conflict_model,omitempty"`
	// LeftProcesses is a run the harness left a process running for
	// (State.LeftProcesses), which yoyo status names whether or not the run has
	// ended. Format 8 did not hold it.
	LeftProcesses bool `json:"left_processes,omitempty"`
	// DesignPieces is a run whose landed architect's document names build pieces
	// the Lead Product Manager has not been woken for
	// (State.DesignPiecesWaiting). Format 9 did not hold it.
	DesignPieces bool `json:"design_pieces,omitempty"`
	// Answers is each work item a document run's document answers
	// (DocumentPublication.AnsweredItems), which epic status reads to find the
	// document that is a closed ruling or design member's change
	// (DocumentRunsAnswering). Format 10 did not hold it, so documents that
	// landed before it are found once the index is rebuilt in this format, and
	// format 11 left out the item an approval the run recorded names.
	Answers []string `json:"answers,omitempty"`
	// EndedAt is when the run recorded it ended (State.CompletedAt), zero
	// while it has not or where it recorded no moment. A reading of what ended
	// in a window reads a run whose EndedAt is zero whatever the window, so a
	// zero never leaves a run out (RunsEndedOrStartedSince). Format 12 did not
	// hold it.
	EndedAt time.Time `json:"ended_at,omitzero"`
	// ListedStops is a run whose record keeps a stop carrying the mark that it
	// is listed from the record (RunStop.Listed), with a stop from that one on
	// that is not settled for good (State.keepsUnsettledListedStop), which the
	// development manager's list reads to find runs no docket line names
	// (Store.runsForTheDocket). It clears once every such stop carries a closure
	// by the harness that ends it, and a later stop sets it again, so it is kept
	// as InFlight and Outstanding are: wider than the record during a write,
	// exact after it. Format 13 did not hold it, and format 16 did not clear it.
	ListedStops bool `json:"listed_stops,omitempty"`
	// Publication is a run whose record alone says its publication may be on the
	// development manager's list (publicationMayBeListed), which the list reads
	// to find runs no docket line names (Store.runsForTheDocket). Unlike
	// ListedStops it clears once the record says the publication is finished, so
	// it is kept as InFlight and Outstanding are: wider than the record during a
	// write, exact after it. Format 14 did not hold it.
	Publication bool `json:"publication,omitempty"`
	// DocumentListed is a document run whose record alone says the development
	// manager's list may show it (DocumentMayBeListed). Like Publication it
	// clears once the record says the publication finished or was handed back,
	// and is kept as Publication is. Format 15 did not hold it.
	DocumentListed bool `json:"document_listed,omitempty"`
	// DocumentWrite is which write of which conversation a document run lands,
	// its turn and attempt, and whether it landed, which the list reads from the
	// index entries of a document's runs to tell whether a run is still its
	// conversation's latest word on the document and whether a later run has
	// landed it (documentListable). Format 15 did not hold it.
	DocumentWrite *indexedDocumentWrite `json:"document_write,omitempty"`
	// Landed is a run whose record says its change landed, and LandedAt when,
	// zero where the record does not say (State.RecordedLanding). The list of
	// every work item reads them from here (Store.RunOutlines), since asking the
	// records would read every one. Format 17 did not hold them.
	Landed   bool      `json:"landed,omitempty"`
	LandedAt time.Time `json:"landed_at,omitzero"`
}

// indexedDocumentWrite is a document run's write as the index holds it.
type indexedDocumentWrite struct {
	Conversation string `json:"conversation,omitempty"`
	Write        string `json:"write"`
	Turn         int    `json:"turn,omitempty"`
	Attempt      int    `json:"attempt"`
	// Landed is a run that succeeded and integrated its document, which is
	// set once and, like the flags, only widens during a write.
	Landed bool `json:"landed,omitempty"`
}

func documentWriteOf(state State) *indexedDocumentWrite {
	attempt := state.DocumentAttempt()
	if attempt < 0 {
		return nil
	}
	return &indexedDocumentWrite{
		Conversation: state.Document.ConversationID,
		Write:        state.Document.WriteID,
		Turn:         state.Document.Turn,
		Attempt:      attempt,
		Landed:       documentLanded(state),
	}
}

// sameWrite reports two writes naming the same handoff and attempt.
func (w *indexedDocumentWrite) sameWrite(other *indexedDocumentWrite) bool {
	if w == nil || other == nil {
		return w == nil && other == nil
	}
	return w.Conversation == other.Conversation && w.Write == other.Write && w.Turn == other.Turn && w.Attempt == other.Attempt
}

func runIndexEntryOf(state State) runIndexEntry {
	landedAt, landed := state.RecordedLanding()
	return runIndexEntry{
		WorkItemID:    state.WorkItemID,
		Status:        state.Status,
		StartedAt:     state.StartedAt.UTC(),
		InFlight:      state.Status.InFlight(),
		Outstanding:   state.Outstanding(),
		AccountAlias:  state.AccountAlias,
		PersonMerge:   state.WaitingForPersonMerge(),
		TeamMerge:     state.WaitingForTeamMerge(),
		KeptCheckout:  state.KeptCheckout != "",
		Document:      documentOf(state),
		CheaperFirst:  state.CheaperFirst != nil,
		ConflictAt:    lastConflictHandback(state),
		SlotAskedAt:   conflictSlotAsked(state),
		ConflictModel: state.ConflictModel != nil,
		LeftProcesses: len(state.LeftProcesses) > 0,
		DesignPieces:  state.DesignPiecesWaiting(),
		Answers:       answersOf(state),
		EndedAt:       endedAtOf(state),
		ListedStops:   state.keepsUnsettledListedStop(),
		Publication:   publicationMayBeListed(state),
		// The one rule for both is DocumentMayBeListed.
		DocumentListed: DocumentMayBeListed(state),
		DocumentWrite:  documentWriteOf(state),
		Landed:         landed,
		LandedAt:       landedAt,
	}
}

func endedAtOf(state State) time.Time {
	if state.CompletedAt == nil || state.CompletedAt.IsZero() {
		return time.Time{}
	}
	return state.CompletedAt.UTC()
}

func answersOf(state State) []string {
	if state.Document == nil {
		return nil
	}
	return state.Document.AnsweredItems()
}

// same reports two entries that say the same of their run.
func (e runIndexEntry) same(other runIndexEntry) bool {
	if !slices.Equal(e.Answers, other.Answers) {
		return false
	}
	e.Answers, other.Answers = nil, nil
	return reflect.DeepEqual(e, other)
}

func documentOf(state State) string {
	if state.Document == nil {
		return ""
	}
	return state.Document.Candidate.Artifact.ID
}

// covers reports an entry that already names its run for every question next
// would, so writing next's record first loses nothing a crash could expose.
func (e runIndexEntry) covers(next runIndexEntry) bool {
	return e.WorkItemID == next.WorkItemID &&
		e.StartedAt.Equal(next.StartedAt) &&
		e.AccountAlias == next.AccountAlias &&
		e.Document == next.Document &&
		(e.EndedAt.IsZero() || e.EndedAt.Equal(next.EndedAt)) &&
		(e.InFlight || !next.InFlight) &&
		(e.Outstanding || !next.Outstanding) &&
		(e.PersonMerge || !next.PersonMerge) &&
		(e.TeamMerge || !next.TeamMerge) &&
		(e.KeptCheckout || !next.KeptCheckout) &&
		(e.CheaperFirst || !next.CheaperFirst) &&
		(e.ConflictModel || !next.ConflictModel) &&
		(e.LeftProcesses || !next.LeftProcesses) &&
		(e.DesignPieces || !next.DesignPieces) &&
		(e.ListedStops || !next.ListedStops) &&
		(e.Publication || !next.Publication) &&
		(e.DocumentListed || !next.DocumentListed) &&
		(e.Landed || !next.Landed) &&
		e.DocumentWrite.sameWrite(next.DocumentWrite) &&
		(next.DocumentWrite == nil || e.DocumentWrite.Landed || !next.DocumentWrite.Landed) &&
		!slices.ContainsFunc(next.Answers, func(id string) bool { return !slices.Contains(e.Answers, id) }) &&
		!e.ConflictAt.Before(next.ConflictAt) &&
		!e.SlotAskedAt.Before(next.SlotAskedAt)
}

// widened is next, still naming the run for every question e did.
func (e runIndexEntry) widened(next runIndexEntry) runIndexEntry {
	next.InFlight = next.InFlight || e.InFlight
	next.Outstanding = next.Outstanding || e.Outstanding
	next.PersonMerge = next.PersonMerge || e.PersonMerge
	next.TeamMerge = next.TeamMerge || e.TeamMerge
	next.KeptCheckout = next.KeptCheckout || e.KeptCheckout
	next.CheaperFirst = next.CheaperFirst || e.CheaperFirst
	next.ConflictModel = next.ConflictModel || e.ConflictModel
	next.LeftProcesses = next.LeftProcesses || e.LeftProcesses
	next.DesignPieces = next.DesignPieces || e.DesignPieces
	next.ListedStops = next.ListedStops || e.ListedStops
	next.Publication = next.Publication || e.Publication
	next.DocumentListed = next.DocumentListed || e.DocumentListed
	if e.Landed && !next.Landed {
		next.Landed, next.LandedAt = true, e.LandedAt
	}
	if e.DocumentWrite != nil && next.DocumentWrite.sameWrite(e.DocumentWrite) && e.DocumentWrite.Landed && !next.DocumentWrite.Landed {
		landed := *next.DocumentWrite
		landed.Landed = true
		next.DocumentWrite = &landed
	}
	answers := slices.Clone(next.Answers)
	for _, id := range e.Answers {
		if !slices.Contains(answers, id) {
			answers = append(answers, id)
		}
	}
	next.Answers = answers
	if next.ConflictAt.Before(e.ConflictAt) {
		next.ConflictAt = e.ConflictAt
	}
	if next.SlotAskedAt.Before(e.SlotAskedAt) {
		next.SlotAskedAt = e.SlotAskedAt
	}
	// No end moment is the widest: it is read for every window.
	if !e.EndedAt.Equal(next.EndedAt) {
		next.EndedAt = time.Time{}
	}
	return next
}

type runIndex struct {
	Version int                      `json:"version"`
	Runs    map[string]runIndexEntry `json:"runs"`
	// Unreadable is each record the index could not read, with what refused
	// it. Such a run is in no answer until it reads again: a write replacing
	// it, the file changing in any other way, a build that reads a newer
	// format, or — where the file itself could not be read — the next look
	// (unreadableRun.stale).
	Unreadable map[string]unreadableRun `json:"unreadable,omitempty"`
}

// unreadableRun is what is known of a record that would not read: what refused
// it, and what could still be made out of it without the rest.
type unreadableRun struct {
	Reason     string `json:"reason"`
	WorkItemID string `json:"item,omitempty"`
	Status     Status `json:"status,omitempty"`
	// AccountAlias and StartedAt are the account the run recorded and when it
	// started, where they could be made out, for account choice: a run that may
	// still be going keeps its account held, and a finished one's spend is
	// unknown only where it could fall in the window being added up
	// (Store.AccountsSince).
	AccountAlias string    `json:"account,omitempty"`
	StartedAt    time.Time `json:"started_at,omitzero"`
	// Size and Modified are the file as it was when it would not read, and
	// Schema the record format the build that tried read. Any of them
	// differing now is a reason to try again.
	Size     int64     `json:"size,omitempty"`
	Modified time.Time `json:"modified,omitzero"`
	Schema   int       `json:"schema,omitempty"`
	// Unopened is a file that could not be read at all, rather than one read
	// and refused. That can pass on its own, so it is tried again every time.
	Unopened bool `json:"unopened,omitempty"`
	// ListedStops is a record whose stops, decoded on their own, still show one
	// carrying the mark that it is listed from the record, so the development
	// manager's list names the run as unreadable rather than dropping it
	// (Store.RunsWithListedStops).
	ListedStops bool `json:"listed_stops,omitempty"`
	// Publication is a record the index named for its publication
	// (runIndexEntry.Publication) before it stopped reading, or whose merge
	// disagreement still decodes on its own, so the development manager's list
	// names the run as unreadable rather than dropping it
	// (Store.runsForTheDocket).
	Publication bool `json:"publication,omitempty"`
	// DocumentListed is a record the index named as a document run the list may
	// show (runIndexEntry.DocumentListed) before it stopped reading, kept for the
	// reason Publication is.
	DocumentListed bool `json:"document_listed,omitempty"`
}

// stale reports an unreadable record worth trying again: one whose file is not
// the file that was refused, one refused by a build reading an older format,
// or one whose file could not be read at all. Holding it as unreadable past
// any of those would keep refusing work over a record that now reads, until
// somebody removed the index by hand.
func (u unreadableRun) stale(path string) bool {
	if u.Unopened || u.Schema != StateSchemaVersion {
		return true
	}
	info, err := os.Stat(path)
	if err != nil {
		return true
	}
	return info.Size() != u.Size || !info.ModTime().Equal(u.Modified)
}

// ended reports a record whose status, as far as it can be made out, says the
// run is over. Only such a record is safe to leave out of a listing of what
// is going.
func (u unreadableRun) ended() bool { return u.Status.Terminal() }

// mayBelongTo reports a record that could be one of a work item's runs: its item
// is that one, or could not be made out.
func (u unreadableRun) mayBelongTo(workItemID string) bool {
	return u.WorkItemID == "" || u.WorkItemID == workItemID
}

func newRunIndex() runIndex {
	return runIndex{Version: runIndexVersion, Runs: map[string]runIndexEntry{}, Unreadable: map[string]unreadableRun{}}
}

func (x runIndex) clone() runIndex {
	copied := runIndex{Version: x.Version, Runs: make(map[string]runIndexEntry, len(x.Runs)), Unreadable: make(map[string]unreadableRun, len(x.Unreadable))}
	for id, entry := range x.Runs {
		copied.Runs[id] = entry
	}
	for id, unreadable := range x.Unreadable {
		copied.Unreadable[id] = unreadable
	}
	return copied
}

// runIndexCache keeps the last index each process read, by path, so a reader
// that finds the file unchanged decodes nothing. The file is only ever
// replaced by a rename, so its identity, size, and modification time together
// say whether it is the one already decoded.
var runIndexCache = struct {
	sync.Mutex
	by map[string]cachedRunIndex
}{by: map[string]cachedRunIndex{}}

type cachedRunIndex struct {
	info  os.FileInfo
	index runIndex
}

func (s *Store) runIndexPath() string { return filepath.Join(s.root, runIndexName) }

// readRunIndex reads the index file as it stands, reporting false where there
// is none this build can use. It takes no lock: the file is replaced whole by
// a rename, so a reader sees one version or the next and never a mixture.
func (s *Store) readRunIndex() (runIndex, bool, error) {
	path := s.runIndexPath()
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return runIndex{}, false, nil
	}
	if err != nil {
		return runIndex{}, false, fmt.Errorf("open the run index: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return runIndex{}, false, fmt.Errorf("inspect the run index: %w", err)
	}
	runIndexCache.Lock()
	cached, seen := runIndexCache.by[path]
	runIndexCache.Unlock()
	if seen && os.SameFile(cached.info, info) && cached.info.Size() == info.Size() && cached.info.ModTime().Equal(info.ModTime()) {
		return cached.index.clone(), true, nil
	}
	if info.Size() > maxEncodedRunIndexBytes {
		return runIndex{}, false, nil
	}
	encoded, err := io.ReadAll(io.LimitReader(file, maxEncodedRunIndexBytes))
	if err != nil {
		return runIndex{}, false, fmt.Errorf("read the run index: %w", err)
	}
	var index runIndex
	// An index that will not decode, or is in another format, is not an
	// answer; it is rebuilt from the records, which are.
	if err := json.Unmarshal(encoded, &index); err != nil || index.Version != runIndexVersion || index.Runs == nil {
		return runIndex{}, false, nil
	}
	if index.Unreadable == nil {
		index.Unreadable = map[string]unreadableRun{}
	}
	runIndexCache.Lock()
	runIndexCache.by[path] = cachedRunIndex{info: info, index: index.clone()}
	runIndexCache.Unlock()
	return index, true, nil
}

// writeRunIndex replaces the index file. Its callers hold the index's lock.
func (s *Store) writeRunIndex(index runIndex) error {
	return replaceIndexFile(s.root, s.runIndexPath(), "run index", index, maxEncodedRunIndexBytes, true)
}

// replaceIndexFile replaces one index file whole, by a rename, as
// replaceJSONFile replaces a record. It is apart from that door for two
// reasons. An index names every run or stream the product keeps, so it is
// bounded by its own limit rather than by one record's: written through the
// record's bound, an index past a megabyte would refuse every write that keeps
// it in step. And it is written compact, since nobody reads it by eye.
//
// durable says whether the file and its directory are synced before this
// returns. The run index is, because an answer chooses records by it; the
// kept spend is not, because losing it costs only a log read again.
func replaceIndexFile(directory, path, label string, value any, limit int, durable bool) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode %s: %w", label, err)
	}
	if len(encoded) > limit {
		return fmt.Errorf("encoded %s is %d bytes, limit is %d", label, len(encoded), limit)
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("create the directory for %s: %w", label, err)
	}
	temporary, err := os.CreateTemp(directory, ".index-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary %s: %w", label, err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := temporary.Write(encoded); err != nil {
		return errors.Join(fmt.Errorf("write %s: %w", label, err), temporary.Close())
	}
	if durable {
		if err := temporary.Sync(); err != nil {
			return errors.Join(fmt.Errorf("sync %s: %w", label, err), temporary.Close())
		}
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary %s: %w", label, err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("replace %s: %w", label, err)
	}
	if !durable {
		return nil
	}
	return syncDirectory(directory)
}

// lockRunIndex serializes every change to the index across processes. It is
// only ever taken innermost — under a run's write lock or the reservation lock,
// never around either — so it cannot be half of a deadlock.
func (s *Store) lockRunIndex() (func(), error) {
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return nil, fmt.Errorf("create run state directory: %w", err)
	}
	lock, err := os.OpenFile(filepath.Join(s.root, runIndexLock), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the run index lock: %w", err)
	}
	if err := lockStateFile(context.Background(), lock); err != nil {
		lock.Close()
		return nil, fmt.Errorf("lock the run index: %w", err)
	}
	return func() { _ = releaseStateFile(lock) }, nil
}

// heldRunIndex is the index under its lock, built from the records first where
// there is none this build can use.
func (s *Store) heldRunIndex() (runIndex, error) {
	index, ok, err := s.readRunIndex()
	if err != nil || ok {
		return index, err
	}
	index, err = s.buildRunIndex()
	if err != nil {
		return runIndex{}, err
	}
	if err := s.writeRunIndex(index); err != nil {
		return runIndex{}, err
	}
	return index, nil
}

// buildRunIndex reads every record the store keeps into a new index. It is the
// one routine path that decodes every record, and it runs only when there is
// no index to read. A record that will not decode is named as unreadable and
// reported rather than refusing the index.
func (s *Store) buildRunIndex() (runIndex, error) {
	names, err := s.listRecordNames()
	if err != nil {
		return runIndex{}, err
	}
	index := newRunIndex()
	for _, runID := range names {
		s.indexRecord(&index, runID)
	}
	return index, nil
}

// indexRecord reads one record into the index, or names it unreadable. A
// record gone between the listing and the read is left out: it is no longer a
// run the store keeps. It reads the whole record even through a remembering
// store, whose ended runs are kept without the document text an index entry
// is partly read from (RecordMemo).
func (s *Store) indexRecord(index *runIndex, runID string) {
	state, err := s.load(runID, true)
	if errors.Is(err, os.ErrNotExist) {
		delete(index.Runs, runID)
		delete(index.Unreadable, runID)
		return
	}
	if err != nil {
		// Whether the publication may be listed cannot be worked out from a record
		// that will not read, so a run the index named for it stays named.
		named := index.Runs[runID].Publication || index.Unreadable[runID].Publication
		document := index.Runs[runID].DocumentListed || index.Unreadable[runID].DocumentListed
		delete(index.Runs, runID)
		left := s.whatIsLeft(runID, err)
		left.Publication = left.Publication || named
		left.DocumentListed = left.DocumentListed || document
		index.Unreadable[runID] = left
		noteUnreadableRun(runID, left)
		return
	}
	delete(index.Unreadable, runID)
	index.Runs[runID] = runIndexEntryOf(state)
}

// whatIsLeft is what can still be made out of a record that would not read:
// its work item and status, decoded on their own where the file is JSON at all.
func (s *Store) whatIsLeft(runID string, refused error) unreadableRun {
	left := unreadableRun{Reason: refused.Error(), Schema: StateSchemaVersion}
	path, err := s.statePath(runID)
	if err != nil {
		return left
	}
	info, err := os.Stat(path)
	if err != nil {
		left.Unopened = true
		return left
	}
	left.Size, left.Modified = info.Size(), info.ModTime()
	encoded, err := os.ReadFile(path)
	if err != nil {
		left.Unopened = true
		return left
	}
	if len(encoded) > maxEncodedStateBytes {
		return left
	}
	var read struct {
		WorkItemID string `json:"work_item_id"`
		Status     Status `json:"status"`
	}
	if json.Unmarshal(encoded, &read) != nil {
		return left
	}
	// The account and the start are decoded on their own, so a moment that
	// will not decode costs only the moment.
	var account struct {
		AccountAlias string `json:"account_alias"`
	}
	if json.Unmarshal(encoded, &account) == nil && accountAliasPattern.MatchString(account.AccountAlias) {
		left.AccountAlias = account.AccountAlias
	}
	var started struct {
		StartedAt time.Time `json:"started_at"`
	}
	if json.Unmarshal(encoded, &started) == nil && !started.StartedAt.IsZero() {
		left.StartedAt = started.StartedAt.UTC()
	}
	// The stops' marks are decoded on their own too, so a run the development
	// manager's list finds from its record is still named when the rest of the
	// record will not read.
	type listedMark struct {
		Listed bool `json:"listed"`
	}
	var stops struct {
		Stops []listedMark `json:"stops"`
	}
	if json.Unmarshal(encoded, &stops) == nil {
		left.ListedStops = slices.ContainsFunc(stops.Stops, func(stop listedMark) bool { return stop.Listed })
	}
	// So is a merge disagreement, which keeps the run's publication on the list
	// for as long as the record carries it and names no replacement
	// (publicationMayBeListed).
	var disagreement struct {
		MergeDisagreement json.RawMessage `json:"merge_disagreement"`
		MergeReplacement  json.RawMessage `json:"merge_replacement"`
	}
	present := func(raw json.RawMessage) bool { return len(raw) > 0 && string(raw) != "null" }
	if json.Unmarshal(encoded, &disagreement) == nil && present(disagreement.MergeDisagreement) && !present(disagreement.MergeReplacement) {
		left.Publication = true
	}
	left.WorkItemID = read.WorkItemID
	if read.Status.Terminal() || read.Status.InFlight() {
		left.Status = read.Status
	}
	return left
}

// recordNames lists the run identifiers that have a record file, sorted. It
// reads the directory's names only, which is what lets a reader notice a
// record the index does not name without decoding the ones it does.
func (s *Store) recordNames() ([]string, error) {
	if s.reading == nil {
		return s.listRecordNames()
	}
	s.reading.namesLock.Lock()
	defer s.reading.namesLock.Unlock()
	if !s.reading.namesRead {
		s.reading.names, s.reading.namesErr = s.listRecordNames()
		s.reading.namesRead = s.reading.namesErr == nil
	}
	return slices.Clone(s.reading.names), s.reading.namesErr
}

// listRecordNames lists the folder of run records.
func (s *Store) listRecordNames() ([]string, error) {
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read run state directory: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		runID := strings.TrimSuffix(entry.Name(), ".json")
		if runIDPattern.MatchString(runID) {
			names = append(names, runID)
		}
	}
	sort.Strings(names)
	return names, nil
}

// runIndex is the index a reader chooses records by: the file as it stands
// where it names exactly the records the directory holds and no unreadable
// record in it is worth trying again, and otherwise the file brought up to date
// under its lock — built where there is none, the records it does not name read
// and added, the unreadable ones that may now read tried again, and the runs
// whose records are gone dropped. Only the unreadable records are looked at
// one by one, and there are few of them.
func (s *Store) runIndex() (runIndex, error) {
	names, err := s.recordNames()
	if err != nil {
		return runIndex{}, err
	}
	index, ok, err := s.readRunIndex()
	if err != nil {
		return runIndex{}, err
	}
	if ok && index.names(names) && !s.anyUnreadableStale(index) {
		return index, nil
	}
	// The listing a reading remembers may be older than a run started since;
	// the index is brought up to date only against the folder as it stands.
	if s.reading != nil {
		if names, err = s.listRecordNames(); err != nil {
			return runIndex{}, err
		}
	}
	unlock, err := s.lockRunIndex()
	if err != nil {
		return runIndex{}, err
	}
	defer unlock()
	if index, err = s.heldRunIndex(); err != nil {
		return runIndex{}, err
	}
	if index.names(names) && !s.anyUnreadableStale(index) {
		return index, nil
	}
	present := make(map[string]bool, len(names))
	for _, runID := range names {
		present[runID] = true
		if _, known := index.Runs[runID]; known {
			continue
		}
		if left, known := index.Unreadable[runID]; known && !s.unreadableStale(runID, left) {
			continue
		}
		s.indexRecord(&index, runID)
	}
	for runID := range index.Runs {
		if !present[runID] {
			delete(index.Runs, runID)
		}
	}
	for runID := range index.Unreadable {
		if !present[runID] {
			delete(index.Unreadable, runID)
		}
	}
	if err := s.writeRunIndex(index); err != nil {
		return runIndex{}, err
	}
	return index, nil
}

// anyUnreadableStale reports an index holding an unreadable record worth
// trying again.
func (s *Store) anyUnreadableStale(index runIndex) bool {
	for runID, left := range index.Unreadable {
		if s.unreadableStale(runID, left) {
			return true
		}
	}
	return false
}

func (s *Store) unreadableStale(runID string, left unreadableRun) bool {
	path, err := s.statePath(runID)
	if err != nil {
		return false
	}
	return left.stale(path)
}

// names reports an index that names every record in names and nothing else.
func (x runIndex) names(names []string) bool {
	if len(x.Runs)+len(x.Unreadable) != len(names) {
		return false
	}
	for _, runID := range names {
		if _, known := x.Runs[runID]; known {
			continue
		}
		if _, known := x.Unreadable[runID]; !known {
			return false
		}
	}
	return true
}

// writeIndexed writes one run's record with write, keeping the index in step in
// the same act: under the index's lock, widened before the record is written
// where the record would otherwise be named for less than it is, and made exact
// after. A write that changes nothing the index holds does not touch it.
func (s *Store) writeIndexed(state State, write func() error) error {
	s.forgetReading()
	unlock, err := s.lockRunIndex()
	if err != nil {
		return err
	}
	defer unlock()
	index, err := s.heldRunIndex()
	if err != nil {
		return err
	}
	next := runIndexEntryOf(state)
	held, known := index.Runs[state.RunID]
	_, unreadable := index.Unreadable[state.RunID]
	if !known || unreadable || !held.covers(next) {
		widened := next
		if known {
			widened = held.widened(next)
		}
		index.Runs[state.RunID] = widened
		delete(index.Unreadable, state.RunID)
		if err := s.writeRunIndex(index); err != nil {
			return err
		}
	}
	if err := write(); err != nil {
		return err
	}
	if index.Runs[state.RunID].same(next) {
		return nil
	}
	index.Runs[state.RunID] = next
	return s.writeRunIndex(index)
}

// RebuildRunIndex builds the index again from every record, whatever the one
// on disk says. The index is written in the same act as every record the store
// writes, so what makes it out of date is a record changed by something that
// went round the store — an older build still running through a redeploy is
// the case that matters, since a run it made live again would be missing from
// the runs in flight that reservations count. So the harness rebuilds it
// itself, and no person ever has to remove the index file: when a record the
// index chose will not read (rebuildingOnce), as a watch session starts, before
// it counts any run in flight, and on every maintenance pass.
func (s *Store) RebuildRunIndex() error {
	unlock, err := s.lockRunIndex()
	if err != nil {
		return err
	}
	defer unlock()
	// An index that cannot be read is what a rebuild is for, so it only costs
	// the flags carried over below.
	earlier, known, readErr := s.readRunIndex()
	known = known && readErr == nil
	index, err := s.buildRunIndex()
	if err != nil {
		return err
	}
	// Whether a publication may be listed cannot be worked out from a record
	// that will not read, so a run the index named for it stays named.
	if known {
		for runID, left := range index.Unreadable {
			left.Publication = left.Publication || earlier.Runs[runID].Publication || earlier.Unreadable[runID].Publication
			left.DocumentListed = left.DocumentListed || earlier.Runs[runID].DocumentListed || earlier.Unreadable[runID].DocumentListed
			index.Unreadable[runID] = left
		}
	}
	return s.writeRunIndex(index)
}

// UnreadableRuns is every kept record the index could not read, and what
// refused each. Those runs are in no answer the index gives, so this is where
// they are seen.
func (s *Store) UnreadableRuns() ([]Unreadable, error) {
	index, err := s.runIndex()
	if err != nil {
		return nil, err
	}
	return s.unreadableOf(index), nil
}

// unreadableOf is every record the index holds as unreadable, in run order,
// each with its file and what refused it.
func (s *Store) unreadableOf(index runIndex) []Unreadable {
	ids := make([]string, 0, len(index.Unreadable))
	for runID := range index.Unreadable {
		ids = append(ids, runID)
	}
	sort.Strings(ids)
	unreadable := make([]Unreadable, 0, len(ids))
	for _, runID := range ids {
		unreadable = append(unreadable, s.unreadableAt(runID, errors.New(index.Unreadable[runID].Reason)))
	}
	return unreadable
}

// errChosenUnreadable is a record the index chose that would not read, which
// says the index's entry for it is out of date: the record was changed by
// something that went round the store. It is answered by rebuilding the index
// and asking again, never seen by a caller.
var errChosenUnreadable = errors.New("a record the run index chose would not read")

// rebuildingOnce asks list, and where it finds a record the index chose that
// would not read, rebuilds the index from every record and asks once more. The
// rebuild records the record as unreadable, with what can still be made out of
// it, so the second asking holds it to the same rule every unreadable record is
// held to rather than to an entry written before it changed. That is how an
// index entry nobody can read is cleared without a person removing the index.
func rebuildingOnce[T any](s *Store, list func(last bool) (T, error)) (T, error) {
	answer, err := list(false)
	if !errors.Is(err, errChosenUnreadable) {
		return answer, err
	}
	if err := s.RebuildRunIndex(); err != nil {
		var none T
		return none, err
	}
	return list(true)
}

// indexed reads the records the index chooses with choose, in run order, and
// keeps the ones keep holds of the record itself. A record gone since the index
// named it is no longer kept and is left out. One that will not read means the
// index's entry for it is out of date, so the index is rebuilt and the listing
// asked again (rebuildingOnce); where it still will not read, it refuses the
// answer as the listing always has, because nobody can say it is safe to step
// over. An unreadable record the index already knows is refused the same way
// where uncertain says it could be one the answer has to hold.
func (s *Store) indexed(label string, choose func(runIndexEntry) bool, uncertain func(unreadableRun) bool, keep func(State) bool) ([]State, error) {
	return rebuildingOnce(s, func(last bool) ([]State, error) {
		index, err := s.runIndex()
		if err != nil {
			return nil, err
		}
		unreadable := make([]string, 0)
		for runID, left := range index.Unreadable {
			if uncertain(left) {
				unreadable = append(unreadable, runID)
			}
		}
		if len(unreadable) > 0 {
			sort.Strings(unreadable)
			return nil, fmt.Errorf("discover %s runs: the run record %s could not be read and may be one of them: %s", label, unreadable[0], index.Unreadable[unreadable[0]].Reason)
		}
		states := make([]State, 0)
		for _, runID := range chosenBy(index, choose) {
			state, err := s.Read(runID)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil && !last {
				return nil, errChosenUnreadable
			}
			if err != nil {
				return nil, fmt.Errorf("discover %s runs: %w", label, err)
			}
			if keep(state) {
				states = append(states, state)
			}
		}
		return states, nil
	})
}

// itemRunsOnce answers Runs for any item from one reading of the run index,
// taken the first time an item's runs are asked for, for a caller asking about
// many items at one moment, such as one listing of the docket. Runs reads the
// index again for each item, and checking the index against the folder lists
// every record each time. Anything the held index cannot answer as Runs would,
// such as a record it names that will not read, or an unreadable record that
// may be one of the item's, is asked of Runs, which rebuilds the index and
// asks again.
func (s *Store) itemRunsOnce() func(workItemID string) ([]State, error) {
	var index runIndex
	var problem error
	read := false
	return func(workItemID string) ([]State, error) {
		id := strings.TrimSpace(workItemID)
		if id == "" || s.reading != nil {
			return s.Runs(workItemID)
		}
		if !read {
			index, problem = s.runIndex()
			read = true
		}
		if problem != nil {
			return s.Runs(id)
		}
		for _, left := range index.Unreadable {
			if left.mayBelongTo(id) {
				return s.Runs(id)
			}
		}
		states := make([]State, 0)
		for _, runID := range chosenBy(index, func(entry runIndexEntry) bool { return entry.WorkItemID == id }) {
			state, err := s.Read(runID)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return s.Runs(id)
			}
			if state.WorkItemID == id {
				states = append(states, state)
			}
		}
		NewestFirst(states)
		return states, nil
	}
}

// indexedReadable reads the records the index chooses as indexed does, except
// that nothing unreadable refuses the answer: every record the index holds as
// unreadable is returned beside it, and a chosen record that will not read has
// the index rebuilt so that it is one of those (rebuildingOnce). The unreadable
// records it names are the index's own list of them. A record that still will
// not read after the rebuild — changed again in between — is named as well.
func (s *Store) indexedReadable(label string, choose func(runIndexEntry) bool, keep func(State) bool) ([]State, []Unreadable, error) {
	type answer struct {
		states     []State
		unreadable []Unreadable
	}
	read, err := rebuildingOnce(s, func(last bool) (answer, error) {
		index, err := s.runIndex()
		if err != nil {
			return answer{}, err
		}
		read := answer{states: make([]State, 0), unreadable: s.unreadableOf(index)}
		for _, runID := range chosenBy(index, choose) {
			state, err := s.Read(runID)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil && !last {
				return answer{}, errChosenUnreadable
			}
			if err != nil {
				read.unreadable = append(read.unreadable, s.unreadableAt(runID, err))
				continue
			}
			if keep(state) {
				read.states = append(read.states, state)
			}
		}
		return read, nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("discover %s runs: %w", label, err)
	}
	return read.states, read.unreadable, nil
}

// chosenBy is the runs the index names that choose holds of, in run order.
func chosenBy(index runIndex, choose func(runIndexEntry) bool) []string {
	ids := make([]string, 0)
	for runID, entry := range index.Runs {
		if choose(entry) {
			ids = append(ids, runID)
		}
	}
	sort.Strings(ids)
	return ids
}

// unreadableRunNotices says each unreadable record once per process, as
// noteUnknownFields does, so a listing read every minute does not repeat it.
var unreadableRunNotices = struct {
	sync.Mutex
	said map[string]bool
}{said: map[string]bool{}}

func noteUnreadableRun(runID string, left unreadableRun) {
	unreadableRunNotices.Lock()
	defer unreadableRunNotices.Unlock()
	if unreadableRunNotices.said[runID] {
		return
	}
	unreadableRunNotices.said[runID] = true
	unknownFieldNotices.Lock()
	to := unknownFieldNotices.to
	unknownFieldNotices.Unlock()
	if left.ended() {
		fmt.Fprintf(to, "the run record %s could not be read; what can still be read of it says the run ended, so it is left out of the runs the harness counts and lists, and it is kept as it is: %s\n", runID, left.Reason)
		return
	}
	fmt.Fprintf(to, "the run record %s could not be read, and nothing that can be read of it says the run ended, so it may be a run still going: until it reads, starting a run and listing its work item's runs are refused rather than step over it, and it is read again as soon as its file changes: %s\n", runID, left.Reason)
}
