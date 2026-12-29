// Package codex runs agents through the locally installed Codex CLI.
//
// It is deliberately thin. Codex is not required to match every Claude Code
// feature; a role or a posture this adapter cannot hold is refused where the
// configuration is validated, before any work is assigned. Credentials stay
// where the provider keeps them: the harness reports whether the CLI is
// installed and logged in and manages no account of its own.
//
// The adapter's history is worth a line, because it explains why this arrives
// whole rather than as a first draft. It was written under yoyodyne-ifd.6 on a
// branch that was never merged, and the line moved 492 commits underneath it
// while it sat there; yoyodyne-ifd.347 is the operator's decision to land the
// work rather than leave a second endpoint the registry expresses and nothing
// can launch. What is here is that adapter brought forward onto the contract as
// it stands now — no permission mode on a request, an adapter version on every
// result, an account that is a provider home, and the seventh answer the
// contract gained for a model a provider has not got.
package codex

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// defaultTimeout is the total budget for one provider invocation and
// defaultIdleTimeout the gap it may go without saying anything. They answer
// different questions — is this run worth continuing, and is it doing anything
// at all — so both are applied rather than either standing in for the other,
// and they are the same bounds the other adapter uses because they are
// properties of how the harness runs agents rather than of which agent it runs.
//
// defaultAfterReplyTimeout is how long a process that has written its terminal
// is waited for when it does not exit: the terminal ends the turn, so what keeps
// the process alive after it is work it started in the background, waited out
// to this bound and then ended rather than read as a stall.
const (
	defaultTimeout           = 4 * time.Hour
	defaultIdleTimeout       = 5 * time.Minute
	defaultAfterReplyTimeout = 5 * time.Minute
)

// The Codex permission profiles this adapter defines and asks for, one per
// posture. Each is written out in full on every invocation by profileArgs and
// extends none of the CLI's built-in profiles, so what a role may do is what
// this file says rather than whatever a CLI release puts in a built-in. Nothing
// here can name an unrestricted profile or the `--sandbox` option: codex-cli
// 0.160.0 lets `--sandbox` replace a selected profile without a word, so a run
// given both would run under the option and not under its profile.
//
// These are the start of each profile's name, and profileName adds a random
// ending on every invocation. codex-cli 0.160.0 merges the entries of a
// `[permissions.<name>]` table in the account's config.toml, or in a trusted
// worktree's .codex/config.toml, into a profile of the same name given on the
// command line: asked without a provider call, a config file naming
// `yoyodyne-developer` made a directory outside the worktree writable. A name
// drawn when the invocation starts is one no file written before it can name,
// so nothing is merged into it. The same rendering showed that what those
// files say about `sandbox_mode` and `default_permissions` gives way to the
// profile the command line selects.
const (
	profileDeveloper = "yoyodyne-developer"
	profileReadOnly  = "yoyodyne-read-only"
)

// protectedNames stay read-only inside every directory a developer may write,
// which is what the CLI's own `workspace-write` sandbox kept read-only in each
// writable root and so what a developer could not write before profiles: the
// Git metadata, and the directories the CLI and other tools read their
// instructions and credentials from.
var protectedNames = []string{".git", ".agents", ".codex", ".aws"}

// profileForPosture maps role-derived access onto a permission profile.
// Read-only permits repository inspection but does not isolate reads to that
// repository.
func profileForPosture(posture backend.Posture) string {
	switch posture {
	case backend.PostureReadOnly:
		return profileReadOnly
	case backend.PostureWorktreeWrite:
		return profileDeveloper
	default:
		return ""
	}
}

// profileFor decides what this invocation runs under: the permission profile
// the role's tool posture requires, and a refusal for a role that has no
// posture at all.
//
// The posture decides and nothing else may. There is no permission mode on a
// request for a caller to name one with — which role gets which session is a
// function of the role, settled by the contract — so this is the whole of the
// policy check, and a role nobody has decided a posture for is refused rather
// than defaulted, because the only default available would be the developer's
// and silently widening a role meant to have none is the failure this guard
// exists to prevent.
//
// The request may name a narrower posture than its role's — an agent filling a
// role definition that removed the worktree write — and never a wider one.
func profileFor(request backend.RunRequest) (string, error) {
	posture, err := backend.RequestPosture(request)
	if err != nil {
		return "", err
	}
	profile := profileForPosture(posture)
	if profile == "" {
		return "", fmt.Errorf("Codex backend does not support role %q", request.Role)
	}
	return profile, nil
}

// toolPolicy is the tool access a session launched under the profile is held
// to, as the harness compares the calls it makes against it. Codex has no
// per-tool control, so a read-only session may read and run commands under its
// read-only sandbox, and the developer's may also edit its worktree.
func toolPolicy(profile string) backend.ToolPolicy {
	if profile == profileForPosture(backend.PostureWorktreeWrite) {
		return backend.ToolPolicyDeveloper
	}
	return backend.ToolPolicyInspection
}

// profileArgs selects the profile and defines it, as configuration overrides
// given to `exec` ahead of `resume` so a resumed session runs under the profile
// given now rather than the one it was saved with.
//
// Every profile may read the whole machine, as the CLI's sandboxes always did,
// and has its network switched off, which refuses connecting to a socket file
// as it does any other connection. The one exception to reading is denied,
// which every invocation names: the harness's services folder, given as a path with the access "deny", which outranks the wider
// entries it is inside. The developer's may also write the
// directories it is given, each with protectedNames inside it kept read-only,
// and the system and user temporary directories, which the `workspace-write`
// sandbox granted too and which a project's tests write to. The read-only
// profile writes nothing at all.
//
// name is the name the profile is defined and selected under, which
// profileName makes from the profile.
func profileArgs(profile, name string, writable []string, denied string) []string {
	entries := []string{tomlString(":root") + `="read"`, tomlString(denied) + `="deny"`}
	if profile == profileDeveloper {
		entries = append(entries, tomlString(":slash_tmp")+`="write"`, tomlString(":tmpdir")+`="write"`)
		seen := make(map[string]bool)
		for _, root := range writable {
			// A key given twice is a TOML error that refuses the whole invocation.
			if seen[root] {
				continue
			}
			seen[root] = true
			entries = append(entries, tomlString(root)+`="write"`)
			for _, name := range protectedNames {
				entries = append(entries, tomlString(filepath.Join(root, name))+`="read"`)
			}
		}
	}
	return []string{
		"--config", `default_permissions="` + name + `"`,
		"--config", "permissions." + name + ".filesystem={" + strings.Join(entries, ",") + "}",
		"--config", "permissions." + name + ".network.enabled=false",
	}
}

// profileName is the name one invocation defines and selects profile under:
// the profile's own name and sixteen random bytes, so no configuration file can
// have named it in advance (see the profiles above). A resumed session is given
// a new one with each turn, which the CLI accepts: it runs a resume under the
// profile given then.
func profileName(profile string) (string, error) {
	suffix := make([]byte, 16)
	if _, err := rand.Read(suffix); err != nil {
		return "", fmt.Errorf("name the Codex permission profile: %w", err)
	}
	return profile + "-" + hex.EncodeToString(suffix), nil
}

// tomlString quotes a value as a TOML basic string. JSON's string escapes are
// all valid in one, which is what lets a path with spaces or quotes through.
func tomlString(value string) string {
	quoted, _ := json.Marshal(value)
	return string(quoted)
}

type Backend struct {
	Runner execution.ProcessRunner
	Binary string
	Clock  execution.Clock
	// Provider is the backend identifier this invocation is recorded under, and
	// is empty for Codex itself. A project that declared a provider running on
	// this adapter is a different backend from the one that ships here, and what
	// a run, a conversation, and a line of spend record has to be the backend the
	// agent named rather than the adapter that happened to launch it.
	Provider domain.Backend
	// Dialect is how what the provider says is read. Empty is this provider's
	// own, which is every invocation until a project declares one. It decides
	// nothing: whether to wait, how long, and against which budget stay above
	// this adapter.
	Dialect backend.Dialect
	// ConfigDir is the provider home this backend value asks about and, where a
	// request names none of its own, invokes under. It is what lets a diagnosis
	// ask one configured account whether it is authenticated: CheckAvailability
	// takes no request, so the account it is asking about has to be on the value
	// being asked. Empty is the machine's own provider home.
	ConfigDir string
	// StateRoot is the harness's state directory, where the services folder every
	// session is refused is found for one with no run folder of its own. A session
	// that needs it and has none is not started (backend.ServicesDirectory).
	StateRoot string
	// Context is the skills and instruction files the project's configuration
	// names. Nothing else the CLI could find is given to a role: see context.go.
	Context backend.NamedContext
	// ModelProvider is how a run reaches its model where that is not Codex's
	// own service, as the project's configuration declares it. It is written
	// into the settings file every run's home carries; nothing in the account's
	// own settings is read for it.
	ModelProvider *backend.CodexModelProvider
	// UsageWindows is where the usage limits each invocation's session record
	// carries are recorded, under the request's account (usagelimits.go). Nil
	// records nothing beyond the event log.
	UsageWindows backend.UsageWindowRecorder
}

// ProviderHomeVariable is how Codex is told which provider home to read. It is
// the provider's own variable rather than anything the harness invented, which
// is the whole of why an account is a directory here as it is for the other
// adapter: the provider already keeps one account's authentication per home, so
// pooling is naming the homes rather than handling anybody's credentials.
//
// Provenance, stated because it is weaker than the other adapter's. No recorded
// Codex run in this repository sets it; it is read from the provider's own
// documented configuration home. What it costs to be wrong is bounded and
// visible: an invocation that named a home the CLI ignored would authenticate
// where the machine is signed in, which is exactly what naming no home does, and
// `yoyo doctor` asks each account through this same variable, so a home the CLI
// does not read shows up there as an account that will not authenticate rather
// than as a run charged to somebody else's subscription.
const ProviderHomeVariable = "CODEX_HOME"

// providerEnvironmentPrefixes are the families this provider reads its own
// settings from, and so the ones an invocation's environment carries through
// from the harness's beside the allowlist every run gets. A credential under
// either -- an API key -- is dropped all the same: provider authentication is
// the login held in the provider home, never a variable.
var providerEnvironmentPrefixes = []string{"CODEX_", "OPENAI_"}

// environmentFor is the environment one invocation is made in: built from the
// allowlist rather than inherited, so nothing the harness's own environment
// happened to carry -- a Slack token exported in a shell profile, say -- reaches
// the provider or anything it goes on to start. Naming a directory adds the
// provider home on top; naming none names no provider home at all, so an
// installation with one account still authenticates where the machine is signed
// in, and the account plumbing costs it nothing.
func environmentFor(configDir string) []string {
	environment := execution.ExplicitEnvironment(nil, providerEnvironmentPrefixes...)
	if strings.TrimSpace(configDir) == "" {
		return environment
	}
	return append(environment, ProviderHomeVariable+"="+configDir)
}

// readOnlyEnvironment keeps provider authentication but drops inherited Codex
// control channels and settings. The developer's environment remains unchanged.
func readOnlyEnvironment(configDir string) []string {
	environment := execution.ExplicitEnvironment(nil)
	kept := environment[:0]
	for _, entry := range environment {
		if strings.HasPrefix(entry, "SSH_AUTH_SOCK=") {
			continue
		}
		kept = append(kept, entry)
	}
	if strings.TrimSpace(configDir) == "" {
		configDir = os.Getenv(ProviderHomeVariable)
	}
	if configDir != "" {
		kept = append(kept, ProviderHomeVariable+"="+configDir)
	}
	return kept
}

// readOnlyArgs fixes the read-only profile's companion policy on every turn,
// including resume. User settings and exec rules cannot enable integrations or
// escalation. The directory is an empty launch directory outside the repository,
// so repository configuration cannot inject MCP servers or other integrations.
// Native reads remain available, and are not limited to the repository.
func readOnlyArgs(directory string) []string {
	path, _ := json.Marshal(directory)
	args := []string{"--ignore-user-config", "--ignore-rules", "--strict-config"}
	for _, setting := range []string{
		`approval_policy="never"`,
		`web_search="disabled"`,
		`orchestrator.mcp.enabled=false`,
		`cloud.skills.enabled=false`,
		`agents.enabled=false`,
		`allow_login_shell=false`,
		`notify=[]`,
		`project_doc_max_bytes=0`,
		`tools.experimental_request_user_input.enabled=false`,
		`projects={` + string(path) + `={trust_level="untrusted"}}`,
	} {
		args = append(args, "--config", setting)
	}
	// Skills, plugins, and apps are kept out of every role by contextArgs.
	for _, feature := range []string{
		"hooks", "browser_use",
		"browser_use_external", "browser_use_full_cdp_access", "computer_use",
		"in_app_browser", "image_generation", "workspace_dependencies",
		"goals", "shell_snapshot", "multi_agent", "multi_agent_v2",
	} {
		args = append(args, "--disable", feature)
	}
	return args
}

// prepareReadOnlyLaunch resolves the repository before changing directories.
// The CLI discovers project configuration from its cwd, so read-only roles run
// from an empty directory and inspect the repository by its absolute path.
func prepareReadOnlyLaunch(directory string) (repository, launch string, err error) {
	repository, err = filepath.Abs(directory)
	if err != nil {
		return "", "", fmt.Errorf("resolve read-only repository: %w", err)
	}
	repository, err = filepath.EvalSymlinks(repository)
	if err != nil {
		return "", "", fmt.Errorf("resolve read-only repository: %w", err)
	}
	info, err := os.Stat(repository)
	if err != nil {
		return "", "", fmt.Errorf("stat read-only repository: %w", err)
	}
	if !info.IsDir() {
		return "", "", errors.New("read-only repository must be a directory")
	}
	temporary, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return "", "", fmt.Errorf("resolve temporary directory: %w", err)
	}
	relative, relErr := filepath.Rel(repository, temporary)
	if relErr != nil || relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))) {
		return "", "", errors.New("read-only launch directory must be outside the repository; configure a temporary directory outside it")
	}
	// A sibling of a nested inspection directory can still be inside the same
	// Git checkout. Check the temporary directory's ancestors before creating
	// anything, including linked worktrees whose .git is a file.
	for ancestor := temporary; ; ancestor = filepath.Dir(ancestor) {
		for _, name := range []string{".git", ".codex"} {
			if _, err := os.Stat(filepath.Join(ancestor, name)); err == nil {
				return "", "", fmt.Errorf("temporary directory has a %s ancestor; configure a temporary directory outside project configuration", name)
			} else if !os.IsNotExist(err) {
				return "", "", fmt.Errorf("inspect temporary directory ancestors: %w", err)
			}
		}
		if filepath.Dir(ancestor) == ancestor {
			break
		}
	}
	launch, err = os.MkdirTemp(temporary, "yoyodyne-codex-readonly-")
	if err != nil {
		return "", "", fmt.Errorf("create read-only launch directory: %w", err)
	}
	return repository, launch, nil
}

// dialect is what reads this invocation's stream: whatever the caller resolved
// for the backend the agent named, and this provider's own when nothing did.
func (b Backend) dialect() backend.Dialect {
	if b.Dialect == nil {
		return Dialect{}
	}
	return b.Dialect
}

// provider is the backend a result is recorded under.
func (b Backend) provider() domain.Backend {
	if b.Provider == "" {
		return domain.BackendCodex
	}
	return b.Provider
}

// adapterVersion is the compiled adapter a result is recorded as having been
// read by, taken from the one description of this backend the harness holds
// rather than restated here. A provider a project declared may be served by this
// adapter too, so its results say this version beside the provider's own name —
// which is the pair a record needs to say which harness code read what.
func adapterVersion() string {
	descriptor, _ := backend.BuiltInDescriptor(domain.BackendCodex)
	return descriptor.AdapterVersion
}

func (b Backend) binary() string {
	if b.Binary == "" {
		return "codex"
	}
	return b.Binary
}

// versionCheckTimeout is how long the executable is given to say its version.
const versionCheckTimeout = 10 * time.Second

// CheckAvailability asks the installed CLI whether it is there and whether it is
// logged in. Both answers are the provider's own: Codex holds the credentials,
// whether they came from a ChatGPT subscription or an API key, and the harness
// reports the state without managing any of it.
//
// The login state is read from the command's exit status rather than from its
// prose, because the status is the one part of the answer that does not move
// between versions. The prose is read only to say which credential is in use,
// and a sentence this adapter does not recognize leaves that unnamed rather than
// leaving the account misreported.
func (b Backend) CheckAvailability(ctx context.Context) (backend.Availability, error) {
	if b.Runner == nil {
		return backend.Availability{}, errors.New("Codex process runner is required")
	}
	binary := b.binary()
	// Both questions are asked in the home this value was built for, so a
	// diagnosis asking about one pooled account cannot be answered by another
	// account's login. Naming no directory asks where the machine is signed in,
	// which is what a single-account installation has always done.
	environment := environmentFor(b.ConfigDir)
	versionResult, err := b.Runner.Run(ctx, execution.Command{Name: binary, Args: []string{"--version"}, Env: environment, Timeout: versionCheckTimeout}, nil)
	if err != nil {
		if availability, unavailable := backend.ExecutableUnavailable(err); unavailable {
			return availability, nil
		}
		if errors.Is(err, exec.ErrNotFound) {
			return backend.NotFound(binary), nil
		}
		return backend.Availability{}, fmt.Errorf("check Codex version: %w", err)
	}
	// An executable that was found and did not answer is not a missing one. A
	// check that timed out, was cancelled with whatever asked for it, or exited
	// nonzero says which, rather than reading as "not installed": see
	// internal/backend/availability.go for the firing that read it that way.
	if versionResult.Status != execution.ProcessSucceeded {
		return backend.Availability{}, fmt.Errorf("check Codex version: %w", backend.VersionCheckFailed(ctx, binary, versionCheckTimeout, versionResult))
	}
	availability := backend.Availability{
		Installed:   true,
		Version:     strings.TrimSpace(versionResult.Stdout),
		APIProvider: "openai",
		Path:        backend.ResolvedExecutable(b.Runner),
	}

	loginResult, err := b.Runner.Run(ctx, execution.Command{Name: binary, Args: []string{"login", "status"}, Env: environment, Timeout: 10 * time.Second}, nil)
	if err != nil {
		if availability, unavailable := backend.ExecutableUnavailable(err); unavailable {
			return availability, nil
		}
		return availability, fmt.Errorf("check Codex authentication: %w", err)
	}
	availability.Authenticated = loginResult.Status == execution.ProcessSucceeded
	availability.AuthMethod = authMethod(loginResult.Stdout)
	return availability, nil
}

// authMethod names the credential the CLI said it is using. It reads the two
// the provider documents and says nothing about a sentence it does not
// recognize, because a guessed credential in an availability report is worse
// than an unnamed one.
func authMethod(status string) string {
	lowered := strings.ToLower(status)
	switch {
	case strings.Contains(lowered, "api key"):
		return "api-key"
	case strings.Contains(lowered, "chatgpt"):
		return "chatgpt"
	default:
		return ""
	}
}

// Capabilities is what this adapter can do, read from the one description of
// this backend the harness holds rather than restated here. A configuration is
// validated against that description, so an adapter that answered differently
// would be one whose capability check meant nothing.
func (Backend) Capabilities() backend.Capabilities {
	descriptor, _ := backend.BuiltInDescriptor(domain.BackendCodex)
	return descriptor.Capabilities
}

// invocationArgs is the command line one invocation is made with, each option
// placed on the command level whose own help lists it.
//
// That placement is the whole difficulty, because the CLI refuses an option on a
// level that does not take it and refuses it before anything starts. `exec`
// takes the options this adapter passes; `exec resume` takes `--json`,
// `--skip-git-repo-check`, and `--model` but not `--cd` or `--sandbox`. The
// permission profile is configuration given to `exec`, ahead of `resume`, and
// that is not a formality: asked without a provider call, codex-cli 0.160.0
// ran a resumed session under the profile given there, in both directions
// between the two profiles, rather than the one the session was saved with. It
// is never dropped to let a resume start — a session that could not be given
// its profile would run under whatever it was started with, or none.
// testdata/cli-help holds the help this was read from, and conformance_test.go
// checks every invocation against it.
func invocationArgs(request backend.RunRequest, profile, name string, directories []string, denied string, provider *backend.CodexModelProvider) []string {
	args := []string{"exec"}
	if request.Effort != "" {
		args = append(args, "--config", "model_reasoning_effort="+fmt.Sprintf("%q", request.Effort))
	}
	args = append(args, contextArgs()...)
	if profile == profileDeveloper {
		// The worktree is the directory the CLI runs in, and beside it only the
		// shared build cache and this run's own scratch folder, both in the state
		// directory, the scratch folder confirmed to be that one folder
		// (execution.PrepareDeveloperDirectories); nothing else in the state
		// directory is writable.
		writable := append([]string{request.WorkingDirectory}, directories...)
		args = append(args, "--config", `approval_policy="never"`)
		args = append(args, profileArgs(profile, name, writable, denied)...)
	}
	if profile == profileReadOnly {
		args = append(args, profileArgs(profile, name, nil, denied)...)
		args = append(args, readOnlyArgs(request.WorkingDirectory)...)
		// A read-only role reads no settings file, so how it reaches its model
		// is given here instead of in the one its home carries.
		for _, setting := range endpointSettings(provider) {
			args = append(args, "--config", setting)
		}
	}
	args = append(args, "--cd", request.WorkingDirectory)
	// Resuming continues the provider's own session, which is an acceleration
	// and never the record: what the harness knows about this work is in its own
	// durable state, and a session the provider has forgotten costs context
	// rather than work.
	if request.SessionID != "" {
		args = append(args, "resume", request.SessionID)
	}
	args = append(args,
		"--json",
		// The worktree is a Git checkout, so this changes nothing for a real run;
		// it is what lets the harness invoke the provider somewhere that is not
		// one, which the conformance check does.
		"--skip-git-repo-check",
	)
	if request.Model != "" {
		args = append(args, "--model", request.Model)
	}
	// The prompt is read from standard input rather than put on the command line.
	// It carries the role's contract and the evidence the role was given, both of
	// which are long and neither of which belongs in a process listing.
	return append(args, "-")
}

func (b Backend) Run(ctx context.Context, request backend.RunRequest) (returned backend.RunResult, runErr error) {
	if b.Runner == nil {
		return backend.RunResult{}, errors.New("Codex process runner is required")
	}
	if strings.TrimSpace(request.RunID) == "" {
		return backend.RunResult{}, errors.New("run id is required")
	}
	if strings.TrimSpace(request.WorkingDirectory) == "" {
		return backend.RunResult{}, errors.New("working directory is required")
	}
	if strings.TrimSpace(request.Prompt) == "" {
		return backend.RunResult{}, errors.New("prompt is required")
	}
	// Codex has no way to start a session with no tools at all, so it cannot
	// launch the message reader, and its descriptor says so; a query naming it
	// is refused when the configuration loads, and this refuses the rest.
	if request.MessageReader {
		return backend.RunResult{}, errors.New("Codex cannot start the message reader: it has no way to start a session with no tools at all")
	}
	if err := backend.CheckRequestSize(b, request); err != nil {
		return backend.RunResult{}, err
	}
	profile, err := profileFor(request)
	if err != nil {
		return backend.RunResult{}, err
	}
	// An architect's turn may name the clean checkout it would read, and that
	// is refused here for any other role as everywhere (backend.ReadsCheckout).
	// The architect is given no reads of it on Codex: no profile here keeps
	// reads inside one directory, and the grant exists only where the sandbox
	// confines it (docs/decisions/architect-reads-a-clean-checkout.md, point 6).
	// The turn runs as every architect turn on Codex did before.
	if _, _, err := backend.ReadsCheckout(request); err != nil {
		return backend.RunResult{}, err
	}
	// Codex has no per-tool control: what an agent may do is decided by the
	// permission profile and by nothing else. A request naming tools is therefore
	// refused rather than run with the list quietly dropped, because a caller
	// that asked for a narrower set than the profile gives would otherwise get a
	// wider one and be told nothing.
	if len(request.AllowedTools) > 0 {
		return backend.RunResult{}, errors.New("Codex runs cannot be granted a tool list; the permission profile is what scopes what an agent may do")
	}
	// Codex offers no sub-agents, so a request for them is refused rather than
	// run without them unsaid: the run decides to go without them above this
	// adapter, where its record can say so.
	if request.Subagents != nil {
		descriptor, _ := backend.BuiltInDescriptor(domain.BackendCodex)
		return backend.RunResult{}, fmt.Errorf("Codex runs cannot be given sub-agents: %s", descriptor.SubagentsUnavailable())
	}

	descriptor, _ := backend.BuiltInDescriptor(domain.BackendCodex)
	descriptor = descriptor.ForModel(request.Model)
	request.Effort = descriptor.InvocationEffort(request.Model, request.Effort)
	if request.Effort != "" && !descriptor.AcceptsEffort(request.Effort) {
		return backend.RunResult{}, fmt.Errorf("Codex model %q does not accept effort %q; accepted values: %s", request.Model, request.Effort, descriptor.DescribeEffortLevels())
	}
	defer func() {
		returned.EffortDescription = descriptor.DescribeInvocationEffort(request.Effort, returned.ResolvedEffort, returned.EffortReported)
	}()

	invocation := request
	if profile == profileReadOnly {
		repository, launch, err := prepareReadOnlyLaunch(request.WorkingDirectory)
		if err != nil {
			return backend.RunResult{}, err
		}
		defer func() {
			if err := os.RemoveAll(launch); err != nil {
				runErr = errors.Join(runErr, fmt.Errorf("remove read-only launch directory: %w", err))
			}
		}()
		request.WorkingDirectory = repository
		invocation.WorkingDirectory = launch
	}
	// Canonicalizing the inspection path can lengthen the composed prompt.
	if err := backend.CheckRequestSize(b, request); err != nil {
		return backend.RunResult{}, err
	}
	var directories []string
	repository := request.RepositoryRoot
	if repository == "" {
		repository = request.WorkingDirectory
	}
	if profile == profileDeveloper {
		directories, err = execution.PrepareDeveloperDirectories(b.StateRoot, repository, request.RunID, request.ScratchDirectory)
		if err != nil {
			return backend.RunResult{}, fmt.Errorf("prepare Codex developer sandbox: %w", err)
		}
	}
	denied, err := backend.ServicesDirectory(request, b.StateRoot)
	if err != nil {
		return backend.RunResult{}, fmt.Errorf("prepare Codex sandbox: %w", err)
	}
	name, err := profileName(profile)
	if err != nil {
		return backend.RunResult{}, err
	}
	args := invocationArgs(invocation, profile, name, directories, denied, b.ModelProvider)

	// What the role is given beside its prompt is what the project named, plus,
	// for a developer, the repository's own instruction file the CLI reads from
	// the worktree. See context.go.
	named, skills, instructions, err := backend.ReadNamedContext(b.Context, request.Role, backend.NamedRoot(request))
	if err != nil {
		return backend.RunResult{}, err
	}
	if profile == profileDeveloper {
		instructions = append(repositoryInstructions(invocation.WorkingDirectory), instructions...)
	}
	loaded := backend.NewLoaded(skills, nil, instructions)

	timeout := request.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	idleTimeout := request.IdleTimeout
	if idleTimeout == 0 {
		idleTimeout = defaultIdleTimeout
	}
	afterReplyTimeout := request.AfterReplyTimeout
	if afterReplyTimeout == 0 {
		afterReplyTimeout = defaultAfterReplyTimeout
	}
	clock := b.Clock
	if clock == nil {
		clock = execution.RealClock{}
	}

	// A provider prints credentials of its own, which the harness never held,
	// when it fails, so its output is also redacted by shape.
	redactor := execution.NewRedactor(request.RedactValues...).WithSecretShapes()
	parser := newStreamParser(request.RunID, request.Role, request.LastSequence, clock, redactor, request.EventSink, request.ReplySink, b.dialect())
	parser.account = request.AccountAlias
	parser.executable = backend.ResolvedExecutable(b.Runner)
	parser.loaded = loaded
	var parseErrors []error
	// The account this invocation is made under is the request's, falling back to
	// the one this backend value was built for. A request that names neither runs
	// where the machine is already signed in, which is what a single-account
	// installation has always done.
	configDir := request.AccountConfigDir
	if strings.TrimSpace(configDir) == "" {
		configDir = b.ConfigDir
	}
	environment := environmentFor(configDir)
	if profile == profileReadOnly {
		// Relative provider homes previously resolved from the repository. Keep
		// that account mapping when the CLI runs from the isolated directory.
		if strings.TrimSpace(configDir) == "" {
			configDir = os.Getenv(ProviderHomeVariable)
		}
		if configDir != "" && !filepath.IsAbs(configDir) {
			configDir = filepath.Join(request.WorkingDirectory, configDir)
		}
		environment = readOnlyEnvironment(configDir)
	}
	// Every invocation runs under the home the harness makes for its account,
	// never the account's own, so nothing in the account's settings reaches it.
	// See context.go.
	account, err := providerHome(configDir, request.WorkingDirectory)
	if err != nil {
		return backend.RunResult{}, err
	}
	prepared, err := prepareRunHome(runHomeStateRoot(request, b.StateRoot), request.AccountAlias, account, b.ModelProvider)
	if err != nil {
		return backend.RunResult{}, err
	}
	environment = withProviderHome(environment, prepared)
	environment = execution.WithAgentRole(environment, request.Role)
	// The run it is made for, which is how the harness finds what the session
	// started once it ends (execution.RunProcesses).
	environment = execution.WithRunIdentity(environment, request.RunID)
	if profile == profileDeveloper {
		// GOCACHE names exactly the cache the profile grants, the first of the
		// developer's directories.
		if len(directories) > 0 {
			environment = execution.WithGoBuildCacheFolder(environment, directories[0])
		}
	}
	if profile == profileDeveloper {
		// A developer reads the account's config.toml and the worktree's, and
		// every MCP server either lists is turned off by name. See mcp.go.
		args, err = b.withMCPServersOff(ctx, args, invocation.WorkingDirectory, environment)
		if err != nil {
			return backend.RunResult{}, err
		}
	}
	// What the provider is about to be sent is recorded first, and it is the
	// message the standard input below is made of; an invocation that could not
	// be recorded is not started.
	message := composeMessage(request, named)
	if request.Recorder != nil {
		posture, _ := backend.RequestPosture(request)
		if err := backend.RecordInvocation(request, backend.SentInvocation{
			Backend:          string(b.provider()),
			ProviderVersion:  b.installedVersion(ctx, configDir),
			Model:            request.Model,
			Effort:           strings.TrimSpace(request.Effort),
			Posture:          string(posture),
			WorkingDirectory: request.WorkingDirectory,
			Resumed:          request.SessionID,
			Messages:         []backend.SentMessage{message},
		}); err != nil {
			return backend.RunResult{}, err
		}
	}
	started := clock.Now()
	processResult, err := b.Runner.Run(ctx, execution.Command{
		Name: b.binary(),
		Args: args,
		Dir:  invocation.WorkingDirectory,
		// Beside the account, the invocation carries the Go build cache pointed
		// somewhere this run may write. A developer's first act is to execute the
		// project's checks, and the default cache is under the user's home, which
		// the sandbox this run is confined to does not grant: without the redirect
		// the probe dies at setup and reads as a broken toolchain. And it carries
		// the role it is made for, so the verbs that record a person's decision
		// -- pause, resume, release, approve -- can refuse a shell this agent
		// opens.
		Env:   environment,
		Stdin: strings.NewReader(message.Text()),
		// The stream this invocation is asked for is the liveness signal: every
		// line the process writes is an event, so the gap between lines is
		// exactly the gap between events.
		Timeout:     timeout,
		IdleTimeout: idleTimeout,
		// The invocation's own terminal is the end of its turn, so the stall
		// bound stops applying at it and a process still alive after it is
		// waited out as background work instead.
		Replied: parser.SawTerminal,
		// Codex runs its commands through a second program of its own, and gives
		// no way to tell a developer anything while the session goes on, so a
		// developer's session is ended with the command that was stopped. A
		// reviewer has nobody to tell.
		Watch: request.WatchSession(execution.SessionPrograms(b.binary(), "codex", "codex-code-mode-host"), request.Role == domain.RoleDeveloper, func(said string) error {
			recordErr := parser.RecordHarnessLine(said)
			if recordErr != nil {
				parseErrors = append(parseErrors, recordErr)
			}
			return recordErr
		}),
		// The budget is asked here, as the process is about to start and with
		// the account the request carries now, and the runner compares its
		// answer with that account before it starts anything.
		Permission:        invocation.BudgetPermission(),
		Account:           invocation.AccountAlias,
		AfterReplyTimeout: afterReplyTimeout,
		AfterReplyWaiting: func(account execution.AfterReply) {
			if recordErr := parser.RecordAfterReply(account); recordErr != nil {
				parseErrors = append(parseErrors, recordErr)
			}
			if request.AfterReplyWaiting != nil {
				request.AfterReplyWaiting(account)
			}
		},
		// Every line of that stream is parsed into a normalized event below, so
		// the run's event log is where an invocation too verbose to retain is
		// held whole. What the runner keeps is a diagnostic beside it, and the
		// marker in a cut copy says which of the two a reader has.
		OutputRecord: execution.EventLogOf(request.RunID),
		// A routed attempt is started behind its launch gate, so its record
		// names the process before the provider can begin; nil is an
		// invocation nothing reserved, started as it always was.
		Gate:     request.LaunchGate,
		Redactor: redactor,
	}, func(output execution.Output) {
		if output.Stream == execution.StreamStdout {
			// A line the runner cut is not an envelope any more, and nothing
			// recovers the rest of it. It is recorded as the anomaly it is and the
			// stream carries on: one line the harness could not hold is not a
			// stream it could not read, and failing the invocation over it is a
			// self-inflicted death.
			if output.LineTruncated {
				if recordErr := parser.RecordTruncatedLine(output); recordErr != nil {
					parseErrors = append(parseErrors, recordErr)
				}
				return
			}
			if parseErr := parser.ParseOutput(output); parseErr != nil {
				parseErrors = append(parseErrors, parseErr)
			}
			return
		}
		if sinkErr := parser.EmitProcessOutput(output); sinkErr != nil {
			parseErrors = append(parseErrors, sinkErr)
		}
	})
	// The session record is read once the process has ended and before the
	// result is assembled, so the event it adds is in the log on every path the
	// provider was reached, whichever way the turn went.
	if limitsErr := parser.recordUsageLimits(b.UsageWindows, backend.UsageWindowReading{
		Provider: b.provider(), Account: request.AccountAlias, Model: request.Model,
	}, prepared, started); limitsErr != nil {
		parseErrors = append(parseErrors, limitsErr)
	}
	// The result is assembled the same way on every path that ends after the
	// process ran, so a failure found once the provider has already written its
	// terminal -- an event that could not be recorded, an account of the wait
	// after it that could not be written -- is returned beside what that
	// terminal reported rather than in place of it. Codex reports usage rather
	// than cost, and the usage is what the invocation is priced from, so an
	// empty result there would record what it used as unknown.
	assemble := func() backend.RunResult {
		result := parser.Result()
		result.Backend = b.provider()
		result.AdapterVersion = adapterVersion()
		result.Loaded = loaded
		// The normalized result and events are the durable provider output. Do
		// not return the raw JSON stream as a second, potentially
		// escape-obfuscated copy.
		result.Process = processResult
		result.Process.Stdout = ""
		result.ToolVisibility.Policy = toolPolicy(profile)
		return result
	}
	// failed is the result handed back beside an error: whatever the stream
	// said, an invocation whose account could not be recorded in full is not
	// one to act on as a success.
	failed := func() backend.RunResult {
		result := assemble()
		result.IsError = true
		return result
	}
	if err != nil {
		// A program found nowhere started nothing and judged nothing, so it is
		// handed back as the wait it is (backend.ProgramMissingOutage) beside the
		// error, which still names the program for a caller that moves the turn
		// to another provider.
		if outage, missing := backend.ProgramMissingOutage(err); missing {
			return backend.RunResult{Backend: b.provider(), IsError: true, ProviderOutage: outage, LastEvent: request.LastSequence}, fmt.Errorf("run Codex: %w", err)
		}
		if parser.SawTerminal() {
			return failed(), fmt.Errorf("run Codex: %w", err)
		}
		return backend.RunResult{}, fmt.Errorf("run Codex: %w", err)
	}
	if len(parseErrors) > 0 {
		return failed(), fmt.Errorf("parse Codex stream: %w", errors.Join(parseErrors...))
	}
	// An invocation that outran what the runner retains is not an invocation that
	// failed: every line still reached the parser, so the stream was read in full.
	// The truncation is said in the same stream rather than left to a field
	// nobody opens, because a run that died of its own verbosity is what this is
	// here to stop looking like silence.
	if processResult.OutputTruncation != "" {
		if truncationErr := parser.EmitProcessOutput(execution.Output{
			Stream: execution.StreamStderr,
			Text:   processResult.OutputTruncation,
		}); truncationErr != nil {
			return failed(), fmt.Errorf("record Codex output truncation: %w", truncationErr)
		}
	}
	// Which way the wait after the terminal ended is said in the same stream as
	// the wait itself, so the log reads as a turn that ended and then its
	// background work, never as a silence.
	if processResult.AfterReply != nil {
		if recordErr := parser.RecordAfterReply(*processResult.AfterReply); recordErr != nil {
			return failed(), fmt.Errorf("record what outlived Codex's terminal: %w", recordErr)
		}
	}
	// A process that failed without writing a terminal has said whatever it had
	// to say as prose — on stderr, or on stdout in place of the events it was
	// asked for — so that is what the dialect is handed, and only then. A
	// terminal the provider did write is the provider's own account of the
	// ending and is not second-guessed by its diagnostics; a process the harness
	// stopped on time is a stop the harness already names; and a stream that
	// reported a limit and then died has been answered by the limit. What is
	// left is the CLI that refused before it wrote anything structured — an
	// expired login, an API nothing reaches — which until yoyodyne-ifd.400 ended
	// the attempt as a process failure nobody classified, on this adapter by
	// decision pending a recorded occurrence.
	//
	// A session the harness ended for the processes it started has nothing to
	// say about its provider either.
	if processResult.Status == execution.ProcessFailed && !processResult.EndedForProcesses && !parser.SawTerminal() && !parser.SawUsageLimit() {
		parser.ObservePlainOutput()
	}
	result := assemble()
	if processResult.Status == execution.ProcessCancelled || processResult.Status == execution.ProcessTimedOut || processResult.Status == execution.ProcessStalled {
		result.IsError = true
		if result.StopReason == "" {
			result.StopReason = string(processResult.Status)
		}
	}
	if !parser.SawTerminal() && processResult.Status == execution.ProcessSucceeded {
		if unrecognized := parser.FirstUnrecognized(); unrecognized != "" {
			return result, fmt.Errorf("Codex %s wrote a stream this adapter cannot read: the first event it did not recognize was %q, and no terminal it recognizes arrived", b.installedVersion(ctx, configDir), unrecognized)
		}
		return result, errors.New("Codex stream ended without a terminal event")
	}
	if processResult.Status == execution.ProcessFailed {
		result.IsError = true
		if stop, ended := processResult.EndingStop(); ended {
			result.StopReason = stop.Describe()
		}
		if result.StopReason == "" {
			result.StopReason = fmt.Sprintf("process_exit_%d", processResult.ExitCode)
		}
	}
	return result, nil
}

// installedVersion is what the CLI says its version is, for an error that has
// to name it. It is asked only once a stream has already failed to read, so an
// invocation that went well spends nothing on it, and a CLI that will not say is
// named as such rather than failing the report of the fault that mattered.
func (b Backend) installedVersion(ctx context.Context, configDir string) string {
	versionResult, err := b.Runner.Run(ctx, execution.Command{Name: b.binary(), Args: []string{"--version"}, Env: environmentFor(configDir), Timeout: versionCheckTimeout}, nil)
	if err != nil || versionResult.Status != execution.ProcessSucceeded || strings.TrimSpace(versionResult.Stdout) == "" {
		return "(version unknown)"
	}
	return strings.TrimSpace(versionResult.Stdout)
}

// SessionKeepsInstructions says a Codex session keeps the instructions its
// requests carried: composePrompt puts them in the message, which the session
// holds, so a turn resuming it need not be sent text it was already given.
func (Backend) SessionKeepsInstructions() bool { return true }

// composePrompt is what the provider is actually sent. Codex has no separate
// channel for a system prompt, so the role's contract is prepended to the
// prompt rather than dropped: a role invoked without the contract it was given
// is a role doing some other job. It is worth being plain that this is weaker
// than the other adapter, where the contract enters the provider's system
// context and the evidence cannot reach it — here the two arrive as one message,
// so evidence that tried to talk its way past the contract is arguing with text
// in the same message rather than with something above it.
//
// What the project named for the role goes between the contract and the prompt,
// so it reads as part of the role's standing instructions rather than the task.
func composePrompt(request backend.RunRequest, named string) string {
	return composeMessage(request, named).Text()
}

// composeMessage is the one message Codex is sent, as the named parts it is
// made of, so the text sent and the text recorded for the invocation are the
// same parts joined. Each part that is followed by another carries the blank
// line between them at its end.
func composeMessage(request backend.RunRequest, named string) backend.SentMessage {
	parts := backend.PartsOr(request.PromptParts, request.Prompt, backend.SentPart{Name: "first message", Origin: backend.OriginHarnessBuild()})
	if strings.TrimSpace(named) != "" {
		parts = append([]backend.SentPart{{Name: "skills and instructions the project names", Origin: "the skill and instruction files the project configuration names", Text: named + "\n\n"}}, parts...)
	}
	if strings.TrimSpace(request.SystemPrompt) != "" {
		system := backend.PartsOr(request.SystemParts, request.SystemPrompt, backend.SentPart{Name: "system instructions", Origin: backend.OriginHarnessBuild()})
		system[len(system)-1].Text += "\n\n"
		parts = append(system, parts...)
	}
	if posture, _ := backend.RequestPosture(request); posture == backend.PostureReadOnly {
		directory, _ := json.Marshal(request.WorkingDirectory)
		parts = append([]backend.SentPart{{Name: "read-only inspection note", Origin: backend.OriginHarnessBuild(), Text: "Repository available for read-only inspection: " + string(directory) + ".\nThe current directory is an empty launch directory, not the repository. Inspect and plan only; do not implement changes or request escalation.\n\n"}}, parts...)
	}
	return backend.SentMessage{Role: backend.SentUser, Parts: parts}
}

// contextWindowTokens is the window Codex compacts against: the architect's
// sessions were recorded climbing to about 250,000 tokens against a
// 258,000-token window before Codex compacted them.
const contextWindowTokens = 258_000

// ContextWindowTokens is the same for every model, since Codex states the
// window it compacts against rather than one per model.
func (Backend) ContextWindowTokens(backend.RunRequest) int {
	return contextWindowTokens
}

// RequestSize includes everything composePrompt adds. Codex turn/start refused
// input past 1,048,576 characters in the development manager's October 5 record
// (events 13747–13749). Counting UTF-8 bytes is conservative for that character
// bound, and covers the CLI's fresh and resumed turns alike. The skills and
// instruction files the project names are part of what is sent, so they are
// counted; a named file that cannot be read counts as nothing here, because Run
// refuses the invocation for it before anything is sent.
func (b Backend) RequestSize(request backend.RunRequest) (int, int) {
	named, _, _, err := backend.ReadNamedContext(b.Context, request.Role, backend.NamedRoot(request))
	if err != nil {
		named = ""
	}
	return len(composePrompt(request, named)), 1 << 20
}
