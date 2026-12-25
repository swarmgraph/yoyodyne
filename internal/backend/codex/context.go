package codex

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	machinehome "github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// What a Codex invocation is given beside its prompt.
//
// The CLI finds skills, plugins, and instruction files on its own: skills in the
// provider home's skills directory, in ~/.agents/skills, in the repository's
// .agents/skills, and wherever the home's config.toml points; plugins from the
// home's configuration; and instruction files in the provider home's AGENTS.md
// or AGENTS.override.md as well as the repository's. A harness invocation made
// under the operator's login therefore carried his skills and instructions,
// which no role contract or persona named (yoyodyne-ifd.435.19).
//
// What turns each one off was read from codex-cli 0.160.0 itself, with no
// provider call: `codex debug prompt-input` renders the model-visible input, and
// a provider home holding a marked skill and a marked AGENTS.md showed both in
// it. `skills.include_instructions=false` removes the whole skill list, from
// every root; disabling `skill_search` and `skill_mcp_dependency_install` keeps
// the model from finding one another way; disabling `plugins`, `remote_plugin`,
// and `apps` keeps plugins out. Nothing turns off the provider home's own
// AGENTS.md — no configuration key or flag names it, and `--ignore-user-config`
// does not reach it — and nothing turns off everything else the account's
// config.toml can say: MCP servers, approval and sandbox settings, profiles,
// trusted projects, instruction keys, and whatever a later release adds. So no
// invocation runs under the account's own home. Each runs under a home the
// harness makes for the account under the state directory, which holds a
// settings file the harness writes and links to the account's login and its
// sessions, and nothing else of the account's (prepareRunHome).
// `developer_instructions` is still overridden with an empty value on every
// turn, for a value given any other way.
//
// What the project names is read by the harness and added to the prompt; see
// internal/backend/namedcontext.go.

// contextArgs are the settings every invocation carries, initial and resumed,
// whatever its role. They go on `exec` ahead of `resume`, which is the level
// whose help lists them.
func contextArgs() []string {
	args := []string{"--config", "skills.include_instructions=false", "--config", `developer_instructions=""`}
	for _, feature := range []string{"skill_search", "skill_mcp_dependency_install", "plugins", "remote_plugin", "apps"} {
		args = append(args, "--disable", feature)
	}
	return args
}

// instructionFileNames are the instruction files Codex reads from a
// directory, the provider home among them, in the order it prefers them.
var instructionFileNames = []string{"AGENTS.override.md", "AGENTS.md"}

// providerHome is the home the CLI would read for this invocation: the account
// it names, the one the harness's environment names, or the CLI's own default.
func providerHome(configDir, workingDirectory string) (string, error) {
	home := strings.TrimSpace(configDir)
	if home != "" {
		if !filepath.IsAbs(home) {
			home = filepath.Join(workingDirectory, home)
		}
		return home, nil
	}
	home = os.Getenv(ProviderHomeVariable)
	if home == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find the Codex provider home: %w", err)
		}
		home = filepath.Join(user, ".codex")
	} else if !filepath.IsAbs(home) {
		home = filepath.Join(workingDirectory, home)
	}
	if err := refuseMachineHomeInTests(home); err != nil {
		return "", err
	}
	return home, nil
}

// refuseMachineHomeInTests keeps tests out of the Codex home of whoever runs
// them. Inside a test binary, a provider home the invocation did not name
// itself — the one CODEX_HOME names, or ~/.codex — must be under the temporary
// directory. The machine's own home is linked from, written into, and changed
// by Codex while the tests run, so a test reading it fails at random and can
// leave the harness's made home in it; a package whose tests make Codex
// invocations without naming a home gives them an empty one with
// codextest.Run. It holds for every test in every package without any of them
// opting in, and it is inert outside a test binary.
func refuseMachineHomeInTests(home string) error {
	if !testing.Testing() || withinTemporary(home) {
		return nil
	}
	return fmt.Errorf("a test reached the Codex provider home %s, which is not under the temporary directory %s; "+
		"a test names a home it made under t.TempDir(), or its package gives every test an empty one with codextest.Run", home, os.TempDir())
}

// withinTemporary reports whether path is inside the temporary directory,
// comparing the paths both as written and with symlinks followed, so a
// temporary directory reached through /var and one reached through
// /private/var compare as the one directory they are.
func withinTemporary(path string) bool {
	temporary := os.TempDir()
	for _, candidate := range [][2]string{{temporary, path}, {resolvedPath(temporary), resolvedPath(path)}} {
		relative, err := filepath.Rel(filepath.Clean(candidate[0]), filepath.Clean(candidate[1]))
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// resolvedPath follows symlinks as far as the path exists.
func resolvedPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(resolvedPath(parent), filepath.Base(path))
}

// defaultAccountAlias is the account an invocation that names none runs under,
// as config.DefaultAccountAlias names it.
const defaultAccountAlias = "default"

// accountLinks are the only entries of the account's own Codex home a run is
// given: the login, and the record of past sessions Codex keeps and resumes
// from. Each is a link, so a login Codex refreshes during a run and a session
// it writes land in the account's own home, where they always have. Nothing
// else of the account's home is linked, its config.toml least of all.
var accountLinks = []string{"auth.json", "sessions"}

// runSettingsHeader opens the settings file the harness writes for a run.
const runSettingsHeader = "# Written by Yoyodyne for every Codex run under this account, from the\n" +
	"# project's configuration. The account's own config.toml is never read;\n" +
	"# the model, sandbox, and approval settings are given on each run's command line.\n"

// endpointSettings are the settings, one TOML assignment each, that say how
// a run reaches its model: none for Codex's own service, and for a service
// the project declares, that service under the harness's own key. They go in
// the settings file a run's home carries, and on the command line of a
// read-only role, which reads no settings file at all.
func endpointSettings(provider *backend.CodexModelProvider) []string {
	if provider == nil {
		return nil
	}
	table := "name=" + tomlString(provider.Name) + ",base_url=" + tomlString(provider.BaseURL)
	if provider.WireAPI != "" {
		table += ",wire_api=" + tomlString(provider.WireAPI)
	}
	if provider.RequiresOpenAIAuth {
		table += ",requires_openai_auth=true"
	}
	return []string{
		"model_provider=" + tomlString(backend.CodexModelProviderID),
		"model_providers={" + backend.CodexModelProviderID + "={" + table + "}}",
	}
}

// runSettings is the whole of the settings file a run's home carries.
func runSettings(provider *backend.CodexModelProvider) []byte {
	content := runSettingsHeader
	for _, setting := range endpointSettings(provider) {
		content += setting + "\n"
	}
	return []byte(content)
}

// runHomeStateRoot is the state directory a run's home is made in: the one
// the run's scratch folder sits in, which is the state directory every
// developer is cut in, or the one the backend was given.
func runHomeStateRoot(request backend.RunRequest, stateRoot string) string {
	if scratch := strings.TrimSpace(request.ScratchDirectory); scratch != "" {
		return filepath.Dir(filepath.Dir(scratch))
	}
	return strings.TrimSpace(stateRoot)
}

// prepareRunHome is the provider home an invocation runs under:
// <state directory>/codex-homes/<alias>, made by the harness and kept, with
// codex-homes/default for the account that names none. It sits beside the
// accounts folder and never inside it, because every account but the default
// one signs in at <state directory>/accounts/<alias>
// (config.AccountConfigDirectory), and that folder is the account's own.
//
// It holds the settings file the harness writes (runSettings) and links to the
// account's login and sessions (accountLinks), and nothing else the harness
// puts there. So no setting the person keeps in their own config.toml — an MCP
// server, an approval or sandbox setting, a profile, a trusted project, an
// instruction file key — reaches a run, and no instruction file in the
// account's home does either. A list of what to keep fails closed where a list
// of what to remove, which this replaces, failed open with every Codex release
// (docs/designs/provider-adapters-and-endpoints.md).
//
// Nothing is written under the account's own home: a link is made only to an
// entry it already has, and an account with no sessions folder leaves the run
// home to keep its own. A session an earlier build started, under the
// account's own home or the .yoyodyne-codex-home it made inside it, was kept in
// the account's sessions folder, which the link reaches, so it still resumes
// here; the login is the account's own auth.json, so no new sign-in is asked. The home keeps one path for every invocation under the
// account and is never removed, because Codex records where each session's
// rollout file is by its path under the home it ran in and a resume looks it up
// there. What Codex creates in it beside the links, such as the databases that
// index its sessions, stays for the next invocation. Concurrent invocations
// under one account bring it up to date together, so nothing here removes what
// another may be using, apart from a link that names somewhere else.
func prepareRunHome(stateRoot, alias, account string, provider *backend.CodexModelProvider) (string, error) {
	if stateRoot == "" {
		return "", errors.New("the Codex run has no state directory to make its provider home in, so it is not started")
	}
	alias = strings.TrimSpace(alias)
	if alias == "" {
		alias = defaultAccountAlias
	}
	if alias == "." || alias == ".." || strings.ContainsAny(alias, `/\`) {
		return "", fmt.Errorf("the account alias %q cannot name a folder for its Codex home", alias)
	}
	// The state directory is resolved through its own symlinks once, because
	// the pinned root that writes into it refuses a symlinked component.
	resolvedState, err := filepath.EvalSymlinks(stateRoot)
	if err != nil {
		return "", fmt.Errorf("resolve the state directory for the Codex home: %w", err)
	}
	account = resolvedPath(account)
	path := filepath.Join(resolvedState, machinehome.CodexHomesDirectoryName, alias)
	// The run home and the account's own home never hold one another: an
	// account inside the run home would have the harness's settings written
	// over its own and its entries linked into themselves, and a run home
	// inside the account's would put what the harness writes in the folder
	// that belongs to the account and the person. Both are checked before
	// anything is made.
	if within(account, path) {
		return "", fmt.Errorf("the Codex home %s for account %s holds the account's own home %s; give the account a home outside it", path, alias, account)
	}
	if within(path, account) {
		return "", fmt.Errorf("the Codex home %s for account %s would be inside the account's own home %s, where the harness writes nothing", path, alias, account)
	}
	state, err := repowrite.OpenPinnedRoot(resolvedState)
	if err != nil {
		return "", fmt.Errorf("open the state directory for the Codex home: %w", err)
	}
	defer state.Close()
	home := state
	for _, name := range []string{machinehome.CodexHomesDirectoryName, alias} {
		if err := home.MakeDirectory(name, 0o700); err != nil {
			return "", fmt.Errorf("make the Codex home for account %s: %w", alias, err)
		}
		next, err := home.OpenDirectory(name)
		if err != nil {
			return "", fmt.Errorf("open the Codex home for account %s: %w", alias, err)
		}
		if home != state {
			defer home.Close()
		}
		home = next
	}
	defer home.Close()
	settings := runSettings(provider)
	if current, err := home.ReadFile("config.toml"); err != nil || string(current) != string(settings) {
		if err := home.WriteFile("config.toml", settings, 0o600, false); err != nil {
			return "", fmt.Errorf("write the Codex home's settings: %w", err)
		}
	}
	for _, name := range accountLinks {
		if err := linkAccountEntry(home, account, name); err != nil {
			return "", err
		}
	}
	return path, nil
}

// linkAccountEntry links name in the run's home to the account's entry of that
// name, where the account has one. A link the run home already has to that
// entry is left; one naming somewhere else, such as an earlier account home
// for the same alias, is replaced. Anything else already there — the run
// home's own sessions folder made while the account had none — is left as it
// is. An entry the account does not have is skipped rather than linked, since
// a link to nothing would stay after the account gained the entry elsewhere.
func linkAccountEntry(home *repowrite.PinnedRoot, account, name string) error {
	target := filepath.Join(account, name)
	if _, err := os.Lstat(target); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("inspect %s in the Codex account's home: %w", name, err)
	}
	info, err := home.Lstat(name)
	switch {
	case err == nil && info.Mode()&fs.ModeSymlink == 0:
		return nil
	case err == nil:
		if existing, err := os.Readlink(filepath.Join(home.Path(), name)); err == nil && existing == target {
			return nil
		}
		if err := home.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("replace the link to %s in the Codex home: %w", name, err)
		}
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("inspect %s in the Codex home: %w", name, err)
	}
	if err := home.Symlink(target, name); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("link %s into the Codex home: %w", name, err)
	}
	return nil
}

// within reports whether path is dir or inside it.
func within(path, dir string) bool {
	relative, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// withProviderHome is environment with the provider home set to home, replacing
// any the environment already names.
func withProviderHome(environment []string, home string) []string {
	kept := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if strings.HasPrefix(entry, ProviderHomeVariable+"=") {
			continue
		}
		kept = append(kept, entry)
	}
	return append(kept, ProviderHomeVariable+"="+home)
}

// repositoryInstructions is the instruction file Codex reads from the directory
// it is launched in, which for a developer is the worktree's root. It is the
// repository's own file rather than anybody's personal one, so it stays; it is
// recorded so the run says it was there. A read-only role is launched from an
// empty directory and reads none.
func repositoryInstructions(directory string) []backend.LoadedItem {
	for _, name := range instructionFileNames {
		path := filepath.Join(directory, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Size() > 0 {
			return []backend.LoadedItem{{Name: name, Source: backend.LoadedFromRepository, Path: path}}
		}
	}
	return nil
}
