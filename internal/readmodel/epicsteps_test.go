package readmodel

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// events reads where the bench's epic stands, as status does, and the events of
// it that wake a role.
func (b *stateBench) events() ([]epicwake.Event, EpicStanding) {
	b.t.Helper()
	epics := b.read()
	record, err := epicscope.Read(b.root, "yoyodyne")
	b.must(err)
	view, err := epicprogress.Read(b.root, "yoyodyne", record)
	b.must(err)
	var standing EpicStanding
	if len(epics.Open) == 1 {
		standing = epics.Open[0].EpicStanding
	}
	return EpicWakeEvents(epics, record, view, nil, nil), standing
}

// stopped is a member whose run stopped with the failure given, which nobody has
// decided about.
func (b *stateBench) stopped(id, failure string) {
	b.status(id, "blocked")
	completed := hours(2)
	b.sources.Stoppages = fakeStoppages{runs: []runstate.State{{RunID: "run-stop-" + id, WorkItemID: id, Status: runstate.StatusFailed, Failure: failure,
		StartedAt: hours(1), CompletedAt: &completed, Branch: "yoyodyne/" + id + "/run", Blocker: "Yoyodyne stopped this item."}}}
	b.sources.Decisions = recordedDecisions{}
	b.sources.Remains = &remainsOf{survives: map[string]gitworktree.Survival{"run-stop-" + id: {BranchExists: true}}}
}

func unknownReservation(id string, report string, earlier int) epicprogress.Reservation {
	reserved := epicprogress.Reservation{ID: id, For: "the check of the whole epic at commit abc", At: hours(1),
		Result: &epicprogress.Result{At: hours(2), Says: "nothing shows whether it was sent", Unknown: true, Report: report}}
	for range earlier {
		reserved.Unknowns = append(reserved.Unknowns, epicprogress.Result{At: hours(1), Says: "lost", Unknown: true, Report: "report-earlier"})
	}
	return reserved
}

// Each event of the design's list starts from the record that causes it, goes
// through the reading of where the epic stands that status shows, and is an
// event of the role that owes the step, for the epic it is in.
func TestEachEventStartsFromItsRecordThroughWhatStatusShows(t *testing.T) {
	t.Parallel()
	lead, manager, architect := domain.RoleProductManager, domain.RoleDevelopmentManager, domain.RoleArchitect
	for name, test := range map[string]struct {
		given func(*stateBench)
		role  domain.AgentRole
		says  string
	}{
		"a question about scope": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.deliver(hours(3))
			b.entry.Pieces = []epicprogress.Piece{{WorkItemID: statePiece, From: stateOne, Judgment: "review-1", At: hours(1),
				Outcome: &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerOutside, Why: "it adds a page"}}}
		}, lead, "is a question about scope"},
		"a check that could not tell": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.check(epicprogress.FoundCannotTell, hours(2))
		}, lead, "say what evidence"},
		"a third failed check": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			for at := 2; at < 5; at++ {
				b.check(epicprogress.FoundNotMet, hours(at))
			}
		}, lead, "found something missing a third time"},
		"a member closed without its change": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.check(epicprogress.FoundAllMet, hours(2))
			b.runs[stateTwo] = nil
		}, lead, "was closed without its change having landed"},
		"a pull request closed unmerged by a person": {func(b *stateBench) {
			b.landed(stateOne)
			b.handedOver(stateTwo)
			b.closedUnmerged(stateTwo, hours(2))
		}, lead, stateTwo},
		"a member with no description": {func(b *stateBench) {
			b.set(stateOne, func(item *beads.WorkItem) { item.Description = "" })
		}, lead, "has no description or acceptance criteria to build from"},
		"a stopped member": {func(b *stateBench) {
			b.landed(stateOne)
			b.stopped(stateTwo, "the checks failed")
		}, manager, "has a stopped run to decide about"},
		"a member too large for one change": {func(b *stateBench) {
			b.landed(stateOne)
			b.stopped(stateTwo, "the change is too large to show the reviewer whole")
		}, manager, "has a stopped run to decide about"},
		"a correction to write": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.check(epicprogress.FoundNotMet, hours(2))
		}, manager, "write the piece"},
		"a piece to rewrite after the answer on scope": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.deliver(hours(3))
			b.entry.Pieces = []epicprogress.Piece{{WorkItemID: statePiece, From: stateOne, Judgment: "review-1", At: hours(1),
				Outcome: &epicprogress.Outcome{At: hours(2), Answer: epicprogress.AnswerOutside, Why: "it adds a page"},
				Digest:  epicprogress.TextDigest(b.items[statePiece]), Question: "report-0123456789abcdef0123456789abcdef",
				Answered: &epicprogress.ScopeAnswer{At: hours(3)}}}
		}, manager, "rewrite it to fit"},
		"a paid call whose result cannot be known": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.entry.Reservations = []epicprogress.Reservation{unknownReservation("check-1", "", 0)}
		}, manager, "the result of check-1 (the check of the whole epic at commit abc) cannot be known: the harness is filing the development manager a report"},
		"a paid call whose result cannot be known, reported": {func(b *stateBench) {
			b.entry.Reservations = []epicprogress.Reservation{unknownReservation("check-1", "report-1", 0)}
		}, manager, "decide about it by handling report report-1"},
		"a paid call whose result cannot be known a second time": {func(b *stateBench) {
			b.entry.Reservations = []epicprogress.Reservation{unknownReservation("check-1", "report-2", 1)}
		}, lead, "decide about it by handling report report-2"},
		"a review comment's judgment whose result cannot be known": {func(b *stateBench) {
			b.landed(stateOne)
			b.handedOver(stateTwo)
			b.deliver(hours(2))
			b.entry.Comments = []epicprogress.Comment{{ID: "PRR_1", Became: "read", At: hours(3), Member: stateTwo, PullRequest: 7, Judgment: "judgment-1"}}
			b.entry.Reservations = []epicprogress.Reservation{unknownReservation("judgment-1", "report-1", 0)}
		}, manager, "the change request PRR_1 on pull request #7 of " + stateTwo + " was sent to be judged against the epic and has no known answer (nothing shows whether it was sent), so no repair answers it: decide about it by handling report report-1"},
		"a review comment's judgment whose result cannot be known a second time": {func(b *stateBench) {
			b.landed(stateOne)
			b.handedOver(stateTwo)
			b.deliver(hours(2))
			b.entry.Comments = []epicprogress.Comment{{ID: "PRR_1", Became: "read", At: hours(3), Member: stateTwo, PullRequest: 7, Judgment: "judgment-1"}}
			b.entry.Reservations = []epicprogress.Reservation{unknownReservation("judgment-1", "report-2", 1)}
		}, lead, "so no repair answers it: decide about it by handling report report-2"},
		"a piece's judgment whose result cannot be known": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.deliver(hours(3))
			b.entry.Pieces = []epicprogress.Piece{{WorkItemID: statePiece, From: stateOne, Judgment: "review-1", At: hours(1)}}
			b.entry.Reservations = []epicprogress.Reservation{unknownReservation("review-1", "", 0)}
		}, manager, "was sent to be judged and has no known answer (nothing shows whether it was sent): the harness is filing the development manager a report"},
		"a piece's judgment whose result cannot be known a second time": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.deliver(hours(3))
			b.entry.Pieces = []epicprogress.Piece{{WorkItemID: statePiece, From: stateOne, Judgment: "review-1", At: hours(1)}}
			b.entry.Reservations = []epicprogress.Reservation{unknownReservation("review-1", "report-2", 1)}
		}, lead, "was sent to be judged and has no known answer (nothing shows whether it was sent): decide about it by handling report report-2"},
		"a follow-up of a member that fell due": {func(b *stateBench) {
			b.followUps = []followup.FollowUp{{ID: "fu-1", Owner: MoverOf(domain.RoleDevelopmentManager), State: followup.StateOpen, BackToOwnerAt: moment.Add(-1),
				About: []followup.Subject{{Kind: followup.SubjectWorkItem, ID: stateOne}}}}
		}, manager, "the follow-up fu-1 about " + stateOne + " fell due"},
		"a member held for design": {func(b *stateBench) {
			b.landed(stateOne)
			b.set(stateTwo, func(item *beads.WorkItem) { item.Labels = []string{domain.NeedsDesignLabel} })
		}, architect, "waits for its design to be written"},
		"a change proposed to a design a member names": {func(b *stateBench) {
			b.set(stateOne, func(item *beads.WorkItem) { item.Description = "Build it as docs/designs/the-design.md says." })
			b.sources.Amendments = fakeAmendments{records: []amendment.Record{{Proposal: &amendment.Proposal{ID: "amendment-1", Artifact: "the-design", Owner: domain.RoleArchitect, Change: "say more"}}}}
		}, architect, "needs the-design, and the change amendment-1 proposed to it is not decided"},
		"a document that answers a member and was handed back": {func(b *stateBench) {
			saved := b.sources.Conversations.(loggedConversations)
			saved.recorded = append(saved.recorded, runstate.Conversation{ConversationID: "chat-arch", Agent: "architect", Role: domain.RoleArchitect,
				HandedBack: []runstate.HandedBackDocument{{ID: "document-9.1", Artifact: "the-design", RunID: "run-doc", Reason: "a finding", At: hours(1), Answers: []string{stateOne}}}})
			b.sources.Conversations = saved
		}, architect, "the document the-design (document-9.1), which answers Title " + stateOne + " (" + stateOne + "), was handed back by run run-doc"},
		"a check of the whole epic whose answer was refused": {func(b *stateBench) {
			b.landed(stateOne, stateTwo)
			b.entry.Reservations = []epicprogress.Reservation{refusedCheck("report-1")}
		}, manager, "was refused, so nothing of it was kept and it is not sent again on its own (the answer to \"the second thing\" names no removal): decide about it by handling report report-1"},
		"a question between roles naming a member": {func(b *stateBench) {
			b.ask("Is "+stateOne+" enough?", hours(1))
		}, architect, "has a question between roles that is not answered"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newStateBench(t)
			test.given(b)
			events, standing := b.events()
			at := slices.IndexFunc(events, func(event epicwake.Event) bool {
				return event.Role == test.role && strings.Contains(event.Says, test.says)
			})
			if at < 0 {
				t.Fatalf("no event of the %s says %q; events = %+v\nstatus says\n%s", test.role, test.says, events, standing.render())
			}
			if !slices.Equal(events[at].Namings, []epicprogress.Naming{b.entry.Naming}) {
				t.Errorf("the event is for %+v, want the epic", events[at].Namings)
			}
			// What wakes a role is what status shows, as that role's step.
			if !strings.Contains(standing.render(), test.says) {
				t.Errorf("status does not name the step:\n%s", standing.render())
			}
			// One call whose result cannot be known is one step, of one role.
			if strings.HasPrefix(name, "a paid call") || strings.Contains(name, "judgment whose result") {
				unknown := slices.DeleteFunc(slices.Clone(events), func(event epicwake.Event) bool {
					return !strings.Contains(event.Says, "no known answer") && !strings.Contains(event.Says, "cannot be known")
				})
				if len(unknown) != 1 {
					t.Errorf("one unknown call is %d events: %+v", len(unknown), unknown)
				}
			}
			again, _ := b.events()
			if !slices.ContainsFunc(again, func(event epicwake.Event) bool { return event.Key == events[at].Key }) {
				t.Errorf("the same record gives the event another key")
			}
		})
	}
}

// refusedCheck is the call of a check of the whole epic whose answer was refused
// (epicprogress.Store.Refused).
func refusedCheck(report string) epicprogress.Reservation {
	return epicprogress.Reservation{ID: "check-1", For: epicprogress.CheckFor + " at commit abc", At: hours(1),
		Result: &epicprogress.Result{At: hours(2), Says: epicprogress.RefusedSays + `the answer to "the second thing" names no removal`, Unknown: true, Report: report}}
}

// A check of the whole epic whose answer was refused, once every member is done,
// is one step of the development manager's, named with why, and is neither owed
// afresh nor under way, so nothing makes it again on its own and the epic is not
// delivered.
func TestARefusedCheckOfTheWholeEpicWaitsForTheDevelopmentManager(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.landed(stateOne, stateTwo)
	b.entry.Reservations = []epicprogress.Reservation{refusedCheck("")}
	events, standing := b.events()
	if standing.CheckDue() || standing.State != EpicWorking {
		t.Fatalf("a refused check is due again, or the epic is %s:\n%s", standing.State, standing.render())
	}
	refused := slices.DeleteFunc(slices.Clone(standing.Waits), func(wait EpicWait) bool { return !strings.Contains(wait.Says, "check-1") })
	if len(refused) != 1 || refused[0].Owner != MoverDevelopmentManager || !strings.Contains(refused[0].Says, "names no removal") ||
		!strings.Contains(refused[0].Says, "the harness is filing the development manager a report") {
		t.Fatalf("the refused check is %d steps, want one of the development manager's naming why: %+v", len(refused), refused)
	}
	woken := slices.DeleteFunc(slices.Clone(events), func(event epicwake.Event) bool { return !strings.Contains(event.Says, "check-1") })
	if len(woken) != 1 || woken[0].Role != domain.RoleDevelopmentManager {
		t.Fatalf("the refused check wakes %+v", woken)
	}
	// Once the report is handled and the call renewed, it is under way again under
	// the same identifier, and only then due.
	b.entry.Reservations[0].Unknowns, b.entry.Reservations[0].Result, b.entry.Reservations[0].Renewed = []epicprogress.Result{*b.entry.Reservations[0].Result}, nil, true
	b.entry.Reservations[0].Unknowns[0].Report = "report-1"
	if _, standing := b.events(); !standing.CheckDue() || !strings.Contains(standing.render(), "under way, as check-1") {
		t.Fatalf("a renewed check is not under way:\n%s", standing.render())
	}
}

// The records that wake nobody: a member with any description, a follow-up not
// due, done, owned by another role or about nothing in the epic, a proposal to a
// document no member needs, a decided one, and a handed-back document that
// answers no member.
func TestRecordsNoMemberNeedsWakeNobody(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.set(stateOne, func(item *beads.WorkItem) { item.Description, item.AcceptanceCriteria = "", "it says the mode" })
	b.set(stateTwo, func(item *beads.WorkItem) { item.Description = "Build it as docs/designs/the-design-two.md says." })
	b.followUps = []followup.FollowUp{
		{ID: "fu-later", Owner: MoverOf(domain.RoleDevelopmentManager), State: followup.StateOpen, BackToOwnerAt: moment.Add(100 * 365 * 24 * time.Hour),
			About: []followup.Subject{{Kind: followup.SubjectWorkItem, ID: stateOne}}},
		{ID: "fu-done", Owner: MoverOf(domain.RoleDevelopmentManager), State: followup.StatePassed, BackToOwnerAt: moment.Add(-1),
			About: []followup.Subject{{Kind: followup.SubjectWorkItem, ID: stateOne}}},
		{ID: "fu-reviewer", Owner: MoverOf(domain.RoleReviewer), State: followup.StateOpen, BackToOwnerAt: moment.Add(-1),
			About: []followup.Subject{{Kind: followup.SubjectWorkItem, ID: stateOne}}},
		{ID: "fu-outside", Owner: MoverOf(domain.RoleDevelopmentManager), State: followup.StateOpen, BackToOwnerAt: moment.Add(-1),
			About: []followup.Subject{{Kind: followup.SubjectWorkItem, ID: stateOther}}},
	}
	decided := &amendment.Proposal{ID: "amendment-2", Artifact: "the-design-two", Owner: domain.RoleArchitect, Change: "say more"}
	b.sources.Amendments = fakeAmendments{records: []amendment.Record{
		{Proposal: &amendment.Proposal{ID: "amendment-1", Artifact: "the-design", Owner: domain.RoleArchitect, Change: "say more"}},
		{Proposal: decided},
		{Decision: &amendment.Decision{ProposalID: decided.ID}},
	}}
	saved := b.sources.Conversations.(loggedConversations)
	saved.recorded = append(saved.recorded, runstate.Conversation{ConversationID: "chat-arch", Agent: "architect", Role: domain.RoleArchitect,
		HandedBack: []runstate.HandedBackDocument{{ID: "document-9.1", Artifact: "the-design", At: hours(1), Answers: []string{stateOther}}}})
	b.sources.Conversations = saved
	b.ready = []string{stateOne, stateTwo}
	if events, standing := b.events(); len(events) != 0 {
		t.Fatalf("events = %+v; status says\n%s", events, standing.render())
	}
}

// The file a member names is matched whole: a longer name that ends with it is
// not it.
func TestAMemberNamesADocumentByItsWholeFileName(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"see docs/designs/the-design.md":       true,
		"the-design.md, as written":            true,
		"see docs/designs/not-the-design.md":   false,
		"see docs/designs/the-design.md.draft": false,
		"nothing named":                        false,
	} {
		if got := namesFile(text, "the-design.md"); got != want {
			t.Errorf("namesFile(%q) = %v, want %v", text, got, want)
		}
	}
}
