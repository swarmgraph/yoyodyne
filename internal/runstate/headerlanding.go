package runstate

// The weekly header landing (docs/designs/design-document-upkeep.md, section
// 5): once a week the harness lands one change that moves checked_at, in the
// header of every document its record of document checks says was still true
// at a later commit, to that commit. The run is the harness's own: no role
// wrote the change, no conversation holds it, nothing is confirmed, and no
// document's revision log gains an entry. It is still checked with the
// document checks and reviewed independently, and it is counted against the
// document landings, never a developer slot.

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

// MaxHeaderMoves bounds how many documents one weekly header landing moves,
// and MaxHeaderFieldBytes each document id and path it records.
const (
	MaxHeaderMoves      = 500
	MaxHeaderFieldBytes = 1024
)

// HeaderLanding is what one weekly header landing is for: the week it was
// made in, the target branch commit it was worked out at, and each header it
// moves.
type HeaderLanding struct {
	// Week is the Monday the week began, as the week's budget for document
	// upkeep counts it, and names the landing: there is one a week.
	Week time.Time `json:"week"`
	// TargetCommit is the target branch commit the moves were worked out at.
	TargetCommit string       `json:"target_commit"`
	Moves        []HeaderMove `json:"moves"`
}

// HeaderMove is one document's checked_at moved from one commit to a later
// one, where the record of document checks found it still true.
type HeaderMove struct {
	DocumentID string `json:"document_id"`
	Path       string `json:"path"`
	From       string `json:"from"`
	To         string `json:"to"`
}

// RunID is the run that makes the week's landing. A week has one, so a landing
// handed back is not made again until the next week's.
func (l HeaderLanding) RunID() string {
	sum := sha256.Sum256([]byte("document headers\x00" + l.Week.UTC().Format(time.RFC3339)))
	return fmt.Sprintf("run-%x", sum[:16])
}

// WorkItemID is the bookkeeping item the run is recorded under: its own run
// identifier, as a document run's is, which no item the tracker holds can be.
func (l HeaderLanding) WorkItemID() string { return l.RunID() }

// Paths is every file the landing may change, in the order of its moves.
func (l HeaderLanding) Paths() []string {
	paths := make([]string, 0, len(l.Moves))
	for _, move := range l.Moves {
		paths = append(paths, move.Path)
	}
	return paths
}

// Move is the move of the document at file, and false where the landing moves
// none there.
func (l HeaderLanding) Move(file string) (HeaderMove, bool) {
	for _, move := range l.Moves {
		if move.Path == file {
			return move, true
		}
	}
	return HeaderMove{}, false
}

// Validate refuses a landing that names no week, no target commit, no move, a
// move that is not to a different full commit, or one file twice.
func (l HeaderLanding) Validate() error {
	if l.Week.IsZero() {
		return errors.New("a weekly header landing names the week it was made in")
	}
	if !commitPattern.MatchString(l.TargetCommit) {
		return fmt.Errorf("a weekly header landing's target commit must be a full commit hash, not %q", l.TargetCommit)
	}
	if len(l.Moves) == 0 || len(l.Moves) > MaxHeaderMoves {
		return fmt.Errorf("a weekly header landing moves between 1 and %d headers, not %d", MaxHeaderMoves, len(l.Moves))
	}
	var seen []string
	for _, move := range l.Moves {
		clean := path.Clean(move.Path)
		switch {
		case strings.TrimSpace(move.DocumentID) == "":
			return errors.New("each header a weekly header landing moves names its document")
		case len(move.DocumentID) > MaxHeaderFieldBytes || len(move.Path) > MaxHeaderFieldBytes:
			return fmt.Errorf("a weekly header landing records a document id and path of at most %d bytes each", MaxHeaderFieldBytes)
		case move.Path == "" || clean != move.Path || path.IsAbs(clean) || strings.HasPrefix(clean, "../"):
			return fmt.Errorf("the header of %s is moved in a repository path, not %q", move.DocumentID, move.Path)
		case slices.Contains(seen, move.Path):
			return fmt.Errorf("a weekly header landing moves the header of %s once", move.Path)
		case !commitPattern.MatchString(move.From) || !commitPattern.MatchString(move.To):
			return fmt.Errorf("the header of %s is moved between full commit hashes", move.Path)
		case move.From == move.To:
			return fmt.Errorf("the header of %s is already checked at %s", move.Path, move.To)
		}
		seen = append(seen, move.Path)
	}
	return nil
}

// HoldsHeaderLanding reports a weekly header landing in flight. It holds one
// of the document landings (HoldsDocumentLanding), never a developer slot.
func (s State) HoldsHeaderLanding() bool {
	return s.Status.InFlight() && s.Headers != nil
}
