package codex

import (
	"encoding/json"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// A line Codex wrote that this adapter cannot read is kept with its place in
// the stream, and one after an event is marked with the reason.
func TestAnUnreadableCodexLineIsKeptWithItsPosition(t *testing.T) {
	t.Parallel()

	_, events := runStream(t, domain.RoleDeveloper, lines(
		"a banner before any event",
		`{"type":"thread.started","thread_id":"session-1"}`,
		"{not json",
		`{"type":"turn.completed"}`,
	))
	type kept struct {
		Anomaly string `json:"anomaly"`
		Line    int    `json:"line"`
		Error   string `json:"error"`
		Text    string `json:"text"`
	}
	var found []kept
	for _, event := range events {
		var payload kept
		if event.Type != execution.EventProcessOutput || json.Unmarshal(event.Payload, &payload) != nil || payload.Line == 0 {
			continue
		}
		found = append(found, payload)
	}
	if len(found) != 2 {
		t.Fatalf("kept %d unreadable lines, want 2: %+v", len(found), found)
	}
	if banner := found[0]; banner.Line != 1 || banner.Anomaly != "" || banner.Text != "a banner before any event" {
		t.Fatalf("banner = %+v, want line 1 kept as plain output", banner)
	}
	if broken := found[1]; broken.Line != 3 || broken.Anomaly != execution.UndecodableLineAnomaly || broken.Error == "" || broken.Text != "{not json" {
		t.Fatalf("broken line = %+v, want line 3 kept as an undecodable line with its reason", broken)
	}
}
