// Package handoffs is the one list of who hands work to whom.
//
// A handoff is work passing from one of the harness's roles, or from the
// operator, the reader of outside messages or the landing of a change, to
// another. Each entry of the list ties a giver to a taker. It repeats nothing
// that another place already holds: where the ownership registry has a rule for
// what is handed over, the entry names the registry's kind and the registry says
// who takes it; where the giver acts through a conversation, the entry names the
// act and the conversation's own tables say which permission it needs.
//
// The list is code and not a setting. An entry says under which settings it is
// in use, and no setting changes the entry itself.
//
// Three kinds of test hold the list. Each entry is crossed by a test that
// carries work through the real code and compares both ends (crossing.Crossed).
// Both ends are read from what happened, a request made or a record kept, and a
// crossing that types one in is refused.
// Each closed list the code already keeps is gone through whole, and so is each
// kind of call that delivers work, and a member or a call that no entry names
// needs a stated reason (crossing.MemberProblems).
//
// Work handed over in a wholly new way, by none of those calls and on none of
// those lists, is what no test here can see. Whoever reviews a change that adds
// one should look for its entry below.
package handoffs

import (
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// ID names an entry for good. It is not worked out from the entry's words or
// from its place in the list, so either may change and what refers to the entry
// still finds it.
type ID string

// Party is who stands at one end of a handoff: a role by its own name, or one
// of the parties below.
type Party string

const (
	Operator Party = "the operator"
	// Reader is the reader of outside messages.
	Reader Party = "the reader of outside messages"
	// Landing is how an approved change gets onto its target branch.
	Landing Party = "how a change lands"
	// DocumentOwner is the role that owns the document handed over, which the
	// document names.
	DocumentOwner Party = "the owner of the document"
)

// Role is a role as a party.
func Role(role domain.AgentRole) Party { return Party(role) }

// Of is the registry's mover as a party.
func Of(mover ownership.Mover) Party {
	if mover.IsOperator() {
		return Operator
	}
	return Party(mover)
}

// named is the party itself, or the role the work names where the party is one
// only the work can name.
func (p Party) named(role domain.AgentRole) Party {
	if p == DocumentOwner {
		return Role(role)
	}
	return p
}

// Act is something a conversation asks the harness to do: a tracker action by
// its name, or a block by its fence's name.
type Act string

const (
	Create         Act = "create"
	Label          Act = "label"
	Update         Act = "update"
	Unpark         Act = "unpark"
	Grant          Act = "grant"
	Handle         Act = "handle"
	Finished       Act = "finished"
	InFlight       Act = "inflight"
	Triage         Act = "triage"
	Brake          Act = "brake"
	HeldDocument   Act = "held_document"
	TeamConflict   Act = "team_conflict"
	Concern        Act = "yoyodyne-concern"
	Proposal       Act = "yoyodyne-proposal"
	Report         Act = "yoyodyne-report"
	LaneReport     Act = "yoyodyne-lane-report"
	PassRequest    Act = "yoyodyne-pass-request"
	Amendment      Act = "yoyodyne-amendment"
	WriteDocuments Act = "yoyodyne-artifact"
)

// Scope tells apart two ways of holding one act, where each is a handoff of its
// own.
type Scope string

const (
	// Unscoped is the act over any item, or over any report.
	Unscoped Scope = ""
	// InLane is the act held only over the items of the agent's own lane.
	InLane Scope = "in its lane"
	// Addressed is the act held only over reports addressed to the role.
	Addressed Scope = "addressed to it"
	// ProductDocuments and DesignDocuments are which documents an agent writes.
	ProductDocuments Scope = "product documents"
	DesignDocuments  Scope = "design documents"
)

// Giver is who or what hands the work over: an act, which any agent permitted
// it may take, or a party.
type Giver struct {
	Act   Act
	Scope Scope
	// Decision is the word of the act's own vocabulary that hands the work
	// over, where only one does.
	Decision string
	// Only narrows an act every role may take to the one role whose use of it
	// hands work over.
	Only domain.AgentRole

	Party Party
}

// By is a party as a giver.
func By(party Party) Giver { return Giver{Party: party} }

// In is the giver with the document's owner, where it is one, as the role the
// document names.
func (g Giver) In(named domain.AgentRole) Giver {
	g.Party = g.Party.named(named)
	return g
}

// Taker is who the work goes to. Where the registry has a rule it is the kind of
// entry and the facts the rule reads, and it is a party only where the registry
// has none.
type Taker struct {
	Kind   ownership.Kind
	Record ownership.Record
	// Hand is a rule that leaves the entry with a role and asks for the
	// operator's hand: the work goes to that hand.
	Hand bool

	Party Party
}

func asks(kind ownership.Kind, record ownership.Record) Taker {
	return Taker{Kind: kind, Record: record}
}

func to(party Party) Taker { return Taker{Party: party} }

// To is who takes the work. named is the role the work itself names, such as
// the owner of a document, and is read only where the taker depends on it.
func (t Taker) To(named domain.AgentRole) Party {
	if t.Kind == "" {
		return t.Party.named(named)
	}
	record := t.Record
	if record.Role == "" {
		record.Role = named
	}
	answer := ownership.Resolve(t.Kind, record)
	if t.Hand && answer.Hand != nil {
		return Operator
	}
	return Of(answer.Owner)
}

// Path is one way through the handoffs that a reader may choose to follow.
type Path string

const (
	// Delivery is the path a reader sees first, so it holds only the handoffs on
	// the way from what the operator wants to a landed change.
	Delivery    Path = "Delivery"
	Design      Path = "Design"
	Repair      Path = "Repair"
	StoppedWork Path = "Stopped work"
	Documents   Path = "Documents"
	// BetweenRoles is what the roles ask of one another beside that way: work
	// carried out in a role's own conversation, and a program manager's passes.
	BetweenRoles    Path = "Requests between the roles"
	ReachesOperator Path = "What reaches the operator"
)

// Paths is every path, in the order they are offered.
func Paths() []Path {
	return []Path{Delivery, Design, Repair, StoppedWork, Documents, BetweenRoles, ReachesOperator}
}

// Entry is one handoff.
type Entry struct {
	ID    ID
	Gives Giver
	Takes Taker
	// When is the settings the handoff depends on. An entry with none is fixed
	// in the code.
	When *Condition
	// Words say what is handed over, as an arrow's label.
	Words string
	Paths []Path
}

// InUse reports whether the handoff can happen under a configuration.
func (e Entry) InUse(c config.Config) bool { return e.When == nil || e.When.Holds(c) }

// Find is the entry with an identifier, and the zero entry where there is none.
func Find(id ID) Entry {
	for _, entry := range All() {
		if entry.ID == id {
			return entry
		}
	}
	return Entry{}
}

// TakerRole is the role that takes a handoff whose taker is one role whatever
// the work, and empty for any other. Code that hands over work the registry has
// no rule for asks it who the work is for.
func TakerRole(id ID) domain.AgentRole { return roleOf(Find(id).Takes.To("")) }

// GiverRole is the role that gives a handoff, where a role and not an act does.
func GiverRole(id ID) domain.AgentRole { return roleOf(Find(id).Gives.Party) }

func roleOf(party Party) domain.AgentRole {
	if role := domain.AgentRole(party); role.Valid() {
		return role
	}
	return ""
}
