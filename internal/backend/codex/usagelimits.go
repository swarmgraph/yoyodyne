package codex

// How much of the account's usage limits Codex says is used, read from Codex's
// own session record.
//
// The `exec --json` stream says nothing about it. The session record does: the
// rollout-<time>-<session id>.jsonl file Codex writes under the sessions folder
// of the home an invocation runs in carries a token_count line after each
// request to the provider, and beside the counts the limits as the provider
// last reported them:
//
//	{"timestamp":"2026-10-31T04:54:54.727Z","type":"event_msg","payload":{
//	 "type":"token_count","info":{...},"rate_limits":{"limit_id":"codex",
//	  "primary":{"used_percent":11,"window_minutes":10080,"resets_at":1793803253},
//	  "secondary":null}}}
//
// testdata/sessions holds the recorded sample this was read from. So once the
// process has ended, the adapter reads the last such line this invocation
// wrote. A record that is missing, or that carries no reading, yields none, and
// never a reading of zero.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// accountLimitID is the limit_id of the account's own limits. A reading under
// any other id is of something narrower that no sample shows, and is not taken
// for the account's.
const accountLimitID = "codex"

// sessionIDShape is what a session id may be made of. The id comes from the
// provider's stream and goes into a file pattern, so nothing else is looked for.
var sessionIDShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

// sessionLimitLine is the part of a session record's line the reading comes from.
type sessionLimitLine struct {
	Timestamp time.Time `json:"timestamp"`
	Payload   struct {
		Type       string `json:"type"`
		RateLimits *struct {
			LimitID   string            `json:"limit_id"`
			Primary   *sessionLimitSpan `json:"primary"`
			Secondary *sessionLimitSpan `json:"secondary"`
		} `json:"rate_limits"`
	} `json:"payload"`
}

type sessionLimitSpan struct {
	UsedPercent   *float64 `json:"used_percent"`
	WindowMinutes int64    `json:"window_minutes"`
	// ResetsAt is in Unix seconds.
	ResetsAt int64 `json:"resets_at"`
}

// windowName is the shared name for a window of this length. Codex names its
// windows only by how long they are.
func (s sessionLimitSpan) windowName() string {
	switch time.Duration(s.WindowMinutes) * time.Minute {
	case 7 * 24 * time.Hour:
		return backend.UsageWindowSevenDay
	case 5 * time.Hour:
		return backend.UsageWindowFiveHour
	default:
		return fmt.Sprintf("%d_minutes", s.WindowMinutes)
	}
}

// usageLimitReadings reads the windows one line reports, and nothing for a line
// that is not a reading of the account's limits.
func usageLimitReadings(line []byte) []backend.UsageWindowReading {
	// Most of a session record is prompts, replies and tool output, so a line
	// that cannot be a reading is not decoded.
	if !bytes.Contains(line, []byte(`"rate_limits"`)) {
		return nil
	}
	var decoded sessionLimitLine
	if json.Unmarshal(line, &decoded) != nil || decoded.Payload.Type != "token_count" ||
		decoded.Payload.RateLimits == nil || decoded.Payload.RateLimits.LimitID != accountLimitID || decoded.Timestamp.IsZero() {
		return nil
	}
	var readings []backend.UsageWindowReading
	for _, span := range []*sessionLimitSpan{decoded.Payload.RateLimits.Primary, decoded.Payload.RateLimits.Secondary} {
		if span == nil || span.WindowMinutes <= 0 {
			continue
		}
		reading := backend.UsageWindowReading{Window: span.windowName(), At: decoded.Timestamp.UTC()}
		if span.UsedPercent != nil {
			used := *span.UsedPercent / 100
			reading.Utilization = &used
		}
		if span.ResetsAt > 0 {
			resets := time.Unix(span.ResetsAt, 0).UTC()
			reading.ResetsAt = &resets
		}
		readings = append(readings, reading)
	}
	return readings
}

// lastUsageLimits is the last reading a session record carries from since on.
// The bound keeps a resumed session's earlier turns out: what they read is not
// what this invocation observed.
func lastUsageLimits(record io.Reader, since time.Time) ([]backend.UsageWindowReading, error) {
	var last []backend.UsageWindowReading
	reader := bufio.NewReaderSize(record, 1<<16)
	for {
		line, err := reader.ReadBytes('\n')
		if readings := usageLimitReadings(line); len(readings) > 0 && !readings[0].At.Before(since) {
			last = readings
		}
		if errors.Is(err, io.EOF) {
			return last, nil
		}
		if err != nil {
			return last, err
		}
	}
}

// sessionUsageLimits reads the last usage limits the session's record under
// home carries from since on. Codex files a record by the day its session
// started, so it is found by the session id its name ends in.
func sessionUsageLimits(home, session string, since time.Time) ([]backend.UsageWindowReading, error) {
	if !sessionIDShape.MatchString(session) {
		return nil, nil
	}
	sessions := os.DirFS(filepath.Join(home, "sessions"))
	names, err := fs.Glob(sessions, "*/*/*/rollout-*-"+session+".jsonl")
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		// Codex compresses a record it has finished with. One already compressed
		// is said rather than passed over, because the limits in it go unread.
		if packed, _ := fs.Glob(sessions, "*/*/*/rollout-*-"+session+".jsonl.zst"); len(packed) > 0 {
			return nil, errors.New("Codex had already compressed its session record, which the harness does not read")
		}
		return nil, nil
	}
	var last []backend.UsageWindowReading
	for _, name := range names {
		file, err := sessions.Open(name)
		if err != nil {
			return nil, err
		}
		readings, err := lastUsageLimits(file, since)
		file.Close()
		if err != nil {
			return nil, err
		}
		if len(readings) > 0 && (len(last) == 0 || readings[0].At.After(last[0].At)) {
			last = readings
		}
	}
	return last, nil
}

// recordUsageLimits puts what the invocation's session record says about the
// account's limits in the invocation's event log, which is the run's or the
// conversation's record of it, and hands it to the product's record. A reading
// that could not be made or kept costs the reading and not the invocation: the
// event log says so and the result stands. heardBy carries the provider, account
// and requested model the invocation was made under.
func (p *streamParser) recordUsageLimits(recorder backend.UsageWindowRecorder, heardBy backend.UsageWindowReading, home string, since time.Time) error {
	session := p.result.SessionID
	if session == "" {
		return nil
	}
	readings, err := sessionUsageLimits(home, session, since)
	if err != nil {
		return p.emit(execution.EventProcessOutput, map[string]any{
			"stream": "harness",
			"text":   truncate(p.redactor.Redact("the usage limits in Codex's session record could not be read: " + err.Error())),
		})
	}
	if len(readings) == 0 {
		return nil
	}
	model := p.result.ResolvedModel
	if model == "" {
		model = heardBy.Model
	}
	for index := range readings {
		readings[index].Provider = heardBy.Provider
		readings[index].Account = strings.TrimSpace(heardBy.Account)
		readings[index].Model = model
		readings[index].Session = session
	}
	payload := map[string]any{"provider_type": "token_count", "usage_limits": append([]backend.UsageWindowReading(nil), readings...)}
	if recorder != nil {
		if err := recorder.RecordUsageWindows(readings); err != nil {
			payload["usage_window_record"] = "failed: " + err.Error()
		}
	}
	return p.emit(execution.EventProcessOutput, payload)
}
