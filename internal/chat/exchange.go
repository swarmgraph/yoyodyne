package chat

// Asking another role something, from inside a conversation.
//
// A conversation is where a role does its reasoning, and it is where the
// question it cannot answer itself turns up. Before this, a question the product
// manager had for the architect cost either the operator relaying it by hand or
// a whole work-item cycle; now the role asks, the harness carries the question
// and brings the answer back inside the same reply, and the operator reads the
// exchange afterwards rather than being the wire.
//
// Nothing about the conversation's own authority changes. What comes back is
// judgement with no action authority in it, so a role that acts
// on an answer is doing exactly what it could already do on its own opinion —
// which is the point of a channel that moves opinion and nothing else.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/exchange"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// maxExchangeEventTextBytes bounds what one round's words come to in the
// conversation's own log. The exchange record holds the thread verbatim, so this
// is an excerpt pointing at it rather than a second copy of it: an answer can run
// to sixteen kilobytes, and a log that carried every one of them twice would be
// the event log the record exists not to be.
const maxExchangeEventTextBytes = 512

// Exchanges is the inter-role ask channel as a conversation reaches it. It is
// satisfied by exchange.Conductor, and it is deliberately narrow: a conversation
// hands over one ask and is handed back the exchange as it now stands. It never
// reaches the record, the cap, or the escalation, all of which are the harness's.
type Exchanges interface {
	Put(ctx context.Context, ask exchange.Ask, asker exchange.Party) (exchange.Exchange, error)
	Charge(id string, costUSD float64) (exchange.Exchange, error)
}

// ExchangeRound is one round of asking, as the operator reads it in the reply
// that conducted it. The whole thread is durable and `yoyo exchange` shows it;
// this is what the operator is told at the time, so a conversation that went and
// asked somebody something says so where they are already looking.
type ExchangeRound struct {
	ID string `json:"id"`
	// Asked is the role that answered, Round is which round this was, and Rounds
	// is the cap the exchange was opened with. The two numbers are always
	// reported together: a thread at round two of ten and one at round nine of
	// ten read very differently.
	Asked  domain.AgentRole `json:"asked"`
	Round  int              `json:"round"`
	Rounds int              `json:"rounds"`
	// CostUSD is what the whole exchange has cost so far, not this round alone.
	// It is beside the rounds because what an operator wants to know about a
	// conversation between two agents is what it has come to in total.
	CostUSD  float64 `json:"cost_usd"`
	State    string  `json:"state"`
	Question string  `json:"question,omitempty"`
	Answer   string  `json:"answer,omitempty"`
	// Problem is why this round produced no answer, or why the ask went nowhere
	// at all. A refused ask is reported rather than swallowed: the conversation
	// carries on, and an operator reading the reply should not have to guess that
	// a question was asked and lost.
	Problem string `json:"problem,omitempty"`
	// Settled is what the asker recorded when it closed the exchange.
	Settled string `json:"settled,omitempty"`
}

// AskError reports a turn that carried an ask block the harness could not read.
// Like a proposal block it is not a broken conversation: the turn completed and
// the answer is real. What is lost is the question one role was trying to put to
// another, which is why it is said out loud.
type AskError struct {
	Err error
}

func (e *AskError) Error() string {
	return "an ask the harness cannot read: " + e.Err.Error()
}

func (e *AskError) Unwrap() error { return e.Err }

// errNoExchanges reports a conversation with no channel wired to it. Such a
// conversation still discusses the product; it simply cannot ask anybody
// anything, and says so rather than appearing to have asked and been ignored.
var errNoExchanges = errors.New("no ask channel is wired to this conversation, so there is nobody to ask")

// conducted is one ask carried out: what the operator is told, and what the
// asking role is handed back on its next round.
type conducted struct {
	round    ExchangeRound
	delivery string
	// chargeTo is the exchange the next provider invocation belongs to, where
	// there is one. The invocation that produced the question is part of what the
	// asker was already doing; the one it takes only because an answer came back
	// is the exchange's, and charging it is what makes the figure beside the
	// rounds the whole cost of the conversation between the two roles.
	chargeTo string
}

// conductAsk carries one ask and returns what to tell the operator and what to
// hand the asking role. It never fails the turn: an ask that could not be
// carried is reported as exactly that, and the conversation carries on with the
// role told its question went unanswered — the same shape a failed tracker
// action already has, and for the same reason.
func (s *Session) conductAskWithoutToolAudit(ctx context.Context, ask exchange.Ask) conducted {
	if ask.AsksOperator() {
		return putToOperator(ask)
	}
	if s.options.Exchanges == nil {
		return conducted{
			round:    ExchangeRound{Asked: ask.Role, Problem: errNoExchanges.Error(), Question: oneLineAsk(ask)},
			delivery: askUnavailable(errNoExchanges),
		}
	}
	asker := exchange.Party{
		Role:         s.state.Role,
		Agent:        s.options.Agent,
		Conversation: s.state.ConversationID,
	}
	recorded, err := s.options.Exchanges.Put(ctx, ask, asker)
	if err != nil && recorded.ID == "" {
		// Nothing was opened and nothing was spent: the ask named an exchange that
		// is not there, or one this role may not continue.
		return conducted{
			round:    ExchangeRound{Asked: ask.Role, Problem: singleLine(err.Error(), maxTrackerFailureBytes), Question: oneLineAsk(ask)},
			delivery: askUnavailable(err),
		}
	}

	round := ExchangeRound{
		ID:       recorded.ID,
		Asked:    recorded.Answerer.Role,
		Round:    recorded.Spent(),
		Rounds:   recorded.MaxRounds,
		CostUSD:  recorded.CostUSD(),
		State:    recorded.State(),
		Settled:  recorded.Settled,
		Question: oneLineAsk(ask),
	}
	if last := recorded.Rounds; len(last) > 0 {
		round.Answer = last[len(last)-1].Answer
		round.Problem = last[len(last)-1].Problem
	}
	if err != nil && round.Problem == "" {
		round.Problem = singleLine(err.Error(), maxTrackerFailureBytes)
	}

	result := conducted{round: round}
	switch {
	case ask.Closing():
		result.delivery = askClosed(recorded)
	case !recorded.Open():
		// The cap refused this round and closed the exchange. There is no answer
		// to deliver, and what the asker is told must not read as an invitation to
		// ask again — the thread it would ask in no longer exists.
		result.delivery = askExhausted(recorded)
	case len(recorded.Rounds) == 0:
		result.delivery = askUnavailable(err)
	default:
		result.delivery = recorded.Delivery()
		result.chargeTo = recorded.ID
	}
	s.recordExchange(recorded, round)
	return result
}

// reportsAskOfOperator reports a reply carrying a report that takes its ask of
// the operator to him. He answers on no exchange and reads no conversation he
// is not in, so what reaches him is the report: one at warning or above,
// addressed to no role, beyond those already covering the reply's escalations
// to him, which are held to the same rule (unreportedEscalations).
func reportsAskOfOperator(parsed parsedReply) bool {
	needed := 1
	for _, action := range parsed.Actions {
		if action.escalates() && action.escalatedTo() == "" {
			needed++
		}
	}
	unaddressed := 0
	for _, entry := range parsed.Reports {
		if entry.For == "" && (entry.Severity == report.SeverityWarning || entry.Severity == report.SeverityCritical) {
			unaddressed++
		}
	}
	return unaddressed >= needed
}

// putToOperator is an ask naming the operator for a reason on his closed list,
// which refuseUnauthorizedAsk has already checked, together with the report in
// the same reply that carries it to him. He answers on no exchange, so nothing
// is opened or spent: the report is what reaches him, the question is listed
// with the reply as well, and the asking role carries on without an answer.
func putToOperator(ask exchange.Ask) conducted {
	return conducted{
		round: ExchangeRound{
			Asked:    ask.Role,
			State:    "put to the operator through this reply's report, for " + ask.OperatorReason.Says(),
			Question: oneLineAsk(ask),
		},
		delivery: "# Your ask\n\nYour question is the operator's, for " + ask.OperatorReason.Says() +
			". It reaches him through the report you filed with it, not through an exchange, so nothing answers it now. Carry on without an answer, say plainly what you asked him and why only he can answer it, and do not ask it again in this reply.\n",
	}
}

// reportExchanges tells the operator what one role asked another while it was
// answering them. Like the tracker actions it prints nothing when there was
// nothing, and it prints the rounds that produced no answer beside the ones that
// did: a role that asked and was not answered is about to reason from a gap.
func (s *Session) reportExchanges(out io.Writer, reply Reply) {
	if len(reply.Exchanges) == 0 {
		return
	}
	fmt.Fprintf(out, "the %s asked another role (%d round(s)):\n", RoleTitle(s.state.Role), len(reply.Exchanges))
	for _, round := range reply.Exchanges {
		fmt.Fprintf(out, "  asked the %s: %s\n", RoleTitle(round.Asked), round.Question)
		switch {
		case round.ID != "":
			fmt.Fprintf(out, "    %s, %s, round %d of %d, %s\n",
				round.ID, round.State, round.Round, round.Rounds, money(round.CostUSD))
		case round.State != "":
			fmt.Fprintf(out, "    %s\n", round.State)
		}
		if round.Settled != "" {
			fmt.Fprintf(out, "    settled: %s\n", round.Settled)
		}
		if round.Problem != "" {
			fmt.Fprintf(out, "    unanswered: %s\n", round.Problem)
		}
	}
	fmt.Fprintln(out, "  `yoyo exchange show <id>` is the whole of what was said.")
	fmt.Fprintln(out)
}

// recordExchange writes the round into the conversation's own log. The exchange
// itself is the record of what was said; this is the conversation saying that
// its own reasoning went and asked somebody, which is the thing a reader of one
// record without the other would otherwise be missing.
func (s *Session) recordExchange(recorded exchange.Exchange, round ExchangeRound) {
	event := execution.EventExchangeRound
	if !recorded.Open() {
		event = execution.EventExchangeClosed
	}
	// What was said travels with it, bounded and on one line. The exchange itself
	// holds the whole thread; what this carries is enough for somebody following
	// along elsewhere to know whether to go and read it.
	said := round.Answer
	if said == "" {
		said = round.Problem
	}
	if err := s.emit(event, map[string]any{
		"exchange": recorded.ID,
		"asked":    string(recorded.Answerer.Role),
		"round":    round.Round,
		"rounds":   recorded.MaxRounds,
		"state":    recorded.State(),
		"outcome":  string(recorded.Outcome),
		"cost_usd": recorded.CostUSD(),
		"question": singleLine(round.Question, maxExchangeEventTextBytes),
		"text":     singleLine(said, maxExchangeEventTextBytes),
	}); err != nil {
		s.notice("the exchange was conducted and this conversation's log could not record it: %s",
			singleLine(err.Error(), maxTrackerFailureBytes))
	}
}

// chargeExchange attributes to an exchange what the invocation carrying its
// answer cost. It is best-effort in the same way the cost line is: nothing
// decides anything from this number, and a conversation that could not update it
// is not one to fail.
func (s *Session) chargeExchange(id string, costUSD float64) {
	if id == "" || s.options.Exchanges == nil {
		return
	}
	if _, err := s.options.Exchanges.Charge(id, costUSD); err != nil {
		s.notice("what the exchange %s cost could not be updated: %s", id, singleLine(err.Error(), maxTrackerFailureBytes))
	}
}

// askUnavailable is what the asking role is told when its question reached
// nobody. It says the ask failed and does not invite a retry: a role that reads
// "try again" against a cap or a missing channel would spend the rest of the
// message doing exactly that.
func askUnavailable(cause error) string {
	return "# Your ask\n\nThe question you asked did not reach anybody: " +
		singleLine(cause.Error(), maxTrackerFailureBytes) +
		"\n\nCarry on answering the operator without it, and say plainly that you asked and did not get an answer. Do not ask the same thing again in this reply.\n"
}

// askRefused is what the asking role is told when it put a question to a role
// it may not ask. It says the rest of its reply was carried out, so the role does
// not issue the same actions again, and it does not invite a retry.
func askRefused(cause error) string {
	why := cause.Error()
	var refusal *AuthorityError
	if errors.As(cause, &refusal) && strings.TrimSpace(refusal.Reason) != "" {
		why = "you may not ask for " + refusal.Refused + ": " + refusal.Reason
	}
	return "# Your ask\n\nThe question you asked was not put to anybody, because " +
		singleLine(why, maxTrackerFailureBytes) +
		". Everything else your reply asked for was carried out as usual.\n\nCarry on without an answer, and say plainly that the question was not put. Do not ask the same role again in this reply.\n"
}

// OperatorAskStepError is an ask naming the operator, for a reason on his
// closed list, whose question asks him for a step that cannot be taken or is
// not his (ownership.CheckOperatorStep).
type OperatorAskStepError struct {
	Cause error
}

func (e *OperatorAskStepError) Error() string {
	return "the step it asks of the operator does not hold: " + e.Cause.Error()
}

func (e *OperatorAskStepError) Unwrap() error { return e.Cause }

// refuseOperatorAskStep checks the step an ask naming the operator asks of
// him, as a report handling or an escalation naming him is checked, before the
// ask is put to him: a "protected-file" question has to name a file or a
// configuration section beyond every grant that exists, an "own-hold" question
// a hold of his that still stands, and no question may ask him to restart part
// of the product. The question is the step, because it is what he is asked.
// refuseUnauthorizedAsk has already held the ask to his closed list; this needs
// the repository and his holds, which only the session reads. A
// "repository-setting" question that only asks him to confirm a setting the
// harness read is refused with the reading, and one that stands is put to him
// with what the harness read of the repository's settings beside it.
func (s *Session) refuseOperatorAskStep(ask *exchange.Ask) error {
	if ask == nil || !ask.AsksOperator() || ask.Closing() {
		return nil
	}
	world := s.stepWorld()
	if err := ownership.CheckOperatorStep(ask.OperatorReason, ask.Question, nil, world); err != nil {
		return &OperatorAskStepError{Cause: err}
	}
	ask.Question = ownership.WithRepositoryReading(ask.OperatorReason, ask.Question, world)
	return nil
}

// refusedAskSays is a refused ask in ordinary words, for the operator and for
// the record of a pass. cause is why it was refused, where it is known.
func refusedAskSays(asker domain.AgentRole, ask exchange.Ask, cause error) string {
	var step *OperatorAskStepError
	if errors.As(cause, &step) {
		return fmt.Sprintf("the %s asked the operator a question whose step does not hold, so the question was handed back and the rest of that reply was carried out: %s",
			RoleTitle(asker), singleLine(step.Cause.Error(), maxTrackerFailureBytes))
	}
	if ask.AsksOperator() && ask.OperatorReason.Valid() && ownership.CheckCredential(ask.OperatorReason, ask.Credential) != nil {
		if ask.OperatorReason != ownership.OperatorCredential {
			return fmt.Sprintf("the %s asked the operator a question for %q with a \"credential\" field, which only a question under \"credential\" takes, so the question was handed back and the rest of that reply was carried out", RoleTitle(asker), ask.OperatorReason)
		}
		if ask.Credential != nil && ask.Credential.Needs == ownership.CredentialReadAccess {
			return fmt.Sprintf("the %s asked the operator for read access to %s, which a role could be given and is not his, so the question was handed back with the rung to use instead (%s) and the rest of that reply was carried out", RoleTitle(asker), strings.TrimSpace(ask.Credential.What), ownership.Rung(asker))
		}
		return fmt.Sprintf("the %s asked the operator a question under \"credential\" without naming a secret or account only a person holds, which cannot be told from read access a role lacks, so the question was handed back with the rung to use instead (%s) and the rest of that reply was carried out", RoleTitle(asker), ownership.Rung(asker))
	}
	if ask.AsksOperator() && ask.OperatorReason.Valid() {
		return fmt.Sprintf("the %s asked the operator a question with no report at warning or above to carry it to him, so the question was handed back and the rest of that reply was carried out", RoleTitle(asker))
	}
	if ask.AsksOperator() {
		return fmt.Sprintf("the %s asked the operator a question for no reason on his closed list, so the question was handed back with the rung to use instead (%s) and the rest of that reply was carried out", RoleTitle(asker), ownership.Rung(asker))
	}
	if ask.Role == asker {
		return fmt.Sprintf("the %s put a question to its own role, which it may not do, so the question was handed back and the rest of that reply was carried out", RoleTitle(asker))
	}
	return fmt.Sprintf("the %s asked the %s a question, which it may not do, so the question was handed back and the rest of that reply was carried out", RoleTitle(asker), RoleTitle(ask.Role))
}

// askExhausted is what the asking role is told when its exchange reached the
// round limit it was opened with. It says the exchange is over and that the
// operator has it, because a role told only "refused" asks the same thing again
// in a fresh thread and spends the whole limit twice.
func askExhausted(recorded exchange.Exchange) string {
	return fmt.Sprintf("# Your ask\n\nExchange %s has spent all %d of the rounds it was opened with and is closed as unresolved, costing %s. The operator has been told, with the question left unsettled. Carry on answering them without an answer to it, say plainly what was not settled, and do not open another exchange about the same question in this reply.\n",
		recorded.ID, recorded.MaxRounds, recorded.CostText())
}

// askClosed is what the asking role is told when it closed an exchange itself.
func askClosed(recorded exchange.Exchange) string {
	return fmt.Sprintf("# Your ask\n\nExchange %s is closed after %d round(s), costing %s. Carry on answering the operator.\n",
		recorded.ID, recorded.Spent(), recorded.CostText())
}

// oneLineAsk names what an ask asked for, for a listing the operator reads.
func oneLineAsk(ask exchange.Ask) string {
	if ask.Closing() {
		return "closed the exchange: " + singleLine(ask.Settled, maxTrackerFailureBytes)
	}
	return singleLine(ask.Question, maxTrackerFailureBytes)
}

// refuseUnauthorizedAsk is the authority check for the block. It is here rather
// than beside the tracker's so that what an ask may not do stays next to what an
// ask is.
func refuseUnauthorizedAsk(authority Authority, parsed parsedReply) error {
	if parsed.Ask == nil {
		return nil
	}
	if !authority.Asks {
		return &AuthorityError{
			Role:    authority.Role,
			Refused: "a question put to another role",
			Reason:  "the ask channel is between the roles that hold judgement about the product, and this role says what it needs in prose instead",
		}
	}
	// A follow-up in a thread names no role, and there is nothing here to check
	// against: who is being asked was decided when the exchange opened and passed
	// this check then, and the conductor holds the thread to it.
	if parsed.Ask.Role == "" {
		return nil
	}
	// The operator is on no rung of the escalation ladder, so a question for him
	// passes only with a reason on his closed list, and a refusal names the rung
	// this role takes it to instead.
	if parsed.Ask.AsksOperator() {
		if err := ownership.CheckOperatorRouting(authority.Role, parsed.Ask.OperatorReason); err != nil {
			return &AuthorityError{
				Role:    authority.Role,
				Refused: "a question put to the operator",
				Reason:  err.Error(),
			}
		}
		// Read access a role lacks is a capability the harness lacks, never his.
		if err := ownership.CheckCredential(parsed.Ask.OperatorReason, parsed.Ask.Credential); err != nil {
			return &AuthorityError{
				Role:    authority.Role,
				Refused: "a question put to the operator",
				// The rung comes first: the hand-back is cut to one bounded line.
				Reason: ownership.Rung(authority.Role) + ", because " + err.Error(),
			}
		}
		if !reportsAskOfOperator(parsed) {
			return &AuthorityError{
				Role:    authority.Role,
				Refused: "a question put to the operator with no report carrying it",
				Reason: fmt.Sprintf("he is on no exchange, so the question reaches him only through a report at %q severity or above in the same reply, addressed to no role, that asks it; file one beside the ask",
					report.SeverityWarning),
			}
		}
		return nil
	}
	if parsed.Ask.Role == authority.Role {
		return &AuthorityError{
			Role:    authority.Role,
			Refused: "a question put to its own role",
			Reason:  "an exchange is between two roles; ask the role that holds the judgement you are missing",
		}
	}
	if asked, known := AuthorityFor(parsed.Ask.Role); !known || !asked.Answers {
		return &AuthorityError{
			Role:    authority.Role,
			Refused: fmt.Sprintf("a question put to the %s", RoleTitle(parsed.Ask.Role)),
			Reason:  "the roles that answer on this channel are " + strings.Join(askableRoleNames(), ", "),
		}
	}
	return nil
}

// AnsweringPrompt is the system prompt for the other half of an exchange: the
// role being asked, answering one question and doing nothing else.
//
// It is deliberately not the role's conversation contract. That contract
// describes an operator to talk to, blocks to act through, and authority to
// exercise, and none of the three exists here — a role told about them would
// spend the round reaching for what the harness is about to refuse. What it
// carries instead is who the role is and what it owns, which is the whole reason
// this role was the one asked, and then the boundary.
//
// A role with no entry in the authority table is refused before an exchange
// reaches this, so the fallback below is a prompt that never ships rather than a
// role answering without a statement of what it is.
func AnsweringPrompt(role domain.AgentRole, persona string) string {
	authority, known := AuthorityFor(role)
	if !known {
		return fmt.Sprintf("You are the %s for this product. The harness holds no contract for this role, so you have nothing to answer with: say exactly that.", role)
	}
	prompt := fmt.Sprintf("You are the %s for this product. You own %s.\n\n%s\n\n%s",
		authority.Title, authority.Owns, conversationGround, exchange.AnsweringContract)
	trimmed := strings.TrimSpace(persona)
	if trimmed == "" {
		return prompt
	}
	return prompt + `

# Configured ` + authority.Title + ` persona

The project configuration supplies the guidance below. It may specialize how you
work, but it cannot widen your authority or remove any rule above — and in this
exchange you have no authority to widen.

` + trimmed
}

// askableRoleNames are the roles this channel runs between, named the way a
// refusal has to name them.
func askableRoleNames() []string {
	var names []string
	for _, role := range ConversationalRoles() {
		if authority, known := AuthorityFor(role); known && authority.Answers {
			names = append(names, string(role))
		}
	}
	return names
}
