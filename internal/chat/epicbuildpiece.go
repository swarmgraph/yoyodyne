package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/buildpieces"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// EpicBuildPiece is what a creation names when the Lead Product Manager admits,
// while epic mode is on, an item that carries out one build piece a member's
// landed design or ruling names: the open epic, the member, the document by its
// identifier, and the build piece by its name as the document writes it. A
// reviewer session that wrote neither the item nor the document judges whether
// the epic already asks for it, and it joins where it does or where she
// decides it in
// (docs/designs/epic-mode-design.md, section 5, "A build piece a member's design
// names").
type EpicBuildPiece struct {
	Epic     string `json:"epic"`
	Member   string `json:"member"`
	Document string `json:"document"`
	Piece    string `json:"piece"`
}

// EpicBuildPieces is where such a build piece is checked and recorded. It is
// satisfied by *epicprogress.Store, and a conversation without one refuses a
// creation naming a build piece.
type EpicBuildPieces interface {
	// MayAdmitBuildPiece is why no item may be admitted for the build piece, and
	// nil where epic mode is on, the epic is open, the member is in it, and no item
	// was admitted for that build piece already.
	MayAdmitBuildPiece(epic string, piece epicprogress.BuildPiece) error
	// AdmitBuildPiece records the created item as that build piece.
	AdmitBuildPiece(epic, item, digest string, piece epicprogress.BuildPiece) error
}

// epicBuildPieceProblems refuses a creation naming a build piece that cannot be
// read as one: all four parts are named, and it is no finding, correction, or
// item under another.
func (a TrackerAction) epicBuildPieceProblems() []error {
	named := a.EpicBuildPiece
	if named == nil {
		return nil
	}
	var problems []error
	for _, part := range []struct{ name, value string }{{"epic", named.Epic}, {"member", named.Member}, {"document", named.Document}} {
		switch value := strings.TrimSpace(part.value); {
		case value == "":
			problems = append(problems, fmt.Errorf("epic_build_piece: %q is required", part.name))
		case strings.ContainsAny(value, " \t\r\n"):
			problems = append(problems, fmt.Errorf("epic_build_piece: %s %q is not an identifier; name it exactly as status or the document shows it", part.name, value))
		}
	}
	if strings.TrimSpace(named.Piece) == "" {
		problems = append(problems, errors.New(`epic_build_piece: "piece" is required, the build piece's name as the document writes it`))
	}
	if strings.TrimSpace(a.EpicFinding) != "" || strings.TrimSpace(a.EpicCheck) != "" || strings.TrimSpace(a.EpicComment) != "" {
		problems = append(problems, errors.New("epic_build_piece: a build piece is no finding and corrects no check or review comment, so it names none of them"))
	}
	if a.parent() != "" {
		problems = append(problems, errors.New(`epic_build_piece: a build piece is created on its own, so leave out "parent"`))
	}
	return problems
}

// mayAdmitBuildPiece is why a creation naming a build piece is refused before
// anything is created, and empty where it may go ahead or names none. Where it may,
// it answers the build piece as its record keeps it: with the document's path and
// the commit of the target branch it was read at, which the judgment is given the
// document at.
func (s *Session) mayAdmitBuildPiece(ctx context.Context, action TrackerAction) (epicprogress.BuildPiece, string) {
	named := action.EpicBuildPiece
	if named == nil {
		return epicprogress.BuildPiece{}, ""
	}
	epic := strings.TrimSpace(named.Epic)
	piece := epicprogress.BuildPiece{Member: strings.TrimSpace(named.Member), Document: strings.TrimSpace(named.Document), Name: strings.Join(strings.Fields(named.Piece), " ")}
	refused := func(why string) (epicprogress.BuildPiece, string) {
		return epicprogress.BuildPiece{}, "refused, and nothing was created: " + why + `. Leave "epic_build_piece" out to admit it as a suggestion, which starts nothing`
	}
	switch {
	case s.state.Role != domain.RoleProductManager:
		return epicprogress.BuildPiece{}, "only the Lead Product Manager admits a build piece a member's design names; the development manager reaches it by splitting the member"
	case s.options.EpicBuildPieces == nil:
		return refused("no record of the epics' progress is wired to this conversation, so no build piece can be judged for joining an epic")
	case s.options.Documents == nil || s.options.DocumentLandings == nil:
		return refused("nothing is wired to this conversation to read the target branch, so whether the document is on it cannot be told")
	}
	// The cheap refusals that need no repository come first.
	if err := s.options.EpicBuildPieces.MayAdmitBuildPiece(epic, piece); err != nil {
		return refused(singleLine(err.Error(), maxTrackerFailureBytes))
	}
	path, err := s.options.Documents.WritePath(artifact.Write{Action: artifact.WriteRevise, ID: piece.Document})
	if err != nil {
		return refused("the document " + piece.Document + " is not one the harness knows: " + singleLine(err.Error(), maxTrackerFailureBytes))
	}
	file, err := s.options.DocumentLandings.OnTarget(ctx, path)
	switch {
	case err != nil:
		return refused("whether " + path + " is on the target branch could not be read: " + singleLine(err.Error(), maxTrackerFailureBytes))
	case !file.Found:
		return refused(fmt.Sprintf("%s, where %s is filed, is not on the target branch %s at %s, so it has not landed", path, piece.Document, file.Branch, file.Commit))
	case !strings.Contains(buildpieces.Words(string(file.Content)), buildpieces.Words(piece.Name)):
		return refused(fmt.Sprintf("%s as the target branch holds it does not write a build piece called %q; name it as the document writes it", piece.Document, piece.Name))
	}
	piece.Path, piece.Commit = path, file.Commit
	return piece, ""
}

// linkBuildPiece records the created item as the build piece its creation named,
// and says how that went in the words reported for the creation. Where the record
// cannot be written the item stands as a suggestion and starts nothing.
func (s *Session) linkBuildPiece(action TrackerAction, created beads.WorkItem, piece epicprogress.BuildPiece) string {
	if action.EpicBuildPiece == nil || s.options.EpicBuildPieces == nil || piece.Commit == "" {
		return ""
	}
	epic := strings.TrimSpace(action.EpicBuildPiece.Epic)
	authored := created
	authored.Title, authored.Description = strings.TrimSpace(action.Title), strings.TrimSpace(action.Description)
	if err := s.options.EpicBuildPieces.AdmitBuildPiece(epic, created.ID, epicprogress.TextDigest(authored), piece); err != nil {
		return fmt.Sprintf(", and it was NOT recorded as %s, so it starts nothing and nobody is asked: %s", piece.Describe(), singleLine(err.Error(), maxTrackerFailureBytes))
	}
	return fmt.Sprintf(", as %s in epic %s: a reviewer session that wrote neither it nor the document judges whether the epic already asks for it, and it joins only then or where the Lead Product Manager decides it in with \"epic-piece\"; otherwise the harness asks the operator whether to add it", piece.Describe(), epic)
}
