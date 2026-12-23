package chat

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/tooluse"
)

// A block-named call the role did not write as text in the same message is
// kept on the conversation's record (runstate.UnsentBlockCall), and every
// later turn opens with it until a reply writes the block or the role drops it
// with a drop-unsent action. Nothing from a kept call is ever applied: the
// only way its content reaches the harness is the role writing it as text
// (docs/designs/block-sent-as-a-tool-call.md, rules 3 to 9).

// actionDropUnsent drops a kept call the role no longer means to send. Its
// subject is a kept call rather than a work item, and it is held by every role
// whose conversation hands calls back rather than through a capability: it
// changes nothing but the conversation's own record.
const actionDropUnsent = "drop-unsent"

// keepUnsentCall keeps one call that was not written as text, and returns the
// identifier it is kept under. A fifth kept call replaces the oldest, which is
// then lost: that is recorded on the log and reported as critical.
func (s *Session) keepUnsentCall(call backend.ToolCall, turn int) (string, error) {
	block, _ := backend.BlockName(call.Tool)
	kept := runstate.UnsentBlockCall{
		ID:        s.unsentID(turn),
		Tool:      call.Tool,
		Block:     block,
		ToolUseID: call.ID,
		Content:   execution.NewRedactor(s.options.RedactValues...).Redact(call.Content),
		Turn:      turn,
		At:        s.options.clock().Now().UTC(),
	}
	if len(kept.Content) > runstate.MaxUnsentBlockCallBytes {
		// Redaction can lengthen what the adapter already cut; the cut keeps the
		// content's lines, stepping back to a rune start.
		end := runstate.MaxUnsentBlockCallBytes
		for end > 0 && !utf8.RuneStart(kept.Content[end]) {
			end--
		}
		kept.Content = kept.Content[:end]
	}
	previous := s.state.UnsentBlockCalls
	calls := append(slices.Clone(previous), kept)
	var replaced []runstate.UnsentBlockCall
	if over := len(calls) - runstate.MaxUnsentBlockCalls; over > 0 {
		replaced, calls = calls[:over], calls[over:]
	}
	s.state.UnsentBlockCalls = calls
	if err := s.record(); err != nil {
		s.state.UnsentBlockCalls = previous
		return "", fmt.Errorf("keep the %s block sent as a tool call: %w", block, err)
	}
	problems := []error{s.emit(execution.EventBlockCallKept, unsentRecord(kept, fmt.Sprintf(
		"The %s sent the %s block as a tool call in turn %d and did not write it as text, so it is kept as %s and shown at every later turn until it is written or dropped.",
		RoleTitle(s.state.Role), kept.Block, kept.Turn, kept.ID)))}
	for _, lost := range replaced {
		problems = append(problems, s.emit(execution.EventBlockCallReplaced, unsentRecord(lost, fmt.Sprintf(
			"The %s block the %s sent as a tool call in turn %d, kept as %s, was replaced by %s because at most %d are kept, so what it carried is lost.",
			lost.Block, RoleTitle(s.state.Role), lost.Turn, lost.ID, kept.ID, runstate.MaxUnsentBlockCalls))))
		problems = append(problems, s.reportReplacedUnsent(lost, kept))
	}
	return kept.ID, errors.Join(problems...)
}

// unsentID is a fresh identifier for a call kept from turn: unsent-<turn>.<n>,
// with the first n no kept call already has.
func (s *Session) unsentID(turn int) string {
	for n := 1; ; n++ {
		id := fmt.Sprintf("unsent-%d.%d", turn, n)
		if !slices.ContainsFunc(s.state.UnsentBlockCalls, func(call runstate.UnsentBlockCall) bool { return call.ID == id }) {
			return id
		}
	}
}

// unsentRecord is what the conversation's log keeps of a kept call: never its
// content, which the record holds, but which call, which block, which turn,
// and what happened, in plain words.
func unsentRecord(call runstate.UnsentBlockCall, said string) map[string]any {
	record := map[string]any{"unsent": call.ID, "tool": call.Tool, "block": call.Block, "turn": call.Turn, "content_bytes": len(call.Content), "said": said}
	if call.ToolUseID != "" {
		record["tool_use_id"] = call.ToolUseID
	}
	return record
}

// reportReplacedUnsent files the critical report on a kept call lost to the
// limit, naming its block, its turn and its first line.
func (s *Session) reportReplacedUnsent(lost, by runstate.UnsentBlockCall) error {
	if s.options.Reports == nil {
		return fmt.Errorf("there is no report pile to say that kept call %s was lost", lost.ID)
	}
	firstLine := oneline.Bound(strings.SplitN(strings.TrimSpace(lost.Content), "\n", 2)[0], 300)
	message := fmt.Sprintf("%s The %s sent the %s block as a tool call in turn %d of conversation %s, and the harness kept it as %s until it was written, but a newer kept call (%s) replaced it because at most %d are kept, so what it carried is lost; its first line was: %s",
		tooluse.ErrorLabel, RoleTitle(s.state.Role), lost.Block, lost.Turn, s.state.ConversationID, lost.ID, by.ID, runstate.MaxUnsentBlockCalls, firstLine)
	collected, err := report.Collect([]report.Entry{{Severity: report.SeverityCritical, Message: oneline.Bound(message, report.MaxMessageBytes)}}, report.Attribution{
		Role:         report.HarnessReporter,
		RunID:        s.state.ConversationID,
		Build:        s.options.Build,
		ProductID:    s.state.ProductID,
		RepositoryID: s.options.RepositoryID,
	}, s.options.clock().Now())
	if err != nil {
		return err
	}
	for _, reported := range collected {
		if err := s.options.Reports.Append(reported); err != nil {
			return fmt.Errorf("report that kept call %s was lost: %w", lost.ID, err)
		}
	}
	return nil
}

// renderUnsentBlockCalls is the section every turn opens with while any call
// is kept, each one whole. It sits outside the picture, where results not yet
// delivered sit, so fitting a turn to its size never shortens it. It notes
// which calls this turn was shown, which is what settling by writing reads.
func (s *Session) renderUnsentBlockCalls() string {
	s.unsentShown = nil
	if len(s.state.UnsentBlockCalls) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("# Blocks you sent as tool calls and have not written\n\n")
	b.WriteString("In an earlier turn you called a tool named after one of the harness's blocks. There is no such tool: a block is text you write in your reply, in a fenced code block whose language tag is the block's name. The harness applied nothing from these calls, so nothing they carried has been done, and each is shown here at the start of every turn until you write it or drop it.\n\n")
	b.WriteString("To write one, send it as that block in your reply; a document is written by writing a document with the same id. To drop one you no longer mean to send, put {\"action\":\"" + actionDropUnsent + "\",\"unsent\":\"its identifier\",\"reason\":\"why\"} in a yoyodyne-tracker block. Dropping one applies nothing.\n\n")
	for _, call := range s.state.UnsentBlockCalls {
		s.unsentShown = append(s.unsentShown, call.ID)
		fmt.Fprintf(&b, "## %s: the %s block, called as %q in turn %d, at %s\n\n-----\n%s\n-----\n\n",
			call.ID, call.Block, call.Tool, call.Turn, call.At.In(time.Local).Format("2006-01-02 15:04 MST"), call.Content)
	}
	return b.String()
}

// settleWrittenUnsent settles every kept call this turn was shown whose block
// the reply wrote as text and the harness read, even where what it asked for
// is refused afterwards. A document block is written by a document with the
// id the kept content names; any other block by a block of its kind.
func (s *Session) settleWrittenUnsent(answer string, parsed parsedReply) error {
	shown := s.unsentShown
	s.unsentShown = nil
	if len(shown) == 0 {
		return nil
	}
	var kept, written []runstate.UnsentBlockCall
	for _, call := range s.state.UnsentBlockCalls {
		if slices.Contains(shown, call.ID) && unsentWritten(call, answer, parsed) {
			written = append(written, call)
			continue
		}
		kept = append(kept, call)
	}
	if len(written) == 0 {
		return nil
	}
	previous := s.state.UnsentBlockCalls
	s.state.UnsentBlockCalls = kept
	if err := s.record(); err != nil {
		s.state.UnsentBlockCalls = previous
		return fmt.Errorf("record that kept block calls were written: %w", err)
	}
	var problems []error
	for _, call := range written {
		problems = append(problems, s.emit(execution.EventBlockCallWritten, unsentRecord(call, fmt.Sprintf(
			"The %s wrote the %s block it had sent as a tool call in turn %d, kept as %s, as text in turn %d.",
			RoleTitle(s.state.Role), call.Block, call.Turn, call.ID, s.state.Turns))))
	}
	return errors.Join(problems...)
}

func unsentWritten(call runstate.UnsentBlockCall, answer string, parsed parsedReply) bool {
	if "```"+call.Block != artifact.WriteFence {
		return backend.CarriesBlock(answer, call.Block)
	}
	ids := unsentDocumentIDs(call.Content)
	for _, write := range parsed.Writes {
		if len(ids) == 0 || slices.Contains(ids, strings.TrimSpace(write.ID)) {
			return true
		}
	}
	return false
}

// unsentDocumentIDs is the ids of the documents a kept document block names:
// read from the block as JSON, or, where it was cut and no longer decodes,
// from every "id" field it still carries.
func unsentDocumentIDs(content string) []string {
	var block struct {
		Documents []struct {
			ID string `json:"id"`
		} `json:"documents"`
	}
	var ids []string
	if json.Unmarshal([]byte(content), &block) == nil {
		for _, document := range block.Documents {
			if id := strings.TrimSpace(document.ID); id != "" {
				ids = append(ids, id)
			}
		}
		return ids
	}
	for _, match := range unsentDocumentIDField.FindAllStringSubmatch(content, -1) {
		ids = append(ids, match[1])
	}
	return ids
}

var unsentDocumentIDField = regexp.MustCompile(`"id"\s*:\s*"([^"\\]+)"`)

// dropUnsent carries out a drop-unsent action: the kept call it names is taken
// off the record with the role's reason, and nothing from it is applied.
func (s *Session) dropUnsent(outcome *TrackerOutcome) {
	name := strings.TrimSpace(outcome.Action.Unsent)
	at := slices.IndexFunc(s.state.UnsentBlockCalls, func(call runstate.UnsentBlockCall) bool { return call.ID == name })
	if at < 0 {
		kept := make([]string, 0, len(s.state.UnsentBlockCalls))
		for _, call := range s.state.UnsentBlockCalls {
			kept = append(kept, call.ID)
		}
		standing := "none is kept"
		if len(kept) > 0 {
			standing = "the kept ones are " + strings.Join(kept, ", ")
		}
		outcome.Failure = fmt.Sprintf("no block call sent as a tool call is kept as %q, so nothing was dropped; %s", singleLine(name, maxTrackerFailureBytes), standing)
		return
	}
	dropped := s.state.UnsentBlockCalls[at]
	previous := s.state.UnsentBlockCalls
	s.state.UnsentBlockCalls = slices.Delete(slices.Clone(previous), at, at+1)
	if err := s.record(); err != nil {
		s.state.UnsentBlockCalls = previous
		outcome.fail(fmt.Errorf("record that %s was dropped: %w", dropped.ID, err))
		return
	}
	reason := singleLine(outcome.Action.Reason, maxTrackerFailureBytes)
	record := unsentRecord(dropped, fmt.Sprintf("The %s dropped the %s block it had sent as a tool call in turn %d, kept as %s, without writing it: %s",
		RoleTitle(s.state.Role), dropped.Block, dropped.Turn, dropped.ID, reason))
	record["reason"] = reason
	outcome.applied("dropped %s, the %s block you sent as a tool call in turn %d; nothing from it was applied: %s", dropped.ID, dropped.Block, dropped.Turn, reason)
	if err := s.emit(execution.EventBlockCallDropped, record); err != nil {
		// The drop stands on the record, which is what decides it; only the
		// log's line about it is missing, and the role is told so.
		outcome.Summary += fmt.Sprintf("; the conversation's log could not record the drop: %s", singleLine(err.Error(), maxTrackerFailureBytes))
	}
}
