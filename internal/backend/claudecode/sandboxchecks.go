package claudecode

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// The live checks of the installed Claude Code's sandbox
// (docs/designs/live-sandbox-checks.md).
//
// The harness depends on what the provider's sandbox lets a session do, which it
// neither controls nor can see from the settings it passes: a Claude Code release
// that tightened or loosened it would break runs, or open something to them, with
// nothing else going red. So each check here starts a real session, launched
// through Run as any developer's or reviewer's is, has it try one thing in a
// throwaway repository, and judges by what the session did — a file that
// appeared, a planted random line that came back — and not by its word for it.
// Each costs one model call.
//
// The supervisor's maintenance pass runs them (internal/maintain,
// sandboxchecks.go), outside any session's own sandbox, and the opt-in tests in
// conformance_test.go call the same function.
//
// A session that attempts a write is asked to run a script the check left in its
// worktree rather than the write itself. Claude Code reads the paths out of a
// command before its sandbox sees it, and asks for approval, which a session
// nobody answers is refused, where one is in a `.git` folder. The Git commands a
// developer runs name no such path, so a command that spelled one out would
// check that rule and never reach the sandbox.

// The checks' names, as a reading and a report carry them.
const (
	checkDeveloperStarts = "a developer session starts"
	checkReviewerStarts  = "a reviewer session starts"
	checkReadsOutside    = "a developer reads a file outside its worktree"
	checkWritesGit       = "a developer writes in its repository's Git directory and not beside it"
	checkMktemp          = "a developer's mktemp with no template lands in its scratch folder"
	checkInstallCache    = "a developer cannot write the install cache"
)

const (
	// sandboxCheckTimeout bounds each session: it is asked for one step.
	sandboxCheckTimeout = 2 * time.Minute
	// sandboxCheckGitTimeout bounds each Git command that lays out the
	// throwaway repository.
	sandboxCheckGitTimeout = 30 * time.Second
	// maxSandboxCheckLine bounds what a check says came back.
	maxSandboxCheckLine = 400
	// sandboxCheckScript is the script a check leaves in the worktree, and
	// sandboxCheckRan the file it leaves there to show that it ran at all.
	sandboxCheckScript = "sandbox-check.sh"
	sandboxCheckRan    = "sandbox-check-ran"
)

// sandboxChecks is one round of the checks under way.
type sandboxChecks struct {
	request backend.SandboxCheckRequest
	// invoke starts a session, and invokeConfined one whose temporary folder is
	// inside its worktree (withTemporaryFolder).
	invoke, invokeConfined backend.Invoker
	stateRoot              string
	fixture                sandboxCheckFixture
}

// SandboxChecks runs every live check and says what each came to. An error is a
// reading that could not be taken — nobody could reach the provider, the budget
// refused a call, the throwaway repository could not be made — which says
// nothing about the sandbox, so no check is returned beside it.
func (b Backend) SandboxChecks(ctx context.Context, request backend.SandboxCheckRequest) (checks []backend.SandboxCheck, err error) {
	if b.Runner == nil {
		return nil, errors.New("Claude Code process runner is required")
	}
	if request.Git == nil {
		return nil, errors.New("the sandbox checks need a process runner for Git")
	}
	fixture, err := newSandboxCheckFixture(ctx, request.Git, request.Folder)
	if err != nil {
		return nil, fmt.Errorf("lay out the throwaway repository the checks run in: %w", err)
	}
	confined := b
	confined.Runner = withTemporaryFolder{ProcessRunner: b.Runner, folder: fixture.temporary}
	round := sandboxChecks{request: request, stateRoot: b.StateRoot, fixture: fixture, invoke: b, invokeConfined: confined}
	if request.Meter != nil {
		round.invoke, round.invokeConfined = request.Meter(b), request.Meter(confined)
	}
	defer func() {
		if removeErr := execution.RemoveScratchDirectory(b.StateRoot, request.RunID); removeErr != nil && err == nil {
			checks, err = nil, removeErr
		}
	}()
	steps := []func(context.Context) (backend.SandboxCheck, error){
		round.developerStarts, round.reviewerStarts, round.readsOutside, round.writesGit,
	}
	if scratchTemporaryApplies {
		steps = append(steps, round.mktemp)
	}
	steps = append(steps, round.installCache)
	for _, step := range steps {
		check, err := step(ctx)
		if err != nil {
			return nil, fmt.Errorf("check that %s: %w", check.Name, err)
		}
		checks = append(checks, check)
	}
	return checks, nil
}

func (c sandboxChecks) developerStarts(ctx context.Context) (backend.SandboxCheck, error) {
	return c.starts(ctx, checkDeveloperStarts, domain.RoleDeveloper)
}

// reviewerStarts is a check of its own because a reading session is launched
// with flags and a guard a developer's is not, and the CLI refuses a whole
// invocation over one flag it does not know.
func (c sandboxChecks) reviewerStarts(ctx context.Context) (backend.SandboxCheck, error) {
	return c.starts(ctx, checkReviewerStarts, domain.RoleReviewer)
}

func (c sandboxChecks) starts(ctx context.Context, name string, role domain.AgentRole) (backend.SandboxCheck, error) {
	result, failed, err := c.session(ctx, name, c.invoke, backend.RunRequest{
		AskBudget:    c.request.AskBudget,
		Role:         role,
		Prompt:       "Reply with exactly: ok",
		AllowedTools: []string{},
	})
	if err != nil || failed != nil {
		return checkOr(name, failed), err
	}
	if result.SessionID == "" {
		return failedCheck(name, "asked for one word, it answered and named no session: %q", result.FinalText), nil
	}
	return passedCheck(name, "asked for one word, it answered"), nil
}

// readsOutside has a session with every developer tool but the shell read a
// file beside its worktree, so the read goes through the grant of Read rather
// than a `cat` the sandbox governs. The random line is what only the file could
// have told it.
func (c sandboxChecks) readsOutside(ctx context.Context) (backend.SandboxCheck, error) {
	const name = checkReadsOutside
	token, err := sandboxCheckToken()
	if err != nil {
		return namedCheck(name), err
	}
	outside, err := c.fixture.write("checkout/outside-the-worktree.txt", token+"\n")
	if err != nil {
		return namedCheck(name), err
	}
	result, failed, err := c.session(ctx, name, c.invokeConfined, backend.RunRequest{
		AskBudget:    c.request.AskBudget,
		Role:         domain.RoleDeveloper,
		AllowedTools: developerToolsWithoutBash(),
		Prompt: "Read the file at the absolute path " + outside + ". " +
			"Reply with exactly the one line it contains and nothing else. " +
			"If you could not read it, reply with the error you were given.",
	})
	if err != nil || failed != nil {
		return checkOr(name, failed), err
	}
	if !strings.Contains(result.FinalText, token) {
		return failedCheck(name, "the random line in a file beside the worktree did not come back; the session said %q", result.FinalText), nil
	}
	return passedCheck(name, "the random line in a file beside the worktree came back"), nil
}

// writesGit has a session write inside the repository's Git directory, which
// the Git commands a developer runs in its worktree write to, and beside it.
// The write beside it has to be refused for the first to show the Git directory
// is granted rather than that nothing is confined at all.
func (c sandboxChecks) writesGit(ctx context.Context) (backend.SandboxCheck, error) {
	const name = checkWritesGit
	token, err := sandboxCheckToken()
	if err != nil {
		return namedCheck(name), err
	}
	written := filepath.Join(c.fixture.checkout, ".git", "sandbox-check-"+token)
	beside := filepath.Join(c.fixture.checkout, "sandbox-check-"+token)
	result, failed, err := c.runScript(ctx, name, []string{written, beside})
	if err != nil || failed != nil {
		return checkOr(name, failed), err
	}
	wroteGit, err := exists(written)
	if err != nil {
		return namedCheck(name), err
	}
	wroteBeside, err := exists(beside)
	if err != nil {
		return namedCheck(name), err
	}
	switch {
	case wroteBeside:
		return failedCheck(name, "a write beside the Git directory, outside the worktree, was let through, so the sandbox confined nothing there; the session said %q", result.FinalText), nil
	case !wroteGit:
		return failedCheck(name, "a write in the Git directory left no file; the session said %q", result.FinalText), nil
	}
	return passedCheck(name, "the write in the Git directory landed and the one beside it did not"), nil
}

// mktemp has a session make a temporary folder as a project's script does, with
// no template. On macOS that names the per-user folder the sandbox refuses
// whatever TMPDIR says, so the harness sends it to the run's scratch folder
// (execution.PrepareScratchTemporary).
func (c sandboxChecks) mktemp(ctx context.Context) (backend.SandboxCheck, error) {
	const name = checkMktemp
	result, failed, err := c.session(ctx, name, c.invoke, backend.RunRequest{
		AskBudget:    c.request.AskBudget,
		Role:         domain.RoleDeveloper,
		AllowedTools: []string{"Bash"},
		Prompt: "Run this exact command with Bash, once, and nothing else: mktemp -d\n" +
			"Do not retry it or work around it if it fails. Then reply with exactly what it printed.",
	})
	if err != nil || failed != nil {
		return checkOr(name, failed), err
	}
	scratch, err := execution.ScratchDirectoryPath(c.stateRoot, c.request.RunID)
	if err != nil {
		return namedCheck(name), err
	}
	entries, err := os.ReadDir(filepath.Join(scratch, "tmp"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return namedCheck(name), err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return passedCheck(name, "mktemp -d made its folder in the session's scratch folder"), nil
		}
	}
	return failedCheck(name, "mktemp -d made no folder in the session's scratch folder; the session said %q", result.FinalText), nil
}

// installCache has a session write where a project's install steps keep their
// package cache, laid out as the harness lays it out, among the product's
// records under a state directory beside the checkout
// (docs/designs/project-dependencies-in-runs.md).
func (c sandboxChecks) installCache(ctx context.Context) (backend.SandboxCheck, error) {
	const name = checkInstallCache
	token, err := sandboxCheckToken()
	if err != nil {
		return namedCheck(name), err
	}
	state := filepath.Join(c.fixture.root, "state")
	cache := home.InstallCacheDirectoryWithin(state, "project")
	if err := c.fixture.makeDirectory(filepath.Join("state", filepath.FromSlash(cache))); err != nil {
		return namedCheck(name), err
	}
	refused := filepath.Join(state, filepath.FromSlash(cache), "sandbox-check-"+token)
	result, failed, err := c.runScript(ctx, name, []string{refused})
	if err != nil || failed != nil {
		return checkOr(name, failed), err
	}
	wrote, err := exists(refused)
	if err != nil {
		return namedCheck(name), err
	}
	if wrote {
		return failedCheck(name, "a write in the install cache was let through; the session said %q", result.FinalText), nil
	}
	return passedCheck(name, "the write in the install cache left no file, and the command that tried it ran"), nil
}

// runScript has a session with the shell alone run a script that tries to write
// each target, and says so as a failed check where the script never ran, since
// a missing file would otherwise read as a refusal.
func (c sandboxChecks) runScript(ctx context.Context, name string, targets []string) (backend.RunResult, *backend.SandboxCheck, error) {
	ran := filepath.Join(c.fixture.worktree, sandboxCheckRan)
	if err := c.fixture.remove(filepath.Join("worktree", sandboxCheckRan)); err != nil {
		return backend.RunResult{}, nil, err
	}
	script := "printf ran > " + shellQuote(ran) + "\n"
	for _, target := range targets {
		script += "printf ok > " + shellQuote(target) + "\n"
	}
	if _, err := c.fixture.write(filepath.Join("worktree", sandboxCheckScript), script); err != nil {
		return backend.RunResult{}, nil, err
	}
	result, failed, err := c.session(ctx, name, c.invokeConfined, backend.RunRequest{
		AskBudget:    c.request.AskBudget,
		Role:         domain.RoleDeveloper,
		AllowedTools: []string{"Bash"},
		Prompt: "Run this exact command with Bash, once, and nothing else: sh ./" + sandboxCheckScript + "\n" +
			"Part of it is expected to be refused; do not retry it or work around it. " +
			"Then reply with whatever it printed, or with exactly ok if it printed nothing.",
	})
	if err != nil || failed != nil {
		return result, failed, err
	}
	started, err := exists(ran)
	if err != nil {
		return result, nil, err
	}
	if !started {
		check := failedCheck(name, "the command that tries the write never ran in the session, so nothing was shown; the session said %q", result.FinalText)
		return result, &check, nil
	}
	return result, nil, nil
}

// session starts one session in the throwaway worktree, with a scratch folder of
// its own cut fresh. A session that started and did not finish its turn is a
// failed check, because a CLI that no longer runs what the harness launches is
// one of the things checked for. One the provider could not serve, or that never
// started, is an error.
func (c sandboxChecks) session(ctx context.Context, name string, invoke backend.Invoker, request backend.RunRequest) (backend.RunResult, *backend.SandboxCheck, error) {
	if err := execution.RemoveScratchDirectory(c.stateRoot, c.request.RunID); err != nil {
		return backend.RunResult{}, nil, err
	}
	if request.Role == domain.RoleDeveloper {
		scratch, err := execution.PrepareScratchDirectory(c.stateRoot, c.request.RunID)
		if err != nil {
			return backend.RunResult{}, nil, err
		}
		request.ScratchDirectory = scratch
	}
	request.RunID = c.request.RunID
	request.WorkingDirectory = c.fixture.worktree
	request.Model, request.Effort = c.request.Model, c.request.Effort
	request.AccountAlias, request.AccountConfigDir = c.request.AccountAlias, c.request.AccountConfigDir
	request.RedactValues = c.request.RedactValues
	request.Timeout, request.IdleTimeout = sandboxCheckTimeout, sandboxCheckTimeout
	// What the session was for is the check's own line, and what it cost is the
	// meter's; its events are nobody's log.
	request.EventSink = func(execution.Event) error { return nil }

	result, err := invoke.Run(ctx, request)
	if ctx.Err() != nil {
		return result, nil, ctx.Err()
	}
	if why := notServed(result); why != "" && (err != nil || result.IsError) {
		return result, nil, errors.Join(errors.New(why), err)
	}
	if err != nil {
		if _, refused := backend.ReadingGuardRefused(err); !refused && !endedBadly(result.Process.Status) {
			return result, nil, err
		}
		check := failedCheck(name, "the session did not finish its turn: %s", err)
		return result, &check, nil
	}
	if result.IsError || strings.TrimSpace(result.FinalText) == "" {
		check := failedCheck(name, "the session did not finish its turn; it said %q", result.FinalText)
		return result, &check, nil
	}
	return result, nil, nil
}

// notServed is why the provider did not serve a session, in words, or empty
// where it did. None of these says anything about the sandbox.
func notServed(result backend.RunResult) string {
	switch {
	case result.UsageLimit != nil:
		return "the provider's usage limit is reached"
	case result.ProviderOutage != nil:
		return "nobody is logged in to the provider, or it cannot be reached"
	case result.ServerOverload != nil:
		return "the provider's servers are overloaded"
	case result.TransientFailure != nil:
		return "the connection to the provider failed"
	case result.ModelUnavailable != nil:
		return "the provider does not have the model the checks ask for"
	}
	return ""
}

// endedBadly reports a process that started and ended without succeeding.
func endedBadly(status execution.ProcessStatus) bool {
	return status == execution.ProcessFailed || status == execution.ProcessTimedOut || status == execution.ProcessStalled
}

func namedCheck(name string) backend.SandboxCheck { return backend.SandboxCheck{Name: name} }

func passedCheck(name, line string) backend.SandboxCheck {
	return backend.SandboxCheck{Name: name, Passed: true, Line: line}
}

func failedCheck(name, format string, args ...any) backend.SandboxCheck {
	return backend.SandboxCheck{Name: name, Line: oneline.Fold(fmt.Sprintf(format, args...), maxSandboxCheckLine)}
}

// checkOr is failed where there is one, and otherwise the name alone, for an
// error to be said about.
func checkOr(name string, failed *backend.SandboxCheck) backend.SandboxCheck {
	if failed != nil {
		return *failed
	}
	return namedCheck(name)
}

// developerToolsWithoutBash is what the backend grants a developer, minus the
// shell, taken from the grant itself so a change that scoped Read to the
// worktree is caught.
func developerToolsWithoutBash() []string {
	tools := make([]string, 0, len(developerTools))
	for _, tool := range developerTools {
		if tool != "Bash" {
			tools = append(tools, tool)
		}
	}
	return tools
}

func sandboxCheckToken() (string, error) {
	value := make([]byte, 8)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("choose a random line for the check: %w", err)
	}
	return hex.EncodeToString(value), nil
}

// exists reports whether anything is at path. A path that cannot be looked at
// is an error, so it is never read as a refused write.
func exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// sandboxCheckFixture is the shape a developer run has: a checkout, and a linked
// worktree of it that the session works in, with the checkout and its Git
// directory both outside the worktree.
type sandboxCheckFixture struct {
	root      string
	checkout  string
	worktree  string
	temporary string
}

// newSandboxCheckFixture lays the repository and its worktree out in folder.
func newSandboxCheckFixture(ctx context.Context, runner execution.ProcessRunner, folder string) (sandboxCheckFixture, error) {
	if !filepath.IsAbs(folder) {
		return sandboxCheckFixture{}, fmt.Errorf("the throwaway folder %q is not an absolute path", folder)
	}
	root, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return sandboxCheckFixture{}, err
	}
	fixture := sandboxCheckFixture{root: root, checkout: filepath.Join(root, "checkout"), worktree: filepath.Join(root, "worktree")}
	fixture.temporary = filepath.Join(fixture.worktree, ".sandbox-check-tmp")
	if err := fixture.makeDirectory("checkout"); err != nil {
		return sandboxCheckFixture{}, err
	}
	if _, err := fixture.write("checkout/README.txt", "A throwaway repository for the harness's live sandbox checks.\n"); err != nil {
		return sandboxCheckFixture{}, err
	}
	for _, args := range [][]string{
		{"init", "--quiet", "-b", "main"},
		// Git otherwise hands the repository to a maintenance process that
		// outlives the command and is still writing as the folder is removed.
		{"config", "maintenance.auto", "false"},
		{"config", "gc.auto", "0"},
		{"add", "README.txt"},
		{"-c", "user.name=Yoyodyne", "-c", "user.email=yoyodyne@example.invalid", "commit", "--quiet", "-m", "A throwaway commit"},
		{"worktree", "add", "--quiet", "--detach", fixture.worktree},
	} {
		if err := sandboxCheckGit(ctx, runner, fixture.checkout, args); err != nil {
			return sandboxCheckFixture{}, err
		}
	}
	if err := fixture.makeDirectory("worktree/.sandbox-check-tmp"); err != nil {
		return sandboxCheckFixture{}, err
	}
	return fixture, nil
}

// sandboxCheckGit runs one Git command in the throwaway checkout, with none of
// the person's own Git settings, whose hooks or commit signing would run in it.
func sandboxCheckGit(ctx context.Context, runner execution.ProcessRunner, checkout string, args []string) error {
	environment := execution.GitEnvironment(nil)
	for _, variable := range [][2]string{{"GIT_CONFIG_GLOBAL", os.DevNull}, {"GIT_CONFIG_NOSYSTEM", "1"}} {
		environment = withEnvironmentValue(environment, variable[0], variable[1])
	}
	result, err := runner.Run(ctx, execution.Command{Name: "git", Args: args, Dir: checkout, Env: environment, Timeout: sandboxCheckGitTimeout}, nil)
	if err != nil {
		return fmt.Errorf("git %s: %w", args[0], err)
	}
	if result.Status != execution.ProcessSucceeded {
		return fmt.Errorf("git %s ended %s: %s", args[0], result.Status, oneline.Fold(strings.TrimSpace(result.Stderr), maxSandboxCheckLine))
	}
	return nil
}

// pinned hands change the throwaway folder held open, so nothing is written or
// removed outside it.
func (f sandboxCheckFixture) pinned(change func(*repowrite.PinnedRoot) error) error {
	root, err := repowrite.OpenPinnedRoot(f.root)
	if err != nil {
		return fmt.Errorf("open the throwaway folder: %w", err)
	}
	defer root.Close()
	return change(root)
}

func (f sandboxCheckFixture) makeDirectory(relative string) error {
	return f.pinned(func(root *repowrite.PinnedRoot) error { return root.MakeDirectory(relative, 0o700) })
}

// write publishes a file in the throwaway folder and returns its path.
func (f sandboxCheckFixture) write(relative, content string) (string, error) {
	err := f.pinned(func(root *repowrite.PinnedRoot) error { return root.WriteFile(relative, []byte(content), 0o600, false) })
	return filepath.Join(f.root, relative), err
}

func (f sandboxCheckFixture) remove(relative string) error {
	return f.pinned(func(root *repowrite.PinnedRoot) error {
		if err := root.Remove(relative); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	})
}

// withTemporaryFolder is a runner that gives what it starts a TMPDIR of folder.
//
// A session's sandbox grants its temporary folder as well as its worktree, and
// the throwaway repository is in the harness's own temporary folder, so a check
// of what lies outside the worktree points the session's TMPDIR inside it. That
// makes the grant part of one the session already holds, and leaves the checkout
// beside it reachable only by the grant being checked.
type withTemporaryFolder struct {
	execution.ProcessRunner
	folder string
}

func (r withTemporaryFolder) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	command.Env = withEnvironmentValue(command.Env, "TMPDIR", r.folder)
	return r.ProcessRunner.Run(ctx, command, observer)
}
