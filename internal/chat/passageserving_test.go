package chat

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	lendingPassage = `{"document":"lending","passage":"p0.1"}`
	lendingLine    = "Serves passage: lending p0.1 at revision 1"
)

func createServing(passages ...string) string {
	return `{"action":"create","kind":"feature","title":"Lend for longer","description":"Lend tools for a fortnight.","goal":"` + theGoal +
		`","parent":"yoyodyne-a1","passages":[` + strings.Join(passages, ",") + `],"reason":"the design says so"}`
}

func servesAction(passages ...string) string {
	return `{"action":"serves","id":"yoyodyne-a1","passages":[` + strings.Join(passages, ",") + `],"reason":"it builds this"}`
}

// serving is a conversation over a target branch holding the lending design at
// revision 1, and a tracker holding yoyodyne-a1.
type serving struct {
	role    domain.AgentRole
	notes   string
	log     Amendments
	waiting *runstate.PendingWrite
	own     *writeRecord
}

func (c serving) send(t *testing.T, action string) (TrackerOutcome, *fakeTracker, error) {
	t.Helper()
	options, repository := documentOptions(t, &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Recording it.", action)},
		{SessionID: "session-1", FinalText: "Recorded."},
	}})
	openEdit(t, options.Documents.(artifact.Store))
	content, err := os.ReadFile(filepath.Join(repository, "docs/designs/lending.md"))
	if err != nil {
		t.Fatal(err)
	}
	if c.role == "" {
		c.role = domain.RoleProductManager
	}
	tracker := &fakeTracker{items: map[string]beads.WorkItem{"yoyodyne-a1": {ID: "yoyodyne-a1", Title: "Lending", Status: "open", Notes: c.notes}}}
	options.Role, options.Agent, options.Tracker, options.Goals = c.role, string(c.role), tracker, recordedGoals(theGoal)
	options.DocumentLandings = &fakeLandings{commit: landedCommit, target: map[string]string{"docs/designs/lending.md": string(content)}}
	if c.log != nil {
		options.Amendments = c.log
	}
	if c.waiting != nil {
		id, err := runstate.NewConversationID()
		if err != nil {
			t.Fatal(err)
		}
		openTestSession(t, options)
		other, err := options.Store.Load(runstate.ConversationIdentity{Agent: options.Agent, Role: options.Role})
		if err != nil {
			t.Fatal(err)
		}
		other.ConversationID, other.Agent, other.Role = id, "architect", domain.RoleArchitect
		other.PendingWrites = []runstate.PendingWrite{*c.waiting}
		if err := options.Store.Save(other); err != nil {
			t.Fatal(err)
		}
	}
	session := openTestSession(t, options)
	if c.own != nil {
		record := *c.own
		record.pending.ConversationID = session.state.ConversationID
		if record.pending.Publication != nil {
			record.pending.Publication.ConversationID = session.state.ConversationID
		}
		session.writes = append(session.writes, &record)
	}
	reply, err := session.Send(context.Background(), "Go on.")
	if len(reply.Actions) == 0 {
		return TrackerOutcome{}, tracker, err
	}
	return reply.Actions[0], tracker, err
}

func TestACreationRecordsThePassagesItsWorkServes(t *testing.T) {
	t.Parallel()

	for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleDevelopmentManager} {
		outcome, tracker, err := serving{role: role}.send(t, createServing(lendingPassage))
		if err != nil || !outcome.Applied || len(tracker.created) != 1 {
			t.Fatalf("%s: outcome %+v, error %v", role, outcome, err)
		}
		notes := tracker.created[0].Notes
		if strings.Count(notes, "\n"+lendingLine) != 1 || !strings.Contains(notes, "Goal served: "+theGoal) {
			t.Errorf("%s: notes = %q, want the goal line and one %q", role, notes, lendingLine)
		}
	}
}

func TestAPassageThatCannotBeLinkedIsRefused(t *testing.T) {
	t.Parallel()

	var eleven []string
	for number := range 11 {
		eleven = append(eleven, fmt.Sprintf(`{"document":"lending","passage":"p0.%d"}`, number+1))
	}
	for name, test := range map[string]struct {
		passages []string
		says     string
	}{
		"unknown document": {[]string{lendingPassage, `{"document":"borrowing","passage":"p0.1"}`}, `there is no document "borrowing"`},
		"unknown passage":  {[]string{`{"document":"lending","passage":"p9.9"}`}, `lending has no agreed passage "p9.9"`},
		"eleven":           {eleven, "passages names 11 passages, limit is 10"},
		"twice":            {[]string{lendingPassage, lendingPassage}, "names p0.1 of lending twice"},
		"no document":      {[]string{`{"passage":"p0.1"}`}, `passages[0] requires "document"`},
		"no passage":       {[]string{`{"document":"lending"}`}, `passages[0] requires "passage"`},
	} {
		for _, action := range []string{createServing(test.passages...), servesAction(test.passages...)} {
			outcome, tracker, err := serving{}.send(t, action)
			if err != nil || outcome.Applied || len(tracker.created)+len(tracker.updates) != 0 || !strings.Contains(outcome.Failure, test.says) {
				t.Errorf("%s: outcome %+v, error %v, want refused saying %q", name, outcome, err, test.says)
			}
		}
	}
	// A line written as text would be a link nothing checked.
	outcome, tracker, _ := serving{}.send(t, `{"action":"update","id":"yoyodyne-a1","note":"Serves passage: lending p9.9 at revision 1","reason":"linking it"}`)
	if outcome.Applied || len(tracker.updates) != 0 {
		t.Errorf("a passage line written in a note was taken: %+v", outcome)
	}
}

func TestServesAddsTheLineAndChangesNothingElse(t *testing.T) {
	t.Parallel()

	for name, notes := range map[string]string{
		"an item naming no passage":              "Goal served: " + theGoal,
		"an item naming it at an older revision": "Serves passage: lending p0.1 at revision 0",
	} {
		outcome, tracker, err := serving{notes: notes}.send(t, servesAction(lendingPassage))
		if err != nil || !outcome.Applied || len(tracker.updates) != 1 {
			t.Fatalf("%s: outcome %+v, updates %+v, error %v", name, outcome, tracker.updates, err)
		}
		change := tracker.updates[0].change
		if strings.Count(change.AppendNotes, lendingLine) != 1 {
			t.Errorf("%s: added %q", name, change.AppendNotes)
		}
		change.AppendNotes = ""
		if fmt.Sprintf("%+v", change) != fmt.Sprintf("%+v", beads.WorkItemChange{}) {
			t.Errorf("%s: changed more than the notes: %+v", name, change)
		}
	}

	outcome, tracker, err := serving{notes: lendingLine}.send(t, servesAction(lendingPassage))
	if err != nil || !outcome.Applied || len(tracker.updates) != 0 || !strings.Contains(outcome.Summary, "already says it serves p0.1 of lending at revision 1") {
		t.Errorf("repeated at one revision: outcome %+v, updates %+v, error %v", outcome, tracker.updates, err)
	}
	if outcome, _, _ := (serving{}).send(t, servesAction()); outcome.Applied {
		t.Errorf("serves naming no passage was carried out: %+v", outcome)
	}
}

func TestOnlyTheTwoRolesThatDecomposeNameAPassage(t *testing.T) {
	t.Parallel()

	for _, role := range domain.Roles() {
		authority, speaks := AuthorityFor(role)
		if !speaks {
			continue
		}
		allowed := role == domain.RoleProductManager || role == domain.RoleDevelopmentManager
		if authority.MayAct(actionServes) != allowed {
			t.Errorf("%s may ask for serves = %t, want %t", role, !allowed, allowed)
		}
		create := TrackerAction{Action: actionCreate, Passages: []ServedPassage{{Document: "lending", Passage: "p0.1"}}}
		var refused *AuthorityError
		if errors.As(refusePassages(authority, create), &refused) == allowed {
			t.Errorf("%s naming a passage on a creation: refused = %v", role, refused)
		}
	}
	for _, action := range []string{createServing(lendingPassage), servesAction(lendingPassage)} {
		_, tracker, err := serving{role: domain.RoleArchitect}.send(t, action)
		var refused *AuthorityError
		if !errors.As(err, &refused) || len(tracker.created)+len(tracker.updates) != 0 {
			t.Errorf("the architect asked for %s: error %v", action, err)
		}
	}
}

// asking is an account of a change to one passage that puts a question to the
// owner.
func asking(passage string) *artifact.Impact {
	return &artifact.Impact{Passages: []artifact.PassageImpact{{Passage: passage}},
		Question: &artifact.ImpactQuestion{Asks: "May tools be lent for a month?", Reason: artifact.ImpactGoalsAdmit}}
}

func TestAPassageWhoseChangeWaitsOnTheOwnerIsNotNamed(t *testing.T) {
	t.Parallel()

	waiting := func(impact *artifact.Impact) *runstate.PendingWrite {
		return &runstate.PendingWrite{ID: "document-3.1", Artifact: "lending", Action: "revise", Body: settlingBody, Reason: "longer", Impact: impact, WrittenAt: fixedClock{}.Now()}
	}
	proposed := func(passage string, decider amendment.Decider) *fakeAmendmentLog {
		proposal := testDesignProposal("amendment-0123456789abcdef")
		proposal.Artifact, proposal.Impact = "lending", asking(passage)
		records := []amendment.Record{{Proposal: &proposal}}
		if decider != "" {
			records = append(records, amendment.Record{Decision: &amendment.Decision{ProposalID: proposal.ID, Verdict: amendment.VerdictApproved, Decider: decider}})
		}
		return &fakeAmendmentLog{records: records}
	}
	address := "decision/1"
	unconfirmed := &writeRecord{pending: PendingWrite{ID: "document-1.1", Turn: 1, Write: rewording(artifact.OutcomeWordingOnly, "")}}
	unconfirmed.pending.Write.Impact = asking("p0.1")
	confirmed := confirmedRecord(t, "lending", "document-1.1", settlingBody, "")
	confirmed.pending.Write.Impact = asking("p0.1")
	for name, test := range map[string]struct {
		with    serving
		refused bool
	}{
		"a waiting revision asking":                {serving{waiting: waiting(asking("p0.1"))}, true},
		"this conversation's own revision asking":  {serving{own: unconfirmed}, true},
		"a proposed change asking":                 {serving{log: proposed("p0.1", "")}, true},
		"a change its owner approved, still asked": {serving{log: proposed("p0.1", amendment.DeciderOwner)}, true},
		"a change the operator approved":           {serving{log: proposed("p0.1", amendment.DeciderOperator)}, false},
		"a waiting revision asking nothing":        {serving{waiting: waiting(&artifact.Impact{Passages: []artifact.PassageImpact{{Passage: "p0.1"}}})}, false},
		"a revision the operator confirmed":        {serving{own: confirmed}, false},
		"a question about another passage":         {serving{waiting: waiting(asking("p0.2"))}, false},
		"a revision adding one at " + address:      {serving{waiting: waiting(asking(address))}, false},
	} {
		for _, action := range []string{createServing(lendingPassage), servesAction(lendingPassage)} {
			outcome, tracker, err := test.with.send(t, action)
			if err != nil || outcome.Applied == test.refused || (len(tracker.created)+len(tracker.updates) == 0) != test.refused {
				t.Errorf("%s: outcome %+v, error %v, want refused = %t", name, outcome, err, test.refused)
				continue
			}
			if !test.refused {
				continue
			}
			for _, want := range []string{`the passage of "Lending" that begins "Tools are lent for a fortnight`, `"May tools be lent for a month?"`, "once the owner has answered"} {
				if !strings.Contains(outcome.Failure, want) {
					t.Errorf("%s: refused with %q, want it to say %q", name, outcome.Failure, want)
				}
			}
		}
	}
	if changes(asking("p0.1"), "p0.2", address) || !changes(asking(address), "p0.1", address) {
		t.Error("a proposal's passage is matched by its identity or its address and nothing else")
	}

	// Work naming only the goal is never held up by the question.
	goalOnly := strings.Replace(createServing(), `"passages":[],`, "", 1)
	outcome, tracker, err := serving{waiting: waiting(asking("p0.1"))}.send(t, goalOnly)
	if err != nil || !outcome.Applied || len(tracker.created) != 1 {
		t.Errorf("work naming only its goal: outcome %+v, error %v", outcome, err)
	}
}

func endsAction(passages, ended string) string {
	return `{"action":"serves","id":"yoyodyne-a1","passages":[` + passages + `],"ended":[` + ended + `],"reason":"the work goes on without it"}`
}

// An ending is checked against the item's own lines: the document has no p9.9,
// and a question waiting on p0.1 holds back only a new link.
func TestServesRecordsThatAnItemNoLongerServesAPassage(t *testing.T) {
	t.Parallel()

	const gone, goneLine = `{"document":"lending","passage":"p9.9"}`, "Serves passage: lending p9.9 at revision 0"
	question := &runstate.PendingWrite{ID: "document-3.1", Artifact: "lending", Action: "revise", Body: settlingBody, Reason: "longer", Impact: asking("p0.1"), WrittenAt: fixedClock{}.Now()}
	for name, test := range map[string]struct {
		with   serving
		action string
		adds   string
		says   string
	}{
		"a passage the document no longer has": {serving{notes: goneLine}, endsAction("", gone),
			"No longer serves passage: lending p9.9", "recorded that yoyodyne-a1 no longer serves p9.9 of lending"},
		"a passage a question waits on": {serving{notes: lendingLine, waiting: question}, endsAction("", lendingPassage),
			"No longer serves passage: lending p0.1", "recorded that yoyodyne-a1 no longer serves p0.1 of lending"},
		"one named and another ended": {serving{role: domain.RoleDevelopmentManager, notes: goneLine}, endsAction(lendingPassage, gone),
			lendingLine + "\nNo longer serves passage: lending p9.9", "recorded that yoyodyne-a1 serves p0.1 of lending at revision 1, and no longer serves p9.9 of lending"},
		"one named already and another ended": {serving{notes: lendingLine + "\n" + goneLine}, endsAction(lendingPassage, gone),
			"No longer serves passage: lending p9.9", "recorded that yoyodyne-a1 no longer serves p9.9 of lending"},
	} {
		outcome, tracker, err := test.with.send(t, test.action)
		if err != nil || !outcome.Applied || len(tracker.updates) != 1 || outcome.Summary != test.says {
			t.Errorf("%s: outcome %+v, updates %+v, error %v", name, outcome, tracker.updates, err)
			continue
		}
		change := tracker.updates[0].change
		if !strings.HasSuffix(change.AppendNotes, "Reason: the work goes on without it\n\n"+test.adds) {
			t.Errorf("%s: added %q, want the reason and then %q", name, change.AppendNotes, test.adds)
		}
		change.AppendNotes = ""
		if fmt.Sprintf("%+v", change) != fmt.Sprintf("%+v", beads.WorkItemChange{}) {
			t.Errorf("%s: changed more than the notes: %+v", name, change)
		}
	}
}

func TestAnEndingThatCannotBeRecordedIsRefused(t *testing.T) {
	t.Parallel()

	other := `{"document":"lending","passage":"p0.2"}`
	var eleven []string
	for number := range 11 {
		eleven = append(eleven, fmt.Sprintf(`{"document":"lending","passage":"p0.%d"}`, number+1))
	}
	for name, test := range map[string]struct{ notes, action, says string }{
		"one the item does not serve":  {lendingLine, endsAction("", lendingPassage+","+other), "yoyodyne-a1 does not say it serves p0.2 of lending now"},
		"one ended already":            {lendingLine + "\nNo longer serves passage: lending p0.1", endsAction("", lendingPassage), "yoyodyne-a1 does not say it serves p0.1 of lending now"},
		"one refused beside one named": {"", endsAction(lendingPassage, other), "yoyodyne-a1 does not say it serves p0.2 of lending now"},
		"the same passage in both":     {lendingLine, endsAction(lendingPassage, lendingPassage), `p0.1 of lending is in both "passages" and "ended"`},
		"one twice":                    {lendingLine, endsAction("", lendingPassage+","+lendingPassage), "ended names p0.1 of lending twice"},
		"eleven":                       {lendingLine, endsAction("", strings.Join(eleven, ",")), "ended names 11 passages, limit is 10"},
		"no passage":                   {lendingLine, endsAction("", `{"document":"lending"}`), `ended[0] requires "passage"`},
		"neither list":                 {lendingLine, endsAction("", ""), `serves requires "passages"`},
		"no reason":                    {lendingLine, strings.Replace(endsAction("", lendingPassage), "the work goes on without it", "", 1), "reason"},
		"on a creation":                {"", strings.Replace(createServing(lendingPassage), `"passages"`, `"ended"`, 1), "ended"},
		"written in a note": {lendingLine, `{"action":"update","id":"yoyodyne-a1","note":"No longer serves passage: lending p0.1","reason":"ending it"}`,
			`a line opening "Serves passage:" or "No longer serves passage:"`},
		"written after the line it ends": {"", `{"action":"update","id":"yoyodyne-a1","note":"Serves passage: lending p0.1 at revision 1\nNo longer serves passage: lending p0.1","reason":"ending it"}`,
			"which only the harness writes"},
		"written in a reason": {lendingLine, `{"action":"update","id":"yoyodyne-a1","note":"done","reason":"it is so\nNo longer serves passage: lending p0.1"}`, "which only the harness writes"},
	} {
		outcome, tracker, err := serving{notes: test.notes}.send(t, test.action)
		if err != nil || outcome.Applied || len(tracker.created)+len(tracker.updates) != 0 || !strings.Contains(outcome.Failure, test.says) {
			t.Errorf("%s: outcome %+v, error %v, want refused saying %q", name, outcome, err, test.says)
		}
	}
}
