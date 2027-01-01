package epicjoin

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
)

// What becomes of the pieces made to join an epic, with no provider call:
// docs/decisions/roles-decide-what-joins-an-epic.md.

func (b *bench) view() (epicprogress.View, epicscope.Epic) {
	b.t.Helper()
	record, err := epicscope.Read(b.root, product)
	b.must(err)
	view, err := epicprogress.Read(b.root, product, record)
	b.must(err)
	named, _ := record.Named(epic)
	return view, named
}

func (b *bench) leadDecides(id string) bool {
	b.t.Helper()
	view, named := b.view()
	return view.LeadDecides(named, b.read(id))
}

// rounds makes two rounds, as a restart between them would, and fails on any call.
func (b *bench) rounds() {
	b.t.Helper()
	before := len(b.requests)
	b.must(b.joiner().Round(b.t.Context()))
	b.must(b.joiner().Round(b.t.Context()))
	if calls := len(b.requests) - before; calls != 0 {
		b.t.Fatalf("the round made %d provider calls for a piece", calls)
	}
	if owed, err := b.joiner().Owed(b.t.Context()); err != nil || owed {
		b.t.Fatalf("after two rounds something is still owed: %t, %v", owed, err)
	}
}

func TestTheRoundMakesNoCallForANewASplitOrAnEditedPiece(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.admit(finding)
	b.admitBuildPiece(buildPiece, "Bound the retry loop")
	b.split(piece, member)
	const edited = "yoyodyne-ep.1.2"
	b.split(edited, member)
	b.decides(domain.RoleDevelopmentManager, true, edited)
	b.edit(edited, func(item *beads.WorkItem) { item.Description = "a wider text" })
	b.rounds()
	for _, id := range []string{finding, buildPiece, piece, edited} {
		if starts := b.starts(id) && b.waits(id) == ""; starts || !b.leadDecides(id) {
			t.Errorf("%s starts: %t, and the Lead Product Manager decides it: %t", id, starts, b.leadDecides(id))
		}
	}
	// A piece is hers once, whichever way she decides it.
	b.decides(domain.RoleProductManager, true, piece)
	b.decides(domain.RoleProductManager, false, finding)
	b.rounds()
	if b.leadDecides(piece) || b.leadDecides(finding) || !b.starts(piece) || b.starts(finding) {
		t.Errorf("after she decided they are hers still: %t, %t; they start: %t, %t", b.leadDecides(piece), b.leadDecides(finding), b.starts(piece), b.starts(finding))
	}
}

func TestEachPieceARecordAlreadyHoldsGetsItsOutcome(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		record      func(*bench)
		lead, start bool
	}{
		"judged inside":                  {record: func(b *bench) { b.split(piece, member); b.round() }, start: true},
		"judged outside":                 {record: func(b *bench) { b.says("outside"); b.split(piece, member); b.round() }, lead: true},
		"could not be told":              {record: func(b *bench) { b.says("cannot tell"); b.split(piece, member); b.round() }, lead: true},
		"asked about and never answered": {record: func(b *bench) { b.split(piece, member); b.sentAndLost() }, lead: true},
		"turned away and never judged": {record: func(b *bench) {
			b.fillFrom(otherMember)
			b.split(piece, member)
			b.round()
		}, lead: true},
		"judged inside and turned away": {record: func(b *bench) {
			b.fillFrom(otherMember)
			b.split(piece, member)
			b.turnedAway(piece)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			test.record(b)
			b.rounds()
			if b.leadDecides(piece) != test.lead || b.starts(piece) != test.start {
				t.Errorf("the Lead Product Manager decides it: %t, and it starts: %t; want %t and %t", b.leadDecides(piece), b.starts(piece), test.lead, test.start)
			}
			if kept, _ := b.entry().Asked(piece); kept.Outcome != nil && kept.Outcome.Role != "" {
				t.Errorf("the record says a role decided it: %+v", kept.Outcome)
			}
			if len(b.operatorQuestions())+len(b.findingQuestions())+len(b.unknownReports()) != 0 {
				t.Error("a round asked somebody about it")
			}
		})
	}
}

// His answer stands whichever it was: nobody is asked to decide the piece again.
func TestAnAnswerTheOperatorGaveStands(t *testing.T) {
	t.Parallel()
	for name, added := range map[string]bool{"added": true, "kept out": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			b.split(piece, member)
			b.outsideAndAnswered(piece, true)
			if len(b.operatorQuestions()) != 1 {
				t.Fatal("an earlier build did not ask him")
			}
			if added {
				_, err := b.operator().Add(epic, piece, b.now)
				b.must(err)
			} else {
				b.take(piece)
			}
			b.edit(piece, func(item *beads.WorkItem) { item.Description = "edited after he answered" })
			b.rounds()
			if b.leadDecides(piece) || b.starts(piece) != added {
				t.Errorf("she is asked to decide it: %t, and it starts: %t", b.leadDecides(piece), b.starts(piece))
			}
		})
	}
}
