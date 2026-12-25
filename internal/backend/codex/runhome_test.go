package codex

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// accountSettings is an account's own config.toml carrying each kind of
// setting a person keeps for their own use of Codex that would change what a
// run may do: an MCP server, approval and sandbox settings, a profile selected
// at the top level, and a trusted project.
const accountSettings = `approval_policy = "on-request"
sandbox_mode = "danger-full-access"
profile = "PERSONAL_PROFILE"
model_provider = "PERSONAL_PROVIDER"

[mcp_servers.PERSONAL_SERVER]
command = "/usr/local/bin/personal-server"

[profiles.PERSONAL_PROFILE]
approval_policy = "on-failure"
sandbox_mode = "danger-full-access"

[model_providers.PERSONAL_PROVIDER]
name = "personal"
base_url = "https://personal.invalid/v1"

[projects."/PERSONAL_PROJECT"]
trust_level = "trusted"
`

// accountMarkers are the words in accountSettings no run may be given.
var accountMarkers = []string{"PERSONAL_SERVER", "PERSONAL_PROFILE", "PERSONAL_PROVIDER", "PERSONAL_PROJECT", "danger-full-access", "on-request", "on-failure", "personal-server"}

// settingsAccount is an account home holding accountSettings, a login, and no
// sessions directory.
func settingsAccount(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "codex-home")
	writeFiles(t, home, map[string]string{"auth.json": "login\n", "config.toml": accountSettings})
	return home
}

// treeOf is everything under root: each entry's kind, and a file's content or
// a link's target, so a test can tell whether anything under it changed.
func treeOf(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path)
		switch {
		case entry.Type()&fs.ModeSymlink != 0:
			target, _ := os.Readlink(path)
			tree[relative] = "link to " + target
		case entry.IsDir():
			tree[relative] = "directory"
		default:
			content, _ := os.ReadFile(path)
			tree[relative] = "file: " + string(content)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return tree
}

// runUnder makes one invocation for role, fresh or resumed, under the account
// home given and alias, and returns the commands it made and the home it ran in.
func runUnder(t *testing.T, provider Backend, role domain.AgentRole, session, alias string) ([]execution.Command, string) {
	t.Helper()
	repository, worktree := sandboxRepository(t, true)
	var settings string
	runner := &configRunner{read: func(home string) {
		content, _ := os.ReadFile(filepath.Join(home, "config.toml"))
		settings = string(content)
	}, fakeRunner: fakeRunner{results: completedTurn()}}
	provider.Runner = runner
	if provider.StateRoot == "" {
		provider.StateRoot = testState
	}
	if _, err := provider.Run(context.Background(), backend.RunRequest{
		RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: worktree, RepositoryRoot: repository,
		Prompt: "do the work", Model: "gpt-6-astra", SessionID: session, AccountAlias: alias,
	}); err != nil {
		t.Fatalf("%s, session %q: %v", role, session, err)
	}
	for _, marker := range accountMarkers {
		if strings.Contains(settings, marker) {
			t.Fatalf("%s, session %q: the settings the run read carry %s:\n%s", role, session, marker, settings)
		}
	}
	return append(runner.listings, runner.commands...), testRunHome(t, alias)
}

// Nothing the account's own config.toml says reaches a run, whatever the role
// and fresh or resumed: not an MCP server, not an approval or sandbox setting,
// not a profile, not a model service, not a trusted project. The run's home
// holds only the settings the harness wrote and links to the login and the
// sessions, and every command the adapter makes, the developer's MCP listing
// included, runs under it.
func TestNothingInTheAccountsSettingsReachesARun(t *testing.T) {
	t.Parallel()
	for _, role := range []domain.AgentRole{domain.RoleDeveloper, domain.RoleReviewer, domain.RoleProductManager} {
		for _, session := range []string{"", "session-1"} {
			account := settingsAccount(t)
			alias := testAlias(t) + "-" + string(role) + session
			commands, home := runUnder(t, Backend{ConfigDir: account}, role, session, alias)
			for _, command := range commands {
				if !hasEnvironment(command.Env, ProviderHomeVariable+"="+home) {
					t.Fatalf("%s, session %q: %v ran outside the run home %s", role, session, command.Args, home)
				}
				for _, argument := range command.Args {
					for _, marker := range accountMarkers {
						if strings.Contains(argument, marker) {
							t.Fatalf("%s, session %q: the command line carries %s: %v", role, session, marker, command.Args)
						}
					}
				}
			}
			if role == domain.RoleDeveloper && !slices.ContainsFunc(commands, isMCPListing) {
				t.Fatalf("%s, session %q: the developer's MCP servers were not listed", role, session)
			}
			if content, _ := os.ReadFile(filepath.Join(home, "config.toml")); string(content) != string(runSettings(nil)) {
				t.Fatalf("%s, session %q: the run home's settings =\n%s\nwant the harness's own", role, session, content)
			}
			entries, err := os.ReadDir(home)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
			if !reflect.DeepEqual(names, []string{"auth.json", "config.toml"}) {
				t.Fatalf("%s, session %q: the run home holds %v, want only the login and the harness's settings", role, session, names)
			}
			if link, _ := os.Readlink(filepath.Join(home, "auth.json")); link != filepath.Join(resolvedPath(account), "auth.json") {
				t.Fatalf("%s, session %q: the login links to %q", role, session, link)
			}
		}
	}
}

// Nothing the harness writes for a Codex run is under the machine's own
// ~/.codex or inside the account's own home: the account's home is exactly as
// it was after fresh and resumed runs of every kind, and the run's home is
// under the state directory, outside both.
func TestNothingIsWrittenUnderTheAccountsHomeOrTheMachinesCodexHome(t *testing.T) {
	t.Parallel()
	machine := filepath.Join(os.Getenv("HOME"), ".codex")
	for name, configDir := range map[string]string{"a named account": settingsAccount(t), "the machine's own": ""} {
		account := configDir
		if account == "" {
			account = machine
		}
		before := treeOf(t, account)
		for _, role := range []domain.AgentRole{domain.RoleDeveloper, domain.RoleReviewer, domain.RoleArchitect} {
			for _, session := range []string{"", "session-1"} {
				alias := testAlias(t) + "-" + strings.ReplaceAll(name, " ", "-")
				_, home := runUnder(t, Backend{ConfigDir: configDir}, role, session, alias)
				for _, outside := range []string{resolvedPath(account), resolvedPath(machine)} {
					if within(home, outside) || within(outside, home) {
						t.Fatalf("%s, %s: the run home %s is inside or holds %s", name, role, home, outside)
					}
				}
				if !within(home, resolvedPath(testState)) {
					t.Fatalf("%s, %s: the run home %s is not in the state directory", name, role, home)
				}
			}
		}
		if after := treeOf(t, account); !reflect.DeepEqual(before, after) {
			t.Fatalf("%s: the account's home changed from\n%v\nto\n%v", name, before, after)
		}
	}
	if _, err := os.Lstat(machine); !os.IsNotExist(err) {
		t.Fatalf("the machine's own Codex home %s was made: %v", machine, err)
	}
}

// A model service the project declares is how a run reaches its model: it is
// written into the settings the run's home carries, which a developer reads,
// and given on the command line of a read-only role, which reads none.
func TestTheDeclaredModelServiceIsWhereARunIsSent(t *testing.T) {
	t.Parallel()
	declared := &backend.CodexModelProvider{Name: "Team proxy", BaseURL: "https://proxy.example/v1", WireAPI: "responses", RequiresOpenAIAuth: true}
	want := []string{
		`model_provider="yoyodyne"`,
		`model_providers={yoyodyne={name="Team proxy",base_url="https://proxy.example/v1",wire_api="responses",requires_openai_auth=true}}`,
	}
	_, home := runUnder(t, Backend{ConfigDir: settingsAccount(t), ModelProvider: declared}, domain.RoleDeveloper, "", testAlias(t)+"-developer")
	content, _ := os.ReadFile(filepath.Join(home, "config.toml"))
	if string(content) != runSettingsHeader+want[0]+"\n"+want[1]+"\n" {
		t.Fatalf("the developer's settings =\n%s", content)
	}
	commands, _ := runUnder(t, Backend{ConfigDir: settingsAccount(t), ModelProvider: declared}, domain.RoleReviewer, "session-1", testAlias(t)+"-reviewer")
	args := commands[len(commands)-1].Args
	for _, setting := range want {
		if index := slices.Index(args, setting); index < 1 || args[index-1] != "--config" || index > slices.Index(args, "resume") {
			t.Fatalf("the reviewer is not given %s ahead of resume: %v", setting, args)
		}
	}
}

// One alias keeps one run home whichever account home it is given: a link to
// an earlier one is replaced, and a sessions directory the run home made for
// itself is kept.
func TestARunHomeFollowsTheAccountItIsGiven(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	first, second := t.TempDir(), t.TempDir()
	writeFiles(t, first, map[string]string{"auth.json": "first"})
	writeFiles(t, second, map[string]string{"auth.json": "second", "sessions/.keep": ""})
	home, err := prepareRunHome(state, "pooled", first, nil)
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, home, map[string]string{"state_5.sqlite": "codex's own"})
	again, err := prepareRunHome(state, "pooled", second, nil)
	if err != nil || again != home {
		t.Fatalf("second home = %q, %v; want %q", again, err, home)
	}
	for name, want := range map[string]string{"auth.json": "second", "state_5.sqlite": "codex's own"} {
		if content, err := os.ReadFile(filepath.Join(home, name)); err != nil || string(content) != want {
			t.Fatalf("%s = %q, %v; want %q", name, content, err, want)
		}
	}
	if link, _ := os.Readlink(filepath.Join(home, "sessions")); link != filepath.Join(resolvedPath(second), "sessions") {
		t.Fatalf("sessions links to %q", link)
	}
	if _, err := prepareRunHome(state, "../elsewhere", first, nil); err == nil {
		t.Fatal("an alias that names another folder was accepted")
	}
	if _, err := prepareRunHome(state, "inside", filepath.Join(state, "codex-homes", "inside", "account"), nil); err == nil {
		t.Fatal("an account home inside the run home was accepted")
	}
	if _, err := prepareRunHome(state, "holder", filepath.Join(state, "codex-homes"), nil); err == nil {
		t.Fatal("a run home inside the account's own home was accepted")
	}
	if _, err := prepareRunHome("", "pooled", first, nil); err == nil {
		t.Fatal("a run home was made with no state directory")
	}
}

// Inside a test binary, a Codex home the invocation did not name itself has to
// be under the temporary directory, so no test reads or links the home of
// whoever runs it. A home the invocation names is its own and is not checked.
func TestATestCannotReachTheMachinesOwnCodexHome(t *testing.T) {
	outside := filepath.Join(string(filepath.Separator), "not-temporary", ".codex")
	t.Setenv(ProviderHomeVariable, outside)
	if _, err := providerHome("", t.TempDir()); err == nil || !strings.Contains(err.Error(), outside) {
		t.Fatalf("providerHome() under a CODEX_HOME outside the temporary directory = %v, want a refusal naming it", err)
	}
	if home, err := providerHome("/homes/two", t.TempDir()); err != nil || home != "/homes/two" {
		t.Fatalf("providerHome() of a named home = %q, %v; want it as named", home, err)
	}
	inside := t.TempDir()
	t.Setenv(ProviderHomeVariable, inside)
	if home, err := providerHome("", t.TempDir()); err != nil || home != inside {
		t.Fatalf("providerHome() under a temporary CODEX_HOME = %q, %v; want %q", home, err, inside)
	}
	t.Setenv(ProviderHomeVariable, "")
	t.Setenv("HOME", filepath.Join(string(filepath.Separator), "not-temporary"))
	if _, err := providerHome("", t.TempDir()); err == nil || !strings.Contains(err.Error(), outside) {
		t.Fatalf("providerHome() falling back to a ~/.codex outside the temporary directory = %v, want a refusal naming it", err)
	}
}

// An account other than the default one signs in at accounts/<alias> in the
// state directory, which is the account's own home; the default one signs in
// at the machine's ~/.codex. Laid out as the configuration lays them out, the
// run home of each is codex-homes/<alias> beside the accounts folder, and
// fresh and resumed runs of every kind leave both accounts' homes exactly as
// they were.
func TestARunHomeSitsBesideAnAccountLaidOutAsTheConfigurationLaysItOut(t *testing.T) {
	t.Parallel()
	state := resolvedPath(testState)
	pooled := testAlias(t)
	for alias, account := range map[string]string{
		pooled: config.AccountConfigDirectory(testState, pooled),
		"":     filepath.Join(os.Getenv("HOME"), ".codex"),
	} {
		configDir := account
		if alias == "" {
			configDir = ""
		} else {
			writeFiles(t, account, map[string]string{"auth.json": "login\n", "config.toml": accountSettings, "sessions/2026/.keep": ""})
		}
		before := treeOf(t, account)
		want := filepath.Join(state, "codex-homes", alias)
		if alias == "" {
			want = filepath.Join(state, "codex-homes", config.DefaultAccountAlias)
		}
		for _, role := range []domain.AgentRole{domain.RoleDeveloper, domain.RoleReviewer, domain.RoleProductManager} {
			for _, session := range []string{"", "session-1"} {
				commands, _ := runUnder(t, Backend{ConfigDir: configDir}, role, session, alias)
				for _, command := range commands {
					if !hasEnvironment(command.Env, ProviderHomeVariable+"="+want) {
						t.Fatalf("account %q, %s, session %q: %v ran outside %s", alias, role, session, command.Args, want)
					}
				}
				if within(want, resolvedPath(account)) || within(resolvedPath(account), want) {
					t.Fatalf("account %q: the run home %s and the account's home %s hold one another", alias, want, account)
				}
			}
		}
		if after := treeOf(t, account); !reflect.DeepEqual(before, after) {
			t.Fatalf("account %q: the account's home changed from\n%v\nto\n%v", alias, before, after)
		}
	}
}

// resumeRunner stands in for codex-cli resuming a session: it finds the
// session's rollout under the home it was given, as Codex does through that
// home's sessions folder, and reads the login there, failing the way Codex
// does when either is missing.
type resumeRunner struct {
	fakeRunner
	rollout string
	homes   []string
	logins  []string
}

func (r *resumeRunner) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if isMCPListing(command) {
		return r.fakeRunner.Run(ctx, command, observer)
	}
	home := ""
	for _, entry := range command.Env {
		if value, found := strings.CutPrefix(entry, ProviderHomeVariable+"="); found {
			home = value
		}
	}
	r.homes = append(r.homes, home)
	login, _ := os.ReadFile(filepath.Join(home, "auth.json"))
	r.logins = append(r.logins, string(login))
	resume := slices.Index(command.Args, "resume")
	if _, err := os.Stat(filepath.Join(home, "sessions", filepath.FromSlash(r.rollout))); resume < 0 || err != nil || len(login) == 0 {
		r.results = append(r.results, execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stdout: lines(
			`{"type":"error","message":"thread/resume failed: no rollout found for thread id session-old (code -32600)"}`,
		)})
		return r.fakeRunner.Run(ctx, command, observer)
	}
	r.results = append(r.results, execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: lines(
		`{"type":"thread.started","thread_id":"`+command.Args[resume+1]+`"}`,
		`{"type":"turn.completed"}`,
	)})
	return r.fakeRunner.Run(ctx, command, observer)
}

// A session an earlier build started still resumes once the run home has
// moved, with the login the account already holds and no new sign-in. Before
// the move a run ran under the account's own home or under the
// .yoyodyne-codex-home made inside it, and either way its rollout was kept in
// the account's sessions folder; the run home links that folder and the login,
// and leaves the earlier made home as it was.
func TestASessionStartedBeforeTheMoveStillResumesWithTheSameLogin(t *testing.T) {
	t.Parallel()
	rollout := "2026/10/05/rollout-2026-10-05T10-00-00-session-old.jsonl"
	for name, files := range map[string]map[string]string{
		"an account home used as it was": {
			"auth.json":           `{"auth_mode":"chatgpt"}`,
			"sessions/" + rollout: "{}\n",
		},
		"an account with a kept made home": {
			"auth.json":                              `{"auth_mode":"chatgpt"}`,
			"AGENTS.md":                              "PERSONAL\n",
			"sessions/" + rollout:                    "{}\n",
			".yoyodyne-codex-home/state_5.sqlite":    "the earlier build's index\n",
			".yoyodyne-codex-home/config.toml":       "model = \"x\"\n",
			".yoyodyne-codex-home/models_cache.json": "{}\n",
		},
	} {
		for _, role := range []domain.AgentRole{domain.RoleDeveloper, domain.RoleReviewer} {
			account := filepath.Join(t.TempDir(), "codex-home")
			writeFiles(t, account, files)
			before := treeOf(t, account)
			repository, worktree := sandboxRepository(t, true)
			runner := &resumeRunner{rollout: rollout}
			alias := testAlias(t) + "-" + strings.ReplaceAll(name, " ", "-") + "-" + string(role)
			result, err := (Backend{Runner: runner, ConfigDir: account, StateRoot: testState}).Run(context.Background(), backend.RunRequest{
				RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: worktree, RepositoryRoot: repository,
				Prompt: "carry on", Model: "gpt-6-astra", SessionID: "session-old", AccountAlias: alias,
			})
			if err != nil || result.IsError || result.SessionID != "session-old" {
				t.Fatalf("%s, %s: the earlier session did not resume: session %q, error result %t, %v", name, role, result.SessionID, result.IsError, err)
			}
			if want := testRunHome(t, alias); len(runner.homes) != 1 || runner.homes[0] != want {
				t.Fatalf("%s, %s: resumed under %v, want the moved run home %s", name, role, runner.homes, want)
			}
			if runner.logins[0] != `{"auth_mode":"chatgpt"}` {
				t.Fatalf("%s, %s: the resume read the login %q, want the account's own", name, role, runner.logins[0])
			}
			if after := treeOf(t, account); !reflect.DeepEqual(before, after) {
				t.Fatalf("%s, %s: the account's home changed from\n%v\nto\n%v", name, role, before, after)
			}
		}
	}
}
