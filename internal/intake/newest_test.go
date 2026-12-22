package intake

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/mcpcall"
)

// newestSource is a source that takes only a count, as Slack's channel
// history does: it returns its newest messages, newest first, and an answer
// holding more than capacity messages comes back cut, as one past 32 KiB does.
type newestSource struct {
	mu       sync.Mutex
	items    []sourceItem
	capacity int
	counts   []int
}

func (f *newestSource) Do(ctx context.Context, caller mcpcall.Caller, requests []mcpcall.Request) ([]mcpcall.Answer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	request := requests[0]
	var arguments map[string]any
	if err := json.Unmarshal(request.Arguments, &arguments); err != nil {
		return nil, err
	}
	if arguments["channel"] != "bugs" {
		return nil, fmt.Errorf("the query's literal arguments were not passed: %v", arguments)
	}
	if _, windowed := arguments["after"]; windowed {
		return nil, fmt.Errorf("a source with no time window was asked for one: %v", arguments)
	}
	limit, ok := arguments["limit"].(float64)
	if !ok || limit != float64(int(limit)) {
		return nil, fmt.Errorf("the count %v is not a whole number", arguments["limit"])
	}
	count := int(limit)
	f.counts = append(f.counts, count)
	items := append([]sourceItem(nil), f.items...)
	sort.Slice(items, func(i, j int) bool { return items[i].at.After(items[j].at) })
	more := len(items) > count
	if more {
		items = items[:count]
	}
	if len(items) > f.capacity {
		return []mcpcall.Answer{{Tool: request.Tool, Outcome: mcpcall.OutcomePerformed, Result: `{"messages":[{"id":"cut`, Cut: true, ResultBytes: 40000}}, nil
	}
	messages := []map[string]any{}
	for _, item := range items {
		messages = append(messages, map[string]any{"ts": fmt.Sprintf("%d.000100", item.at.Unix()), "id": item.id, "user": item.sender, "text": item.text})
	}
	encoded, _ := json.Marshal(map[string]any{"messages": messages, "has_more": more})
	return []mcpcall.Answer{{Tool: request.Tool, Outcome: mcpcall.OutcomePerformed, Result: string(encoded)}}, nil
}

func newestQuery(count int) config.IntakeQuery {
	query := testQuery()
	query.SinceArgument, query.UntilArgument = "", ""
	query.Tool, query.CountArgument, query.Count = "slack.history", "limit", count
	return query
}

// newestFixture is a fixture whose one query, bugs, reads a source with no
// time window, switched on at the fixture's clock and moved to the next
// schedule window.
func newestFixture(t *testing.T, count, capacity int) (*fixture, *newestSource, time.Time) {
	t.Helper()
	f := newFixture(t, map[string]config.IntakeQuery{"bugs": newestQuery(count)})
	source := &newestSource{capacity: capacity}
	f.runner.Calls = source
	switchedOn := f.now
	f.switchOn(t, "bugs")
	return f, source, switchedOn
}

// A window the answer holds whole: one call for the query's count, every
// message sent inside the window written down whatever order it came back in,
// one already read and one too recent left out, and the time read up to moved
// to the window's end with nothing recorded as missed.
func TestANewestMessagesQueryKeepsOnlyTheWindowItIsReading(t *testing.T) {
	f, source, switchedOn := newestFixture(t, 20, 50)
	edge := f.now.Add(-Settle)
	source.items = []sourceItem{
		{id: "already-read", sender: "U-listed", text: "before the query was switched on", at: switchedOn.Add(-time.Minute)},
		{id: "first", sender: "U-listed", text: "inside the window", at: switchedOn.Add(5 * time.Minute)},
		{id: "second", sender: "U-listed", text: "inside the window too", at: switchedOn.Add(30 * time.Minute)},
		{id: "settling", sender: "U-listed", text: "within the last ten minutes", at: edge.Add(time.Minute)},
	}
	result := f.run(t, "bugs")
	if result.Outcome != RunRead || result.Calls != 1 || result.Messages != 2 || len(result.Missed) != 0 || len(result.Skipped) != 0 {
		t.Fatalf("run = %+v, want one call recording two messages and nothing missed", result)
	}
	if len(source.counts) != 1 || source.counts[0] != 20 {
		t.Fatalf("asked for counts %v, want one call for 20", source.counts)
	}
	state := f.state(t)
	for _, id := range []string{"first", "second"} {
		if state.Messages[messageKey("slack", id)] == nil {
			t.Fatalf("message %s was not recorded", id)
		}
	}
	for _, id := range []string{"already-read", "settling"} {
		if state.Messages[messageKey("slack", id)] != nil {
			t.Fatalf("message %s, outside the window, was recorded", id)
		}
	}
	standing := state.Query("bugs")
	if !standing.ReadUpTo.Equal(edge) || len(standing.Missed) != 0 || standing.NextCount != 20 {
		t.Fatalf("query = read up to %s, missed %v, next count %d; want %s, none, 20", standing.ReadUpTo, standing.Missed, standing.NextCount, edge)
	}
	if len(f.notes.reports) != 0 {
		t.Fatalf("filed %d reports, want none", len(f.notes.reports))
	}

	// The message held back as too recent is read by the next run.
	f.next()
	if result := f.run(t, "bugs"); result.Messages != 1 || len(result.Missed) != 0 {
		t.Fatalf("next run = %+v, want the settled message recorded and nothing missed", result)
	}
	if f.state(t).Messages[messageKey("slack", "settling")] == nil {
		t.Fatal("the message that was settling was not read by the next run")
	}
}

// An answer holding as many messages as were asked for, whose oldest is newer
// than the time read up to, leaves a stretch that may hold messages never
// seen: it is recorded on the query, counted, and reported once to the
// development manager in plain words, and the query still moves on.
func TestANewestMessagesQueryReportsAStretchItCouldNotHaveSeen(t *testing.T) {
	f, source, switchedOn := newestFixture(t, 3, 50)
	for minute := 1; minute <= 6; minute++ {
		source.items = append(source.items, sourceItem{id: fmt.Sprintf("m%d", minute), sender: "U-listed", text: "a crowded channel", at: switchedOn.Add(time.Duration(minute) * 5 * time.Minute)})
	}
	result := f.run(t, "bugs")
	oldestReturned := switchedOn.Add(20 * time.Minute)
	if result.Outcome != RunRead || result.Messages != 3 || len(result.Missed) != 1 {
		t.Fatalf("run = %+v, want three messages and one stretch possibly missed", result)
	}
	missed := result.Missed[0]
	if !missed.From.Equal(switchedOn) || !missed.Until.Equal(oldestReturned) {
		t.Fatalf("missed %s to %s, want %s to %s", missed.From, missed.Until, switchedOn, oldestReturned)
	}
	standing := f.state(t).Query("bugs")
	if len(standing.Missed) != 1 || standing.Missed[0].Count != 3 || !standing.ReadUpTo.Equal(f.now.Add(-Settle)) {
		t.Fatalf("query = %+v, want one stretch recorded with the count 3 and the time read up to moved on", standing)
	}
	if len(f.notes.reports) != 1 {
		t.Fatalf("filed %d reports, want one", len(f.notes.reports))
	}
	reported := f.notes.reports[0]
	if reported.Severity != "warning" || reported.For != domain.RoleDevelopmentManager {
		t.Fatalf("report = %+v, want a warning for the development manager", reported)
	}
	for _, want := range []string{
		"The intake query bugs may have missed messages sent between " + localTime(switchedOn) + " and " + localTime(oldestReturned) + ".",
		"Its source can return only its newest messages, and all 3 it returned were sent after " + localTime(oldestReturned) + ", so anything sent in that time was not read.",
		"the query's count is too small for how busy the source is, or the query should run more often",
		"which only the operator changes",
	} {
		if !strings.Contains(reported.Message, want) {
			t.Errorf("report says %q, want it to say %q", reported.Message, want)
		}
	}
	for _, text := range []string{"crowded", "U-listed"} {
		if strings.Contains(reported.Message, text) {
			t.Errorf("report carries %q from the messages: %q", text, reported.Message)
		}
	}
}

// An answer past the 32 KiB one call may return halves the count and asks
// again within the run; the count that fits is kept, doubled for the next
// call up to the query's count, and the stretch the smaller count did not
// reach is recorded as possibly missed.
func TestANewestMessagesQueryHalvesTheCountForAnAnswerAtTheSizeLimit(t *testing.T) {
	f, source, switchedOn := newestFixture(t, 8, 2)
	for minute := 1; minute <= 5; minute++ {
		source.items = append(source.items, sourceItem{id: fmt.Sprintf("m%d", minute), sender: "U-listed", text: "long", at: switchedOn.Add(time.Duration(minute) * time.Minute)})
	}
	result := f.run(t, "bugs")
	if fmt.Sprint(source.counts) != "[8 4 2]" {
		t.Fatalf("asked for counts %v, want 8, then 4, then 2", source.counts)
	}
	if result.Outcome != RunRead || result.Calls != 3 || result.Messages != 2 || len(result.Missed) != 1 {
		t.Fatalf("run = %+v, want two messages from the third call and one stretch possibly missed", result)
	}
	if standing := f.state(t).Query("bugs"); standing.NextCount != 4 || standing.Missed[0].Count != 2 {
		t.Fatalf("query = next count %d, missed %v; want the next call to ask for 4 and the stretch recorded at 2", standing.NextCount, standing.Missed)
	}
	// The next run starts from the count written down, and grows back once
	// answers fit again.
	f.next()
	source.capacity = 50
	f.run(t, "bugs")
	if fmt.Sprint(source.counts[3:]) != "[4]" || f.state(t).Query("bugs").NextCount != 8 {
		t.Fatalf("next run asked %v and left the next count at %d, want 4 asked and 8 next", source.counts[3:], f.state(t).Query("bugs").NextCount)
	}
}

// Where even a count of one is cut, the newest message alone is too large:
// the window is recorded as skipped with why, the time read up to moves past
// it, and one warning goes to the development manager.
func TestANewestMessagesQuerySkipsAWindowWhoseNewestMessageIsTooLarge(t *testing.T) {
	f, source, switchedOn := newestFixture(t, 8, 0)
	source.items = []sourceItem{{id: "huge", sender: "U-listed", text: "too large", at: switchedOn.Add(time.Minute)}}
	result := f.run(t, "bugs")
	if fmt.Sprint(source.counts) != "[8 4 2 1]" {
		t.Fatalf("asked for counts %v, want 8, 4, 2, then 1", source.counts)
	}
	edge := f.now.Add(-Settle)
	if result.Outcome != RunRead || len(result.Skipped) != 1 || result.Messages != 0 {
		t.Fatalf("run = %+v, want the window skipped and nothing recorded", result)
	}
	standing := f.state(t).Query("bugs")
	if len(standing.SkippedWindows) != 1 || len(standing.Skipped) != 0 || !standing.SkippedWindows[0].From.Equal(switchedOn) || !standing.SkippedWindows[0].Until.Equal(edge) || !standing.ReadUpTo.Equal(edge) {
		t.Fatalf("query = %+v, want the window %s to %s skipped and read past", standing, switchedOn, edge)
	}
	if !strings.Contains(f.recordText(t), "the newest message alone was too large to read in one call") {
		t.Fatal("the record does not say why the window was skipped")
	}
	if len(f.notes.reports) != 1 || f.notes.reports[0].For != domain.RoleDevelopmentManager || !strings.Contains(f.notes.reports[0].Message, "even the newest one alone was more than the 32 KiB") {
		t.Fatalf("reports = %+v, want one warning for the development manager", f.notes.reports)
	}
}

// A query that names since_argument and until_argument is read as it always
// was: by time window, with no count on any call or line.
func TestAQueryWithATimeWindowIsReadAsBefore(t *testing.T) {
	f := newFixture(t, nil)
	f.source.items = []sourceItem{{id: "one", sender: "U-listed", text: "hello", at: f.now.Add(5 * time.Minute)}}
	f.switchOn(t, "bugs")
	if result := f.run(t, "bugs"); result.Outcome != RunRead || result.Messages != 1 || len(result.Missed) != 0 {
		t.Fatalf("run = %+v, want one message read by window", result)
	}
	if len(f.source.asked) != 1 {
		t.Fatalf("asked for %d windows, want one", len(f.source.asked))
	}
	if text := f.recordText(t); strings.Contains(text, `"count"`) || strings.Contains(text, "next_count") || strings.Contains(text, "missed") {
		t.Fatalf("a time-window query's record carries a count:\n%s", text)
	}
}
