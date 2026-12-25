package epicprogress

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/buildpieces"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A build piece a member's landed design or ruling names, admitted by the Lead
// Product Manager while epic mode is on, is the fifth act that may let a new piece
// join. It is judged by a reviewer session that wrote neither the item nor the
// document, against the epic's description and the members' texts, with the
// document at the commit recorded here: the document says which piece this is,
// and never widens what the epic asks. Joining and the operator's question are as
// for a finding. docs/designs/epic-mode-design.md, section 5, "A build piece a
// member's design names", states the rule.

// BuildPiece is what an admitted build piece's record names: the member whose
// design or ruling names it, the document by its identifier and the path it was
// read from, the commit of the target branch it was read at when the item was
// created, and the piece by its name as the document writes it.
type BuildPiece struct {
	Member   string `json:"member"`
	Document string `json:"document"`
	Path     string `json:"path"`
	Commit   string `json:"commit"`
	Name     string `json:"name"`
}

func (b *BuildPiece) valid() bool {
	return b == nil || beads.ValidIssueID(b.Member) && strings.TrimSpace(b.Document) != "" && strings.TrimSpace(b.Path) != "" &&
		strings.TrimSpace(b.Commit) != "" && strings.TrimSpace(b.Name) != ""
}

// same reports a record of the same build piece of the same document, whatever
// the punctuation and spacing of its name.
func (b *BuildPiece) same(other BuildPiece) bool {
	return b != nil && strings.TrimSpace(b.Document) == strings.TrimSpace(other.Document) && buildpieces.Words(b.Name) == buildpieces.Words(other.Name)
}

// Describe is the build piece as status and the operator's question name it.
func (b BuildPiece) Describe() string {
	return fmt.Sprintf("the build piece %q of %s, for member %s", b.Name, b.Document, b.Member)
}

// Admitted reports a piece whose record names the act that admitted it, a finding
// or a build piece, rather than a piece the harness found split from a member or
// owed by a correction. Such a piece that does not join by its first judgment is
// the operator's question, and is never judged again.
func (p Piece) Admitted() bool { return p.Finding != "" || p.Build != nil }

// WhyNotJoined is why an admitted piece did not join, in the words the operator
// is asked in and status shows.
func (p Piece) WhyNotJoined() string {
	if p.Outcome == nil {
		return ""
	}
	if p.Build != nil {
		return p.Outcome.why("a reviewer that wrote neither it nor the document")
	}
	return p.Outcome.FindingWhy()
}

// MayAdmitBuildPiece is why a creation may not name the build piece, and nil where
// it may: epic mode is on, the epic is open and its progress can be read, the
// member is a member or a joined piece of it that the operator did not take out,
// and no item was admitted for the same build piece of the same document. Whether
// the document is on the target branch is the caller's to read.
func (s *Store) MayAdmitBuildPiece(epic string, piece BuildPiece) error {
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil {
		return err
	}
	_, err = s.mayAdmitBuildPiece(record, epic, piece)
	return err
}

func (s *Store) mayAdmitBuildPiece(record epicscope.Record, epic string, piece BuildPiece) (Naming, error) {
	if !record.On() {
		return Naming{}, errors.New("epic mode is off, so no build piece is judged for joining an epic")
	}
	view, named, err := s.openNamed(record, epic)
	if err != nil {
		return Naming{}, err
	}
	member := strings.TrimSpace(piece.Member)
	switch {
	case named.TakenOut(member):
		return Naming{}, fmt.Errorf("the operator took %s out of epic %s, so no build piece of its design joins it", member, epic)
	case !slices.Contains(view.Items(named), member):
		return Naming{}, fmt.Errorf("%s is neither a member of epic %s nor a piece that joined it", member, epic)
	}
	entry, _ := view.Entry(Of(named))
	if at := slices.IndexFunc(entry.Pieces, func(admitted Piece) bool { return admitted.Build.same(piece) }); at >= 0 {
		return Naming{}, fmt.Errorf("%s was already admitted as %s, so it is admitted once", piece.Describe(), entry.Pieces[at].WorkItemID)
	}
	return Of(named), nil
}

// AdmitBuildPiece records the item an admission created as the build piece it
// names, under a new identifier its judgment will be reserved under. The refusals
// of MayAdmitBuildPiece are made again under the lock, so a second item naming the
// same build piece is refused, and one recorded already is left as it is.
func (s *Store) AdmitBuildPiece(epic, item, digest string, piece BuildPiece) error {
	if !beads.ValidIssueID(item) || digest == "" || !(&piece).valid() {
		return errors.New("a build piece needs its item, the digest of its text, its member, its document, the path and commit it was read at, and its name")
	}
	judgment, err := runstate.NewBranchReviewID()
	if err != nil {
		return err
	}
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		view, _, err := s.openNamed(record, epic)
		if err != nil {
			return err
		}
		if holders := view.Holders(item); len(holders) > 0 {
			return fmt.Errorf("work item %s is already in epic %s", item, holders[0].WorkItemID)
		}
		if entry, _ := view.Entry(namingOf(record, epic)); entry.piece(item) >= 0 {
			return nil
		}
		naming, err := s.mayAdmitBuildPiece(record, epic, piece)
		if err != nil {
			return err
		}
		recorded := piece
		recorded.Member = strings.TrimSpace(recorded.Member)
		admitted := Piece{WorkItemID: item, From: recorded.Member, Build: &recorded, Judgment: judgment, Digest: digest, At: s.now().UTC(), WithSource: true}
		return s.change(naming, func(entry *Entry) error {
			if entry.piece(item) >= 0 {
				return errUnchanged
			}
			entry.Pieces = append(entry.Pieces, admitted)
			return nil
		})
	})
}

// namingOf is the open naming of the epic, which the caller has found open.
func namingOf(record epicscope.Record, epic string) Naming {
	named, _ := record.Named(epic)
	return Of(named)
}
