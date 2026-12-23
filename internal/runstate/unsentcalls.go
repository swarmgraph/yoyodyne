package runstate

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// UnsentBlockCall is one block a conversation's role sent as a call to a tool
// named after it, which the harness applied nothing from and the role has not
// yet written as text. It is kept on the conversation's record, the only owner
// of it, so a later process and a recurring pass in a session of its own are
// both shown it (docs/designs/block-sent-as-a-tool-call.md, rules 3 to 7).
type UnsentBlockCall struct {
	// ID names the kept call to the role, as unsent-<turn>.<n>, which is what a
	// drop-unsent action names.
	ID string `json:"id"`
	// Tool is the name the role called, and Block the block it belongs to.
	Tool  string `json:"tool"`
	Block string `json:"block"`
	// ToolUseID is the provider's identifier of the call, where it gave one.
	ToolUseID string `json:"tool_use_id,omitempty"`
	// Content is what the call carried, redacted and at most
	// MaxUnsentBlockCallBytes.
	Content string `json:"content"`
	// Turn is the turn of the conversation the call was made in, and At when it
	// was kept.
	Turn int       `json:"turn"`
	At   time.Time `json:"at"`
}

// MaxUnsentBlockCalls bounds the kept calls one conversation carries; a further
// one replaces the oldest, which is then lost and reported as such.
const MaxUnsentBlockCalls = 4

// MaxUnsentBlockCallBytes bounds one kept call's content. It is the bound the
// provider adapter already cuts a block call's content at
// (backend.MaxBlockCallContentBytes); this package sits below that one, so it
// is stated here and a test holds the two equal.
const MaxUnsentBlockCallBytes = 64 << 10

func validateUnsentBlockCalls(calls []UnsentBlockCall) []error {
	var problems []error
	if len(calls) > MaxUnsentBlockCalls {
		problems = append(problems, fmt.Errorf("%d unsent block calls are kept, limit is %d", len(calls), MaxUnsentBlockCalls))
	}
	seen := map[string]bool{}
	for _, call := range calls {
		switch {
		case strings.TrimSpace(call.ID) == "":
			problems = append(problems, errors.New("an unsent block call needs its identifier"))
		case seen[call.ID]:
			problems = append(problems, fmt.Errorf("unsent block call %s is kept twice", call.ID))
		}
		seen[call.ID] = true
		if strings.TrimSpace(call.Block) == "" {
			problems = append(problems, fmt.Errorf("unsent block call %s names no block", call.ID))
		}
		if len(call.Content) > MaxUnsentBlockCallBytes {
			problems = append(problems, fmt.Errorf("unsent block call %s carries %d bytes, limit is %d", call.ID, len(call.Content), MaxUnsentBlockCallBytes))
		}
	}
	return problems
}
