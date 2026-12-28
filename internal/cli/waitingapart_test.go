package cli

// Items a pass lists apart from the work to take
// (docs/designs/waiting-apart-in-a-pass.md), through the real reading and the
// real trigger.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

const (
	apartHeading   = "### Waiting on their own child items, the harness, or the Lead Product Manager"
	settleOpening  = "Your passes have left "
	coordinator    = "yoyodyne-fp3"
	coordinatorKid = "yoyodyne-fp3.6"
	otherWork      = "yoyodyne-gtx"
)

// scriptedPasses answers each pass with the next account, and keeps what each
// pass was told.
type scriptedPasses struct {
	accounts []sweep.Result
	messages []string
}

func (r *scriptedPasses) Wake(_ context.Context, _ domain.AgentRole, _, _, _, message string, _ orchestrator.RecurringTurnOptions) (orchestrator.Turn, error) {
	r.messages = append(r.messages, message)
	account := sweep.Result{Status: sweep.StatusComplete, Summary: "Looked at the work."}
	if index := len(r.messages) - 1; index < len(r.accounts) {
		account = r.accounts[index]
	}
	return orchestrator.Turn{ConversationID: "chat-1", Result: &account}, nil
}

// notesByItem keeps the notes a pass writes on items.
type notesByItem map[string][]string

func (n notesByItem) AppendNote(_ context.Context, id, note string) error {
	n[id] = append(n[id], note)
	return nil
}

func leaves(items ...sweep.Left) sweep.Result {
	return sweep.Result{Status: sweep.StatusComplete, Summary: "Took nothing.", Left: items}
}

// firePasses fires the development manager's pass once an hour, once for each
// call of between, which may change the listing before that pass.
func firePasses(t *testing.T, listing *passWorkListing, runs orchestrator.PublicationRuns, role *scriptedPasses, notes notesByItem, between ...func()) []runstate.Sweep {
	t.Helper()
	store, err := runstate.NewSweepStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	trigger := orchestrator.Trigger{
		Tasks: map[string]config.RecurringTask{"dm-pass": {
			Role: domain.RoleDevelopmentManager, Every: config.Duration(45 * time.Minute), Enabled: true, Prompt: "Move the work.", MaxTurns: 1,
		}},
		Claims: store, Reports: store, Roles: role, ItemNotes: notes, Clock: settableClock{at: &at},
		ConversationWork: sweepConversationWork{items: listing, runs: runs},
	}
	for _, before := range between {
		if before != nil {
			before()
		}
		if fired, err := trigger.Fire(context.Background()); err != nil || len(fired.Fired) != 1 {
			t.Fatalf("Fire() = %+v, %v", fired, err)
		}
		at = at.Add(time.Hour)
	}
	recorded, _, err := store.List()
	if err != nil || len(recorded) != len(between) {
		t.Fatalf("recorded = %d passes (%v), want %d", len(recorded), err, len(between))
	}
	return recorded
}

func entryFor(t *testing.T, pass runstate.Sweep, id string) runstate.DeliveredWork {
	t.Helper()
	for _, item := range pass.Delivered {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("the pass recorded no entry for %s: %+v", id, pass.Delivered)
	return runstate.DeliveredWork{}
}

func coordinatorListing() *passWorkListing {
	manager := domain.ConversationWith(domain.RoleDevelopmentManager)
	return &passWorkListing{items: []beads.WorkItem{
		{ID: coordinator, Title: "Document landing coordinator", Status: "open", Priority: 1, Executor: manager},
		{ID: coordinatorKid, Title: "A piece of it", Status: "open", Priority: 1, Parent: coordinator},
		{ID: otherWork, Title: "Other work", Status: "open", Priority: 2, Executor: manager},
	}}
}

func TestACoordinatorItsRoleSaysWaitsOnItsChildrenIsListedApartUntilTheLastCloses(t *testing.T) {
	t.Parallel()
	listing := coordinatorListing()
	role := &scriptedPasses{accounts: []sweep.Result{
		leaves(sweep.Left{Item: coordinator, Reason: "it waits on its pieces", WaitsOn: sweep.LeftWaitsOnChildren}),
	}}
	notes := notesByItem{}
	closeChild := func() { listing.items[1].Status = "closed" }
	recorded := firePasses(t, listing, nil, role, notes, nil, nil, nil, closeChild)
	// Listing apart adds no tracker read: one listing for each pass's one turn,
	// which is what the reading made before.
	if listing.reads != 4 {
		t.Fatalf("tracker listings = %d, want 4, one for each pass", listing.reads)
	}

	said := entryFor(t, recorded[0], coordinator)
	if said.WaitsOnChildren == "" || said.OpenChildren != coordinatorKid || said.Apart {
		t.Fatalf("the first pass's entry = %+v, want the word kept with its open child", said)
	}
	for index := 1; index <= 2; index++ {
		message := role.messages[index]
		if !strings.Contains(message, apartHeading) || !strings.Contains(message, "(yoyodyne-fp3): waits on its open child items "+coordinatorKid) {
			t.Fatalf("pass %d was not told the coordinator waits apart:\n%s", index+1, message)
		}
		if strings.Contains(message, "(yoyodyne-fp3) [P1") || strings.Contains(message, settleOpening) {
			t.Fatalf("pass %d was handed the coordinator as work, or told to decide it:\n%s", index+1, message)
		}
		entry := entryFor(t, recorded[index], coordinator)
		if !entry.Apart || entry.HeldOutside == "" || entry.WaitsOnChildren != said.WaitsOnChildren || entry.Taken || entry.LeftInARow != 0 {
			t.Fatalf("pass %d's entry = %+v, want it apart, held from outside, carrying the word", index+1, entry)
		}
		if first, _ := recorded[index].FirstDelivered(); first.ID != otherWork {
			t.Fatalf("pass %d's first item = %+v, want the work to take first", index+1, first)
		}
	}
	for _, note := range notes[coordinator] {
		if strings.Contains(note, "dm-pass#2 ") || strings.Contains(note, "dm-pass#3 ") {
			t.Fatalf("a pass that listed the coordinator apart wrote a passed-over note on it: %q", note)
		}
	}

	back := role.messages[3]
	if strings.Contains(back, apartHeading) || !strings.Contains(back, "Document landing coordinator (yoyodyne-fp3) [P1, open]") ||
		!strings.Contains(back, "Back in your work to take: every child item it waited on has closed, the last of them "+coordinatorKid) {
		t.Fatalf("the pass after the last child closed did not get the coordinator back:\n%s", back)
	}
	if entry := entryFor(t, recorded[3], coordinator); entry.Apart || entry.WaitsOnChildren != "" {
		t.Fatalf("the entry once its children closed = %+v, want the word dropped", entry)
	}
}

func TestTheWordOnAnItemWithNoOpenChildIsDroppedAndTheNextPassIsTold(t *testing.T) {
	t.Parallel()
	listing := coordinatorListing()
	listing.items = []beads.WorkItem{listing.items[2]}
	role := &scriptedPasses{accounts: []sweep.Result{
		leaves(sweep.Left{Item: otherWork, Reason: "it waits on its pieces", WaitsOn: sweep.LeftWaitsOnChildren}),
	}}
	recorded := firePasses(t, listing, nil, role, notesByItem{}, nil, nil)

	entry := entryFor(t, recorded[0], otherWork)
	if !entry.WaitsOnDropped || entry.WaitsOnChildren != "" || entry.Reason != "it waits on its pieces" || entry.LeftInARow != 1 {
		t.Fatalf("entry = %+v, want an ordinary left entry with the word dropped", entry)
	}
	if next := role.messages[1]; strings.Contains(next, apartHeading) || !strings.Contains(next, "does not list it apart") || !strings.Contains(next, otherWork) {
		t.Fatalf("the next pass was not told the word was dropped:\n%s", next)
	}
}

func TestACoordinatorWithOpenChildrenButNoWordIsListedAndPressedAsBefore(t *testing.T) {
	t.Parallel()
	listing := coordinatorListing()
	left := leaves(sweep.Left{Item: coordinator, Reason: "it waits on its pieces"})
	role := &scriptedPasses{accounts: []sweep.Result{left, left}}
	recorded := firePasses(t, listing, nil, role, notesByItem{}, nil, nil, nil)

	if strings.Contains(role.messages[0], apartHeading) || !strings.Contains(role.messages[0], "(yoyodyne-fp3) [P1, open]") {
		t.Fatalf("an item with no word was not listed as work:\n%s", role.messages[0])
	}
	if !strings.Contains(role.messages[2], settleOpening+coordinator) || recorded[1].Delivered[0].LeftInARow != 2 {
		t.Fatalf("the third pass was not told to decide the coordinator:\n%s", role.messages[2])
	}
}

func TestAnItemNamedFirstIsWorkToTakeWhateverItWaitsOn(t *testing.T) {
	t.Parallel()
	work := sweepConversationWork{}
	item := coordinatorListing().items[0]
	item.PassFirst = &beads.PassFirst{Role: domain.RoleDevelopmentManager, Reason: "it is due", By: domain.RoleProductManager, At: time.Now()}
	toTake, apart, _, _ := work.apart(domain.RoleDevelopmentManager, []beads.WorkItem{item},
		orchestrator.CarriedWaits{coordinator: {ID: coordinator, WaitsOnChildren: "dm-pass#1"}}, map[string][]string{coordinator: {coordinatorKid}})
	if len(toTake) != 1 || len(apart) != 0 {
		t.Fatalf("toTake = %v, apart = %v, want the named item in the work to take", toTake, apart)
	}
}

// publicationRuns is the run store as a publication item's hold is read.
type publicationRuns struct {
	runs  []runstate.State
	waits []runstate.DocumentWait
	err   error
}

func (p *publicationRuns) Runs(string) ([]runstate.State, error) { return p.runs, p.err }
func (p *publicationRuns) DocumentWaits() ([]runstate.DocumentWait, error) {
	return p.waits, p.err
}

const publicationItem = "yoyodyne-ysap"

// heldConversations is the conversations' records as a held document is read
// from them.
type heldConversations struct {
	conversations []runstate.Conversation
	err           error
}

func (h *heldConversations) Recorded() ([]runstate.Conversation, error) {
	return h.conversations, h.err
}

func publicationListing() *passWorkListing {
	return &passWorkListing{items: []beads.WorkItem{{
		ID: publicationItem, Title: "Publish the scheduled message intake design", Status: "open", Priority: 1,
		Executor: domain.ConversationWith(domain.RoleDevelopmentManager),
		Notes:    "Filed by the harness when run run-1 started publishing document document-5.1.\nDocument publication: document-5.1 from chat-1",
	}}}
}

func queuedPublication() runstate.State {
	return runstate.State{RunID: "run-1", Status: runstate.StatusSucceeded,
		Document:    &runstate.DocumentPublication{WriteID: "document-5.1"},
		MergeQueue:  &runstate.MergeQueueAdmissionRecord{EntryID: "mqe-1", TargetBranch: "main"},
		PullRequest: &runstate.PullRequest{Number: 5157}}
}

func TestAPublicationItemTheHarnessHoldsIsListedApartUntilItsRunHandsItBack(t *testing.T) {
	t.Parallel()
	listing := publicationListing()
	runs := &publicationRuns{runs: []runstate.State{queuedPublication()}}
	role := &scriptedPasses{}
	notes := notesByItem{}
	handBack := func() { runs.runs[0].MergeQueue, runs.runs[0].Status = nil, runstate.StatusFailed }
	recorded := firePasses(t, listing, runs, role, notes, nil, nil, nil, handBack)

	for index := 0; index < 3; index++ {
		message := role.messages[index]
		if !strings.Contains(message, apartHeading) || !strings.Contains(message, "its document document-5.1 waits in the merge queue for main as entry mqe-1 on pull request #5157") ||
			strings.Contains(message, "[P1, open]") || strings.Contains(message, settleOpening) {
			t.Fatalf("pass %d did not list the publication apart:\n%s", index+1, message)
		}
		if _, handed := recorded[index].FirstDelivered(); handed {
			t.Fatalf("pass %d had a first item to take: %+v", index+1, recorded[index].Delivered)
		}
		if entry := entryFor(t, recorded[index], publicationItem); !entry.Apart || entry.HeldOutside == "" || entry.Reason != "" {
			t.Fatalf("pass %d's entry = %+v", index+1, entry)
		}
	}
	for _, note := range notes[publicationItem] {
		if !strings.Contains(note, "dm-pass#4 ") {
			t.Fatalf("a pass that listed the publication apart wrote a passed-over note on it: %q", note)
		}
	}
	if back := role.messages[3]; strings.Contains(back, apartHeading) || !strings.Contains(back, "("+publicationItem+") [P1, open]") {
		t.Fatalf("the handed-back publication did not return to the work to take:\n%s", back)
	}
}

func TestWhatHoldsAPublicationItemIsSaidAndAnUnreadableRecordListsItAsWork(t *testing.T) {
	t.Parallel()
	running := runstate.State{RunID: "run-1", Status: runstate.StatusRunning, Document: &runstate.DocumentPublication{WriteID: "document-5.1"},
		StartedAt: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
	waiting := runstate.DocumentWait{Document: runstate.DocumentPublication{WriteID: "document-5.1"}, Since: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
	handedBack := runstate.State{RunID: "run-1", Status: runstate.StatusFailed, Document: &runstate.DocumentPublication{WriteID: "document-5.1",
		Candidate: artifact.ConfirmedDocument{Artifact: artifact.Artifact{ID: "scheduled-message-intake"}}}}
	heldUntil := &heldConversations{conversations: []runstate.Conversation{{ConversationID: "chat-1", PendingWrites: []runstate.PendingWrite{
		{ID: "document-5.1", Artifact: "scheduled-message-intake", Hold: &artifact.SendingHold{UntilClosed: "yoyodyne-x", Reason: "it waits on x"}}}}}}
	keptForRoom := &heldConversations{conversations: []runstate.Conversation{{ConversationID: "chat-1", PendingWrites: []runstate.PendingWrite{
		{ID: "document-7.1", Artifact: "scheduled-message-intake", WaitsForRoom: true}}}}}
	otherConversation := &heldConversations{conversations: []runstate.Conversation{{ConversationID: "chat-2", PendingWrites: []runstate.PendingWrite{
		{ID: "document-5.1", Artifact: "another-document", Hold: &artifact.SendingHold{UntilClosed: "yoyodyne-x", Reason: "r"}}}}}}
	for _, test := range []struct {
		name          string
		runs          *publicationRuns
		conversations *heldConversations
		apart         string
		said          string
	}{
		{name: "held until an item closes", runs: &publicationRuns{}, conversations: heldUntil, apart: "its document document-5.1 is held from sending by its role until yoyodyne-x closes"},
		{name: "a revision kept for want of a waiting place", runs: &publicationRuns{runs: []runstate.State{handedBack}}, conversations: keptForRoom,
			apart: "its document document-7.1 is kept by the harness until a waiting place frees in conversation chat-1"},
		{name: "the same write in another conversation", runs: &publicationRuns{}, conversations: otherConversation},
		{name: "conversations unreadable", runs: &publicationRuns{}, conversations: &heldConversations{err: errors.New("record torn")},
			said: "the documents the conversations keep held could not be read: record torn"},
		{name: "publishing", runs: &publicationRuns{runs: []runstate.State{running}}, apart: "run run-1 is publishing its document document-5.1"},
		{name: "waiting to start", runs: &publicationRuns{waits: []runstate.DocumentWait{waiting}}, apart: "for the harness to start its publishing run, attempt 1 of at most 3"},
		{name: "in the merge queue", runs: &publicationRuns{runs: []runstate.State{queuedPublication()}}, apart: "waits in the merge queue"},
		{name: "handed back", runs: &publicationRuns{runs: []runstate.State{{RunID: "run-1", Status: runstate.StatusFailed, Document: &runstate.DocumentPublication{WriteID: "document-5.1"}}}}},
		{name: "another document's run", runs: &publicationRuns{runs: []runstate.State{{RunID: "run-2", Status: runstate.StatusRunning, Document: &runstate.DocumentPublication{WriteID: "document-9.1"}}}}},
		{name: "unreadable", runs: &publicationRuns{err: errors.New("disk on fire")}, said: "could not be read, so it is listed here"},
	} {
		t.Run(test.name, func(t *testing.T) {
			work := sweepConversationWork{items: publicationListing(), runs: test.runs}
			if test.conversations != nil {
				work.conversations = test.conversations
			}
			reading, err := work.Read(context.Background(), domain.RoleDevelopmentManager, nil, nil)
			if err != nil || len(reading.Items) != 1 {
				t.Fatalf("Read() = %+v, %v", reading, err)
			}
			if test.apart != "" {
				if !reading.Items[0].Apart || !strings.Contains(reading.Section, test.apart) {
					t.Fatalf("not listed apart with %q:\n%s", test.apart, reading.Section)
				}
				return
			}
			if reading.Items[0].Apart || !strings.Contains(reading.Section, "("+publicationItem+") [P1, open]") || !strings.Contains(reading.Section, test.said) {
				t.Fatalf("not listed as work to take with %q:\n%s", test.said, reading.Section)
			}
		})
	}
}

func TestADroppedWordIsToldInTheNextTurnOfTheSamePassAndNotAgain(t *testing.T) {
	t.Parallel()
	listing := coordinatorListing()
	listing.items = []beads.WorkItem{listing.items[2]}
	first := leaves(sweep.Left{Item: otherWork, Reason: "it waits on its pieces", WaitsOn: sweep.LeftWaitsOnChildren})
	first.Status = sweep.StatusMore
	role := &scriptedPasses{accounts: []sweep.Result{first}}
	store, err := runstate.NewSweepStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	trigger := orchestrator.Trigger{
		Tasks: map[string]config.RecurringTask{"dm-pass": {
			Role: domain.RoleDevelopmentManager, Every: config.Duration(45 * time.Minute), Enabled: true, Prompt: "Move the work.", MaxTurns: 2,
		}},
		Claims: store, Reports: store, Roles: role, ItemNotes: notesByItem{}, Clock: settableClock{at: &at},
		ConversationWork: sweepConversationWork{items: listing},
	}
	for range 2 {
		if _, err := trigger.Fire(context.Background()); err != nil {
			t.Fatal(err)
		}
		at = at.Add(time.Hour)
	}
	if len(role.messages) != 3 || !strings.Contains(role.messages[1], "Your last turn said") || !strings.Contains(role.messages[1], "does not list it apart") {
		t.Fatalf("the second turn of the pass was not told the word was dropped: %q", role.messages)
	}
	if strings.Contains(role.messages[2], "does not list it apart") {
		t.Fatalf("the next pass was told again:\n%s", role.messages[2])
	}
	recorded, _, err := store.List()
	if err != nil || len(recorded) != 2 {
		t.Fatalf("recorded = %d (%v)", len(recorded), err)
	}
	if entry := entryFor(t, recorded[0], otherWork); !entry.WaitsOnDropped || !entry.WaitsOnDroppedTold {
		t.Fatalf("entry = %+v, want the word dropped and told within the pass", entry)
	}
}
