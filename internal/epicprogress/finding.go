package epicprogress

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A finding the Lead Product Manager admits while epic mode is on, naming one
// open epic it may belong to, is the fourth act that may let a new piece join.
// It is judged against that epic alone by a reviewer session that neither found
// it nor wrote it. Judged inside and under the limit it joins; otherwise the
// harness asks the operator itself, offering the add, and nothing waits on his
// answer. docs/designs/epic-mode-design.md, section 5, "A finding admitted while
// epic mode is on", states the rule.

// FromFinding is what a finding's record says it came from: the report it was
// admitted from.
func FromFinding(reportID string) string { return "the finding admitted from " + reportID }

// AsksOperator reports a finding or a build piece judged not to join, by its
// first judgment: the harness asks the operator about it rather than the Lead
// Product Manager. One that joined is a joined piece like any other, and a later
// judgment of it is a question about scope for her.
func (e Entry) AsksOperator(piece Piece) bool {
	return piece.Admitted() && piece.Outcome != nil && piece.Outcome.Answer != AnswerInside && !e.Has(piece.WorkItemID)
}

// asksQuestion reports an outcome that files a question: one of outside or cannot
// tell, and for a finding or a build piece also the limit or a blocking item.
func (p Piece) asksQuestion() bool {
	return p.Outcome != nil && (p.Outcome.Answer.Asks() || p.Admitted() && p.Outcome.Answer != AnswerInside)
}

// AddCommand is the command that puts a finding or a build piece judged not to
// join in the epic, with every open item outside it that kept it out, built from
// the identifiers.
func (p Piece) AddCommand(epic string) string {
	items := []string{p.WorkItemID}
	if p.Outcome != nil {
		items = append(items, p.Outcome.Blocking...)
	}
	return "yoyo epic add " + epic + " " + strings.Join(items, " ")
}

// FindingWhy is why a finding did not join, in the words the operator is asked in
// and status shows.
func (o Outcome) FindingWhy() string {
	return o.why("a reviewer that did not find it or write it")
}

// why is why an admitted piece did not join, naming the reviewer as who.
func (o Outcome) why(who string) string {
	why := strings.Join(strings.Fields(o.Why), " ")
	switch {
	case len(o.Blocking) > 0:
		return "it waits on open work outside the epic: " + why
	case o.Answer == AnswerLimit:
		return fmt.Sprintf("%d pieces have already joined the epic without the operator, which is the most that may", MaxJoined)
	case o.Answer == AnswerCannotTell:
		return who + " could not tell whether the epic asks for it: " + why
	case o.Answer == AnswerOutside:
		return who + " judged that the epic does not ask for it: " + why
	}
	return why
}

// Reason is the reviewer's reason a piece joined, as its record keeps it beside
// the judgment's identifier.
func (j Joined) Reason() string {
	if _, why, found := strings.Cut(j.Judgment, ": "); found {
		return why
	}
	return ""
}

// MayAdmitFinding is why a creation may not name the epic as one its finding may
// belong to, and nil where it may: epic mode is on and the epic is open, and its
// progress can be read.
func (s *Store) MayAdmitFinding(epic string) error {
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil {
		return err
	}
	if !record.On() {
		return errors.New("epic mode is off, so no finding is judged for joining an epic")
	}
	_, _, err = s.openNamed(record, epic)
	return err
}

// AdmitFinding records the item an admission created as a finding that may join
// the epic it named, under a new identifier its judgment will be reserved under.
// Only the item the admitting act creates is recorded, in that act; one recorded
// already is left as it is, and one already in an open epic is refused.
func (s *Store) AdmitFinding(epic, item, reportID, digest string) error {
	if !beads.ValidIssueID(item) || !report.ValidID(reportID) || digest == "" {
		return errors.New("a finding needs its item, the report it was admitted from and the digest of its text")
	}
	judgment, err := runstate.NewBranchReviewID()
	if err != nil {
		return err
	}
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		if !record.On() {
			return errors.New("epic mode is off, so no finding is judged for joining an epic")
		}
		view, named, err := s.openNamed(record, epic)
		if err != nil {
			return err
		}
		if holders := view.Holders(item); len(holders) > 0 {
			return fmt.Errorf("work item %s is already in epic %s", item, holders[0].WorkItemID)
		}
		piece := Piece{WorkItemID: item, From: FromFinding(reportID), Finding: reportID, Judgment: judgment, Digest: digest, At: s.now().UTC(), WithSource: true}
		return s.change(Of(named), func(entry *Entry) error {
			if entry.piece(item) >= 0 {
				return errUnchanged
			}
			entry.Pieces = append(entry.Pieces, piece)
			return nil
		})
	})
}
