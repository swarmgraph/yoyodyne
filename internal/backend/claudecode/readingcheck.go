package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// Establishing, before a reviewer or an architect reading its checkout is
// started, that the installed CLI will run the guard in front of its tools.
//
// What keeps a reading session's shell to Git and its reads inside its
// checkout is a PreToolUse hook (readguard.go). The CLI can decline a hook
// without failing: --safe-mode turns every hook off and the session starts
// anyway, and a CLI upgrade, a settings payload it rejects, or a policy on the
// machine could do the same. A reading session started on such a CLI would run
// every program the CLI counts as read-only, with nothing saying so.
//
// So every reading session is asked about before it starts, here in the one
// place that launches it, whoever asked for it. The check launches the CLI
// with exactly the session's own flags, settings, directory and environment,
// reading questions instead of a prompt (readingCheckArgs), and puts two
// control questions to it: `initialize`, whose answer names the CLI's version,
// and `get_hooks_listing`, the hooks it will run. No prompt is sent, so no
// provider call is made, and --no-session-persistence keeps it from writing a
// session. The session starts only where the listing carries the guard exactly
// as passed — same event, matcher and command — not marked disabled, and no
// policy turns hooks off. Otherwise it is not started, and the error says why
// and names the CLI's version (ReadingGuardNotInForceError).
//
// testdata/settings-check/claude-2.1.332-reading-guard.jsonl is what 2.1.332
// answered for a reading launch, and claude-2.1.332-reading-guard-safe-mode.jsonl
// what it answered with --safe-mode added: the hook still listed, marked
// disabled.

// readingCheckQuestions are the questions the check asks, by the request
// identifiers their answers come back under.
var readingCheckQuestions = func() string {
	var questions strings.Builder
	for _, question := range [][2]string{
		{initializeQuestion, "initialize"},
		{hooksQuestion, "get_hooks_listing"},
	} {
		encoded, _ := json.Marshal(map[string]any{
			"type":       "control_request",
			"request_id": question[0],
			"request":    map[string]string{"subtype": question[1]},
		})
		questions.Write(encoded)
		questions.WriteByte('\n')
	}
	return questions.String()
}()

// readingCheckAnswered are the identifiers the check waits for.
var readingCheckAnswered = []string{initializeQuestion, hooksQuestion}

// readingGuardWhat names the guard in a reason a person reads.
const readingGuardWhat = "the guard that keeps its shell to Git and its reads inside its checkout"

// ReadingGuardNotInForceError is a reviewer's or reading architect's session
// that was not started because the installed CLI would not run the guard in
// front of its tools, or could not be asked whether it would.
type ReadingGuardNotInForceError struct {
	Role domain.AgentRole
	// Version is the CLI's own account of its version.
	Version string
	// NotInForce is each reason the guard was not found in force, one plain
	// phrase each.
	NotInForce []string
	// Err is a check that could not be made at all, in place of NotInForce.
	Err error
}

func (e ReadingGuardNotInForceError) Error() string {
	cli := "Claude Code " + e.Version
	if strings.TrimSpace(e.Version) == "" {
		cli = "Claude Code, whose version could not be read,"
	}
	if e.Err != nil {
		return fmt.Sprintf("the %s session was not started: whether %s would run %s could not be checked: %v",
			e.Role, cli, readingGuardWhat, e.Err)
	}
	return fmt.Sprintf("the %s session was not started, because %s would not run %s: %s",
		e.Role, cli, readingGuardWhat, strings.Join(e.NotInForce, "; "))
}

func (e ReadingGuardNotInForceError) Unwrap() error {
	return e.Err
}

// ReadingGuardFinding is what the check found, for a caller that holds reading
// sessions on this provider rather than failing each one
// (backend.ReadingGuardRefusal). A check that could not be made names nothing.
func (e ReadingGuardNotInForceError) ReadingGuardFinding() backend.LaunchSettingsCheck {
	if e.Err != nil {
		return backend.LaunchSettingsCheck{Version: e.Version}
	}
	return backend.LaunchSettingsCheck{Version: e.Version, NotInForce: e.NotInForce}
}

// requireReadingGuard refuses a reading session whose guard the installed CLI
// would not run. launch is the session's own arguments, settings the settings
// they carry. See the top of this file.
//
// A process of the check that timed out is asked again at once, up to
// settingsCheckTries times, as the developer's check is; a session is never
// started for want of an answer.
func (b Backend) requireReadingGuard(ctx context.Context, role domain.AgentRole, directory string, environment, launch []string, settings, configDir string) error {
	matcher, command, err := passedReadingGuard(settings)
	if err != nil {
		return err
	}
	var version string
	var notInForce []string
	for try := 1; ; try++ {
		version, notInForce, err = b.askReadingGuard(ctx, directory, environment, launch, matcher, command)
		var timedOut SettingsCheckTimedOutError
		if !errors.As(err, &timedOut) || try >= settingsCheckTries || ctx.Err() != nil {
			if errors.As(err, &timedOut) {
				timedOut.Tries = try
				err = timedOut
			}
			break
		}
	}
	if err == nil && len(notInForce) == 0 {
		return nil
	}
	if version == "" {
		// The CLI did not name itself in the check, so it is asked plainly; the
		// version is what a person repairing the installation looks for first.
		if said := b.installedVersion(ctx, configDir); said != unknownVersion {
			version = cliVersion(said)
		}
	}
	return ReadingGuardNotInForceError{Role: role, Version: version, NotInForce: notInForce, Err: err}
}

// askReadingGuard is one try of the check: the CLI's version as it gave it,
// and each reason the guard is not in force, none where it is.
func (b Backend) askReadingGuard(ctx context.Context, directory string, environment, launch []string, matcher, command string) (string, []string, error) {
	limit := b.settingsCheckLimitNow()
	answered := map[string]bool{}
	result, err := b.Runner.Run(ctx, execution.Command{
		Name:    b.binary(),
		Args:    readingCheckArgs(launch),
		Dir:     directory,
		Env:     execution.WithGoBuildCache(environment, b.StateRoot),
		Stdin:   strings.NewReader(readingCheckQuestions),
		Timeout: limit.Limit,
		// It sends no prompt and calls no model, so it costs nothing and is started without the budget.
		LaunchCheck:       true,
		Replied:           func() bool { return len(answered) == len(readingCheckAnswered) },
		AfterReplyTimeout: settingsCheckAfterAnswers,
	}, func(output execution.Output) {
		if output.Stream != execution.StreamStdout {
			return
		}
		for id := range readAnswers(output.Text) {
			if slices.Contains(readingCheckAnswered, id) {
				answered[id] = true
			}
		}
	})
	if err != nil {
		return "", nil, fmt.Errorf("ask Claude Code which hooks it will run: %w", err)
	}
	if result.Status == execution.ProcessTimedOut {
		return "", nil, SettingsCheckTimedOutError{Limit: limit, Tries: 1, Asked: "which hooks it will run", Answered: len(answered), Said: lastSaid(result)}
	}
	if result.Status == execution.ProcessCancelled || result.Status == execution.ProcessStalled {
		return "", nil, fmt.Errorf("ask Claude Code which hooks it will run: the process %s", result.Status)
	}
	answers := readAnswers(result.Stdout)
	if len(answers) == 0 {
		said := oneline.Fold(strings.TrimSpace(result.Stderr+" "+result.Stdout), 400)
		if said == "" {
			said = "it said nothing"
		}
		return "", []string{fmt.Sprintf("it answered none of the harness's questions about its hooks (exit %d: %s)", result.ExitCode, said)}, nil
	}
	return answeredVersion(answers[initializeQuestion]), judgeReadingGuard(answers[hooksQuestion], matcher, command), nil
}

// readingCheckArgs is a reading session's launch with its questions in place
// of a prompt: every flag the session is launched with, but the session to
// resume and the form of its input, read as stream-json so the control
// questions can be put, and with no session written.
func readingCheckArgs(launch []string) []string {
	args := make([]string, 0, len(launch)+3)
	for index := 0; index < len(launch); index++ {
		if (launch[index] == "--resume" || launch[index] == "--input-format") && index+1 < len(launch) {
			index++
			continue
		}
		args = append(args, launch[index])
	}
	return append(args, "--input-format", "stream-json", "--no-session-persistence")
}

// passedReadingGuard is the guard's matcher and command as the settings a
// reading session is launched with carry it.
func passedReadingGuard(settings string) (string, string, error) {
	var passed struct {
		Hooks struct {
			PreToolUse []struct {
				Matcher string `json:"matcher"`
				Hooks   []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"PreToolUse"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(settings), &passed); err != nil {
		return "", "", fmt.Errorf("read the guard a reading session's settings carry: %w", err)
	}
	if len(passed.Hooks.PreToolUse) != 1 || len(passed.Hooks.PreToolUse[0].Hooks) != 1 {
		return "", "", errors.New("the settings a reading session is launched with carry no single guard in front of its tools")
	}
	return passed.Hooks.PreToolUse[0].Matcher, passed.Hooks.PreToolUse[0].Hooks[0].Command, nil
}

// answeredVersion is the version the CLI named in its answer to initialize,
// or empty where it named none.
func answeredVersion(given answer) string {
	if given.Subtype != "success" {
		return ""
	}
	var initialized struct {
		Version string `json:"claude_code_version"`
	}
	if json.Unmarshal(given.Response, &initialized) != nil {
		return ""
	}
	return strings.TrimSpace(initialized.Version)
}

// judgeReadingGuard looks for the guard among the hooks the CLI will run,
// exactly as passed and not disabled, under no policy that turns hooks off.
func judgeReadingGuard(given answer, matcher, command string) []string {
	if missing, failed := unanswered(given, readingGuardWhat); failed {
		return []string{missing}
	}
	var listing struct {
		Hooks []struct {
			Event       string `json:"event"`
			Matcher     string `json:"matcher"`
			CommandText string `json:"commandText"`
			Disabled    bool   `json:"disabled"`
		} `json:"hooks"`
		Policy struct {
			AllDisabled      bool `json:"allDisabled"`
			DisabledByPolicy bool `json:"disabledByPolicy"`
			ManagedOnly      bool `json:"managedOnly"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(given.Response, &listing); err != nil {
		return []string{fmt.Sprintf("%s could not be established: its answer could not be read (%v)", readingGuardWhat, err)}
	}
	switch {
	case listing.Policy.AllDisabled, listing.Policy.DisabledByPolicy:
		return []string{readingGuardWhat + " will not run: its policy turns every hook off"}
	case listing.Policy.ManagedOnly:
		return []string{readingGuardWhat + " will not run: its policy runs only the hooks the machine's administrator set"}
	}
	for _, hook := range listing.Hooks {
		if hook.Event != "PreToolUse" || hook.Matcher != matcher || strings.TrimSpace(hook.CommandText) != command {
			continue
		}
		if hook.Disabled {
			return []string{readingGuardWhat + " is listed among its hooks but marked turned off"}
		}
		return nil
	}
	return []string{readingGuardWhat + " is not among the hooks it will run"}
}
