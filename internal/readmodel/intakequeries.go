package readmodel

// The scheduled intake queries, counted for every surface
// (docs/designs/scheduled-message-intake.md, sections 1 and 8).
//
// The intake record holds the text of every message a query read. None of it
// reaches a surface: what is projected here is each query by name, how many
// messages it recorded, how each message's handling ended (started, ignored,
// of which how many because their sender is not listed, or could not start),
// how many still wait and for what, how many minutes it skipped as too large
// to read, how many windows and possibly missed stretches a source that
// returns only its newest messages left, how far it has read, how many runs in a row have failed, and how
// many questions wait, and on whom. IntakeQueries and
// IntakeQueryCounts carry no field a message's text, sender or link could be
// put in.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/intake"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// IntakeRecord is the intake record. It is satisfied by *intake.Records.
type IntakeRecord interface {
	Read() (intake.State, error)
}

// IntakeQueries is every query the intake record holds anything of, counted.
type IntakeQueries struct {
	Queries []IntakeQueryCounts `json:"queries"`
	// Unreadable is how many lines of the record could not be read.
	Unreadable int `json:"unreadable,omitempty"`
}

// IntakeQueryCounts is one query, counted, with no content.
type IntakeQueryCounts struct {
	Query string `json:"query"`
	// ReadUpTo is the time the query has read every message up to; zero
	// before it has been switched on.
	ReadUpTo time.Time `json:"read_up_to,omitzero"`
	// Messages is how many messages the query recorded first, and Ignored how
	// many of those were ignored because their sender is not listed.
	Messages int `json:"messages"`
	Ignored  int `json:"ignored,omitempty"`
	// Started, EndedIgnored and CouldNotStart count its messages by how their
	// handling ended: an item admitted, ignored for any reason (Ignored is the
	// part of these whose sender is not listed), or refused by the readiness
	// checks.
	Started       int `json:"started,omitempty"`
	EndedIgnored  int `json:"ended_ignored,omitempty"`
	CouldNotStart int `json:"could_not_start,omitempty"`
	// Waiting is how many of its messages have not ended: Unread still to be
	// read, AwaitingStart decided to start and not yet admitted, and the open
	// questions counted below.
	Waiting       int `json:"waiting,omitempty"`
	Unread        int `json:"unread,omitempty"`
	AwaitingStart int `json:"awaiting_start,omitempty"`
	// SkippedMinutes is how many one-minute windows the query skipped because
	// even one minute of messages was too large to read.
	SkippedMinutes int `json:"skipped_minutes,omitempty"`
	// SkippedWindows is how many windows a query whose source returns only its
	// newest messages skipped because the newest message alone was too large
	// to read, and MissedSpans how many stretches of time it recorded whose
	// messages may have been missed because the source returned only its
	// newest ones.
	SkippedWindows int `json:"skipped_windows,omitempty"`
	MissedSpans    int `json:"missed_spans,omitempty"`
	// FailedInARow is how many of its runs in a row have failed.
	FailedInARow int `json:"failed_in_a_row,omitempty"`
	// QuestionsOpen is how many of its questions wait for an answer: those
	// asked, split by whose they are as the ownership registry resolves them,
	// and those waiting unasked past questions_per_day. QuestionsUnanswered is
	// how many ended as ignored with nobody answering.
	QuestionsForProductManager int `json:"questions_for_product_manager,omitempty"`
	QuestionsForOperator       int `json:"questions_for_operator,omitempty"`
	QuestionsUnasked           int `json:"questions_unasked,omitempty"`
	QuestionsUnanswered        int `json:"questions_unanswered,omitempty"`
	// Says is the counts above as the one line `yoyo status` prints after the
	// query's name, in the machine's local time with the zone named. The
	// dashboard shows it as it stands and works nothing out itself.
	Says string `json:"says"`
}

// ReadIntakeQueries counts the intake record. A product with no record wired,
// or whose record holds nothing, reads nil and says nothing, so a project with
// no intake section shows exactly what it showed before intake existed.
func ReadIntakeQueries(record IntakeRecord) (*IntakeQueries, string) {
	if record == nil {
		return nil, ""
	}
	state, err := record.Read()
	if err != nil {
		return nil, fmt.Sprintf("the intake record could not be read: %v", err)
	}
	if len(state.Queries) == 0 && state.Unreadable == 0 {
		return nil, ""
	}
	counted := &IntakeQueries{Unreadable: state.Unreadable}
	for name, query := range state.Queries {
		counted.Queries = append(counted.Queries, IntakeQueryCounts{
			Query: name, ReadUpTo: query.ReadUpTo, Messages: query.Messages, Ignored: query.Ignored,
			SkippedMinutes: len(query.Skipped), SkippedWindows: len(query.SkippedWindows), MissedSpans: len(query.Missed), FailedInARow: query.FailedInARow,
		})
	}
	for _, message := range state.Messages {
		for index := range counted.Queries {
			if counted.Queries[index].Query == message.Query {
				countEnding(&counted.Queries[index], *message)
				countQuestion(&counted.Queries[index], *message)
			}
		}
	}
	for index := range counted.Queries {
		counted.Queries[index].Says = counted.Queries[index].says()
	}
	sort.Slice(counted.Queries, func(i, j int) bool { return counted.Queries[i].Query < counted.Queries[j].Query })
	return counted, ""
}

// countEnding counts one message by where its handling stands.
func countEnding(counts *IntakeQueryCounts, message intake.Recorded) {
	standing := message.Standing()
	if standing.Waits() {
		counts.Waiting++
	}
	switch standing {
	case intake.StandingStarted:
		counts.Started++
	case intake.StandingIgnored:
		counts.EndedIgnored++
	case intake.StandingCouldNotStart:
		counts.CouldNotStart++
	case intake.StandingUnread:
		counts.Unread++
	case intake.StandingAwaitingStart:
		counts.AwaitingStart++
	}
}

// countQuestion counts one message's question, where it has one. Whose an
// asked question is comes from the ownership registry, never from here.
func countQuestion(counts *IntakeQueryCounts, message intake.Recorded) {
	switch {
	case message.Ending == intake.EndingIgnored && message.EndingReason == intake.ReasonQuestionUnanswered && message.Answer == nil:
		counts.QuestionsUnanswered++
	case !message.QuestionOpen():
	case message.Asked == nil:
		counts.QuestionsUnasked++
	default:
		answer := ownership.Resolve(ownership.KindIntakeQuestion, ownership.Record{QuestionsToPerson: message.AskedOfPerson()})
		if answer.Owner.IsOperator() {
			counts.QuestionsForOperator++
		} else {
			counts.QuestionsForProductManager++
		}
	}
}

// RenderIntakeQueries is the intake queries as `yoyo status` prints them:
// nothing where the product has none, and otherwise one line for each query.
func (s Standing) RenderIntakeQueries() string {
	if s.IntakeQueriesProblem != "" {
		return "\nIntake queries: could not be read: " + s.IntakeQueriesProblem + "\n"
	}
	if s.IntakeQueries == nil {
		return ""
	}
	var text strings.Builder
	text.WriteString("\nIntake queries:\n")
	for _, query := range s.IntakeQueries.Queries {
		says := query.Says
		if says == "" {
			says = query.says()
		}
		fmt.Fprintf(&text, "  %s: %s\n", query.Query, says)
	}
	if s.IntakeQueries.Unreadable > 0 {
		fmt.Fprintf(&text, "  %d line(s) of the intake record could not be read\n", s.IntakeQueries.Unreadable)
	}
	return text.String()
}

// endedSays is how the query's messages ended, in words, and empty where none
// has.
func endedSays(query IntakeQueryCounts) string {
	var ended []string
	if query.Started > 0 {
		ended = append(ended, fmt.Sprintf("%d started work", query.Started))
	}
	if query.EndedIgnored > 0 {
		ended = append(ended, fmt.Sprintf("%d ignored", query.EndedIgnored))
	}
	if query.CouldNotStart > 0 {
		ended = append(ended, fmt.Sprintf("%d could not start", query.CouldNotStart))
	}
	if len(ended) == 0 {
		return ""
	}
	return "ended: " + strings.Join(ended, ", ")
}

// waitingSays is how many of the query's messages wait, and for what, and
// empty where none does.
func waitingSays(query IntakeQueryCounts) string {
	if query.Waiting == 0 {
		return ""
	}
	var what []string
	if query.Unread > 0 {
		what = append(what, fmt.Sprintf("%d to be read", query.Unread))
	}
	if questions := query.Waiting - query.Unread - query.AwaitingStart; questions > 0 {
		what = append(what, fmt.Sprintf("%d with a question open", questions))
	}
	if query.AwaitingStart > 0 {
		what = append(what, fmt.Sprintf("%d decided to start and not yet admitted", query.AwaitingStart))
	}
	return fmt.Sprintf("%d waiting (%s)", query.Waiting, strings.Join(what, ", "))
}

// says is one query's counts as one line, the words `yoyo status` prints after
// the query's name and the dashboard shows beside it: both read Says, which
// ReadIntakeQueries fills from this, so the two cannot word it differently.
func (query IntakeQueryCounts) says() string {
	const layout = "2006-01-02 15:04 MST"
	parts := []string{}
	if query.ReadUpTo.IsZero() {
		parts = append(parts, "not switched on yet")
	} else {
		parts = append(parts, "read up to "+query.ReadUpTo.Local().Format(layout))
	}
	parts = append(parts, fmt.Sprintf("%d message(s) recorded", query.Messages))
	if ended := endedSays(query); ended != "" {
		parts = append(parts, ended)
	}
	if query.Ignored > 0 {
		parts = append(parts, fmt.Sprintf("%d of them ignored because the sender is not listed", query.Ignored))
	}
	if waiting := waitingSays(query); waiting != "" {
		parts = append(parts, waiting)
	}
	if query.SkippedMinutes > 0 {
		parts = append(parts, fmt.Sprintf("%d minute(s) skipped as too large to read", query.SkippedMinutes))
	}
	if query.SkippedWindows > 0 {
		parts = append(parts, fmt.Sprintf("%d window(s) skipped because the newest message alone was too large to read", query.SkippedWindows))
	}
	if query.MissedSpans > 0 {
		parts = append(parts, fmt.Sprintf("%d stretch(es) of time in which messages may have been missed, because its source returns only its newest messages", query.MissedSpans))
	}
	if query.FailedInARow > 0 {
		parts = append(parts, fmt.Sprintf("its last %d run(s) failed", query.FailedInARow))
	}
	if query.QuestionsForProductManager > 0 {
		parts = append(parts, fmt.Sprintf("%d question(s) waiting on the Lead Product Manager", query.QuestionsForProductManager))
	}
	if query.QuestionsForOperator > 0 {
		parts = append(parts, fmt.Sprintf("%d question(s) waiting on you, a step only you can take because you reserved the query's questions for yourself; `yoyo intake list` names them and `yoyo intake answer` answers one", query.QuestionsForOperator))
	}
	if query.QuestionsUnasked > 0 {
		parts = append(parts, fmt.Sprintf("%d question(s) not yet asked, past the day's limit", query.QuestionsUnasked))
	}
	if query.QuestionsUnanswered > 0 {
		parts = append(parts, fmt.Sprintf("%d question(s) ended unanswered after %d days", query.QuestionsUnanswered, int(intake.QuestionLife.Hours()/24)))
	}
	return strings.Join(parts, "; ")
}
