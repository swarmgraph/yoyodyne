package chat

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

const (
	insideWhy  = "the member asks for a second page"
	madeItem   = "yoyodyne-1" // what the fake tracker calls the first item it creates
	splitFirst = `{"action":"create","kind":"feature","title":"Another page","description":"One more page.","goal":"` + theGoal + `","parent":"` + noteItem + `","epic_why":"` + insideWhy + `","reason":"too large for one change"}`
)

// whyBench is pieceBench with every record of the epic wired to the conversation.
type whyBench struct{ *pieceBench }

func newWhyBench(t *testing.T) whyBench { return whyBench{newPieceBench(t)} }

func (b whyBench) naming() epicprogress.Naming {
	b.t.Helper()
	record, err := epicscope.Read(b.root, "yoyodyne")
	b.must(err)
	named, _ := record.Named(noteEpic)
	return epicprogress.Of(named)
}

func (b whyBench) must(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b whyBench) view() epicprogress.View {
	b.t.Helper()
	record, err := epicscope.Read(b.root, "yoyodyne")
	b.must(err)
	view, err := epicprogress.Read(b.root, "yoyodyne", record)
	b.must(err)
	return view
}

func (b whyBench) holds(item string) bool { return len(b.view().Holders(item)) == 1 }

func (b whyBench) options(role domain.AgentRole, answer string) Options {
	options := triageOptions(b.t, b.tracker, nil, answer)
	options.Role, options.Agent = role, string(role)
	options.Goals, options.Reports = recordedGoals(theGoal), &fakeReports{}
	options.EpicPieces, options.EpicLinks, options.EpicCorrections, options.EpicFindings, options.EpicBuildPieces = b.pieceBench, b.progress, b.progress, b.progress, b.progress
	options.Clock = lateClock{}
	return options
}

// lateClock is after the epic was named.
type lateClock struct{ fixedClock }

func (lateClock) Now() time.Time { return noteFinished.Add(time.Hour) }

var _ execution.Clock = lateClock{}

func (b whyBench) act(role domain.AgentRole, action string, change ...func(*Options)) TrackerOutcome {
	b.t.Helper()
	options := b.options(role, trackerReply("Doing it.", action))
	for _, apply := range change {
		apply(&options)
	}
	reply := triageSend(b.t, options)
	if len(reply.Actions) != 1 {
		b.t.Fatalf("actions = %+v, want one: %v", reply.Actions, reply.HandedBack)
	}
	return reply.Actions[0]
}

// records wires the report a finding cites and the landed design a build piece
// names.
func (b whyBench) records(t *testing.T) func(*Options) {
	return func(options *Options) {
		options.Reports = &fakeReports{appended: []report.Report{filedReport(foundReport, "the retry loop never gives up")}}
		options.Documents = designPaths{Documents: artifact.StoreFor(t.TempDir(), config.Product{
			Specifications: config.DefaultSpecifications, Designs: config.DefaultDesigns, Decisions: config.DefaultDecisions, Invariants: config.DefaultInvariants,
		}), paths: map[string]string{"retry-design": "docs/designs/retry-design.md"}}
		options.DocumentLandings = &fakeLandings{repository: "the project's repository", commit: landedCommit, target: map[string]string{"docs/designs/retry-design.md": retryDesign}}
	}
}

// owes makes a check of the whole epic and a review comment each owe a correction.
func (b whyBench) owes() {
	b.t.Helper()
	naming := b.naming()
	_, err := b.progress.CallWhileOpen(naming, "check-1", "the check", func() (string, epicprogress.Looked, error) { return "", epicprogress.NotSent, nil }, func() (string, error) { return "made", nil })
	b.must(err)
	_, err = b.progress.Checked(naming, epicprogress.Check{ID: "check-1", Commit: "0f35eeff1e4a", Findings: []epicprogress.Finding{{Asks: "the second thing", Answer: epicprogress.NotMet, Says: "nothing reads it"}}})
	b.must(err)
	_, _, err = b.progress.MergedCommentRead(naming, epicprogress.Comment{ID: "comment-21", Member: noteItem, PullRequest: 7}, "handle the empty list")
	b.must(err)
}

// eachAct is a creation by each of the five acts.
func eachAct(why string) map[string]struct {
	role   domain.AgentRole
	action string
} {
	if why != "" {
		why = `"epic_why":"` + why + `",`
	}
	create := func(more string) string {
		return `{"action":"create","kind":"feature","title":"Another page","description":"One more page.","goal":"` + theGoal + `",` + more + why + `"reason":"it is needed"}`
	}
	return map[string]struct {
		role   domain.AgentRole
		action string
	}{
		"a split":                    {domain.RoleDevelopmentManager, create(`"parent":"` + noteItem + `",`)},
		"a correction for a check":   {domain.RoleDevelopmentManager, create(`"parent":"` + noteEpic + `","epic_check":"check-1",`)},
		"a correction for a comment": {domain.RoleDevelopmentManager, create(`"parent":"` + noteEpic + `","epic_comment":"comment-21",`)},
		"a finding":                  {domain.RoleProductManager, create(`"report":"` + foundReport + `","epic_finding":"` + noteEpic + `",`)},
		"a build piece of a member":  {domain.RoleProductManager, create(`"epic_build_piece":{"epic":"` + noteEpic + `","member":"` + noteItem + `","document":"retry-design","piece":"Bound the retry loop"},`)},
	}
}

// Each of the five acts lets its piece in as it makes it: no judgment is reserved,
// so no provider is called, and the record says who, in which turn, and why.
func TestAPieceOfEachActJoinsInThatAct(t *testing.T) {
	t.Parallel()
	for name, act := range eachAct(insideWhy) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newWhyBench(t)
			b.owes()
			before := len(b.entry().Reservations)
			made := b.act(act.role, act.action, b.records(t))
			if !made.Applied || !b.holds(madeItem) || !strings.Contains(made.Summary, "it joined epic "+noteEpic) || !strings.Contains(made.Summary, insideWhy) {
				t.Fatalf("outcome = %+v, in the epic %t", made, b.holds(madeItem))
			}
			asked, _ := b.entry().Asked(madeItem)
			if asked.Outcome == nil || asked.Outcome.Role != act.role || asked.Outcome.Why != insideWhy || !strings.HasPrefix(asked.Outcome.Session, "conversation chat-") || !strings.Contains(asked.Outcome.Session, ", turn ") {
				t.Errorf("the record keeps %+v", asked.Outcome)
			}
			if after := len(b.entry().Reservations); after != before {
				t.Errorf("%d paid calls were reserved", after-before)
			}
			if wait := b.view().TextWait(beads.WorkItem{ID: madeItem, Title: "Another page", Description: "One more page."}); wait != "" {
				t.Errorf("it waits: %s", wait)
			}
		})
	}
}

func TestACreationThatWouldJoinWithNoReasonCreatesNothing(t *testing.T) {
	t.Parallel()
	for name, act := range eachAct("") {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newWhyBench(t)
			b.owes()
			refused := b.act(act.role, act.action, b.records(t))
			if refused.Applied || len(b.tracker.created) != 0 || !strings.Contains(refused.Failure, "nothing was created") || !strings.Contains(refused.Failure, epicWhyExample) {
				t.Fatalf("outcome = %+v, %d created; want it refused naming the field with an example", refused, len(b.tracker.created))
			}
		})
	}
}

// Each check that keeps a piece out is named in the reply, and the item exists
// outside the epic.
func TestAPieceThatCannotJoinSaysWhichCheckStoppedIt(t *testing.T) {
	t.Parallel()
	operator := func(b whyBench) *epicscope.Operator {
		operator, err := epicscope.ForOperator(b.root, "yoyodyne")
		b.must(err)
		return operator.Knowing(epicprogress.Holding(b.root, "yoyodyne"))
	}
	elsewhere := strings.Replace(splitFirst, `"parent":"`+noteItem+`"`, `"parent":"yoyodyne-far"`, 1)
	for name, test := range map[string]struct {
		role   domain.AgentRole
		action string
		given  func(whyBench)
		says   string
	}{
		"the epic is not open": {domain.RoleDevelopmentManager, splitFirst, func(b whyBench) {
			_, err := operator(b).End(noteEpic, "done", noteFinished)
			b.must(err)
		}, "was in epic " + noteEpic + ", which is no longer open"},
		"it was made by none of the acts": {domain.RoleProductManager, strings.Replace(splitFirst, `"parent":"`+noteItem+`",`, "", 1), func(whyBench) {}, "was not made as a piece of an open epic"},
		"what it was made from is not in the epic": {domain.RoleDevelopmentManager, elsewhere, func(b whyBench) {
			b.tracker.items["yoyodyne-far"] = beads.WorkItem{ID: "yoyodyne-far", Title: "Far work", Status: "open"}
		}, "because yoyodyne-far, which it was made from, is in no open epic"},
		"the operator took out what it was made from": {domain.RoleDevelopmentManager, splitFirst, func(b whyBench) {
			_, err := operator(b).Remove(noteEpic, noteItem, "not needed", noteFinished)
			b.must(err)
		}, "was taken out of epic " + noteEpic + " by the operator"},
		"open work outside the epic could block it": {domain.RoleDevelopmentManager, splitFirst, func(b whyBench) {
			b.waitsOn = beads.WorkItem{ID: "yoyodyne-far", Title: "Far work", Status: "open"}
		}, "could be blocked by open work outside epic " + noteEpic + ", so it cannot be let in: Far work (yoyodyne-far)"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newWhyBench(t)
			test.given(b)
			made := b.act(test.role, test.action)
			if !made.Applied || len(b.tracker.created) != 1 || b.holds(madeItem) || !strings.Contains(made.Summary, "it did NOT join an epic") || !strings.Contains(made.Summary, test.says) {
				t.Errorf("outcome = %+v, in the epic %t; want it made, outside, saying %q", made, b.holds(madeItem), test.says)
			}
		})
	}
	// Where there is no room the decision is kept and the piece waits, created or not.
	full := newWhyBench(t)
	for at := range epicprogress.LeastMayJoin {
		full.must(full.progress.Join(noteEpic, epicprogress.Joined{WorkItemID: fmt.Sprintf("yoyodyne-k6p43.1.%d", at+20), From: noteItem, Judgment: "judge-1", Session: "session-1", At: noteFinished}))
	}
	made := full.act(domain.RoleDevelopmentManager, splitFirst)
	existing := full.decide(domain.RoleDevelopmentManager, "in")
	again := full.decide(domain.RoleDevelopmentManager, "in")
	for _, outcome := range []TrackerOutcome{made, existing, again} {
		if !outcome.Applied || !strings.Contains(outcome.Summary, "waits for room") || !strings.Contains(outcome.Summary, "is the most that may") {
			t.Errorf("outcome = %+v, want it decided in and waiting for room", outcome)
		}
	}
	if kept, _ := full.entry().Asked(madeItem); full.holds(madeItem) || full.holds(splitItem) || !kept.InsideWithoutRoom() || kept.Outcome.Why != insideWhy {
		t.Errorf("the record keeps %+v", kept.Outcome)
	}
	// The operator takes out a piece that exists, which no role then lets in.
	b := newWhyBench(t)
	b.decide(domain.RoleDevelopmentManager, "in")
	_, err := operator(b).Remove(noteEpic, splitItem, "not needed", noteFinished)
	b.must(err)
	if refused := b.decide(domain.RoleDevelopmentManager, "in"); refused.Applied || !strings.Contains(refused.Failure, "the operator took The second page ("+splitItem+") out of epic") {
		t.Errorf("outcome = %+v, want the operator's removal named", refused)
	}
}

func updateOf(item, more string) string {
	return `{"action":"update","id":"` + item + `",` + more + `"reason":"it reads better"}`
}

// Either role's edit of the text of a piece that joined says why it is still
// inside, whichever let it in, and another update of one needs no reason.
func TestAnEditOfAJoinedPieceSaysWhyItIsStillInside(t *testing.T) {
	t.Parallel()
	for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleDevelopmentManager} {
		for _, text := range []string{`"title":"The second page, shorter",`, `"description":"A shorter page.",`} {
			b := newWhyBench(t)
			b.decide(domain.RoleProductManager, "in")
			written := len(b.tracker.updates)
			refused := b.act(role, updateOf(splitItem, text))
			if refused.Applied || len(b.tracker.updates) != written || !strings.Contains(refused.Failure, "nothing was changed") || !strings.Contains(refused.Failure, epicWhyExample) {
				t.Fatalf("the %s's edit with no reason: %+v", role, refused)
			}
			for _, free := range []string{`"note":"a note",`, `"title":"The second page",`} {
				if outcome := b.act(role, updateOf(splitItem, free)); !outcome.Applied {
					t.Errorf("the %s's update that changes no text: %+v", role, outcome)
				}
			}
			edited := b.act(role, updateOf(splitItem, text+`"epic_why":"it still asks for the second page",`))
			if !edited.Applied || !strings.Contains(edited.Summary, "it is still inside epic "+noteEpic) {
				t.Fatalf("the %s's edit with its reason: %+v", role, edited)
			}
			change := b.tracker.updates[len(b.tracker.updates)-1].change
			now := b.tracker.items[splitItem]
			if change.Title != "" {
				now.Title = change.Title
			}
			now.Description = change.Description
			if asked, _ := b.entry().Asked(splitItem); b.view().TextWait(now) != "" || asked.Outcome.Role != role || asked.Outcome.Why != "it still asks for the second page" {
				t.Errorf("the edited piece waits (%q), kept as %+v", b.view().TextWait(now), asked.Outcome)
			}
		}
	}
	// A reason on an update that edits no joined piece is said to decide nothing.
	b := newWhyBench(t)
	if outcome := b.act(domain.RoleProductManager, updateOf(splitItem, `"title":"New","epic_why":"it is asked for",`)); !outcome.Applied || !strings.Contains(outcome.Summary, `"epic_why" decided nothing`) || b.in() {
		t.Errorf("outcome = %+v", outcome)
	}
}

// A program manager's edit is carried out and decides nothing, as an edit in the
// tracker by hand does: the piece starts nothing until the Lead Product Manager
// decides the new text.
func TestAnEditByAProgramManagerLeavesThePieceToTheLeadProductManager(t *testing.T) {
	t.Parallel()
	b := newWhyBench(t)
	b.decide(domain.RoleDevelopmentManager, "in")
	session := openTestSession(t, b.options(domain.RoleDevelopmentManager, "unused"))
	session.state.Role = domain.RoleProgramManager
	item := b.tracker.items[splitItem]
	outcome := &TrackerOutcome{Action: TrackerAction{Action: actionUpdate, ID: splitItem, Title: "A wider page"}, WorkItemID: splitItem, target: &item}
	if edit, refusal := session.pieceEdit(outcome, beads.WorkItemChange{Title: "A wider page"}); edit.epic != "" || refusal != "" {
		t.Fatalf("the edit is refused (%q) or decided (%+v)", refusal, edit)
	}
	outcome.Action.EpicWhy = "it is inside"
	if _, refusal := session.pieceEdit(outcome, beads.WorkItemChange{Title: "A wider page"}); !strings.Contains(refusal, "not yours to give") {
		t.Errorf("its reason is answered %q", refusal)
	}
	item.Title = "A wider page"
	if wait := b.view().TextWait(item); !strings.Contains(wait, "waits for the Lead Product Manager to decide it in or out") {
		t.Errorf("the edited piece waits saying %q", wait)
	}
}

// What the development manager let in is listed once at the start of the Lead
// Product Manager's next turn, with what it was made from and why.
func TestTheLeadProductManagerIsToldOnceOfWhatTheDevelopmentManagerLetIn(t *testing.T) {
	t.Parallel()
	b := newWhyBench(t)
	prompt := func(role domain.AgentRole) string {
		t.Helper()
		options := b.options(role, "Read.")
		triageSend(t, options)
		return options.Backend.(*fakeBackend).requests[0].Prompt
	}
	if strings.Contains(prompt(domain.RoleProductManager), letInHeading) {
		t.Error("the list is shown while nothing joined")
	}
	b.decide(domain.RoleDevelopmentManager, "in")
	if strings.Contains(prompt(domain.RoleDevelopmentManager), letInHeading) {
		t.Error("the development manager is shown the list")
	}
	want := "- The second page (" + splitItem + "), in epic " + noteEpic + ", made from Closing note on the document-tree epic (" + noteItem + "): the member asks for it\n"
	if first := prompt(domain.RoleProductManager); !strings.Contains(first, letInHeading) || !strings.Contains(first, want) {
		t.Fatalf("the turn does not list the piece as %q:\n%s", want, first)
	}
	if strings.Contains(prompt(domain.RoleProductManager), letInHeading) {
		t.Error("the list is shown twice")
	}
	// One the Lead Product Manager let in is no news.
	b = newWhyBench(t)
	b.decide(domain.RoleProductManager, "in")
	if strings.Contains(prompt(domain.RoleProductManager), letInHeading) {
		t.Error("the Lead Product Manager is told of their own decision")
	}
}

func (b whyBench) entry() epicprogress.Entry {
	entry, _ := b.view().Entry(b.naming())
	return entry
}
