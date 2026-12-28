// Package tooluse compares the tool calls an invocation's stream showed with
// the tool access the invocation was launched under, and reports every call
// that does not match as an ERROR where the operator looks.
//
// It detects and reports, and does nothing else. Nothing here blocks, cancels,
// retries, or changes what an invocation was allowed to do, and nothing it finds
// changes the invocation's result, its verdict, or whether its change can be
// integrated: the sandboxes and tool lists each adapter launches a session under
// are what stop a tool, and they stay exactly as they were. What this adds is
// that a call one of them let through, or refused, is seen.
//
// The report it files is the harness's own critical report (report.Report with
// report.HarnessReporter), which is what already reaches the status listing,
// the dashboard, and the Slack channel. Each one carries the stable identity of
// the call it is about, so a call the stream reported twice, a resumed read of
// the same session, or the same invocation observed again files nothing more.
package tooluse

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/spend"
)

// ErrorLabel opens every report of unexpected tool use, so it reads as an
// error on a surface that can render nothing but the words.
const ErrorLabel = "ERROR: unexpected tool use."

// ResentLabel opens the report on a call to a tool named after one of the
// harness's blocks whose block the role sent as text after all, so it reads as
// a warning rather than an error: nothing was lost.
const ResentLabel = "Unexpected tool use, corrected by the role."

// KeptLabel opens the report on a call to a tool named after one of the
// harness's blocks whose block the role has not sent yet, and whose content is
// kept and shown to it at every later turn: a warning, because nothing is lost
// yet.
const KeptLabel = "Unexpected tool use, kept until the role writes it."

// UnservedLabel opens the report on a call to an MCP tool the session was
// never given, which the provider refused as a tool that does not exist: a
// warning, because no server reached the session and the call did nothing.
const UnservedLabel = "Unexpected tool use, of a tool the session was never given."

// GapLabel opens every report of tool use the harness could not fully see.
const GapLabel = "Tool use not fully observed."

// maxCallReports bounds how many calls one invocation files a report each for.
// Past it, one more report says how many more there were, so a session that
// called a forbidden tool a hundred times is one screen rather than a hundred.
const maxCallReports = 10

// Reports is the pile the reports are filed into and read back from to keep
// one report per call. runstate.ReportStore satisfies it.
type Reports interface {
	Append(reported report.Report) error
	List() ([]report.Report, error)
}

// Watch is the observer every metered invocation is handed to.
type Watch struct {
	Reports      Reports
	RepositoryID string
	// Build is the harness revision making the invocation, empty where the
	// binary recorded none.
	Build string
	Clock execution.Clock
	// Problem is handed a report that could not be filed. It is never the
	// invocation's failure; nil writes it to standard error, so it is not lost.
	Problem func(error)
	// Show, where set, is where each report is also printed, one line, as soon
	// as it is filed, so a person watching the command that made the
	// invocation sees it there and not only in the pile. The line is the
	// report's own text, which opens with ErrorLabel, ResentLabel, KeptLabel or
	// GapLabel.
	Show io.Writer
}

// Finding is one call that does not match the invocation's tool policy.
type Finding struct {
	Key  string
	Call backend.ToolCall
}

// Check is the comparison itself: every call the stream showed that the policy
// the adapter launched the session under does not permit, and every limit on
// what the stream showed. A result whose adapter did not read the stream for
// tool calls is a limit rather than a session that used none.
func Check(request backend.RunRequest, result backend.RunResult) (unexpected []backend.ToolCall, gaps []string) {
	visibility := result.ToolVisibility
	if !visibility.Read {
		if ran(result) {
			gaps = append(gaps, "the adapter did not report the tool calls this invocation made, so whether it used any is not known")
		}
		return nil, gaps
	}
	policy := visibility.Policy
	if policy == "" {
		policy = policyFor(request)
	}
	for _, call := range result.ToolCalls {
		if !policy.Permits(call.Kind, visibility.Subagents) {
			unexpected = append(unexpected, call)
		}
	}
	return unexpected, append(gaps, visibility.Gaps...)
}

// ran says the adapter reached the provider, which is the only invocation
// whose tool use there is anything to say about.
func ran(result backend.RunResult) bool {
	return result.Process.Status != "" || result.SessionID != "" || result.FinalText != ""
}

// policyFor is the policy a result that named none is compared with: the
// developer's tools for a session that writes its worktree, and none for any
// other, which is the narrowest reading of a session nobody described.
func policyFor(request backend.RunRequest) backend.ToolPolicy {
	if posture, err := backend.RequestPosture(request); err == nil && posture == backend.PostureWorktreeWrite {
		return backend.ToolPolicyDeveloper
	}
	return backend.ToolPolicyNone
}

// ObserveToolUse compares one invocation's tool calls with its policy and files
// what does not match. Nothing it does reaches the invocation.
func (w Watch) ObserveToolUse(attribution spend.Attribution, request backend.RunRequest, result backend.RunResult) {
	if err := w.observe(attribution, request, result); err != nil {
		w.problem(fmt.Errorf("ERROR: report unexpected tool use by the %s on invocation %s: %w", speakerWords(request), request.RunID, err))
	}
}

func (w Watch) observe(attribution spend.Attribution, request backend.RunRequest, result backend.RunResult) error {
	unexpected, gaps := Check(request, result)
	if len(unexpected) == 0 && len(gaps) == 0 {
		return nil
	}
	if w.Reports == nil {
		return fmt.Errorf("there is no report pile to file %d unexpected call(s) and %d limit(s) in", len(unexpected), len(gaps))
	}
	existing, err := w.Reports.List()
	if err != nil {
		return fmt.Errorf("read the report pile: %w", err)
	}
	filed := map[string]bool{}
	for _, reported := range existing {
		if reported.ToolUse != "" {
			filed[reported.ToolUse] = true
		}
	}
	invocation := describe(attribution, request, result)
	var entries []pending
	var fresh []pending
	for index, call := range unexpected {
		// A call to a tool named after a block, made where the caller hands it
		// back, is reported by ObserveBlockCalls once the caller knows whether
		// the role resent it, so the report says so rather than only that the
		// call was refused.
		if request.HandsBackBlockCalls && call.Kind == backend.ToolKindBlock && call.Parent == "" {
			continue
		}
		key := callKey(attribution, request, result, call, index)
		if filed[key] {
			continue
		}
		filed[key] = true
		severity := report.SeverityCritical
		if unserved(result, call) {
			severity = report.SeverityWarning
		}
		fresh = append(fresh, pending{key: key, severity: severity, message: callMessage(request, result, call, invocation)})
	}
	if len(fresh) > maxCallReports {
		more := fresh[maxCallReports]
		entries = append(fresh[:maxCallReports:maxCallReports], pending{
			key:      more.key + "+more",
			severity: report.SeverityCritical,
			message: fmt.Sprintf("%s The %s made %d more calls %s does not permit than are reported one by one, on %s. "+
				"The invocation's event log names every one of them.",
				ErrorLabel, speakerWords(request), len(fresh)-maxCallReports, policyWords(result, request), invocation),
		})
	} else {
		entries = fresh
	}
	if len(gaps) > 0 {
		key := gapKey(attribution, request, result)
		if !filed[key] {
			entries = append(entries, pending{key: key, severity: report.SeverityWarning, message: gapMessage(request, gaps, invocation)})
		}
	}
	return w.file(attribution, request, entries)
}

// ObserveBlockCalls files the report on each call to a tool named after one of
// the harness's blocks that a caller handed back, or could not, saying what
// became of it. request and result are the invocation the call was made in,
// as ObserveToolUse was given them, so the call keeps the identity it would
// have been reported under there and is never reported twice.
func (w Watch) ObserveBlockCalls(attribution spend.Attribution, request backend.RunRequest, result backend.RunResult, outcomes []backend.BlockCallOutcome) {
	if len(outcomes) == 0 {
		return
	}
	if err := w.observeBlockCalls(attribution, request, result, outcomes); err != nil {
		w.problem(fmt.Errorf("ERROR: report a block sent as a tool call by the %s on invocation %s: %w", speakerWords(request), request.RunID, err))
	}
}

func (w Watch) observeBlockCalls(attribution spend.Attribution, request backend.RunRequest, result backend.RunResult, outcomes []backend.BlockCallOutcome) error {
	if w.Reports == nil {
		return fmt.Errorf("there is no report pile to file %d block call(s) in", len(outcomes))
	}
	existing, err := w.Reports.List()
	if err != nil {
		return fmt.Errorf("read the report pile: %w", err)
	}
	filed := map[string]bool{}
	for _, reported := range existing {
		if reported.ToolUse != "" {
			filed[reported.ToolUse] = true
		}
	}
	invocation := describe(attribution, request, result)
	// A call's identity counts its place among the invocation's unexpected
	// calls where the provider gave it no identifier, as ObserveToolUse does.
	unexpected, _ := Check(request, result)
	var entries []pending
	for _, outcome := range outcomes {
		index := 0
		for at, call := range unexpected {
			if call.ID == outcome.Call.ID && call.Tool == outcome.Call.Tool {
				index = at
				break
			}
		}
		key := callKey(attribution, request, result, outcome.Call, index)
		if filed[key] {
			continue
		}
		filed[key] = true
		severity := report.SeverityCritical
		if outcome.Resent || outcome.Kept != "" {
			// Nothing was lost: the role sent the block it meant to, or what the
			// call carried is kept and shown to it until it writes or drops it.
			// The call is still worth knowing about, because a role that keeps
			// making it is spending turns on it.
			severity = report.SeverityWarning
		}
		entries = append(entries, pending{key: key, severity: severity, message: blockCallMessage(request, outcome, invocation)})
		if len(entries) == maxCallReports {
			break
		}
	}
	return w.file(attribution, request, entries)
}

// blockCallMessage is the two sentences a call to a tool named after a block
// is reported in: what the role did, and what became of what it meant to send.
func blockCallMessage(request backend.RunRequest, outcome backend.BlockCallOutcome, invocation string) string {
	call := outcome.Call
	block, _ := backend.BlockName(call.Tool)
	identity := ""
	if call.ID != "" {
		identity = fmt.Sprintf(", call %s", call.ID)
	}
	var consequence string
	switch {
	case outcome.HandedBack && outcome.Resent:
		consequence = fmt.Sprintf("The harness applied nothing from the call, handed its content back to the %s in the same turn, and the %s then sent the %s block as text, so nothing was lost.", speakerWords(request), speakerWords(request), block)
	case outcome.Resent:
		consequence = fmt.Sprintf("The harness applied nothing from the call and did not hand it back, because the same reply also carried the %s block as text, so nothing was lost.", block)
	case outcome.HandedBack:
		consequence = fmt.Sprintf("The harness applied nothing from the call and handed its content back to the %s in the same turn, but the %s did not send a %s block afterwards, so what the call carried was not acted on; its event log holds the reply.", speakerWords(request), speakerWords(request), block)
	default:
		why := strings.TrimSpace(outcome.Why)
		if why == "" {
			why = "no further turn could be taken"
		}
		consequence = fmt.Sprintf("The harness applied nothing from the call and could not hand it back to the %s, because %s, so what the call carried was not acted on.", speakerWords(request), strings.TrimSuffix(why, "."))
	}
	label := ErrorLabel
	switch {
	case outcome.Resent:
		label = ResentLabel
	case outcome.Kept != "":
		label = KeptLabel
		consequence = keptConsequence(request, outcome)
	}
	named := fmt.Sprintf("%s is a block", block)
	if backend.NamesGrant(call.Tool) {
		// A grant's name is what a role's instructions list each block's work
		// under, so the report names the block it stands for.
		named = fmt.Sprintf("that is the name of a grant used through the %s block, which is a block", block)
	}
	return fmt.Sprintf("%s The %s called a tool named %q on %s%s, but %s the %s writes as text in its reply, not a tool. %s",
		label, speakerWords(request), call.Tool, invocation, identity, named, speakerWords(request), consequence)
}

// keptConsequence is what became of a call kept on its conversation's record
// for a later turn: not yet written, and not lost.
func keptConsequence(request backend.RunRequest, outcome backend.BlockCallOutcome) string {
	block, _ := backend.BlockName(outcome.Call.Tool)
	speaker := speakerWords(request)
	var notYet string
	if outcome.HandedBack {
		notYet = fmt.Sprintf("handed its content back to the %s in the same turn, and the %s did not send a %s block afterwards", speaker, speaker, block)
	} else {
		why := strings.TrimSuffix(strings.TrimSpace(outcome.Why), ".")
		if why == "" {
			why = "no further turn could be taken"
		}
		notYet = fmt.Sprintf("could not hand it back in the same message, because %s", why)
	}
	return fmt.Sprintf("The harness applied nothing from the call and %s, so it kept what the call carried on the conversation's record as %s, and shows it to the %s at every later turn until the %s writes the block or drops it; nothing is lost yet.",
		notYet, outcome.Kept, speaker, speaker)
}

// file files each entry as the harness's own report, keyed by the call or the
// invocation it is about.
func (w Watch) file(attribution spend.Attribution, request backend.RunRequest, entries []pending) error {
	redactor := execution.NewRedactor(request.RedactValues...)
	for _, entry := range entries {
		collected, err := report.Collect([]report.Entry{{Severity: entry.severity, Message: oneline.Bound(redactor.Redact(entry.message), report.MaxMessageBytes)}}, report.Attribution{
			Role:         report.HarnessReporter,
			RunID:        owner(attribution, request),
			WorkItemID:   attribution.WorkItemID,
			Build:        w.Build,
			ProductID:    attribution.ProductID,
			RepositoryID: w.RepositoryID,
		}, w.now())
		if err != nil {
			return err
		}
		for _, reported := range collected {
			reported.ToolUse = entry.key
			if err := w.Reports.Append(reported); err != nil {
				return err
			}
			if w.Show != nil {
				fmt.Fprintf(w.Show, "%s (report %s)\n", reported.Message, reported.ID)
			}
		}
	}
	return nil
}

type pending struct {
	key      string
	severity report.Severity
	message  string
}

// unserved says a call to an MCP tool was one nothing in the session served:
// the provider listed the tools the session started with, this was not among
// them, and the provider refused the call. A model can ask for a tool by a name
// it made up, as the architect asked for "mcp__yoyodyne__noop" when no server
// of that name was registered anywhere (docs/history/diagnoses/yoyodyne-n94q-unserved-mcp-tool.md),
// and that is not a server reaching the session.
func unserved(result backend.RunResult, call backend.ToolCall) bool {
	return call.Kind == backend.ToolKindExternal && call.Outcome == backend.ToolDenied && result.ToolVisibility.NeverOffered(call.Tool)
}

// callMessage is the two sentences one unexpected call is reported in.
func callMessage(request backend.RunRequest, result backend.RunResult, call backend.ToolCall, invocation string) string {
	tool := call.Tool
	if strings.TrimSpace(tool) == "" {
		tool = "an unnamed tool"
	} else {
		tool = fmt.Sprintf("the %q tool", tool)
	}
	identity := ""
	if call.ID != "" {
		identity = fmt.Sprintf(", call %s", call.ID)
	}
	if call.Parent != "" {
		identity += fmt.Sprintf(", made inside call %s", call.Parent)
	}
	consequence := "This is reported only: the invocation carried on and its outcome is unchanged, so somebody has to read its event log to see why the tool was used."
	label := ErrorLabel
	switch {
	case unserved(result, call):
		label = UnservedLabel
		consequence = fmt.Sprintf("The provider listed the tools the session started with (%s), this was not one of them, and the provider refused the call as a tool that does not exist, so no MCP server reached the session: the %s asked for a tool by a name nothing serves. The invocation carried on and its outcome is unchanged.",
			offeredWords(result.ToolVisibility.Offered), speakerWords(request))
	case call.Kind == backend.ToolKindExternal:
		// Every adapter launches every role with no MCP server or connector, and
		// the harness's own MCP calls never appear in a provider's stream
		// (docs/designs/mcp-tools-through-the-harness.md, section 6), so a call
		// of this kind means an adapter let a server reach the session.
		consequence = "Every role is launched with no MCP server or connector, so this means one reached the session; the invocation carried on and its outcome is unchanged, and somebody has to find how the server got there."
	case call.Outcome == backend.ToolDenied:
		// A refused call did nothing, so the report says so to the end rather
		// than closing on why the tool "was used".
		consequence = "The call was refused, so the tool did nothing. This is reported only: the invocation carried on and its outcome is unchanged, so somebody has to read its event log to see why the tool was asked for."
	}
	return fmt.Sprintf("%s The %s %s %s (%s) on %s%s, though it was launched with %s. %s",
		label, speakerWords(request), outcomeWords(call.Outcome), tool, kindWords(call.Kind), invocation, identity, policyWords(result, request), consequence)
}

// offeredWords is the tools a session started with, in a list a person reads.
func offeredWords(offered []string) string {
	if len(offered) == 0 {
		return "no tools at all"
	}
	return strings.Join(offered, ", ")
}

// gapMessage is the two sentences an invocation's unobserved tool use is
// reported in.
func gapMessage(request backend.RunRequest, gaps []string, invocation string) string {
	return fmt.Sprintf("%s For the %s on %s: %s. "+
		"This does not mean no tools were used; it means the harness could not see whether they were, so unexpected tool use there would not be reported.",
		GapLabel, speakerWords(request), invocation, strings.Join(gaps, "; "))
}

// describe names the invocation the way a person finds it again: which
// provider, which record it belongs to, the invocation and its session, and
// where in that record's event log it began.
func describe(attribution spend.Attribution, request backend.RunRequest, result backend.RunResult) string {
	var parts []string
	provider := string(attribution.Backend)
	if provider == "" {
		provider = string(result.Backend)
	}
	if provider == "" {
		provider = "an unnamed provider"
	}
	parts = append(parts, provider)
	switch {
	case attribution.RunID != "":
		where := "run " + attribution.RunID
		if attribution.WorkItemID != "" {
			where += " for work item " + attribution.WorkItemID
		}
		parts = append(parts, where)
	case attribution.BranchReviewID != "":
		parts = append(parts, "branch review "+attribution.BranchReviewID)
	case attribution.ConversationID != "":
		parts = append(parts, "conversation "+attribution.ConversationID)
	case attribution.SideStreamID != "":
		parts = append(parts, "side thread "+attribution.SideStreamID)
	case attribution.ExchangeID != "":
		parts = append(parts, "exchange "+attribution.ExchangeID)
	case attribution.DocumentCheckID != "":
		parts = append(parts, "document check "+attribution.DocumentCheckID)
	case attribution.IntakeReadingID != "":
		parts = append(parts, "message reading "+attribution.IntakeReadingID)
	case attribution.SandboxCheckID != "":
		parts = append(parts, "sandbox check "+attribution.SandboxCheckID)
	}
	if within := strings.TrimSpace(attribution.Within); within != "" {
		parts = append(parts, within)
	}
	parts = append(parts, "invocation "+request.RunID)
	if session := strings.TrimSpace(result.SessionID); session != "" {
		parts = append(parts, "session "+session)
	}
	if request.SessionID != "" {
		parts = append(parts, "a resumed turn")
	} else {
		parts = append(parts, "a fresh turn")
	}
	parts = append(parts, fmt.Sprintf("after event %d of its log", request.LastSequence))
	return strings.Join(parts, ", ")
}

// owner is the record the report is filed against: the run, conversation, side
// thread, exchange, branch review, or document check the invocation belongs to.
func owner(attribution spend.Attribution, request backend.RunRequest) string {
	for _, id := range []string{attribution.RunID, attribution.ConversationID, attribution.SideStreamID, attribution.ExchangeID, attribution.BranchReviewID, attribution.DocumentCheckID, attribution.IntakeReadingID, attribution.SandboxCheckID} {
		if id != "" {
			return id
		}
	}
	return request.RunID
}

// callKey is one call's stable identity. A provider's call identifier is
// unique within its session, so provider, session, and call name the call
// however often it is reported; a call whose identifier is unique only within
// one invocation, or that has none, is named with where it was observed too.
func callKey(attribution spend.Attribution, request backend.RunRequest, result backend.RunResult, call backend.ToolCall, index int) string {
	scope := strings.TrimSpace(result.SessionID)
	if scope == "" {
		scope = owner(attribution, request) + "/" + request.RunID
	}
	id := call.ID
	switch {
	case id == "":
		id = fmt.Sprintf("@%d#%d", request.LastSequence, index)
	case call.InvocationID:
		// The provider numbers its calls afresh in every invocation, so the
		// invocation is part of the call's name: the same invocation observed
		// again is the same call, and a resumed turn's item_0 is a new one.
		id = fmt.Sprintf("%s@%d", id, request.LastSequence)
	}
	return oneline.Bound(fmt.Sprintf("tool-call:%s:%s:%s", attribution.Backend, scope, id), 1<<10)
}

// gapKey is one invocation's identity, for its single report of what could not
// be seen.
func gapKey(attribution spend.Attribution, request backend.RunRequest, result backend.RunResult) string {
	return oneline.Bound(fmt.Sprintf("tool-gap:%s:%s/%s@%d", attribution.Backend, owner(attribution, request), request.RunID, request.LastSequence), 1<<10)
}

func outcomeWords(outcome backend.ToolOutcome) string {
	switch outcome {
	case backend.ToolDenied:
		return "tried to use, and was refused,"
	case backend.ToolExecuted:
		return "used"
	case backend.ToolFailed:
		return "used, and it reported a failure,"
	default:
		return "started, with no result seen for,"
	}
}

func kindWords(kind backend.ToolKind) string {
	switch kind {
	case backend.ToolKindRead:
		return "it reads files"
	case backend.ToolKindShell:
		return "it runs commands"
	case backend.ToolKindWrite:
		return "it changes files"
	case backend.ToolKindWeb:
		return "it reaches the network"
	case backend.ToolKindExternal:
		return "it is served from outside the provider"
	case backend.ToolKindAgent:
		return "it hands work to another agent"
	case backend.ToolKindSession:
		return "it keeps notes inside the session"
	case backend.ToolKindOutside:
		return "it reaches outside the invocation"
	case backend.ToolKindBlock:
		return "it is the name of one of the harness's own blocks, which a role writes as text in its reply, not a tool"
	default:
		return "nothing records what it does"
	}
}

func policyWords(result backend.RunResult, request backend.RunRequest) string {
	policy := result.ToolVisibility.Policy
	if policy == "" {
		policy = policyFor(request)
	}
	return policy.Describe()
}

// speakerWords is who made an invocation, in words: its role, or the message
// reader, which is no role.
func speakerWords(request backend.RunRequest) string {
	if request.MessageReader {
		return "message reader"
	}
	return roleWords(request.Role)
}

func roleWords(role domain.AgentRole) string {
	if role == "" {
		return "agent"
	}
	return strings.ReplaceAll(string(role), "-", " ")
}

func (w Watch) now() time.Time {
	if w.Clock != nil {
		return w.Clock.Now()
	}
	return time.Now()
}

func (w Watch) problem(err error) {
	if w.Problem != nil {
		w.Problem(err)
		return
	}
	fmt.Fprintln(os.Stderr, err)
}
