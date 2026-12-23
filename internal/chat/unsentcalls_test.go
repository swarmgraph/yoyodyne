package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/tooluse"
)

// unsentSection opens the section every turn starts with while a call is kept.
const unsentSection = "# Blocks you sent as tool calls and have not written"

// callThenFail is a provider whose first turn calls a block as a tool and
// then fails, as a turn whose provider went away after the call would; the
// turns after it are fakeBackend's.
type callThenFail struct {
	fakeBackend
}

func (f *callThenFail) Run(ctx context.Context, request backendapi.RunRequest) (backendapi.RunResult, error) {
	if len(f.requests) == 0 {
		f.requests = append(f.requests, request)
		return architectBlockCall(), errors.New("the provider went away after the call")
	}
	// The fake numbers its results by every request it was given, the failed
	// one included.
	return f.fakeBackend.Run(ctx, request)
}

func keptCallSession(t *testing.T, root string, provider Backend) (*Session, *fakeReports, *toolUsePile) {
	t.Helper()
	options := testOptions(t, provider)
	options.Role = domain.RoleArchitect
	options.Agent = string(domain.RoleArchitect)
	options.Store = newTestStore(t, root)
	reports := &fakeReports{}
	options.Reports = reports
	toolUse := &toolUsePile{}
	options.ToolUse = tooluse.Watch{Reports: toolUse, RepositoryID: "yoyodyne", Clock: fixedClock{}, Problem: func(err error) { t.Errorf("tool-use report: %v", err) }}
	return openTestSession(t, options), reports, toolUse
}

func inspectionResult(text string) backendapi.RunResult {
	return backendapi.RunResult{SessionID: "session-1", FinalText: text, ToolVisibility: backendapi.ToolVisibility{Read: true, Policy: backendapi.ToolPolicyInspection}}
}

// A call handed back and still not written is kept, reported as a warning
// that nothing is lost yet, shown whole at the next message's turn, and
// settled when that turn writes the block, which is then the one acted on.
func TestAKeptBlockCallIsShownAtTheNextTurnAndSettledByWritingIt(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &fakeBackend{results: []backendapi.RunResult{
		architectBlockCall(),
		inspectionResult("Nothing further to add."),
		inspectionResult(reportReply("Sent as a block now.", blockCallReportEntry)),
		inspectionResult("Nothing waits."),
	}}
	session, reports, toolUse := keptCallSession(t, root, provider)
	if _, err := session.Send(context.Background(), "Check the design against main."); err != nil {
		t.Fatalf("first Send() error = %v", err)
	}
	if len(reports.appended) != 0 {
		t.Fatalf("collected = %#v, want nothing applied from the call", reports.appended)
	}
	kept := session.state.UnsentBlockCalls
	if len(kept) != 1 || kept[0].Block != "yoyodyne-report" || !strings.Contains(kept[0].Content, "a package that was removed") || kept[0].Turn != 1 || kept[0].ID != "unsent-1.1" {
		t.Fatalf("kept = %#v, want the call kept with its block, content and turn", kept)
	}
	if record := onlyEventPayload(t, root, session, execution.EventBlockCallKept); !strings.Contains(record, `"unsent":"unsent-1.1"`) || !strings.Contains(record, "shown at every later turn") || strings.Contains(record, "a package that was removed") {
		t.Fatalf("kept record = %s, want the call named in plain words and no content", record)
	}
	if len(toolUse.reports) != 1 || toolUse.reports[0].Severity != report.SeverityWarning || !strings.HasPrefix(toolUse.reports[0].Message, tooluse.KeptLabel) || !strings.Contains(toolUse.reports[0].Message, "nothing is lost yet") {
		t.Fatalf("tool-use reports = %#v, want one warning saying the call is kept", toolUse.reports)
	}

	if _, err := session.Send(context.Background(), "Carry on."); err != nil {
		t.Fatalf("second Send() error = %v", err)
	}
	shown := provider.requests[2].Prompt
	if !strings.Contains(shown, unsentSection) || !strings.Contains(shown, "## unsent-1.1: the yoyodyne-report block") || !strings.Contains(shown, "a package that was removed") {
		t.Fatalf("the next turn does not show the kept call whole:\n%s", shown)
	}
	if len(reports.appended) != 1 {
		t.Fatalf("collected = %#v, want the written block's one report", reports.appended)
	}
	if len(session.state.UnsentBlockCalls) != 0 {
		t.Fatalf("kept = %#v, want the written call settled", session.state.UnsentBlockCalls)
	}
	if record := onlyEventPayload(t, root, session, execution.EventBlockCallWritten); !strings.Contains(record, `"block":"yoyodyne-report"`) || !strings.Contains(record, "in turn 1") {
		t.Fatalf("written record = %s", record)
	}
	if len(toolUse.reports) != 1 {
		t.Fatalf("tool-use reports = %#v, want no new report once the call is written", toolUse.reports)
	}

	if _, err := session.Send(context.Background(), "Anything else?"); err != nil {
		t.Fatalf("third Send() error = %v", err)
	}
	if strings.Contains(provider.requests[3].Prompt, unsentSection) {
		t.Fatal("a settled call is still shown")
	}
}

// A turn that fails after the call never handed it back, so the call is kept
// and the next message's turn shows it.
func TestABlockCallInATurnThatFailsIsKeptForTheNextTurn(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &callThenFail{fakeBackend{results: []backendapi.RunResult{{}, inspectionResult("Read it; I will write it next turn.")}}}
	session, reports, toolUse := keptCallSession(t, root, provider)
	if _, err := session.Send(context.Background(), "Check the design against main."); err == nil {
		t.Fatal("Send() succeeded over a failed turn")
	}
	if len(reports.appended) != 0 || len(session.state.UnsentBlockCalls) != 1 {
		t.Fatalf("collected = %#v, kept = %#v, want nothing applied and the call kept", reports.appended, session.state.UnsentBlockCalls)
	}
	if len(toolUse.reports) != 1 || toolUse.reports[0].Severity != report.SeverityWarning || !strings.Contains(toolUse.reports[0].Message, "the turn it was made in failed") {
		t.Fatalf("tool-use reports = %#v, want a warning that the call is kept", toolUse.reports)
	}
	if _, err := session.Send(context.Background(), "Try again."); err != nil {
		t.Fatalf("second Send() error = %v", err)
	}
	if !strings.Contains(provider.requests[1].Prompt, unsentSection) || !strings.Contains(provider.requests[1].Prompt, "a package that was removed") {
		t.Fatalf("the next turn does not show the kept call:\n%s", provider.requests[1].Prompt)
	}
	if len(session.state.UnsentBlockCalls) != 1 {
		t.Fatal("a reply that wrote no block settled the kept call")
	}
}

// A role drops a kept call with a reason: it is taken off the record, the
// log keeps the reason, nothing from it is applied and no report is filed.
func TestAKeptBlockCallIsDroppedWithItsReason(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &fakeBackend{results: []backendapi.RunResult{
		architectBlockCall(),
		inspectionResult("Nothing further to add."),
		inspectionResult(trackerReply("That report is out of date.", `{"action":"drop-unsent","unsent":"unsent-1.1","reason":"the package is back, so there is nothing to report"}`)),
		inspectionResult("Understood."),
	}}
	session, reports, toolUse := keptCallSession(t, root, provider)
	if _, err := session.Send(context.Background(), "Check the design against main."); err != nil {
		t.Fatalf("first Send() error = %v", err)
	}
	if _, err := session.Send(context.Background(), "Carry on."); err != nil {
		t.Fatalf("second Send() error = %v", err)
	}
	if len(session.state.UnsentBlockCalls) != 0 {
		t.Fatalf("kept = %#v, want the call dropped", session.state.UnsentBlockCalls)
	}
	if record := onlyEventPayload(t, root, session, execution.EventBlockCallDropped); !strings.Contains(record, `"reason":"the package is back, so there is nothing to report"`) || !strings.Contains(record, "unsent-1.1") {
		t.Fatalf("dropped record = %s", record)
	}
	if len(reports.appended) != 0 || len(toolUse.reports) != 1 {
		t.Fatalf("collected = %#v, tool-use reports = %#v, want nothing applied and no new report", reports.appended, toolUse.reports)
	}
	if !strings.Contains(provider.requests[3].Prompt, "dropped unsent-1.1") {
		t.Fatalf("the role was not told the drop was carried out:\n%s", provider.requests[3].Prompt)
	}
}

// A drop needs its reason and names a kept call.
func TestADropOfAKeptBlockCallNeedsAReason(t *testing.T) {
	t.Parallel()

	if err := (TrackerAction{Action: actionDropUnsent, Unsent: "unsent-1.1"}).Validate(); err == nil || !strings.Contains(err.Error(), "reason") {
		t.Fatalf("Validate() = %v, want the missing reason refused", err)
	}
	if err := (TrackerAction{Action: actionDropUnsent, Reason: "why"}).Validate(); err == nil || !strings.Contains(err.Error(), `"unsent"`) {
		t.Fatalf("Validate() = %v, want the missing identifier refused", err)
	}
	if err := (TrackerAction{Action: actionDropUnsent, Unsent: "unsent-1.1", Reason: "why"}).Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
}

// A fifth kept call replaces the oldest, which is lost and reported as
// critical, naming its block, its turn and its first line.
func TestAFifthKeptBlockCallReplacesTheOldestAndSaysItWasLost(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	session, reports, _ := keptCallSession(t, root, &fakeBackend{})
	for turn := 1; turn <= 5; turn++ {
		call := backendapi.ToolCall{Tool: "yoyodyne-artifact", Kind: backendapi.ToolKindBlock, Content: `{"documents":[{"action":"create","id":"design-` + string(rune('a'+turn-1)) + `"}]}` + "\nthe rest"}
		if _, err := session.keepUnsentCall(call, turn); err != nil {
			t.Fatalf("keep call %d: %v", turn, err)
		}
	}
	kept := session.state.UnsentBlockCalls
	if len(kept) != runstate.MaxUnsentBlockCalls || kept[0].ID != "unsent-2.1" || kept[3].ID != "unsent-5.1" {
		t.Fatalf("kept = %#v, want the four newest", kept)
	}
	if record := onlyEventPayload(t, root, session, execution.EventBlockCallReplaced); !strings.Contains(record, `"unsent":"unsent-1.1"`) || !strings.Contains(record, "is lost") {
		t.Fatalf("replaced record = %s", record)
	}
	if len(reports.appended) != 1 {
		t.Fatalf("reports = %#v, want one on the lost call", reports.appended)
	}
	lost := reports.appended[0]
	if lost.Severity != report.SeverityCritical || !strings.Contains(lost.Message, "yoyodyne-artifact block") || !strings.Contains(lost.Message, "turn 1") || !strings.Contains(lost.Message, `"id":"design-a"`) || strings.Contains(lost.Message, "the rest") {
		t.Fatalf("report = %s %q, want a critical report naming the block, the turn and the first line", lost.Severity, lost.Message)
	}
}

// A document block is written by a document with the id the kept call names,
// and not by a document with another id.
func TestAKeptDocumentCallIsWrittenOnlyByADocumentWithItsID(t *testing.T) {
	t.Parallel()

	call := runstate.UnsentBlockCall{Block: "yoyodyne-artifact", Content: `{"documents":[{"action":"revise","id":"conversations","body":"..."`}
	other := parsedReply{}
	other.Writes = append(other.Writes, writeWithID("provider-adapters"))
	if unsentWritten(call, "", other) {
		t.Fatal("a document with another id settled the kept call")
	}
	same := parsedReply{}
	same.Writes = append(same.Writes, writeWithID("conversations"))
	if !unsentWritten(call, "", same) {
		t.Fatal("a document with the kept call's id, cut content and all, did not settle it")
	}
}

// The record's bound on a kept call's content is the bound the adapter cuts a
// block call's content at, so nothing the adapter kept is refused by the
// record.
func TestTheKeptCallBoundIsTheAdaptersCut(t *testing.T) {
	if runstate.MaxUnsentBlockCallBytes != backendapi.MaxBlockCallContentBytes {
		t.Fatalf("runstate keeps %d bytes, the adapter cuts at %d", runstate.MaxUnsentBlockCallBytes, backendapi.MaxBlockCallContentBytes)
	}
}

func writeWithID(id string) artifact.Write {
	return artifact.Write{Action: artifact.WriteRevise, ID: id}
}
