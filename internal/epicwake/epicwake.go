// Package epicwake paces the passes of the Lead Product Manager, the development
// manager and the architect while epic mode is on, as section 9, "When each role
// runs", of docs/designs/epic-mode-design.md says. A pass is not
// started by the clock then: it is started by an event of an open epic that the
// role owes something for.
//
// The events themselves are worked out afresh at each pull from the records the
// read model works out where each epic stands from (readmodel.EpicWakeEvents).
// This package keeps only what pacing them needs, and the passes it started with
// what each cost, in one file of its own that only the harness writes:
//
//   - an event is gathered for Gather, so several at once cost one pass;
//   - it is settled when its cause is, which is when it is no longer owed;
//   - a pass that ends without settling it is followed by another after Again;
//   - after PassesBeforeMoving such passes it goes to the next role up, and from
//     the Lead Product Manager to status as a problem, where no pass follows;
//     an item named first for a role's pass (Event.OwnRoleOnly) goes from that
//     role straight to status, naming it;
//   - a pass that recorded a document moved its events forward, however many
//     of its turns it used, so it is followed by another after Soon and is not
//     one of those passes;
//   - a role's pass may start sooner than any of these where its last one ended
//     with more to do or two or more of its events wait; the scheduler decides
//     that from the pass records (internal/orchestrator/quickstart.go) and such
//     a pass is recorded and counted here as any other;
//   - one that moved up can be sent back to the role it moved up from, by the
//     Lead Product Manager or the operator, with a reason and its count of passes
//     started again (Store.SendBack).
package epicwake

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

const (
	// Gather is how long an event waits for others, so several at once cost one
	// pass.
	Gather = 10 * time.Minute
	// Again is how long after a pass that did not settle an event the next one
	// is started for it.
	Again = time.Hour
	// PassesBeforeMoving is how many passes of one role an event may wake
	// without being settled before it goes to the next role up.
	PassesBeforeMoving = 2
	// Soon is how long after a pass that moved its events forward the next one is
	// started for them: one that recorded at least one document, whether it used
	// all its turns or finished with some left. Work done a document a turn, such as a header on each of a hundred
	// designs, outlasts any one pass, and every such pass is progress, so waiting
	// Again after each, and moving the work up after two, would stop it while it
	// was moving.
	Soon = 10 * time.Minute
)

// HeldDocumentEvent opens the key of the event that wakes the writer of a
// document epic mode keeps waiting because it serves none of the open epics
// (readmodel.EpicWakeEvents). It is owed only until the wake is recorded on the
// document, so it wakes one pass and never comes back.
const HeldDocumentEvent = "held-document:"

// PassFirstEvent opens the key of the event that wakes the role an item of an
// open epic was named first for (beads.PassFirst), and
// HeldForDevelopmentManagerEvent that of the event that wakes the development
// manager for a document revision held for her after returned runs that names
// an item of an open epic and is not already the step a member waits on
// (readmodel.EpicWakeEvents). An item named first is a step the Lead Product
// Manager put to that role herself, so it does not move up to her: after
// PassesBeforeMoving passes of its role leave it, it is put on status as a
// problem naming that role (Event.OwnRoleOnly). A held revision moves up from
// the development manager as any of her steps does.
const (
	PassFirstEvent                 = "pass-first:"
	HeldForDevelopmentManagerEvent = "held-for-development-manager:"
)

// Roles is the roles an event can wake, in the order a pull looks at them.
// A program manager is woken by none.
var Roles = []domain.AgentRole{domain.RoleProductManager, domain.RoleDevelopmentManager, domain.RoleArchitect}

// Event is one thing a role owes a step for. Key names its cause, and is the
// same at every reading while the cause stands. Namings are the epics it is for,
// which the pass it wakes is charged to; a critical report about no member is
// for none of them.
type Event struct {
	Key     string                `json:"key"`
	Role    domain.AgentRole      `json:"role"`
	Namings []epicprogress.Naming `json:"namings,omitempty"`
	Says    string                `json:"says"`
	// Items are the work items of the epic the event concerns, and Report the
	// report that is the event, or that the step it is waits on the role's
	// answer to, where there is one: what the pass it wakes is given beside the
	// event (docs/designs/epic-mode-design.md, section 9, piece 14).
	Items  []string `json:"items,omitempty"`
	Report string   `json:"report,omitempty"`
}

// MaxSaysBytes is the most of what one event says that the pass it wakes is
// given on its line. Whoever writes an event shortens the titles in it first, so
// its identifiers and what the role has to do fit within it.
const MaxSaysBytes = 2 << 10

// Kept is an event as the file keeps it. Role is who it is with now, which is
// the role it was owed to until it moved up, and From that earlier role.
type Kept struct {
	Event
	Seen time.Time `json:"seen"`
	// Woken is when each pass of Role was started for it since it reached Role,
	// less the passes that moved it forward.
	Woken []time.Time `json:"woken,omitempty"`
	// Forward is when the latest pass that moved it forward ended, where one did
	// since it reached Role. Such a pass is not among Woken, and the next is due
	// Soon after it.
	Forward *time.Time `json:"forward,omitempty"`
	// From is the role it moved up from, where it did.
	From domain.AgentRole `json:"from,omitempty"`
	// Raised is when it was put on status as a problem, after the Lead Product
	// Manager's passes did not settle it. Nothing more is started for it.
	Raised *time.Time `json:"raised,omitempty"`
	// SentBack is the latest time it was sent back to the role it moved up from,
	// and why (Record.sendBack).
	SentBack *SentBack `json:"sent_back,omitempty"`
}

// SentBack records work that moved up being given back to the role that carried
// it, with its count of passes started again.
type SentBack struct {
	At     time.Time `json:"at"`
	By     Sender    `json:"by"`
	Reason string    `json:"reason"`
}

// Sender is who sent an event back: the Lead Product Manager from her pass, or
// the operator with `yoyo epic send-back`.
type Sender string

const (
	SentByLeadProductManager Sender = "product-manager"
	SentByOperator           Sender = "operator"
)

// Title is the sender as a person reads it.
func (s Sender) Title() string {
	if s == SentByOperator {
		return "the operator"
	}
	return "the " + domain.RoleProductManager.Title()
}

// MaxSendBackReasonBytes bounds the reason given for sending work back, which the
// role it goes to is told.
const MaxSendBackReasonBytes = 1000

// OwnRoleOnly is whether the event is an item named first for its role, which
// goes from that role to status as a problem rather than to the next role up.
func (e Event) OwnRoleOnly() bool {
	return strings.HasPrefix(e.Key, PassFirstEvent)
}

// Item is the one work item the event is about, which is how a person or a role
// names it to send it back: the member it concerns, or the epic where it
// concerns the epic itself. It is empty where the event is about several items
// or several epics.
func (e Event) Item() string {
	if len(e.Items) == 1 {
		return e.Items[0]
	}
	if len(e.Items) == 0 && len(e.Namings) == 1 {
		return e.Namings[0].WorkItemID
	}
	return ""
}

// Pass is one pass an event started, with the epics it was for, the events it
// was sent, and, once it ended, what it cost.
type Pass struct {
	ID      string                `json:"id"`
	Role    domain.AgentRole      `json:"role"`
	Namings []epicprogress.Naming `json:"namings,omitempty"`
	// Events are the keys of the events the pass was sent.
	Events []string  `json:"events,omitempty"`
	At     time.Time `json:"at"`
	Ended  *Ended    `json:"ended,omitempty"`
}

// Ended is what a pass cost, and how much it was sent. Known is false where the
// provider did not report what all of it cost. Turns is how many provider turns
// it took, and SentBytes how large what its sessions started from was, as the
// provider received it, summed over the turns that started one, so the cost of
// a pass is read beside what it was given.
type Ended struct {
	At        time.Time `json:"at"`
	CostUSD   float64   `json:"cost_usd"`
	Known     bool      `json:"known"`
	Turns     int       `json:"turns,omitempty"`
	SentBytes int       `json:"sent_bytes,omitempty"`
	// OutOfTurns is whether the pass ended because all its turns were spent with
	// more to do, and Documents how many documents it recorded, published or left
	// waiting on a decision. A pass with at least one document moved its events
	// forward, whichever way it ended.
	OutOfTurns bool `json:"out_of_turns,omitempty"`
	Documents  int  `json:"documents,omitempty"`
}

// MovedForward is whether the pass recorded at least one document, however many
// of its turns it used: a part description written in five of eight turns is
// as much progress as one written in all eight. Everything a pass an event started is given is about its events
// ("What a woken role is sent", in section 9 of
// docs/designs/epic-mode-design.md), and epic mode refuses a document
// inside no open epic, so a document it recorded is work for those events.
func (e Ended) MovedForward() bool { return e.Documents > 0 }

// Record is the file.
type Record struct {
	SchemaVersion int              `json:"schema_version"`
	ProductID     domain.ProductID `json:"product_id"`
	Events        []Kept           `json:"events,omitempty"`
	Passes        []Pass           `json:"passes,omitempty"`
}

// SchemaVersion is the shape of the file.
const SchemaVersion = 1

// Due is what one role's next pass is for, and when it fell due.
type Due struct {
	Events []Kept
	At     time.Time
}

// settle takes in what is owed now: an event no longer owed is settled and
// dropped, a new one is kept from now, and one whose passes did not settle it
// moves up. It reports whether anything changed.
func (r *Record) settle(owed []Event, now time.Time) bool {
	byKey := make(map[string]Event, len(owed))
	for _, event := range owed {
		if _, seen := byKey[event.Key]; !seen {
			byKey[event.Key] = event
		}
	}
	changed := false
	kept := r.Events[:0]
	for _, event := range r.Events {
		standing, owedStill := byKey[event.Key]
		if !owedStill {
			changed = true
			continue
		}
		delete(byKey, event.Key)
		if event.Says != standing.Says || !slices.Equal(event.Namings, standing.Namings) ||
			!slices.Equal(event.Items, standing.Items) || event.Report != standing.Report {
			event.Says, event.Namings, changed = standing.Says, standing.Namings, true
			event.Items, event.Report = standing.Items, standing.Report
		}
		if event.Raised == nil && len(event.Woken) >= PassesBeforeMoving && !now.Before(event.Woken[len(event.Woken)-1].Add(Again)) {
			event.moveUp(now)
			changed = true
		}
		kept = append(kept, event)
	}
	for _, event := range owed {
		if _, fresh := byKey[event.Key]; fresh {
			delete(byKey, event.Key)
			kept = append(kept, Kept{Event: event, Seen: now})
			changed = true
		}
	}
	r.Events = kept
	return changed
}

// moveUp gives the event to the next role up, or puts it on status. An item
// named first for a role is put on status from that role, still named as its.
func (k *Kept) moveUp(now time.Time) {
	switch {
	case k.OwnRoleOnly():
		raised := now
		k.Raised = &raised
	case k.Role == domain.RoleDevelopmentManager || k.Role == domain.RoleArchitect:
		k.From, k.Role, k.Woken, k.Forward, k.Seen = k.Role, domain.RoleProductManager, nil, nil, now
	default:
		raised := now
		k.Raised = &raised
	}
}

// sendBack gives each event about item that moved up to the Lead Product
// Manager, or from her to status as a problem, back to the role it moved up
// from, with no passes counted against it, so that role is woken for it again
// after Gather. carries says whether a role has a conversation a pass could be
// taken in; an event whose role has none is refused, and so is the whole act,
// because sending it there would leave it waiting on nobody. Nothing is changed
// where anything is refused.
func (r *Record) sendBack(item, reason string, by Sender, carries func(domain.AgentRole) bool, now time.Time) ([]Kept, error) {
	reason = strings.TrimSpace(reason)
	switch {
	case reason == "":
		return nil, errors.New("sending work back needs a reason: it is what the role it goes back to is told, and what status shows")
	case len(reason) > MaxSendBackReasonBytes:
		return nil, fmt.Errorf("the reason for sending work back is %d bytes, and at most %d are kept", len(reason), MaxSendBackReasonBytes)
	}
	var about, movedUp []int
	for i, event := range r.Events {
		if event.Item() != item {
			continue
		}
		about = append(about, i)
		if event.From != "" {
			movedUp = append(movedUp, i)
		}
	}
	if len(about) == 0 {
		return nil, fmt.Errorf("nothing of a named epic about %s waits on any role, so there is nothing to send back; `yoyo status` lists what waits on each role", item)
	}
	if len(movedUp) == 0 {
		return nil, fmt.Errorf("what waits about %s is the %s's own work: it did not move up from another role, so there is no role to send it back to", item, r.Events[about[0]].Role.Title())
	}
	for _, i := range movedUp {
		if from := r.Events[i].From; carries == nil || !carries(from) {
			return nil, fmt.Errorf("the %s has no conversation a pass for %s could be taken in, because no enabled recurring task wakes that role, so sending it back would leave it waiting on nobody; nothing was changed. Once a recurring task for the %s is enabled it can be sent back", from.Title(), item, from.Title())
		}
	}
	sent := make([]Kept, 0, len(movedUp))
	for _, i := range movedUp {
		event := &r.Events[i]
		event.Role, event.From = event.From, ""
		event.Woken, event.Forward, event.Raised, event.Seen = nil, nil, nil, now
		event.SentBack = &SentBack{At: now, By: by, Reason: reason}
		sent = append(sent, *event)
	}
	return sent, nil
}

// MovedForwardLast is when the pass that moved the event forward ended, and
// true where that is the latest pass to have ended or started for it.
func (k Kept) MovedForwardLast() (time.Time, bool) {
	if k.Forward == nil || (len(k.Woken) > 0 && !k.Forward.After(k.Woken[len(k.Woken)-1])) {
		return time.Time{}, false
	}
	return *k.Forward, true
}

// due is when the event next owes a pass, and false where it owes none.
func (k Kept) due() (time.Time, bool) {
	if k.Raised != nil {
		return time.Time{}, false
	}
	if forward, latest := k.MovedForwardLast(); latest {
		return forward.Add(Soon), true
	}
	if len(k.Woken) == 0 {
		return k.Seen.Add(Gather), true
	}
	return k.Woken[len(k.Woken)-1].Add(Again), true
}

// Due is each role whose pass is owed at now, with every event of that role the
// pass is for: once one of its events is due, the pass carries each that has not
// woken a pass within the hour, so events that came close together cost one.
func (r Record) Due(now time.Time) map[domain.AgentRole]Due {
	owed := map[domain.AgentRole]Due{}
	for _, role := range Roles {
		var due Due
		ready := false
		for _, event := range r.Events {
			at, owes := event.due()
			if event.Role != role || !owes {
				continue
			}
			if !now.Before(at) {
				if !ready || at.Before(due.At) {
					due.At = at
				}
				ready = true
			}
			if len(event.Woken) == 0 || !now.Before(at) {
				due.Events = append(due.Events, event)
			}
		}
		if ready {
			owed[role] = due
		}
	}
	return owed
}

// Waiting is every event that still owes its role a pass, whether or not one is
// due yet: what a pass started without the usual wait is for.
func (r Record) Waiting() map[domain.AgentRole][]Kept {
	waiting := map[domain.AgentRole][]Kept{}
	for _, event := range r.Events {
		if _, owes := event.due(); owes {
			waiting[event.Role] = append(waiting[event.Role], event)
		}
	}
	return waiting
}

// woken records that a pass of role was started for the events, by key.
func (r *Record) woken(role domain.AgentRole, pass string, keys []string, now time.Time) error {
	if pass == "" {
		return errors.New("the pass is not named")
	}
	if slices.ContainsFunc(r.Passes, func(kept Pass) bool { return kept.ID == pass }) {
		return nil
	}
	started := Pass{ID: pass, Role: role, At: now}
	for i, event := range r.Events {
		if event.Role != role || !slices.Contains(keys, event.Key) {
			continue
		}
		r.Events[i].Woken = append(r.Events[i].Woken, now)
		started.Events = append(started.Events, event.Key)
		for _, naming := range event.Namings {
			if !slices.Contains(started.Namings, naming) {
				started.Namings = append(started.Namings, naming)
			}
		}
	}
	r.Passes = append(r.Passes, started)
	return nil
}

// ended records what a pass cost. A pass that moved its events forward is taken
// off each one it was sent that is still with its role, so it does not count
// toward moving the event up, and the next pass for it is due Soon after.
func (r *Record) ended(pass string, ended Ended) error {
	at := slices.IndexFunc(r.Passes, func(kept Pass) bool { return kept.ID == pass })
	if at < 0 {
		return fmt.Errorf("no pass %s was started for an event of a named epic", pass)
	}
	first := r.Passes[at].Ended == nil
	r.Passes[at].Ended = &ended
	if !first || !ended.MovedForward() {
		return nil
	}
	started := r.Passes[at]
	for i, event := range r.Events {
		if event.Role != started.Role || event.Raised != nil || !slices.Contains(started.Events, event.Key) {
			continue
		}
		woken := slices.IndexFunc(event.Woken, started.At.Equal)
		if woken < 0 {
			// The event moved up or was settled and owed again since the pass
			// started, so the pass is not among those it counts.
			continue
		}
		forward := ended.At
		r.Events[i].Woken = slices.Delete(slices.Clone(event.Woken), woken, woken+1)
		r.Events[i].Forward = &forward
	}
	return nil
}

// Raised is each event no pass settled, which status shows as a problem.
func (r Record) Raised() []Kept {
	var raised []Kept
	for _, event := range r.Events {
		if event.Raised != nil {
			raised = append(raised, event)
		}
	}
	return raised
}

// Cost is what the passes woken for one naming cost: the known part, with a pass
// woken for several namings shared equally between them, how many passes there
// were, and how many of them could not be priced, which add nothing to the known
// part.
func (r Record) Cost(naming epicprogress.Naming) (knownUSD float64, passes, unknown int) {
	for _, pass := range r.Passes {
		if !slices.Contains(pass.Namings, naming) {
			continue
		}
		passes++
		if pass.Ended == nil || !pass.Ended.Known {
			unknown++
		}
		if pass.Ended != nil {
			knownUSD += pass.Ended.CostUSD / float64(len(pass.Namings))
		}
	}
	return knownUSD, passes, unknown
}

func (r Record) validate(product domain.ProductID) error {
	if r.SchemaVersion != SchemaVersion {
		return fmt.Errorf("the record of epic events is version %d, and this build reads version %d", r.SchemaVersion, SchemaVersion)
	}
	if r.ProductID != product {
		return fmt.Errorf("the record of epic events is for product %q, not %q", r.ProductID, product)
	}
	for _, event := range r.Events {
		if event.Key == "" || !slices.Contains(Roles, event.Role) || event.Seen.IsZero() {
			return fmt.Errorf("the event %q is not whole", event.Key)
		}
		if sent := event.SentBack; sent != nil && (sent.At.IsZero() || strings.TrimSpace(sent.Reason) == "" ||
			(sent.By != SentByLeadProductManager && sent.By != SentByOperator)) {
			return fmt.Errorf("the event %q records being sent back without saying when, by whom, or why", event.Key)
		}
	}
	for _, pass := range r.Passes {
		if pass.ID == "" || pass.At.IsZero() {
			return fmt.Errorf("the pass %q is not whole", pass.ID)
		}
	}
	return nil
}
