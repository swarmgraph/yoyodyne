package codex

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The samples under testdata/sessions are taken from the harness's own records
// of its Codex invocations: Codex's session record for a session the harness
// started, the harness's event log for the same invocations, and its spend log.
// Each line is reduced to a fixed list of fields, so anything a record carries
// that is not on the list (prompts, replies, reasoning, paths, account and user
// identifiers, login state) never reaches a sample. testdata/sessions/README.md
// says where each sample came from and how it was made again.

// keep copies the named fields of object into a new object. A name may be
// "field.sub" to keep one field of a nested object.
func keep(object map[string]any, names ...string) map[string]any {
	kept := map[string]any{}
	for _, name := range names {
		head, rest, nested := strings.Cut(name, ".")
		value, found := object[head]
		if !found {
			continue
		}
		if !nested {
			kept[head] = value
			continue
		}
		inner, ok := value.(map[string]any)
		if !ok {
			continue
		}
		into, _ := kept[head].(map[string]any)
		if into == nil {
			into = map[string]any{}
		}
		for key, value := range keep(inner, rest) {
			into[key] = value
		}
		kept[head] = into
	}
	return kept
}

func payloadOf(line map[string]any) map[string]any {
	payload, _ := line["payload"].(map[string]any)
	return payload
}

// sessionEvidence reduces one line of a Codex session record to what the spend
// and usage samples need: the CLI version and context window, each turn's
// model and effort, every usage count with the usage-limit reading beside it,
// and when a turn started, finished, or was compacted. Every other line is
// dropped. The second result says whether the line is kept.
func sessionEvidence(raw []byte) ([]byte, bool, error) {
	var line map[string]any
	if err := json.Unmarshal(raw, &line); err != nil {
		return nil, false, err
	}
	payload := payloadOf(line)
	kind, _ := line["type"].(string)
	inner, _ := payload["type"].(string)
	var kept map[string]any
	switch {
	case kind == "session_meta":
		kept = keep(payload, "id", "cli_version", "source", "context_window", "model_provider")
	case kind == "turn_context":
		kept = keep(payload, "turn_id", "model", "effort")
	case kind == "token_usage_record":
		kept = keep(payload, "thread_id", "turn_id", "usage", "turn_token_usage", "thread_token_usage")
	case kind == "compacted" || inner == "context_compacted":
		kept = keep(payload, "type")
	case kind == "event_msg" && (inner == "task_started" || inner == "task_complete"):
		kept = keep(payload, "type", "turn_id", "model_context_window")
	case kind == "event_msg" && inner == "token_count":
		kept = keep(payload, "type", "info",
			"rate_limits.limit_id", "rate_limits.limit_name", "rate_limits.primary", "rate_limits.secondary",
			"rate_limits.plan_type", "rate_limits.rate_limit_reached_type",
			"rate_limits.credits.has_credits", "rate_limits.credits.unlimited")
	default:
		return nil, false, nil
	}
	out := keep(line, "timestamp", "ordinal", "type")
	out["payload"] = kept
	encoded, err := json.Marshal(out)
	return encoded, true, err
}

// spendEvidence reduces one line of the harness's spend log to which call it
// was, the counters it recorded, and the cost it settled on. The account alias,
// the configuration revision, and the conversation are dropped.
func spendEvidence(raw []byte) ([]byte, error) {
	var line map[string]any
	if err := json.Unmarshal(raw, &line); err != nil {
		return nil, err
	}
	kept := keep(line, "at", "backend", "adapter_version", "model", "resolved_model", "effort", "role", "phase",
		"work_item_id", "run_id", "session_id", "invocation_id", "usage", "counters", "running_counters",
		"usage_adjustments", "usage_partial", "failed", "amount_usd", "reported_total_usd", "billing_mode",
		"cost.kind", "cost.usd", "cost.unknown")
	return json.Marshal(kept)
}

// eventEvidence reduces one event of the harness's own event log to the
// session an invocation ran in and the usage its stream's terminal carried.
// Only the events that start and end an invocation are kept; the reply, the
// command line, and the executable's path are dropped.
func eventEvidence(raw []byte) ([]byte, bool, error) {
	var line map[string]any
	if err := json.Unmarshal(raw, &line); err != nil {
		return nil, false, err
	}
	kind, _ := line["type"].(string)
	if kind != string(execution.EventRunStarted) && kind != string(execution.EventRunCompleted) {
		return nil, false, nil
	}
	out := keep(line, "sequence", "timestamp", "type", "source")
	out["payload"] = keep(payloadOf(line), "session_id", "terminal_reason", "is_error", "provider_usage", "usage")
	encoded, err := json.Marshal(out)
	return encoded, true, err
}

// TestRecordCodexEvidence writes a sample from one of the harness's own
// records. It runs only when asked, as testdata/sessions/README.md says:
//
//	YOYODYNE_CODEX_EVIDENCE_KIND   session, spend, or events
//	YOYODYNE_CODEX_EVIDENCE_IN     the record to read (a session record decompressed)
//	YOYODYNE_CODEX_EVIDENCE_MATCH  for spend and events, the session ids or work
//	                               items to keep, separated by commas
//	YOYODYNE_CODEX_EVIDENCE_OUT    the sample to write
func TestRecordCodexEvidence(t *testing.T) {
	kind := os.Getenv("YOYODYNE_CODEX_EVIDENCE_KIND")
	if kind == "" {
		t.Skip("writes a sample only when YOYODYNE_CODEX_EVIDENCE_KIND names one")
	}
	matches := map[string]bool{}
	for _, match := range strings.Split(os.Getenv("YOYODYNE_CODEX_EVIDENCE_MATCH"), ",") {
		if match = strings.TrimSpace(match); match != "" {
			matches[match] = true
		}
	}
	in, err := os.Open(os.Getenv("YOYODYNE_CODEX_EVIDENCE_IN"))
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	var out bytes.Buffer
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for scanner.Scan() {
		raw := scanner.Bytes()
		var probe struct {
			SessionID  string `json:"session_id"`
			WorkItemID string `json:"work_item_id"`
			Payload    struct {
				SessionID string `json:"session_id"`
			} `json:"payload"`
		}
		_ = json.Unmarshal(raw, &probe)
		var line []byte
		var kept bool
		switch kind {
		case "session":
			line, kept, err = sessionEvidence(raw)
		case "spend":
			if matches[probe.SessionID] || matches[probe.WorkItemID] {
				line, err = spendEvidence(raw)
				kept = true
			}
		case "events":
			if matches[probe.Payload.SessionID] {
				line, kept, err = eventEvidence(raw)
			}
		default:
			t.Fatalf("unknown evidence kind %q", kind)
		}
		if err != nil {
			t.Fatal(err)
		}
		if kept {
			out.Write(line)
			out.WriteByte('\n')
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("YOYODYNE_CODEX_EVIDENCE_OUT"), out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// What a record of the harness's carries that must never reach a sample. Each
// is written here as a record holds it, and each reduction above is shown to
// drop it.
const (
	secretToken     = "sk-proj-abcdefghijklmnopqrstuvwxyz0123456789"
	secretJWT       = "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ1c2VyIn0.c2lnbmF0dXJl"
	secretAccount   = "acct-7b1c2d3e-0000-4f00-9a00-123456789abc"
	secretUser      = "user-a1b2c3d4e5f6"
	secretEmail     = "someone@example.com"
	secretHome      = "/Users/someone/private"
	secretPrompt    = "the whole prompt the role was given"
	secretReasoning = "gAAAAABencryptedreasoning"
)

var secrets = []string{secretToken, secretJWT, secretAccount, secretUser, secretEmail, secretHome, secretPrompt, secretReasoning}

func TestEachReductionDropsSecretsAndAccountIdentifiers(t *testing.T) {
	t.Parallel()

	sessionLines := []string{
		`{"timestamp":"t","type":"session_meta","payload":{"id":"s","cli_version":"0.163.0","source":"exec","creator_account_id":"` + secretAccount + `","creator_user_id":"` + secretUser + `","cwd":"` + secretHome + `","base_instructions":{"text":"` + secretPrompt + `"},"git":{"repository_url":"git@github.com:` + secretEmail + `"}}}`,
		`{"timestamp":"t","type":"turn_context","payload":{"turn_id":"u","model":"gpt-6-astra","effort":"high","cwd":"` + secretHome + `","workspace_roots":["` + secretHome + `"],"permission_profile":{"entries":[{"path":"` + secretHome + `"}]}}}`,
		`{"timestamp":"t","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":1}},"rate_limits":{"limit_id":"codex","primary":{"used_percent":11,"window_minutes":10080,"resets_at":1},"credits":{"has_credits":false,"balance":"0","account_id":"` + secretAccount + `"},"individual_limit":{"user_id":"` + secretUser + `"}}}}`,
		`{"timestamp":"t","type":"token_usage_record","payload":{"thread_id":"s","turn_id":"u","response_id":"resp","usage":{"input_tokens":1},"auth":"` + secretJWT + `"}}`,
		`{"timestamp":"t","type":"event_msg","payload":{"type":"task_complete","turn_id":"u","last_agent_message":"` + secretPrompt + `"}}`,
	}
	dropped := []string{
		`{"timestamp":"t","type":"response_item","payload":{"type":"message","content":[{"text":"` + secretPrompt + `"}]}}`,
		`{"timestamp":"t","type":"response_item","payload":{"type":"reasoning","encrypted_content":"` + secretReasoning + `"}}`,
		`{"timestamp":"t","type":"response_item","payload":{"type":"function_call","arguments":"{\"cmd\":\"cat ` + secretHome + `\"}"}}`,
		`{"timestamp":"t","type":"event_msg","payload":{"type":"item_completed","item":{"text":"` + secretToken + `"}}}`,
	}
	var reduced []string
	for _, line := range sessionLines {
		out, kept, err := sessionEvidence([]byte(line))
		if err != nil || !kept {
			t.Fatalf("sessionEvidence(%s) = kept %v, %v", line, kept, err)
		}
		reduced = append(reduced, string(out))
	}
	for _, line := range dropped {
		if out, kept, err := sessionEvidence([]byte(line)); err != nil || kept {
			t.Fatalf("sessionEvidence kept a line it must drop: %s -> %s (%v)", line, out, err)
		}
	}
	spend, err := spendEvidence([]byte(`{"at":"t","backend":"codex","account_alias":"` + secretEmail + `","config_revision":"cfg","conversation_id":"chat","session_id":"s","counters":{"fresh_input":1},"unknown":"` + secretPrompt + `","cost":{"kind":"unknown","usd":0,"account":"` + secretAccount + `"}}`))
	if err != nil {
		t.Fatal(err)
	}
	reduced = append(reduced, string(spend))
	events := []string{
		`{"sequence":1,"timestamp":"t","type":"run.started","source":"codex","payload":{"session_id":"s","executable":"` + secretHome + `/codex","prompt":"` + secretPrompt + `"}}`,
		`{"sequence":2,"timestamp":"t","type":"run.completed","source":"codex","payload":{"session_id":"s","result":"` + secretPrompt + `","provider_usage":{"input_tokens":1},"env":"OPENAI_API_KEY=` + secretToken + `"}}`,
	}
	for _, line := range events {
		out, kept, err := eventEvidence([]byte(line))
		if err != nil || !kept {
			t.Fatalf("eventEvidence(%s) = kept %v, %v", line, kept, err)
		}
		reduced = append(reduced, string(out))
	}
	if _, kept, _ := eventEvidence([]byte(`{"type":"process.output","payload":{"text":"` + secretToken + `"}}`)); kept {
		t.Fatal("eventEvidence kept a line of the process's output")
	}
	for _, line := range reduced {
		for _, secret := range secrets {
			if strings.Contains(line, secret) {
				t.Errorf("a reduced line still carries %q: %s", secret, line)
			}
		}
	}
	// What the samples are for survives the reduction.
	for _, want := range []string{`"cli_version":"0.163.0"`, `"effort":"high"`, `"used_percent":11`, `"window_minutes":10080`, `"fresh_input":1`, `"provider_usage":{"input_tokens":1}`} {
		if !strings.Contains(strings.Join(reduced, "\n"), want) {
			t.Errorf("no reduced line carries %s", want)
		}
	}
}

// The shapes of a secret or an account identifier no saved recording may
// carry, whether it was reduced above or saved whole as the CLI wrote it.
var leakShapes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}`),
	regexp.MustCompile(`/Users/|/home/`),
	regexp.MustCompile(`(?i)(account|user|org)_?id`),
	regexp.MustCompile(`(?i)(api[_-]?key|access_token|refresh_token|id_token|authorization|bearer)`),
	regexp.MustCompile(`sk-[A-Za-z0-9_-]{16,}`),
	regexp.MustCompile(`eyJ[A-Za-z0-9_-]{10,}\.`),
	regexp.MustCompile(`"(base_instructions|encrypted_content|last_agent_message|cwd|git)"`),
}

func TestNoSavedCodexRecordingCarriesASecretOrAnAccountIdentifier(t *testing.T) {
	t.Parallel()

	var paths []string
	for _, pattern := range []string{"testdata/streams/*/*.jsonl", "testdata/sessions/*/*.jsonl"} {
		found, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, found...)
	}
	if len(paths) < 6 {
		t.Fatalf("found %d recordings, want the streams and the session samples: %v", len(paths), paths)
	}
	redactor := execution.NewRedactor()
	for _, path := range paths {
		for number, line := range readRecordedLines(t, path) {
			for _, shape := range leakShapes {
				if found := shape.FindString(line); found != "" {
					t.Errorf("%s:%d carries %q", path, number+1, found)
				}
			}
			if redacted := redactor.Redact(line); redacted != line {
				t.Errorf("%s:%d is changed by the harness's own redaction:\n%s\n%s", path, number+1, line, redacted)
			}
		}
	}
}

// tokenCount is the usage count a Codex session record keeps after each turn,
// with the usage-limit reading beside it.
type tokenCount struct {
	Timestamp string `json:"timestamp"`
	Payload   struct {
		Type string `json:"type"`
		Info struct {
			Total              tokenUsage `json:"total_token_usage"`
			Last               tokenUsage `json:"last_token_usage"`
			ModelContextWindow int64      `json:"model_context_window"`
		} `json:"info"`
		RateLimits *struct {
			LimitID string `json:"limit_id"`
			Primary *struct {
				UsedPercent   float64 `json:"used_percent"`
				WindowMinutes int64   `json:"window_minutes"`
				ResetsAt      int64   `json:"resets_at"`
			} `json:"primary"`
			Secondary json.RawMessage `json:"secondary"`
		} `json:"rate_limits"`
	} `json:"payload"`
}

type tokenUsage struct {
	InputTokens           int64 `json:"input_tokens"`
	CachedInputTokens     int64 `json:"cached_input_tokens"`
	CacheWriteInputTokens int64 `json:"cache_write_input_tokens"`
	OutputTokens          int64 `json:"output_tokens"`
	ReasoningOutputTokens int64 `json:"reasoning_output_tokens"`
}

func (u tokenUsage) less(o tokenUsage) tokenUsage {
	return tokenUsage{u.InputTokens - o.InputTokens, u.CachedInputTokens - o.CachedInputTokens,
		u.CacheWriteInputTokens - o.CacheWriteInputTokens, u.OutputTokens - o.OutputTokens, u.ReasoningOutputTokens - o.ReasoningOutputTokens}
}

func readTokenCounts(t *testing.T, path string) []tokenCount {
	t.Helper()
	var counts []tokenCount
	for _, line := range readRecordedLines(t, path) {
		var count tokenCount
		if err := json.Unmarshal([]byte(line), &count); err != nil {
			t.Fatal(err)
		}
		if count.Payload.Type == "token_count" {
			counts = append(counts, count)
		}
	}
	return counts
}

const resumedSession = "codex-cli-0.163.0-alpha.10.2/first-and-resumed-turns"

// Whether a resumed Codex turn reports its own usage or the session's running
// total, read two ways.
//
// From the provider: the harness ran one session of the technical-health
// program manager as a first turn and two resumed ones, each its own `codex
// exec` process. Codex's session record keeps both a running total and the
// turn's own amount after each turn, and the usage each process's stream ended
// with, as the harness's event log recorded it, is the running total.
//
// From the CLI against a stand-in model that reports the same usage for every
// response: the resumed turn's stream reports twice the first turn's.
//
// So a resumed turn's usage is a running session total, and the adapter's
// marking of every Codex reading as one (parser.go, reading) is what the
// provider does.
func TestAResumedCodexTurnReportsTheSessionsRunningTotal(t *testing.T) {
	t.Parallel()

	counts := readTokenCounts(t, filepath.Join("testdata", "sessions", resumedSession+".session.jsonl"))
	var streams []tokenUsage
	for _, line := range readRecordedLines(t, filepath.Join("testdata", "sessions", resumedSession+".events.jsonl")) {
		var event struct {
			Type    string `json:"type"`
			Payload struct {
				ProviderUsage *tokenUsage `json:"provider_usage"`
			} `json:"payload"`
		}
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatal(err)
		}
		if event.Type == string(execution.EventRunCompleted) {
			streams = append(streams, *event.Payload.ProviderUsage)
		}
	}
	if len(counts) != 3 || len(streams) != 3 {
		t.Fatalf("read %d usage counts and %d invocations, want a first turn and two resumed ones", len(counts), len(streams))
	}
	for turn := range counts {
		total, own := counts[turn].Payload.Info.Total, counts[turn].Payload.Info.Last
		if streams[turn] != total {
			t.Errorf("turn %d: the stream ended on %+v, not the session's running total %+v", turn+1, streams[turn], total)
		}
		if turn == 0 {
			if own != total {
				t.Errorf("the first turn's own usage %+v is not the session's total %+v", own, total)
			}
			continue
		}
		if streams[turn] == own {
			t.Errorf("turn %d: the stream ended on the turn's own usage %+v", turn+1, own)
		}
		if got := total.less(counts[turn-1].Payload.Info.Total); got != own {
			t.Errorf("turn %d: the total moved by %+v, but the turn's own usage is %+v", turn+1, got, own)
		}
	}

	// And the harness's spend log, which takes the difference from the last
	// reading for the session, recorded each turn's own amount, with the
	// overlaps taken out: fresh input is input less cached input, and output is
	// output less reasoning.
	var spent []map[string]int64
	for _, line := range readRecordedLines(t, filepath.Join("testdata", "sessions", resumedSession+".spend.jsonl")) {
		var spend struct {
			Counters map[string]int64 `json:"counters"`
		}
		if err := json.Unmarshal([]byte(line), &spend); err != nil {
			t.Fatal(err)
		}
		spent = append(spent, spend.Counters)
	}
	if len(spent) != len(counts) {
		t.Fatalf("%d spend lines for %d turns", len(spent), len(counts))
	}
	for turn, count := range counts {
		own := count.Payload.Info.Last
		want := map[string]int64{"fresh_input": own.InputTokens - own.CachedInputTokens, "cached_input": own.CachedInputTokens,
			"cache_write": own.CacheWriteInputTokens, "output": own.OutputTokens - own.ReasoningOutputTokens, "reasoning": own.ReasoningOutputTokens}
		if !reflect.DeepEqual(spent[turn], want) {
			t.Errorf("turn %d: spend counters = %v, want the turn's own %v", turn+1, spent[turn], want)
		}
	}

	// The same two turns through the adapter's parser: the resumed stream is
	// still read as a running total, so the shared code takes the difference.
	stand := "codex-cli-0.180.0-alpha.5.1"
	first := parseRecorded(t, readRecordedLines(t, filepath.Join("testdata", "streams", stand, "command-and-reply.jsonl"))).Result()
	resumed := parseRecorded(t, readRecordedLines(t, filepath.Join("testdata", "streams", stand, "resumed-command-and-reply.jsonl"))).Result()
	if first.UsageReading == nil || resumed.UsageReading == nil || !first.UsageReading.Running || !resumed.UsageReading.Running {
		t.Fatalf("readings = %+v, %+v; want running totals", first.UsageReading, resumed.UsageReading)
	}
	if first.SessionID != resumed.SessionID || first.SessionID == "" {
		t.Fatalf("sessions = %q, %q; want one session resumed", first.SessionID, resumed.SessionID)
	}
	if f, r := first.UsageReading.Counters.FreshInput.Tokens, resumed.UsageReading.Counters.FreshInput.Tokens; r != 2*f {
		t.Fatalf("fresh input = %d then %d; the stand-in reports the same each turn, so a running total doubles", f, r)
	}
}

// The weekly usage-limit reading Codex keeps in its session record beside each
// usage count: how much of the week's limit is used, the window's length, and
// when it resets. Showing it (the Codex weekly usage window) is built from this
// sample.
func TestTheSessionRecordKeepsTheWeeklyUsageLimitReading(t *testing.T) {
	t.Parallel()

	counts := readTokenCounts(t, filepath.Join("testdata", "sessions", resumedSession+".session.jsonl"))
	if len(counts) == 0 {
		t.Fatal("no usage counts in the sample")
	}
	for _, count := range counts {
		limits := count.Payload.RateLimits
		if limits == nil || limits.Primary == nil {
			t.Fatalf("a usage count at %s carries no usage-limit reading", count.Timestamp)
		}
		primary := limits.Primary
		if limits.LimitID != "codex" || primary.WindowMinutes != 7*24*60 {
			t.Errorf("limit %q over %d minutes, want codex's weekly window", limits.LimitID, primary.WindowMinutes)
		}
		if primary.UsedPercent != 11 {
			t.Errorf("used = %v%%, want 11%%", primary.UsedPercent)
		}
		// The reset is in Unix seconds: read that way it falls inside the week
		// after the reading; read as milliseconds it would be in 1970.
		observed, err := time.Parse(time.RFC3339, count.Timestamp)
		if err != nil {
			t.Fatal(err)
		}
		reset := time.Unix(primary.ResetsAt, 0)
		if !reset.After(observed) || reset.Sub(observed) > 7*24*time.Hour {
			t.Errorf("reset %s is not within the week after %s", reset, observed)
		}
		if string(limits.Secondary) != "null" {
			t.Errorf("secondary window = %s, want none", limits.Secondary)
		}
	}
}

// The spend sample the Codex spend investigation asked for: one work item a
// developer run worked on each provider, with every Codex turn's usage counts,
// context window, model and effort from Codex's session record, and both
// runs' lines from the harness's spend log.
func TestTheSpendSampleCoversBothProvidersTurnByTurn(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("testdata", "sessions", "codex-cli-0.159.2")
	counts := readTokenCounts(t, filepath.Join(dir, "spend-sample.session.jsonl"))
	if len(counts) < 2 {
		t.Fatalf("%d usage counts, want one for each turn", len(counts))
	}
	for index, count := range counts {
		if count.Payload.Info.ModelContextWindow == 0 {
			t.Errorf("usage count %d names no context window", index+1)
		}
		if index > 0 && count.Payload.Info.Total.less(counts[index-1].Payload.Info.Total) != count.Payload.Info.Last {
			// A count repeated with no request between keeps its total and
			// leaves the turn's own usage as it was; anything else is a gap.
			if count.Payload.Info.Total != counts[index-1].Payload.Info.Total {
				t.Errorf("usage count %d: the total moved by other than the request's own usage", index+1)
			}
		}
	}
	backends := map[string]int{}
	for _, line := range readRecordedLines(t, filepath.Join(dir, "spend-sample.spend.jsonl")) {
		var spend struct {
			Backend    string `json:"backend"`
			WorkItemID string `json:"work_item_id"`
		}
		if err := json.Unmarshal([]byte(line), &spend); err != nil {
			t.Fatal(err)
		}
		if spend.WorkItemID != "yoyodyne-ifd.437.25" {
			t.Errorf("spend line for %q, want the sampled work item", spend.WorkItemID)
		}
		backends[spend.Backend]++
	}
	if backends["codex"] == 0 || backends["claude-code"] == 0 {
		t.Fatalf("spend lines by provider = %v, want both", backends)
	}
}

// The recorded shell-command turn shows the shape of a Codex command item, and
// the adapter reads it as one command that ran.
func TestTheRecordedShellCommandIsReadAsACommandThatRan(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"command-and-reply.jsonl", "resumed-command-and-reply.jsonl"} {
		result := parseRecorded(t, readRecordedLines(t, filepath.Join("testdata", "streams", "codex-cli-0.180.0-alpha.5.1", name))).Result()
		if len(result.ToolCalls) != 1 {
			t.Fatalf("%s: tool calls = %+v, want the one command", name, result.ToolCalls)
		}
		call := result.ToolCalls[0]
		if call.Kind != backendapi.ToolKindShell || call.Outcome != backendapi.ToolExecuted || !call.InvocationID || call.ID != "item_0" {
			t.Errorf("%s: call = %+v, want item_0, a command that ran", name, call)
		}
		if result.FinalText != "done" {
			t.Errorf("%s: reply = %q", name, result.FinalText)
		}
	}
}
