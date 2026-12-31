package chat

// One edit made twice, in the conversation and on the document's page. Her
// replies are played from a script, and the message a page edit arrives as is
// the one the dashboard sends (readmodel.PassageMessage).

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/notify"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	lendingBody = "# Lending\n\n## Goals\n\n- A loan is a fortnight.\n- Nobody pays twice.\n"
	inChat      = "Make a loan ten days in the lending document."
)

// scripted is the Lead Product Manager's conversation over a goals document of
// hers and a design of the architect's, both holding lendingBody, with her
// replies in order.
func scripted(t *testing.T, replies ...string) (*Session, *fakeBackend, *fakeTracker) {
	t.Helper()
	provider := &fakeBackend{}
	for _, reply := range replies {
		provider.results = append(provider.results, backendapi.RunResult{SessionID: "session-1", FinalText: reply})
	}
	options, _ := documentOptions(t, provider)
	tracker := &fakeTracker{}
	options.Tracker = tracker
	options.Amendments = &fakeAmendmentLog{}
	store := options.Documents.(artifact.Store)
	for _, draft := range []struct {
		role domain.AgentRole
		id   string
		kind artifact.Kind
		in   string
	}{{domain.RoleProductManager, "lending", artifact.KindGoals, "docs/product"}, {domain.RoleArchitect, "lending-design", artifact.KindDesign, "docs/designs"}} {
		if _, err := store.Create(draft.role, artifact.Draft{ID: draft.id, Kind: draft.kind, Title: "Lending", Directory: draft.in, Body: lendingBody, Reason: "first"}, fixedClock{}.Now()); err != nil {
			t.Fatal(err)
		}
	}
	return openTestSession(t, options), provider, tracker
}

// pageEdit is the message an edit of the loan's passage arrives as.
func pageEdit(document, says string, waiting ...readmodel.WaitingWords) string {
	return readmodel.PassageMessage(readmodel.PassageAsk{Document: document, Title: "Lending", Revision: "0", Address: "goals/1", Heading: "Goals",
		Text: "A loan is a fortnight.", Edit: says, Change: "it changes how long a loan is", Waiting: readmodel.PassageWaiting{Changes: waiting}})
}

func revises(says string) string {
	block := fmt.Sprintf(`{"documents":[{"action":"revise","id":"lending","intent":"consistent","body":%q,"reason":"the operator asked","outcomes":[{"passage":"p0.1","outcome":"wording-only"}]}]}`,
		strings.Replace(lendingBody, "A loan is a fortnight.", says, 1))
	return "Here is the revision.\n\n" + artifact.WriteFence + "\n" + block + "\n```\n"
}

func proposes(change, why string) string {
	return "It is the architect's, so I propose it.\n\n" + amendment.Fence + "\n" + fmt.Sprintf(`{"proposals":[{"artifact":"lending-design","change":%q,"why":%q}]}`, change, why) + "\n```\n"
}

func said(t *testing.T, session *Session, message string) Reply {
	t.Helper()
	reply, err := session.Send(context.Background(), message)
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	return reply
}

func noWorkAdmitted(t *testing.T, tracker *fakeTracker) {
	t.Helper()
	if created := tracker.created; len(created) != 0 {
		t.Errorf("work was admitted: %+v", created)
	}
}

// Made in either order, one edit leaves one waiting revision that holds it once,
// and recorded as wording only it admits no work item.
func TestOneEditMadeInChatAndOnThePageLeavesOneRevision(t *testing.T) {
	t.Parallel()

	const ten = "A loan is ten days."
	for name, messages := range map[string][2]string{
		"chat then page": {inChat, pageEdit("lending", ten, readmodel.WaitingWords{ID: "document-1.1", By: "Lead Product Manager", Words: ten})},
		"page then chat": {pageEdit("lending", ten), inChat},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			session, _, tracker := scripted(t, revises(ten), revises(ten))
			for _, message := range messages {
				if reply := said(t, session, message); reply.DocumentsWritten != 1 {
					t.Fatalf("her reply recorded %d documents: %s", reply.DocumentsWritten, session.state.PendingTrackerResults)
				}
				noWorkAdmitted(t, tracker)
			}
			waiting := session.Writes()
			if len(waiting) != 1 || strings.Count(waiting[0].Write.Body, ten) != 1 || strings.Contains(waiting[0].Write.Body, "fortnight") {
				t.Fatalf("waiting: %+v", waiting)
			}
		})
	}
}

// The same edit to a document she does not own leaves one undecided proposal,
// however she words it the second time, and she is told which one it joined.
func TestOneEditToAnotherRolesDocumentLeavesOneProposal(t *testing.T) {
	t.Parallel()

	const first, again = "goals/1 should say a loan is ten days rather than a fortnight", "A loan should be ten days, not a fortnight (goals/1)"
	page := pageEdit("lending-design", "A loan is ten days.")
	for name, messages := range map[string][2]string{"chat then page": {inChat, page}, "page then chat": {page, inChat}, "page twice": {page, page}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			session, provider, tracker := scripted(t, proposes(first, "the operator asked"), proposes(again, "the operator asked again"), "It is already waiting.")
			if reply := said(t, session, messages[0]); len(reply.ProposedAmendments) != 1 || !reply.ProposedAmendments[0].Recorded {
				t.Fatalf("first: %+v", reply.ProposedAmendments)
			}
			reply := said(t, session, messages[1])
			records, _ := session.options.Amendments.List()
			pending := amendment.Pending(records)
			if len(pending) != 1 || pending[0].Change != first || pending[0].Role != domain.RoleProductManager || pending[0].Owner != domain.RoleArchitect || pending[0].RunID != session.state.ConversationID {
				t.Fatalf("undecided: %+v", pending)
			}
			if joined := reply.ProposedAmendments; len(joined) != 1 || !joined[0].Joined || joined[0].ID != pending[0].ID {
				t.Fatalf("second: %+v", joined)
			}
			if told := provider.requests[len(provider.requests)-1].Prompt; !strings.Contains(told, pending[0].ID) || !strings.Contains(told, first) {
				t.Errorf("she was not told in the same message which one it joined:\n%s", told)
			}
			noWorkAdmitted(t, tracker)

			// The thread holds every message sent from the page, joined or not.
			sent := 0
			for _, message := range messages {
				if message == page {
					sent++
				}
			}
			thread, err := readmodel.ReadPassageThread(session.options.Store.(*runstate.ConversationStore), "lending-design", "goals/1", "")
			if err != nil {
				t.Fatal(err)
			}
			edits := slices.DeleteFunc(thread.Messages, func(message readmodel.PassageThreadMessage) bool { return message.Kind != "edit" })
			if len(edits) != sent {
				t.Errorf("the thread holds %d of the %d edits sent from the page", len(edits), sent)
			}
		})
	}
}

// Two different edits to one passage both reach her. In her own document she is
// sent the words that wait beside the new ones; in another role's, one taken for
// a repeat is handed back in the same message, and kept once she says it is not.
func TestTwoDifferentEditsToOnePassageAreBothPutToHer(t *testing.T) {
	t.Parallel()

	session, provider, _ := scripted(t, revises("A loan is ten days."), revises("A loan is a week."))
	said(t, session, inChat)
	first := session.Writes()[0]
	said(t, session, pageEdit("lending", "A loan is a week.", readmodel.WaitingWords{ID: first.ID, By: "Lead Product Manager", Words: "A loan is ten days."}))
	for _, want := range []string{first.ID, "A loan is ten days.", "Their edit: A loan is a week."} {
		if !strings.Contains(provider.requests[1].Prompt, want) {
			t.Errorf("she was not sent %q:\n%s", want, provider.requests[1].Prompt)
		}
	}

	log := &fakeAmendmentLog{}
	const tenDays, week = "goals/1 should say a loan is ten days", "goals/1 should say a loan is a week"
	session, provider, _ = scripted(t, proposes(tenDays, "the operator asked"), "", "", "Both are waiting.")
	session.options.Amendments = log
	said(t, session, inChat)
	waiting := amendment.Pending(log.records)[0]
	provider.results[1].FinalText = proposes(week, "the operator asked")
	provider.results[2].FinalText = proposes(week, "it differs from "+waiting.ID+", which asks for ten days")
	reply := said(t, session, pageEdit("lending-design", "A loan is a week."))
	if pending := amendment.Pending(log.records); len(pending) != 2 || pending[0].Change != tenDays || pending[1].Change != week {
		t.Fatalf("undecided: %+v, outcomes %+v", pending, reply.ProposedAmendments)
	}
	if outcomes := reply.ProposedAmendments; len(outcomes) != 2 || !outcomes[0].Joined || !outcomes[1].Recorded {
		t.Fatalf("outcomes: %+v", outcomes)
	}
	var shown strings.Builder
	session.reportProposedAmendments(&shown, reply)
	if !strings.Contains(shown.String(), "already proposed and waiting ("+waiting.ID+")") || !strings.Contains(shown.String(), "proposed a change to lending-design") {
		t.Errorf("the operator is told:\n%s", shown.String())
	}
}

// A proposal that cannot be recorded is told to her with why, a role holding no
// grant for one has its reply refused, and a block that cannot be read proposes
// nothing.
func TestAProposalThatIsNotRecordedIsSaid(t *testing.T) {
	t.Parallel()

	session, provider, _ := scripted(t, strings.Replace(proposes("say ten days", "asked"), "lending-design", "lending", 1), "I will revise it instead.")
	if reply := said(t, session, inChat); len(reply.ProposedAmendments) != 1 || !strings.Contains(reply.ProposedAmendments[0].Failure, "so it amends one rather than proposing") {
		t.Fatalf("%+v", reply.ProposedAmendments)
	}
	if !strings.Contains(provider.requests[1].Prompt, "not recorded, and nobody was asked") {
		t.Errorf("she was told:\n%s", provider.requests[1].Prompt)
	}
	reviewer, known := AuthorityFor(domain.RoleReviewer)
	if !known {
		t.Fatal("no reviewer")
	}
	if reviewer.Amendments || session.refusedBlockAuthority(reviewer, blockAmendment) == nil {
		t.Error("the reviewer may propose a change")
	}
	session, _, _ = scripted(t, "I propose it.\n\n"+amendment.Fence+"\n{\"proposals\":[]}\n```\n")
	reply := said(t, session, inChat)
	if records, _ := session.options.Amendments.List(); len(records) != 0 || len(reply.ProposedAmendments) != 0 {
		t.Fatalf("an unreadable block proposed %+v", records)
	}
}

// A change proposed from a conversation is said to come from that conversation,
// and never from a run, wherever it is read; one from a run still names its run.
func TestAProposalMadeInAConversationIsNotSaidToComeFromARun(t *testing.T) {
	t.Parallel()

	session, _, _ := scripted(t, proposes("say ten days", "the operator asked"))
	said(t, session, inChat)
	records, err := session.options.Amendments.List()
	if err != nil || len(records) != 1 {
		t.Fatalf("proposed: %+v, %v", records, err)
	}
	proposal := *records[0].Proposal
	conversation := session.state.ConversationID
	ran := proposal
	ran.RunID = "run-0123456789abcdef0123456789abcdef"

	for _, test := range []struct {
		proposal          amendment.Proposal
		reads             string
		run, conversation string
	}{
		{proposal, "in conversation " + conversation, "", conversation},
		{ran, "in run " + ran.RunID, ran.RunID, ""},
	} {
		if whole := amendment.ReadWhole(records, test.proposal); !strings.Contains(whole, test.reads) || strings.Contains(whole, "run "+conversation) {
			t.Errorf("read whole, it does not say %q:\n%s", test.reads, whole)
		}
		raised, err := notify.FromProposal(test.proposal)
		if err != nil {
			t.Fatal(err)
		}
		if refs := raised.Event.Refs; refs.RunID != test.run || refs.ConversationID != test.conversation {
			t.Errorf("the message that it was raised refers to %+v", refs)
		}
		for _, decidedIn := range []string{"chat-of-the-owner", ""} {
			decided, err := notify.FromDecision(test.proposal, amendment.Decision{ProposalID: test.proposal.ID, Verdict: amendment.VerdictDeclined,
				Decider: amendment.DeciderOwner, Authority: domain.RoleArchitect, Reason: "a fortnight is right", Conversation: decidedIn, DecidedAt: fixedClock{}.Now()})
			if err != nil {
				t.Fatal(err)
			}
			want := decidedIn
			if want == "" {
				want = test.conversation
			}
			if refs := decided.Event.Refs; refs.RunID != test.run || refs.ConversationID != want {
				t.Errorf("the message that it was decided refers to %+v, want conversation %q", refs, want)
			}
		}
	}
}
