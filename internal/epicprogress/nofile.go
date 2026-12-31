package epicprogress

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/recordjson"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// A member whose whole work is something a role did in its own conversation,
// such as a note, has no change that could ever land. It is done once three
// things are recorded: a role's conversation carries it, that role recorded it
// finished, and the close says the work changes no file. The conversation checks
// the first two before it asks for the record; this store checks that the member
// is in an epic the operator has not ended, and writes it.
//
// The records are kept beside the entries for each naming, as ties are, so naming
// an epic again keeps them. Each one belongs to one closing of the item: an item
// opened again and closed without the record is not counted by the old one.

// NoFileClose is one close recorded as of work that changes no file: which role
// finished it and what it said, the closing it belongs to, and who recorded it
// and why.
type NoFileClose struct {
	Member string `json:"member"`
	// FinishedBy is the role whose conversation carries the item and that
	// recorded it finished, FollowUp and FinishedAt that record, and Finished the
	// reason the role gave, where the item's notes hold it.
	FinishedBy domain.AgentRole `json:"finished_by"`
	FollowUp   string           `json:"follow_up"`
	FinishedAt time.Time        `json:"finished_at"`
	Finished   string           `json:"finished,omitempty"`
	// ClosedAt is when the tracker recorded the item closed.
	ClosedAt     time.Time        `json:"closed_at"`
	Role         domain.AgentRole `json:"role"`
	Conversation string           `json:"conversation"`
	Turn         int              `json:"turn"`
	At           time.Time        `json:"at"`
	Reason       string           `json:"reason"`
}

// RecordKey is the member and when the record was made (recordjson.Keyed).
func (c NoFileClose) RecordKey() string {
	return c.Member + "@" + c.At.UTC().Format(time.RFC3339Nano)
}

func (c NoFileClose) valid() bool {
	return beads.ValidIssueID(c.Member) && c.FinishedBy != "" && strings.TrimSpace(c.FollowUp) != "" && !c.FinishedAt.IsZero() &&
		!c.ClosedAt.IsZero() && c.Role != "" && strings.TrimSpace(c.Conversation) != "" && !c.At.IsZero() && strings.TrimSpace(c.Reason) != ""
}

func validateNoFileCloses(closes []NoFileClose) error {
	for _, recorded := range closes {
		if !recorded.valid() {
			return fmt.Errorf("the record that %q was closed as work that changes no file is missing something it needs", recorded.Member)
		}
	}
	return nil
}

// sameClosing allows for the tracker keeping whole seconds: what it answers as
// it closes an item and what it lists afterwards may differ by the fraction.
const sameClosing = 2 * time.Second

// Stands reports whether the record still counts the item as it is now: closed
// by the closing the record belongs to, as done rather than retired, and still
// carried in the conversation of the role that finished it.
func (c NoFileClose) Stands(item beads.WorkItem) bool {
	return item.ID == c.Member && item.Status == "closed" && !item.RetiredWithoutBeingDone() &&
		item.Executor.Role() == c.FinishedBy && item.ClosedAt.Sub(c.ClosedAt).Abs() < sameClosing
}

// NoFileClose is the latest record that a member was closed as work that changes
// no file, where there is one. Whether it still counts is Stands.
func (v View) NoFileClose(member string) (NoFileClose, bool) {
	return latestNoFileClose(v.progress.NoFileCloses, member)
}

func latestNoFileClose(closes []NoFileClose, member string) (NoFileClose, bool) {
	for at := len(closes) - 1; at >= 0; at-- {
		if closes[at].Member == member {
			return closes[at], true
		}
	}
	return NoFileClose{}, false
}

// InOpenEpic refuses an item that is in no epic the operator has not ended, where
// a record that it changes no file would count nowhere.
func (s *Store) InOpenEpic(member string) error {
	record, err := epicscope.Read(s.stateRoot, s.product)
	if err != nil {
		return err
	}
	_, err = s.holder(record, member)
	return err
}

func (s *Store) holder(record epicscope.Record, member string) (Naming, error) {
	view, err := Read(s.stateRoot, s.product, record)
	if err != nil {
		return Naming{}, err
	}
	holders := view.Holders(member)
	if len(holders) == 0 {
		return Naming{}, fmt.Errorf("%s is in no epic the operator has not ended, so recording that it changes no file would count nowhere", member)
	}
	return Of(holders[0]), nil
}

// CloseNoFile records that a member was closed as work that changes no file,
// which the caller has checked. It is refused, and nothing is written, where the
// record is not whole or the member is in no epic the operator has not ended. A
// later record for a member stands in place of the earlier, which is kept; the
// same reason for the same closing again changes nothing.
func (s *Store) CloseNoFile(closed NoFileClose) error {
	if closed.At.IsZero() {
		closed.At = s.now().UTC()
	}
	closed.Reason = strings.TrimSpace(closed.Reason)
	if !closed.valid() {
		return errors.New("recording that closed work changes no file needs the item, the role that finished it and when, when it was closed, the role and conversation recording it, and a reason")
	}
	return epicscope.UnderLock(s.stateRoot, s.product, func(record epicscope.Record) error {
		naming, err := s.holder(record, closed.Member)
		if err != nil {
			return err
		}
		return s.under(naming, func(product *repowrite.PinnedRoot, kept *recordjson.Kept, progress *Progress, _ int) error {
			if standing, found := latestNoFileClose(progress.NoFileCloses, closed.Member); found &&
				standing.ClosedAt.Equal(closed.ClosedAt) && standing.FollowUp == closed.FollowUp && standing.Reason == closed.Reason {
				return nil
			}
			progress.NoFileCloses = append(progress.NoFileCloses, closed)
			return write(product, progressName, kept, *progress, func(p Progress) error { return p.validate(s.product) })
		})
	})
}
