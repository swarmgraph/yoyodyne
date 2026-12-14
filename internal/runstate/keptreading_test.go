package runstate

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// listsAgree fails where a kept listing says anything a fresh RecordedReadable
// would not, and returns how many records the kept listing decoded.
func listsAgree(t *testing.T, store *Store, kept *KeptRecords) int {
	t.Helper()
	states, unreadable, err := store.RecordedKept(kept)
	if err != nil {
		t.Fatalf("RecordedKept() error = %v", err)
	}
	fresh, freshUnreadable, err := store.RecordedReadable()
	if err != nil {
		t.Fatalf("RecordedReadable() error = %v", err)
	}
	if !reflect.DeepEqual(states, fresh) {
		t.Fatalf("RecordedKept() = %#v\nwant what RecordedReadable lists, %#v", states, fresh)
	}
	if len(unreadable) != len(freshUnreadable) {
		t.Fatalf("RecordedKept() unreadable = %v, want %v", unreadable, freshUnreadable)
	}
	for index := range unreadable {
		if unreadable[index].Record != freshUnreadable[index].Record {
			t.Fatalf("RecordedKept() unreadable = %v, want %v", unreadable, freshUnreadable)
		}
	}
	return kept.Decoded()
}

// A kept listing lists what a fresh one does whatever happened in between —
// nothing, a record replaced, one added, one removed, one torn and mended —
// and decodes only the records whose files changed.
func TestAKeptListingOfRunRecordsDecodesOnlyWhatChanged(t *testing.T) {
	store := newTestStore(t)
	var recorded []State
	for range 4 {
		state := testState(t, StatusSucceeded)
		if err := store.Create(state); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		recorded = append(recorded, state)
	}
	kept := &KeptRecords{}
	if decoded := listsAgree(t, store, kept); decoded != 4 {
		t.Fatalf("the first listing decoded %d records, want all 4", decoded)
	}
	if decoded := listsAgree(t, store, kept); decoded != 0 {
		t.Fatalf("a listing over nothing changed decoded %d records, want none", decoded)
	}

	replaced := recorded[1]
	replaced.UpdatedAt = replaced.UpdatedAt.Add(time.Minute)
	replaced.Blocker = "the checks failed"
	if err := store.Save(replaced); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	added := testState(t, StatusRunning)
	if err := store.Create(added); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	removed, err := store.statePath(recorded[2].RunID)
	if err != nil {
		t.Fatalf("statePath() error = %v", err)
	}
	if err := os.Remove(removed); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if decoded := listsAgree(t, store, kept); decoded != 2 {
		t.Fatalf("a listing after one replacement and one addition decoded %d records, want 2", decoded)
	}

	// A torn record is read again on every listing, as RecordedReadable reads
	// it, until it reads.
	torn, err := store.statePath(recorded[3].RunID)
	if err != nil {
		t.Fatalf("statePath() error = %v", err)
	}
	whole, err := os.ReadFile(torn)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if err := os.WriteFile(torn, []byte(`{"run_id":`), 0o600); err != nil {
		t.Fatalf("tear the record: %v", err)
	}
	for range 2 {
		if decoded := listsAgree(t, store, kept); decoded != 1 {
			t.Fatalf("a listing with a torn record decoded %d records, want the torn one alone", decoded)
		}
	}
	if err := os.WriteFile(torn, whole, 0o600); err != nil {
		t.Fatalf("mend the record: %v", err)
	}
	if decoded := listsAgree(t, store, kept); decoded != 1 {
		t.Fatalf("a listing after the record was mended decoded %d records, want it alone", decoded)
	}
	if decoded := listsAgree(t, store, kept); decoded != 0 {
		t.Fatalf("a listing over nothing changed decoded %d records, want none", decoded)
	}
}

// A stamp tells an unchanged file from one replaced or appended to, and never
// takes a file nobody stamped for a current one.
func TestAFileStampSaysWhetherTheFileChanged(t *testing.T) {
	path := t.TempDir() + "/log.jsonl"
	if _, found, err := StampFile(path); err != nil || found {
		t.Fatalf("StampFile() of nothing = %v, %v; want not found", found, err)
	}
	if err := os.WriteFile(path, []byte("one\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	first, _, err := StampFile(path)
	if err != nil {
		t.Fatalf("StampFile() error = %v", err)
	}
	again, _, _ := StampFile(path)
	if !first.Same(again) {
		t.Fatal("two stamps of an unchanged file differ")
	}
	if (FileStamp{}).Same(first) || first.Same(FileStamp{}) {
		t.Fatal("a stamp nobody took is the same as a file's")
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("OpenFile() error = %v", err)
	}
	if _, err := file.WriteString(strings.Repeat("two", 3) + "\n"); err != nil {
		t.Fatalf("append: %v", err)
	}
	file.Close()
	appended, _, _ := StampFile(path)
	if first.Same(appended) {
		t.Fatal("a stamp of a log appended to is the same as before it was")
	}
	replacement := path + ".new"
	if err := os.WriteFile(replacement, []byte("one\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.Rename(replacement, path); err != nil {
		t.Fatalf("Rename() error = %v", err)
	}
	renamed, _, _ := StampFile(path)
	if appended.Same(renamed) || first.Same(renamed) {
		t.Fatal("a stamp of a file replaced by a rename is the same as the file it replaced")
	}
}

// A record the reader sets aside is held as its stamp alone and left out of
// every listing while its file is unchanged, so what is held whole does not
// grow with the records set aside; one whose file changes is decoded and shown
// to the reader again.
func TestAKeptListingHoldsASetAsideRecordAsItsStampAlone(t *testing.T) {
	store := newTestStore(t)
	running := testState(t, StatusRunning)
	if err := store.Create(running); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	finished := func(state State) bool { return state.Status.Terminal() }
	kept := &KeptRecords{SetAside: finished}
	var last State
	for round, count := range []int{3, 30} {
		for range count {
			last = testState(t, StatusSucceeded)
			if err := store.Create(last); err != nil {
				t.Fatalf("Create() error = %v", err)
			}
		}
		for range 2 {
			states, _, err := store.RecordedKept(kept)
			if err != nil {
				t.Fatalf("RecordedKept() error = %v", err)
			}
			if len(states) != 1 || states[0].RunID != running.RunID {
				t.Fatalf("round %d listed %d records, want only the one in flight", round, len(states))
			}
			if kept.Whole() != 1 {
				t.Fatalf("round %d holds %d records whole, want only the one in flight", round, kept.Whole())
			}
		}
		if kept.Decoded() != 0 {
			t.Fatalf("a listing over nothing changed decoded %d records, want none", kept.Decoded())
		}
	}
	if aside := len(kept.Aside()); aside != 33 {
		t.Fatalf("set aside %d records, want all 33 finished", aside)
	}

	last.UpdatedAt = last.UpdatedAt.Add(time.Minute)
	if err := store.Save(last); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	var shown []string
	kept.SetAside = func(state State) bool {
		shown = append(shown, state.RunID)
		return finished(state)
	}
	if _, _, err := store.RecordedKept(kept); err != nil {
		t.Fatalf("RecordedKept() error = %v", err)
	}
	if kept.Decoded() != 1 || len(shown) != 2 {
		t.Fatalf("decoded %d and showed %v, want the changed record decoded and shown beside the one held whole", kept.Decoded(), shown)
	}
}

// landedPiecesDesign records a run that published an architect's design naming
// build pieces and landed it, so its index entry says the design waits on the
// Lead Product Manager, which is read from the design's text.
func landedPiecesDesign(t *testing.T, store *Store) State {
	t.Helper()
	documents := artifact.StoreFor(t.TempDir(), config.Product{Specifications: config.DefaultSpecifications, Designs: config.DefaultDesigns,
		Decisions: config.DefaultDecisions, Invariants: config.DefaultInvariants})
	write := artifact.Write{Action: artifact.WriteCreate, ID: "kept-pieces", Kind: artifact.KindDesign, Title: "Kept pieces",
		Directory: "docs/designs", Body: piecesDesign, Reason: "the pieces"}
	candidate, automatic, err := documents.PrepareConfirmation(domain.RoleArchitect, write, artifact.Policy{Designs: domain.ApprovalAutomatic},
		"confirmed under policy", time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC))
	if err != nil || !automatic {
		t.Fatalf("PrepareConfirmation() = %v, %v", automatic, err)
	}
	publication := DocumentPublication{Candidate: candidate, ConversationID: "chat-architect", WriteID: "document-7.1", Turn: 1, Owner: domain.RoleArchitect,
		AuthorBackend: string(domain.BackendClaudeCode), AuthorModel: "opus"}
	state := integratedState(t, PhaseCleaningUp)
	state.RunID, state.WorkItemID, state.Document = publication.RunID(), publication.RunID(), &publication
	if !state.DesignPiecesWaiting() {
		t.Fatal("the fixture's design names no build pieces waiting")
	}
	if err := store.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return state
}

// With many ended runs and a few in progress, a remembering store holds whole
// only the runs in progress, and each ended run as its stamp and the record
// without the text the status picture never reads. Every reading through it
// answers what the store answers, shortened in exactly that way, before and
// after an ended run's file changes, and the run index is still built from
// whole records.
func TestARememberingStoreHoldsWholeOnlyTheRunsInProgress(t *testing.T) {
	store := newTestStore(t)
	for range 2 {
		if err := store.Create(testState(t, StatusRunning)); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
	}
	var ended []State
	for index := range 30 {
		state := testState(t, StatusSucceeded)
		state.SaveDeveloperSummary(DeveloperSummary{Text: strings.Repeat("what the developer did. ", 50), Content: "summary", Attempt: 1})
		state.SaveDeveloperSummary(DeveloperSummary{Text: strings.Repeat("what the repair did. ", 50), Content: "summary", Attempt: 2})
		state.ReviewSummary = strings.Repeat("what the reviewer found. ", 50)
		if index%10 == 0 {
			state.Status = StatusFailed
		}
		if err := store.Create(state); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		ended = append(ended, state)
	}
	design := landedPiecesDesign(t, store)

	memo := &RecordMemo{}
	remembering := store.Remembering(memo)
	agree := func() {
		t.Helper()
		states, err := remembering.Recorded()
		if err != nil {
			t.Fatalf("Recorded() error = %v", err)
		}
		fresh, err := store.Recorded()
		if err != nil {
			t.Fatalf("Recorded() error = %v", err)
		}
		if len(states) != len(fresh) {
			t.Fatalf("a remembering store lists %d records, want %d", len(states), len(fresh))
		}
		for index := range fresh {
			if want := shownOf(fresh[index]); !reflect.DeepEqual(states[index], want) {
				t.Fatalf("a remembering store reads %#v\nwant the record shortened as kept, %#v", states[index], want)
			}
			if !fresh[index].Status.Terminal() {
				continue
			}
			if held := states[index]; held.DeveloperSummary != nil || held.EarlierDeveloperSummaries != nil || held.ReviewSummary != "" ||
				held.Document != nil && held.Document.Candidate.Content != "" {
				t.Fatalf("ended run %s is held with text the status picture never reads", held.RunID)
			}
		}
		if whole, shown := memo.Holding(); whole != 2 || shown != len(ended)+1 {
			t.Fatalf("the memo holds %d records whole and %d as stamps, want the 2 in progress whole and the %d ended as stamps", whole, shown, len(ended)+1)
		}
	}
	agree()
	before := memo.Decoded()
	agree()
	if decoded := memo.Decoded() - before; decoded != 0 {
		t.Fatalf("a reading over nothing changed decoded %d records, want none", decoded)
	}

	// An ended run whose file changes is decoded again and held as a stamp
	// again; one that is taken up again is held whole while it runs.
	changed := ended[3]
	changed.UpdatedAt = changed.UpdatedAt.Add(time.Minute)
	changed.Blocker = "the record changed"
	if err := store.Save(changed); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	before = memo.Decoded()
	agree()
	if decoded := memo.Decoded() - before; decoded != 1 {
		t.Fatalf("a reading after one record changed decoded %d records, want that one", decoded)
	}

	// The run index is built from whole records even through a remembering
	// store whose ended runs are held without their document's text.
	if err := os.Remove(store.runIndexPath()); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	index, err := remembering.runIndex()
	if err != nil {
		t.Fatalf("runIndex() error = %v", err)
	}
	if entry := index.Runs[design.RunID]; !entry.DesignPieces {
		t.Fatalf("the index rebuilt through a remembering store says %s's design pieces do not wait, want them waiting as its whole record says", design.RunID)
	}
}

// What is kept of an ended run leaves out its document's text and the
// developer's and reviewer's summaries, except a reviewer's summary that is
// the account an escalation was raised with; a run not yet ended is kept as
// it is.
func TestAnEndedRunIsShownWithoutTextThePictureNeverReads(t *testing.T) {
	t.Parallel()
	escalated := State{Status: StatusFailed, ReviewDecision: ReviewEscalate, ReviewSummary: "nobody could meet this item",
		DeveloperSummary: &DeveloperSummary{Text: "done"}, Document: &DocumentPublication{Candidate: artifact.ConfirmedDocument{Content: "# A design", Before: "abc"}}}
	shown := shownOf(escalated)
	if shown.ReviewSummary != escalated.ReviewSummary || shown.EscalationReason() != escalated.EscalationReason() {
		t.Fatalf("an escalation's account was left out: %q", shown.ReviewSummary)
	}
	if shown.DeveloperSummary != nil || shown.Document.Candidate.Content != "" || shown.Document.Candidate.Before != "abc" {
		t.Fatalf("shownOf() = %#v, want the developer's summary and the document's text left out and everything else kept", shown)
	}
	if escalated.Document.Candidate.Content != "# A design" {
		t.Fatal("shownOf() changed the record it was given")
	}
	running := escalated
	running.Status = StatusRunning
	if kept := shownOf(running); !reflect.DeepEqual(kept, running) {
		t.Fatalf("shownOf() changed a run not yet ended: %#v", kept)
	}
}
