package intake

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
)

func TestAnAnswerIsReadByTheFieldNamesTheQueryDeclares(t *testing.T) {
	query := testQuery()
	query.TimeFormat = ""
	messages, more, problem := readAnswer(`{"messages":[{"id":17,"user":"U-listed","text":"broken","ts":"2026-11-19T08:20:00.000100Z","permalink":"https://x.test/1"},{"id":"b","user":"U2","text":null,"ts":"2026-11-19T09:00:00Z"}],"has_more":true}`, query)
	if problem != "" || !more || len(messages) != 2 {
		t.Fatalf("messages %+v, more %v, problem %q", messages, more, problem)
	}
	if first := messages[0]; first.ID != "17" || first.Text != "broken" || first.Link != "https://x.test/1" || !first.SentAt.Equal(time.Date(2026, 11, 19, 8, 20, 0, 100000, time.UTC)) {
		t.Fatalf("first = %+v", first)
	}
	if second := messages[1]; second.Text != "" || !second.SentAt.Equal(time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("second = %+v", second)
	}
	// Structured content is preferred to the text beside it.
	if messages, _, problem := readAnswer("a caption\nstructured content: {\"messages\":[]}", query); problem != "" || len(messages) != 0 {
		t.Fatalf("structured content: %v, %q", messages, problem)
	}
	if messages, more, problem := readAnswer(`{"messages":null}`, query); problem != "" || more || len(messages) != 0 {
		t.Fatalf("an empty answer: %v, %v, %q", messages, more, problem)
	}
}

func TestAnAnswerOfTheWrongShapeSaysWhichFieldAndNothingAMessageSaid(t *testing.T) {
	query := testQuery()
	for answer, want := range map[string]string{
		`not json at all`:                  "not one JSON object",
		`{"results":[]}`:                   `no "messages" field`,
		`{"messages":{}}`:                  "is not a list",
		`{"messages":[],"has_more":"yes"}`: "more_field",
		`{"messages":["secret words"]}`:    "is not an object",
		`{"messages":[{"user":"U","text":"secret words","ts":"1"}]}`:                `no "id" field`,
		`{"messages":[{"id":"a","text":"secret words","ts":"1"}]}`:                  `no "user" field`,
		`{"messages":[{"id":"a","user":"U","ts":"1"}]}`:                             `no "text" field`,
		`{"messages":[{"id":"a","user":"U","text":"secret words"}]}`:                `no "ts" field`,
		`{"messages":[{"id":"a","user":"U","text":"secret words","ts":"Tuesday"}]}`: "not a time",
		`{"messages":[{"id":"a","user":"U","text":7,"ts":"1"}]}`:                    "not text",
	} {
		_, _, problem := readAnswer(answer, query)
		if !strings.Contains(problem, want) {
			t.Errorf("%s: problem %q, want it to say %q", answer, problem, want)
		}
		if strings.Contains(problem, "secret") || strings.Contains(problem, "Tuesday") {
			t.Errorf("%s: the problem repeats what the message said: %q", answer, problem)
		}
	}
}

// A message's time is read in the query's format and no other: RFC 3339 by
// default, and whole seconds since 1970 for unix_seconds, written as text or as
// a number, with any decimal part dropped.
func TestAMessageTimeIsReadInTheQuerysFormat(t *testing.T) {
	sent := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		format config.IntakeTimeFormat
		ts     string
		want   time.Time
		says   string
	}{
		{"", `"2026-11-20T08:00:00Z"`, sent, ""},
		{config.IntakeTimeRFC3339, `"2026-11-20T00:00:00-08:00"`, sent, ""},
		{config.IntakeTimeRFC3339, `"1795161600"`, time.Time{}, "RFC 3339"},
		{config.IntakeTimeRFC3339, `1795161600`, time.Time{}, "RFC 3339"},
		{config.IntakeTimeUnixSeconds, `"1795161600"`, sent, ""},
		{config.IntakeTimeUnixSeconds, `1795161600`, sent, ""},
		{config.IntakeTimeUnixSeconds, `"1795161600.999900"`, sent, ""},
		{config.IntakeTimeUnixSeconds, `1795161600.5`, sent, ""},
		{config.IntakeTimeUnixSeconds, `"2026-11-20T08:00:00Z"`, time.Time{}, "whole seconds since 1970"},
		{config.IntakeTimeUnixSeconds, `"-5"`, time.Time{}, "whole seconds since 1970"},
		{config.IntakeTimeUnixSeconds, `"1e9"`, time.Time{}, "whole seconds since 1970"},
	} {
		query := testQuery()
		query.TimeFormat = test.format
		messages, _, problem := readAnswer(`{"messages":[{"id":"a","user":"U","text":"t","ts":`+test.ts+`}]}`, query)
		if test.says != "" {
			if !strings.Contains(problem, test.says) || !strings.Contains(problem, "time_format") {
				t.Errorf("%q in %q: problem %q, want it to say %q and name time_format", test.ts, test.format, problem, test.says)
			}
			continue
		}
		if problem != "" || len(messages) != 1 || !messages[0].SentAt.Equal(test.want) || messages[0].SentAt.Location() != time.UTC {
			t.Errorf("%q in %q: messages %+v, problem %q, want sent at %s", test.ts, test.format, messages, problem, test.want)
		}
	}
}

// The window's two times are written in the query's format: RFC 3339 in UTC to
// the whole second, or the whole seconds since 1970.
func TestAWindowTimeIsWrittenInTheQuerysFormat(t *testing.T) {
	when := time.Date(2026, 11, 20, 0, 0, 0, 750_000_000, time.FixedZone("PST", -8*60*60))
	if got := windowTime(when, config.IntakeTimeRFC3339); got != "2026-11-20T08:00:00Z" {
		t.Errorf("rfc3339 = %q", got)
	}
	if got := windowTime(when, config.IntakeTimeUnixSeconds); got != "1795161600" {
		t.Errorf("unix_seconds = %q", got)
	}
	query := testQuery()
	query.TimeFormat = ""
	if got := windowTime(when, query.Format()); got != "2026-11-20T08:00:00Z" {
		t.Errorf("a query naming no format = %q, want RFC 3339", got)
	}
}
