package checks

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// Running one command under exactly the restrictions a developer session's own
// commands run under, for an environment declared with where: developer
// (docs/designs/checking-a-run-environment.md, section 3).
//
// Runner.Run puts no sandbox on a declared check. It runs "/bin/sh -c" in the
// checkout as the harness's own user, with the environment built from the
// allowlist every run's process is built from, the provider CLIs hidden from
// its search path (searchpath.go), its own time limit and the stage's, and the
// machine's limit on heavy checks (permits.go). It may reach any host the
// machine can, write anywhere the harness's user can, and connect to socket
// files. Nothing about how it runs reproduces the developer session, so a
// check that passes there says nothing about whether the developer can run it.
//
// DeveloperRestrictions is that reproduction for a developer on Claude Code,
// whose CLI has no way to run one command under its own sandbox. A Claude Code
// developer's Bash runs under the CLI's macOS sandbox with the settings
// internal/backend/claudecode gives a developer (developerSettings). The
// profile below is the harness's copy of that sandbox's rules for sandbox-exec,
// and like the CLI's own it starts by refusing everything and allows only what
// it names (the design's second way). A copy that started by allowing
// everything let a check pass for anything the CLI refuses and the copy never
// named: xcrun simctl reached the simulator service,
// com.apple.CoreSimulator.CoreSimulatorService, under that copy, while in a
// developer's own Bash it exits 1 saying "CoreSimulatorService connection
// became invalid" because the lookup is refused.
//
// Where each allowance was learned is said beside it. Most come from the
// profile Claude Code 2.1.332 builds, read from the installed CLI on November
// 29, 2026 ("the CLI's profile" below). The rest were measured in a Claude Code
// developer's own Bash on this machine the same day. The copy leaves out what
// the CLI allows only for settings the harness never gives a developer: the
// network with no restriction at all, socket files, Apple Events and opening
// apps, the certificate service of its weaker network isolation, and terminal
// devices. Most of the processor's feature flags are refused, as they are in a
// developer's own Bash, which is why the Android emulator cannot start under
// either (DeveloperRestrictionsRefusal). It does not reproduce the CLI's filtering proxy, which a developer
// run is given no domain through, so a command here reaches no host but
// localhost, and neither does a developer's.

// sandboxExec is macOS's program for running a command under a sandbox
// profile.
const sandboxExec = "/usr/bin/sandbox-exec"

// developerBaseRules are the rules of a developer's sandbox that do not depend
// on the run, each beside where it was learned. They are kept in a file of
// sandbox rules rather than in Go because they are rules, not prose.
//
//go:embed developer-sandbox.sb
var developerBaseRules string

// developerMachServices are the macOS system services a developer's Bash may
// look up: the fixed list the CLI's profile allows every command it confines,
// before anything a settings file adds with sandbox.network.allowMachLookup.
// The CLI allows a few more only for settings the harness never gives a
// developer (Apple Events, opening apps, and the certificate service its
// weaker network isolation opens), so they are not here. Any other service,
// the simulator's among them, is refused.
var developerMachServices = []string{
	"com.apple.audio.systemsoundserver",
	"com.apple.distributed_notifications@Uv3",
	"com.apple.FontObjectsServer",
	"com.apple.fonts",
	"com.apple.logd",
	"com.apple.lsd.mapdb",
	"com.apple.PowerManagement.control",
	"com.apple.system.logger",
	"com.apple.system.notification_center",
	"com.apple.system.opendirectoryd.libinfo",
	"com.apple.system.opendirectoryd.membership",
	"com.apple.bsd.dirhelper",
	"com.apple.securityd.xpc",
	"com.apple.coreservices.launchservicesd",
	"com.apple.SecurityServer",
}

// ErrDeveloperRestrictionsUnavailable is what a command meant to run under the
// developer's restrictions is refused with where they cannot be applied, so
// the command never ran and nothing about whether a developer can run it is
// known.
var ErrDeveloperRestrictionsUnavailable = errors.New("the developer session's restrictions could not be applied")

// DeveloperRestrictionsFor says whether a developer environment's command can
// be run under the restrictions a developer on provider has, and why not where
// it cannot (docs/designs/checking-a-run-environment.md, section 3). Claude
// Code's CLI offers no way to run one command under its own sandbox, so a
// Claude Code developer's restrictions are DeveloperRestrictions, the
// harness's copy of its rules. No copy of any other provider's sandbox exists,
// Codex's included, so a command for a developer on one cannot be run under
// its restrictions: it is not run, and is never counted as passing. The error
// wraps ErrDeveloperRestrictionsUnavailable.
func DeveloperRestrictionsFor(provider domain.Backend) error {
	if provider == domain.BackendClaudeCode {
		return nil
	}
	if strings.TrimSpace(string(provider)) == "" {
		return fmt.Errorf("%w: the provider the run's developer is on is not known", ErrDeveloperRestrictionsUnavailable)
	}
	return fmt.Errorf("%w: the run's developer is on %s, and the harness has no way to run a command under the restrictions a developer on %s has; it has one only for Claude Code", ErrDeveloperRestrictionsUnavailable, provider, provider)
}

// deviceWrites are the device files a developer's Bash may write: the ones the
// CLI grants a session for writing, as a developer's own sandbox lists them.
// Measured in a developer's own Bash: writing /dev/zero, /dev/fd/1 and
// /dev/stdout is refused, the last because it is a link to /dev/fd/1.
var deviceWrites = []string{"/dev/stdout", "/dev/stderr", "/dev/null", "/dev/tty", "/dev/dtracehelper", "/dev/autofs_nowait"}

// DeveloperRestrictions are the folders a developer session's restrictions
// are stated in, for one run.
type DeveloperRestrictions struct {
	// Worktree is the run's worktree, which the command may write.
	Worktree string
	// Temporary is the session's temporary directory, GitDirectory the
	// repository's Git directory, Scratch the run's scratch folder, and
	// BuildCache the shared Go build cache in the state directory; the command
	// may write each that is set.
	Temporary    string
	GitDirectory string
	Scratch      string
	BuildCache   string
	// Unreadable are folders the command may not read, such as the harness's
	// services folder.
	Unreadable []string
	// MachServices are the system services the project's own settings let a
	// developer look up beyond developerMachServices
	// (ProjectMachServices). One ending in "*" names every service whose name
	// begins with what comes before it, as the CLI reads it.
	MachServices []string
}

// Profile is the restrictions as a sandbox-exec profile. Every folder must
// exist, because a sandbox rule names a folder by where it really is.
func (r DeveloperRestrictions) Profile() (string, error) {
	if strings.TrimSpace(r.Worktree) == "" {
		return "", errors.New("the developer's restrictions are stated for a worktree, and none was given")
	}
	var writable []string
	for _, folder := range []string{r.Worktree, r.Temporary, r.GitDirectory, r.Scratch, r.BuildCache} {
		if strings.TrimSpace(folder) == "" {
			continue
		}
		resolved, err := sandboxPath(folder)
		if err != nil {
			return "", err
		}
		writable = append(writable, resolved)
	}
	var unreadable []string
	for _, folder := range r.Unreadable {
		resolved, err := sandboxPath(folder)
		if err != nil {
			return "", err
		}
		unreadable = append(unreadable, resolved)
	}
	var profile strings.Builder
	// Everything is refused but what these rules and the ones below allow, as
	// in the CLI's profile.
	profile.WriteString(developerBaseRules)
	profile.WriteString("(allow mach-lookup")
	for _, service := range developerMachServices {
		fmt.Fprintf(&profile, " (global-name %s)", sandboxString(service))
	}
	for _, service := range r.MachServices {
		service = strings.TrimSpace(service)
		switch {
		case service == "" || service == "*":
			// An empty name matches no service. A lone "*" is every service to
			// the CLI; it is not opened here, so such a check fails where the
			// developer could have worked, and never the other way.
			continue
		case strings.HasSuffix(service, "*"):
			fmt.Fprintf(&profile, " (global-name-prefix %s)", sandboxString(strings.TrimSuffix(service, "*")))
		default:
			fmt.Fprintf(&profile, " (global-name %s)", sandboxString(service))
		}
	}
	profile.WriteString(")\n")
	// The network: what the CLI's profile allows for allowLocalBinding, the one
	// network setting a developer is given. Binding and accepting on any of
	// this machine's addresses, and connecting only to localhost, which to the
	// sandbox is every address of this machine and no other host's. No socket
	// file may be connected to or created, since no rule allows either.
	profile.WriteString("(allow network-bind (local ip \"*:*\"))\n")
	profile.WriteString("(allow network-inbound (local ip \"*:*\"))\n")
	profile.WriteString("(allow network-outbound (remote ip \"localhost:*\"))\n")
	// Reading: the refused folders, on top of the reading the base rules
	// allow.
	for _, folder := range unreadable {
		fmt.Fprintf(&profile, "(deny file-read* (subpath %s))\n", sandboxString(folder))
	}
	// Writing: only the device files and folders a developer may write.
	profile.WriteString("(allow file-write*")
	for _, device := range deviceWrites {
		fmt.Fprintf(&profile, " (literal %s)", sandboxString(device))
	}
	for _, folder := range writable {
		fmt.Fprintf(&profile, " (subpath %s)", sandboxString(folder))
	}
	profile.WriteString(")\n")
	// The processor's features: a developer's own Bash may read only those
	// hw.optional names that begin hw.optional.arm (hw.optional.arm64,
	// hw.optional.armv8_*, hw.optional.arm.FEAT_*), and is refused the rest,
	// hw.optional.neon, hw.optional.AdvSIMD and hw.optional.floatingpoint among
	// them. A tool that reads one before it starts stops there, as the Android
	// emulator does (DeveloperRestrictionsRefusal), so the reproduction refuses
	// the same names rather than letting such a tool pass a check the developer
	// could never run. The base rules already allow no other hw.optional
	// name, since they refuse every setting they do not list; these two say
	// it again so the refusal holds whatever that list comes to allow.
	profile.WriteString("(deny sysctl-read (sysctl-name-prefix \"hw.optional.\"))\n")
	profile.WriteString("(allow sysctl-read (sysctl-name-prefix \"hw.optional.arm\"))\n")
	return profile.String(), nil
}

// processorFeaturesRefused is what the Android emulator's graphics library
// (Qt) prints when it cannot read the processor's features and so takes the
// processor for one it does not support. Under the developer's restrictions
// that is the refusal of hw.optional.neon, on a processor that has it; the
// emulator then stops with exit status 132 before it starts any device.
const processorFeaturesRefused = "Incompatible processor. This Qt build requires the following features"

// DeveloperRestrictionsRefusal says in plain words why a command run under the
// developer's restrictions could not run there, where what it printed shows
// one of the refusals those restrictions make and that a person can act on,
// and is empty otherwise. A command it names cannot be made to pass by any
// change to the work: the environment has to run where the harness runs.
func DeveloperRestrictionsRefusal(output string) string {
	if strings.Contains(output, processorFeaturesRefused) {
		return "the developer session's restrictions refuse reading the processor's features, which the Android emulator reads before it starts, so the emulator cannot run under them; " +
			"a person has to change this environment to where: harness in the project's configuration, and no repair of the work can make it pass"
	}
	return ""
}

// ProjectMachServices are the system services the worktree's own Claude Code
// settings, .claude/settings.json, add to what a developer's Bash may look up
// with sandbox.network.allowMachLookup. The CLI merges that list into the one
// the harness gives a developer, so a project that lets its developers reach
// the simulator service there has its checks run with the same. Settings
// outside the worktree, such as the person's own, are not read, so a service
// only they add is refused here even where a developer reaches it: the check
// can fail where the developer could have worked, and never the other way.
func ProjectMachServices(worktree string) ([]string, error) {
	path := filepath.Join(worktree, ".claude", "settings.json")
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the settings a developer's worktree carries: %w", err)
	}
	var settings struct {
		Sandbox struct {
			Network struct {
				AllowMachLookup []string `json:"allowMachLookup"`
			} `json:"network"`
		} `json:"sandbox"`
	}
	if err := json.Unmarshal(content, &settings); err != nil {
		return nil, fmt.Errorf("read the settings a developer's worktree carries in %s: %w", path, err)
	}
	return settings.Sandbox.Network.AllowMachLookup, nil
}

// Wrap is command run under the restrictions: sandbox-exec with the profile,
// then the command as it was. It is refused off macOS, where the developer
// session's sandbox is not reproduced. A process that is itself inside a
// sandbox, such as a developer's own Bash, cannot start one: sandbox-exec says
// "sandbox_apply: Operation not permitted" and exits 71 (DeveloperSandboxRefused).
func (r DeveloperRestrictions) Wrap(command execution.Command) (execution.Command, error) {
	if runtime.GOOS != "darwin" {
		return execution.Command{}, fmt.Errorf("%w: they are reproduced only on macOS, and this is %s", ErrDeveloperRestrictionsUnavailable, runtime.GOOS)
	}
	if strings.TrimSpace(command.Name) == "" {
		return execution.Command{}, errors.New("a command to run under the developer's restrictions names no program")
	}
	profile, err := r.Profile()
	if err != nil {
		return execution.Command{}, fmt.Errorf("%w: %w", ErrDeveloperRestrictionsUnavailable, err)
	}
	wrapped := command
	wrapped.Name = sandboxExec
	wrapped.Args = append([]string{"-p", profile, command.Name}, command.Args...)
	if wrapped.Dir == "" {
		wrapped.Dir = r.Worktree
	}
	return wrapped, nil
}

// DeveloperSandboxRefused reports whether what sandbox-exec wrote says it
// could not apply its profile at all, which is what it says when the process
// starting it is already inside a sandbox. The command was never run.
func DeveloperSandboxRefused(stderr string) bool {
	return strings.Contains(stderr, "sandbox_apply: Operation not permitted")
}

// sandboxPath is a folder as a sandbox rule names it: absolute, existing, and
// with every link resolved, since /tmp and /var are links on macOS.
func sandboxPath(folder string) (string, error) {
	absolute, err := filepath.Abs(folder)
	if err != nil {
		return "", fmt.Errorf("folder %s for the developer's restrictions: %w", folder, err)
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf("folder %s for the developer's restrictions could not be resolved: %w", folder, err)
	}
	if info, err := os.Stat(resolved); err != nil || !info.IsDir() {
		return "", fmt.Errorf("folder %s for the developer's restrictions is not a folder", folder)
	}
	return resolved, nil
}

// sandboxString is value as a quoted string in a sandbox profile.
func sandboxString(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
}
