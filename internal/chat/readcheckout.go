package chat

import (
	"context"
	"encoding/json"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// maxCheckoutReasonBytes bounds the reason a checkout could not be readied as
// the log records it; Git's own message can run long.
const maxCheckoutReasonBytes = 2048

// The architect reads the code in one clean checkout of the target branch,
// kept by the harness and moved forward only between her messages
// (docs/decisions/architect-reads-a-clean-checkout.md). A message holds the
// checkout from before its first round until it ends, so every round of it
// reads one commit, and that commit is recorded in the conversation's log as
// the message begins. How the checkout is made, moved and repaired is the
// worktree manager's (internal/gitworktree/readcheckout.go).

// ReadCheckout is the checkout one message reads, as the reply and the log
// record it.
type ReadCheckout struct {
	Path   string `json:"path"`
	Branch string `json:"branch,omitempty"`
	// Commit is where the checkout stood for the whole message.
	Commit string `json:"commit"`
	// Previous is the commit it was moved from before the message, and empty
	// where it was not moved.
	Previous string `json:"previous,omitempty"`
	// Repaired says why it was rebuilt before the message, and is empty where it
	// was found clean.
	Repaired string `json:"repaired,omitempty"`
	// Shared is true where another message was reading it already, so it was
	// read where it stood rather than moved.
	Shared bool `json:"shared,omitempty"`
	// Reads are the paths read and searches made in it during the message, in
	// the order the provider reported them, each as the provider's stream
	// named it (backend.ReadTargetKey).
	Reads []string `json:"reads,omitempty"`
}

// ReadCheckouts readies the checkout for one message and holds it until the
// returned release is called.
type ReadCheckouts interface {
	Prepare(ctx context.Context) (ReadCheckout, func(), error)
}

// holdReadCheckout readies and holds the conversation's checkout for one
// message and records which commit it stands at. A checkout that could not be
// readied is recorded as such and the message goes on without one: nothing a
// message does yet depends on it, and a turn refused for it would cost the
// operator an answer over a file-system fault. What fails the message is a log
// that would not take the record.
func (s *Session) holdReadCheckout(ctx context.Context) (*ReadCheckout, func(), error) {
	if s.options.ReadCheckouts == nil {
		return nil, func() {}, nil
	}
	checkout, release, err := s.options.ReadCheckouts.Prepare(ctx)
	if err != nil {
		if recordErr := s.emit(execution.EventCheckoutUnavailable, map[string]any{"reason": oneline.Fold(err.Error(), maxCheckoutReasonBytes)}); recordErr != nil {
			return nil, func() {}, recordErr
		}
		return nil, func() {}, nil
	}
	if release == nil {
		release = func() {}
	}
	if err := s.emit(execution.EventCheckoutHeld, checkout); err != nil {
		release()
		return nil, func() {}, err
	}
	return &checkout, release, nil
}

// A turn holding the checkout runs in it, and the provider adapter gives it the
// reviewer's reading tools confined to it (backend.ReadsCheckout). A turn
// holding none runs in the repository with no tools, as every management turn
// did before.

// readCheckoutPath is the checkout the message in flight reads, and empty
// where it holds none.
func (s *Session) readCheckoutPath() string {
	if s.readCheckout == nil {
		return ""
	}
	return s.readCheckout.Path
}

// turnDirectory is the directory the turn in flight runs in.
func (s *Session) turnDirectory() string {
	if path := s.readCheckoutPath(); path != "" {
		return path
	}
	return s.options.Repository
}

// sessionMovedDirectory reports a provider session opened in a directory
// other than the one this turn runs in: in the repository where this turn runs
// in the checkout, or the other way round. Claude Code keeps a session under the
// directory it ran in and cannot resume it from another, so such a session is
// not offered: the turn is rebuilt from the conversation's record instead,
// exactly as one with no session is, and the session it starts is the one
// resumed from then on. A conversation moves this way once when its checkout
// is first held, and again only on a message whose checkout could not be
// readied.
func (s *Session) sessionMovedDirectory() bool {
	return s.state.ProviderSessionID != "" && s.state.ProviderSessionCheckout != s.readCheckoutPath()
}

// toolReads are the reads one turn made with its tools, one per call
// however often the provider reported it.
type toolReads struct {
	seen    map[string]bool
	targets []string
}

func (r *toolReads) add(id, target string) {
	if target == "" {
		return
	}
	if id != "" {
		if r.seen[id] {
			return
		}
		if r.seen == nil {
			r.seen = map[string]bool{}
		}
		r.seen[id] = true
	}
	r.targets = append(r.targets, target)
}

// observeToolUse follows the tool calls a turn's stream reports: what each
// read, where the adapter named it, and how much each result returned. A call
// made inside another, such as a sub-agent's, returned its result to that call
// rather than to the session, so only the session's own are counted.
func (s *Session) observeToolUse(event execution.Event) {
	if event.Type != execution.EventCommandStarted && event.Type != execution.EventCommandCompleted {
		return
	}
	var call struct {
		ID           string `json:"tool_use_id"`
		Parent       string `json:"parent_tool_use_id"`
		Read         string `json:"read"`
		ContentBytes int    `json:"content_bytes"`
	}
	if json.Unmarshal(event.Payload, &call) != nil {
		return
	}
	s.turnReads.add(call.ID, call.Read)
	if event.Type == execution.EventCommandCompleted && call.Parent == "" && call.ContentBytes > 0 {
		s.turnToolBytes += call.ContentBytes
	}
}

// recordCheckoutReads records what the turn read in the checkout the message
// holds, at the commit it stands at, and adds the reads to the reply. A turn
// that read nothing records nothing: the commit is already on the log.
func (s *Session) recordCheckoutReads(reply *Reply) error {
	if s.readCheckout == nil || (len(s.turnReads.targets) == 0 && s.turnToolBytes == 0) {
		return nil
	}
	s.readCheckout.Reads = append(s.readCheckout.Reads, s.turnReads.targets...)
	if reply != nil && reply.Checkout != s.readCheckout {
		reply.Checkout = s.readCheckout
	}
	return s.emit(execution.EventCheckoutRead, map[string]any{
		"path":              s.readCheckout.Path,
		"commit":            s.readCheckout.Commit,
		"reads":             s.turnReads.targets,
		"tool_result_bytes": s.turnToolBytes,
	})
}
