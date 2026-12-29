package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const settlingBody = "# Lending\n\n## Decision\n\nTools are lent for a fortnight.\n"

// openEdit stores a design whose agreed passage p0.1 was edited in revision 1,
// an hour before the fixed clock, and left open.
func openEdit(t *testing.T, store artifact.Store) {
	t.Helper()
	at := fixedClock{}.Now().Add(-time.Hour)
	if _, err := store.Create(domain.RoleArchitect, artifact.Draft{ID: "lending", Kind: artifact.KindDesign, Title: "Lending", Directory: "docs/designs", Body: "# Lending\n\n## Decision\n\nTools are lent for a week.\n", Reason: "first"}, at); err != nil {
		t.Fatal(err)
	}
	body := settlingBody
	if _, err := store.Amend(domain.RoleArchitect, "lending", artifact.Amendment{Body: &body, Reason: "a week is too short",
		Outcomes: []artifact.PassageOutcome{{Passage: "p0.1", Outcome: artifact.OutcomeOpen, Names: "development-manager"}}}, at); err != nil {
		t.Fatal(err)
	}
}

// settlingSession is an architect's conversation over that design, with a
// tracker holding one item older than the open edit, one newer than it, and one
// admitted in the second the edit was made.
func settlingSession(t *testing.T) *Session {
	t.Helper()
	session, _ := standingSession(t, nil)
	session.state.Role = domain.RoleArchitect
	openEdit(t, session.options.Documents.(artifact.Store))
	now := fixedClock{}.Now()
	session.options.Tracker = &fakeTracker{items: map[string]beads.WorkItem{
		"yoyodyne-old1": {ID: "yoyodyne-old1", CreatedAt: now.Add(-2 * time.Hour)},
		"yoyodyne-new1": {ID: "yoyodyne-new1", CreatedAt: now.Add(-time.Minute)},
		"yoyodyne-now1": {ID: "yoyodyne-now1", CreatedAt: now.Add(-time.Hour).Truncate(time.Second)},
	}}
	return session
}

func settling(outcome artifact.Outcome, names string) artifact.Write {
	return artifact.Write{Action: artifact.WriteSettle, ID: "lending", Reason: "decided since",
		Settle: []artifact.SettledEdit{{Revision: 1, Passage: "p0.1", Outcome: outcome, Names: names}}}
}

func rewording(outcome artifact.Outcome, names string) artifact.Write {
	return artifact.Write{Action: artifact.WriteRevise, ID: "lending", Body: strings.Replace(settlingBody, "a fortnight", "ten days", 1), Reason: "reworded",
		Outcomes: []artifact.PassageOutcome{{Passage: "p0.1", Outcome: outcome, Names: names}},
		Impact:   &artifact.Impact{Passages: []artifact.PassageImpact{{Passage: "p0.1"}}}}
}

// A work item an outcome names must be one the tracker holds, and new work must
// not be older than the edit it is given for.
func TestAnOutcomeNamingWorkTheTrackerDoesNotBearOutIsRefused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		write artifact.Write
		says  string
	}{
		"existing work the tracker does not hold":     {rewording(artifact.OutcomeExistingWork, "yoyodyne-none"), "outcomes for p0.1 names work item yoyodyne-none, which could not be read"},
		"new work the tracker does not hold":          {settling(artifact.OutcomeNewWork, "yoyodyne-none"), "settle for p0.1 in revision 1 names work item yoyodyne-none"},
		"new work older than this edit":               {rewording(artifact.OutcomeNewWork, "yoyodyne-new1"), "before the edit was made"},
		"new work older than the open edit":           {settling(artifact.OutcomeNewWork, "yoyodyne-old1"), "before the edit was made"},
		"existing work the tracker holds":             {rewording(artifact.OutcomeExistingWork, "yoyodyne-old1"), ""},
		"new work admitted since the open edit":       {settling(artifact.OutcomeNewWork, "yoyodyne-new1"), ""},
		"new work admitted in the open edit's second": {settling(artifact.OutcomeNewWork, "yoyodyne-now1"), ""},
	} {
		err := settlingSession(t).refuseWrites(context.Background(), []artifact.Write{test.write})
		if test.says == "" && err != nil || test.says != "" && (err == nil || !strings.Contains(err.Error(), test.says)) {
			t.Errorf("%s: refuseWrites() = %v, want %q", name, err, test.says)
		}
	}
}

// An outcome and the item it names are the two records of one link, so an item
// saying it serves other passages of the document is handed back, by name.
func TestAnOutcomeNamingWorkThatServesOtherPassagesIsRefused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		notes   string
		refused bool
	}{
		"other passages of the document":    {"Serves passage: lending p0.7 at revision 1", true},
		"this passage among others":         {"Serves passage: lending p0.1 at revision 0\nServes passage: lending p0.7 at revision 1", false},
		"this passage ended, others served": {"Serves passage: lending p0.1 at revision 1\nServes passage: lending p0.7 at revision 1\nNo longer serves passage: lending p0.1", true},
		"its only passage of it ended":      {"Serves passage: lending p0.7 at revision 1\nNo longer serves passage: lending p0.7", false},
		"no passage":                        {"Goal served: Lend tools.", false},
		"passages of another document only": {"Serves passage: borrowing p0.7 at revision 1", false},
	} {
		session := settlingSession(t)
		set, err := session.options.Documents.(artifact.Store).Load()
		if err != nil {
			t.Fatal(err)
		}
		document, _ := set.Find("lending")
		byAddress := rewording(artifact.OutcomeExistingWork, "yoyodyne-new1")
		byAddress.Outcomes[0].Passage = document.Passages[0].At
		for _, write := range []artifact.Write{settling(artifact.OutcomeNewWork, "yoyodyne-new1"), rewording(artifact.OutcomeExistingWork, "yoyodyne-new1"), byAddress} {
			items := session.options.Tracker.(*fakeTracker).items
			item := items["yoyodyne-new1"]
			item.Notes = test.notes
			items["yoyodyne-new1"] = item
			err := session.refuseWrites(context.Background(), []artifact.Write{write})
			if (err != nil) != test.refused || test.refused && !strings.Contains(err.Error(), "names yoyodyne-new1, and that item says it serves p0.7 of lending") {
				t.Errorf("%s: %s refuseWrites() = %v, want refused = %t", name, write.Action, err, test.refused)
			}
		}
	}
}

// A document refused for its outcomes goes back to its writer in the same
// message, naming the passage and what to write.
func TestADocumentMissingAnOutcomeIsHandedBackToItsWriter(t *testing.T) {
	t.Parallel()

	session, provider := unnamedMarkSession(t, strings.Replace(reviseGoalsReply("fundamental", "reworded"), `,"outcomes":[{"passage":"p0.1","outcome":"wording-only"}]`, "", 1))
	reply, err := session.Send(context.Background(), "Reword the goals.")
	if err != nil {
		t.Fatal(err)
	}
	if len(reply.DocumentRefusals) != 1 || len(session.Writes()) != 0 || !strings.Contains(provider.requests[len(provider.requests)-1].Prompt, "outcomes has no entry for these agreed passages this revision changed: p0.1, reworded") {
		t.Fatalf("the writer was not told which passage has no entry: %q", reply.DocumentRefusals)
	}
}

// A settle written while a revision of the same document waits is joined to it,
// and a revision that replaces a waiting settle carries what it settled, so
// neither loses what the other said.
func TestASettleAndAWaitingRevisionAreJoined(t *testing.T) {
	t.Parallel()

	settle, revise := settling(artifact.OutcomeDeclined, "not wanted"), rewording(artifact.OutcomeWordingOnly, "")
	for name, order := range map[string][]artifact.Write{
		"the settle second": {revise, settle},
		"the settle first":  {settle, revise},
	} {
		session := settlingSession(t)
		var told string
		for _, write := range order {
			told = writeJoined(t, session, write)
		}
		waiting := session.Writes()
		if len(waiting) != 1 {
			t.Fatalf("%s: %d revisions wait, want 1", name, len(waiting))
		}
		joined := waiting[0].Write
		if joined.Action != artifact.WriteRevise || joined.Body != revise.Body || len(joined.Outcomes) != 1 || len(joined.Settle) != 1 || joined.Settle[0] != settle.Settle[0] {
			t.Errorf("%s: joined as %+v", name, joined)
		}
		if !strings.Contains(told, "both land as one revision") && !strings.Contains(told, "this revision carries them") {
			t.Errorf("%s: the role was not told: %q", name, told)
		}
	}
}

// writeJoined checks and records one write as Send does, over one slice, so
// what the check joins is what is recorded.
func writeJoined(t *testing.T, session *Session, write artifact.Write) string {
	t.Helper()
	writes := []artifact.Write{write}
	if err := session.refuseWrites(context.Background(), writes); err != nil {
		t.Fatalf("the write of %s was refused: %v", write.ID, err)
	}
	if _, err := session.recordWritesWithoutToolAudit(writes); err != nil {
		t.Fatal(err)
	}
	return session.state.PendingTrackerResults
}

// A revision that waits with an edit left open keeps the time that edit was
// made when a settle joins it, and when the conversation is read back, so work
// admitted for the edit before the settle was written is newer than it.
func TestAJoinedRevisionKeepsWhenItsEditsWereMade(t *testing.T) {
	t.Parallel()

	session := settlingSession(t)
	clock := &movedClock{at: fixedClock{}.Now()}
	session.options.Clock = clock
	first := clock.at
	revise := rewording(artifact.OutcomeWordingOnly, "")
	revise.Body += "\nLate tools are fetched.\n"
	revise.Outcomes = append(revise.Outcomes, artifact.PassageOutcome{Passage: "decision/2", Outcome: artifact.OutcomeOpen, Names: "architect"})
	revise.Impact.Passages = append(revise.Impact.Passages, artifact.PassageImpact{Passage: "decision/2"})
	writeJoined(t, session, revise)
	for range 2 {
		clock.at = clock.at.Add(10 * time.Minute)
		writeJoined(t, session, settling(artifact.OutcomeDeclined, "not wanted"))
	}

	joined := latestRecord(session).pending
	encoded, err := json.Marshal(joined.recorded())
	if err != nil {
		t.Fatal(err)
	}
	var saved runstate.PendingWrite
	if err := json.Unmarshal(encoded, &saved); err != nil {
		t.Fatal(err)
	}
	restored := restoredWrite("conversation-1", saved)
	if !restored.WrittenAt.Equal(clock.at) {
		t.Fatalf("written at %s, want %s", restored.WrittenAt, clock.at)
	}
	confirmed, _, err := session.options.Documents.(artifact.Store).PrepareConfirmation(domain.RoleArchitect, restored.Write, artifact.Policy{Designs: domain.ApprovalAutomatic}, "confirmed", clock.at)
	if err != nil {
		t.Fatal(err)
	}
	if open := confirmed.Artifact.OpenEdits; len(open) != 1 || !open[0].Opened.Equal(first) {
		t.Fatalf("open_edits = %+v, want the one edit open since %s", open, first)
	}
}

// movedClock is a conversation's clock the test moves by hand.
type movedClock struct{ at time.Time }

func (c *movedClock) Now() time.Time { return c.at }

// Where no reviewed run can carry it, an approved settle is written into the
// checkout and records no approval of the text.
func TestAnApprovedSettleIsWrittenWithoutAnApproval(t *testing.T) {
	t.Parallel()

	options, _ := documentOptions(t, &fakeBackend{})
	session := openTestSession(t, options)
	session.state.Role = domain.RoleArchitect
	store := options.Documents.(artifact.Store)
	openEdit(t, store)
	writeJoined(t, session, settling(artifact.OutcomeDeclined, "not wanted"))
	if _, err := session.ApproveWrite(session.Writes()[0].ID); err != nil {
		t.Fatal(err)
	}
	set, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if found, _ := set.Find("lending"); len(found.OpenEdits) != 0 || len(found.Settled) != 1 || found.ApprovalState() == artifact.ApprovalApproved {
		t.Fatalf("written as %+v", found)
	}
}

// settleReply is a role's turn that settles the edit openEdit leaves open.
func settleReply() string {
	return fmt.Sprintf("Settled.\n%s\n{\"documents\":[{\"action\":\"settle\",\"id\":\"lending\",\"settle\":[{\"revision\":1,\"passage\":\"p0.1\",\"outcome\":\"declined\",\"names\":\"not wanted\"}],\"reason\":\"the owner said so\"}]}\n```", artifact.WriteFence)
}

// The operator asked about a settle, where no reviewed run can carry it, is told
// before and after approving it that the text and its approval are unchanged,
// and never that their approval is recorded in the document.
func TestTheOperatorIsToldWhatApprovingASettleDoes(t *testing.T) {
	t.Parallel()

	options, _ := documentOptions(t, &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: settleReply()}}})
	openEdit(t, options.Documents.(artifact.Store))
	session := openTestSession(t, options)
	session.state.Role = domain.RoleArchitect

	var out strings.Builder
	if err := session.Converse(context.Background(), testConsole(strings.NewReader("settle it\ny\n/exit\n"), &out)); err != nil {
		t.Fatalf("Converse() error = %v", err)
	}
	transcript := out.String()
	for _, required := range []string{
		"lets the harness record what became of 1 open edit(s) of lending in the repository, and leaves the document's text and its approval unchanged",
		"recorded what became of open edits of lending in docs/designs/lending.md; the document's text and its approval are unchanged",
	} {
		if !strings.Contains(transcript, required) {
			t.Errorf("the transcript does not say %q:\n%s", required, transcript)
		}
	}
	for _, untrue := range []string{"records your approval in it", "your approval recorded in it", "an invariant's file"} {
		if strings.Contains(transcript, untrue) {
			t.Errorf("the transcript says %q of a settle:\n%s", untrue, transcript)
		}
	}
}

// A settle the operator approves into a reviewed run is said the same way.
func TestASettleApprovedIntoAReviewedRunClaimsNoApprovalInTheDocument(t *testing.T) {
	t.Parallel()

	options, _ := documentOptions(t, &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: settleReply()}}})
	session := openTestSession(t, options)
	session.state.Role = domain.RoleArchitect
	openEdit(t, options.Documents.(artifact.Store))
	if _, err := session.Send(context.Background(), "Settle it."); err != nil {
		t.Fatal(err)
	}
	session.options.DocumentPublisher = landingPublisher{}
	outcome, err := session.ApproveWrite(session.Writes()[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	told := outcome.Render()
	if outcome.Approval || outcome.Publishing == "" || !strings.Contains(told, "the document's text and its approval are unchanged") || strings.Contains(told, "your approval recorded in it") {
		t.Fatalf("outcome = %+v, said as %q", outcome, told)
	}
}

// landingPublisher lands every document the operator approves through a run.
type landingPublisher struct{ DocumentPublisher }

func (landingPublisher) LandsApprovedDocuments() bool { return true }

// Every turn of a role opens with the open edits of its own documents, each
// with its passage, revision, next role and local time, and no other role's.
func TestARolesTurnNamesItsOwnOpenEdits(t *testing.T) {
	t.Parallel()

	for role, told := range map[domain.AgentRole]bool{domain.RoleArchitect: true, domain.RoleProductManager: false} {
		provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Understood."}}}
		options, _ := documentOptions(t, provider)
		openEdit(t, options.Documents.(artifact.Store))
		session := openTestSession(t, options)
		session.state.Role = role
		if _, err := session.Send(context.Background(), "What is due?"); err != nil {
			t.Fatalf("Send() error = %v", err)
		}
		line := "- lending: p0.1 in revision 1, open since " + localTime(fixedClock{}.Now().Add(-time.Hour)) + ", which the " + domain.RoleDevelopmentManager.Title() + " moves next"
		if got := strings.Contains(provider.requests[0].Prompt, line); got != told {
			t.Errorf("the %s was told of the open edit: %v, want %v\n%s", role, got, told, provider.requests[0].Prompt)
		}
	}
}
