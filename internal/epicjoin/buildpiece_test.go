package epicjoin

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// A build piece a member's design names: docs/designs/epic-mode-design.md,
// section 5, "A build piece a member's design names".

const (
	buildPiece = "yoyodyne-built"
	design     = "retry-design"
	designPath = "docs/designs/retry-design.md"
	landedAt   = "4a94b9fc33c7979a152b0f4f811a79a53115bd65"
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
