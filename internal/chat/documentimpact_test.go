package chat

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

// affectingSession is settlingSession with a second design whose decision links
// to the first one's Decision section, and one admitted item it overlaps.
func affectingSession(t *testing.T) *Session {
	t.Helper()
	session := settlingSession(t)
	if _, err := session.options.Documents.(artifact.Store).Create(domain.RoleArchitect, artifact.Draft{ID: "reminders", Kind: artifact.KindDesign, Title: "Reminders", Directory: "docs/designs",
		Body: "# Reminders\n\n## Decision\n\nA reminder goes out as [the loan ends](lending.md#decision).\n", Reason: "first"}, fixedClock{}.Now()); err != nil {
		t.Fatal(err)
	}
	session.options.OverlappedWork = func(_ context.Context, write runstate.PendingWrite) ([]readmodel.OverlappedWork, error) {
		if len(write.Revises) != 1 || write.Revises[0].Path != "docs/designs/lending.md" {
			t.Errorf("the overlap check was given %+v", write.Revises)
		}
		return []readmodel.OverlappedWork{{ID: "yoyodyne-old1", Title: "Lend a ladder"}}, nil
	}
	return session
}

// answered is a revision of the first design whose account answers for both.
func answered(question *artifact.ImpactQuestion) artifact.Write {
	write := rewording(artifact.OutcomeOpen, "architect")
	reason := artifact.ImpactReason("")
	if question != nil {
		reason = question.Reason
	}
	write.Impact = &artifact.Impact{Question: question, Passages: []artifact.PassageImpact{{Passage: "p0.1", Answers: []artifact.ImpactAnswer{
		{Document: "reminders", Passage: "p0.1", Reason: reason, Why: "The reminder goes out sooner."}, {Item: "yoyodyne-old1", Why: "It names no length."}}}}}
	return write
}

var mayItBeTenDays = &artifact.ImpactQuestion{Asks: "May a loan be ten days?", Reason: artifact.ImpactDependentWeakened, Unblocks: "The reminders."}

// A change to an agreed passage in more than wording is handed back naming
// everything its account leaves out, and one in wording alone needs no account.
func TestARevisionIsHandedBackNamingWhatItsAccountLeavesOut(t *testing.T) {
	t.Parallel()

	without, half := rewording(artifact.OutcomeOpen, "architect"), answered(nil)
	without.Impact = nil
	half.Impact.Passages[0].Answers = half.Impact.Passages[0].Answers[1:]
	wording := rewording(artifact.OutcomeWordingOnly, "")
	wording.Impact = nil
	const passage, item = `{"document":"reminders","passage":"p0.1"}, Reminders (design), under “Decision”`, `{"item":"yoyodyne-old1"}, work already admitted: Lend a ladder`
	for name, test := range map[string]struct {
		write artifact.Write
		says  []string
	}{
		"no account":       {without, []string{"impact has no entry", "p0.1, reworded", passage, item}},
		"one left out":     {half, []string{passage}},
		"everything there": {answered(nil), nil},
		"wording only":     {wording, nil},
	} {
		err := affectingSession(t).refuseWrites(context.Background(), []artifact.Write{test.write})
		if len(test.says) == 0 && err != nil {
			t.Errorf("%s: %v", name, err)
		}
		for _, says := range test.says {
			if err == nil || !strings.Contains(err.Error(), says) {
				t.Errorf("%s: %v, want it to say %q", name, err, says)
			}
		}
	}
}

// A revision with a question waits for the operator under a setting that
// confirms every other design by itself. The operator is shown the question,
// and a decline takes the revision back to its role with the reason whole.
func TestADeclinedQuestionGoesBackToItsRoleWithTheReason(t *testing.T) {
	t.Parallel()

	session := affectingSession(t)
	session.options.DocumentPolicy = artifact.Policy{Designs: domain.ApprovalAutomatic}
	writeJoined(t, session, answered(mayItBeTenDays))
	waiting := session.Writes()
	if len(waiting) != 1 {
		t.Fatalf("%d documents wait, want 1", len(waiting))
	}
	if shown := strings.Join(waiting[0].body(), "\n"); !strings.Contains(shown, "asks you: May a loan be ten days?\nyours because: it weakens or removes an agreed passage") || !strings.Contains(shown, "answering unblocks: The reminders.") {
		t.Fatalf("the operator is shown\n%s", shown)
	}
	crossing.Crossed(t, handoffs.DesignAsksQuestion, documentGives(session), waitsWith(t, readmodel.Sources{Conversations: session.options.Store.(readmodel.Conversations)}, readmodel.AttentionDocumentApproval))
	if _, confirmed, err := session.options.Documents.(artifact.Store).PrepareConfirmation(domain.RoleArchitect, waiting[0].Write, session.options.DocumentPolicy, "r", fixedClock{}.Now()); err != nil || confirmed {
		t.Fatalf("the harness would confirm it by itself: %v, %v", confirmed, err)
	}
	reason := "Keep the fortnight. " + strings.Repeat("Ten days is too short for a ladder. ", 20)
	if err := session.DeclineWrite(waiting[0].ID, reason); err != nil {
		t.Fatal(err)
	}
	if told := session.state.PendingTrackerResults; len(session.Writes()) != 0 || !strings.Contains(told, "May a loan be ten days?") || !strings.Contains(told, strings.TrimSpace(reason)) {
		t.Fatalf("the role is told %q", told)
	}
}

// A revision carrying a proposed change starts from the account the proposer
// gave, question and all, so the revision records it and waits on the operator.
func TestARevisionCarryingAProposalStartsFromItsAccount(t *testing.T) {
	t.Parallel()

	session := affectingSession(t)
	store, err := runstate.NewAmendmentStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	session.options.Amendments = store
	proposal := approvedLendingProposal(t, store, answered(mayItBeTenDays).Impact)
	write := rewording(artifact.OutcomeOpen, "architect")
	write.Impact, write.Carries = nil, []string{proposal}
	writeJoined(t, session, write)
	account := session.Writes()[0].Write.Impact
	if account.Asked() == nil || len(account.Passages) != 1 || len(account.Passages[0].Answers) != 2 {
		t.Fatalf("the revision waits with %#v", account)
	}
	write.Intent = artifact.IntentConsistent
	if err := session.refuseWrites(context.Background(), []artifact.Write{write}); err == nil || !strings.Contains(err.Error(), "marked consistent with intent") {
		t.Fatalf("a carried question on a consistent revision: %v", err)
	}
}

// A passage a revision adds has no identity until the revision is recorded, so
// its account keeps the passage's address: a revision written while an earlier
// one is publishing is recorded under a later number than it was written at.
func TestAnAccountOfAnAddedPassageHoldsWhenTheRevisionIsRecordedLater(t *testing.T) {
	t.Parallel()

	session := affectingSession(t)
	write := rewording(artifact.OutcomeWordingOnly, "")
	write.Body = settlingBody + "\nA ladder is lent for a day.\n"
	write.Outcomes = []artifact.PassageOutcome{{Passage: "decision/2", Outcome: artifact.OutcomeOpen, Names: "architect"}}
	write.Impact = &artifact.Impact{Passages: []artifact.PassageImpact{{Passage: "decision/2", Answers: []artifact.ImpactAnswer{
		{Document: "reminders", Passage: "p0.1", Why: "It names no ladder."}, {Item: "yoyodyne-old1", Why: "It names no length."}}}}}
	writes := []artifact.Write{write}
	if err := session.refuseWrites(context.Background(), writes); err != nil {
		t.Fatal(err)
	}
	documents := session.options.Documents.(artifact.Store)
	body := settlingBody
	if _, err := documents.Amend(domain.RoleArchitect, "lending", artifact.Amendment{Body: &body, Reason: "the earlier revision lands"}, fixedClock{}.Now()); err != nil {
		t.Fatal(err)
	}
	if _, confirmed, err := documents.PrepareConfirmation(domain.RoleArchitect, writes[0], artifact.Policy{Designs: domain.ApprovalAutomatic}, "r", fixedClock{}.Now()); err != nil || !confirmed {
		t.Fatalf("confirmed after an earlier revision landed: %v, %v", confirmed, err)
	}
}
