package chat

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/home"
)

const splitItem = "yoyodyne-k6p43.1.1"

// pieceBench is a named epic with a piece the development manager split from its
// member, decided through the real progress store.
type pieceBench struct {
	*noFileBench
	landed string
	// waitsOn is what the piece decided about waits on, where it names an item.
	waitsOn beads.WorkItem
}

func newPieceBench(t *testing.T) *pieceBench {
	t.Helper()
	b := &pieceBench{noFileBench: newNoFileBench(t, closingNote("open"))}
	b.tracker.items[splitItem] = beads.WorkItem{ID: splitItem, Title: "The second page", Status: "open", CreatedAt: noteFinished,
		Notes: "Created under " + noteItem + ", decomposing it by the development manager in conversation chat-9, after turn 3.\n\nReason: smaller"}
	return b
}

func (b *pieceBench) DecidePiece(_ context.Context, decision epicprogress.Decision) (epicprogress.Settled, error) {
	decision.Items = func() ([]beads.WorkItem, error) {
		item := decision.Item
		if b.waitsOn.ID != "" {
			item.Dependencies = []beads.Dependency{{IssueID: item.ID, ID: b.waitsOn.ID, Type: beads.BlocksDependency}}
		}
		return []beads.WorkItem{item, b.waitsOn}, nil
	}
	decision.Landed = func() (string, error) { return b.landed, nil }
	return b.progress.DecidePiece(decision)
}

func (b *pieceBench) LetIn(item string) (string, error)         { return b.progress.LetIn(item) }
func (b *pieceBench) ToList() ([]epicprogress.ToList, error)    { return b.progress.ToList() }
func (b *pieceBench) Listed(pieces []epicprogress.ToList) error { return b.progress.Listed(pieces) }

func (b *pieceBench) decide(role domain.AgentRole, decision string) TrackerOutcome {
	b.t.Helper()
	options := triageOptions(b.t, b.tracker, nil, trackerReply("Deciding it.", `{"action":"epic-piece","id":"`+splitItem+`","decision":"`+decision+`","reason":"the member asks for it"}`))
	options.Role, options.Agent = role, string(role)
	options.Reports, options.EpicPieces = &fakeReports{}, b
	reply := triageSend(b.t, options)
	if len(reply.Actions) != 1 {
		b.t.Fatalf("actions = %+v, want one", reply.Actions)
	}
	return reply.Actions[0]
}

func (b *pieceBench) in() bool {
	b.t.Helper()
	record, err := epicscope.Read(b.root, "yoyodyne")
	if err != nil {
		b.t.Fatal(err)
	}
	view, err := epicprogress.Read(b.root, "yoyodyne", record)
	if err != nil {
		b.t.Fatal(err)
	}
	return len(view.Holders(splitItem)) == 1
}

// Each role decides the piece with the action, and the piece, by its title and
// identifier, the decision and the reason are on the item's notes and in the reply.
func TestTheTwoRolesDecideAPieceOfAnEpic(t *testing.T) {
	t.Parallel()
	for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleDevelopmentManager} {
		b := newPieceBench(t)
		let := b.decide(role, "in")
		if !let.Applied || !b.in() || !strings.Contains(let.Summary, "The second page ("+splitItem+"), made from "+noteItem+", is in epic "+noteEpic) {
			t.Fatalf("the %s letting it in: %+v", role, let)
		}
		again := b.decide(role, "in")
		if !again.Applied || !strings.HasPrefix(again.Summary, "nothing was changed: ") || len(b.tracker.updates) != 1 {
			t.Errorf("the %s repeating it: %+v, %d notes", role, again, len(b.tracker.updates))
		}
		stopped := b.decide(role, "out")
		if !stopped.Applied || b.in() || !strings.Contains(stopped.Summary, "can be delivered without it") {
			t.Errorf("the %s stopping it: %+v", role, stopped)
		}
		if last := b.tracker.updates[len(b.tracker.updates)-1].change.AppendNotes; !strings.Contains(last, "Stopped, as out of epic "+noteEpic+" by the "+RoleTitle(role)) || !strings.Contains(last, "Reason: the member asks for it") {
			t.Errorf("the note is %q", last)
		}
		record, err := os.ReadFile(filepath.Join(home.ProductDirectory(b.root, "yoyodyne"), "epic-progress.json"))
		if err != nil || !strings.Contains(string(record), `"role": "`+string(role)+`"`) || !strings.Contains(string(record), `"session": "conversation chat-`) {
			t.Errorf("the record does not keep who decided and where (%v):\n%s", err, record)
		}
	}
}

func TestARefusedDecisionSaysWhichRuleStoppedItAndNotesNothing(t *testing.T) {
	t.Parallel()
	b := newPieceBench(t)
	b.decide(domain.RoleDevelopmentManager, "in")
	b.landed = "is in the merge queue, from run run-1"
	wants := func(outcome TrackerOutcome, says string) {
		t.Helper()
		if outcome.Applied || !strings.Contains(outcome.Failure, "nothing was changed") || !strings.Contains(outcome.Failure, "The second page ("+splitItem+")") || !strings.Contains(outcome.Failure, says) {
			t.Errorf("outcome = %+v, want a refusal saying %q", outcome, says)
		}
	}
	wants(b.decide(domain.RoleProductManager, "out"), "cannot be stopped, because its change is in the merge queue")
	b.landed = ""
	b.decide(domain.RoleProductManager, "out")
	wants(b.decide(domain.RoleDevelopmentManager, "in"), "only the Lead Product Manager can let it in")
	operator, err := epicscope.ForOperator(b.root, "yoyodyne")
	if err == nil {
		_, err = operator.Knowing(epicprogress.Holding(b.root, "yoyodyne")).Remove(noteEpic, splitItem, "not needed", noteFinished.Add(time.Hour))
	}
	if err != nil {
		t.Fatal(err)
	}
	wants(b.decide(domain.RoleProductManager, "in"), "only the operator can put it back")
	if len(b.tracker.updates) != 2 || b.in() {
		t.Errorf("%d notes, in %t; want only the two decisions carried out", len(b.tracker.updates), b.in())
	}
}

func TestOnlyTheTwoRolesMayDecideAPieceAndOnlyInOrOut(t *testing.T) {
	t.Parallel()
	for _, role := range ConversationalRoles() {
		authority, _ := AuthorityFor(role)
		if may := authority.MayAct(actionEpicPiece); may != (role == domain.RoleProductManager || role == domain.RoleDevelopmentManager) {
			t.Errorf("the %s may decide a piece = %t", role, may)
		}
		if names := strings.Contains(authority.Contract, `"action":"epic-piece"`); names != authority.MayAct(actionEpicPiece) {
			t.Errorf("the %s is told of the action: %t", role, names)
		}
	}
	for decision, valid := range map[string]bool{"in": true, "out": true, "": false, "maybe": false} {
		if problems := (TrackerAction{Action: actionEpicPiece, ID: splitItem, Decision: decision}).epicPieceProblems(); (len(problems) == 0) != valid {
			t.Errorf("decision %q: %v", decision, problems)
		}
	}
}
