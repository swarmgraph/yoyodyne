package codex

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

const sampledSession = "01a1904f-5501-7100-b3b3-3ab360c57e98"

// sampledReset is the reset time the sample carries, 1793803253 in Unix seconds.
var sampledReset = time.Date(2026, 11, 4, 14, 40, 53, 0, time.UTC)

type clockAt struct{ at time.Time }

func (c clockAt) Now() time.Time { return c.at }

type heldWindows struct {
	readings []backend.UsageWindowReading
	err      error
}

func (h *heldWindows) RecordUsageWindows(readings []backend.UsageWindowReading) error {
	h.readings = append(h.readings, readings...)
	return h.err
}

// limitsTurn runs one turn of the sampled session, starting at started, under an
// account whose session record is record in a file named name, and returns the
// reported usage limits and the notices the event log carries.
func limitsTurn(t *testing.T, name, record string, started time.Time, recorder backend.UsageWindowRecorder) ([]map[string]any, []string) {
	t.Helper()
	account := t.TempDir()
	directory := filepath.Join(account, "sessions", "2026", "10", "30")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, name), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	var logged []map[string]any
	var notices []string
	result, err := (Backend{
		Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: lines(
			`{"type":"thread.started","thread_id":"`+sampledSession+`"}`,
			`{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}`,
		)}}},
		Clock: clockAt{started}, ConfigDir: account, UsageWindows: recorder,
	}).Run(context.Background(), backend.RunRequest{
		RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: "/worktree",
		Prompt: "do the work", Model: "gpt-6-astra", AccountAlias: testAlias(t),
		EventSink: func(event execution.Event) error {
			var payload map[string]any
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				return err
			}
			if payload["usage_limits"] != nil {
				logged = append(logged, payload)
			}
			if text, _ := payload["text"].(string); strings.Contains(text, "usage limits") {
				notices = append(notices, text)
			}
			return nil
		},
	})
	if err != nil || result.IsError {
		t.Fatalf("the turn failed: %v, %+v", err, result)
	}
	return logged, notices
}

func sampledRecord(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", "sessions", resumedSession+".session.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

const recordName = "rollout-2026-10-30T21-54-41-" + sampledSession + ".jsonl"

// The weekly limit in the recorded session record reaches both the invocation's
// event log and the product's record, as the last reading the turn wrote.
func TestTheWeeklyLimitIsReadFromTheSessionRecord(t *testing.T) {
	t.Parallel()
	recorder := &heldWindows{}
	logged, _ := limitsTurn(t, recordName, sampledRecord(t), time.Date(2026, 10, 31, 4, 54, 40, 0, time.UTC), recorder)
	if len(recorder.readings) != 1 {
		t.Fatalf("recorded = %+v, want the one weekly window", recorder.readings)
	}
	got := recorder.readings[0]
	percent, reported := got.Percent()
	if got.Window != backend.UsageWindowSevenDay || !reported || percent != 11 || got.ResetsAt == nil || !got.ResetsAt.Equal(sampledReset) {
		t.Fatalf("recorded = %+v, want 11%% of the week, resetting %s", got, sampledReset)
	}
	if got.Provider != domain.BackendCodex || got.Account != testAlias(t) || got.Session != sampledSession || got.Model != "gpt-6-astra" {
		t.Fatalf("recorded = %+v, want the invocation that observed it", got)
	}
	counts := readTokenCounts(t, filepath.Join("testdata", "sessions", resumedSession+".session.jsonl"))
	if last, _ := time.Parse(time.RFC3339, counts[len(counts)-1].Timestamp); !got.At.Equal(last) {
		t.Fatalf("read at %s, want the last reading's own time %s", got.At, last)
	}
	if len(logged) != 1 {
		t.Fatalf("event log = %+v, want one reading", logged)
	}
	entry := logged[0]["usage_limits"].([]any)[0].(map[string]any)
	if entry["utilization"] != 0.11 || entry["resets_at"] != "2026-11-04T14:40:53Z" || entry["window"] != "seven_day" {
		t.Fatalf("event log entry = %+v", entry)
	}
}

// A resumed session's record still holds what earlier turns read, and a turn
// that wrote no reading of its own observed none.
func TestAnEarlierTurnsLimitIsNotThisTurns(t *testing.T) {
	t.Parallel()
	recorder := &heldWindows{}
	logged, notices := limitsTurn(t, recordName, sampledRecord(t), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), recorder)
	if len(recorder.readings) != 0 || len(logged) != 0 || len(notices) != 0 {
		t.Fatalf("recorded %+v, logged %+v, said %v; want nothing", recorder.readings, logged, notices)
	}
}

// A record the harness cannot read, and a product record that cannot be
// written, are said in the event log and cost the turn nothing.
func TestALimitThatCannotBeReadOrKeptIsSaid(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 10, 31, 4, 54, 40, 0, time.UTC)
	logged, notices := limitsTurn(t, recordName+".zst", "compressed", started, nil)
	if len(logged) != 0 || len(notices) != 1 || !strings.Contains(notices[0], "already compressed") {
		t.Fatalf("logged %+v, said %v", logged, notices)
	}
	logged, _ = limitsTurn(t, recordName, sampledRecord(t), started, &heldWindows{err: errors.New("disk full")})
	if len(logged) != 1 || logged[0]["usage_window_record"] != "failed: disk full" {
		t.Fatalf("logged %+v", logged)
	}
}

func TestOnlyTheAccountsOwnLimitsAreRead(t *testing.T) {
	t.Parallel()
	line := func(limits string) []byte {
		return []byte(`{"timestamp":"2026-10-31T04:54:54Z","type":"event_msg","payload":{"type":"token_count","rate_limits":` + limits + `}}`)
	}
	both := usageLimitReadings(line(`{"limit_id":"codex","primary":{"used_percent":7.5,"window_minutes":300},"secondary":{"window_minutes":10080,"resets_at":1793803253}}`))
	if len(both) != 2 || both[0].Window != backend.UsageWindowFiveHour || both[1].Window != backend.UsageWindowSevenDay {
		t.Fatalf("readings = %+v, want five hours and the week", both)
	}
	if both[0].ResetsAt != nil || both[1].Utilization != nil {
		t.Fatalf("readings = %+v, want what was not reported left out rather than zero", both)
	}
	for _, limits := range []string{`null`, `{"limit_id":"another","primary":{"used_percent":90,"window_minutes":10080}}`, `{"limit_id":"codex","primary":null}`} {
		if readings := usageLimitReadings(line(limits)); len(readings) != 0 {
			t.Fatalf("%s read as %+v", limits, readings)
		}
	}
	if readings, err := sessionUsageLimits(t.TempDir(), "../*", time.Time{}); readings != nil || err != nil {
		t.Fatalf("a session id that is a pattern read %+v, %v", readings, err)
	}
}
