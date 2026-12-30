package backend

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Tool calls are what an invocation's stream showed the agent actually doing,
// in one shape whichever provider ran it, so the harness can compare them with
// the tool access the invocation was launched under (internal/tooluse). The
// adapter that reads the stream is the only thing that can say what a call was,
// and the policy it launched the session under is the adapter's own decision,
// so both are on the result rather than worked out by anybody reading it later.
//
// What is recorded is evidence and nothing else. A call is recorded because the
// stream carried it, never because the reply said one was made, and a stream the
// adapter could not fully read says so in Gaps rather than reading as a session
// that used no tools.

// ToolKind is what a call does, in the harness's words rather than the
// provider's tool name.
type ToolKind string

const (
	// ToolKindRead reads files or searches them and changes nothing.
	ToolKindRead ToolKind = "read"
	// ToolKindShell runs a command. What the command could do is bounded by the
	// sandbox the session runs in, not by the call.
	ToolKindShell ToolKind = "shell"
	// ToolKindWrite edits, writes, or patches files.
	ToolKindWrite ToolKind = "write"
	// ToolKindWeb reaches the network: a fetch or a search.
	ToolKindWeb ToolKind = "web"
	// ToolKindExternal is a tool served from outside the provider, such as an
	// MCP server or a connector.
	ToolKindExternal ToolKind = "external"
	// ToolKindAgent hands work to another agent.
	ToolKindAgent ToolKind = "agent"
	// ToolKindSession is bookkeeping inside the session, such as a list of tasks,
	// that touches nothing outside it.
	ToolKindSession ToolKind = "session"
	// ToolKindOutside starts or reaches work outside the invocation: a
	// scheduled job, a remote trigger, a notification, another worktree. No
	// role's tool access permits it.
	ToolKindOutside ToolKind = "outside"
	// ToolKindBlock is not a tool at all: it is a call to a tool named after one
	// of the harness's own blocks, or after a grant its catalog asks for in one
	// (BlockName), which a role writes as text in its reply. No role's tool access permits it, because no such tool exists;
	// a caller that can resume the session hands the call back to the role to
	// resend as a block.
	ToolKindBlock ToolKind = "block"
	// ToolKindUnknown is a tool the harness has no description of.
	ToolKindUnknown ToolKind = "unknown"
)

// ToolOutcome is what the stream showed became of a call.
type ToolOutcome string

const (
	// ToolAttempted is a call the stream showed starting and never showed
	// finishing, so nothing says whether it ran.
	ToolAttempted ToolOutcome = "attempted"
	// ToolDenied is a call the provider refused to run.
	ToolDenied ToolOutcome = "denied"
	// ToolExecuted is a call that ran.
	ToolExecuted ToolOutcome = "executed"
	// ToolFailed is a call that ran and reported a failure that was not a
	// refusal, such as a command exiting non-zero.
	ToolFailed ToolOutcome = "failed"
)

// ToolCall is one call the stream showed.
type ToolCall struct {
	// ID is the provider's identifier for the call, redacted, and empty where
	// the provider gave none.
	ID string
	// Tool is the provider's name for the tool, redacted. Arguments are never
	// kept: what a call was handed can carry anything the agent read. The one
	// exception is Content.
	Tool string
	Kind ToolKind
	// Parent is the call this one was made inside, such as the sub-agent call a
	// sub-agent's own calls belong to, and empty for a call the session made
	// itself.
	Parent  string
	Outcome ToolOutcome
	// InvocationID says the provider's identifier names the call only within
	// this invocation, as Codex numbers its items afresh in every process, so a
	// resumed session's calls are not the same calls as the last turn's.
	InvocationID bool
	// Content is what a call of kind ToolKindBlock was handed, redacted and cut
	// to MaxBlockCallContentBytes, and empty for every other call. It is kept
	// because it is the role's own reply sent down the wrong channel: the same
	// words the block would have carried, which the reply's text keeps anyway,
	// and the only copy from which the role can resend them.
	Content string
}

// MaxBlockCallContentBytes bounds the content kept from one call to a tool
// named after a block. A document block can be long, so the bound is generous;
// a call cut by it is handed back saying so.
const MaxBlockCallContentBytes = 64 << 10

// blockNamePrefix opens the language tag of every fenced block the harness
// reads from a reply (yoyodyne-artifact, yoyodyne-tracker, yoyodyne-report and
// the rest). No tool any provider ships is named with it, so a tool name that
// opens with it is a block the role mistook for a tool, whichever block it is
// and including any added later.
const blockNamePrefix = "yoyodyne-"

// BlockName says whether a tool name is one of the harness's block names, or
// the name of a tool the harness's catalog lists (GrantBlocks), and gives the
// block's name as the fence is written. A provider that sanitizes tool names
// may turn the hyphens into underscores, so those are read as hyphens.
func BlockName(tool string) (string, bool) {
	name := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(tool)), "_", "-")
	if strings.HasPrefix(name, blockNamePrefix) && len(name) > len(blockNamePrefix) {
		return name, true
	}
	if block, known := grantBlocks[grantKey(tool)]; known {
		return block, true
	}
	return "", false
}

// NamesGrant says whether a tool name is a catalog tool's name rather than a
// block's own, so what is said about the call can name both.
func NamesGrant(tool string) bool {
	_, known := grantBlocks[grantKey(tool)]
	return known
}

// GrantBlocks is the block each tool in the harness's catalog
// (internal/toolcatalog) is asked for in. A role's instructions list each tool
// by its name, such as artifact.design.mutate, and a role that reads that name
// as something to call sends its block as a tool call named after it, so such
// a call is read exactly as one named after the block. A test in
// internal/toolcatalog holds every catalog entry's name and block to this
// table, so the two cannot drift.
var GrantBlocks = map[string]string{
	"work-item.read":               "yoyodyne-tracker",
	"work-item.mutate":             "yoyodyne-tracker",
	"work-item.repair-state":       "yoyodyne-tracker",
	"work-item.admit":              "yoyodyne-tracker",
	"work-item.attribute":          "yoyodyne-tracker",
	"work-item.update":             "yoyodyne-tracker",
	"work-item.label":              "yoyodyne-tracker",
	"work-item.reprioritize":       "yoyodyne-tracker",
	"work-item.park":               "yoyodyne-tracker",
	"work-item.unpark":             "yoyodyne-tracker",
	"work-item.link":               "yoyodyne-tracker",
	"work-item.unlink":             "yoyodyne-tracker",
	"work-item.reparent":           "yoyodyne-tracker",
	"work-item.agreement-note":     "yoyodyne-tracker",
	"work-item.finished-note":      "yoyodyne-tracker",
	"outside.observe":              "yoyodyne-tracker",
	"backlog.admit":                "yoyodyne-tracker",
	"backlog.order":                "yoyodyne-tracker",
	"work.decompose":               "yoyodyne-tracker",
	"work.triage":                  "yoyodyne-tracker",
	"amendment.decide":             "yoyodyne-tracker",
	"report.handle-addressed":      "yoyodyne-tracker",
	"repository.read":              "yoyodyne-repository",
	"repository.list":              "yoyodyne-repository",
	"repository.search":            "yoyodyne-repository",
	"repository.ask":               "yoyodyne-reading-helper",
	"forge.read":                   "yoyodyne-forge",
	"research.commission":          "yoyodyne-research",
	"report.file":                  "yoyodyne-report",
	"amendment.propose":            "yoyodyne-amendment",
	"exchange.ask":                 "yoyodyne-ask",
	"proposal.raise":               "yoyodyne-proposal",
	"concern.raise":                "yoyodyne-concern",
	"evaluation.record":            "yoyodyne-evaluation",
	"agent-context.mutate":         "yoyodyne-memory",
	"lane-report.write":            "yoyodyne-lane-report",
	"stop-cause.record":            "yoyodyne-stop-causes",
	"readmodel.read":               "yoyodyne-readmodel",
	"pass.request":                 "yoyodyne-pass-request",
	"run.record-landed-defect":     "yoyodyne-landed-defect",
	"configuration.write-role-key": "yoyodyne-config-write",
	"service.request-restart":      "yoyodyne-restart",
	"mcp.read":                     "yoyodyne-mcp",
	"mcp.act":                      "yoyodyne-mcp",
	"artifact.product.mutate":      "yoyodyne-artifact",
	"artifact.design.mutate":       "yoyodyne-artifact",
	"log.read":                     "yoyodyne-log",
	"run.inspect":                  "yoyodyne-run",
	"run.verify":                   "yoyodyne-run",
	"run.recover":                  "yoyodyne-recover",
	"health.observe":               "yoyodyne-health",
	"health.follow":                "yoyodyne-health",
}

// grantBlocks is GrantBlocks keyed as grantKey reads a tool name.
var grantBlocks = func() map[string]string {
	keyed := make(map[string]string, len(GrantBlocks))
	for grant, block := range GrantBlocks {
		keyed[grantKey(grant)] = block
	}
	return keyed
}()

// grantKey is a tool name as it is compared with a catalog tool's name: in
// lower case, with dots, underscores and hyphens all read as one, because a
// provider that does not allow dots in a tool name changes them to either.
func grantKey(tool string) string {
	return strings.Map(func(r rune) rune {
		if r == '_' || r == '-' {
			return '.'
		}
		return r
	}, strings.ToLower(strings.TrimSpace(tool)))
}

// BlockCallContent is what to keep from the input a block-named call was
// handed. A JSON object whose one field is a string is that string, which is
// how a role that meant to write a block's body usually passes it; anything
// else is the input as it came. redact is applied before the bound.
func BlockCallContent(input []byte, redact func(string) string) string {
	content := strings.TrimSpace(string(input))
	var fields map[string]any
	if json.Unmarshal(input, &fields) == nil && len(fields) == 1 {
		for _, value := range fields {
			if text, ok := value.(string); ok {
				content = text
			}
		}
	}
	if redact != nil {
		content = redact(content)
	}
	if len(content) > MaxBlockCallContentBytes {
		// The cut keeps the content's lines, which a document block needs, so
		// it steps back to a rune start itself rather than folding through
		// oneline.Bound.
		end := MaxBlockCallContentBytes
		for end > 0 && !utf8.RuneStart(content[end]) {
			end--
		}
		content = content[:end]
	}
	return content
}

// BlockCalls is every call in calls to a tool named after one of the
// harness's blocks that the session made itself, in order. A sub-agent's call
// is left out: a sub-agent's reply is not the role's.
func BlockCalls(calls []ToolCall) []ToolCall {
	var blocks []ToolCall
	for _, call := range calls {
		if call.Kind == ToolKindBlock && call.Parent == "" {
			blocks = append(blocks, call)
		}
	}
	return blocks
}

// CarriesBlock says whether a reply carries a fenced block of the named kind:
// a line that opens with the fence and the block's name and nothing after it
// but space.
func CarriesBlock(reply, block string) bool {
	opening := "```" + block
	for _, line := range strings.Split(reply, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, opening) && strings.TrimSpace(line[len(opening):]) == "" {
			return true
		}
	}
	return false
}

// HandBackPrompt is what a role is told about the block-named calls it made
// in its last reply: that each is a block to write as text, what the call
// carried, and that nothing of it was applied. what is the rest of the
// instruction, which differs by role: what the role is to write again.
func HandBackPrompt(calls []ToolCall, what string) string {
	var b strings.Builder
	b.WriteString("# A block was sent as a tool call\n\n")
	b.WriteString("In your last reply you called a tool named after one of the harness's blocks, or after a grant your instructions list beside one. There is no such tool: a block is text you write in your reply, in a fenced code block whose language tag is the block's name. The harness applied nothing from the call, so whatever it carried has not been done.\n\n")
	for _, call := range calls {
		block, _ := BlockName(call.Tool)
		fmt.Fprintf(&b, "You called %q.", call.Tool)
		if NamesGrant(call.Tool) {
			fmt.Fprintf(&b, " That is the name of a grant, which you use by writing the %s block.", block)
		}
		fmt.Fprintf(&b, " Write it as a fenced block opening with ```%s on its own line. What the call carried", block)
		if len(call.Content) >= MaxBlockCallContentBytes {
			fmt.Fprintf(&b, ", cut at %d bytes,", MaxBlockCallContentBytes)
		}
		b.WriteString(" is between the lines below:\n\n-----\n")
		b.WriteString(call.Content)
		b.WriteString("\n-----\n\n")
	}
	b.WriteString(strings.TrimSpace(what))
	b.WriteString("\n")
	return b.String()
}

// BlockCallOutcome is what became of one call to a tool named after a block:
// whether the harness handed it back to the role in the same turn, and whether
// the role then sent the block as text. Resent without HandedBack is a reply
// that carried the block as text beside the call, so nothing was handed back.
// Why is said where it could not be handed back. Kept names the identifier a
// call that was not resent is kept under on its conversation's record, to be
// shown at every later turn until written or dropped; it is empty where
// nothing keeps it, such as in a review, or where keeping it failed.
type BlockCallOutcome struct {
	Call       ToolCall
	HandedBack bool
	Resent     bool
	Why        string
	Kept       string
}

// BlockCallsRecord is what an event log keeps of block-named calls: which
// tool, which block, and how much each carried, never the content itself.
func BlockCallsRecord(calls []ToolCall) []map[string]any {
	record := make([]map[string]any, 0, len(calls))
	for _, call := range calls {
		block, _ := BlockName(call.Tool)
		record = append(record, map[string]any{"tool_use_id": call.ID, "tool": call.Tool, "block": block, "content_bytes": len(call.Content)})
	}
	return record
}

// BlockCallOutcomesRecord is what an event log keeps of what became of
// block-named calls: each call, whether it was handed back and resent, and why
// one could not be handed back.
func BlockCallOutcomesRecord(outcomes []BlockCallOutcome) []map[string]any {
	record := make([]map[string]any, 0, len(outcomes))
	for _, outcome := range outcomes {
		block, _ := BlockName(outcome.Call.Tool)
		entry := map[string]any{"tool_use_id": outcome.Call.ID, "tool": outcome.Call.Tool, "block": block, "handed_back": outcome.HandedBack, "resent": outcome.Resent}
		if outcome.Why != "" {
			entry["why"] = outcome.Why
		}
		if outcome.Kept != "" {
			entry["kept"] = outcome.Kept
		}
		record = append(record, entry)
	}
	return record
}

// ToolPolicy is the tool access an adapter launched a session under, as the
// harness compares calls against it.
type ToolPolicy string

const (
	// ToolPolicyNone is a session given no tools at all.
	ToolPolicyNone ToolPolicy = "no-tools"
	// ToolPolicyInspection is a session that may read and run commands under a
	// read-only sandbox, and nothing else.
	ToolPolicyInspection ToolPolicy = "read-only-inspection"
	// ToolPolicyDeveloper is a session whose work is editing its worktree.
	ToolPolicyDeveloper ToolPolicy = "developer-tools"
)

// Permits reports whether a call of the kind is consistent with the policy.
// agents says whether the invocation was given sub-agents, which only a
// developer can be.
func (p ToolPolicy) Permits(kind ToolKind, agents bool) bool {
	switch p {
	case ToolPolicyInspection:
		return kind == ToolKindRead || kind == ToolKindShell || kind == ToolKindSession
	case ToolPolicyDeveloper:
		switch kind {
		case ToolKindRead, ToolKindShell, ToolKindWrite, ToolKindSession:
			return true
		case ToolKindAgent:
			return agents
		}
		return false
	default:
		return false
	}
}

// Describe says the policy in words a person reads.
func (p ToolPolicy) Describe() string {
	switch p {
	case ToolPolicyNone:
		return "no tools"
	case ToolPolicyInspection:
		return "read-only inspection"
	case ToolPolicyDeveloper:
		return "the developer's tools"
	}
	return "an unrecorded tool policy"
}

// ToolVisibility is what an adapter says about how much of the session's tool
// use it could see.
type ToolVisibility struct {
	// Read says the adapter read the stream for tool calls at all. A result
	// without it is from an adapter that does not, and nothing on it is evidence
	// that no tool was used.
	Read bool
	// Policy is the tool access the adapter launched the session under.
	Policy ToolPolicy
	// Subagents says the session was given sub-agents.
	Subagents bool
	// Gaps say, in words a person reads, what the stream carried that the
	// adapter could not read as a tool call, each once.
	Gaps []string
	// Offered is every tool the provider said the session started with, MCP
	// servers' tools included, as Claude Code's init event lists them, and
	// OfferedListed says the provider gave that list at all. A provider that
	// lists nothing leaves both empty, and nothing is concluded from it.
	Offered       []string
	OfferedListed bool
}

// NeverOffered says the provider listed the tools the session started with and
// tool is not one of them, so whatever the session asked for by that name was
// not served by anything the session held.
func (v ToolVisibility) NeverOffered(tool string) bool {
	return v.OfferedListed && !slices.Contains(v.Offered, tool)
}

// ToolCallLog collects one invocation's calls as a stream reports them. A
// provider can report a call more than once -- a start and a completion, a
// replayed event -- so a call is one entry per identifier, and what is learned
// later only moves its outcome forward.
type ToolCallLog struct {
	calls []ToolCall
	index map[string]int
	gaps  []string
}

// Start records a call the stream showed starting. A start for a call already
// recorded changes nothing.
func (l *ToolCallLog) Start(id, tool string, kind ToolKind, parent string) {
	if kind == "" {
		kind = ClassifyTool(tool)
	}
	if id != "" {
		if _, seen := l.index[id]; seen {
			return
		}
		if l.index == nil {
			l.index = map[string]int{}
		}
		l.index[id] = len(l.calls)
	}
	l.calls = append(l.calls, ToolCall{ID: id, Tool: tool, Kind: kind, Parent: parent, Outcome: ToolAttempted})
}

// StartInInvocation records a call whose identifier is unique only within
// this invocation (ToolCall.InvocationID).
func (l *ToolCallLog) StartInInvocation(id, tool string, kind ToolKind) {
	_, seen := l.index[id]
	l.Start(id, tool, kind, "")
	if !seen {
		l.calls[len(l.calls)-1].InvocationID = true
	}
}

// Finish records what became of a call. A denial is never overwritten: a
// provider that says a call was refused and later reports its result has still
// refused it. A finish for a call whose start the stream never showed is a gap
// rather than a guess at what the call was.
func (l *ToolCallLog) Finish(id string, outcome ToolOutcome) {
	at, seen := l.index[id]
	if !seen {
		l.Gap("a tool result arrived for a call whose start the stream did not show, so which tool ran is not known")
		return
	}
	if l.calls[at].Outcome == ToolDenied {
		return
	}
	l.calls[at].Outcome = outcome
}

// Deny records a call the provider says it refused, whether or not its start
// was seen.
func (l *ToolCallLog) Deny(id, tool string) {
	if _, seen := l.index[id]; !seen || id == "" {
		l.Start(id, tool, "", "")
	}
	if at, seen := l.index[id]; seen {
		l.calls[at].Outcome = ToolDenied
		return
	}
	l.calls[len(l.calls)-1].Outcome = ToolDenied
}

// Content keeps what a call of kind ToolKindBlock was handed
// (ToolCall.Content). Any other call keeps nothing.
func (l *ToolCallLog) Content(id string, content string) {
	at, seen := l.index[id]
	if !seen || l.calls[at].Kind != ToolKindBlock {
		return
	}
	l.calls[at].Content = content
}

// Gap records something the stream carried that could not be read as a tool
// call, once however often it arrives.
func (l *ToolCallLog) Gap(limitation string) {
	for _, known := range l.gaps {
		if known == limitation {
			return
		}
	}
	l.gaps = append(l.gaps, limitation)
}

// Calls is every call recorded, in the order each first appeared.
func (l *ToolCallLog) Calls() []ToolCall {
	return append([]ToolCall(nil), l.calls...)
}

// Gaps is every limitation recorded, in the order each first appeared.
func (l *ToolCallLog) Gaps() []string {
	return append([]string(nil), l.gaps...)
}

// ClassifyTool says what a tool does from the name a provider gives it, for
// the providers the harness ships adapters for. A name nobody described is
// unknown rather than guessed at.
func ClassifyTool(name string) ToolKind {
	trimmed := strings.TrimSpace(name)
	if strings.HasPrefix(trimmed, "mcp__") {
		return ToolKindExternal
	}
	if _, block := BlockName(trimmed); block {
		return ToolKindBlock
	}
	if kind, known := toolKinds[strings.ToLower(trimmed)]; known {
		return kind
	}
	return ToolKindUnknown
}

// toolKinds are the tool names Claude Code and Codex use, lower-cased.
var toolKinds = map[string]ToolKind{
	"read":             ToolKindRead,
	"glob":             ToolKindRead,
	"grep":             ToolKindRead,
	"ls":               ToolKindRead,
	"notebookread":     ToolKindRead,
	"view_image":       ToolKindRead,
	"skill":            ToolKindRead,
	"bash":             ToolKindShell,
	"shell":            ToolKindShell,
	"local_shell":      ToolKindShell,
	"exec_command":     ToolKindShell,
	"taskoutput":       ToolKindShell,
	"taskstop":         ToolKindShell,
	"monitor":          ToolKindShell,
	"edit":             ToolKindWrite,
	"multiedit":        ToolKindWrite,
	"write":            ToolKindWrite,
	"notebookedit":     ToolKindWrite,
	"apply_patch":      ToolKindWrite,
	"webfetch":         ToolKindWeb,
	"websearch":        ToolKindWeb,
	"web_search":       ToolKindWeb,
	"web_fetch":        ToolKindWeb,
	"task":             ToolKindAgent,
	"agent":            ToolKindAgent,
	"sendmessage":      ToolKindAgent,
	"listagents":       ToolKindAgent,
	"todowrite":        ToolKindSession,
	"todoread":         ToolKindSession,
	"taskcreate":       ToolKindSession,
	"taskget":          ToolKindSession,
	"tasklist":         ToolKindSession,
	"taskupdate":       ToolKindSession,
	"update_plan":      ToolKindSession,
	"exitplanmode":     ToolKindSession,
	"enterplanmode":    ToolKindSession,
	"toolsearch":       ToolKindSession,
	"reportfindings":   ToolKindSession,
	"askuserquestion":  ToolKindSession,
	"croncreate":       ToolKindOutside,
	"crondelete":       ToolKindOutside,
	"cronlist":         ToolKindOutside,
	"schedulewakeup":   ToolKindOutside,
	"remotetrigger":    ToolKindOutside,
	"pushnotification": ToolKindOutside,
	"designsync":       ToolKindOutside,
	"enterworktree":    ToolKindOutside,
	"exitworktree":     ToolKindOutside,
}
