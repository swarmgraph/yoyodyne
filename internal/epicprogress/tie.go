package epicprogress

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/recordjson"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// A member whose work landed under another item is finished by a tie the
// harness checked and recorded when the role closing it gave the close action's
// delivered_by (docs/designs/epic-mode-design.md, section 4, "When a member is done",
// its point "A member whose work landed under another item"). The conversation checks that the named item is
// done by its own landed change before it asks for the tie; this store checks
// that the member is in an epic the operator has not ended, and writes it.
//
// Ties are kept beside the entries for each naming, not inside one, so ending an
// epic and naming it again keeps them. Only a closed member is judged by its tie,
// and the read model checks the tied item's change again at every reading, so a
// tie left on an open item by a stop before the close counts for nothing.

// Tie is one member tied to the item whose landed change delivered it, with the
// landing the check found when it was written, who wrote it and why.
type Tie struct {
	Member      string `json:"member"`
	DeliveredBy string `json:"delivered_by"`
	// Commit is the landed change the check found, on Branch; Document names the
	// document where that change was a landed write answering the item.
	Commit       string           `json:"commit"`
	Branch       string           `json:"branch,omitempty"`
	Document     string           `json:"document,omitempty"`
	Role         domain.AgentRole `json:"role"`
	Conversation string           `json:"conversation"`
	Turn         int              `json:"turn"`
	At           time.Time        `json:"at"`
	Reason       string           `json:"reason"`
}

// RecordKey is the member and when it was tied: a member tied again keeps each
// earlier tie in EarlierTies (recordjson.Keyed).
func (t Tie) RecordKey() string { return t.Member + "@" + t.At.UTC().Format(time.RFC3339Nano) }

func (t Tie) valid() bool {
	return beads.ValidIssueID(t.Member) && beads.ValidIssueID(t.DeliveredBy) && t.Member != t.DeliveredBy &&
		strings.TrimSpace(t.Commit) != "" && t.Role != "" && strings.TrimSpace(t.Conversation) != "" &&
		!t.At.IsZero() && strings.TrimSpace(t.Reason) != ""
}

// same is a tie to the same item and the same landing, which writing again
// changes nothing.
func (t Tie) same(other Tie) bool {
	return t.Member == other.Member && t.DeliveredBy == other.DeliveredBy && t.Commit == other.Commit && t.Document == other.Document
}

// validateTies refuses a tie that is not whole, and a member tied twice among the
// ties that stand.
func validateTies(standing, earlier []Tie) error {
	for at, tie := range standing {
		if !tie.valid() {
			return fmt.Errorf("the tie of %q to %q is missing something it needs", tie.Member, tie.DeliveredBy)
		}
		if slices.IndexFunc(standing, func(other Tie) bool { return other.Member == tie.Member }) != at {
			return fmt.Errorf("member %s has two ties standing", tie.Member)
		}
	}
	for _, tie := range earlier {
		if !tie.valid() {
			return fmt.Errorf("an earlier tie of %q to %q is missing something it needs", tie.Member, tie.DeliveredBy)
		}
	}
	return nil
}

// Tie is the tie standing for a member, where one does.
func (v View) Tie(member string) (Tie, bool) {
	if at := slices.IndexFunc(v.progress.Ties, func(tie Tie) bool { return tie.Member == member }); at >= 0 {
		return v.progress.Ties[at], true
	}
	return Tie{}, false
}

// EarlierTies is each tie of a member that a later one replaced, oldest first.
func (v View) EarlierTies(member string) []Tie {
	return slices.DeleteFunc(slices.Clone(v.progress.EarlierTies), func(tie Tie) bool { return tie.Member != member })
}

// Tie records that a member was delivered by another item's landed change, which
// the caller has checked. It is refused, and nothing is written, where the tie is
// not whole or the member is in no epic the operator has not ended. A second tie
// for a member replaces the first and keeps it as history; the same tie again
// changes nothing. It begins the entry of the epic that holds the member where
// none was begun, as any first write for an epic does.
func (s *Store) Tie(tie Tie) error {
	if tie.At.IsZero() {
		tie.At = s.now().UTC()
	}
	tie.Reason = strings.TrimSpace(tie.Reason)
	if !tie.valid() {
		return errors.New("a tie needs the member, a different item that delivered it, the landed change found, the role and conversation writing it, and a reason")
	}
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		view, err := Read(s.stateRoot, s.product, record)
		if err != nil {
			return err
		}
		holders := view.Holders(tie.Member)
		if len(holders) == 0 {
			return fmt.Errorf("%s is in no epic the operator has not ended, so a tie would count nowhere; close it without delivered_by", tie.Member)
		}
		return s.under(Of(holders[0]), func(product *repowrite.PinnedRoot, kept *recordjson.Kept, progress *Progress, _ int) error {
			at := slices.IndexFunc(progress.Ties, func(standing Tie) bool { return standing.Member == tie.Member })
			switch {
			case at < 0:
				progress.Ties = append(progress.Ties, tie)
			case progress.Ties[at].same(tie):
				return nil
			default:
				progress.EarlierTies = append(progress.EarlierTies, progress.Ties[at])
				progress.Ties[at] = tie
			}
			return write(product, progressName, kept, *progress, func(p Progress) error { return p.validate(s.product) })
		})
	})
}
