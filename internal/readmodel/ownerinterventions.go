package readmodel

// The operator's interventions, counted over the last day and week by week.
//
// The factory-flow program manager measures its lane in how often the operator
// has to step in, and the measure needs a count somebody can read. Three things
// are counted, each from a record that already exists:
//
//   - an ask: a report handling that names the operator, which is the harness
//     putting something in front of him (report.Handling's NeedsOperator,
//     OperatorReason, or Hand);
//   - a message: the operator, or somebody typing for him, sending a role a
//     message, recorded in the intervention log as intervention.KindMessage;
//   - a hand step: every other entry in the intervention log, whether the
//     harness carried it out on his word or somebody recorded it afterwards.
//
// Each says whether it was truly one only a person could take, where its record
// says: an ask is when it names a reason from the operator's closed list and is
// not the harness's missing capability; a hand step is when whoever recorded it
// said so. A message says nothing either way. The count is a floor for the
// reason the count per merged change is (InterventionsFloor).
//
// Each also carries the time it took the operator, by the architect's decision
// timing-the-owners-attention (docs/decisions). A step whose record says how
// long it took carries that: recorded time. An ask, a message, and a step the
// harness carried out on his word record only the moment they happened, so
// each is given an estimate from the words it held: estimated time. The two
// are always shown apart. Each stretch puts interventions close together into
// one sitting before adding up, so a burst of quick replies is not counted as
// many separate minutes (sittingTime).
//
// Weeks are seven days back from the moment of the reading rather than calendar
// weeks, so the latest week is always the last seven days and nothing is left
// out at a boundary; the delivery measures (delivery.go) are the calendar view.

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/intervention"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// InterventionLog is the recorded hand steps and messages. It is satisfied by
// *runstate.InterventionStore.
type InterventionLog interface {
	List() ([]intervention.Event, error)
}

// OwnerInterventionClass is which of the three things an intervention was.
type OwnerInterventionClass string

const (
	OwnerInterventionAsk      OwnerInterventionClass = "ask"
	OwnerInterventionMessage  OwnerInterventionClass = "message"
	OwnerInterventionHandStep OwnerInterventionClass = "hand-step"
)

const (
	// ownerInterventionWeeks is how many weeks a reading counts, the last seven
	// days included.
	ownerInterventionWeeks = 4
	// maxOwnerInterventionEntries bounds the entries a reading carries.
	maxOwnerInterventionEntries = 50
	// maxOwnerInterventionAbout bounds what one entry says it was about.
	maxOwnerInterventionAbout = 200
)

// The estimate's rates and limits, held in code as the decision
// timing-the-owners-attention rules; changing one is a revision of it.
const (
	wordsReadPerMinute    = 200
	wordsWrittenPerMinute = 40
	// leastEstimate is the least any estimate comes to, and the whole of the
	// estimate for a step the harness carried out on his word.
	leastEstimate = time.Minute
	// sittingGap is how far apart two interventions have to be to belong to
	// different sittings.
	sittingGap = 10 * time.Minute
)

// OwnerIntervention is one intervention: when, which class, what it was about,
// the record it was read from, and whether only a person could have taken it.
type OwnerIntervention struct {
	Class  OwnerInterventionClass `json:"class"`
	At     time.Time              `json:"at"`
	About  string                 `json:"about"`
	Record string                 `json:"record"`
	// PersonOnly is nil where the record does not say.
	PersonOnly *bool `json:"person_only,omitempty"`
	// TookSeconds is how long it took, and nil where the record does not say.
	TookSeconds *int64 `json:"took_seconds,omitempty"`
	// EstimatedSeconds is the estimate of how long it took, for one whose
	// record cannot say. Both are nil for an ask not yet answered, and for a
	// step somebody wrote down without saying how long it took.
	EstimatedSeconds *int64 `json:"estimated_seconds,omitempty"`
	// unanswered is an ask nothing says he has read, so it is in no sitting.
	unanswered bool
}

// OwnerInterventionTally is the interventions in one stretch of time, from
// Since up to Until.
type OwnerInterventionTally struct {
	Since     time.Time `json:"since"`
	Until     time.Time `json:"until"`
	Asks      int       `json:"asks"`
	Messages  int       `json:"messages"`
	HandSteps int       `json:"hand_steps"`
	// PersonOnly, NotPersonOnly, and NotSaid split the same interventions by
	// whether only a person could have taken them.
	PersonOnly    int `json:"person_only"`
	NotPersonOnly int `json:"not_person_only"`
	NotSaid       int `json:"not_said"`
	// TookSeconds is the recorded time: what the Timed interventions' records
	// say they took, added up. EstimatedSeconds is what the stretch's sittings
	// come to beyond that, and TotalSeconds the two together. Estimated is how
	// many interventions carry an estimate, and Untimed how many carry neither.
	TookSeconds      int64 `json:"took_seconds"`
	EstimatedSeconds int64 `json:"estimated_seconds"`
	TotalSeconds     int64 `json:"total_seconds"`
	Timed            int   `json:"timed"`
	Estimated        int   `json:"estimated"`
	Untimed          int   `json:"untimed"`
	// Label names the stretch and Says is its count in words, both as `yoyo
	// status` prints them and the dashboard shows them.
	Label string `json:"label"`
	Says  string `json:"says"`
}

// Total is every intervention in the stretch.
func (t OwnerInterventionTally) Total() int { return t.Asks + t.Messages + t.HandSteps }

// OwnerInterventions is the reading: the last 24 hours, the last four weeks
// newest first (Weeks[0] is the last seven days), and the last seven days'
// entries newest first.
type OwnerInterventions struct {
	Day     OwnerInterventionTally   `json:"day"`
	Weeks   []OwnerInterventionTally `json:"weeks"`
	Entries []OwnerIntervention      `json:"entries"`
	// Any is whether anything in the weeks the reading covers is recorded,
	// which is what decides whether a surface prints the count at all.
	Any bool `json:"recorded"`
	// Omitted is how many of the last seven days' entries are not listed.
	Omitted int    `json:"omitted,omitempty"`
	Floor   string `json:"floor"`
	Problem string `json:"problem,omitempty"`
}

// Week is the last seven days.
func (o OwnerInterventions) Week() OwnerInterventionTally {
	if len(o.Weeks) == 0 {
		return OwnerInterventionTally{}
	}
	return o.Weeks[0]
}

// Recorded reports any intervention in the weeks the reading covers.
func (o OwnerInterventions) Recorded() bool { return o.Any }

// ReadOwnerInterventions reads the handlings, the intervention log, and the
// words of the operator's messages in the conversations' logs, and counts them
// as of now.
func ReadOwnerInterventions(sources Sources, now time.Time) OwnerInterventions {
	var entries []OwnerIntervention
	var problems []string
	if sources.Reports == nil {
		problems = append(problems, "nothing was wired to read the report handlings, so no ask is counted")
	} else if handlings, err := sources.Reports.Handlings(); err != nil {
		problems = append(problems, fmt.Sprintf("the report handlings could not be read, so no ask is counted: %v", err))
	} else {
		entries = append(entries, askInterventions(handlings)...)
	}
	if sources.Interventions == nil {
		problems = append(problems, "nothing was wired to read the record of hand steps, so no message or hand step is counted")
	} else if events, err := sources.Interventions.List(); err != nil {
		problems = append(problems, fmt.Sprintf("the record of hand steps could not be read, so no message or hand step is counted: %v", err))
	} else {
		words, unread := messageWordsOf(sources.Conversations, events, now.Add(-ownerInterventionWeeks*7*24*time.Hour))
		problems = append(problems, unread...)
		entries = append(entries, eventInterventions(events, words)...)
	}
	reading := CountOwnerInterventions(entries, now)
	reading.Problem = strings.Join(problems, "; ")
	return reading
}

// CountOwnerInterventions counts entries into the last day and the last four
// weeks as of now.
func CountOwnerInterventions(entries []OwnerIntervention, now time.Time) OwnerInterventions {
	now = now.UTC()
	reading := OwnerInterventions{
		Day:     OwnerInterventionTally{Since: now.Add(-24 * time.Hour), Until: now},
		Entries: []OwnerIntervention{},
		Floor:   InterventionsFloor,
	}
	for week := 0; week < ownerInterventionWeeks; week++ {
		until := now.Add(-time.Duration(week) * 7 * 24 * time.Hour)
		reading.Weeks = append(reading.Weeks, OwnerInterventionTally{Since: until.Add(-7 * 24 * time.Hour), Until: until})
	}
	sorted := append([]OwnerIntervention(nil), entries...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].At.Equal(sorted[j].At) {
			return sorted[i].Record > sorted[j].Record
		}
		return sorted[i].At.After(sorted[j].At)
	})
	reading.Day.time(sorted)
	for index := range reading.Weeks {
		reading.Weeks[index].time(sorted)
	}
	for _, entry := range sorted {
		if inStretch(entry.At, reading.Day) {
			reading.Day.add(entry)
		}
		for index := range reading.Weeks {
			if inStretch(entry.At, reading.Weeks[index]) {
				reading.Weeks[index].add(entry)
			}
		}
		if inStretch(entry.At, reading.Weeks[0]) {
			if len(reading.Entries) < maxOwnerInterventionEntries {
				reading.Entries = append(reading.Entries, entry)
			} else {
				reading.Omitted++
			}
		}
	}
	reading.Day.Label = "last 24 hours"
	reading.Day.Says = reading.Day.says()
	for index := range reading.Weeks {
		week := &reading.Weeks[index]
		week.Label = "last 7 days"
		if index > 0 {
			week.Label = "week from " + week.Since.In(time.Local).Format("2006-01-02 15:04 MST")
		}
		week.Says = week.says()
		reading.Any = reading.Any || week.Total() > 0
	}
	return reading
}

func inStretch(at time.Time, tally OwnerInterventionTally) bool {
	return !at.Before(tally.Since) && at.Before(tally.Until)
}

func (t *OwnerInterventionTally) add(entry OwnerIntervention) {
	switch entry.Class {
	case OwnerInterventionAsk:
		t.Asks++
	case OwnerInterventionMessage:
		t.Messages++
	default:
		t.HandSteps++
	}
	switch {
	case entry.PersonOnly == nil:
		t.NotSaid++
	case *entry.PersonOnly:
		t.PersonOnly++
	default:
		t.NotPersonOnly++
	}
	switch {
	case entry.TookSeconds != nil:
		t.Timed++
	case entry.EstimatedSeconds != nil:
		t.Estimated++
	default:
		t.Untimed++
	}
}

// time adds up the stretch's recorded and estimated time, sitting by sitting,
// from every entry newest first. A sitting that crosses the stretch's edge is
// counted for the part inside it, so the time is that of the interventions the
// stretch counts.
func (t *OwnerInterventionTally) time(entries []OwnerIntervention) {
	var sitting []OwnerIntervention
	end := func() {
		recorded, estimated := sittingTime(sitting)
		t.TookSeconds += recorded
		t.EstimatedSeconds += estimated
		sitting = nil
	}
	for _, entry := range slices.Backward(entries) {
		if entry.unanswered || !inStretch(entry.At, *t) {
			continue
		}
		if len(sitting) > 0 && entry.At.Sub(sitting[len(sitting)-1].At) >= sittingGap {
			end()
		}
		sitting = append(sitting, entry)
	}
	end()
	t.TotalSeconds = t.TookSeconds + t.EstimatedSeconds
}

// sittingTime is the recorded and the estimated seconds of one sitting, oldest
// entry first. The sitting's time is the larger of two figures: from its first
// entry to its last plus the last one's own time, or every entry's own time
// added up. An entry with a recorded time stands at that time in both, and what
// was recorded is then taken out of the sitting's time, so the estimate is only
// what the records do not say. A step written down with no time adds none of
// its own and still shows he was at work when it was taken.
func sittingTime(sitting []OwnerIntervention) (recorded, estimated int64) {
	if len(sitting) == 0 {
		return 0, 0
	}
	var added, last int64
	for _, entry := range sitting {
		last = 0
		switch {
		case entry.TookSeconds != nil:
			last = *entry.TookSeconds
			recorded += last
		case entry.EstimatedSeconds != nil:
			last = *entry.EstimatedSeconds
		}
		added += last
	}
	spanned := int64(sitting[len(sitting)-1].At.Sub(sitting[0].At)/time.Second) + last
	return recorded, max(spanned, added) - recorded
}

// Took is the time the stretch's interventions took, where it was recorded.
func (t OwnerInterventionTally) Took() time.Duration {
	return time.Duration(t.TookSeconds) * time.Second
}

// estimateOf is the estimate for reading and writing so many words, in whole
// seconds and never under leastEstimate.
func estimateOf(read, written int) *int64 {
	took := time.Duration(read)*time.Minute/wordsReadPerMinute + time.Duration(written)*time.Minute/wordsWrittenPerMinute
	seconds := int64(max(took, leastEstimate).Round(time.Second) / time.Second)
	return &seconds
}

func wordsIn(text string) int { return len(strings.Fields(text)) }

// asksOperator reports a handling that names the operator.
func asksOperator(handling report.Handling) bool {
	return handling.NeedsOperator || handling.OperatorReason != "" || handling.Hand != ""
}

// askInterventions is each handling that names the operator. Only a reason from
// his closed list, with no capability the harness lacks, makes one his alone.
// What he reads is the handling's reason, which is the ask as every surface
// shows it.
func askInterventions(handlings []report.Handling) []OwnerIntervention {
	// The latest handling of each report that says he did what was asked, which
	// is the one record of an ask being answered. One that found the step was
	// never his, or that the harness filed once the trouble had passed, says
	// nothing about whether he read it.
	answered := map[string]time.Time{}
	for _, handling := range handlings {
		if asksOperator(handling) || handling.MissingCapability != nil || handling.Role == report.HarnessReporter {
			continue
		}
		if handling.RecordedAt.After(answered[handling.ReportID]) {
			answered[handling.ReportID] = handling.RecordedAt
		}
	}
	var entries []OwnerIntervention
	for _, handling := range handlings {
		// A handling recorded with another filing's (Covers) asked nothing more.
		if handling.Covers != "" || !asksOperator(handling) {
			continue
		}
		personOnly := handling.OperatorReason != "" && handling.Hand == ""
		entry := OwnerIntervention{
			Class:      OwnerInterventionAsk,
			At:         handling.RecordedAt,
			About:      oneline.Fold("report "+handling.ReportID+": "+handling.Reason, maxOwnerInterventionAbout),
			Record:     handling.ReportID,
			PersonOnly: &personOnly,
			unanswered: !answered[handling.ReportID].After(handling.RecordedAt),
		}
		if !entry.unanswered {
			entry.EstimatedSeconds = estimateOf(wordsIn(handling.Reason), 0)
		}
		entries = append(entries, entry)
	}
	return entries
}

// eventInterventions is each recorded message and hand step. One that says how
// long it took keeps that; a message and a step the harness carried out are
// estimated; and a step written down afterwards without a time stays without.
func eventInterventions(events []intervention.Event, words map[string]messageWords) []OwnerIntervention {
	entries := make([]OwnerIntervention, 0, len(events))
	for _, event := range events {
		entry := OwnerIntervention{
			Class:       OwnerInterventionHandStep,
			At:          event.At,
			About:       oneline.Fold(event.Said, maxOwnerInterventionAbout),
			Record:      event.ID,
			PersonOnly:  event.PersonOnly,
			TookSeconds: event.TookSeconds,
		}
		if event.Kind == intervention.KindMessage {
			entry.Class = OwnerInterventionMessage
		}
		switch {
		case event.TookSeconds != nil || event.Observed:
		case event.Kind == intervention.KindMessage:
			said, found := words[event.ID]
			if !found {
				// The record repeats only the start of a message, so this counts
				// no more than he wrote.
				_, text, cut := strings.Cut(event.Said, " a message: ")
				if !cut {
					text = event.Said
				}
				said.written = wordsIn(text)
			}
			entry.EstimatedSeconds = estimateOf(said.read, said.written)
		default:
			entry.EstimatedSeconds = estimateOf(0, 0)
		}
		entries = append(entries, entry)
	}
	return entries
}

// MessageLogs is the conversations' logs as the operator's messages are timed
// from them. It is satisfied by *runstate.ConversationStore, whose
// ShortenedEvents keeps its reading of each log and reads only what was
// appended since.
type MessageLogs interface {
	Recorded() ([]runstate.Conversation, error)
	ShortenedEvents(conversationID, reading string, shorten func(execution.Event) json.RawMessage, types ...execution.EventType) ([]execution.Event, []runstate.SkippedLine, error)
}

// KeepOwnerMessageLogs makes the readings of the conversations' logs that
// ReadOwnerInterventions reads on from, for the supervisor to call beside
// KeepSummaries as a new build starts. It returns what could not be read.
func KeepOwnerMessageLogs(log InterventionLog, conversations Conversations, now time.Time) error {
	events, err := log.List()
	if err != nil {
		return fmt.Errorf("the record of the operator's messages: %w", err)
	}
	if _, problems := messageWordsOf(conversations, events, now.Add(-ownerInterventionWeeks*7*24*time.Hour)); len(problems) > 0 {
		return fmt.Errorf("the words of the operator's messages: %s", strings.Join(problems, "; "))
	}
	return nil
}

// messageWords is how many words one message had him read and write: the
// role's reply he was answering, and the message.
type messageWords struct{ read, written int }

// loggedWords is what is kept of one message in a conversation's log: its
// words, and whether it is one the dashboard sent for him.
type loggedWords struct {
	Words     int  `json:"words"`
	Dashboard bool `json:"dashboard,omitempty"`
}

// loggedWordsReading names the kept reading of each log. It changes whenever
// shortenToWords counts differently.
const loggedWordsReading = "words of each message 1"

// shortenToWords is a logged message as loggedWords. A role's blocks for the
// harness are not shown to him, so they are not counted.
func shortenToWords(event execution.Event) json.RawMessage {
	var said loggedWords
	if text := eventMessage(event); event.Type == execution.EventOperatorMessage {
		said.Words, said.Dashboard = wordsHeWrote(text)
	} else {
		said.Words = wordsIn(withoutBlocks(text))
	}
	encoded, err := json.Marshal(said)
	if err != nil {
		return nil
	}
	return encoded
}

const (
	// decisionQuestionOpening and decisionQuestionAsks are the words
	// DecisionQuestion writes around what a question is about.
	decisionQuestionOpening = "Before deciding "
	decisionQuestionAsks    = " asks from "
)

// DecisionQuestion is the message a question about a waiting decision is sent
// to a role as, from the dashboard.
func DecisionQuestion(decision OperatorDecision, asker, from, question string) string {
	return fmt.Sprintf("%s%s %s (%s), %s%s%s: %s", decisionQuestionOpening, decision.Label, decision.ID, decision.Subject, asker, decisionQuestionAsks, from, question)
}

// wordsHeWrote counts the words of a message that are his, and reports whether
// the dashboard sent it for him. The dashboard puts words of its own around
// his: what a question is about (DecisionQuestion), or the passage it is about
// (PassageMessage), where an edit is the passage again and only the words he
// changed are his.
func wordsHeWrote(text string) (words int, dashboard bool) {
	if strings.HasPrefix(text, decisionQuestionOpening) {
		if _, asked, found := strings.Cut(text, decisionQuestionAsks); found {
			if _, question, found := strings.Cut(asked, ": "); found {
				return wordsIn(question), true
			}
		}
	}
	first, rest, _ := strings.Cut(text, "\n")
	if !strings.HasSuffix(first, passageQuestionOpening) && !strings.HasSuffix(first, passageEditOpening) {
		return wordsIn(text), false
	}
	passage := ""
	for rest != "" {
		line, after, _ := strings.Cut(rest, "\n")
		if value, found := strings.CutPrefix(line, fieldReads); found {
			passage = value
		}
		for _, field := range []string{fieldEdit, fieldDraft} {
			if value, found := strings.CutPrefix(line, field); found {
				words += wordsAdded(passage, value)
			}
		}
		for _, field := range []string{fieldQuestion, fieldMeaning} {
			if value, found := strings.CutPrefix(rest, field); found {
				return words + wordsIn(value), true
			}
		}
		rest = after
	}
	return words, true
}

// wordsAdded is how many words of after are not in before, each word of before
// matching one.
func wordsAdded(before, after string) int {
	left := map[string]int{}
	for _, word := range strings.Fields(before) {
		left[word]++
	}
	added := 0
	for _, word := range strings.Fields(after) {
		if left[word] > 0 {
			left[word]--
		} else {
			added++
		}
	}
	return added
}

const (
	// messageMatchWindow is how close in time a recorded message is to the same
	// message in its conversation's log.
	messageMatchWindow = 5 * time.Second
	// dashboardMessageWait is how long after it was recorded a message sent
	// through the one dashboard can reach the log: it is recorded as it is sent,
	// and waits for a conversation another turn is holding.
	dashboardMessageWait = time.Hour
)

// loggedMessage is one message sent in a conversation, whoever sent it, with
// the words of everything the role said in answer, up to the next message. The
// intervention it is recorded as is empty where it is not one of his.
type loggedMessage struct {
	at           time.Time
	said         loggedWords
	answer       int
	intervention string
}

// messageWordsOf is how many words each of the operator's messages since a
// moment had him read and write, by the intervention's identifier, read from the
// logs of the conversations they were sent in. The reply he was answering is
// what the role said in answer to his message before it in that conversation:
// what a recurring pass said between the two was not said to him. A message
// not found in a log is absent. What could not be read is said.
func messageWordsOf(conversations Conversations, events []intervention.Event, since time.Time) (map[string]messageWords, []string) {
	sentIn := map[string][]intervention.Event{}
	recent := map[string]bool{}
	var throughDashboard []intervention.Event
	for _, event := range events {
		if event.Kind != intervention.KindMessage || event.Observed || event.TookSeconds != nil {
			continue
		}
		named, found := strings.CutPrefix(event.Subject, "conversation ")
		if !found {
			if !event.At.Before(since) {
				throughDashboard = append(throughDashboard, event)
			}
			continue
		}
		id, _, _ := strings.Cut(named, " ")
		sentIn[id] = append(sentIn[id], event)
		if !event.At.Before(since) {
			recent[id] = true
		}
	}
	if len(recent) == 0 && len(throughDashboard) == 0 {
		return nil, nil
	}
	const fallback = "the operator's messages are timed from their record alone, without the replies they answered"
	logs, can := conversations.(MessageLogs)
	if !can {
		return nil, []string{"nothing was wired to read the conversations' logs, so " + fallback}
	}
	var problems []string
	titles := map[string]string{}
	if len(throughDashboard) > 0 {
		recorded, err := logs.Recorded()
		if err != nil {
			problems = append(problems, fmt.Sprintf("the conversations could not be read, so messages sent through the one dashboard are timed from their record alone: %v", err))
		}
		for _, conversation := range recorded {
			if conversation.ConversationID != "" {
				titles[conversation.ConversationID] = conversation.Role.Title()
				recent[conversation.ConversationID] = true
			}
		}
	}
	read := map[string][]loggedMessage{}
	for _, id := range slices.Sorted(maps.Keys(recent)) {
		logged, err := messagesLoggedIn(logs, id)
		if err != nil {
			problems = append(problems, fmt.Sprintf("the log of conversation %s could not be read, so %s: %v", id, fallback, err))
			continue
		}
		for _, event := range sentIn[id] {
			if at := nearestMessage(logged, event.At); at >= 0 {
				logged[at].intervention = event.ID
			}
		}
		read[id] = logged
	}
	for _, event := range throughDashboard {
		if message := dashboardMessageIn(read, titles, event); message != nil {
			message.intervention = event.ID
		}
	}
	words := map[string]messageWords{}
	for _, logged := range read {
		answer := 0
		for _, message := range logged {
			if message.intervention != "" {
				words[message.intervention] = messageWords{read: answer, written: message.said.Words}
			}
			if message.intervention != "" || message.said.Dashboard {
				answer = message.answer
			}
		}
	}
	return words, problems
}

// messagesLoggedIn is every message sent in one conversation. A line that will
// not decode is read past: a message it cost is timed from its record.
func messagesLoggedIn(logs MessageLogs, conversationID string) ([]loggedMessage, error) {
	events, _, err := logs.ShortenedEvents(conversationID, loggedWordsReading, shortenToWords, execution.EventOperatorMessage, execution.EventAgentMessage)
	if err != nil {
		return nil, err
	}
	var logged []loggedMessage
	for _, event := range events {
		var said loggedWords
		if json.Unmarshal(event.Payload, &said) != nil {
			continue
		}
		if event.Type == execution.EventOperatorMessage {
			logged = append(logged, loggedMessage{at: event.Timestamp, said: said})
		} else if len(logged) > 0 {
			logged[len(logged)-1].answer += said.Words
		}
	}
	return logged, nil
}

// nearestMessage is the place of the message nearest a moment that no
// intervention is matched with yet, or -1 where none is within
// messageMatchWindow.
func nearestMessage(logged []loggedMessage, at time.Time) int {
	nearest, apart := -1, messageMatchWindow+1
	from := sort.Search(len(logged), func(i int) bool { return !logged[i].at.Before(at.Add(-messageMatchWindow)) })
	for index := from; index < len(logged) && !logged[index].at.After(at.Add(messageMatchWindow)); index++ {
		if gap := logged[index].at.Sub(at).Abs(); logged[index].intervention == "" && gap < apart {
			nearest, apart = index, gap
		}
	}
	return nearest
}

// dashboardMessageIn is the message in the logs a message sent through the one
// dashboard is, or nil. Its record names what it was about and the role it went
// to, not the conversation, so it is the first message the dashboard sent that
// role from then on.
func dashboardMessageIn(read map[string][]loggedMessage, titles map[string]string, event intervention.Event) *loggedMessage {
	var first *loggedMessage
	for id, title := range titles {
		if !strings.Contains(event.Said, "the "+title+" ") {
			continue
		}
		for index := range read[id] {
			message := &read[id][index]
			if message.intervention != "" || !message.said.Dashboard ||
				message.at.Before(event.At.Add(-messageMatchWindow)) || message.at.After(event.At.Add(dashboardMessageWait)) {
				continue
			}
			if first == nil || message.at.Before(first.at) {
				first = message
			}
			break
		}
	}
	return first
}

// RenderOwnerInterventions is the count under the four lines: the last day and
// each of the last four weeks, one line each. It is empty where nothing in
// those weeks is recorded and every record could be read, and says what could
// not be read otherwise.
func (s Standing) RenderOwnerInterventions() string {
	reading := s.OwnerInterventions
	if !reading.Recorded() && reading.Problem == "" {
		return ""
	}
	var rendered strings.Builder
	rendered.WriteString("The operator's interventions and the time they took (asks put to him, his messages to the roles, and hand steps; the count is a floor, and estimated time is worked out from words read and written, not measured):\n")
	rendered.WriteString("  " + reading.Day.Label + ": " + reading.Day.Says + "\n")
	for _, week := range reading.Weeks {
		rendered.WriteString("  " + week.Label + ": " + week.Says + "\n")
	}
	if reading.Problem != "" {
		rendered.WriteString(partialRead + reading.Problem + "\n")
	}
	return rendered.String()
}

// says is one stretch in words.
func (t OwnerInterventionTally) says() string {
	if t.Total() == 0 {
		return "none"
	}
	return fmt.Sprintf("%d — %s, %s, %s; %d only a person could take, %d the harness should have taken, %d not said; %s",
		t.Total(), countOf(t.Asks, "ask"), countOf(t.Messages, "message"), countOf(t.HandSteps, "hand step"),
		t.PersonOnly, t.NotPersonOnly, t.NotSaid, t.saysTook())
}

// saysTook is the stretch's time in words: recorded, estimated, and total.
func (t OwnerInterventionTally) saysTook() string {
	untimed := ""
	if t.Untimed > 0 {
		untimed = fmt.Sprintf(", with no time for %d of %d", t.Untimed, t.Total())
	}
	if t.TotalSeconds == 0 {
		return "no recorded or estimated time"
	}
	describe := func(seconds int64) string {
		return intervention.DescribeTook(time.Duration(seconds) * time.Second)
	}
	return fmt.Sprintf("recorded time %s, estimated time %s, total time %s%s",
		describe(t.TookSeconds), describe(t.EstimatedSeconds), describe(t.TotalSeconds), untimed)
}

func countOf(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}
