package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backend"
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

// A turn holding the checkout names it to the provider adapter, which runs the
// turn there with the reviewer's reading tools confined to it, where its sandbox
// can confine them (backend.ReadsCheckout). A turn holding none runs in the
// repository with no tools, as every management turn did before.

// renderReadCheckout is the section of a message's prompt that tells the
// architect about the checkout the message holds: that it exists, the commit
// it stands at, what she may do in it, and that the repository read block
// remains the way to put exact evidence on the record. It is written for every
// message that holds the checkout, because the commit can move between
// messages, and is empty for a message that holds none. What she may do follows
// the adapter the conversation is configured on (backend.GivesCheckoutReads),
// so a turn is never offered tools it will not hold; the tools themselves are
// described by the adapter, beside the sandbox that confines them.
func (s *Session) renderReadCheckout() string {
	checkout := s.readCheckout
	if checkout == nil {
		return ""
	}
	var section strings.Builder
	section.WriteString("# Your checkout of the code\n\n")
	branch := "the target branch"
	if checkout.Branch != "" {
		branch = checkout.Branch
	}
	fmt.Fprintf(&section, "This message holds a clean checkout of %s at commit %s, kept by the harness at %s. It holds only what Git tracks at that commit, and it does not move until this message is answered.\n\n", branch, checkout.Commit, checkout.Path)
	if backend.GivesCheckoutReads(s.options.Backend) {
		section.WriteString("In it you may read files, search file names and contents, and run the Git commands that only read, such as git log, git show and git diff. Nothing in it can be changed, no command reaches the network, and nothing outside it can be read. Each path you read and each search you make is recorded with the commit, so when advice rests on what you read this way, name the commit.\n\n")
	} else {
		section.WriteString("This turn is given no tools to read it, because the provider serving it cannot keep reads inside the checkout. Read the code with the repository read block instead.\n\n")
	}
	section.WriteString("The repository read block, described under \"Reading the repository\" in your instructions, remains the way to cite exact evidence at a recorded commit: it puts a file's exact content on the record with the commit it was read at, which can be newer than this checkout's. Use it where a ruling rests on exact wording.\n\n")
	return section.String()
}

// readCheckoutPath is the checkout the message in flight reads, and empty
// where it holds none.
func (s *Session) readCheckoutPath() string {
	if s.readCheckout == nil {
		return ""
	}
	return s.readCheckout.Path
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
