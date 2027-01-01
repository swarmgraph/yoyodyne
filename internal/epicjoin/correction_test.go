package epicjoin

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
)

const correcting = "yoyodyne-ep.3"

// checked is a check of the whole epic that found something missing, so one
// correction is owed for it.
func (b *bench) checked(id string) {
	b.t.Helper()
	store, err := b.store()
	b.must(err)
	record, err := epicscope.Read(b.root, product)
	b.must(err)
	named, _ := record.Named(epic)
	naming := epicprogress.Of(named)
	_, err = store.CallWhileOpen(naming, id, "the check", func() (string, epicprogress.Looked, error) { return "", epicprogress.NotSent, nil },
		func() (string, error) { return "made", nil })
	b.must(err)
	_, err = store.Checked(naming, epicprogress.Check{ID: id, Commit: "0f35eeff1e4a", Findings: []epicprogress.Finding{{Asks: "the second thing", Answer: epicprogress.NotMet, Says: "nothing reads it"}}})
	b.must(err)
}

// corrected is a piece the development manager wrote under the epic and the
// harness linked to the check, with no note on it yet.
func (b *bench) corrected(id, check string) {
	b.t.Helper()
	store, err := b.store()
	b.must(err)
	_, err = store.Correcting(epic, check, id)
	b.must(err)
	b.split(id, epic)
}

// A note of the fixed form that no owed correction matches makes nothing join, and
// a piece written under the epic that names no check is not a correction.
func TestANoteNoCorrectionMatchesMakesNothingJoin(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.checked("check-1")
	record, err := epicscope.Read(b.root, product)
	b.must(err)
	view, err := epicprogress.Read(b.root, product, record)
	b.must(err)
	named, _ := record.Named(epic)
	entry, _ := view.Entry(epicprogress.Of(named))
	b.split("yoyodyne-claims", epic)
	b.items[len(b.items)-1].Notes += "\n\n" + epicprogress.CorrectionNote(epic, entry.Checks[0])
	b.split("yoyodyne-names-nothing", epic)
	if owed, err := b.joiner().Owed(context.Background()); err != nil || owed {
		t.Fatalf("owed %t, %v, want nothing owed", owed, err)
	}
	b.rounds()
	for _, id := range []string{"yoyodyne-claims", "yoyodyne-names-nothing"} {
		if _, asked := b.entry().Asked(id); asked || b.starts(id) || len(b.requests) != 0 {
			t.Errorf("%s was asked about (%t) or starts (%t)", id, asked, b.starts(id))
		}
	}
}

// A correcting piece is told apart by the owed correction that names it, a check's
// or a review comment's, and not by its notes: it is noted once, recorded as made
// from that correction, and the Lead Product Manager decides it where no role has.
func TestACorrectingPieceIsNotedOnceAndRecordedFromItsCorrection(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		owe  func(*bench)
		from string
		note []string
	}{
		"a check": {from: epicprogress.FromCheck("check-1"), note: []string{"check-1", "0f35eeff1e4a"}, owe: func(b *bench) {
			b.checked("check-1")
			b.corrected(correcting, "check-1")
		}},
		"a review comment": {from: epicprogress.FromComment("comment-21"), note: []string{"review comment comment-21 on merged pull request #7"}, owe: func(b *bench) {
			store, err := b.store()
			b.must(err)
			_, _, err = store.MergedCommentRead(epicprogress.Of(b.recordEpic()), epicprogress.Comment{ID: "comment-21", Member: member, PullRequest: 7}, "teammate said: the flag still has the old name")
			b.must(err)
			_, err = store.CorrectingComment(epic, "comment-21", correcting)
			b.must(err)
			b.split(correcting, epic)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			test.owe(b)
			var noted []string
			joiner := b.joiner()
			joiner.Note = func(_ context.Context, item, note string) error { noted = append(noted, item+": "+note); return nil }
			b.owes(joiner, true)
			b.must(joiner.Round(context.Background()))
			b.must(joiner.Round(context.Background()))
			if len(noted) != 1 || !strings.HasPrefix(noted[0], correcting) {
				t.Fatalf("noted %q, want one note on the piece", noted)
			}
			for _, says := range test.note {
				if !strings.Contains(noted[0], says) {
					t.Errorf("the note does not say %q: %s", says, noted[0])
				}
			}
			asked, _ := b.entry().Asked(correcting)
			if asked.From != test.from || asked.Outcome != nil || b.starts(correcting) || !b.leadDecides(correcting) || len(b.requests) != 0 {
				t.Errorf("recorded as %+v after %d calls, and it starts: %t", asked, len(b.requests), b.starts(correcting))
			}
			b.owes(joiner, false)
		})
	}
}
