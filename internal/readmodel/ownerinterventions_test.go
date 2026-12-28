package readmodel

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/intervention"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type fakeInterventionLog struct {
	events []intervention.Event
	err    error
}

func (f fakeInterventionLog) List() ([]intervention.Event, error) { return f.events, f.err }

// fakeMessageLogs is conversations whose logs are held whole, shortened as each
// is read.
type fakeMessageLogs struct {
	fakeConversations
	logs map[string][]execution.Event
	err  error
}

func (f fakeMessageLogs) ShortenedEvents(id, _ string, shorten func(execution.Event) json.RawMessage, types ...execution.EventType) ([]execution.Event, []runstate.SkippedLine, error) {
	var events []execution.Event
	for _, event := range f.logs[id] {
		if slices.Contains(types, event.Type) {
			event.Payload = shorten(event)
			events = append(events, event)
		}
	}
	return events, nil, f.err
}

func said(t *testing.T, at time.Time, eventType execution.EventType, text string) execution.Event {
	t.Helper()
	payload, err := json.Marshal(execution.ReplyPayload(text))
	if err != nil {
		t.Fatal(err)
	}
	return execution.Event{Type: eventType, Timestamp: at, Payload: payload}
}

func manyWords(count int) string { return strings.TrimSpace(strings.Repeat("word ", count)) }

// The three things an intervention is — an ask put to the operator, a message
// he sent a role, and a hand step — are each counted into the stretch they fell
// in, and split by whether only a person could have taken them: an ask naming
// a reason from his closed list is his alone, one the harness's missing
// capability raised is not, and a step says what its recorder said.
func TestTheOperatorsInterventionsAreCountedByDayAndWeek(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 24, 20, 0, 0, 0, time.UTC)
	yes, no := true, false
	restart := countedStep(1, intervention.KindRestart, nil, "", true)
	restart.At = now.Add(-2 * time.Hour)
	restart.PersonOnly = &no
	message := countedStep(2, intervention.KindMessage, nil, "", false)
	message.At = now.Add(-3 * 24 * time.Hour)
	license := countedStep(3, intervention.KindOther, nil, "", true)
	license.At = now.Add(-9 * 24 * time.Hour)
	license.PersonOnly = &yes
	ancient := countedStep(4, intervention.KindRun, nil, "", false)
	ancient.At = now.Add(-60 * 24 * time.Hour)
	handlings := []report.Handling{
		{ReportID: "report-a", Reason: "the token needs a new scope", NeedsOperator: true, OperatorReason: ownership.OperatorReason("credential"), RecordedAt: now.Add(-time.Hour)},
		{ReportID: "report-b", Reason: "a configuration value only a person can write", Hand: ownership.HandNeed("operational-configuration"), RecordedAt: now.Add(-4 * 24 * time.Hour)},
		{ReportID: "report-c", Reason: "covered by work already admitted", RecordedAt: now.Add(-time.Hour)},
	}
	reading := ReadOwnerInterventions(Sources{
		Reports:       fakeReports{handlings: handlings},
		Interventions: fakeInterventionLog{events: []intervention.Event{restart, message, license, ancient}},
		Conversations: fakeMessageLogs{},
	}, now)
	if reading.Problem != "" {
		t.Fatalf("problem = %q", reading.Problem)
	}
	day := reading.Day
	if day.Asks != 1 || day.HandSteps != 1 || day.Messages != 0 || day.PersonOnly != 1 || day.NotPersonOnly != 1 {
		t.Errorf("the last day = %+v, want the credential ask and the restart", day)
	}
	week := reading.Week()
	if week.Asks != 2 || week.Messages != 1 || week.HandSteps != 1 || week.PersonOnly != 1 || week.NotPersonOnly != 2 || week.NotSaid != 1 {
		t.Errorf("the last seven days = %+v, want two asks, a message, and the restart", week)
	}
	if len(reading.Weeks) != 4 || reading.Weeks[1].HandSteps != 1 || reading.Weeks[1].PersonOnly != 1 {
		t.Errorf("the weeks = %+v, want the licence acceptance in the week before", reading.Weeks)
	}
	for _, earlier := range reading.Weeks[2:] {
		if earlier.Total() != 0 {
			t.Errorf("an earlier week counted %+v, want nothing: the oldest step is outside every week", earlier)
		}
	}
	if len(reading.Entries) != 4 || reading.Entries[0].Record != "report-a" {
		t.Errorf("the week's entries = %+v, want four, newest first", reading.Entries)
	}

	rendered := Standing{OwnerInterventions: reading}.RenderOwnerInterventions()
	for _, want := range []string{
		"The operator's interventions and the time they took (asks put to him, his messages to the roles, and hand steps; the count is a floor, and estimated time is worked out from words read and written, not measured):\n",
		"  last 24 hours: 2 — 1 ask, 0 messages, 1 hand step; 1 only a person could take, 1 the harness should have taken, 0 not said; no recorded or estimated time\n",
		"  last 7 days: 4 — 2 asks, 1 message, 1 hand step; 1 only a person could take, 2 the harness should have taken, 1 not said; recorded time 0s, estimated time 1m, total time 1m, with no time for 3 of 4\n",
		"  week from ",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered\n%s\nwant it to contain %q", rendered, want)
		}
	}
}

// Each stretch adds up the time its interventions' records say they took apart
// from the time estimated for the rest, and counts the ones with neither, so no
// estimate reads as a measurement and no untimed one as having taken no time. A step in no stretch adds nothing to any.
func TestEachWeekAddsUpTheTimeTheInterventionsTook(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 24, 20, 0, 0, 0, time.UTC)
	timed := func(index int, ago time.Duration, took time.Duration) intervention.Event {
		event := countedStep(index, intervention.KindRestart, nil, "", true)
		event.At = now.Add(-ago)
		seconds := int64(took / time.Second)
		event.TookSeconds = &seconds
		return event
	}
	untimed := countedStep(4, intervention.KindMessage, nil, "", false)
	untimed.At = now.Add(-5 * time.Hour)
	events := []intervention.Event{
		timed(1, 2*time.Hour, 20*time.Minute),
		timed(2, 3*24*time.Hour, 65*time.Minute),
		timed(3, 10*24*time.Hour, 45*time.Second),
		timed(5, 60*24*time.Hour, 3*time.Hour),
		untimed,
	}
	handlings := []report.Handling{
		{ReportID: "report-a", Reason: "the token needs a new scope", NeedsOperator: true, OperatorReason: ownership.OperatorReason("credential"), RecordedAt: now.Add(-time.Hour)},
	}
	reading := ReadOwnerInterventions(Sources{Reports: fakeReports{handlings: handlings}, Interventions: fakeInterventionLog{events: events}, Conversations: fakeMessageLogs{}}, now)

	day := reading.Day
	if day.Took() != 20*time.Minute || day.Timed != 1 || day.Estimated != 1 || day.Untimed != 1 {
		t.Errorf("the last day took %s over %d timed and %d untimed, want 20m over the restart, with the message estimated and the open ask untimed", day.Took(), day.Timed, day.Untimed)
	}
	week := reading.Week()
	if week.Took() != 85*time.Minute || week.Timed != 2 || week.Estimated != 1 || week.Untimed != 1 || week.Total() != 4 {
		t.Errorf("the last seven days took %s over %d timed and %d untimed of %d, want 1h 25m over two restarts, with one estimated and one untimed", week.Took(), week.Timed, week.Untimed, week.Total())
	}
	if before := reading.Weeks[1]; before.Took() != 45*time.Second || before.Timed != 1 || before.Untimed != 0 {
		t.Errorf("the week before took %s over %d timed, want 45s over one", before.Took(), before.Timed)
	}
	for _, earlier := range reading.Weeks[2:] {
		if earlier.Took() != 0 || earlier.Timed != 0 {
			t.Errorf("an earlier week took %s, want nothing: the three-hour step is outside every week", earlier.Took())
		}
	}
	if entry := reading.Entries[len(reading.Entries)-1]; entry.TookSeconds == nil || *entry.TookSeconds != 65*60 {
		t.Errorf("the week's oldest entry = %+v, want it to carry the 65 minutes it took", entry)
	}

	rendered := Standing{OwnerInterventions: reading}.RenderOwnerInterventions()
	for _, want := range []string{
		"  last 24 hours: 3 — 1 ask, 1 message, 1 hand step; 1 only a person could take, 0 the harness should have taken, 2 not said; recorded time 20m, estimated time 1m, total time 21m, with no time for 1 of 3\n",
		"  last 7 days: 4 — 1 ask, 1 message, 2 hand steps; 1 only a person could take, 0 the harness should have taken, 3 not said; recorded time 1h 25m, estimated time 1m, total time 1h 26m, with no time for 1 of 4\n",
		"1 hand step; 0 only a person could take, 0 the harness should have taken, 1 not said; recorded time 45s, estimated time 0s, total time 45s\n",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered\n%s\nwant it to contain %q", rendered, want)
		}
	}
}

// Nothing is printed under the four lines where nothing is recorded, and a
// record that could not be read is said rather than read as none.
func TestTheInterventionCountIsPrintedOnlyWhereAnyIsRecorded(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 24, 20, 0, 0, 0, time.UTC)
	quiet := ReadOwnerInterventions(Sources{Reports: fakeReports{}, Interventions: fakeInterventionLog{}}, now)
	if rendered := (Standing{OwnerInterventions: quiet}).RenderOwnerInterventions(); rendered != "" {
		t.Errorf("a product with nothing recorded printed %q", rendered)
	}
	broken := ReadOwnerInterventions(Sources{Reports: fakeReports{}, Interventions: fakeInterventionLog{err: errors.New("disk on fire")}}, now)
	rendered := Standing{OwnerInterventions: broken}.RenderOwnerInterventions()
	if !strings.Contains(rendered, "not fully read: the record of hand steps could not be read, so no message or hand step is counted: disk on fire") {
		t.Errorf("an unreadable record printed %q, want it said", rendered)
	}
}

// A message is not a hand step on any change, so the count per merged change
// leaves it out.
func TestAMessageIsNotCountedAgainstAChange(t *testing.T) {
	t.Parallel()
	count := CountInterventions([]intervention.Event{countedStep(1, intervention.KindMessage, nil, "", false)}, nil)
	if count.Attributed != 0 || count.Unattributed != 0 {
		t.Errorf("count = %+v, want the message left out", count)
	}
}

// attentionNow is the moment the tests of the estimates read from.
var attentionNow = time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)

const attentionChat = "chat-0123456789abcdef0123456789abcdef"

func messageEvent(index int, at time.Time, subject, words string) intervention.Event {
	event := countedStep(index, intervention.KindMessage, nil, "", false)
	event.At, event.Subject, event.Said = at, subject, words
	return event
}

func estimated(t *testing.T, reading OwnerInterventions, record string) time.Duration {
	t.Helper()
	for _, entry := range reading.Entries {
		if entry.Record == record {
			if entry.EstimatedSeconds == nil {
				t.Fatalf("%s carries no estimate", record)
			}
			return time.Duration(*entry.EstimatedSeconds) * time.Second
		}
	}
	t.Fatalf("%s is not listed", record)
	return 0
}

// An ask is estimated as the time to read its words at 200 a minute, and never
// under a minute, once a later handling says it was answered. One nothing says
// he read is counted with no time and is in no sitting: one still open, one
// found never to have been his, and one the harness cleared.
func TestAnAskIsTimedByItsWordsOnceItIsAnswered(t *testing.T) {
	t.Parallel()
	ago := func(hours int) time.Time { return attentionNow.Add(-time.Duration(hours) * time.Hour) }
	ask := func(id string, hours, words int) report.Handling {
		return report.Handling{ReportID: id, Reason: manyWords(words), NeedsOperator: true, OperatorReason: "credential", Role: domain.RoleProductManager, RecordedAt: ago(hours)}
	}
	then := func(id string, change func(*report.Handling)) report.Handling {
		handling := report.Handling{ReportID: id, Reason: "done", Role: domain.RoleProductManager, RecordedAt: ago(1)}
		change(&handling)
		return handling
	}
	handlings := []report.Handling{
		ask("long", 20, 500), ask("short", 18, 5), ask("open", 16, 500), ask("never-his", 14, 500), ask("cleared", 12, 500),
		then("long", func(*report.Handling) {}),
		then("short", func(*report.Handling) {}),
		then("never-his", func(h *report.Handling) { h.MissingCapability = &ownership.MissingCapability{} }),
		then("cleared", func(h *report.Handling) { h.Role = report.HarnessReporter }),
	}
	reading := ReadOwnerInterventions(Sources{Reports: fakeReports{handlings: handlings}, Interventions: fakeInterventionLog{}}, attentionNow)
	if got := estimated(t, reading, "long"); got != 150*time.Second {
		t.Errorf("500 words are estimated at %s, want 2m30s", got)
	}
	if got := estimated(t, reading, "short"); got != time.Minute {
		t.Errorf("5 words are estimated at %s, want the one minute no estimate is under", got)
	}
	day := reading.Day
	if day.Asks != 5 || day.Estimated != 2 || day.Untimed != 3 || day.EstimatedSeconds != 210 || day.TookSeconds != 0 {
		t.Errorf("the day = %+v, want five asks, two estimated at 3m30s together and three with no time", day)
	}
}

// A message is estimated as the time to read the role's reply to his message
// before it, at 200 words a minute, and to write it, at 40. What the role said
// to a recurring pass between the two, and the blocks it wrote for the harness,
// were not said to him.
func TestAMessageIsTimedByTheReplyItAnswersAndItsOwnWords(t *testing.T) {
	t.Parallel()
	at := func(minutes int) time.Time {
		return attentionNow.Add(-20*time.Hour + time.Duration(minutes)*time.Minute)
	}
	subject := "conversation " + attentionChat + " with the Lead Product Manager"
	first := messageEvent(1, at(0), subject, "sent the Lead Product Manager a message: "+manyWords(60))
	second := messageEvent(2, at(120).Add(time.Second), subject, "sent the Lead Product Manager a message: cut…")
	unlogged := messageEvent(3, at(240), "conversation chat-gone with the architect", "sent the architect a message: "+manyWords(50))
	logs := fakeMessageLogs{logs: map[string][]execution.Event{attentionChat: {
		said(t, at(0), execution.EventOperatorMessage, manyWords(60)),
		said(t, at(1), execution.EventAgentMessage, manyWords(300)),
		said(t, at(2), execution.EventAgentMessage, manyWords(100)+"\n\n```yoyodyne-tracker\n"+manyWords(900)+"\n```"),
		said(t, at(60), execution.EventOperatorMessage, "The harness woke you"),
		said(t, at(61), execution.EventAgentMessage, manyWords(5000)),
		said(t, at(120), execution.EventOperatorMessage, manyWords(80)),
	}}}
	reading := ReadOwnerInterventions(Sources{
		Reports: fakeReports{}, Conversations: logs,
		Interventions: fakeInterventionLog{events: []intervention.Event{first, second, unlogged}},
	}, attentionNow)
	if reading.Problem != "" {
		t.Fatalf("problem = %q", reading.Problem)
	}
	for _, want := range []struct {
		record string
		took   time.Duration
		why    string
	}{
		{first.ID, 90 * time.Second, "60 words written, answering nothing"},
		{second.ID, 4 * time.Minute, "400 words read and 80 written"},
		{unlogged.ID, 75 * time.Second, "the 50 words its record repeats"},
	} {
		if got := estimated(t, reading, want.record); got != want.took {
			t.Errorf("%s is estimated at %s, want %s: %s", want.record, got, want.took, want.why)
		}
	}

	logs.err = errors.New("disk on fire")
	broken := ReadOwnerInterventions(Sources{Reports: fakeReports{}, Conversations: logs, Interventions: fakeInterventionLog{events: []intervention.Event{first}}}, attentionNow)
	if !strings.Contains(broken.Problem, attentionChat+" could not be read") || estimated(t, broken, first.ID) != 90*time.Second {
		t.Errorf("an unreadable log gave %q and %+v, want it said and the message timed from its record", broken.Problem, broken.Entries)
	}
}

// A message the dashboard sent for him counts only the words that are his, not
// the ones the dashboard wrote around them, and one sent through the one
// dashboard is found in the conversation of the role it went to.
func TestAMessageFromTheDashboardCountsOnlyHisWords(t *testing.T) {
	t.Parallel()
	question := PassageMessage(PassageAsk{Document: "brief", Text: manyWords(400), Question: manyWords(120)})
	edit := PassageMessage(PassageAsk{Document: "brief", Text: "one two three", Edit: "one two four five", Change: "three became four five", Meaning: "six seven eight"})
	decision := DecisionQuestion(OperatorDecision{ID: "document-1", Label: "document", Subject: "a title: with a colon"}, "the operator", "the dashboard", "which section: this?")
	for _, want := range []struct {
		text      string
		words     int
		dashboard bool
	}{{question, 120, true}, {edit, 5, true}, {decision, 3, true}, {"Before deciding anything, wait", 4, false}} {
		if words, dashboard := wordsHeWrote(want.text); words != want.words || dashboard != want.dashboard {
			t.Errorf("%.60q counts %d words of his, from the dashboard %t; want %d, %t", want.text, words, dashboard, want.words, want.dashboard)
		}
	}

	at := attentionNow.Add(-5 * time.Hour)
	sent := messageEvent(1, at, "brief", "sent the Lead Product Manager an question about passage a/1 of brief, as Mason")
	reading := ReadOwnerInterventions(Sources{
		Reports: fakeReports{}, Interventions: fakeInterventionLog{events: []intervention.Event{sent}},
		Conversations: fakeMessageLogs{
			fakeConversations: fakeConversations{recorded: []runstate.Conversation{{ConversationID: attentionChat, Role: domain.RoleProductManager}}},
			logs: map[string][]execution.Event{attentionChat: {
				said(t, at.Add(time.Minute), execution.EventOperatorMessage, "The harness woke you"),
				said(t, at.Add(3*time.Minute), execution.EventOperatorMessage, question),
			}},
		},
	}, attentionNow)
	if got := estimated(t, reading, sent.ID); got != 3*time.Minute {
		t.Errorf("the message through the one dashboard is estimated at %s, want 3m for 120 words", got)
	}
}

// Interventions less than 10 minutes apart are one sitting, whose time is the
// larger of its length plus the last one's own time and every one's time added
// up. A recorded time stands as recorded, and only the rest is estimated.
func TestInterventionsCloseTogetherAreTimedAsOneSitting(t *testing.T) {
	t.Parallel()
	type step struct {
		after    time.Duration
		recorded time.Duration
		// written is a step somebody wrote down without saying how long it took.
		written bool
	}
	const m = time.Minute
	for _, test := range []struct {
		name                string
		steps               []step
		recorded, estimated time.Duration
	}{
		{"one step carried out on his word is a minute", []step{{}}, 0, m},
		{"a sitting is its length and the last one's minute", []step{{}, {after: 4 * m}, {after: 9 * m}}, 0, 10 * m},
		{"a burst is every one's minute added up", []step{{}, {after: 5 * time.Second}, {after: 10 * time.Second}}, 0, 3 * m},
		{"just under 10 minutes is one sitting", []step{{}, {after: 10*m - time.Second}}, 0, 11*m - time.Second},
		{"10 minutes apart is two", []step{{}, {after: 10 * m}}, 0, 2 * m},
		{"a recorded time is kept and replaces its share", []step{{recorded: 30 * m}, {after: 5 * m}}, 30 * m, m},
		{"a recorded time covering less than the sitting leaves the rest estimated", []step{{recorded: 2 * m}, {after: 8 * m}}, 2 * m, 7 * m},
		{"recorded steps alone are never estimated beyond the sitting", []step{{recorded: 20 * m}, {after: 5 * m, recorded: 20 * m}}, 40 * m, 0},
		{"a step written down with no time adds none of its own", []step{{written: true}}, 0, 0},
	} {
		start := attentionNow.Add(-6 * time.Hour)
		var events []intervention.Event
		for index, step := range test.steps {
			event := countedStep(index, intervention.KindApprove, nil, "", step.written || step.recorded > 0)
			event.At = start.Add(step.after)
			if step.recorded > 0 {
				seconds := int64(step.recorded / time.Second)
				event.TookSeconds = &seconds
			}
			events = append(events, event)
		}
		// An ask nobody has answered, between the steps, joins no sitting.
		open := report.Handling{ReportID: "open", Reason: "still open", NeedsOperator: true, RecordedAt: start.Add(9*m + 30*time.Second)}
		reading := ReadOwnerInterventions(Sources{Reports: fakeReports{handlings: []report.Handling{open}}, Interventions: fakeInterventionLog{events: events}}, attentionNow)
		for _, stretch := range []OwnerInterventionTally{reading.Day, reading.Week()} {
			recorded, estimated := stretch.Took(), time.Duration(stretch.EstimatedSeconds)*time.Second
			if recorded != test.recorded || estimated != test.estimated || stretch.TotalSeconds != stretch.TookSeconds+stretch.EstimatedSeconds {
				t.Errorf("%s: %s recorded %s, estimated %s, total %ds; want %s and %s", test.name, stretch.Label, recorded, estimated, stretch.TotalSeconds, test.recorded, test.estimated)
			}
		}
	}
}
