package epicjoin

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// A build piece a member's design names: docs/designs/epic-mode-design.md,
// section 5, "A build piece a member's design names".

const (
	buildPiece = "yoyodyne-built"
	design     = "retry-design"
	designPath = "docs/designs/retry-design.md"
	landedAt   = "4a94b9fc33c7979a152b0f4f811a79a53115bd65"
	designText = "# Retries\n\n## Build pieces\n\n1. **Bound the retry loop.** Every loop stops after five tries.\n"
)

// admitBuildPiece is the Lead Product Manager admitting an item that carries out
// a build piece the member's landed design names, as the creating action
// records it.
func (b *bench) admitBuildPiece(id, name string) epicprogress.BuildPiece {
	b.t.Helper()
	b.item(id, "Admitted to the backlog by the Lead Product Manager in conversation chat-0a1b, after turn 9.")
	store, err := b.store()
	b.must(err)
	named := epicprogress.BuildPiece{Member: member, Document: design, Path: designPath, Commit: landedAt, Name: name}
	b.must(store.AdmitBuildPiece(epic, id, epicprogress.TextDigest(b.read(id)), named))
	return named
}

// documents is a joiner that reads the design at the commit the admission
// recorded, and nothing at any other.
func (b *bench) documents() Joiner {
	joiner := b.joiner()
	joiner.Document = func(_ context.Context, commit, path string) (string, error) {
		if commit != landedAt || path != designPath {
			return "", nil
		}
		return designText, nil
	}
	return joiner
}

func TestABuildPieceAskingForPartOfItsMemberJoinsAndCountsTowardTheTwelve(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.items = append(b.items, beads.WorkItem{ID: member, Title: "Make retries bounded", Description: "Every retry loop stops.", Status: "open"})
	b.admitBuildPiece(buildPiece, "Bound the retry loop")
	if b.starts(buildPiece) {
		t.Fatal("the build piece starts before it is judged")
	}
	b.must(b.documents().Round(context.Background()))
	b.wants(buildPiece, epicprogress.AnswerInside, true)
	joined := b.entry().Joined
	if len(joined) != 1 || joined[0].From != member || joined[0].Session != "session-1" || joined[0].Reason() != "because of the text" {
		t.Fatalf("it joined as %+v", joined)
	}
	request := b.requests[0]
	// The session is given the epic's description, the member's text and the
	// document at the commit recorded, never the design alone, and is told the
	// design never widens the epic.
	for _, want := range []string{"as it read when named", "Every retry loop stops.", "Every loop stops after five tries.", landedAt, design, "Bound the retry loop", "Text of " + buildPiece} {
		if !strings.Contains(request.Prompt, want) {
			t.Errorf("the judging session is not given %q:\n%s", want, request.Prompt)
		}
	}
	if request.System != buildPieceSystem || !strings.Contains(request.System, "never widens what the epic asks") || !strings.Contains(request.System, "You did not write the piece or the document") {
		t.Errorf("the judging session is told %q", request.System)
	}
	if len(b.findingQuestions()) != 0 || len(b.questions()) != 0 {
		t.Errorf("a build piece that joined asks somebody: %+v %+v", b.findingQuestions(), b.questions())
	}
	// A restart makes no second call.
	b.must(b.documents().Round(context.Background()))
	if owed, err := b.documents().Owed(context.Background()); err != nil || owed || len(b.requests) != 1 {
		t.Errorf("it was judged %d times and is owed: %t, %v", len(b.requests), owed, err)
	}
}

func TestABuildPieceAskingForMoreStartsNothingAndAsksTheOperatorOnce(t *testing.T) {
	t.Parallel()
	for _, answer := range []epicprogress.Answer{epicprogress.AnswerOutside, epicprogress.AnswerCannotTell} {
		t.Run(string(answer), func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			b.admitBuildPiece(buildPiece, "Bound the retry loop")
			b.says(string(answer))
			b.must(b.documents().Round(context.Background()))
			b.wants(buildPiece, answer, false)
			questions := b.findingQuestions()
			if len(questions) != 1 || len(b.questions()) != 0 {
				t.Fatalf("filed %+v to the operator and %+v to the Lead Product Manager", questions, b.questions())
			}
			asked := questions[0]
			for _, want := range []string{"`yoyo epic add " + epic + " " + buildPiece + "` puts it in", "`yoyo epic remove " + epic + " " + buildPiece + " --words \"<why>\"` keeps it out",
				design, member, "Bound the retry loop", "wrote neither it nor the document", "because of the text", "own-hold", "carries on"} {
				if !strings.Contains(asked.Message, want) {
					t.Errorf("the question does not say %q: %s", want, asked.Message)
				}
			}
			if b.entry().Pieces[0].Question != asked.ID {
				t.Errorf("the question is kept as %+v", b.entry().Pieces[0])
			}
			// A restart, her handling and an edit make no second call and no second
			// question.
			b.handles(asked.ID, false)
			b.edit(buildPiece, func(item *beads.WorkItem) { item.Description = "wider now" })
			b.must(b.documents().Round(context.Background()))
			b.must(b.documents().Round(context.Background()))
			if len(b.requests) != 1 || len(b.findingQuestions()) != 1 || b.owed() || b.starts(buildPiece) {
				t.Errorf("made %d calls and filed %d questions; owed: %t", len(b.requests), len(b.findingQuestions()), b.owed())
			}
		})
	}
}

// A stop after the call answered and before the answer was kept looks the call
// up after the restart, and makes no second one.
func TestABuildPieceJudgedBeforeARestartIsNotJudgedAgain(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.admitBuildPiece(buildPiece, "Bound the retry loop")
	stopped := b.documents()
	stopped.Progress = forgetful{stopped.Progress}
	if stopped.Round(context.Background()) == nil || b.starts(buildPiece) {
		t.Fatal("it was not stopped before the answer was kept")
	}
	b.must(b.documents().Round(context.Background()))
	b.wants(buildPiece, epicprogress.AnswerInside, true)
	if len(b.requests) != 1 {
		t.Errorf("%d calls were made", len(b.requests))
	}
}

func TestABuildPieceOverTheLimitAsksTheOperatorWithoutACall(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	for at := range epicprogress.LeastMayJoin {
		b.split(fmt.Sprintf("yoyodyne-ep.1.%d", at+1), member)
	}
	b.round()
	calls := len(b.requests)
	b.admitBuildPiece(buildPiece, "Bound the retry loop")
	b.must(b.documents().Round(context.Background()))
	b.wants(buildPiece, epicprogress.AnswerLimit, false)
	if len(b.requests) != calls || len(b.findingQuestions()) != 1 || !strings.Contains(b.findingQuestions()[0].Message, "12 pieces have joined the epic without the operator, and 12 is the most that may") {
		t.Errorf("made %d calls past the limit and asked %+v", len(b.requests)-calls, b.findingQuestions())
	}
}

// A build piece may wait on another of the same design's pieces that joined
// first; one waiting on a piece judged outside reaches open work outside the
// epic and does not join.
func TestABuildPieceMayWaitOnAPieceThatJoinedButNotOnOneJudgedOutside(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.admitBuildPiece(buildPiece, "Bound the retry loop")
	b.must(b.documents().Round(context.Background()))
	b.wants(buildPiece, epicprogress.AnswerInside, true)

	b.admitBuildPiece("yoyodyne-built2", "Bound the retry loop, second part")
	b.edit("yoyodyne-built2", func(item *beads.WorkItem) {
		item.Dependencies = []beads.Dependency{{ID: buildPiece, Type: beads.BlocksDependency}}
	})
	b.must(b.documents().Round(context.Background()))
	b.wants("yoyodyne-built2", epicprogress.AnswerInside, true)

	b.says(string(epicprogress.AnswerOutside))
	b.admitBuildPiece("yoyodyne-built3", "Bound the retry loop, third part")
	b.must(b.documents().Round(context.Background()))
	b.wants("yoyodyne-built3", epicprogress.AnswerOutside, false)
	b.says(string(epicprogress.AnswerInside))
	b.admitBuildPiece("yoyodyne-built4", "Bound the retry loop, fourth part")
	b.edit("yoyodyne-built4", func(item *beads.WorkItem) {
		item.Dependencies = []beads.Dependency{{ID: "yoyodyne-built3", Type: beads.BlocksDependency}}
	})
	calls := len(b.requests)
	b.must(b.documents().Round(context.Background()))
	asked := b.wants("yoyodyne-built4", epicprogress.AnswerOutside, false)
	if len(b.requests) != calls || strings.Join(asked.Outcome.Blocking, " ") != "yoyodyne-built3" {
		t.Errorf("made %d calls and kept it as %+v", len(b.requests)-calls, asked.Outcome)
	}
}

// The progress store refuses what the create action must refuse, and records one
// build piece of one document once.
func TestABuildPieceIsRecordedOnlyForAMemberOfAnOpenEpicAndOnce(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	store, err := b.store()
	b.must(err)
	named := epicprogress.BuildPiece{Member: member, Document: design, Path: designPath, Commit: landedAt, Name: "Bound the retry loop"}
	if err := store.MayAdmitBuildPiece("yoyodyne-other", named); err == nil {
		t.Error("an epic never named may be named by a build piece")
	}
	outside := named
	outside.Member = "yoyodyne-outside"
	if err := store.MayAdmitBuildPiece(epic, outside); err == nil || !strings.Contains(err.Error(), "neither a member") {
		t.Errorf("a build piece of an item outside the epic is refused with %v", err)
	}
	b.must(store.MayAdmitBuildPiece(epic, named))
	b.admitBuildPiece(buildPiece, "Bound the retry loop")
	again := named
	again.Name = "bound the  retry loop."
	if err := store.MayAdmitBuildPiece(epic, again); err == nil || !strings.Contains(err.Error(), "already admitted as "+buildPiece) {
		t.Errorf("a second item for the same build piece is refused with %v", err)
	}
	b.item("yoyodyne-second", "")
	if err := store.AdmitBuildPiece(epic, "yoyodyne-second", "digest", again); err == nil {
		t.Error("a second item was recorded for the same build piece")
	}
	_, err = b.operator().Remove(epic, member, "not this one", b.now)
	b.must(err)
	if err := store.MayAdmitBuildPiece(epic, epicprogress.BuildPiece{Member: member, Document: design, Path: designPath, Commit: landedAt, Name: "Another"}); err == nil || !strings.Contains(err.Error(), "took") {
		t.Errorf("a build piece of a member taken out is refused with %v", err)
	}
	_, err = b.operator().End(epic, "done with it", b.now)
	b.must(err)
	if err := store.MayAdmitBuildPiece(epic, named); err == nil {
		t.Error("an ended epic may be named by a build piece")
	}
	b.now = b.now.Add(time.Hour)
	_, err = b.operator().TurnOff()
	b.must(err)
	if err := store.MayAdmitBuildPiece(epic, named); err == nil || !strings.Contains(err.Error(), "epic mode is off") {
		t.Errorf("a build piece with epic mode off is refused with %v", err)
	}
}
