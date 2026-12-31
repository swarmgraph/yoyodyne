package chat

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

const (
	plannedID     = "lending-tools-out"
	namesPlanned  = "Build piece 1 of the lending-tools-out design."
	buildsPlanned = "Builds document: lending-tools-out at revision 0"
	noneBuilt     = "Builds no document"
)

// createNaming is a creation whose description is the one given, with any
// further arguments.
func createNaming(description, further string) string {
	return `{"action":"create","kind":"feature","title":"Lend for longer","description":"` + description + `","goal":"` + theGoal +
		`","parent":"yoyodyne-a1",` + further + `"reason":"the design says so"}`
}

func servesBuilding(lists string) string {
	return `{"action":"serves","id":"yoyodyne-a1",` + lists + `,"reason":"it builds this"}`
}

// building is a conversation over a target branch holding a planned design with
// an identifier of three words, another of one, a built design and a goals
// document, and a tracker holding yoyodyne-a1.
type building struct {
	role  domain.AgentRole
	notes string
	// proposes puts every creation to the operator as a proposal.
	proposes bool
	// unlanded leaves the planned design off the target branch.
	unlanded bool
}

func (c building) open(t *testing.T, actions ...string) (*Session, *fakeTracker) {
	t.Helper()
	options, repository := documentOptions(t, &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Recording it.", actions...)},
		{SessionID: "session-1", FinalText: "Recorded."},
	}})
	store := options.Documents.(artifact.Store)
	landings := &fakeLandings{commit: landedCommit, target: map[string]string{}}
	for _, draft := range []artifact.Draft{
		{ID: plannedID, Kind: artifact.KindDesign, Title: "Lending tools out", Directory: "docs/designs", Built: artifact.BuiltProposed},
		{ID: "lending", Kind: artifact.KindDesign, Title: "Lending", Directory: "docs/designs", Built: artifact.BuiltPartly},
		{ID: "returning-tools-late", Kind: artifact.KindDesign, Title: "Returning late", Directory: "docs/designs", Built: artifact.BuiltBuilt},
	} {
		draft.Body, draft.Reason = "# "+draft.Title+"\n\n## Decision\n\nTools are lent.\n", "first"
		if _, err := store.Create(domain.RoleArchitect, draft, fixedClock{}.Now().Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
		path := "docs/designs/" + draft.ID + ".md"
		content, err := os.ReadFile(filepath.Join(repository, path))
		if err != nil {
			t.Fatal(err)
		}
		if !c.unlanded || draft.ID != plannedID {
			landings.target[path] = string(content)
		}
	}
	if _, err := store.Create(domain.RoleProductManager, artifact.Draft{ID: "lending-goals-now", Kind: artifact.KindGoals, Title: "Goals", Directory: "docs/product", Body: "# Goals\n\n## Goals\n\n- Lend tools.\n", Reason: "first"}, fixedClock{}.Now()); err != nil {
		t.Fatal(err)
	}
	goals, err := os.ReadFile(filepath.Join(repository, "docs/product/lending-goals-now.md"))
	if err != nil {
		t.Fatal(err)
	}
	landings.target["docs/product/lending-goals-now.md"] = string(goals)
	if c.role == "" {
		c.role = domain.RoleProductManager
	}
	tracker := &fakeTracker{items: map[string]beads.WorkItem{"yoyodyne-a1": {ID: "yoyodyne-a1", Title: "Lending", Status: "open", Notes: c.notes}}}
	options.Role, options.Agent, options.Tracker, options.Goals = c.role, string(c.role), tracker, recordedGoals(theGoal)
	options.Admission, options.DocumentLandings = automatic, landings
	if c.proposes {
		options.Admission = Admission{}
	}
	if c.role == domain.RoleProgramManager {
		options.Lane = testLane
		item := tracker.items["yoyodyne-a1"]
		item.Labels = []string{testLane}
		tracker.items["yoyodyne-a1"] = item
	}
	return openTestSession(t, options), tracker
}

func (c building) send(t *testing.T, action string) (TrackerOutcome, *fakeTracker, error) {
	t.Helper()
	session, tracker := c.open(t, action)
	reply, err := session.Send(context.Background(), "Go on.")
	if len(reply.Actions) == 0 {
		return TrackerOutcome{}, tracker, err
	}
	return reply.Actions[0], tracker, err
}

// unsettled is the Lead Product Manager's list over the documents of the session's
// checkout.
func unsettled(t *testing.T, session *Session, items ...beads.WorkItem) []readmodel.UnansweredBuild {
	t.Helper()
	set, err := session.options.Documents.(artifact.Store).Load()
	if err != nil {
		t.Fatal(err)
	}
	return readmodel.UnansweredBuilds(items, set.Artifacts, maystart.Scope{}, nil)
}

func TestACreationNamingAPlannedDocumentSaysWhetherItBuildsIt(t *testing.T) {
	t.Parallel()

	for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleDevelopmentManager, domain.RoleProgramManager} {
		with := building{role: role}
		outcome, tracker, err := with.send(t, createNaming(namesPlanned, ""))
		if err != nil || outcome.Applied || len(tracker.created) != 0 {
			t.Fatalf("%s: outcome %+v, error %v, want the creation refused back", role, outcome, err)
		}
		for _, want := range []string{`"Lending tools out" (docs/designs/lending-tools-out.md)`, `"Planned, not built yet"`, `add "builds":["lending-tools-out"]`, `add "builds":[]`} {
			if !strings.Contains(outcome.Failure, want) {
				t.Errorf("%s: refused with %q, want it to say %q", role, outcome.Failure, want)
			}
		}
		for further, line := range map[string]string{`"builds":["lending-tools-out"],`: buildsPlanned, `"builds":[],`: noneBuilt} {
			outcome, tracker, err := with.send(t, createNaming(namesPlanned, further))
			if err != nil || !outcome.Applied || len(tracker.created) != 1 {
				t.Fatalf("%s: with %s outcome %+v, error %v", role, further, outcome, err)
			}
			if notes := tracker.created[0].Notes; strings.Count(notes, "\n"+line) != 1 || !strings.Contains(notes, "Goal served: "+theGoal) {
				t.Errorf("%s: notes = %q, want the goal line and one %q", role, notes, line)
			}
		}
	}
}

// Naming a document that is built, one word that is also a document's
// identifier, or a document that has not landed, asks nothing.
func TestACreationNamingNothingStillToBeBuiltIsNotAsked(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		with        building
		description string
		asked       bool
	}{
		"an identifier of one word":   {building{}, "Keep lending tools for longer.", false},
		"that document by its file":   {building{}, "Build lending.md.", true},
		"a built document":            {building{}, "Correct returning-tools-late.", false},
		"a goals document":            {building{}, "Serve lending-goals-now.", false},
		"a document that has not yet": {building{unlanded: true}, namesPlanned, false},
	} {
		outcome, tracker, err := test.with.send(t, createNaming(test.description, ""))
		if err != nil || outcome.Applied == test.asked || (len(tracker.created) == 0) != test.asked {
			t.Errorf("%s: outcome %+v, error %v, want asked = %t", name, outcome, err, test.asked)
		}
	}
	session, _ := building{}.open(t)
	if list := unsettled(t, session, beads.WorkItem{ID: "yoyodyne-b1", Title: "Lending", Description: "Keep lending tools.", Status: "open"}); len(list) != 0 {
		t.Errorf("an identifier of one word listed %+v", list)
	}
}

func TestAProgramManagersCreationStillNamesNoPassage(t *testing.T) {
	t.Parallel()

	for _, action := range []string{
		createNaming(namesPlanned, `"builds":["lending-tools-out"],"passages":[`+lendingPassage+`],`),
		servesBuilding(`"builds":["lending-tools-out"]`),
	} {
		_, tracker, err := building{role: domain.RoleProgramManager}.send(t, action)
		if err == nil || len(tracker.created)+len(tracker.updates) != 0 {
			t.Errorf("%s was carried out for a program manager: %v", action, err)
		}
	}
}

// A creation put to the operator as a proposal is asked nothing, says its answer
// was not carried, and makes an item that is on the list.
func TestAProposalIsNeverHeldUpByTheDocumentItNames(t *testing.T) {
	t.Parallel()

	for further, says := range map[string]string{
		`"builds":["lending-tools-out"],`: `a proposal does not carry "builds" either, and the Lead Product Manager will be asked`,
		"":                                "put to the operator as proposal",
	} {
		session, tracker := building{role: domain.RoleProgramManager, proposes: true}.open(t, createNaming(namesPlanned, further))
		reply, err := session.Send(context.Background(), "Go on.")
		if err != nil || len(reply.Actions) != 1 || !reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Summary, says) {
			t.Fatalf("with %q: actions %+v, error %v, want %q", further, reply.Actions, err, says)
		}
		if further == "" && strings.Contains(reply.Actions[0].Summary, `"builds"`) {
			t.Errorf("a creation that gave no answer was told of one: %q", reply.Actions[0].Summary)
		}
		if _, err := session.Approve(context.Background(), reply.Proposals[0].ID); err != nil || len(tracker.created) != 1 {
			t.Fatalf("Approve() error = %v, created %+v", err, tracker.created)
		}
		made := tracker.created[0]
		if list := unsettled(t, session, beads.WorkItem{ID: "yoyodyne-1", Title: made.Title, Description: made.Description, Notes: made.Notes, Status: "open"}); len(list) != 1 {
			t.Errorf("the item the proposal made is not on the list: notes %q", made.Notes)
		}
	}
	// Where the text names no such document, nothing would ask, so the role is
	// told to say it.
	outcome, _, _ := building{role: domain.RoleProgramManager, proposes: true}.send(t, createNaming("Lend for a month.", `"builds":["lending-tools-out"],`))
	if !strings.Contains(outcome.Summary, "tell the Lead Product Manager which document it builds") {
		t.Errorf("summary = %q", outcome.Summary)
	}
}

// Changing a description to name a planned document is not refused, and puts the
// item on the list.
func TestADescriptionChangedToNameAPlannedDocumentIsNotRefused(t *testing.T) {
	t.Parallel()

	session, tracker := building{}.open(t, `{"action":"update","id":"yoyodyne-a1","description":"`+namesPlanned+`","reason":"it grew"}`)
	reply, err := session.Send(context.Background(), "Go on.")
	if err != nil || len(reply.Actions) != 1 || !reply.Actions[0].Applied || len(tracker.updates) != 1 {
		t.Fatalf("actions %+v, error %v", reply.Actions, err)
	}
	if list := unsettled(t, session, beads.WorkItem{ID: "yoyodyne-a1", Title: "Lending", Description: tracker.updates[0].change.Description, Status: "open"}); len(list) != 1 {
		t.Errorf("list = %+v, want the item whose description changed", list)
	}
}

func TestServesRecordsWhichDocumentsAnItemBuilds(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		notes, lists string
		adds, says   string
	}{
		"a document and no passage": {"", `"builds":["lending-tools-out"]`, buildsPlanned, "recorded that yoyodyne-a1 builds lending-tools-out at revision 0"},
		"no document":               {"", `"builds":[]`, noneBuilt, "recorded that yoyodyne-a1 builds no document"},
		"one ended":                 {buildsPlanned, `"builds_ended":["lending-tools-out"]`, "No longer builds document: lending-tools-out", "recorded that yoyodyne-a1 no longer builds lending-tools-out"},
		"one ended and named again": {buildsPlanned + "\nNo longer builds document: lending-tools-out", `"builds":["lending-tools-out"]`, buildsPlanned, "recorded that yoyodyne-a1 builds lending-tools-out at revision 0"},
		"one ended, another named": {buildsPlanned, `"builds":["lending"],"builds_ended":["lending-tools-out"]`,
			"Builds document: lending at revision 0\nNo longer builds document: lending-tools-out", "recorded that yoyodyne-a1 builds lending at revision 0, and no longer builds lending-tools-out"},
	} {
		outcome, tracker, err := building{notes: test.notes}.send(t, servesBuilding(test.lists))
		if err != nil || !outcome.Applied || len(tracker.updates) != 1 || outcome.Summary != test.says {
			t.Errorf("%s: outcome %+v, updates %+v, error %v", name, outcome, tracker.updates, err)
			continue
		}
		if added := tracker.updates[0].change.AppendNotes; !strings.HasSuffix(added, "Reason: it builds this\n\n"+test.adds) {
			t.Errorf("%s: added %q, want it to end with %q", name, added, test.adds)
		}
	}
	for notes, lists := range map[string]string{buildsPlanned: `"builds":["lending-tools-out"]`, noneBuilt: `"builds":[]`} {
		outcome, tracker, err := building{notes: notes}.send(t, servesBuilding(lists))
		if err != nil || !outcome.Applied || len(tracker.updates) != 0 || !strings.Contains(outcome.Summary, "already says it builds") {
			t.Errorf("%s repeated: outcome %+v, updates %+v, error %v", lists, outcome, tracker.updates, err)
		}
	}
}

func TestAnAnswerThatCannotBeRecordedIsRefused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ notes, action, says string }{
		"empty on an item that builds one": {buildsPlanned, servesBuilding(`"builds":[]`), "yoyodyne-a1 says it builds lending-tools-out at revision 0"},
		"ending one it does not build":     {"", servesBuilding(`"builds_ended":["lending-tools-out"]`), "yoyodyne-a1 does not say it builds lending-tools-out now"},
		"an unknown document":              {"", servesBuilding(`"builds":["borrowing"]`), `there is no document "borrowing"`},
		"a kind nothing builds":            {"", servesBuilding(`"builds":["lending-goals-now"]`), "is a goals document, which nothing builds"},
		"four":                             {"", servesBuilding(`"builds":["a","b","c","d"]`), "builds names 4 documents, limit is 3"},
		"twice":                            {"", servesBuilding(`"builds":["lending","lending"]`), "builds names lending twice"},
		"in both":                          {buildsPlanned, servesBuilding(`"builds":["lending-tools-out"],"builds_ended":["lending-tools-out"]`), `is in both "builds" and "builds_ended"`},
		"an unknown one on a creation":     {"", createNaming(namesPlanned, `"builds":["borrowing"],`), `there is no document "borrowing"`},
		"ended on a creation":              {"", createNaming(namesPlanned, `"builds_ended":["lending"],`), "builds_ended"},
		"no list":                          {"", `{"action":"serves","id":"yoyodyne-a1","reason":"it builds this"}`, `serves requires "passages"`},
	} {
		outcome, tracker, err := building{notes: test.notes}.send(t, test.action)
		if err != nil || outcome.Applied || len(tracker.created)+len(tracker.updates) != 0 || !strings.Contains(outcome.Failure, test.says) {
			t.Errorf("%s: outcome %+v, error %v, want refused saying %q", name, outcome, err, test.says)
		}
	}
}

func TestTextHoldingALineAboutWhatAnItemBuildsIsRefused(t *testing.T) {
	t.Parallel()

	for _, line := range []string{buildsPlanned, "No longer builds document: lending", noneBuilt, "Counts as an epic", "Does not count as an epic"} {
		outcome, tracker, _ := building{}.send(t, `{"action":"update","id":"yoyodyne-a1","note":"Seen.\n`+line+`","reason":"linking it"}`)
		if outcome.Applied || len(tracker.updates) != 0 || !strings.Contains(outcome.Failure, "only the harness writes") {
			t.Errorf("a note holding %q was taken: %+v", line, outcome)
		}
		proposal := Proposal{Title: "t", Description: "d", Rationale: "Why.\n" + line, Goal: theGoal, Kind: domain.WorkItemKindFeature}
		if err := proposal.Validate(); err == nil || !strings.Contains(err.Error(), "only the harness writes") {
			t.Errorf("a proposal's rationale holding %q: %v", line, err)
		}
		text := "Seen.\n" + line
		for field, write := range map[string]artifact.Write{
			"title":       {Title: text},
			"reason":      {Reason: text},
			"body":        {Body: text},
			"hold.reason": {Hold: &artifact.SendingHold{UntilClosed: "yoyodyne-b2", Reason: text}},
		} {
			write.ID, write.Answers = "lending", []string{"yoyodyne-a1"}
			if err := refuseWrittenLines([]artifact.Write{write}); err == nil || !strings.Contains(err.Error(), "the "+field+" of document lending") {
				t.Errorf("a document answering an item, with %q in its %s: %v", line, field, err)
			}
			if write.Answers = nil; refuseWrittenLines([]artifact.Write{write}) != nil {
				t.Errorf("a document that goes into no item's notes was refused over %q in its %s", line, field)
			}
		}
	}
}

// A waiting revision that answered nothing was free to hold such a line. A settle
// that joins it and names an item would carry the line into that item's notes.
func TestASettleDoesNotCarryAWrittenLineIntoAnItemsNotes(t *testing.T) {
	t.Parallel()

	session := settlingSession(t)
	revise := rewording(artifact.OutcomeWordingOnly, "")
	revise.Reason = "Clearer.\n" + noneBuilt + "\nThat is all."
	writeJoined(t, session, revise)
	settle := settling(artifact.OutcomeDeclined, "not wanted")
	settle.Answers = []string{"yoyodyne-a1"}
	if err := session.refuseWrites(t.Context(), []artifact.Write{settle}); err == nil || !strings.Contains(err.Error(), "only the harness writes") {
		t.Fatalf("the joined settle was not refused for the line: %v", err)
	}
}

func TestAnItemSaysWhetherItCountsAsAnEpic(t *testing.T) {
	t.Parallel()

	const isOne, isNot = "Counts as an epic", "Does not count as an epic"
	for name, test := range map[string]struct{ notes, lists, adds, says string }{
		"alone":           {"", `"epic":true`, isOne, "recorded that yoyodyne-a1 counts as an epic"},
		"a heading":       {"", `"epic":false`, isNot, "recorded that yoyodyne-a1 does not count as an epic"},
		"changed":         {isOne, `"epic":false`, isNot, "recorded that yoyodyne-a1 does not count as an epic"},
		"with a document": {"", `"builds":[],"epic":true`, noneBuilt + "\n\n" + isOne, "recorded that yoyodyne-a1 builds no document, and counts as an epic"},
		"said already":    {isNot + "\n" + isOne, `"epic":true`, "", "yoyodyne-a1 already says it counts as an epic, so nothing was added"},
	} {
		for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleDevelopmentManager} {
			outcome, tracker, err := building{role: role, notes: test.notes}.send(t, servesBuilding(test.lists))
			if err != nil || !outcome.Applied || outcome.Summary != test.says || (len(tracker.updates) == 1) != (test.adds != "") {
				t.Errorf("%s, %s: outcome %+v, updates %+v, error %v", role, name, outcome, tracker.updates, err)
			} else if test.adds != "" && !strings.HasSuffix(tracker.updates[0].change.AppendNotes, "\n\n"+test.adds) {
				t.Errorf("%s, %s: added %q", role, name, tracker.updates[0].change.AppendNotes)
			}
		}
	}
	create := createNaming("Lend for a month.", `"epic":true,`)
	if outcome, tracker, err := (building{}).send(t, create); err != nil || !outcome.Applied || !strings.Contains(tracker.created[0].Notes, "\n"+isOne) {
		t.Errorf("a creation with the answer: %+v, error %v", outcome, err)
	}
	for _, proposes := range []bool{false, true} {
		outcome, tracker, err := building{role: domain.RoleProgramManager, proposes: proposes}.send(t, create)
		if err != nil || outcome.Applied || len(tracker.created) != 0 || !strings.Contains(outcome.Failure, "for the Lead Product Manager or the development manager to say") {
			t.Errorf("a program manager's creation with the answer: %+v, error %v", outcome, err)
		}
	}
}

// Work retired through the real action is no piece of an epic. Work closed as
// done, or as delivered by another item, has landed.
func TestARetiredItemIsLeftOutOfAnEpicsCount(t *testing.T) {
	t.Parallel()

	session, tracker := building{}.open(t, `{"action":"retire","id":"yoyodyne-a1","reason":"the design moved it"}`, `{"action":"close","id":"yoyodyne-a2","reason":"it landed"}`)
	tracker.items["yoyodyne-a2"] = beads.WorkItem{ID: "yoyodyne-a2", Title: "Lending", Status: "open"}
	if _, err := session.Send(context.Background(), "Go on."); err != nil || len(tracker.closed) != 2 {
		t.Fatalf("closed %+v, error %v", tracker.closed, err)
	}
	items := []beads.WorkItem{{ID: "yoyodyne-a", Title: "Lending", Status: "open", Notes: "Counts as an epic"},
		{ID: "yoyodyne-a3", Parent: "yoyodyne-a", Status: "closed", CloseReason: "Closed as delivered by yoyodyne-b2"},
		{ID: "yoyodyne-a4", Parent: "yoyodyne-a", Status: "open", Notes: "Builds document: lending at revision 1"}}
	for _, closed := range tracker.closed {
		items = append(items, beads.WorkItem{ID: closed[0], Parent: "yoyodyne-a", Status: "closed", CloseReason: closed[1]})
	}
	var standing readmodel.Standing
	standing.NameDocumentWork(items, nil, nil, nil)
	if epics := standing.WorkOn("lending").Epics; len(epics) != 1 || epics[0].Landed != "2 of 3 pieces landed" {
		t.Errorf("epics = %+v, want two landed of three, the retired one left out", epics)
	}
}
