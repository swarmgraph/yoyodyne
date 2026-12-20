package intake

// What the operator's own surfaces read of the record
// (docs/designs/scheduled-message-intake.md, sections 7 and 8).
//
// `yoyo intake list`, `show` and `answer` read the record at his terminal,
// and a question a query reserved for him (questions: person) is put to him in
// a direct message on Slack, or, where Slack is not in use, listed under
// "Yours to decide" by `yoyo status` at his terminal
// (internal/cli/intakestatus.go). All are his surfaces only: no role holds a
// tool that reads the record, and nothing here is delivered to a role's
// briefing or to a channel. The counts the dashboard and the rest of
// `yoyo status` show are the read model's, and carry none of this.

import (
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/intakerules"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// Standing is where one message's handling stands, as every surface counts
// and names it.
type Standing string

const (
	// StandingUnread is a message from a listed sender still to be read.
	StandingUnread Standing = "unread"
	// StandingQuestion is a message whose question is still open, asked or
	// waiting past the day's limit to be asked.
	StandingQuestion Standing = "question"
	// StandingAwaitingStart is a message decided to start whose item has not
	// been admitted: held by the intake hold, the day's limit, or its rule.
	StandingAwaitingStart Standing = "awaiting_start"
	// StandingStarted, StandingIgnored and StandingCouldNotStart are the three
	// ways a message's handling ends.
	StandingStarted       Standing = "started"
	StandingIgnored       Standing = "ignored"
	StandingCouldNotStart Standing = "could_not_start"
)

// Standing says where the message's handling stands. A late answer to start a
// message whose question had ended as ignored stands awaiting its start, as
// the start reads it (AwaitingStart).
func (r Recorded) Standing() Standing {
	switch {
	case r.AwaitingStart():
		return StandingAwaitingStart
	case r.Ending == EndingStarted:
		return StandingStarted
	case r.Ending == EndingCouldNotStart:
		return StandingCouldNotStart
	case r.Ending == EndingIgnored, r.EndedIgnored():
		return StandingIgnored
	case r.QuestionOpen():
		return StandingQuestion
	case r.Waiting():
		return StandingUnread
	}
	// A decision recorded and not yet carried out, such as a start the next
	// pass admits.
	return StandingAwaitingStart
}

// EndedIgnored reports a message whose handling came to ignore: an ending
// line saying so, the reader's own decision to ignore, which records no
// ending line, or an answer of ignore.
func (r Recorded) EndedIgnored() bool {
	switch {
	case r.Answer != nil:
		return r.Answer.Decision == DecisionIgnore
	case r.Ending != "":
		return r.Ending == EndingIgnored
	}
	return r.Decided != nil && r.Decided.Decision == DecisionIgnore
}

// Waits reports a message whose handling has not ended.
func (s Standing) Waits() bool {
	return s == StandingUnread || s == StandingQuestion || s == StandingAwaitingStart
}

// Listed is every message the record holds, newest sent first, and by number
// where two were sent in the same second.
func (s State) Listed() []Recorded {
	listed := make([]Recorded, 0, len(s.Messages))
	for _, message := range s.Messages {
		listed = append(listed, *message)
	}
	sort.Slice(listed, func(i, j int) bool {
		if !listed[i].SentAt.Equal(listed[j].SentAt) {
			return listed[i].SentAt.After(listed[j].SentAt)
		}
		return listed[i].Number < listed[j].Number
	})
	return listed
}

// MaxReaderLineBytes bounds the one line of the reader's own words the
// operator is shown with a question reserved for him.
const MaxReaderLineBytes = 300

// QuestionRule is one rule a question names, with its wording from the rules
// document.
type QuestionRule struct {
	ID      string
	Wording string
}

// OperatorQuestion is a question a query reserved for the operator, as his
// own surfaces show it: the query, the sender, the rules that might apply, the
// link to the source message exactly as the source gave it, and one line of
// the reader's words. Nothing of it reaches a role or a channel.
type OperatorQuestion struct {
	Number string
	Query  string
	// Sender is the sender where the query lists it, and otherwise the words
	// a sender not on a list.
	Sender  string
	SentAt  time.Time
	AskedAt time.Time
	Size    int
	// Rules are the rules the reader named that the document holds now, and
	// Dropped how many it named that the document does not.
	Rules   []QuestionRule
	Dropped int
	// Link is the source's link, unchanged, and empty where it gave none.
	Link string
	// ReaderLine is at most MaxReaderLineBytes of what the reader wrote about
	// the message, with secrets removed, on one line. ByHarness says the
	// harness wrote the question itself because the reader could not decide,
	// so the line is the harness's words rather than the reader's.
	ReaderLine string
	ByHarness  bool
}

// OpenOperatorQuestions is the number of every question asked of the operator
// and still open, oldest asked first.
func (s State) OpenOperatorQuestions() []string {
	var open []Recorded
	for _, message := range s.Messages {
		if message.AskedOfPerson() && message.QuestionOpen() {
			open = append(open, *message)
		}
	}
	sort.Slice(open, func(i, j int) bool {
		if !open[i].Asked.At.Equal(open[j].Asked.At) {
			return open[i].Asked.At.Before(open[j].Asked.At)
		}
		return open[i].Number < open[j].Number
	})
	numbers := make([]string, 0, len(open))
	for _, message := range open {
		numbers = append(numbers, message.Number)
	}
	return numbers
}

// QuestionForOperator is one message's question as the operator is shown it,
// with the rules it names read from the document as it stands now and the
// reader's words passed through redact before they are cut to one line.
func QuestionForOperator(message Recorded, declared config.IntakeQuery, rules intakerules.Rules, redact func(string) string) OperatorQuestion {
	question := OperatorQuestion{
		Number: message.Number, Query: message.Query, Sender: listedSender(declared, message.Sender),
		SentAt: message.SentAt, Size: message.Size, Link: message.Link,
	}
	if message.Asked != nil {
		question.AskedAt = message.Asked.At
	}
	held, dropped := candidates(message, rules)
	question.Dropped = dropped
	for _, rule := range held {
		question.Rules = append(question.Rules, QuestionRule{ID: rule.ID, Wording: oneline.Fold(rule.Description, 500)})
	}
	if decided := message.Decided; decided != nil {
		question.ByHarness = decided.ByHarness
		words := decided.Question
		if strings.TrimSpace(words) == "" {
			words = decided.Reason
		}
		if redact != nil {
			words = redact(words)
		}
		question.ReaderLine = oneline.Bound(words, MaxReaderLineBytes)
	}
	return question
}
