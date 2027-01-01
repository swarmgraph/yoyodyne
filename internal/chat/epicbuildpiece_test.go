package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// fakeBuildPieces has "yoyodyne-ep" open with member "yoyodyne-ep.1", and records
// each build piece admitted, refusing a second of the same one.
type fakeBuildPieces struct {
	admitted []string
	pieces   []epicprogress.BuildPiece
}

func (f *fakeBuildPieces) MayAdmitBuildPiece(epic string, piece epicprogress.BuildPiece) error {
	switch {
	case epic != "yoyodyne-ep":
		return errors.New(epic + " is not an open epic the operator named")
	case piece.Member != "yoyodyne-ep.1":
		return errors.New(piece.Member + " is neither a member of epic " + epic + " nor a piece that joined it")
	}
	for _, admitted := range f.pieces {
		if admitted.Document == piece.Document && admitted.Name == piece.Name {
			return errors.New(piece.Describe() + " was already admitted")
		}
	}
	return nil
}

func (f *fakeBuildPieces) AdmitBuildPiece(epic, item, digest string, piece epicprogress.BuildPiece) error {
	f.admitted = append(f.admitted, epic+" "+item)
	f.pieces = append(f.pieces, piece)
	return nil
}

// designPaths is a generated project's document store that says where each
// design named here is filed.
type designPaths struct {
	Documents
	paths map[string]string
}

func (d designPaths) WritePath(write artifact.Write) (string, error) {
	if path, found := d.paths[write.ID]; found {
		return path, nil
	}
	return "", errors.New("no artifact " + write.ID + " is recorded")
}

const buildPieceAction = `{"action":"create","kind":"feature","title":"Bound the retry loop","description":"Make it stop after five tries.","goal":"` + theGoal +
	`","epic_build_piece":{"epic":"yoyodyne-ep","member":"yoyodyne-ep.1","document":"retry-design","piece":"Bound the retry loop"},"epic_why":"the member asks for it","reason":"the design names it"}`

const retryDesign = "# Retries\n\n## Build pieces\n\n1. **Bound the retry loop.** Every loop stops after five tries.\n"

// admitBuildPiece runs one creation in a conversation of the role, over a target
// branch holding the retry design and the unlanded design.
func admitBuildPiece(t *testing.T, role domain.AgentRole, action string, pieces EpicBuildPieces) (TrackerOutcome, *fakeTracker) {
	t.Helper()
	tracker := &fakeTracker{}
	options := testOptions(t, &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Admitting it.", action)},
		{SessionID: "session-1", FinalText: "Admitted."},
	}})
	options.Tracker = tracker
	options.Goals = recordedGoals(theGoal)
	options.Role, options.Agent = role, string(role)
	options.Documents = designPaths{Documents: artifact.StoreFor(t.TempDir(), config.Product{
		Specifications: config.DefaultSpecifications, Designs: config.DefaultDesigns, Decisions: config.DefaultDecisions, Invariants: config.DefaultInvariants,
	}), paths: map[string]string{"retry-design": "docs/designs/retry-design.md", "unlanded-design": "docs/designs/unlanded-design.md"}}
	options.DocumentLandings = &fakeLandings{repository: "the project's repository", commit: landedCommit, target: map[string]string{"docs/designs/retry-design.md": retryDesign}}
	options.EpicBuildPieces = pieces
	reply, err := openTestSession(t, options).Send(context.Background(), "Go on.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.Actions) == 0 {
		return TrackerOutcome{}, tracker
	}
	return reply.Actions[0], tracker
}

// The Lead Product Manager's admission naming a build piece of a member's landed
// design creates the item, with no parent, and records it with the commit of the
// target branch the document was read at.
func TestABuildPieceOfALandedDesignIsRecordedForItsJudgment(t *testing.T) {
	t.Parallel()
	pieces := &fakeBuildPieces{}
	outcome, tracker := admitBuildPiece(t, domain.RoleProductManager, buildPieceAction, pieces)
	if !outcome.Applied || len(tracker.created) != 1 || tracker.created[0].Parent != "" || !strings.Contains(outcome.Summary, `the build piece "Bound the retry loop" of retry-design, for member yoyodyne-ep.1 in epic yoyodyne-ep`) {
		t.Fatalf("outcome %#v, created %#v", outcome, tracker.created)
	}
	want := epicprogress.BuildPiece{Member: "yoyodyne-ep.1", Document: "retry-design", Path: "docs/designs/retry-design.md", Commit: landedCommit, Name: "Bound the retry loop"}
	if len(pieces.admitted) != 1 || pieces.admitted[0] != "yoyodyne-ep yoyodyne-1" || pieces.pieces[0] != want {
		t.Fatalf("admitted %v as %+v", pieces.admitted, pieces.pieces)
	}
}

// It is refused before anything is created for an epic that is
// not open, a member not in it, a document not on the target branch or not
// writing that build piece, a build piece already admitted, and where nothing can
// record it; and refused whole beside a finding or a check, or under a parent.
func TestABuildPieceThatCannotBeJudgedIsRefused(t *testing.T) {
	t.Parallel()
	admitted := &fakeBuildPieces{pieces: []epicprogress.BuildPiece{{Document: "retry-design", Name: "Bound the retry loop"}}}
	for name, test := range map[string]struct {
		role   domain.AgentRole
		action string
		pieces EpicBuildPieces
		says   string
	}{
		"not open":           {domain.RoleProductManager, strings.Replace(buildPieceAction, `"epic":"yoyodyne-ep"`, `"epic":"yoyodyne-closed"`, 1), &fakeBuildPieces{}, "is not an open epic"},
		"not a member":       {domain.RoleProductManager, strings.Replace(buildPieceAction, `"member":"yoyodyne-ep.1"`, `"member":"yoyodyne-9"`, 1), &fakeBuildPieces{}, "neither a member"},
		"not landed":         {domain.RoleProductManager, strings.Replace(buildPieceAction, `"document":"retry-design"`, `"document":"unlanded-design"`, 1), &fakeBuildPieces{}, "is not on the target branch main"},
		"unknown document":   {domain.RoleProductManager, strings.Replace(buildPieceAction, `"document":"retry-design"`, `"document":"no-design"`, 1), &fakeBuildPieces{}, "is not one the harness knows"},
		"not that piece":     {domain.RoleProductManager, strings.Replace(buildPieceAction, `"piece":"Bound the retry loop"`, `"piece":"Rewrite the scheduler"`, 1), &fakeBuildPieces{}, "does not write a build piece called"},
		"admitted already":   {domain.RoleProductManager, buildPieceAction, admitted, "was already admitted"},
		"nothing records it": {domain.RoleProductManager, buildPieceAction, nil, "no record of the epics' progress"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			outcome, tracker := admitBuildPiece(t, test.role, test.action, test.pieces)
			if outcome.Applied || len(tracker.created) != 0 || !strings.Contains(outcome.Failure, test.says) {
				t.Fatalf("outcome %#v, created %d; want refused saying %q", outcome, len(tracker.created), test.says)
			}
		})
	}
	for _, action := range []string{
		strings.Replace(buildPieceAction, `"epic_build_piece"`, `"epic_finding":"yoyodyne-ep","report":"`+foundReport+`","epic_build_piece"`, 1),
		strings.Replace(buildPieceAction, `"epic_build_piece"`, `"epic_check":"check-1","epic_build_piece"`, 1),
		strings.Replace(buildPieceAction, `"epic_build_piece"`, `"parent":"yoyodyne-ep","epic_build_piece"`, 1),
		strings.Replace(buildPieceAction, `"piece":"Bound the retry loop"`, `"piece":" "`, 1),
	} {
		pieces := &fakeBuildPieces{}
		if outcome, tracker := admitBuildPiece(t, domain.RoleProductManager, action, pieces); outcome.Applied || len(tracker.created) != 0 || len(pieces.admitted) != 0 {
			t.Errorf("%s was carried out: %#v", action, outcome)
		}
	}
}

// Only the Lead Product Manager's creation takes the field; the development
// manager reaches the same piece by splitting the member.
func TestOnlyTheLeadProductManagerAdmitsABuildPiece(t *testing.T) {
	t.Parallel()
	session := &Session{}
	session.options.EpicBuildPieces = &fakeBuildPieces{}
	action := TrackerAction{EpicBuildPiece: &EpicBuildPiece{Epic: "yoyodyne-ep", Member: "yoyodyne-ep.1", Document: "retry-design", Piece: "Bound the retry loop"}}
	for _, role := range []domain.AgentRole{domain.RoleDevelopmentManager, domain.RoleArchitect} {
		session.state.Role = role
		if _, refusal := session.mayAdmitBuildPiece(context.Background(), action); !strings.Contains(refusal, "only the Lead Product Manager") {
			t.Errorf("%s's creation is answered %q", role, refusal)
		}
	}
}
