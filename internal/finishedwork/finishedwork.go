// Package finishedwork records that a role finished a work item carried in its
// own conversation, so the Lead Product Manager, who alone closes work, is
// handed it to close (docs/designs/finished-conversation-work.md).
//
// Finished work is a follow-up, not a mark of its own. Recording it writes a
// note on the item and one follow-up through the existing store: about the
// item, waited on by the carrying role, owned by the Lead Product Manager, its
// check the item being closed, and its origin the carrying role. Record is the
// one function that does it, for the tracker action a turn asks for and for a
// recurring pass's "left" entry alike. It writes nothing where the item is not
// carried in the acting role's own conversation, where the role may not record
// finished work at all, as the Lead Product Manager, who closes it herself, may
// not, where the item is closed, or where an open follow-up of this kind already stands for it.
//
// The follow-up ends as every follow-up does: its check passes once she closes
// the item, she closes it as its owner when she sends the item back
// (SendBack), or the carrying role withdraws it.
package finishedwork

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/rolecapability"
)

// Items reads one work item as the tracker holds it now.
type Items interface {
	Show(ctx context.Context, id string) (beads.WorkItem, error)
}

// Notes appends a note to a work item, never replacing what its notes hold.
type Notes interface {
	AppendNote(ctx context.Context, id, note string) error
}

// FollowUps is the follow-up store as this package uses it. It is satisfied by
// *runstate.FollowUpStore.
type FollowUps interface {
	Add(followup.FollowUp) (followup.FollowUp, error)
	List() ([]followup.FollowUp, error)
	Close(id string, by followup.Closer, reason string, at time.Time) (followup.FollowUp, error)
}

// ErrRefused is an act refused before anything was written.
var ErrRefused = errors.New("refused")

// ErrAlreadyRecorded is the refusal, an ErrRefused too, of an item the same
// role already recorded finished and that still waits to be closed: what was
// asked for already stands.
var ErrAlreadyRecorded = errors.New("already recorded finished")

// alreadyRecorded says the refusal once and answers to both errors.
type alreadyRecorded struct{ said error }

func (e alreadyRecorded) Error() string   { return e.said.Error() }
func (e alreadyRecorded) Unwrap() []error { return []error{e.said, ErrAlreadyRecorded} }

// MayRecord reports whether the role may record its own conversation's work as
// finished. The Lead Product Manager may not: she closes the item instead.
func MayRecord(role domain.AgentRole) bool {
	return rolecapability.MustDefault().Holds(role, capability.WorkItemFinishedNote)
}

// MaxReasonBytes bounds the reason a role gives, which is said on one line of
// the item's notes and in the Lead Product Manager's heading.
const MaxReasonBytes = 1 << 10

// The deadlines of the follow-ups design for what blocks work of each
// priority. Finished work blocks nothing, so the item's own priority decides
// them (docs/designs/follow-ups.md, "Deadlines").
func deadlines(priority int) (back, manager time.Duration) {
	switch {
	case priority <= 0:
		return time.Hour, 4 * time.Hour
	case priority == 1:
		return 4 * time.Hour, 24 * time.Hour
	}
	return 24 * time.Hour, 72 * time.Hour
}

// FollowUp is the follow-up recording that role finished the item.
func FollowUp(role domain.AgentRole, item beads.WorkItem, now time.Time) followup.FollowUp {
	back, manager := deadlines(item.Priority)
	return followup.FollowUp{
		SchemaVersion: followup.SchemaVersion,
		Waits:         ownership.Mover(role),
		Owner:         ownership.MoverProductManager,
		About:         []followup.Subject{{Kind: followup.SubjectWorkItem, ID: item.ID}},
		Check:         followup.Check{Name: followup.CheckItemClosed, Arguments: map[string]string{followup.ArgItem: item.ID}},
		BackToOwnerAt: now.Add(back),
		ToManagerAt:   now.Add(manager),
		Origin:        followup.Origin{Kind: followup.OriginRole, Role: role},
		CreatedAt:     now,
		State:         followup.StateOpen,
	}
}

// Is reports a follow-up recording finished conversation work: written by a
// role that also waits on it, owned by the Lead Product Manager, whose check
// is the item it is about being closed.
func Is(f followup.FollowUp) bool {
	item := f.Check.Arguments[followup.ArgItem]
	return f.Check.Name == followup.CheckItemClosed && item != "" &&
		f.Origin.Kind == followup.OriginRole && f.Origin.Role != domain.RoleProductManager &&
		f.Waits == ownership.Mover(f.Origin.Role) && f.Owner == ownership.MoverProductManager &&
		len(f.About) == 1 && f.About[0].Kind == followup.SubjectWorkItem && f.About[0].ID == item
}

// Item is the work item a follow-up of this kind is about.
func Item(f followup.FollowUp) string { return f.Check.Arguments[followup.ArgItem] }

// Open is every open follow-up of this kind, oldest first, as the store lists
// them.
func Open(kept []followup.FollowUp) []followup.FollowUp {
	var open []followup.FollowUp
	for _, f := range kept {
		if f.State == followup.StateOpen && Is(f) {
			open = append(open, f)
		}
	}
	return open
}

// OpenFor is the open follow-up of this kind about the item, where one stands.
func OpenFor(kept []followup.FollowUp, item string) (followup.FollowUp, bool) {
	for _, f := range Open(kept) {
		if Item(f) == item {
			return f, true
		}
	}
	return followup.FollowUp{}, false
}

// SentBackFor is the latest follow-up of this kind about the item, where it
// was closed by its owner sending the item back and no newer one stands.
func SentBackFor(kept []followup.FollowUp, item string) (followup.FollowUp, bool) {
	var latest followup.FollowUp
	found := false
	for _, f := range kept {
		if Is(f) && Item(f) == item {
			latest, found = f, true
		}
	}
	if !found || latest.State != followup.StateClosed || latest.Closed == nil || latest.Closed.By != followup.ClosedByOwner {
		return followup.FollowUp{}, false
	}
	return latest, true
}

// FinishStanding is the latest follow-up of this kind about the item, where the
// finish it records still stands: it is open, or its check passed because the
// item was closed. One the Lead Product Manager sent back, or anybody else ended,
// records no finish that stands, and neither does any before it.
func FinishStanding(kept []followup.FollowUp, item string) (followup.FollowUp, bool) {
	var latest followup.FollowUp
	found := false
	for _, f := range kept {
		if Is(f) && Item(f) == item {
			latest, found = f, true
		}
	}
	return latest, found && latest.Closed == nil
}

// Recorded is what recording a finish wrote.
type Recorded struct {
	FollowUp followup.FollowUp
	Note     string
}

// Record is the act: the role says it finished the item, for the reason given.
// where says where it said so, such as "in conversation chat-1, after turn 4",
// and goes into the note. The note is written first and then the follow-up, so
// a process that dies between them leaves a note and no wait, and the act can
// be asked for again; a follow-up never stands without its note.
func Record(ctx context.Context, items Items, notes Notes, store FollowUps, role domain.AgentRole, id, reason, where string, now time.Time) (Recorded, error) {
	id, reason = strings.TrimSpace(id), oneLine(reason)
	switch {
	case items == nil || notes == nil || store == nil:
		return Recorded{}, fmt.Errorf("%w: nothing is wired to record finished work here, so nothing was written", ErrRefused)
	case id == "":
		return Recorded{}, fmt.Errorf("%w: name the item you finished", ErrRefused)
	case reason == "":
		return Recorded{}, fmt.Errorf("%w: say why the item is finished, so the Lead Product Manager can judge it", ErrRefused)
	case len(reason) > MaxReasonBytes:
		return Recorded{}, fmt.Errorf("%w: the reason is %d bytes, over the %d byte bound", ErrRefused, len(reason), MaxReasonBytes)
	}
	if role == domain.RoleProductManager {
		return Recorded{}, fmt.Errorf("%w: only you close work, so close %s yourself rather than recording it finished", ErrRefused, id)
	}
	if !MayRecord(role) {
		return Recorded{}, fmt.Errorf("%w: the %s may not record work finished", ErrRefused, role.Title())
	}
	item, err := items.Show(ctx, id)
	if err != nil {
		return Recorded{}, fmt.Errorf("read %s to record it finished: %w", id, err)
	}
	if carrier := item.Executor.Role(); carrier != role {
		said := "names no role's conversation"
		if carrier != "" {
			said = "is carried in the " + carrier.Title() + "'s conversation"
		}
		return Recorded{}, fmt.Errorf("%w: %s %s, not the %s's, so the %s cannot record it finished", ErrRefused, id, said, role.Title(), role.Title())
	}
	if item.Status == "closed" {
		return Recorded{}, fmt.Errorf("%w: %s is already closed, so there is nothing for the Lead Product Manager to close", ErrRefused, id)
	}
	kept, err := store.List()
	if err != nil {
		return Recorded{}, fmt.Errorf("the follow-ups could not be read to see whether %s is already recorded finished, so nothing was written: %w", id, err)
	}
	if standing, open := OpenFor(kept, id); open {
		refusal := fmt.Errorf("%w: %s is already recorded finished, since %s, as follow-up %s, and waits for the Lead Product Manager to close it",
			ErrRefused, id, standing.CreatedAt.Local().Format(timeLayout), standing.ID)
		if standing.Origin.Role == role {
			refusal = alreadyRecorded{refusal}
		}
		return Recorded{}, refusal
	}
	note := Note(role, where, reason, now)
	if err := notes.AppendNote(ctx, id, note); err != nil {
		return Recorded{}, fmt.Errorf("the note recording %s finished could not be written, so nothing waits for the Lead Product Manager: %w", id, err)
	}
	written, err := store.Add(FollowUp(role, item, now))
	if err != nil {
		return Recorded{Note: note}, fmt.Errorf("the note on %s was written but the follow-up handing it to the Lead Product Manager was not, so ask again: %w", id, err)
	}
	return Recorded{FollowUp: written, Note: note}, nil
}

// SendBack is the Lead Product Manager judging the item unfinished: the open
// follow-up of this kind about it is closed by her as its owner, with her
// reason, which the carrying role's next pass is told. It reports false where
// no such follow-up stands.
func SendBack(store FollowUps, item, reason string, now time.Time) (followup.FollowUp, bool, error) {
	reason = oneLine(reason)
	if reason == "" {
		return followup.FollowUp{}, false, fmt.Errorf("%w: say why the item is not finished, so the role that carried it knows what is left", ErrRefused)
	}
	kept, err := store.List()
	if err != nil {
		return followup.FollowUp{}, false, fmt.Errorf("the follow-ups could not be read to see whether %s waits to be closed: %w", item, err)
	}
	standing, open := OpenFor(kept, item)
	if !open {
		return followup.FollowUp{}, false, nil
	}
	closed, err := store.Close(standing.ID, followup.ClosedByOwner, reason, now)
	if err != nil {
		return followup.FollowUp{}, true, err
	}
	return closed, true, nil
}

const timeLayout = "15:04 MST on January 2, 2006"

const (
	notePrefix = "Finished by the "
	noteWaits  = "; waiting for the Lead Product Manager to close it, or to send it back. Reason: "
)

// Note is the note written on the item, on one line so its reason can be read
// back from the item's notes.
func Note(role domain.AgentRole, where, reason string, at time.Time) string {
	said := notePrefix + role.Title()
	if where = oneLine(where); where != "" {
		said += ", " + where
	}
	return said + ", at " + at.Local().Format(timeLayout) + noteWaits + oneLine(reason)
}

// ReasonIn is the reason the latest finished note in the item's notes gives,
// and false where they hold none.
func ReasonIn(notes string) (string, bool) {
	lines := strings.Split(notes, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, notePrefix) {
			continue
		}
		if _, reason, found := strings.Cut(line, noteWaits); found {
			return strings.TrimSpace(reason), true
		}
	}
	return "", false
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// HeadingTitle is the heading of the Lead Product Manager's sweep under which
// finished work waits for her.
const HeadingTitle = "Finished by the role that carried it, waiting for you to close"

// Waiting is every open follow-up of this kind whose item the tracker's listing
// does not hold as closed, oldest first: what her heading lists, and what the
// check before her scheduled pass compares.
func Waiting(kept []followup.FollowUp, items []beads.WorkItem) []followup.FollowUp {
	closed := map[string]bool{}
	for _, item := range items {
		closed[item.ID] = item.Status == "closed"
	}
	var waiting []followup.FollowUp
	for _, f := range Open(kept) {
		if !closed[Item(f)] {
			waiting = append(waiting, f)
		}
	}
	return waiting
}

// Heading is that section of her sweep's briefing: each open follow-up of this
// kind, oldest first, naming the item, the role, when it finished, and the
// reason its note gives. items is the tracker's listing, read for each item's
// title and note; an item it does not hold is still listed, saying so, and one
// it holds as closed is left out, since its follow-up ends when its check next
// runs. It is empty where nothing waits.
func Heading(kept []followup.FollowUp, items []beads.WorkItem) string {
	open := Waiting(kept, items)
	if len(open) == 0 {
		return ""
	}
	byID := make(map[string]beads.WorkItem, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	var said strings.Builder
	fmt.Fprintf(&said, "## %s (%d)\n\n", HeadingTitle, len(open))
	said.WriteString("Each item below was carried in another role's own conversation, and that role recorded it finished. Only you close work: close the item where it is done, or send it back with \"send-back\" and your reason where it is not, and the role is told your reason on its next pass.\n\n")
	for _, f := range open {
		id := Item(f)
		title, reason := "the tracker's listing does not hold it", "no reason could be read from its notes"
		if item, found := byID[id]; found {
			title = oneLine(item.Title)
			if given, ok := ReasonIn(item.Notes); ok {
				reason = given
			}
		}
		fmt.Fprintf(&said, "- %s (%s): finished by the %s at %s; reason: %s\n",
			title, id, f.Origin.Role.Title(), f.CreatedAt.Local().Format(timeLayout), reason)
	}
	return said.String()
}
