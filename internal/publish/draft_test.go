package publish

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

func draftView(number int, state string, draft bool, extra string) execution.ProcessResult {
	isDraft := "false"
	if draft {
		isDraft = "true"
	}
	body := `{"number":` + strconv.Itoa(number) + `,"state":"` + state + `","isDraft":` + isDraft
	if extra != "" {
		body += "," + extra
	}
	return execution.ProcessResult{Status: succeeded, Stdout: body + "}"}
}

func TestDraftStateReadsDraftAndWhoMerged(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	runner.reply("pr view 7", draftView(7, "MERGED", false,
		`"mergedAt":"2026-12-18T10:00:00Z","mergedBy":{"login":"octo"},"headRefOid":"`+ciCommit+`","mergeCommit":{"oid":"`+ciOther+`"}`))
	state, err := (GitHub{Runner: runner, Dir: t.TempDir()}).DraftState(context.Background(), 7)
	if err != nil {
		t.Fatalf("DraftState() error = %v", err)
	}
	if !state.Merged || state.MergedBy != "octo" || state.MergeCommit != ciOther || state.HeadCommit != ciCommit || state.Draft || state.MergedAt.IsZero() {
		t.Errorf("DraftState() = %#v", state)
	}
	viewed := runner.matching("pr view 7")
	if len(viewed) != 1 || !strings.Contains(strings.Join(viewed[0], " "), "isDraft") || !strings.Contains(strings.Join(viewed[0], " "), "mergedBy") {
		t.Errorf("pr view calls = %v, want one asking for isDraft and mergedBy", viewed)
	}
}

func TestDraftStateRefusesAnAnswerAboutAnotherRequest(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	runner.reply("pr view 7", draftView(8, "OPEN", true, ""))
	if _, err := (GitHub{Runner: runner, Dir: t.TempDir()}).DraftState(context.Background(), 7); err == nil {
		t.Error("an answer about pull request 8 was read as pull request 7's")
	}
}

func TestMarkReadyAsksGitHubToMarkTheRequestReady(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	if err := (GitHub{Runner: runner, Dir: t.TempDir()}).MarkReady(context.Background(), 7); err != nil {
		t.Fatalf("MarkReady() error = %v", err)
	}
	asked := runner.matching("pr ready 7")
	if len(asked) != 1 || contains(asked[0], "--undo") {
		t.Errorf("pr ready calls = %v, want one without --undo", asked)
	}

	refused := ciRunner()
	refused.reply("pr ready 7", execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "error connecting to api.github.com\n"})
	if err := (GitHub{Runner: refused, Dir: t.TempDir()}).MarkReady(context.Background(), 7); err == nil || !strings.Contains(err.Error(), "error connecting") {
		t.Errorf("MarkReady() on an outage error = %v, want GitHub's own words", err)
	}
}

func TestReturnToDraftUndoesReadyAndConfirmsGitHubShowsADraft(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	runner.reply("pr list", execution.ProcessResult{Status: succeeded, Stdout: `[{"number":7,"url":"https://example.invalid/pull/7","state":"OPEN"}]`})
	runner.reply("pr view 7", draftView(7, "OPEN", false, ""))
	runner.replyAfter("pr view 7", 1, draftView(7, "OPEN", true, ""))
	if err := (GitHub{Runner: runner, Dir: t.TempDir()}).ReturnToDraft(context.Background(), ciBranch); err != nil {
		t.Fatalf("ReturnToDraft() error = %v", err)
	}
	undone := runner.matching("pr ready 7")
	if len(undone) != 1 || !contains(undone[0], "--undo") {
		t.Errorf("pr ready calls = %v, want one with --undo", undone)
	}
	if viewed := runner.matching("pr view 7"); len(viewed) != 2 {
		t.Errorf("pr view calls = %d, want a reading before and one after", len(viewed))
	}
}

func TestReturnToDraftFailsWhereGitHubStillShowsItReady(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	runner.reply("pr list", execution.ProcessResult{Status: succeeded, Stdout: `[{"number":7,"url":"https://example.invalid/pull/7","state":"OPEN"}]`})
	runner.reply("pr view 7", draftView(7, "OPEN", false, ""))
	err := (GitHub{Runner: runner, Dir: t.TempDir()}).ReturnToDraft(context.Background(), ciBranch)
	if err == nil || !strings.Contains(err.Error(), "still shows pull request 7 ready") {
		t.Fatalf("ReturnToDraft() error = %v, want the request still shown ready", err)
	}
}

func TestReturnToDraftLeavesADraftAndANoRequestBranchAlone(t *testing.T) {
	t.Parallel()

	draft := ciRunner()
	draft.reply("pr list", execution.ProcessResult{Status: succeeded, Stdout: `[{"number":7,"url":"https://example.invalid/pull/7","state":"OPEN"}]`})
	draft.reply("pr view 7", draftView(7, "OPEN", true, ""))
	if err := (GitHub{Runner: draft, Dir: t.TempDir()}).ReturnToDraft(context.Background(), ciBranch); err != nil {
		t.Fatalf("ReturnToDraft() of a draft error = %v", err)
	}
	if asked := draft.matching("pr ready"); len(asked) != 0 {
		t.Errorf("a draft was asked to return to draft: %v", asked)
	}

	none := ciRunner()
	none.reply("pr list", execution.ProcessResult{Status: succeeded, Stdout: "[]"})
	if err := (GitHub{Runner: none, Dir: t.TempDir()}).ReturnToDraft(context.Background(), ciBranch); err != nil {
		t.Fatalf("ReturnToDraft() with no request error = %v", err)
	}
	if asked := none.matching("pr "); len(asked) != 1 {
		t.Errorf("calls for a branch with no request = %v, want the listing alone", asked)
	}
}
