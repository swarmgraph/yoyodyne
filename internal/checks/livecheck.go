package checks

// Running a factory's live check: the command its `release.live_check` names,
// asked whether a landed commit is live (docs/designs/director.md, section 8).
//
// It is launched here, beside every other command a project configures, so the
// environment it starts with and the way it is stopped are the ones checks
// already have. It differs from a declared check in three ways the design sets:
// it runs without a shell, from a temporary folder of its own rather than a
// checkout, and its exit code has three meanings rather than two.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// LiveCheckTimeLimit is how long one live check may run.
const LiveCheckTimeLimit = 60 * time.Second

// LiveCheckCommitVariable names the landed commit in the live check's
// environment.
const LiveCheckCommitVariable = "YOYO_COMMIT"

// liveCheckOutputBytes is how much of what a failed check printed is kept to
// say why it failed.
const liveCheckOutputBytes = 1 << 10

// LiveCheckOutcome is what one live check said.
type LiveCheckOutcome string

const (
	// LiveCheckLive is exit 0: the commit, or a later one, is live.
	LiveCheckLive LiveCheckOutcome = "live"
	// LiveCheckNotYet is exit 1: it is not live yet.
	LiveCheckNotYet LiveCheckOutcome = "not_yet"
	// LiveCheckFailed is anything else: another exit code, a command that
	// could not start, or one stopped at its time limit.
	LiveCheckFailed LiveCheckOutcome = "failed"
)

// LiveCheckResult is the outcome and, for a failed check, why.
type LiveCheckResult struct {
	Outcome LiveCheckOutcome
	Detail  string
}

// LiveCheck is one live check to run.
type LiveCheck struct {
	// Command is the program and its arguments. A program named by a relative
	// path, such as scripts/is-live, is found in Repository, because the check
	// runs from a temporary folder where a relative path would name nothing; a
	// bare name is looked up on the search path.
	Command    []string
	Repository string
	Commit     string
	// TimeLimit is LiveCheckTimeLimit where it is zero.
	TimeLimit time.Duration
}

// RunLiveCheck runs one live check through runner and says what it answered.
// It never returns an error: everything that goes wrong is a failed check,
// which is one of the answers the caller gives.
func RunLiveCheck(ctx context.Context, runner execution.ProcessRunner, check LiveCheck) LiveCheckResult {
	if len(check.Command) == 0 || strings.TrimSpace(check.Command[0]) == "" {
		return LiveCheckResult{Outcome: LiveCheckFailed, Detail: "no live check command is configured"}
	}
	if strings.TrimSpace(check.Commit) == "" {
		return LiveCheckResult{Outcome: LiveCheckFailed, Detail: "no landed commit to ask about"}
	}
	limit := check.TimeLimit
	if limit <= 0 {
		limit = LiveCheckTimeLimit
	}
	program := check.Command[0]
	if !filepath.IsAbs(program) && strings.ContainsRune(program, filepath.Separator) {
		program = filepath.Join(check.Repository, program)
	}
	// A folder of the check's own, made fresh and removed afterwards, so
	// whatever it writes beside itself is gone with it and two checks never
	// share one.
	folder, remove, err := liveCheckFolder()
	if err != nil {
		return LiveCheckResult{Outcome: LiveCheckFailed, Detail: fmt.Sprintf("could not make a temporary folder for the live check: %v", err)}
	}
	defer remove()

	environment := execution.ExplicitEnvironment(nil)
	environment = append(environment, "TMPDIR="+folder, LiveCheckCommitVariable+"="+check.Commit)
	result, err := runner.Run(ctx, execution.Command{
		Name:    program,
		Args:    append([]string(nil), check.Command[1:]...),
		Dir:     folder,
		Env:     environment,
		Timeout: limit,
	}, nil)
	switch {
	case err != nil:
		return LiveCheckResult{Outcome: LiveCheckFailed, Detail: fmt.Sprintf("the live check %s could not be run: %v", program, err)}
	case result.Status == execution.ProcessTimedOut:
		return LiveCheckResult{Outcome: LiveCheckFailed, Detail: fmt.Sprintf("the live check %s was stopped after its %s time limit", program, limit)}
	case result.Status == execution.ProcessSucceeded && result.ExitCode == 0:
		return LiveCheckResult{Outcome: LiveCheckLive}
	case result.Status == execution.ProcessFailed && result.ExitCode == 1:
		return LiveCheckResult{Outcome: LiveCheckNotYet}
	}
	detail := fmt.Sprintf("the live check %s ended %s with exit code %d, which is neither 0 (live) nor 1 (not yet)", program, result.Status, result.ExitCode)
	if said := lastBytes(strings.TrimSpace(result.Stderr+"\n"+result.Stdout), liveCheckOutputBytes); said != "" {
		detail += "; it printed: " + said
	}
	return LiveCheckResult{Outcome: LiveCheckFailed, Detail: detail}
}

// liveCheckFolder makes a folder of the check's own in the system temporary
// folder, through the pinned root every harness write in it goes through, and
// returns its path and what removes it through the same root.
func liveCheckFolder() (string, func(), error) {
	temporary, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return "", nil, fmt.Errorf("find the temporary folder: %w", err)
	}
	root, err := repowrite.OpenPinnedRoot(temporary)
	if err != nil {
		return "", nil, fmt.Errorf("open the temporary folder: %w", err)
	}
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		root.Close()
		return "", nil, err
	}
	directory := "yoyo-live-check-" + hex.EncodeToString(suffix)
	created, err := root.CreateDirectory(directory)
	if err != nil {
		root.Close()
		return "", nil, err
	}
	created.Close()
	remove := func() {
		// Best effort: what is left is one folder of the check's own.
		_ = root.RemoveAll(directory)
		_ = root.Close()
	}
	return filepath.Join(temporary, directory), remove, nil
}

func lastBytes(text string, limit int) string {
	text = strings.TrimSpace(text)
	if len(text) <= limit {
		return text
	}
	return "..." + text[len(text)-limit:]
}
