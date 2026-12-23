package publish

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// An annotated tag is listed once as its own object and once, peeled, as the
// commit it names; a lightweight tag names its commit directly.
func TestRemoteTagsReadsTheCommitEachTagNames(t *testing.T) {
	t.Parallel()
	tags := parseRemoteTags("aaaa\trefs/tags/v0.8.0\n" + askedCommit + "\trefs/tags/v0.8.0^{}\nbbbb\trefs/tags/v0.7.0\n\nnoise\n")
	if len(tags) != 2 {
		t.Fatalf("tags = %+v, want two", tags)
	}
	if tags[0] != (RemoteTag{Name: "v0.8.0", Commit: askedCommit, Object: "aaaa"}) || tags[1] != (RemoteTag{Name: "v0.7.0", Commit: "bbbb"}) {
		t.Fatalf("tags = %+v", tags)
	}
}

// The releases read leaves drafts out, and the release workflow's runs come
// back newest first.
func TestPublishedReleasesAndReleaseRuns(t *testing.T) {
	t.Parallel()
	runner := &scriptedRunner{}
	runner.reply("remote get-url", execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "https://example.invalid/acme/thing\n"})
	runner.reply("releases?per_page=100", execution.ProcessResult{Status: execution.ProcessSucceeded,
		Stdout: `[{"tag_name":"v0.8.0","draft":true},{"tag_name":"v0.7.0","draft":false}]`})
	runner.reply("workflows/release.yml/runs?head_sha="+askedCommit, execution.ProcessResult{Status: execution.ProcessSucceeded,
		Stdout: `[{"id":1,"status":"completed","conclusion":"cancelled","run_attempt":1,"created_at":"2026-12-18T15:00:00Z"},{"id":2,"status":"in_progress","conclusion":null,"run_attempt":1,"created_at":"2026-12-18T16:00:00Z"}]`})
	forge := GitHub{Runner: runner}
	published, err := forge.PublishedReleases(context.Background())
	if err != nil || published["v0.8.0"] || !published["v0.7.0"] {
		t.Fatalf("PublishedReleases() = %v, %v; want the draft left out", published, err)
	}
	runs, err := forge.ReleaseRuns(context.Background(), askedCommit)
	if err != nil || len(runs) != 2 || runs[0].ID != 2 || runs[0].Ended() || !runs[1].Ended() {
		t.Fatalf("ReleaseRuns() = %+v, %v; want the newest first", runs, err)
	}
	if !runs[1].CreatedAt.Equal(time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)) {
		t.Fatalf("created at = %s", runs[1].CreatedAt)
	}
}

// Running a release run again that has not ended cancels it first, and a
// refusal of the token's access is marked so the step can name the operator.
func TestRunReleaseAgainCancelsAnUnfinishedRunAndMarksARefusal(t *testing.T) {
	t.Parallel()
	runner := &scriptedRunner{}
	runner.reply("remote get-url", execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "https://example.invalid/acme/thing\n"})
	runner.reply("runs/9/force-cancel", execution.ProcessResult{Status: execution.ProcessSucceeded})
	runner.reply("runs/9 --jq", execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "completed\n"})
	runner.reply("runs/9/rerun", execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "HTTP 403: Resource not accessible by integration"})
	err := (GitHub{Runner: runner}).RunReleaseAgain(context.Background(), ReleaseRun{ID: 9, Status: "in_progress", Attempt: 1})
	if !errors.Is(err, ErrForgeAccessRefused) {
		t.Fatalf("RunReleaseAgain() = %v, want the access refusal marked", err)
	}
	if len(runner.matching("runs/9/force-cancel")) != 1 {
		t.Fatalf("calls = %v, want the run cancelled first", runner.commands)
	}
}
