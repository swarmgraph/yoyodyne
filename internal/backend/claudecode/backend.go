package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// defaultTimeout is the total budget for one provider invocation: how long a
// run may go on at all, whether or not it is getting anywhere. It is generous
// because it answers a different question from whether the run is stuck --
// defaultIdleTimeout answers that, far sooner -- and because a run stopped for
// either reason is left resumable rather than discarded. What it exists to catch
// is an invocation that stays live and unproductive, retrying or looping, which
// no liveness signal will ever catch.
const defaultTimeout = 4 * time.Hour

// RequestSize bounds the supplied text against the API's 32 MiB request ceiling.
// JSON escaping is included; native history, reasoning and tool results are not
// visible here and remain covered by conversation session compaction and refusal
// recovery. The caller leaves room for the API's other fields. The skills and
// instruction files the project names are sent with the system prompt, so they
// are counted; a named file that cannot be read counts as nothing here, because
// Run refuses the invocation for it before anything is sent.
func (b Backend) RequestSize(request backend.RunRequest) (int, int) {
	named, _, _, err := backend.ReadNamedContext(b.Context, request.Role, backend.NamedRoot(request))
	if err != nil {
		named = ""
	}
	prompt, _ := json.Marshal(request.Prompt)
	system, _ := json.Marshal(systemPromptFor(request, named))
	return len(prompt) + len(system), 32 << 20
}

// ContextWindowTokens is the model's context window. The opus and sonnet
// families hold a million tokens: the conversations served on opus were
// recorded reading 745,000 tokens of context in one invocation. Haiku, and any
// model this does not recognize, is given the 200,000 every current Claude
// model holds.
func (Backend) ContextWindowTokens(request backend.RunRequest) int {
	if backend.ModelInFamily(request.Model, "opus", "sonnet") {
		return 1_000_000
	}
	return backend.DefaultContextWindowTokens
}

// defaultIdleTimeout bounds the gap between one event and the next. A working
// agent emits events continuously -- a thought, a tool call, its result -- so
// silence for this long means nothing is happening, and it can be far shorter
// than the total budget for exactly that reason.
const defaultIdleTimeout = 5 * time.Minute

// defaultAfterReplyTimeout bounds how long a session that has written its final
// reply is waited for when it does not exit, which is a session kept alive by
// work it started in the background. The reply is the end of the turn, so this
// is not a stall and is not bounded as one: it is a wait for the background
// work, and at the bound that work is ended rather than the turn.
const defaultAfterReplyTimeout = 5 * time.Minute

// developerSettings is what a developer run is given beyond its tools: the
// OS-level sandbox that confines Bash. The guard that stands in front of Bash
// is added for each run (notesGuardHook), because its command names this
// process's own executable.
//
// The guard is here rather than only in the repository's own agent settings
// because this is the settings source the harness owns. A developer run has
// Bash and is told to record its work with the tracker, so it is the most
// routine path to `bd update <id> --notes`, which replaces an item's notes and
// takes the goal recorded in them with it, and to `bd update <id> --status`
// with no note saying what moved the status; `yoyo goals guard` reads the
// command and refuses both.
//
// The sandbox's one network grant is `sandbox.network.allowLocalBinding`, so a
// test that starts a server on 127.0.0.1 runs in a developer's own `make test`
// instead of failing with "bind: operation not permitted". It lets Bash bind a
// local port, accept connections on it, and connect to localhost; every other
// outbound connection still goes through the CLI's filtering proxy. It names no
// domain and no write path, so which hosts a run may reach and what it may write
// are unchanged. No socket file may be connected to either: the CLI refuses
// them all unless one is allowed, and allowAllUnixSockets is given as false so
// the repository's own settings, which these outrank, cannot turn that off. docs/guides/configuration/check-environment.md says what each
// provider's developer sandbox permits on the network.
const developerSettings = `{"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,` +
	`"network":{"allowLocalBinding":true,"allowAllUnixSockets":false}}}`

// notesGuardExecutable is the program the notes guard's hook runs: this
// process's own executable, as for the reading guard (readGuardExecutable), so
// the guard is the harness's own code and does not rest on a `yoyo` being on
// the run's PATH, which a scheduler started by launchd may not have.
var notesGuardExecutable = os.Executable

// notesGuardRefusal is what a developer's session is told when the guard
// could not run at all, such as when the executable that launched it has
// since been removed.
const notesGuardRefusal = "This command was refused because the notes guard could not run: the yoyo that started this run could not be run to check it. " +
	"Every shell command is refused until the guard runs, because it is what stops a command that would destroy a work item's notes."

// notesGuardCommand is the hook command that runs the notes guard. The guard
// answers an allowed command with nothing and exit status 0, and a refused one
// with a deny decision and exit status 0; any other exit -- a missing
// executable, a crash -- is turned into a refusal with exit status 2 and the
// reason on stderr, which Claude Code shows the session, rather than the
// failed hook Claude Code would otherwise report and then run the command.
// record is the run's record file, which the guard reads for a command the
// harness stopped that the session has not been told of; empty names none.
func notesGuardCommand(record string) (string, error) {
	executable, err := notesGuardExecutable()
	if err != nil {
		return "", fmt.Errorf("find the executable that guards a developer's shell: %w", err)
	}
	named := ""
	if record != "" {
		named = execution.RunRecordVariable + "=" + shellQuote(record) + " "
	}
	return named + shellQuote(executable) + " goals guard || { echo " + shellQuote(notesGuardRefusal) + " >&2; exit 2; }", nil
}

// withNotesGuard is settings with the notes guard in front of Bash, given the
// run's record file (notesGuardCommand).
func withNotesGuard(record string) func(settings map[string]any) error {
	return func(settings map[string]any) error {
		command, err := notesGuardCommand(record)
		if err != nil {
			return err
		}
		settings["hooks"] = map[string]any{"PreToolUse": []any{map[string]any{
			"matcher": guardMatcher,
			"hooks":   []any{map[string]any{"type": "command", "command": command}},
		}}}
		return nil
	}
}

// runRecordOf is the record file of the run a session is for, and empty for a
// session of no run.
func runRecordOf(request backend.RunRequest) string {
	if request.Watch == nil {
		return ""
	}
	return request.Watch.Record
}

// developerSettingsFor is developerSettings for one run: the shared build
// cache and its own scratch folder granted for writing, and the harness's
// services folder refused.
//
// The two folders, both in the harness's state directory, are the sandbox's
// only write grants beyond what Claude Code grants a session itself: its
// working directory, its temporary directory, and the repository's Git
// directory. They are given as `sandbox.filesystem.allowWrite`, which names
// folders the sandbox adds to those and nothing wider, so nothing else in the
// state directory -- another run's scratch, the run records, any other store --
// is writable (docs/decisions/developer-run-scratch-outside-git.md,
// docs/decisions/shared-build-cache-outside-git.md). writable is what
// execution.PrepareDeveloperDirectories named: the cache, then the scratch
// folder.
//
// The services folder, beside it, is refused to every tool: to Bash by the
// sandbox's `filesystem.denyRead`, and to Read, Glob and Grep, which the sandbox
// does not confine, by a deny rule, which no allow rule outranks. Connecting to
// a socket file in it is refused with every other socket file.
// reopensServices says what stands against the repository's own settings.
//
// The scratch folder is confirmed to be the one cut for this run before it is
// granted (execution.ConfirmScratchDirectory), and the cache to be no link
// (execution.PrepareGoBuildCache); one that is not is refused with the reason,
// and the run does not start, rather than the grant being widened or dropped.
//
// The sandbox grants the session's TMPDIR, but on macOS mktemp and Java make
// their temporary files in the per-user folder under /var/folders whatever
// TMPDIR says, and that folder is not granted. A developer on macOS is
// therefore pointed at a folder inside its scratch folder for those
// (execution.PrepareScratchTemporary), which adds no write path.
func developerSettingsFor(writable []string, services, record string) (string, error) {
	return withSandboxFolders(developerSettings, writable, services, withNotesGuard(record))
}

// withBuildCache is environment with GOCACHE naming the cache a developer was
// granted, the first of its directories, or, for a session granted none, the
// shared cache under the state directory.
func withBuildCache(environment, granted []string, stateRoot string) []string {
	if len(granted) > 0 {
		return execution.WithGoBuildCacheFolder(environment, granted[0])
	}
	return execution.WithGoBuildCache(environment, stateRoot)
}

// reopensServices refuses a worktree whose checked-in settings would open what
// developerSettingsFor refuses. A developer reads that file, and the CLI merges
// its lists into the ones passed: allowRead and allowUnixSockets let a path back
// in, and an excluded command runs outside the sandbox altogether. A list passed
// cannot take an entry out of another, so the run is refused instead.
// CheckLaunchSettings refuses the same of whatever settings apply in the
// checkout; this is for the worktree, which may hold a different file.
func reopensServices(directory string) error {
	path := filepath.Join(directory, ".claude", "settings.json")
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the settings a developer's worktree carries: %w", err)
	}
	var settings struct {
		Sandbox struct {
			ExcludedCommands []json.RawMessage `json:"excludedCommands"`
			Filesystem       struct {
				Disabled  bool              `json:"disabled"`
				AllowRead []json.RawMessage `json:"allowRead"`
			} `json:"filesystem"`
			Network struct {
				AllowUnixSockets []json.RawMessage `json:"allowUnixSockets"`
			} `json:"network"`
		} `json:"sandbox"`
	}
	if err := json.Unmarshal(content, &settings); err != nil {
		return fmt.Errorf("read the settings a developer's worktree carries in %s: %w", path, err)
	}
	for _, opened := range []struct {
		key string
		set bool
	}{
		{"sandbox.filesystem.allowRead", len(settings.Sandbox.Filesystem.AllowRead) > 0},
		{"sandbox.filesystem.disabled", settings.Sandbox.Filesystem.Disabled},
		{"sandbox.network.allowUnixSockets", len(settings.Sandbox.Network.AllowUnixSockets) > 0},
		{"sandbox.excludedCommands", len(settings.Sandbox.ExcludedCommands) > 0},
	} {
		if opened.set {
			return fmt.Errorf("%s sets %s, which could open the harness's %s folder to a developer run, so the run is not started", path, opened.key, execution.ServicesDirectoryName)
		}
	}
	return nil
}

// withSandboxFolders is settings with writable as the sandbox's added write
// grants and refused as a folder no tool may read.
func withSandboxFolders(settings string, writable []string, refused string, also ...func(map[string]any) error) (string, error) {
	decoded := map[string]any{}
	if err := json.Unmarshal([]byte(settings), &decoded); err != nil {
		return "", fmt.Errorf("decode the settings a developer is given: %w", err)
	}
	sandbox, ok := decoded["sandbox"].(map[string]any)
	if !ok {
		return "", errors.New("the settings a developer is given carry no sandbox to grant a scratch directory in")
	}
	sandbox["filesystem"] = map[string]any{"allowWrite": writable, "denyRead": []string{refused}}
	decoded["permissions"] = map[string]any{"deny": readDenyRules(refused)}
	for _, add := range also {
		if err := add(decoded); err != nil {
			return "", err
		}
	}
	encoded, err := json.Marshal(decoded)
	if err != nil {
		return "", fmt.Errorf("encode the settings a developer is given: %w", err)
	}
	return string(encoded), nil
}

// readDenyRules refuse the file tools a folder and everything in it. A path rule
// reads a leading `//` as an absolute path.
func readDenyRules(folder string) []string {
	return []string{"Read(/" + folder + ")", "Read(/" + folder + "/**)"}
}

// toolFreeSettings is the settings a session with no tools is launched with:
// the services folder refused for reading.
//
// Holding no tool is not enough. The CLI reads a file its prompt names with an
// @ in front, wherever it is, and sends what it holds to the model, under
// `--tools ""` and `--safe-mode` as under anything else, and a prompt carries
// text the harness did not write. A Read deny rule refuses that however the path
// is spelled: through a link, in another case, quoted, or relative. Claude Code
// 2.1.332 was found to do both against a local stand-in for the provider, and
// TestTheInstalledCLIIsRefusedTheServicesFolderInAPrompt asks the installed one.
func toolFreeSettings(services string) (string, error) {
	encoded, err := json.Marshal(map[string]any{"permissions": map[string]any{"deny": readDenyRules(services)}})
	if err != nil {
		return "", fmt.Errorf("encode the settings a session with no tools is given: %w", err)
	}
	return string(encoded), nil
}

// developerTools scopes built-in writes to the worktree project root. Bash is
// separately confined by Claude Code's OS-level sandbox settings below.
var developerTools = []string{"Bash", "Read", "Edit(/**)", "Write(/**)", "Glob", "Grep"}

// developerToolArgs are the tool flags a session that writes its worktree is
// launched with: --tools naming the tools its rules allow, so the session is
// offered those and no other, and --allowedTools with the rules themselves.
//
// The allow rules alone do not do it. Without --tools the CLI offers every
// tool it has, and in a session nobody can answer it refuses each one no rule
// allows, so a developer was offered tools it could only be refused: the web
// tools, the sub-agent tool and the built-in agents it lists, among them one
// that reads web pages and whose every read the session refused. Naming the
// tools takes those out of what the session is offered, and with WebFetch gone
// the CLI no longer lists that agent at all. The sub-agent tool is named only
// where the run's sub-agent setting added its rule (subagents.go).
func developerToolArgs(rules []string) []string {
	return append([]string{"--tools", strings.Join(toolNames(rules), ","), "--allowedTools"}, rules...)
}

// toolNames are the tools a list of allow rules names, each once, in order: a
// rule's scope in parentheses is the rule's, and --tools takes names alone.
func toolNames(rules []string) []string {
	seen := map[string]bool{}
	var names []string
	for _, rule := range rules {
		name := rule
		if open := strings.IndexByte(rule, '('); open >= 0 {
			name = rule[:open]
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

// The session mode a role's invocation runs under, one per posture. Which mode
// a role gets is settled here and nowhere else: the request carries no mode, so
// there is no caller who can name one and no path by which a role receives a
// session somebody else chose for it.
//
// Neither is "plan", and that is the point of them. Plan mode is the
// interactive layer's workflow rather than a permission: Claude Code puts its
// own planning instructions into the session's system prompt -- do not execute
// yet, write a plan file, launch Explore and Plan agents, finish by calling
// ExitPlanMode -- and a harness-invoked role receives them on top of a role
// contract that says the opposite. The reviewer on run
// run-fe0ad8461100ca399c4d2dee371afd53 read them beside a contract forbidding it
// tools and requiring one JSON verdict, followed its contract, and reported the
// injection; nothing but its own judgement made that the outcome. The same
// instructions reaching a developer forbid the edits the run exists to make.
//
// worktreeWriteSessionMode lets an agent whose work is editing a worktree apply
// its edits without a prompt nobody is there to answer.
//
// readOnlySessionMode is the mode that grants nothing: every tool use asks for
// approval, and a non-interactive invocation has nobody to give it. It stands
// behind the tool lists below rather than instead of them -- a role with no
// tools has nothing to ask about, and a reviewer's reads inside its worktree
// need no approval -- so what it adds is that anything else, a read outside the
// worktree or a command the reviewer's settings do not name, is refused rather
// than run.
const (
	worktreeWriteSessionMode = "acceptEdits"
	readOnlySessionMode      = "manual"
)

// toolPolicy is the tool access a session launched here is held to, as the
// harness compares the calls it makes against it: the developer's tools for a
// session that writes its worktree, the reviewer's reads (reviewerTools) for a
// session that inspects one directory, and none for every other.
func toolPolicy(inspects, readOnly bool) backend.ToolPolicy {
	switch {
	case !readOnly:
		return backend.ToolPolicyDeveloper
	case inspects:
		return backend.ToolPolicyInspection
	default:
		return backend.ToolPolicyNone
	}
}

// readOnlyTools is intentionally empty, and no caller can add to it. The
// product manager, the architect, the development manager, and a program
// manager receive bounded repository and tracker evidence; disabling tools
// prevents injected evidence from reading outside that evidence and
// exfiltrating unrelated local files, and is what makes "this role runs
// nothing" enforced rather than asked for. A product manager does change the
// work tracker and an architect does decide what a design says, and none of
// that happens here: the harness carries out validated actions on their behalf,
// so the authority never takes the form of a tool this process could be talked
// into using.
//
// The reviewer is the exception, and the adapter makes it rather than any
// caller: see reviewerTools. The architect's turn that reads its clean checkout
// is given exactly the same, confined to that checkout rather than a worktree
// (backend.ReadsCheckout); no other management role is.
var readOnlyTools = []string{}

// reviewerTools are the tools a reviewer is given: reads of the worktree under
// review, and nothing that changes it. A reviewer started with none still tried
// to read -- the contract asks it to check callers, tests, and documentation --
// and wrote its tool calls out as text, which runs nothing; it then reported
// that every read returned nothing and judged from what it was handed, and a
// long enough block of such calls kept the session silent past the idle bound
// (docs/history/diagnoses/yoyodyne-ifd-428-89-reviewer-silences.md). Codex's reviewer
// has had read-only inspection all along; this is the same posture on Claude
// Code, held tighter.
//
// What holds it read-only:
//
//   - Only these four tools exist in the session (--tools); there is no Edit,
//     Write, web, or agent tool to be talked into using.
//   - Read, Glob, and Grep need no approval inside the working directory, which
//     is the worktree, and outside it they ask, which a non-interactive session
//     refuses. So the files a reviewer can open are the worktree's.
//   - Bash runs only the read-only Git commands in reviewerGitCommands, and
//     none of them with a path outside the worktree, an option that reads or
//     runs something outside the repository, or shell expansion. The guard the
//     settings' hook runs before every call holds that in code
//     (GuardReadingTool), and also refuses Read, Glob and Grep any path outside
//     the worktree; the permission rules (reviewerRefusedPatterns) say the same
//     again behind it. Bash runs inside the OS sandbox with the worktree
//     refused for writing and no network.
//   - Git is told to take no optional lock, so `git status` does not rewrite the
//     index it reads (reviewerEnvironment).
//
// Git reads the object store, which for a linked worktree is outside it, and
// that is the one read this allows beyond the worktree's own files.
var reviewerTools = []string{"Read", "Glob", "Grep", "Bash"}

// reviewerGitCommands are the Git subcommands a reviewer's shell may run, each
// of which reads history or the tree and writes nothing.
//
// `git grep` and `git blame` are left out on purpose, though both only read.
// Each has an option that reaches outside the repository -- grep's -O runs any
// program on the files it matched, blame's --contents prints any file -- and
// Git accepts a short option bundled with others (-nOcat) and a long one cut
// to any unambiguous prefix (--cont), so no pattern over the command line
// refuses every spelling. The Grep tool searches the worktree, and `git show
// <commit>:<path>` and `git log -L` read what the two would have.
var reviewerGitCommands = []string{
	"log", "show", "diff", "status", "ls-files", "ls-tree",
	"cat-file", "rev-parse", "rev-list", "merge-base",
}

// reviewerRefusedPatterns are the parts of a command line that would carry an
// allowed Git command outside the repository, run another program, or write a
// file. A deny rule outranks the allow rules above, wherever the part appears
// in the command.
//
//   - A path outside the worktree: one beginning with /, ~ or ../, after a
//     space, a tab, a quote, or an `=`. `git diff` given a path outside the
//     repository compares the two files without asking for --no-index.
//   - Any redirection, < or >. `git cat-file --batch-check </etc/passwd`
//     prints each line of the file it is fed back as a missing object, so a
//     command that reads only the repository can be handed any file this way;
//     no read the reviewer needs redirects anything.
//   - --no-index, which compares any two files on the machine.
//   - -O and --orderfile, which read a file to order the output by.
//   - --output, which writes a file.
//   - --ext-diff, --textconv, and --filters, which run a program the
//     configuration names.
//   - Shell expansion, $ and backquotes, which can put any of the above into a
//     command after this list has read it.
//
// Long options are matched by their shortest unambiguous prefix, because Git
// accepts any. -O can still hide inside a bundle of short options, as in
// `git diff -pO<file>`; what that reaches is the order of the output, never
// the file's content.
var reviewerRefusedPatterns = []string{
	"* /*", "* '/*", "* \"/*", "*=/*",
	"* ~*", "* '~*", "* \"~*", "*=~*",
	"*../*", "* ..", "* .. *",
	"* --no-i*", "* -O*", "* --ord*", "* --out*",
	"* --ext*", "* --textc*", "* --filt*",
	"*\t/*", "*\t~*",
	"*<*", "*>*",
	"*$*", "*`*",
}

// reviewerSettings is the settings a reviewer is launched with in directory:
// the sandbox its shell runs in, the commands it may run there, and the services
// folder refused as a developer is refused it, to its shell, its file tools, and
// every socket file.
//
// The sandbox refuses writes to the worktree, which it would otherwise allow
// as the working directory, and allows no network. It is required to be running
// (failIfUnavailable), never falls back to running a command unsandboxed, and
// does not approve a command just because it is sandboxed. The allow list is not
// the whole of what runs, because the CLI runs commands it counts as read-only
// with no rule; the guard the settings' hook runs before every tool call is
// (readguard.go), and it refuses every program but Git and every path outside
// the worktree. The worktree is named in both spellings an
// absolute path takes -- the leading `//` the CLI's own path rules use and the
// plain one its sandbox runtime reads -- so the refusal does not rest on which
// of them this version applies; the other names a path that does not exist.
func reviewerSettings(directory, services string) (string, error) {
	worktree, err := filepath.Abs(directory)
	if err != nil {
		return "", fmt.Errorf("resolve the worktree a reviewer reads: %w", err)
	}
	allow := make([]string, 0, 2*len(reviewerGitCommands))
	for _, command := range reviewerGitCommands {
		allow = append(allow, "Bash(git "+command+")", "Bash(git "+command+" *)")
	}
	deny := make([]string, 0, len(reviewerRefusedPatterns))
	for _, pattern := range reviewerRefusedPatterns {
		deny = append(deny, "Bash("+pattern+")")
	}
	deny = append(deny, readDenyRules(services)...)
	hooks, err := readGuardHook(worktree)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(map[string]any{
		"sandbox": map[string]any{
			"enabled":                  true,
			"failIfUnavailable":        true,
			"allowUnsandboxedCommands": false,
			"autoAllowBashIfSandboxed": false,
			"network":                  map[string]any{"allowAllUnixSockets": false},
			"filesystem":               map[string]any{"denyWrite": []string{"/" + worktree, worktree}, "denyRead": []string{services}},
		},
		"permissions": map[string]any{"allow": allow, "deny": deny},
		"hooks":       hooks,
	})
	if err != nil {
		return "", fmt.Errorf("encode the settings a reviewer is given: %w", err)
	}
	return string(encoded), nil
}

// reviewerToolsNote tells the reviewer what its tools are, so that it reads
// with the ones it has rather than spending a review on commands its settings
// refuse: a review whose every read was refused is asked again, and a second
// one ends the run (internal/review). It is generated from the lists above, so
// it cannot promise a command they do not allow.
var reviewerToolsNote = func() string {
	commands := make([]string, 0, len(reviewerGitCommands))
	for _, command := range reviewerGitCommands {
		commands = append(commands, "git "+command)
	}
	return "Your tools in this session: Read, Glob, and Grep for files inside the worktree under review, and Bash for these Git commands only: " +
		strings.Join(commands, ", ") + ". Bash runs one Git command at a time: it refuses any other program, a pipe or a second command, a path outside the worktree, a redirection with < or >, $ or backquotes, " +
		"and the options --no-index, -O, --orderfile, --output, --ext-diff, --textconv, and --filters. Search file contents with Grep rather than git grep, " +
		"and read a file at a commit with git show <commit>:<path>."
}()

// checkoutToolsNote is the same for the architect's turn reading its clean
// checkout: the tools are the reviewer's, and the directory they reach is the
// checkout the session runs in. Nothing in it can be changed, and nothing is
// reached over the network.
var checkoutToolsNote = strings.Replace(reviewerToolsNote, "files inside the worktree under review", "files inside the clean checkout of the target branch this session runs in", 1) +
	" Nothing in the checkout can be changed, and no tool reaches the network."

// GivesCheckoutReads says an architect's turn naming its checkout is given the
// reviewer's reads of it here, because this sandbox keeps them inside it
// (backend.CheckoutReadsGiver).
func (Backend) GivesCheckoutReads() bool { return true }

// inspectionNote is the note telling a session that inspects one directory
// what its tools are, and empty for a session that holds none.
func inspectionNote(request backend.RunRequest) string {
	if request.Role == domain.RoleReviewer {
		return reviewerToolsNote
	}
	if _, reads, _ := backend.ReadsCheckout(request); reads {
		return checkoutToolsNote
	}
	return ""
}

// systemPromptFor is what an invocation appends to the provider's own system
// prompt: the harness's contract, for a reviewer what its tools are, and what
// the project named for the role.
func systemPromptFor(request backend.RunRequest, named string) string {
	return systemMessage(request, named).Text()
}

// systemMessage is that system prompt as the named parts it is made of, so the
// text the provider is sent and the text recorded for the invocation are the
// same parts joined. Nothing is sent that this does not return: an empty
// message means there is no system prompt to append.
func systemMessage(request backend.RunRequest, named string) backend.SentMessage {
	parts := backend.PartsOr(request.SystemParts, request.SystemPrompt, backend.SentPart{Name: "system instructions", Origin: backend.OriginHarnessBuild()})
	if note := inspectionNote(request); note != "" {
		name := "reviewer tools note"
		if request.Role != domain.RoleReviewer {
			name = "checkout tools note"
		}
		parts = appendNamedPart(parts, backend.SentPart{Name: name, Origin: backend.OriginHarnessBuild(), Text: note})
	}
	parts = appendNamedPart(parts, backend.SentPart{Name: "skills and instructions the project names", Origin: "the skill and instruction files the project configuration names", Text: named})
	return backend.SentMessage{Role: backend.SentSystem, Parts: parts}
}

// reviewerEnvironment is what a reviewer's shell is told beside the
// invocation's own environment: take no optional lock, so a read such as `git
// status` leaves the worktree's index as it found it, and page nothing.
var reviewerEnvironment = [][2]string{
	{"GIT_OPTIONAL_LOCKS", "0"},
	{"GIT_PAGER", "cat"},
	{"PAGER", "cat"},
}

// stableSystemPromptFlag keeps the per-machine facts out of the part of the
// prompt a provider caches, so the harness's one-shot invocations share a prefix
// instead of each paying to write its own.
//
// Claude Code assembles its own system prompt above whatever the harness
// appends, and one of its sections states the working directory and whether that
// directory is a git worktree. A review runs in the developer's worktree, whose
// path carries the work item and a per-run suffix, so that one section makes the
// whole cached block unique to a single review — and the review contract, the
// reviewer persona, and everything else identical across every review sits
// behind it, off the shared prefix. This flag moves those sections into the
// first user message, where they still reach the role and no longer decide what
// the cache key is. Moved rather than dropped is the provider's documented
// behaviour and is what its shipped code does: the excluded sections are
// rebuilt into a record and prepended to the messages as one user message before
// the model is called. It applies only where the default system prompt is
// appended to rather than replaced, which is what this backend does and what
// TestAOneShotInvocationSharesItsPrefixAndTheDevelopersDoesNot holds it to.
//
// It is the read-only roles' and not the developer's. Their invocation is a
// single short turn with no session to resume, so the cached prefix is the only
// thing they could ever read back; the developer's session re-reads its own
// conversation on every turn and already reads almost all of its input from the
// cache, and moving what a tool-using agent is told about its own working
// directory is a change to that role rather than to what it is charged.
//
// What it is worth is measured rather than assumed: before this, the reviewer's
// invocations reported a cache read of exactly nothing across every recorded
// run, while writing their whole prompt into the cache at the write rate. See
// docs/history/experiments/review-prompt-cache.md.
const stableSystemPromptFlag = "--exclude-dynamic-system-prompt-sections"

// gitSnapshotVariable, set, keeps Claude Code from taking a snapshot of the
// working directory's git status — the current branch, the files changed, and
// the latest commits — for the context it sends.
//
// It is the management roles'. With stableSystemPromptFlag that snapshot is
// sent as the first user message, ahead of the recurring turn's own message, so
// it sits in front of the part of the briefing marked for the cache
// (promptInput). Those roles run in the project's own checkout, whose main branch
// moves whenever a change lands, which is every few minutes, so the snapshot
// differed between nearly every two passes and the next pass read only the
// instructions block from the cache, writing the work items and the rest of the
// briefing again. Measured over the morning after that marker went live, every
// pass whose briefing was unchanged read it back when the checkout had not moved
// since the role's previous pass and wrote it again when it had, with no
// exception. A management role has no tools and reads the repository only
// through the harness, so the snapshot told it nothing it acts on.
//
// Set to 1 it turns the snapshot off, replacing any value the harness's own
// environment carried through (Claude Code 2.1.322, read from its shipped code:
// the variable, where set, decides before the includeGitInstructions setting),
// and it also drops the commit and pull request instructions it gives an agent
// holding a shell, which a management role never holds. It is not the reviewer's
// or the developer's: the reviewer's message is the patch, unique to its review,
// so nothing after the snapshot is read back by anybody, and the developer works
// in its worktree with git.
const gitSnapshotVariable = "CLAUDE_CODE_DISABLE_GIT_INSTRUCTIONS"

// attachmentsVariable, set to 1, keeps Claude Code from reading a file its
// prompt names with an @ in front and sending what the file holds to the model.
//
// It is every session's that is launched with no tools (`--tools ""`): a
// management conversation or recurring pass, a helper answering for a role, a
// developer its role definition holds read-only. Holding no tool is not enough
// on its own, because the CLI reads such a file wherever it is, under `--tools
// ""` and `--safe-mode` as under anything else, and the prompt of such a session
// carries text the harness did not write -- a work item, a report, a message --
// so without this a line in that text could have the role sent any file on the
// machine. Set to 1 it replaces whatever value the harness's own environment
// carried through, so nothing there turns attachments back on. The developer and
// the reviewer, which read files with tools of their own, are left as they were.
// TestTheInstalledCLISendsNoFileAToolFreePromptNames asks the installed CLI.
const attachmentsVariable = "CLAUDE_CODE_DISABLE_ATTACHMENTS"

// promptCacheLifetimeVariable is how Claude Code is told how long what an
// invocation writes into the provider's cache is kept: "5m" or "1h". Unset, the
// provider chooses an hour on a subscription, and an hour is billed at double
// the fresh rate against a quarter over for five minutes.
//
// singleTurnCacheLifetime is what the reviewer's invocations are given. A
// review is one turn nobody resumes, and what it writes into the cache is
// almost all the patch it is judging — unique to that review and never read
// back by anything. The after-window measurement of yoyodyne-ifd.205 found the
// flag above doing what it was meant to: every review reads its shared prefix,
// which is the provider's own static system prompt plus the appended contract
// and persona, some six thousand tokens. Everything past that, tens of
// thousands to a hundred and thirty thousand tokens a review, was written at
// the hour's premium for nobody. The shorter lifetime cuts that premium from
// double to a quarter over and keeps the prefix read where the next review
// follows inside five minutes, which one in five does; modelled over the 638
// reviews of that window it is a seventh of the review phase's cost
// (docs/history/diagnoses/yoyodyne-ifd-424-one-shot-cache-reads.md).
//
// It is the reviewer's alone. The developer's session re-reads its own
// transcript on every turn, and nothing here sets a lifetime for it, so it keeps
// the provider's choice.
//
// conversationCacheLifetime is what the management roles' invocations are
// given. Their sessions resume a transcript that is the cached prefix between an
// operator's messages, and every recurring turn starts a new session whose
// instructions block, which ends with the unchanging part of the product
// briefing (internal/chat/passcontext.go), is read from the cache the role's
// previous turn wrote, as is the opening of its message where it is unchanged
// (promptInput). Those turns come about 45 minutes apart, so a lifetime of
// five minutes would expire before the next could read it. It is set rather
// than left to the provider because the provider's choice is an hour only on a
// subscription.
const (
	promptCacheLifetimeVariable = "CLAUDE_CODE_PROMPT_CACHE_TTL"
	singleTurnCacheLifetime     = "5m"
	conversationCacheLifetime   = "1h"
)

// conversationRole reports a management role, whose invocations are
// conversation turns and recurring turns rather than runs.
func conversationRole(role domain.AgentRole) bool {
	return role != domain.RoleDeveloper && role != domain.RoleReviewer
}

// singleTurnRole reports a role whose every invocation is one turn nobody
// resumes, which is the reviewer: a review is a separate provider invocation
// with no session to resume, by the contract in internal/review.
func singleTurnRole(role domain.AgentRole) bool {
	return role == domain.RoleReviewer
}

// promptCacheLifetimeFor is the lifetime an invocation for role is given, and
// empty where the provider keeps its own choice.
func promptCacheLifetimeFor(role domain.AgentRole) string {
	switch {
	case singleTurnRole(role):
		return singleTurnCacheLifetime
	case conversationRole(role):
		return conversationCacheLifetime
	}
	return ""
}

// promptInput is what an invocation writes to the provider's standard input,
// and the arguments that say how to read it.
//
// Claude Code reads a plain prompt as one block of one message, and marks the
// end of the last message for its provider to cache. A recurring turn's message
// opens with the part of its briefing that is the same from one turn to the
// next and ends with what is not (internal/chat/passcontext.go), so with one
// block the opening was written into the cache afresh every turn and never read
// back. Where the request names an opening (CachedPromptBytes), the message is
// sent as Claude Code's stream-json input instead: one user message of two text
// blocks, the first being that opening and carrying its own cache marker. Claude
// Code passes a marker on a block it is given through unchanged, keeps it on the
// message when the session is resumed, and marks the end of the last message as
// before, which is four markers with the two it puts on the instructions — the
// provider's limit — and the run's output is the same stream either way. That was
// established against Claude Code 2.1.322 by recording the requests it sent to a
// stand-in for the provider.
//
// The marker carries the lifetime the invocation's other markers are given,
// because the provider refuses a request whose markers of an hour follow one of
// five minutes, and a marker with no lifetime is five minutes. An invocation
// whose lifetime this adapter does not set — the developer's — is sent the plain
// prompt, since its markers' lifetime is the provider's choice and not known
// here.
func promptInput(request backend.RunRequest) (stdin string, args []string, err error) {
	opening := request.CachedPromptBytes
	lifetime := promptCacheLifetimeFor(request.Role)
	// An opening that does not end on a whole character would be sent changed,
	// so it is sent plain.
	if opening <= 0 || opening >= len(request.Prompt) || lifetime == "" || !utf8.RuneStart(request.Prompt[opening]) {
		return request.Prompt, nil, nil
	}
	type cacheControl struct {
		Type string `json:"type"`
		TTL  string `json:"ttl"`
	}
	type textBlock struct {
		Type         string        `json:"type"`
		Text         string        `json:"text"`
		CacheControl *cacheControl `json:"cache_control,omitempty"`
	}
	type message struct {
		Role    string      `json:"role"`
		Content []textBlock `json:"content"`
	}
	type userLine struct {
		Type    string  `json:"type"`
		Message message `json:"message"`
	}
	line, err := json.Marshal(userLine{Type: "user", Message: message{Role: "user", Content: []textBlock{
		{Type: "text", Text: request.Prompt[:opening], CacheControl: &cacheControl{Type: "ephemeral", TTL: lifetime}},
		{Type: "text", Text: request.Prompt[opening:]},
	}}})
	if err != nil {
		return "", nil, fmt.Errorf("compose the message Claude Code reads from its standard input: %w", err)
	}
	return string(line) + "\n", []string{"--input-format", "stream-json"}, nil
}

// withPromptCacheLifetime sets the lifetime on an invocation's environment,
// replacing one the harness's own environment carried through: the lifetime is
// this adapter's decision about the invocation's shape, and an operator's
// setting for their own interactive sessions is not a decision about the
// harness's reviews.
func withPromptCacheLifetime(environment []string, lifetime string) []string {
	kept := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if strings.HasPrefix(entry, promptCacheLifetimeVariable+"=") {
			continue
		}
		kept = append(kept, entry)
	}
	return append(kept, promptCacheLifetimeVariable+"="+lifetime)
}

// readOnlyRole reports whether a role reasons over supplied evidence rather than
// reaching outside it. Such a role gets no tools and cannot be given them.
//
// Which roles those are is the contract's to say rather than this adapter's: it
// is the same statement a backend makes when it declares which postures it can
// hold, and a provider validated against one table and run against another is a
// provider whose configuration says nothing. A role nobody has decided a posture
// for has no posture at all, so it is neither read-only here nor supported by
// this backend, and it reaches the refusal in Run.
func readOnlyRole(role domain.AgentRole) bool {
	return backend.PostureFor(role) == backend.PostureReadOnly
}

// sessionModeFor is the mode a role's session runs under, read off the posture
// the contract holds for that role rather than decided again here. A role whose
// posture nobody has decided never reaches this: Run refuses it first.
func sessionModeFor(role domain.AgentRole) string {
	if readOnlyRole(role) {
		return readOnlySessionMode
	}
	return worktreeWriteSessionMode
}

// supportedRole reports whether this backend knows how to assemble an
// invocation for a role: which tools it gets and which permission mode it may
// run under. A role nobody has decided that for is refused rather than
// defaulted, because the only default available would be the developer's, and
// silently granting a shell to a role meant to have none is the failure this
// guard exists to prevent.
func supportedRole(role domain.AgentRole) bool {
	return role == domain.RoleDeveloper || readOnlyRole(role)
}

type Backend struct {
	Runner execution.ProcessRunner
	Binary string
	Clock  execution.Clock
	// Provider is the backend identifier this invocation is recorded under, and
	// is empty for Claude Code itself. A project that declared a provider running
	// on this adapter is a different backend from the one that ships here, and
	// what a run, a conversation, and a line of spend record has to be the
	// backend the agent named rather than the adapter that happened to launch it.
	Provider domain.Backend
	// Dialect is how what the provider says is read: which reports are limits,
	// which are retries the provider is taking itself, and when a limit lifts.
	// Empty is this provider's own dialect, which is every invocation until a
	// project declares one; a declared provider supplies its own as data.
	//
	// It decides nothing. Whether to wait, how long, and against which budget
	// stay above this adapter, which is what keeps a declared provider from being
	// able to spend an account.
	Dialect backend.Dialect
	// ConfigDir is the provider configuration directory this backend value asks
	// about and, where a request names none of its own, invokes under. It is what
	// lets a diagnosis ask one configured account whether it is authenticated:
	// CheckAvailability takes no request, so the account it is asking about has to
	// be on the value being asked. Empty is the machine's own provider home.
	ConfigDir string
	// MachineLoad reads the machine's one-minute load average and its cores, by
	// which the launch settings check scales its time limit. Nil is
	// gitworktree.MachineLoad; a test supplies the load it is about.
	MachineLoad func() (load float64, cores int, ok bool)
	// StateRoot is the harness's state directory, where the services folder every
	// session is refused is found for one with no run folder of its own. A session
	// that needs it and has none is not started (backend.ServicesDirectory).
	StateRoot string
	// Context is the skills and instruction files the project's configuration
	// names. Nothing else the CLI could find is given to a role: see context.go.
	Context backend.NamedContext
	// UsageWindows is where the usage windows each invocation hears reported are
	// recorded as they arrive, under the request's account. Nil records nothing
	// beyond the event log.
	UsageWindows backend.UsageWindowRecorder
}

// ProviderHomeVariable is how Claude Code is told which provider home to
// read. It is the provider's own variable rather than anything the harness
// invented, which is the whole of why an account is a directory here: the
// provider already keeps one account's authentication per home, so pooling is
// naming the homes rather than handling anybody's credentials.
//
// It is this adapter's rather than the contract's for the same reason the
// dialect is: how a provider is pointed at one account's credentials is that
// provider's own vocabulary, and a contract that named this variable would be
// naming Claude Code's spelling of an answer. What generalizes is the request's
// AccountConfigDir; what does not is that this provider reads it from here.
const ProviderHomeVariable = "CLAUDE_CONFIG_DIR"

// providerEnvironmentPrefixes are the families this provider reads its own
// settings from, and so the ones an invocation's environment carries through
// from the harness's beside the allowlist every run gets. A credential under
// either -- an API key, an OAuth token -- is dropped all the same: provider
// authentication is the login held in the provider home, never a variable.
var providerEnvironmentPrefixes = []string{"CLAUDE_", "ANTHROPIC_"}

// scratchTemporaryApplies is whether a developer session is given its own
// temporary folder for the programs that ignore TMPDIR, which is macOS only:
// elsewhere mktemp and Java read TMPDIR or /tmp, which the sandbox grants. A
// variable so a test on any machine can ask for either answer.
var scratchTemporaryApplies = runtime.GOOS == "darwin"

// environmentFor is the environment one invocation is made in: built from the
// allowlist rather than inherited, so nothing the harness's own environment
// happened to carry -- a Slack token exported in a shell profile, say -- reaches
// the provider or anything it goes on to start. Naming a directory adds the
// provider home on top; naming none names no provider home at all, so an
// installation with one account still authenticates where the machine is signed
// in, and the account plumbing costs it nothing. What the invocation is finally
// given is this plus the run's build cache, which every run gets whether or not
// it named an account.
func environmentFor(configDir string) []string {
	environment := execution.ExplicitEnvironment(nil, providerEnvironmentPrefixes...)
	if strings.TrimSpace(configDir) == "" {
		return environment
	}
	return append(environment, ProviderHomeVariable+"="+configDir)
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
		return domain.BackendClaudeCode
	}
	return b.Provider
}

// adapterVersion is the compiled adapter a result is recorded as having been
// read by, taken from the one description of this backend the harness holds
// rather than restated here. A provider a project declared is served by this
// adapter too, so its results say this version beside the provider's own name —
// which is the pair a record needs to say which harness code read what.
func adapterVersion() string {
	descriptor, _ := backend.BuiltInDescriptor(domain.BackendClaudeCode)
	return descriptor.AdapterVersion
}

// versionCheckTimeout is how long the executable is given to say its version.
const versionCheckTimeout = 10 * time.Second

// unknownVersion is installedVersion's answer where the CLI would not say.
const unknownVersion = "(version unknown)"

// installedVersion is what the CLI says its version is, for the record of an
// invocation, and unknownVersion where it would not say: a record of what was
// sent is worth keeping even when the program will not name itself.
func (b Backend) installedVersion(ctx context.Context, configDir string) string {
	result, err := b.Runner.Run(ctx, execution.Command{Name: b.binary(), Args: []string{"--version"}, Env: environmentFor(configDir), Timeout: versionCheckTimeout}, nil)
	if err != nil || result.Status != execution.ProcessSucceeded || strings.TrimSpace(result.Stdout) == "" {
		return unknownVersion
	}
	return strings.TrimSpace(result.Stdout)
}

func (b Backend) CheckAvailability(ctx context.Context) (backend.Availability, error) {
	if b.Runner == nil {
		return backend.Availability{}, errors.New("Claude Code process runner is required")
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
		return backend.Availability{}, fmt.Errorf("check Claude Code version: %w", err)
	}
	// An executable that was found and did not answer is not a missing one. A
	// check that timed out, was cancelled with whatever asked for it, or exited
	// nonzero says which, rather than reading as "not installed": see
	// internal/backend/availability.go for the firing that read it that way.
	if versionResult.Status != execution.ProcessSucceeded {
		return backend.Availability{}, fmt.Errorf("check Claude Code version: %w", backend.VersionCheckFailed(ctx, binary, versionCheckTimeout, versionResult))
	}
	availability := backend.Availability{Installed: true, Version: strings.TrimSpace(versionResult.Stdout), Path: backend.ResolvedExecutable(b.Runner)}

	authResult, err := b.Runner.Run(ctx, execution.Command{Name: binary, Args: []string{"auth", "status", "--json"}, Env: environment, Timeout: 10 * time.Second}, nil)
	if err != nil {
		if availability, unavailable := backend.ExecutableUnavailable(err); unavailable {
			return availability, nil
		}
		return availability, fmt.Errorf("check Claude Code authentication: %w", err)
	}
	var status struct {
		LoggedIn    bool   `json:"loggedIn"`
		AuthMethod  string `json:"authMethod"`
		APIProvider string `json:"apiProvider"`
	}
	if err := json.Unmarshal([]byte(authResult.Stdout), &status); err != nil {
		return availability, fmt.Errorf("decode Claude Code authentication status: %w", err)
	}
	availability.Authenticated = status.LoggedIn
	availability.AuthMethod = status.AuthMethod
	availability.APIProvider = status.APIProvider
	return availability, nil
}

// Capabilities is what this adapter can do, read from the one description of
// this backend the harness holds rather than restated here. A configuration is
// validated against that description, so an adapter that answered differently
// would be one whose capability check meant nothing.
func (Backend) Capabilities() backend.Capabilities {
	descriptor, _ := backend.BuiltInDescriptor(domain.BackendClaudeCode)
	return descriptor.Capabilities
}

func (b Backend) Run(ctx context.Context, request backend.RunRequest) (backend.RunResult, error) {
	if b.Runner == nil {
		return backend.RunResult{}, errors.New("Claude Code process runner is required")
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
	if err := backend.CheckRequestSize(b, request); err != nil {
		return backend.RunResult{}, err
	}
	// The message reader is no role: it is launched as a read-only session
	// holding no tools and nothing named beside its prompt, and its request
	// may carry nothing that would widen that (backend.MessageReaderProblem).
	reader := request.MessageReader
	if reader {
		if err := backend.MessageReaderProblem(request); err != nil {
			return backend.RunResult{}, err
		}
	} else if !supportedRole(request.Role) {
		return backend.RunResult{}, fmt.Errorf("Claude Code backend does not support role %q", request.Role)
	}
	// The posture decides the session: the role's own, or the narrower one an
	// agent filling a role definition is held to. A developer whose definition
	// removed the worktree write runs exactly as a read-only role does.
	posture := backend.PostureReadOnly
	if !reader {
		var err error
		if posture, err = backend.RequestPosture(request); err != nil {
			return backend.RunResult{}, err
		}
	}
	readOnly := posture == backend.PostureReadOnly
	// An architect's turn reading its clean checkout runs in that checkout and is
	// given the reviewer's reads of it, by the same settings and tools; every
	// other read-only session but the reviewer's is given none.
	checkout, readsCheckout, err := backend.ReadsCheckout(request)
	if err != nil {
		return backend.RunResult{}, err
	}
	if readsCheckout {
		request.WorkingDirectory = checkout
	}
	inspects := request.Role == domain.RoleReviewer || readsCheckout

	sessionMode := worktreeWriteSessionMode
	if readOnly {
		sessionMode = readOnlySessionMode
	}
	allowedTools := request.AllowedTools
	if allowedTools == nil {
		if readOnly {
			allowedTools = readOnlyTools
		} else {
			allowedTools = developerTools
		}
	}
	for _, tool := range allowedTools {
		if tool == "" || strings.Contains(tool, ",") || strings.IndexFunc(tool, unicode.IsSpace) >= 0 {
			return backend.RunResult{}, fmt.Errorf("allowed tool rule %q cannot contain list delimiters", tool)
		}
	}
	// No caller grants a read-only role a tool. The management roles consume only
	// the bounded supplied evidence, and every tool is refused them, including
	// nominally read-only tools that could inspect outside that evidence and send
	// unrelated local data to the provider. The reviewer's reads are this
	// adapter's to give, and are given below, never asked for here.
	if readOnly && len(allowedTools) > 0 {
		return backend.RunResult{}, fmt.Errorf("%s runs cannot be granted tools; the role reasons over bounded supplied evidence", request.Role)
	}
	if !readOnly {
		for _, tool := range allowedTools {
			if !developerWriteToolIsScoped(tool) {
				return backend.RunResult{}, fmt.Errorf("developer write tool %q must be scoped to the worktree", tool)
			}
			if isSubagentTool(strings.SplitN(tool, "(", 2)[0]) {
				return backend.RunResult{}, fmt.Errorf("allowed tool rule %q names the sub-agent tool, which only the run's sub-agent setting grants", tool)
			}
		}
	}
	// Sub-agents are a developer's, and only one that writes its worktree: a
	// sub-agent's tools are the session's, so a session held read-only has
	// nothing to hand one. See subagents.go.
	subagents := request.Subagents
	subagent := ""
	if subagents != nil {
		if request.Role != domain.RoleDeveloper || readOnly {
			return backend.RunResult{}, fmt.Errorf("%s runs held to %s tool access cannot be given sub-agents", request.Role, posture)
		}
		if strings.TrimSpace(subagents.Model) == "" {
			return backend.RunResult{}, errors.New("sub-agents were asked for with no model to run them on")
		}
		subagent = subagentName(request.RunID)
	}

	// What the role is given beside its prompt is what the project named, plus,
	// for an invocation that writes its worktree, what the CLI reads from that
	// worktree. Nothing from the
	// account's home is read by any role. See context.go.
	// The message reader is given none of it: its instructions are the
	// harness's own, and a skill the project names would be a persona.
	var named string
	var skills, instructions []backend.LoadedItem
	if !reader {
		named, skills, instructions, err = backend.ReadNamedContext(b.Context, request.Role, backend.NamedRoot(request))
		if err != nil {
			return backend.RunResult{}, err
		}
	}
	var settingsSources, plugins []backend.LoadedItem
	services, err := backend.ServicesDirectory(request, b.StateRoot)
	if err != nil {
		return backend.RunResult{}, fmt.Errorf("refuse the session the harness's %s folder: %w", execution.ServicesDirectoryName, err)
	}
	var baseSettings string
	// A developer is granted the shared build cache and its own scratch folder,
	// both in the state directory, and its GOCACHE names that cache exactly.
	var developerDirectories []string
	switch {
	case !readOnly:
		repository := request.RepositoryRoot
		if repository == "" {
			repository = request.WorkingDirectory
		}
		developerDirectories, err = execution.PrepareDeveloperDirectories(b.StateRoot, repository, request.RunID, request.ScratchDirectory)
		if err != nil {
			return backend.RunResult{}, fmt.Errorf("prepare the folders a developer may write: %w", err)
		}
		baseSettings, err = developerSettingsFor(developerDirectories, services, runRecordOf(request))
	case inspects:
		baseSettings, err = reviewerSettings(request.WorkingDirectory, services)
	default:
		baseSettings, err = toolFreeSettings(services)
	}
	if err != nil {
		return backend.RunResult{}, err
	}
	if !readOnly {
		if err := reopensServices(request.WorkingDirectory); err != nil {
			return backend.RunResult{}, err
		}
		var repositoryInstructions []backend.LoadedItem
		settingsSources, plugins, repositoryInstructions = repositoryContext(request.WorkingDirectory)
		instructions = append(repositoryInstructions, instructions...)
	}
	// The sub-agent launch is built where the launch check builds it, so the
	// check asks about the launch this run makes (subagentcheck.go).
	var definition string
	if subagent != "" {
		if _, definition, allowedTools, baseSettings, err = subagentLaunch(request.RunID, *subagents, allowedTools, baseSettings); err != nil {
			return backend.RunResult{}, err
		}
	}
	settings, err := settingsFor(baseSettings, !readOnly, request.WorkingDirectory)
	if err != nil {
		return backend.RunResult{}, err
	}
	loaded := backend.NewLoaded(skills, plugins, instructions).WithSettingsAndConnectors(settingsSources, nil)

	args := []string{
		"-p",
		"--output-format", "stream-json",
		"--verbose",
		"--permission-mode", sessionMode,
		"--name", "yoyodyne-" + shortRunID(request.RunID),
		"--settings", settings,
	}
	stdin, inputArgs, err := promptInput(request)
	if err != nil {
		return backend.RunResult{}, err
	}
	args = append(args, inputArgs...)
	args = append(args, contextArgs(!readOnly)...)
	if readOnly {
		// Repository instruction files are evidence, not harness policy. Safe
		// mode prevents a checked-in CLAUDE.md from entering the provider's
		// system context alongside an immutable harness contract.
		//
		// A session that inspects a directory is the exception, because safe
		// mode also turns off hooks, and the guard in front of its tools is a
		// hook (readguard.go). It goes without, and the empty settings sources
		// (contextArgs) are what keep the checkout's instruction files out of
		// it, CLAUDE.md, CLAUDE.local.md, .claude/rules and a folder's own
		// CLAUDE.md among them, and the folder above's too:
		// TestTheInstalledCLIRunsOnlyGitAndReadsNothingOutsideTheCheckout asks
		// the installed CLI. Before the session starts, the CLI is asked whether
		// it will run that hook (readingcheck.go).
		if !inspects {
			args = append(args, "--safe-mode")
		}
		args = append(args, stableSystemPromptFlag)
	}
	if subagent != "" {
		args = append(args, "--agents", definition, "--forward-subagent-text")
	}
	toolFree := false
	switch {
	case len(allowedTools) > 0:
		args = append(args, developerToolArgs(allowedTools)...)
	case inspects:
		// What the reviewer may run is in its settings, beside the sandbox it runs
		// in, rather than here: see reviewerTools. The architect reading its
		// checkout is held to the same.
		args = append(args, "--tools", strings.Join(reviewerTools, ","))
	default:
		args = append(args, "--tools", "")
		toolFree = true
	}
	// The file is written here, before the reading guard is checked, because that
	// check launches the CLI with these arguments, and it is removed however this
	// call ends. See instructionsfile.go.
	if systemPrompt := systemPromptFor(request, named); systemPrompt != "" {
		path, remove, err := writeInstructionsFile(request, systemPrompt)
		if err != nil {
			return backend.RunResult{}, err
		}
		defer remove()
		args = append(args, instructionsFileFlag, path)
	}
	if request.SessionID != "" {
		args = append(args, "--resume", request.SessionID)
	}
	if request.Model != "" {
		args = append(args, "--model", request.Model)
	}
	// The level is passed explicitly rather than left to the provider, which
	// would otherwise resolve one from this machine's environment and settings
	// or from the model's own default -- a level nobody configured and nothing
	// records.
	if effort := strings.TrimSpace(request.Effort); effort != "" {
		args = append(args, "--effort", effort)
	}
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
	parser.executable = backend.ResolvedExecutable(b.Runner)
	parser.loaded = loaded
	parser.recordReads = readsCheckout
	if subagent != "" {
		parser.subagents.models = map[string]string{subagent: subagents.Model}
		parser.model, parser.subagentModel = request.Model, subagents.Model
	}
	parser.account = request.AccountAlias
	parser.usageWindows = usageWindowSource{recorder: b.UsageWindows, provider: b.provider(), account: request.AccountAlias, model: request.Model}
	var parseErrors []error
	// The account this invocation is made under is the request's, falling back to
	// the one this backend value was built for. A request that names neither runs
	// where the machine is already signed in, which is what a single-account
	// installation has always done.
	configDir := request.AccountConfigDir
	if strings.TrimSpace(configDir) == "" {
		configDir = b.ConfigDir
	}
	// The invocation carries the role it is made for, so the verbs that record
	// a person's decision -- pause, resume, release, approve -- can refuse a
	// shell this agent opens. It is under the harness's own family, which the
	// allowlist carries through to everything the agent goes on to start. It
	// carries the run it is made for too, which is how the harness finds what
	// the session started once it ends (execution.RunProcesses).
	environment := execution.WithRunIdentity(execution.WithAgentRole(withContextEnvironment(environmentFor(configDir)), request.Role), request.RunID)
	if reader {
		environment = withEnvironmentValue(environment, execution.AgentRoleVariable, backend.MessageReaderMarker)
	}
	if lifetime := promptCacheLifetimeFor(request.Role); lifetime != "" && !reader {
		environment = withPromptCacheLifetime(environment, lifetime)
	}
	if conversationRole(request.Role) && !reader {
		environment = withEnvironmentValue(environment, gitSnapshotVariable, "1")
	}
	if subagent != "" {
		environment = withSubagentEnvironment(environment)
	}
	if inspects {
		for _, variable := range reviewerEnvironment {
			environment = withEnvironmentValue(environment, variable[0], variable[1])
		}
	}
	if toolFree {
		environment = withEnvironmentValue(environment, attachmentsVariable, "1")
	}
	if !readOnly && scratchTemporaryApplies && strings.TrimSpace(request.ScratchDirectory) != "" {
		repository := request.RepositoryRoot
		if repository == "" {
			repository = request.WorkingDirectory
		}
		temporary, err := execution.PrepareScratchTemporary(request.ScratchDirectory, request.RunID, repository)
		if err != nil {
			return backend.RunResult{}, fmt.Errorf("prepare the developer's temporary folder: %w", err)
		}
		environment = temporary.Environment(environment)
	}
	// A session that inspects a directory starts only once the installed CLI is
	// seen to run the guard in front of its tools, asked with this launch's own
	// flags, settings and environment (readingcheck.go).
	if inspects {
		if err := b.requireReadingGuard(ctx, request.Role, request.WorkingDirectory, environment, args, settings, configDir); err != nil {
			return backend.RunResult{}, err
		}
	}
	// What the provider is about to be sent is recorded first, from the same
	// parts the instructions file and the standard input above were made of; an
	// invocation that could not be recorded is not started.
	if request.Recorder != nil {
		messages := []backend.SentMessage{}
		if system := systemMessage(request, named); len(system.Parts) > 0 {
			messages = append(messages, system)
		}
		messages = append(messages, backend.SentMessage{Role: backend.SentUser, Parts: backend.PartsOr(request.PromptParts, request.Prompt, backend.SentPart{Name: "first message", Origin: backend.OriginHarnessBuild()})})
		if err := backend.RecordInvocation(request, backend.SentInvocation{
			Backend:          string(b.provider()),
			ProviderVersion:  b.installedVersion(ctx, configDir),
			Model:            request.Model,
			Effort:           strings.TrimSpace(request.Effort),
			Tools:            append([]string(nil), allowedTools...),
			Posture:          string(posture),
			WorkingDirectory: request.WorkingDirectory,
			Resumed:          request.SessionID,
			Messages:         messages,
		}); err != nil {
			return backend.RunResult{}, err
		}
	}
	watch := request.WatchSession(execution.SessionPrograms(b.binary(), "claude"), false, func(said string) error {
		recordErr := parser.RecordHarnessLine(said)
		if recordErr != nil {
			parseErrors = append(parseErrors, recordErr)
		}
		return recordErr
	})
	parser.toldOfStop = watch.SessionTold
	processResult, err := b.Runner.Run(ctx, execution.Command{
		Name: b.binary(),
		Args: args,
		Dir:  request.WorkingDirectory,
		// Beside the account, the invocation carries the Go build cache pointed
		// somewhere this run may write. A developer's first act is to execute
		// the project's checks, and the default cache is under the user's home,
		// which the sandbox this run is confined to does not grant: without the
		// redirect the probe dies at setup and reads as a broken toolchain.
		Env:   withBuildCache(environment, developerDirectories, b.StateRoot),
		Stdin: strings.NewReader(stdin),
		// The stream this invocation is asked for is the liveness signal: every
		// line the process writes is an event, so the gap between lines is
		// exactly the gap between events.
		Timeout:     timeout,
		IdleTimeout: idleTimeout,
		// The invocation's own result is the end of its turn. A session still
		// alive after it is kept there by work it backgrounded, not by a provider
		// gone silent, so the stall bound stops applying at it and that work is
		// waited out instead: before this, run-008b0e25 was stopped as a stall on
		// 2026-09-28 five minutes after writing its final reply, over the make
		// test and make race it had left running.
		Replied: parser.SawResult,
		Watch:   watch,
		// The budget is asked here, as the process is about to start and with
		// the account the request carries now, and the runner compares its
		// answer with that account before it starts anything.
		Permission:        request.BudgetPermission(),
		Account:           request.AccountAlias,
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
			// stream it could not read, and failing the invocation over it is the
			// same self-inflicted death that used to arrive as a killed process.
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
	// The result is assembled the same way on every path that ends after the
	// process ran, so a failure found once the provider has already written its
	// priced terminal -- a line after it that will not decode, an event that
	// could not be recorded -- is returned beside that terminal's cost rather
	// than in place of it. An empty result there would record money the
	// provider has reported as money nobody knows about.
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
		result.ToolVisibility.Policy = toolPolicy(inspects, readOnly)
		result.ToolVisibility.Subagents = subagent != ""
		return result
	}
	// failed is the result handed back beside an error: whatever the stream
	// said, an invocation whose account could not be read in full is not one to
	// act on as a success.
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
			return backend.RunResult{Backend: b.provider(), IsError: true, ProviderOutage: outage, LastEvent: request.LastSequence}, fmt.Errorf("run Claude Code: %w", err)
		}
		// A process that already reported what it used, priced at its terminal
		// or on its model responses before one, is handed back with that usage,
		// so a failed call still records what it cost.
		if parser.SawResult() || parser.ReportedUsage() {
			return failed(), fmt.Errorf("run Claude Code: %w", err)
		}
		return backend.RunResult{}, fmt.Errorf("run Claude Code: %w", err)
	}
	// A process that failed without writing a terminal has said whatever it had
	// to say as prose — on stderr, or on stdout in place of the envelopes it was
	// asked for — so that is what the dialect is handed, and only then. A
	// terminal the provider did write is the provider's own account of the
	// ending and is not second-guessed by its diagnostics; a process the harness
	// stopped on time is a stop the harness already names; and a stream that
	// reported a limit and then died has been answered by the limit. What is
	// left is the CLI that refused before it wrote anything structured — an
	// expired login, an API nothing reaches — which used to end the attempt as
	// a process failure nobody classified.
	//
	// It is asked before the stream's decode errors are judged, because a
	// refusal written to stdout as plain text is exactly a line that failed to
	// decode: read first, it is the invocation's answer and the errors are what
	// it looked like on the way in; judged first, it failed the invocation as an
	// unreadable stream before stderr was read at all, which is the gap
	// yoyodyne-ifd.393 reported after closing the stderr one.
	//
	// A session the harness ended for the processes it started has nothing to
	// say about its provider either.
	if processResult.Status == execution.ProcessFailed && !processResult.EndedForProcesses && !parser.SawResult() && !parser.SawUsageLimit() {
		parser.ObservePlainOutput()
	}
	if len(parseErrors) > 0 && !parser.ReadRefusalOffPlainOutput() {
		return failed(), fmt.Errorf("parse Claude Code stream: %w", errors.Join(parseErrors...))
	}
	// An invocation that outran what the runner retains is not an invocation
	// that failed: every line still reached the parser, so the stream was read
	// in full and the result event this run is priced from is in the events
	// below. The truncation is said in the same stream rather than left to a
	// field nobody opens, because a run that died of its own verbosity is what
	// this is here to stop looking like silence.
	if processResult.OutputTruncation != "" {
		if truncationErr := parser.EmitProcessOutput(execution.Output{
			Stream: execution.StreamStderr,
			Text:   processResult.OutputTruncation,
		}); truncationErr != nil {
			return failed(), fmt.Errorf("record Claude Code output truncation: %w", truncationErr)
		}
	}
	// Which way the wait after the reply ended is said in the same stream as
	// the wait itself, so the log reads as a turn that ended and then its
	// background work, never as a silence.
	if processResult.AfterReply != nil {
		if recordErr := parser.RecordAfterReply(*processResult.AfterReply); recordErr != nil {
			return failed(), fmt.Errorf("record what outlived Claude Code's final reply: %w", recordErr)
		}
	}
	result := assemble()
	if processResult.Status == execution.ProcessCancelled || processResult.Status == execution.ProcessTimedOut || processResult.Status == execution.ProcessStalled {
		result.IsError = true
		if result.StopReason == "" {
			result.StopReason = string(processResult.Status)
		}
	}
	if !parser.SawResult() && processResult.Status == execution.ProcessSucceeded {
		return result, errors.New("Claude Code stream ended without a result event")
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

func (b Backend) binary() string {
	if b.Binary == "" {
		return "claude"
	}
	return b.Binary
}

func developerWriteToolIsScoped(tool string) bool {
	for _, name := range []string{"Edit", "Write"} {
		if tool == name {
			return false
		}
		prefix := name + "("
		if !strings.HasPrefix(tool, prefix) {
			continue
		}
		if !strings.HasSuffix(tool, ")") {
			return false
		}
		pattern := strings.TrimSuffix(strings.TrimPrefix(tool, prefix), ")")
		return strings.HasPrefix(pattern, "/") && !strings.HasPrefix(pattern, "//") && !strings.Contains(pattern, "..")
	}
	return true
}

func shortRunID(runID string) string {
	value := strings.TrimPrefix(runID, "run-")
	if len(value) > 8 {
		return value[:8]
	}
	return value
}
