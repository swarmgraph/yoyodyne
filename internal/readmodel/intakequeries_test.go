package readmodel

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/intake"
)

type fakeIntakeRecord struct {
	state intake.State
	err   error
}

func (f fakeIntakeRecord) Read() (intake.State, error) { return f.state, f.err }

func TestStatusCountsEachIntakeQuerysSkippedMinutesAndShowsNoMessageContent(t *testing.T) {
	readUpTo := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	state := intake.State{
		Messages: map[string]*intake.Recorded{"slack\x00m1": {Message: intake.Message{Text: "the export button does nothing", Sender: "U-listed", Link: "https://x.test/m1"}}},
		Queries: map[string]*intake.QueryState{
			"bugs": {ReadUpTo: readUpTo, Messages: 4, Ignored: 1, FailedInARow: 2,
				Skipped: []intake.Window{{From: readUpTo, Until: readUpTo.Add(time.Minute)}, {From: readUpTo.Add(time.Hour), Until: readUpTo.Add(time.Hour + time.Minute)}}},
			"ideas": {},
		},
	}
	counted, problem := ReadIntakeQueries(fakeIntakeRecord{state: state})
	if problem != "" || counted == nil || len(counted.Queries) != 2 {
		t.Fatalf("ReadIntakeQueries() = %+v, %q", counted, problem)
	}
	bugs := counted.Queries[0]
	if bugs.Query != "bugs" || bugs.SkippedMinutes != 2 || bugs.Messages != 4 || bugs.Ignored != 1 || bugs.FailedInARow != 2 {
		t.Fatalf("bugs = %+v", bugs)
	}
	rendered := Standing{IntakeQueries: counted}.RenderIntakeQueries()
	for _, want := range []string{"bugs: read up to", "2 minute(s) skipped as too large to read", "1 of them ignored because the sender is not listed", "its last 2 run(s) failed", "ideas: not switched on yet"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("status does not say %q:\n%s", want, rendered)
		}
	}
	for _, content := range []string{"export button", "U-listed", "x.test"} {
		if strings.Contains(rendered, content) {
			t.Errorf("status shows message content %q", content)
		}
	}
	// The counts have no field a message's content could be put in.
	for _, kind := range []reflect.Type{reflect.TypeOf(IntakeQueries{}), reflect.TypeOf(IntakeQueryCounts{})} {
		for i := 0; i < kind.NumField(); i++ {
			if name := kind.Field(i).Name; strings.Contains(name, "Text") || strings.Contains(name, "Sender") || strings.Contains(name, "Link") {
				t.Errorf("%s carries a field %s", kind.Name(), name)
			}
		}
	}
}

func TestStatusSaysNothingAboutIntakeWhereNoQueryHasRun(t *testing.T) {
	if counted, problem := ReadIntakeQueries(fakeIntakeRecord{state: intake.State{}}); counted != nil || problem != "" {
		t.Fatalf("an empty record reads %+v, %q", counted, problem)
	}
	if counted, problem := ReadIntakeQueries(nil); counted != nil || problem != "" {
		t.Fatalf("no record reads %+v, %q", counted, problem)
	}
	if rendered := (Standing{}).RenderIntakeQueries(); rendered != "" {
		t.Fatalf("status printed %q with no intake", rendered)
	}
	if _, problem := ReadIntakeQueries(fakeIntakeRecord{err: errors.New("disk gone")}); !strings.Contains(problem, "disk gone") {
		t.Fatalf("a record that cannot be read says %q", problem)
	}
}

func TestStatusCountsQuestionsByWhomTheyWaitOn(t *testing.T) {
	ask := &intake.Decided{Decision: intake.DecisionAsk, Question: "marmalade?"}
	asked := func(to config.IntakeQuestions) *intake.Asked { return &intake.Asked{To: to} }
	state := intake.State{
		Messages: map[string]*intake.Recorded{
			"a": {Message: intake.Message{Query: "bugs"}, Decided: ask, Asked: asked(config.IntakeQuestionsLeadProductManager)},
			"b": {Message: intake.Message{Query: "bugs"}, Decided: ask, Asked: asked(config.IntakeQuestionsPerson)},
			"c": {Message: intake.Message{Query: "bugs"}, Decided: ask},
			"d": {Message: intake.Message{Query: "bugs", Ending: intake.EndingIgnored, EndingReason: intake.ReasonQuestionUnanswered}, Decided: ask, Asked: asked(config.IntakeQuestionsLeadProductManager)},
			"e": {Message: intake.Message{Query: "bugs"}, Decided: ask, Asked: asked(config.IntakeQuestionsLeadProductManager), Answer: &intake.Answer{Decision: intake.DecisionIgnore}},
		},
		Queries: map[string]*intake.QueryState{"bugs": {Messages: 5}},
	}
	counted, _ := ReadIntakeQueries(fakeIntakeRecord{state: state})
	bugs := counted.Queries[0]
	if bugs.QuestionsForProductManager != 1 || bugs.QuestionsForOperator != 1 || bugs.QuestionsUnasked != 1 || bugs.QuestionsUnanswered != 1 {
		t.Fatalf("bugs = %+v", bugs)
	}
	rendered := Standing{IntakeQueries: counted}.RenderIntakeQueries()
	for _, want := range []string{"1 question(s) waiting on the Lead Product Manager", "1 question(s) waiting on you", "1 question(s) not yet asked", "1 question(s) ended unanswered after 7 days"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("status does not say %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "marmalade") {
		t.Errorf("status shows the reader's words:\n%s", rendered)
	}
}

func TestStatusCountsMessagesByHowTheyEndedAndHowManyWait(t *testing.T) {
	ignore := &intake.Decided{Decision: intake.DecisionIgnore, Reason: "marmalade is not a bug"}
	start := &intake.Decided{Decision: intake.DecisionStart, Rule: "slack-bug-report"}
	ask := &intake.Decided{Decision: intake.DecisionAsk}
	state := intake.State{
		Messages: map[string]*intake.Recorded{
			"unlisted":  {Message: intake.Message{Query: "bugs", Ending: intake.EndingIgnored, EndingReason: intake.ReasonSenderNotListed}},
			"read-out":  {Message: intake.Message{Query: "bugs", Text: "marmalade"}, Decided: ignore},
			"started":   {Message: intake.Message{Query: "bugs", Ending: intake.EndingStarted}, Decided: start, Item: "yoyodyne-1"},
			"refused":   {Message: intake.Message{Query: "bugs", Ending: intake.EndingCouldNotStart}, Decided: start},
			"unread":    {Message: intake.Message{Query: "bugs"}},
			"to-start":  {Message: intake.Message{Query: "bugs"}, Decided: start},
			"question":  {Message: intake.Message{Query: "bugs"}, Decided: ask, Asked: &intake.Asked{To: config.IntakeQuestionsPerson}},
			"late-yes":  {Message: intake.Message{Query: "bugs", Ending: intake.EndingIgnored, EndingReason: intake.ReasonQuestionUnanswered}, Decided: ask, Answer: &intake.Answer{Decision: intake.DecisionStart, Rule: "slack-bug-report"}},
			"answer-no": {Message: intake.Message{Query: "bugs"}, Decided: ask, Answer: &intake.Answer{Decision: intake.DecisionIgnore}},
		},
		Queries: map[string]*intake.QueryState{"bugs": {Messages: 9, Ignored: 1, Skipped: []intake.Window{{}}}},
	}
	counted, _ := ReadIntakeQueries(fakeIntakeRecord{state: state})
	bugs := counted.Queries[0]
	if bugs.Started != 1 || bugs.EndedIgnored != 3 || bugs.CouldNotStart != 1 {
		t.Fatalf("endings = %+v, want 1 started, 3 ignored, 1 could not start", bugs)
	}
	if bugs.Waiting != 4 || bugs.Unread != 1 || bugs.AwaitingStart != 2 || bugs.QuestionsForOperator != 1 {
		t.Fatalf("waiting = %+v, want 4: 1 unread, 2 to start, 1 question", bugs)
	}
	rendered := Standing{IntakeQueries: counted}.RenderIntakeQueries()
	// The dashboard shows Says beside the query's name; status prints the
	// same line, so the two surfaces cannot word it differently.
	if !strings.Contains(rendered, "  bugs: "+bugs.Says+"\n") || bugs.Says == "" {
		t.Errorf("status does not print the read model's line %q:\n%s", bugs.Says, rendered)
	}
	for _, want := range []string{"ended: 1 started work, 3 ignored, 1 could not start", "4 waiting (1 to be read, 1 with a question open, 2 decided to start and not yet admitted)", "1 minute(s) skipped", "`yoyo intake list`"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("status does not say %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "marmalade") {
		t.Errorf("status shows words from a message or the reader:\n%s", rendered)
	}
}
