package claudecode

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/usage"
)

// messageUsage adds up the usage Claude Code reports on each assistant message
// of the session's own, for an invocation that never reaches its terminal.
//
// The terminal is where Claude Code prices an invocation and reports its usage
// whole, and when it arrives nothing here is read. When it does not -- the
// process was stopped, or the terminal line could not be decoded -- the usage
// each model response already reported is still what the provider will bill,
// and recording the call as having used nothing would hide it. So the reading
// is handed over as partial (backend.RunResult.UsagePartial), and the meter
// prices it from the counters the way it prices any call the provider gave no
// cost for.
//
// One model response arrives as several assistant events, one per content
// block, each carrying the same message id and that response's usage so far,
// so the last usage seen for an id is the one counted. A sub-agent's messages
// are left out, because they may run on another model and the line is priced
// at the session's own; leaving them out is said on the reading.
type messageUsage struct {
	order           []string
	byMessage       map[string]json.RawMessage
	unnamed         int
	subagentSkipped bool
}

// observe records one assistant message's usage.
func (m *messageUsage) observe(id string, parent string, raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	if parent != "" {
		m.subagentSkipped = true
		return
	}
	if m.byMessage == nil {
		m.byMessage = make(map[string]json.RawMessage)
	}
	key := strings.TrimSpace(id)
	if key == "" {
		// A message with no id cannot be told from the next one, so each is
		// counted once on its own.
		m.unnamed++
		key = "\x00unnamed-" + strconv.Itoa(m.unnamed)
	}
	if _, seen := m.byMessage[key]; !seen {
		m.order = append(m.order, key)
	}
	m.byMessage[key] = append(json.RawMessage(nil), raw...)
}

// reported says some assistant message carried usage.
func (m *messageUsage) reported() bool { return len(m.order) > 0 }

// reading is the sum of every message's usage, or nil where none was reported.
func (m *messageUsage) reading(session string) *usage.Reading {
	if !m.reported() {
		return nil
	}
	var total usage.Counters
	tier := ""
	for _, key := range m.order {
		one := claudeReading(session, m.byMessage[key])
		if one == nil {
			continue
		}
		total = total.Plus(one.Counters)
		if one.Tier != "" {
			tier = one.Tier
		}
	}
	if !total.Any() {
		return nil
	}
	reading := &usage.Reading{Session: session, Tier: tier, Counters: total}
	if m.subagentSkipped {
		reading.Adjustments = append(reading.Adjustments, "the session's sub-agents also reported usage, which is not counted here because no final result priced it")
	}
	return reading
}
