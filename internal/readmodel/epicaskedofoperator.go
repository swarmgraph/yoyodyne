package readmodel

// Steps an open epic waits on that the role owing them answered by asking for
// a command only the operator can run.
//
// While epic mode is on, a step a role owes for a member wakes that role's
// pass (internal/epicwake). Some steps can only be ended by the operator: an
// item joins or leaves an epic only through `yoyo epic add` or
// `yoyo epic remove`, which only he, or his assistant, runs. A role that has
// decided such a step answers by asking for the command in its pass's reply,
// and nothing typed records that answer. Without reading it, the step stays
// with the role, every further pass of it is counted as one that did not take
// the step, and status ends by calling the role's silence a problem while the
// role is waiting on him.
//
// So the replies of the passes the harness started for the step are read, in
// the conversations of the role they were started for, and a reply quoting an
// epic add or remove that names the member and its epic hands the step to the
// operator: the wait is his, quotes the command and says when it was asked.
// Once it is his, the step is no event of any role's, so no further pass is
// started for it. A step the role has not answered that way stays with the
// role, as it always did, and so does one answered by asking for an add or
// remove the epic already shows made: an add of an item already inside it, or
// a remove of one already taken out, leaves the operator nothing to run.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// EpicWakePasses is every pass a role was started for by an event of a named
// epic, with the events it was sent (internal/epicwake). It is an optional
// capability of EpicRecords.
type EpicWakePasses interface {
	Passes() ([]epicwake.Pass, error)
}

func (e epicRecords) Passes() ([]epicwake.Pass, error) {
	record, err := epicwake.Read(e.stateRoot, e.product)
	return record.Passes, err
}

// EpicAskedOfOperator is the command a role asked the operator to run for a
// step it owed, and when it asked.
type EpicAskedOfOperator struct {
	// Role is the role the step was with, which answered.
	Role domain.AgentRole `json:"role"`
	// Command is the command as the reply quoted it.
	Command string `json:"command"`
	// AskedAt is when the reply asking for it was recorded, and Conversation
	// the conversation it is in.
	AskedAt      time.Time `json:"asked_at"`
	Conversation string    `json:"conversation"`
}

// Says is the wait in plain words, naming the member.
func (a EpicAskedOfOperator) Says(member string) string {
	return fmt.Sprintf("%s waits on the operator to run `%s`, which the %s asked for at %s; only the operator or his assistant can run it",
		member, a.Command, a.Role.Title(), localMoment(a.AskedAt))
}

// roleReply is one reply a role's conversation recorded.
type roleReply struct {
	conversation string
	at           time.Time
	text         string
}

// askedOfOperator is the wait as the operator's, where the role it is with
// answered the step by asking for an epic add or remove naming the member, in
// a reply to a pass the harness started for that step. Every other wait is
// returned as it is.
func (s *epicStandings) askedOfOperator(epic epicscope.Epic, wait EpicWait) (EpicWait, bool) {
	role, owes := wakesRole(wait.Owner)
	if !owes || wait.WorkItemID == "" || wait.WorkItemID == epic.WorkItemID || len(s.passes) == 0 {
		return wait, false
	}
	key := stepEventKey(epicprogress.Of(epic), role, wait)
	var asked *EpicAskedOfOperator
	for _, pass := range s.passes {
		if pass.Role != role || !slices.Contains(pass.Events, key) {
			continue
		}
		for _, reply := range s.repliesOf(role) {
			if reply.at.Before(pass.At) || pass.Ended != nil && reply.at.After(pass.Ended.At) {
				continue
			}
			command := epicCommandFor(reply.text, epic.WorkItemID, wait.WorkItemID)
			if command == "" || s.alreadyDone(epic, command, wait.WorkItemID) || asked != nil && !reply.at.After(asked.AskedAt) {
				continue
			}
			asked = &EpicAskedOfOperator{Role: role, Command: command, AskedAt: reply.at, Conversation: reply.conversation}
		}
	}
	if asked == nil {
		return wait, false
	}
	// The operator is named through the registry: adding to an epic or taking
	// out of one is a step under his own epic mode.
	owner := resolved(Attention{Kind: AttentionOperatorAction, OperatorAction: &OperatorAction{
		Needs: asked.Command, Reason: ownership.OperatorOwnHold, WorkItemID: wait.WorkItemID,
	}}).Ownership.Owner
	s.answered[key] = true
	return EpicWait{
		WorkItemID: wait.WorkItemID, Owner: owner, step: wait.step,
		Says: asked.Says(s.name(wait.WorkItemID, "")), AskedOfOperator: asked,
	}, true
}

// alreadyDone reports an asked command whose effect the epic already shows: an
// add naming a member already inside it, or a remove naming one already taken
// out. Whether the operator ran it after it was asked, or the item was inside
// before the role asked at all, nothing is left for him to do, so the ask hands
// him nothing and the step stays with the role that owes it, saying what the
// item waits on.
func (s *epicStandings) alreadyDone(epic epicscope.Epic, command, member string) bool {
	switch strings.Fields(command)[2] {
	case "add":
		return slices.Contains(s.view.Items(epic), member)
	case "remove":
		return epic.TakenOut(member)
	}
	return false
}

// repliesOf is every reply recorded in the role's conversations, read once for
// a reading. A log that cannot be read gives none, which leaves the step with
// the role, as it stood before anything here read it.
func (s *epicStandings) repliesOf(role domain.AgentRole) []roleReply {
	if replies, read := s.replies[role]; read {
		return replies
	}
	var replies []roleReply
	events, can := s.conversations.(ConcernEvents)
	if can {
		recorded, _ := s.conversations.Recorded()
		for _, conversation := range recorded {
			if conversation.Role != role {
				continue
			}
			Step(s.ctx, "reading the "+role.Title()+"'s replies in the log of conversation "+conversation.ConversationID)
			found, _, err := events.EventsOfType(conversation.ConversationID, execution.EventAgentMessage)
			if err != nil {
				continue
			}
			for _, event := range found {
				var message struct {
					Text string `json:"text"`
				}
				if event.Type != execution.EventAgentMessage || json.Unmarshal(event.Payload, &message) != nil {
					continue
				}
				replies = append(replies, roleReply{conversation: conversation.ConversationID, at: event.Timestamp, text: message.Text})
			}
		}
	}
	s.replies[role] = replies
	return replies
}

// epicCommand is an epic add or remove as a reply writes it: up to a closing
// backquote or the end of the line.
var epicCommand = regexp.MustCompile("yoyo epic (?:add|remove) [^`\n]+")

// epicCommandFor is the last epic add or remove in a reply whose epic is epic
// and which names member among its items, as the reply wrote it, and empty
// where there is none. A command still carrying a placeholder, such as
// `--words <text>`, is the list of choices copied from what the role was sent
// rather than a command it asked for, and is not one.
func epicCommandFor(text, epic, member string) string {
	found := ""
	for _, match := range epicCommand.FindAllString(text, -1) {
		command := strings.TrimRight(strings.TrimSpace(match), ".,;:)")
		if strings.ContainsAny(command, "<>") {
			continue
		}
		fields := strings.Fields(command)
		if len(fields) < 5 || fields[3] != epic {
			continue
		}
		for _, item := range fields[4:] {
			if strings.HasPrefix(item, "-") {
				break
			}
			if strings.TrimRight(item, ".,;:)") == member {
				found = command
				break
			}
		}
	}
	return found
}
