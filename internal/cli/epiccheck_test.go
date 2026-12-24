package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epiccheck"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// checkingCLIRunner is a provider session that answers the text given.
type checkingCLIRunner struct {
	commands []execution.Command
	text     string
}

func (r *checkingCLIRunner) Run(_ context.Context, command execution.Command, observe execution.OutputObserver) (execution.ProcessResult, error) {
	r.commands = append(r.commands, command)
	for _, line := range []string{`{"type":"thread.started","thread_id":"check-session"}`, `{"type":"item.completed","item":{"type":"agent_message","text":` + strconvQuote(r.text) + `}}`, `{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}`} {
		observe(execution.Output{Stream: execution.StreamStdout, Text: line})
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded}, nil
}

func strconvQuote(text string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(text, `\`, `\\`), `"`, `\"`) + `"`
}

// The check is a new read-only session of the reviewer's, its cost is recorded
// under its own identifier, and what it answered is kept in its log, where a
// restart looks it up; an answer that cannot be read is kept as never sent.
func TestTheCheckOfTheWholeEpicIsANewReadOnlyReviewerSession(t *testing.T) {
	t.Parallel()
	cfg := answeringConfig()
	if epicChecksFrom(components{config: cfg, branchReviews: &runstate.BranchReviewStore{}}) != nil {
		t.Fatal("a project with no reviewer makes checks")
	}
	binary := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg.Providers = map[string]backend.ProviderPlugin{string(domain.BackendCodex): {Binary: binary}}
	cfg.Accounts = isolatedReviewingAccounts()
	cfg.Agents["reviewer"] = config.AgentConfig{Role: domain.RoleReviewer, Backend: domain.BackendCodex, Model: "gpt-6.1-sol", Account: "reviewing"}
	root := t.TempDir()
	spends, err := runstate.NewSpendStore(root, cfg.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	reviews, err := runstate.NewBranchReviewStore(root, cfg.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		text   string
		looked epicprogress.Looked
	}{
		{`{"findings":[{"asks":"it","answer":"met","says":"the test"}]}`, epicprogress.Found},
		{"I could not decide.", epicprogress.NotSent},
	} {
		cli := &checkingCLIRunner{text: test.text}
		checks := epicChecks{components{config: cfg, repository: t.TempDir(), stateRoot: root, spend: spends, branchReviews: reviews}, cli, nil}
		id, err := runstate.NewBranchReviewID()
		if err != nil {
			t.Fatal(err)
		}
		if _, looked, _ := checks.lookUp(id); looked != epicprogress.NotSent {
			t.Fatalf("a check never sent looks up as %v", looked)
		}
		var line runstate.Spend
		says, err := checks.judge(context.Background(), epiccheck.Request{ID: id, System: "check it", Prompt: "the epic"}, func(recorded runstate.Spend) { line = recorded })
		if (err == nil) != (test.looked == epicprogress.Found) {
			t.Fatalf("%q: %v", test.text, err)
		}
		args := cli.commands[0].Args
		if slices.Contains(args, "resume") || !strings.Contains(strings.Join(args, "\n"), `default_permissions="yoyodyne-read-only-`) {
			t.Errorf("the session may write, or continues another: %v", args)
		}
		if line.Role != domain.RoleReviewer || line.BranchReviewID != id || line.AccountAlias != "reviewing" {
			t.Errorf("the cost line is %+v", line)
		}
		assertCodexHomeUnder(t, cli.commands[0], root)
		kept, looked, err := checks.lookUp(id)
		if err != nil || looked != test.looked || kept != says || test.looked == epicprogress.Found && !strings.Contains(says, `"session":"check-session"`) {
			t.Fatalf("%q looks up as %v, %q, %v; answered %q", test.text, looked, kept, err, says)
		}
	}
}

// A member is given with the commit its change landed as and its review, and
// every session that wrote or reviewed it; one whose change waits on a person is
// given with its approved head.
func TestAMemberIsGivenWithItsChangeItsReviewAndItsSessions(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	failed := runstate.State{RunID: "run-1", StartedAt: at, ProviderSessionID: "dev-1", ReviewSessionID: "rev-1"}
	merged := runstate.State{RunID: "run-2", StartedAt: at.Add(time.Hour), ProviderSessionID: "dev-2", ReviewSessionID: "rev-2",
		Status: runstate.StatusSucceeded, ReviewDecision: runstate.ReviewApprove, ReviewSummary: "it does it",
		PullRequest: &runstate.PullRequest{Number: 3, HeadCommit: "head2", MergeCommit: "merge2", Merged: true}}
	member, handed := memberOf("yoyodyne-ep.1", "the first thing", []runstate.State{failed, merged})
	if !merged.Discharges() {
		t.Fatal("the fixture run does not discharge its item")
	}
	if handed || member.Change != "merge2" || !strings.Contains(member.Review, "it does it") || strings.Join(member.Sessions, ",") != "dev-1,rev-1,dev-2,rev-2" {
		t.Fatalf("merged: %+v, handed %t", member, handed)
	}
	// Squashed or rebased on the forge outside the harness: the commit the
	// forge names is the change, not the head the target never took.
	merged.PullRequest.MergeCommit, merged.PullRequest.ForgeMergeCommit = "", "squash2"
	if member, handed := memberOf("yoyodyne-ep.1", "", []runstate.State{merged}); handed || member.Change != "squash2" {
		t.Fatalf("merged on the forge: %+v, handed %t", member, handed)
	}
	merged.PullRequest.ForgeMergeCommit, merged.PullRequest.Merged = "", false
	if member, handed := memberOf("yoyodyne-ep.1", "", []runstate.State{merged}); !handed || member.Change != "head2" {
		t.Fatalf("handed over: %+v, handed %t", member, handed)
	}
	// An approved head a person fast-forwarded onto the target by hand, with no
	// pull request, is given as the change.
	merged.PullRequest, merged.ReviewBaseCommit, merged.ReviewHeadCommit = nil, "base3", "head3"
	if member, handed := memberOf("yoyodyne-ep.1", "", []runstate.State{merged}); handed || member.Change != "head3" {
		t.Fatalf("merged by hand: %+v, handed %t", member, handed)
	}
}

// A check begun on a commit older than a member's landed change, while the epic
// looked done before that member landed, is not resumed there: a new check reads
// the target branch, which holds the change. One begun on a commit that holds
// every member's change is resumed as it was.
func TestACheckBegunBeforeAMembersChangeLandedReadsTheTargetAgain(t *testing.T) {
	t.Parallel()
	repository := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repository}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "--quiet", "--initial-branch=main")
	git("-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "--quiet", "--allow-empty", "-m", "before the member landed")
	older := git("rev-parse", "HEAD")
	git("-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "--quiet", "--allow-empty", "-m", "the member's change")
	landed := git("rev-parse", "HEAD")
	if err := os.MkdirAll(filepath.Join(repository, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, ".beads", "issues.jsonl"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	operator, err := epicscope.ForOperator(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 21, 23, 45, 0, 0, time.UTC)
	started, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", From: "terminal", Description: "Do it.", Members: []string{"yoyodyne-ep.1"}}, at)
	if err != nil {
		t.Fatal(err)
	}
	store, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	run := recordedRun(t, store, runstate.StatusSucceeded, "yoyodyne-ep.1", at.Add(time.Hour))
	run.ReviewDecision, run.ReviewSummary = runstate.ReviewApprove, "it does it"
	// An approved head brought onto the target branch, read as the member's change.
	run.ReviewBaseCommit, run.ReviewHeadCommit = older, landed
	saveRun(t, store, run)
	if !run.Discharges() {
		t.Fatal("the fixture run does not discharge its item")
	}
	progress, err := epicprogress.Open(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	naming := epicprogress.Of(started.Epic)
	begin := func(id, commit string) {
		t.Helper()
		// The checks are reserved and the harness stopped before they gave a result.
		_, err := progress.CallWhileOpen(naming, epicprogress.ChecksRun(id, commit), "the project's checks on commit "+commit,
			func() (string, epicprogress.Looked, error) { return "", epicprogress.NotSent, nil },
			func() (string, error) { return "", epiccheck.ErrChecksStopped })
		if !errors.Is(err, epiccheck.ErrChecksStopped) {
			t.Fatalf("begin the check: %v", err)
		}
	}
	cfg := config.Config{}
	cfg.Product.ID = "yoyodyne"
	checks := epicChecks{components{config: cfg, repository: repository, stateRoot: root, store: store}, execution.OSProcessRunner{}, nil}

	begin("review-old", older)
	given, id, err := checks.given(context.Background(), started.Epic, nil)
	if err != nil {
		t.Fatal(err)
	}
	if id == "review-old" || !slices.Equal(given.Commits, []string{landed}) {
		t.Fatalf("resumed check %s reading %v, want a new check reading %s", id, given.Commits, landed)
	}

	begin("review-new", landed)
	given, id, err = checks.given(context.Background(), started.Epic, nil)
	if err != nil {
		t.Fatal(err)
	}
	if id != "review-new" || !slices.Equal(given.Commits, []string{landed}) {
		t.Fatalf("check %s reading %v, want review-new resumed on %s", id, given.Commits, landed)
	}
}

// Every child an item holds is listed after it, at any depth, each once.
func TestTheChildrenOfAMemberAreGivenAfterIt(t *testing.T) {
	t.Parallel()
	children := map[string][]string{"ep.2": {"ep.2.2", "ep.2.1"}, "ep.2.1": {"ep.2.1.1", "ep.2"}}
	if got := strings.Join(descendants("ep.2", children, map[string]bool{}), ","); got != "ep.2.1,ep.2.1.1,ep.2.2" {
		t.Fatalf("descendants = %s", got)
	}
}

// An environment that passed where the harness runs the declared checks, in a run
// of an item the operator took out of the epic or of a child it holds, is still
// given as proof of a person's step, naming the item taken out; an item put back
// is a member and is not read again here, and an item with no such pass gives
// nothing.
func TestAPassRecordedByAnItemTakenOutOfTheEpicIsStillGiven(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 6, 7, 10, 0, 0, time.UTC)
	browser := runstate.EnvironmentCheck{Name: "dashboard browser", Result: runstate.EnvironmentPassed, Where: "harness", Machine: true, StartedAt: at, DurationMilliseconds: 1000}
	ranWith := func(item string, checks ...runstate.EnvironmentCheck) string {
		run := recordedRun(t, store, runstate.StatusSucceeded, item, at)
		run.Environments = checks
		saveRun(t, store, run)
		return run.RunID
	}
	removed := ranWith("ep.5", browser)
	child := ranWith("ep.5.1", browser)
	ranWith("ep.3", runstate.EnvironmentCheck{Name: "dashboard browser", Result: runstate.EnvironmentFailed, Where: "harness", StartedAt: at})
	ranWith("ep.2", browser)
	epic := epicscope.Epic{
		Members: []epicscope.Member{{WorkItemID: "ep.2"}},
		Removed: []epicscope.Removal{{WorkItemID: "ep.5"}, {WorkItemID: "ep.3"}, {WorkItemID: "ep.2"}, {WorkItemID: "ep.5"}},
	}
	checks := epicChecks{components{store: store}, nil, nil}
	var given epiccheck.Given
	if err := checks.takenOutEnvironments(epic, map[string][]string{"ep.5": {"ep.5.1"}}, &given); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, passed := range given.Environments {
		got = append(got, passed.Run+" "+passed.WorkItemID+" "+passed.TakenOut)
	}
	if want := []string{removed + " ep.5 ep.5", child + " ep.5.1 ep.5"}; !slices.Equal(got, want) {
		t.Fatalf("the passes given are %q, want %q", got, want)
	}
	var none epiccheck.Given
	if err := checks.takenOutEnvironments(epicscope.Epic{Removed: []epicscope.Removal{{WorkItemID: "ep.3"}}}, nil, &none); err != nil || len(none.Environments) != 0 {
		t.Fatalf("an item taken out with no pass gives %+v, %v", none.Environments, err)
	}
}

// Once the most sessions allowed for one check ended without answering, the
// budget refuses another, no session is started, and the check looks up as one
// whose result cannot be known.
func TestACheckStopsBeingSentAfterTheSessionsItIsAllowed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	reviews, err := runstate.NewBranchReviewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	id, err := runstate.NewBranchReviewID()
	if err != nil {
		t.Fatal(err)
	}
	for sequence := uint64(1); sequence <= maxCheckFailures; sequence++ {
		event, err := execution.NewEvent(id, sequence, time.Now(), execution.EventReviewCompleted, epicCheckSource, ended{Refused: "it failed", Failed: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := reviews.AppendEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	cli := &checkingCLIRunner{text: "{}"}
	checks := epicChecks{components{config: answeringConfig(), stateRoot: root, branchReviews: reviews}, cli, nil}
	if _, err := checks.judge(context.Background(), epiccheck.Request{ID: id}, nil); err == nil || len(cli.commands) != 0 {
		t.Fatalf("a session past the limit: %v, %d started", err, len(cli.commands))
	}
	if _, looked, _ := checks.lookUp(id); looked != epicprogress.CannotTell {
		t.Fatalf("it looks up as %v", looked)
	}
}

// A landed attempt gives its generation's check results where the generation's
// own candidate is what landed and its checks finished; a candidate the forge
// combined into another commit, or checks that ended with a problem, give none.
func TestALandedMergeQueueCandidateGivesItsCheckResults(t *testing.T) {
	t.Parallel()
	finished := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	checks := runstate.NewMergeQueueCheckConfiguration([]string{"make test", "make vet"})
	generation := runstate.MergeQueueGeneration{Number: 2, Candidate: "cand2", Checks: checks, CheckRun: &runstate.MergeQueueCheckEvidence{FinishedAt: &finished,
		Results: []runstate.MergeQueueCheckResult{{Command: "make test", Passed: true}, {Command: "make vet", ExitCode: 1, Status: "exited", FailingTests: "TestA in a_test.go"}}}}
	landing := func(commit string) runstate.MergeQueueLanding {
		return runstate.MergeQueueLanding{Attempts: []runstate.MergeQueuePromotionAttempt{{Number: 1, Generation: 1}, {Number: 2, Generation: 2, Landed: &runstate.MergeQueueLanded{Commit: commit}}}}
	}
	got := queuedOf(landing("cand2"), []runstate.MergeQueueGeneration{{Number: 1, Candidate: "cand1"}, generation})
	if len(got) != 1 || got[0].Commit != "cand2" || got[0].CheckSet != checks.Digest || !got[0].At.Equal(finished) || len(got[0].Checks) != 2 ||
		got[0].Checks[0].Outcome != runstate.MainCheckPassed || got[0].Checks[1].Outcome != runstate.MainCheckFailed || got[0].Checks[1].Detail != "TestA in a_test.go" {
		t.Fatalf("landed as its candidate it gives %+v", got)
	}
	if got := queuedOf(landing("forge-merge"), []runstate.MergeQueueGeneration{generation}); len(got) != 0 {
		t.Fatalf("combined by the forge it gives %+v", got)
	}
	generation.CheckRun.Problem = "the stage was stopped"
	if got := queuedOf(landing("cand2"), []runstate.MergeQueueGeneration{generation}); len(got) != 0 {
		t.Fatalf("with a problem it gives %+v", got)
	}
}

// An environment's test covers what the path check running the same command
// lists, which is how the check of the whole epic tells whether a pass on an
// earlier commit stands for the one it reads; one no path check runs covers
// nothing it can name.
func TestAnEnvironmentsTestCoversWhatThePathCheckRunningItLists(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		Environments: []config.Environment{{Name: "dashboard browser", Test: "make dashboard-browser"}, {Name: "phone", Test: "make phone"}},
		PathChecks:   []config.PathCheck{{Command: "make adoption", Paths: "scripts/walk-adoption.paths"}, {Command: "make dashboard-browser", Paths: "scripts/dashboard-browser.paths"}},
	}
	got := environmentTestPaths(cfg)
	if len(got) != 1 || got["dashboard browser"] != "scripts/dashboard-browser.paths" {
		t.Errorf("the tests cover %v", got)
	}
}

// The check of the whole epic runs an environment's test by its declared name; an
// environment the project no longer declares could not run, and nothing is
// started for it.
func TestAnEnvironmentNoLongerDeclaredCouldNotRunForTheCheck(t *testing.T) {
	t.Parallel()
	checks := epicChecks{components{config: config.Config{Environments: []config.Environment{{Name: "dashboard browser", Test: "make dashboard-browser"}}}}, nil, nil}
	ended, output, err := checks.testEnvironment(context.Background(), "abc1234", "phone")
	if err != nil || ended.Outcome != runstate.MainCheckCouldNotRun || ended.Detail != "the project no longer declares this environment, so there is no test to run" || output != "" {
		t.Fatalf("an undeclared environment's test ended %+v, %q, %v", ended, output, err)
	}
}

// An idle pull asking whether a check of the whole epic is owed does not build
// the whole standing, which reads every run record: not while a check that did
// not pass owes its correction, and not while a passed check stands. The standing
// is built only where the epic's own records say a check may be owed, here every
// member handing its change over with no check made yet.
func TestAnIdlePullDecidesNoEpicCheckWithoutTheWholeStanding(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	operator, err := epicscope.ForOperator(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	started, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", From: "terminal", Members: []string{"yoyodyne-ep.1", "yoyodyne-ep.2"}}, at)
	if err != nil {
		t.Fatal(err)
	}
	store, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	// History of other work, which an idle pull has no reason to read.
	for index := 0; index < 200; index++ {
		saveRun(t, store, recordedRun(t, store, runstate.StatusSucceeded, fmt.Sprintf("yoyodyne-other.%d", index), at.Add(-time.Duration(index)*time.Hour)))
	}
	heads := map[string]string{"yoyodyne-ep.1": strings.Repeat("a", 40), "yoyodyne-ep.2": strings.Repeat("b", 40)}
	for number, member := range []string{"yoyodyne-ep.1", "yoyodyne-ep.2"} {
		run := recordedRun(t, store, runstate.StatusSucceeded, member, at.Add(time.Hour))
		run.ReviewDecision = runstate.ReviewApprove
		run.PullRequest = &runstate.PullRequest{Remote: "origin", Branch: "yoyodyne/" + member + "/abcd", Number: 7 + number,
			URL: fmt.Sprintf("https://forge/pull/%d", 7+number), HeadCommit: heads[member]}
		run.PersonMerge = &runstate.PersonMerge{Number: 7 + number, Since: at.Add(time.Hour)}
		saveRun(t, store, run)
	}
	progress := func(checks ...epicprogress.Check) {
		t.Helper()
		directory := home.ProductDirectory(root, "yoyodyne")
		naming := epicprogress.Of(started.Epic)
		for name, content := range map[string]any{
			"epic-progress.json":       epicprogress.Progress{SchemaVersion: 1, ProductID: "yoyodyne", Entries: []epicprogress.Entry{{Naming: naming, BegunAt: at, Checks: checks}}},
			"epic-progress-begun.json": epicprogress.Begun{SchemaVersion: 1, ProductID: "yoyodyne", Namings: []epicprogress.Naming{naming}},
		} {
			encoded, err := json.Marshal(content)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(directory, name), encoded, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	built := 0
	checks := epicChecks{components{config: config.Config{Product: config.Product{ID: "yoyodyne"}}, stateRoot: root, store: store}, nil,
		func(context.Context, readmodel.Sources) readmodel.Standing { built++; return readmodel.Standing{} }}
	due := func(want int) {
		t.Helper()
		if owed, err := checks.due(context.Background()); err != nil || len(owed) != 0 {
			t.Fatalf("due = %v, %v", owed, err)
		}
		if built != want {
			t.Fatalf("the whole standing was built %d times, want %d", built, want)
		}
	}
	progress(epicprogress.Check{ID: "check-1", Commit: "abc", Found: epicprogress.FoundNotMet, At: at.Add(2 * time.Hour)})
	due(0)
	progress(epicprogress.Check{ID: "check-1", Commit: "abc " + heads["yoyodyne-ep.1"] + " " + heads["yoyodyne-ep.2"], Found: epicprogress.FoundAllMet, At: at.Add(2 * time.Hour)})
	due(0)
	progress()
	due(1)
}
