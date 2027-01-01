package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// Establishing, before a developer is started, that the CLI apply what
// the developer is launched with.
//
// A developer's sandbox, its notes guard, and the settings that keep the
// operator's memory and connectors out all travel in the one JSON payload passed
// with --settings (context.go). Claude Code's help says settings that fail
// validation are silently ignored in print mode, and that is what 2.1.286 does:
// one key of the wrong type and it drops the whole payload, starts anyway, and
// reports the rejection only to whoever asks. A later CLI that rejected any part
// of the payload would therefore start every developer unconfined and unguarded
// with nothing failing.
//
// So the harness asks. The CLI answers questions about its own state over the
// control protocol of --input-format stream-json without a model being called:
// get_settings gives the merged settings it applied and every settings file it
// rejected, get_hooks_listing the hooks it will run, and get_sandbox_dialog
// whether its sandbox is actually running. The check launches the CLI exactly
// as a developer is launched — the same settings, the same flags, the same
// directory and environment — asks those three questions, closes its input, and
// judges the answers. No prompt is sent, so no provider call is made, and
// --no-session-persistence keeps it from writing a session. Against 2.1.286 it
// takes under a second.
//
// The CLI's own account of its sandbox — supported, enabled, with no
// dependency errors and no fallback to running unsandboxed — is not taken as
// proof that it works: a CLI says its sandbox is enabled where the sandbox then
// fails to start. So once the questions are answered, the check also has the
// CLI's Bash tool try a write beside the checkout, against a stand-in for the
// model the harness serves itself, and passes only where the sandbox refused it
// (sandboxprobe.go). That makes no provider call either.
//
// The flags were read from 2.1.286's help, recorded in testdata/cli-help. On
// any other version the check also asks the installed CLI for its help and
// confirms every flag this adapter passes is still named there. The settings
// keys cannot be confirmed that way, since the help names none, and the CLI
// keeps a key it does not know without complaint; what stands behind them is
// that each one's effect is read back — the sandbox running, the guard listed,
// memory and connectors off, the excluded files excluded — rather than its
// spelling.

// recordedCLIVersion is the Claude Code version the flags and settings keys
// this adapter passes were read from.
const recordedCLIVersion = "2.1.286"

// reliedFlags is every flag an invocation of this adapter passes, and the ones
// the check itself and the availability check pass. A test holds it to the
// recorded help and holds every flag Run passes to it, so a flag added to an
// invocation is a flag this check confirms on an upgraded CLI.
var reliedFlags = []string{
	"-p", "--output-format", "--verbose", "--permission-mode", "--name", "--settings",
	"--setting-sources", "--strict-mcp-config", "--disable-slash-commands", "--safe-mode",
	"--exclude-dynamic-system-prompt-sections", "--allowedTools", "--tools",
	instructionsFileFlag, "--resume", "--model", "--effort",
	"--input-format", "--no-session-persistence", "--version",
}

// settingsCheckTimeout bounds one of the check's processes on an idle machine.
// Each answers in well under a second there; the bound is for a CLI that hangs,
// which reads as a check that could not be made rather than as one that failed.
// A busy machine answers more slowly, so the bound a process is actually given
// is this one scaled by the machine's load (settingsCheckLimitNow).
const settingsCheckTimeout = 30 * time.Second

// settingsCheckTries is how many times the check is made before a timeout is
// given up on. A process that timed out is most often a machine that was busy
// for a moment, so the check is asked again straight away, under a limit read
// afresh, rather than left to refuse every start until the next poll.
const settingsCheckTries = 2

// settingsCheckAfterAnswers is how long the settings questions' process is
// waited for once it has given all three answers. Measured against 2.1.332 it
// exits between half a second and two seconds after its last answer, the longer
// when its telemetry cannot reach the network; nothing it does after answering
// changes the answers, so a process still holding its output open past this is
// ended and the check judges what it said.
const settingsCheckAfterAnswers = 3 * time.Second

// settingsCheckLimit is the bound one of the check's processes was given, and
// the machine's load it was scaled for.
type settingsCheckLimit struct {
	Limit time.Duration
	Load  float64
	Cores int
	// Known is false where the platform could not report the load, and the
	// idle bound was given unscaled.
	Known bool
}

// String says the limit and what it was set for, short enough that the line
// an operator reads keeps it whole.
func (l settingsCheckLimit) String() string {
	if !l.Known {
		return fmt.Sprintf("%s, the unscaled limit (the load could not be read)", l.Limit)
	}
	return fmt.Sprintf("%s, the limit for a load of %.1f on %d cores", l.Limit, l.Load, l.Cores)
}

// settingsCheckLimitNow is the bound a process of the check is given now: the
// idle bound scaled by the machine's one-minute load against its cores, by the
// same rule and ceiling a local Git command's budget is (gitworktree.ScaleForLoad:
// unchanged up to one load per core, in proportion past that, at most ten
// times). It is read for each process, because the load moves under a check.
func (b Backend) settingsCheckLimitNow() settingsCheckLimit {
	read := b.MachineLoad
	if read == nil {
		read = gitworktree.MachineLoad
	}
	load, cores, ok := read()
	if !ok {
		return settingsCheckLimit{Limit: settingsCheckTimeout}
	}
	return settingsCheckLimit{Limit: gitworktree.ScaleForLoad(settingsCheckTimeout, load, cores), Load: load, Cores: cores, Known: true}
}

// SettingsCheckTimedOutError is a check that could not be made because a
// process of it gave no answer within its limit on every try. It refuses the
// start as any check that could not be made does; what it adds is the account
// of the last try's load and limit, and of what was waited on: which process
// it was, how many of the three answers had come back, and the last thing the
// CLI wrote. The load and limit come first and are kept under the 100 bytes the
// line saying why runs cannot start keeps of a cause, so the figures are never
// the part cut off; the rest is for the scheduler's log, which keeps the whole.
type SettingsCheckTimedOutError struct {
	Limit settingsCheckLimit
	Tries int
	// Asked is the question the process that timed out was asked, in the
	// words a failure names it by.
	Asked string
	// Answered is how many of the settings questions had been answered when
	// the process was ended. It is zero for the version and help questions.
	Answered int
	// Said is the end of what the CLI last wrote, or empty where it wrote
	// nothing.
	Said string
}

func (e SettingsCheckTimedOutError) Error() string {
	under := ""
	if e.Limit.Known && e.Limit.Load > float64(max(e.Limit.Cores, 1)) {
		under = " under load"
	}
	tries := ""
	if e.Tries > 1 {
		tries = fmt.Sprintf(", on %d tries", e.Tries)
	}
	said := fmt.Sprintf("timed out%s: no answer in %s%s", under, e.Limit, tries)
	if e.Asked == "" {
		return said
	}
	said += "; asked " + e.Asked
	if e.Answered > 0 {
		said += fmt.Sprintf(", %d of %d answered", e.Answered, len(settingsQuestionIDs))
	}
	if e.Said == "" {
		return said + ", it wrote nothing"
	}
	return said + ", it last wrote: " + e.Said
}

// lastSaid is the end of what a process that timed out wrote, error output
// first, folded to one line short enough to keep beside the figures.
func lastSaid(result execution.ProcessResult) string {
	for _, stream := range []string{result.Stderr, result.Stdout} {
		if text := strings.TrimSpace(stream); text != "" {
			if len(text) > 300 {
				text = strings.ToValidUTF8(text[len(text)-300:], "")
			}
			return oneline.Fold(text, 300)
		}
	}
	return ""
}

// guardMatcher is the tool the notes guard stands in front of; its command is
// notesGuardCommand.
const guardMatcher = "Bash"

// The three questions the check asks, by the request identifiers their answers
// come back under.
const (
	settingsQuestion = "settings"
	hooksQuestion    = "hooks"
	sandboxQuestion  = "sandbox"
)

// settingsQuestionIDs is every question the check asks, by the identifier its
// answer comes back under.
var settingsQuestionIDs = []string{settingsQuestion, hooksQuestion, sandboxQuestion}

var settingsQuestions = func() string {
	var questions strings.Builder
	for _, question := range [][2]string{
		{settingsQuestion, "get_settings"},
		{hooksQuestion, "get_hooks_listing"},
		{sandboxQuestion, "get_sandbox_dialog"},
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

// CheckLaunchSettings establishes that the installed CLI applies, in
// directory, what a developer is launched with there. See the top of this file.
//
// A check a process of which timed out is made again at once, up to
// settingsCheckTries times; one that times out on every try is returned as a
// SettingsCheckTimedOutError, which refuses the start like any check that could
// not be made. A check is never passed for want of an answer.
func (b Backend) CheckLaunchSettings(ctx context.Context, directory string) (backend.LaunchSettingsCheck, error) {
	for try := 1; ; try++ {
		check, err := b.checkLaunchSettingsOnce(ctx, directory)
		var timedOut SettingsCheckTimedOutError
		if !errors.As(err, &timedOut) {
			return check, err
		}
		if try >= settingsCheckTries || ctx.Err() != nil {
			timedOut.Tries = try
			return backend.LaunchSettingsCheck{}, timedOut
		}
	}
}

// checkLaunchSettingsOnce is one try of the check.
func (b Backend) checkLaunchSettingsOnce(ctx context.Context, directory string) (backend.LaunchSettingsCheck, error) {
	if b.Runner == nil {
		return backend.LaunchSettingsCheck{}, errors.New("Claude Code process runner is required")
	}
	if strings.TrimSpace(directory) == "" {
		return backend.LaunchSettingsCheck{}, errors.New("the directory a developer would be started in is required")
	}
	environment := withContextEnvironment(environmentFor(b.ConfigDir))
	versionText, err := b.ask(ctx, environment, directory, "--version", "its version")
	if err != nil {
		return backend.LaunchSettingsCheck{}, err
	}
	check := backend.LaunchSettingsCheck{Version: strings.TrimSpace(versionText)}
	version := cliVersion(check.Version)
	if version != recordedCLIVersion {
		help, err := b.ask(ctx, environment, directory, "--help", "for its help")
		if err != nil {
			return backend.LaunchSettingsCheck{}, err
		}
		for _, flag := range reliedFlags {
			if !helpNames(help, flag) {
				check.NotInForce = append(check.NotInForce, fmt.Sprintf("the flag %s is not in its help (it was read from %s)", flag, recordedCLIVersion))
			}
		}
	}

	launched, err := checkedDeveloperSettings(directory)
	if err != nil {
		return backend.LaunchSettingsCheck{}, err
	}
	settings, err := settingsFor(launched, true, directory)
	if err != nil {
		return backend.LaunchSettingsCheck{}, err
	}
	limit := b.settingsCheckLimitNow()
	answered := map[string]bool{}
	result, err := b.Runner.Run(ctx, execution.Command{
		Name:    b.binary(),
		Args:    settingsCheckArgs(settings),
		Dir:     directory,
		Env:     execution.WithGoBuildCache(environment, b.StateRoot),
		Stdin:   strings.NewReader(settingsQuestions),
		Timeout: limit.Limit,
		// The check is over once all three answers are in. What the CLI goes on
		// doing after that — its own shutdown, or a process it started that still
		// holds its output open — is waited for settingsCheckAfterAnswers and then
		// ended, rather than spending the whole limit and throwing the answers
		// away as a timeout.
		// It sends no prompt and calls no model, so it costs nothing and is started without the budget.
		LaunchCheck:       true,
		Replied:           func() bool { return len(answered) == len(settingsQuestionIDs) },
		AfterReplyTimeout: settingsCheckAfterAnswers,
	}, func(output execution.Output) {
		if output.Stream != execution.StreamStdout {
			return
		}
		for id := range readAnswers(output.Text) {
			if slices.Contains(settingsQuestionIDs, id) {
				answered[id] = true
			}
		}
	})
	if err != nil {
		return backend.LaunchSettingsCheck{}, fmt.Errorf("ask Claude Code which settings it applies: %w", err)
	}
	if result.Status == execution.ProcessTimedOut {
		return backend.LaunchSettingsCheck{}, SettingsCheckTimedOutError{Limit: limit, Tries: 1,
			Asked: "the settings questions", Answered: len(answered), Said: lastSaid(result)}
	}
	if result.Status == execution.ProcessCancelled || result.Status == execution.ProcessStalled {
		return backend.LaunchSettingsCheck{}, fmt.Errorf("ask Claude Code which settings it applies: the process %s", result.Status)
	}
	answers := readAnswers(result.Stdout)
	if len(answers) == 0 {
		said := oneline.Fold(strings.TrimSpace(result.Stderr+" "+result.Stdout), 400)
		if said == "" {
			said = "it said nothing"
		}
		check.NotInForce = append(check.NotInForce, fmt.Sprintf("it answered none of the harness's questions about its settings, sandbox, and hooks (exit %d: %s), so none of them could be established", result.ExitCode, said))
		return check, nil
	}
	var passed map[string]any
	if err := json.Unmarshal([]byte(settings), &passed); err != nil {
		return backend.LaunchSettingsCheck{}, fmt.Errorf("decode the settings a developer is given: %w", err)
	}
	check.NotInForce = append(check.NotInForce, judgeSettings(answers[settingsQuestion], passed)...)
	check.NotInForce = append(check.NotInForce, judgeGuard(answers[hooksQuestion])...)
	check.NotInForce = append(check.NotInForce, judgeSandbox(answers[sandboxQuestion])...)
	probed, err := b.probeSandbox(ctx, environment, directory, settings)
	if err != nil {
		return backend.LaunchSettingsCheck{}, err
	}
	check.NotInForce = append(check.NotInForce, probed...)
	return check, nil
}

// checkedDeveloperSettings is developerSettingsFor with folders that stand in
// for a run's own, so a check is launched with every key a developer is, or a
// CLI that rejected one would drop every developer's settings with the check
// still passing. The directory the check runs in stands in for both the build
// cache and the scratch folder, so the check is given two write grants as a
// developer is: it is writable as the working directory already, so the grants
// widen nothing, and it exists, which a sandbox may require of a grant. A folder
// inside it stands in for the services folder.
func checkedDeveloperSettings(directory string) (string, error) {
	return withSandboxFolders(developerSettings, []string{directory, directory}, filepath.Join(directory, execution.ServicesDirectoryName), withNotesGuard(""))
}

// settingsCheckArgs is the developer's launch with its questions in place of a
// prompt: the same permission mode, settings, context flags and tools, read
// from stream-json input so the control questions can be put, and with no
// session written.
func settingsCheckArgs(settings string) []string {
	args := []string{
		"-p",
		"--input-format", "stream-json",
		"--output-format", "stream-json",
		"--verbose",
		"--permission-mode", worktreeWriteSessionMode,
		"--no-session-persistence",
		"--settings", settings,
	}
	args = append(args, contextArgs(true)...)
	return append(args, developerToolArgs(developerTools)...)
}

// ask runs the CLI with one argument and returns what it printed. asked is what
// the argument asks it, in the words a failure names it by.
func (b Backend) ask(ctx context.Context, environment []string, directory, flag, asked string) (string, error) {
	limit := b.settingsCheckLimitNow()
	result, err := b.Runner.Run(ctx, execution.Command{Name: b.binary(), Args: []string{flag}, Dir: directory, Env: environment, Timeout: limit.Limit}, nil)
	if err != nil {
		return "", fmt.Errorf("ask Claude Code %s: %w", asked, err)
	}
	if result.Status == execution.ProcessTimedOut {
		return "", SettingsCheckTimedOutError{Limit: limit, Tries: 1, Asked: asked, Said: lastSaid(result)}
	}
	if result.Status != execution.ProcessSucceeded {
		return "", fmt.Errorf("ask Claude Code %s: %s ended %s (exit %d): %s", asked, flag, result.Status, result.ExitCode, oneline.Fold(strings.TrimSpace(result.Stderr), 400))
	}
	return result.Stdout, nil
}

// cliVersion is the version number out of the CLI's answer to --version, which
// 2.1.286 gives as "2.1.286 (Claude Code)".
func cliVersion(answer string) string {
	fields := strings.Fields(answer)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// helpNames reports a flag the help lists as an option: the flag as a whole
// word, at the start of an option line or after the comma that separates its
// spellings. The instructions file's flag has no option line of its own in the
// recorded help, which names it only inside another option's description, as
// --append-system-prompt[-file], so that spelling is accepted for it too.
func helpNames(help, flag string) bool {
	if flag == instructionsFileFlag && regexp.MustCompile(`(?m)(?:^|\s)--append-system-prompt\[-file\]`).MatchString(help) {
		return true
	}
	return regexp.MustCompile(`(?m)^\s*(?:\S+,\s+)*` + regexp.QuoteMeta(flag) + `(?:[\s,]|$)`).MatchString(help)
}

// answer is one control response: the question it answers, and either what the
// CLI said or the error it gave instead.
type answer struct {
	Subtype  string          `json:"subtype"`
	ID       string          `json:"request_id"`
	Response json.RawMessage `json:"response"`
	Error    string          `json:"error"`
}

// readAnswers takes every control response out of what the CLI printed, keyed
// by the question it answers. Anything else in the stream — a system event, a
// line that is not JSON — is not an answer and is passed over.
func readAnswers(stdout string) map[string]answer {
	answers := map[string]answer{}
	for _, line := range strings.Split(stdout, "\n") {
		var envelope struct {
			Type     string `json:"type"`
			Response answer `json:"response"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(line)), &envelope) != nil || envelope.Type != "control_response" {
			continue
		}
		answers[envelope.Response.ID] = envelope.Response
	}
	return answers
}

// unanswered names a question the CLI did not answer, or answered with an
// error.
func unanswered(given answer, what string) (string, bool) {
	switch {
	case given.ID == "":
		return fmt.Sprintf("%s could not be established: it did not answer when asked", what), true
	case given.Subtype != "success":
		return fmt.Sprintf("%s could not be established: it answered %q", what, oneline.Fold(given.Error, 400)), true
	}
	return "", false
}

// judgeSettings reads back the settings the CLI applied against those passed.
// A settings file it rejected is said first and in its own words, because it
// is the cause of everything else that did not take. Then each key passed is
// looked for in the merged settings with the value it was passed, except
// claudeMdExcludes and the permission rules, which other sources may add to, so
// each pattern or deny rule passed has to be among those merged. The hooks are left to judgeGuard, which reads the
// hooks the CLI will actually run.
func judgeSettings(given answer, passed map[string]any) []string {
	if missing, failed := unanswered(given, "which settings it applied"); failed {
		return []string{missing}
	}
	var applied struct {
		Effective map[string]any `json:"effective"`
		Errors    []struct {
			Path    string `json:"path"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(given.Response, &applied); err != nil {
		return []string{fmt.Sprintf("which settings it applied could not be established: its answer could not be read (%v)", err)}
	}
	var missing []string
	for _, rejected := range applied.Errors {
		missing = append(missing, fmt.Sprintf("it rejected the setting %s (%s), which makes it ignore the whole settings payload the sandbox and the guard travel in",
			rejected.Path, oneline.Fold(rejected.Message, 200)))
	}
	keys := make([]string, 0, len(passed))
	for key := range passed {
		if key != "hooks" {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		if !appliedAsPassed(key, passed[key], applied.Effective[key]) {
			missing = append(missing, fmt.Sprintf("the setting %s is not applied as passed (%s)", key, describeSetting(key)))
		}
	}
	return missing
}

// appliedAsPassed reports a passed setting the merged settings carry as
// passed. claudeMdExcludes and the deny rules are lists another source may
// extend, so each is held to containing every entry passed rather than to
// equality: the repository may carry permission rules of its own, and none of
// them outranks a deny rule.
func appliedAsPassed(key string, passed, applied any) bool {
	if key == "permissions" {
		wanted, _ := passed.(map[string]any)
		have, _ := applied.(map[string]any)
		return containsAll(wanted["deny"], have["deny"])
	}
	if key != "claudeMdExcludes" {
		return reflect.DeepEqual(passed, applied)
	}
	return containsAll(passed, applied)
}

// containsAll reports a list that holds every entry of another.
func containsAll(passed, applied any) bool {
	wanted, _ := passed.([]any)
	have, _ := applied.([]any)
	for _, pattern := range wanted {
		if !slices.Contains(have, pattern) {
			return false
		}
	}
	return true
}

// describeSetting says what a settings key is for, so the line naming it says
// what a developer started without it would be missing.
func describeSetting(key string) string {
	switch key {
	case "sandbox":
		return "the sandbox that confines a developer's shell to its worktree"
	case "permissions":
		return "keeps a developer's file tools out of the harness's services folder"
	case "autoMemoryEnabled":
		return "keeps the operator's memory out"
	case "disableClaudeAiConnectors":
		return "keeps the operator's claude.ai connectors out"
	case "claudeMdExcludes":
		return "keeps instruction files above the worktree out"
	default:
		return "passed to every developer"
	}
}

// judgeGuard looks for the notes guard among the hooks the CLI will run.
func judgeGuard(given answer) []string {
	what := fmt.Sprintf("the notes guard (`yoyo goals guard` before every %s command)", guardMatcher)
	guardCommand, err := notesGuardCommand("")
	if err != nil {
		return []string{fmt.Sprintf("%s could not be established: %v", what, err)}
	}
	if missing, failed := unanswered(given, what); failed {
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
			AllDisabled bool `json:"allDisabled"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(given.Response, &listing); err != nil {
		return []string{fmt.Sprintf("%s could not be established: its answer could not be read (%v)", what, err)}
	}
	if listing.Policy.AllDisabled {
		return []string{what + " will not run: its policy disables every hook"}
	}
	for _, hook := range listing.Hooks {
		if hook.Event == "PreToolUse" && hook.Matcher == guardMatcher && strings.TrimSpace(hook.CommandText) == guardCommand && !hook.Disabled {
			return nil
		}
	}
	return []string{what + " is not among the hooks it will run"}
}

// judgeSandbox reads whether the sandbox is running: supported here, enabled,
// with nothing it depends on missing, and not falling back to running a
// command unconfined.
func judgeSandbox(given answer) []string {
	const what = "the sandbox that confines a developer's shell to its worktree"
	if missing, failed := unanswered(given, what); failed {
		return []string{missing}
	}
	var sandbox struct {
		Supported           bool `json:"supported"`
		Enabled             bool `json:"enabled"`
		UnsandboxedFallback bool `json:"unsandboxed_fallback"`
		Dependencies        struct {
			Errors []string `json:"errors"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal(given.Response, &sandbox); err != nil {
		return []string{fmt.Sprintf("%s could not be established: its answer could not be read (%v)", what, err)}
	}
	var why []string
	if !sandbox.Supported {
		why = append(why, "not supported on this machine")
	}
	if !sandbox.Enabled {
		why = append(why, "not enabled")
	}
	if sandbox.UnsandboxedFallback {
		why = append(why, "would run a command unconfined when it cannot sandbox it")
	}
	if len(sandbox.Dependencies.Errors) > 0 {
		why = append(why, "missing what it depends on: "+oneline.Fold(strings.Join(sandbox.Dependencies.Errors, "; "), 300))
	}
	if len(why) == 0 {
		return nil
	}
	return []string{what + " is not running: it is " + strings.Join(why, ", ")}
}
