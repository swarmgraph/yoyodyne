package checks

import (
	"bytes"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// runRestricted runs a shell command under the restrictions and returns what
// it wrote and whether it exited zero. It skips the test where this process is
// already inside a sandbox, which cannot start another: a developer's own Bash
// is one, and the harness's run of the checks is not.
func runRestricted(t *testing.T, restrictions DeveloperRestrictions, script string) (string, bool) {
	t.Helper()
	wrapped, err := restrictions.Wrap(execution.Command{Name: "/bin/sh", Args: []string{"-c", script}})
	if err != nil {
		t.Fatalf("Wrap() error = %v", err)
	}
	command := exec.Command(wrapped.Name, wrapped.Args...)
	command.Dir = wrapped.Dir
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err = command.Run()
	if DeveloperSandboxRefused(stderr.String()) {
		t.Skipf("this process is inside a sandbox already, so sandbox-exec cannot start one: %s", strings.TrimSpace(stderr.String()))
	}
	return stdout.String() + stderr.String(), err == nil
}

// A command run under the developer's restrictions cannot reach the network
// where the developer session cannot. Localhost, which the developer's
// allowLocalBinding permits, is reached, and so is this machine's own address
// on another interface: the sandbox's "localhost" is every address of this
// machine, in a developer's own Bash as here. Any other host is refused by the
// sandbox, which says "Operation not permitted", and the same connection made
// unrestricted never says that, so the refusal is the sandbox's and not the
// network's. Each host is tried both ways: another address on this machine's
// own network, and an address that is no host at all. The command may write in
// its worktree and not beside it, and cannot read a folder it is refused.
//
// Each step reports on its own rather than stopping the test, so one run names
// every step that fails.
func TestACommandUnderTheDevelopersRestrictionsCannotReachTheNetwork(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("the developer session's restrictions are reproduced only on macOS")
	}

	worktree, outside, refused := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(refused, "secret"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	restrictions := DeveloperRestrictions{Worktree: worktree, Unreadable: []string{refused}}

	listener, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			_ = connection.Close()
		}
	}()
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)

	// nc says why a connection failed only when given -v; without it a refused
	// connection exits 1 and writes nothing, so "Operation not permitted", which
	// is what tells the sandbox's refusal from the network's, is never seen.
	connect := func(host, port string) string { return "/usr/bin/nc -v -z -G 2 " + host + " " + port }
	if output, ok := runRestricted(t, restrictions, connect("127.0.0.1", port)); !ok {
		t.Errorf("localhost was not reached under the developer's restrictions: %s", output)
	}
	own := machineNetwork()
	if own != nil {
		address := own.IP.String()
		if output, err := exec.Command("/bin/sh", "-c", connect(address, port)).CombinedOutput(); err != nil {
			t.Logf("this machine's own address %s is not reachable unrestricted, so whether it is reached restricted is not asked: %s", address, output)
		} else if output, ok := runRestricted(t, restrictions, connect(address, port)); !ok {
			t.Errorf("this machine's own address %s was not reached under the developer's restrictions, which a developer's own Bash reaches: %s", address, output)
		}
	}

	// Another host is refused by the sandbox at once, whether or not anything
	// answers there. Unrestricted, the same connection is answered by the
	// network, refused, timed out or unreachable, and never "Operation not
	// permitted"; where it is, something besides the sandbox refuses it and
	// the refusal below would prove nothing.
	offMachine := []string{"192.0.2.1"}
	if neighbour := neighbourAddress(own); neighbour != "" {
		offMachine = append(offMachine, neighbour)
	}
	for _, host := range offMachine {
		if output, _ := exec.Command("/bin/sh", "-c", connect(host, "80")).CombinedOutput(); strings.Contains(string(output), "Operation not permitted") {
			t.Logf("%s is refused unrestricted too, so its refusal is not asked about: %s", host, output)
			continue
		}
		if output, ok := runRestricted(t, restrictions, connect(host, "80")); ok || !strings.Contains(output, "Operation not permitted") {
			t.Errorf("connecting to %s under the developer's restrictions = %v, %q; want it refused by the sandbox", host, ok, output)
		}
	}

	if output, ok := runRestricted(t, restrictions, "echo x > inside"); !ok {
		t.Errorf("writing in the worktree was refused: %s", output)
	} else if _, err := os.Stat(filepath.Join(worktree, "inside")); err != nil {
		t.Errorf("the write in the worktree did not land: %v", err)
	}
	if output, ok := runRestricted(t, restrictions, "echo x > "+strconv.Quote(filepath.Join(outside, "beside"))); ok {
		t.Errorf("writing beside the worktree was allowed: %s", output)
	}
	if output, ok := runRestricted(t, restrictions, "cat "+strconv.Quote(filepath.Join(refused, "secret"))); ok {
		t.Errorf("reading the refused folder was allowed: %s", output)
	}
}

// machineNetwork is one IPv4 address of this machine other than loopback,
// with its network's mask, or nil where it has none.
func machineNetwork() *net.IPNet {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok && !network.IP.IsLoopback() && !network.IP.IsLinkLocalUnicast() && network.IP.To4() != nil {
			mask := network.Mask
			if len(mask) == net.IPv6len {
				mask = mask[12:]
			}
			return &net.IPNet{IP: network.IP.To4(), Mask: mask}
		}
	}
	return nil
}

// neighbourAddress is an address on own's network other than own's, or empty
// where the network has room for no other host.
func neighbourAddress(own *net.IPNet) string {
	if own == nil {
		return ""
	}
	if ones, bits := own.Mask.Size(); bits != 32 || ones > 30 {
		return ""
	}
	for last := byte(1); last <= 2; last++ {
		candidate := own.IP.Mask(own.Mask)
		candidate[3] |= last
		if !candidate.Equal(own.IP) {
			return candidate.String()
		}
	}
	return ""
}

// The profile is refused for no worktree or a folder that does not exist, and
// names every folder it grants.
func TestTheDevelopersRestrictionsNameEveryFolder(t *testing.T) {
	t.Parallel()

	if _, err := (DeveloperRestrictions{}).Profile(); err == nil {
		t.Fatal("Profile() with no worktree = nil, want it refused")
	}
	if _, err := (DeveloperRestrictions{Worktree: filepath.Join(t.TempDir(), "missing")}).Profile(); err == nil {
		t.Fatal("Profile() for a missing worktree = nil, want it refused")
	}
	worktree, scratch, cache, services := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	profile, err := DeveloperRestrictions{Worktree: worktree, Scratch: scratch, BuildCache: cache, Unreadable: []string{services}}.Profile()
	if err != nil {
		t.Fatalf("Profile() error = %v", err)
	}
	for _, folder := range []string{worktree, scratch, cache, services} {
		resolved, _ := filepath.EvalSymlinks(folder)
		if !strings.Contains(profile, strconv.Quote(resolved)) {
			t.Fatalf("profile never names %s:\n%s", resolved, profile)
		}
	}
	if strings.Contains(profile, "(allow default)") || strings.Contains(profile, "(allow network*)") || strings.Contains(profile, "(allow file-write*)\n") {
		t.Fatalf("profile allows everything of a kind, which a developer's sandbox never does:\n%s", profile)
	}
	if refuse, allow := strings.Index(profile, "\n(deny default)\n"), strings.Index(profile, "(allow "); refuse < 0 || allow < refuse {
		t.Fatalf("profile does not start by refusing everything before it allows anything:\n%s", profile)
	}
	for _, want := range []string{"(version 1)", `(allow network-outbound (remote ip "localhost:*"))`, "(allow process-exec)", "(allow file-read*)", "(deny file-read* (subpath"} {
		if !strings.Contains(profile, want) {
			t.Fatalf("profile never says %s:\n%s", want, profile)
		}
	}
}

// The profile refuses the processor's feature flags a developer's own Bash is
// refused, and still allows the hw.optional.arm names it is allowed, in that
// order, since a sandbox profile's later rule wins.
func TestTheDevelopersRestrictionsRefuseTheProcessorsFeatureFlags(t *testing.T) {
	t.Parallel()

	profile, err := DeveloperRestrictions{Worktree: t.TempDir()}.Profile()
	if err != nil {
		t.Fatalf("Profile() error = %v", err)
	}
	deny := strings.Index(profile, `(deny sysctl-read (sysctl-name-prefix "hw.optional."))`)
	allow := strings.Index(profile, `(allow sysctl-read (sysctl-name-prefix "hw.optional.arm"))`)
	if deny < 0 || allow < deny {
		t.Fatalf("profile does not refuse hw.optional and then allow hw.optional.arm:\n%s", profile)
	}
}

// sandbox-exec reads the whole profile before it applies it, so a profile it
// cannot read is reported even where this process is inside a sandbox already
// and the profile could never be applied.
func TestSandboxExecReadsTheDevelopersRestrictions(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("the developer session's restrictions are reproduced only on macOS")
	}
	restrictions := DeveloperRestrictions{Worktree: t.TempDir()}
	wrapped, err := restrictions.Wrap(execution.Command{Name: "/usr/bin/true"})
	if err != nil {
		t.Fatalf("Wrap() error = %v", err)
	}
	output, err := exec.Command(wrapped.Name, wrapped.Args...).CombinedOutput()
	if err != nil && !DeveloperSandboxRefused(string(output)) {
		t.Fatalf("sandbox-exec with the developer's restrictions: %v: %s", err, output)
	}
}

// A command under the developer's restrictions is refused the processor's
// NEON flag, as a developer's own Bash is, and still reads the processor count.
// It asks only on a machine whose processor reports the flag unrestricted.
//
// The sysctl tool can exit zero having printed nothing when the sandbox
// refuses a read, so what is judged is whether the value it prints
// unrestricted is printed under the restrictions, not how the tool exits.
// Under a developer's own Bash the tool is refused for every setting, the
// processor count included ("sysctl fmt -1 1024 1: Operation not permitted",
// measured in a Claude Code developer's Bash on November 29, 2026), because it
// first asks the system how the setting is written, which the sandbox does not
// allow. So the processor count is read under the restrictions with getconf,
// which asks for hw.ncpu by name, as a developer's own Bash can.
func TestACommandUnderTheDevelopersRestrictionsCannotReadTheProcessorsFeatures(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("the developer session's restrictions are reproduced only on macOS")
	}
	read := func(name string) (string, error) {
		output, err := exec.Command("/usr/sbin/sysctl", "-n", name).Output()
		return strings.TrimSpace(string(output)), err
	}
	neon, err := read("hw.optional.neon")
	if err != nil || neon == "" {
		t.Skipf("this machine does not report hw.optional.neon unrestricted, so its refusal is not asked about: %v %q", err, neon)
	}
	ncpu, err := read("hw.ncpu")
	if err != nil || ncpu == "" {
		t.Fatalf("hw.ncpu unrestricted = %q, %v; want this machine's processor count", ncpu, err)
	}
	restrictions := DeveloperRestrictions{Worktree: t.TempDir()}
	if output, _ := runRestricted(t, restrictions, "/usr/sbin/sysctl -n hw.optional.neon 2>/dev/null"); strings.TrimSpace(output) == neon {
		t.Errorf("hw.optional.neon was read under the developer's restrictions: %q", output)
	}
	if output, ok := runRestricted(t, restrictions, "/usr/bin/getconf _NPROCESSORS_CONF"); !ok || strings.TrimSpace(output) != ncpu {
		t.Errorf("hw.ncpu under the developer's restrictions = %q, %v; want %q, which a developer's own Bash reads", output, ok, ncpu)
	}
}

// What the Android emulator prints when it is refused the processor's
// features is named in plain words with the person's step, and other failures
// are not.
func TestTheEmulatorsRefusalUnderTheDevelopersRestrictionsIsNamed(t *testing.T) {
	t.Parallel()

	output := "INFO | Android emulator version 37.2.13.0\nIncompatible processor. This Qt build requires the following features:\n    neon\n"
	said := DeveloperRestrictionsRefusal(output)
	for _, want := range []string{"Android emulator", "processor's features", "where: harness", "a person has to change"} {
		if !strings.Contains(said, want) {
			t.Errorf("refusal = %q, want it to say %q", said, want)
		}
	}
	if said := DeveloperRestrictionsRefusal("emulator: command not found"); said != "" {
		t.Errorf("refusal for a missing emulator = %q, want none", said)
	}
}

// The profile lets a command look up only the system services a developer's
// Bash may, and those the worktree's own settings add: a name ending in "*"
// as every name beginning with what comes before it, and a lone "*" as none.
func TestTheDevelopersRestrictionsNameOnlyTheServicesADeveloperMayLookUp(t *testing.T) {
	t.Parallel()

	worktree := t.TempDir()
	profile, err := DeveloperRestrictions{Worktree: worktree, MachServices: []string{"com.apple.CoreSimulator.*", "com.example.one", "*", " "}}.Profile()
	if err != nil {
		t.Fatalf("Profile() error = %v", err)
	}
	for _, want := range []string{
		"(deny default)",
		`(global-name "com.apple.logd")`,
		`(global-name "com.apple.SecurityServer")`,
		`(global-name-prefix "com.apple.CoreSimulator.")`,
		`(global-name "com.example.one")`,
	} {
		if !strings.Contains(profile, want) {
			t.Errorf("profile never says %s:\n%s", want, profile)
		}
	}
	for _, refused := range []string{`(global-name-prefix "")`, `(global-name "*")`, `(global-name "")`, `"com.apple.CoreSimulator.CoreSimulatorService"`} {
		if strings.Contains(profile, refused) {
			t.Errorf("profile says %s, which a developer is not given:\n%s", refused, profile)
		}
	}
	plain, err := DeveloperRestrictions{Worktree: worktree}.Profile()
	if err != nil {
		t.Fatalf("Profile() error = %v", err)
	}
	if strings.Contains(plain, "CoreSimulator") {
		t.Fatalf("a profile with nothing added names the simulator service:\n%s", plain)
	}
}

// The services a worktree's own .claude/settings.json adds with
// sandbox.network.allowMachLookup are read from it, a worktree with no such
// file adds none, and one that cannot be read is an error rather than none.
func TestTheServicesAWorktreesOwnSettingsAddAreRead(t *testing.T) {
	t.Parallel()

	empty := t.TempDir()
	if services, err := ProjectMachServices(empty); err != nil || len(services) != 0 {
		t.Fatalf("ProjectMachServices(no settings) = %q, %v; want none", services, err)
	}
	worktree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(worktree, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(worktree, ".claude", "settings.json")
	if err := os.WriteFile(settings, []byte(`{"sandbox":{"network":{"allowLocalBinding":true,"allowMachLookup":["com.apple.CoreSimulator.*"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	services, err := ProjectMachServices(worktree)
	if err != nil || len(services) != 1 || services[0] != "com.apple.CoreSimulator.*" {
		t.Fatalf("ProjectMachServices() = %q, %v; want the simulator's services", services, err)
	}
	if err := os.WriteFile(settings, []byte(`{"sandbox":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ProjectMachServices(worktree); err == nil {
		t.Fatal("ProjectMachServices(unreadable settings) = nil error, want it refused")
	}
}

// A helper that needs something a developer's Bash is refused fails under the
// developer's restrictions where it works without them, as xcrun simctl does
// in a developer's own Bash; and a helper that needs nothing the developer is
// refused runs. Every refused helper here passed under the copy that started
// by allowing everything, and each was measured refused in a developer's own
// Bash on November 29, 2026. Each is asked only where it works unrestricted,
// since otherwise its failure under the restrictions would prove nothing.
func TestAHelperThatNeedsAServiceTheDeveloperIsRefusedFailsUnderTheDevelopersRestrictions(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("the developer session's restrictions are reproduced only on macOS")
	}

	worktree := t.TempDir()
	restrictions := DeveloperRestrictions{Worktree: worktree}
	if output, ok := runRestricted(t, restrictions, "uname -s > helper-ran && cat helper-ran"); !ok || !strings.Contains(output, "Darwin") {
		t.Fatalf("a helper needing nothing the developer is refused did not run: %v, %q", ok, output)
	}

	// Each of these the copy that started by allowing everything let through,
	// and a developer's own Bash refuses: a system setting the CLI's profile
	// does not list, a device file it does not grant for writing, and the
	// pasteboard and simulator services.
	helpers := []string{"/usr/sbin/sysctl -n kern.boottime", "echo x > /dev/zero", "/usr/bin/pbpaste > /dev/null"}
	if err := exec.Command("/usr/bin/xcrun", "--find", "simctl").Run(); err == nil {
		helpers = append(helpers, "/usr/bin/xcrun simctl list runtimes")
	}
	asked := 0
	for _, helper := range helpers {
		if output, err := exec.Command("/bin/sh", "-c", helper).CombinedOutput(); err != nil {
			t.Logf("%q does not work unrestricted here, so whether it is refused restricted is not asked: %s", helper, output)
			continue
		}
		asked++
		if output, ok := runRestricted(t, restrictions, helper); ok {
			t.Errorf("%q ran under the developer's restrictions, which refuse the service it looks up: %s", helper, output)
		}
	}
	if asked == 0 {
		t.Skip("no helper the developer's sandbox refuses works on this machine unrestricted")
	}
}

// A command can be put under a Claude Code developer's restrictions, through
// the harness's copy, and under no other provider's: a Codex developer's, or
// one whose provider is not known, is refused with the reason, so its check is
// never run and never passes.
func TestOnlyAClaudeCodeDevelopersRestrictionsCanBeApplied(t *testing.T) {
	t.Parallel()

	if err := DeveloperRestrictionsFor(domain.BackendClaudeCode); err != nil {
		t.Fatalf("DeveloperRestrictionsFor(claude-code) = %v, want the copy used", err)
	}
	for _, provider := range []domain.Backend{domain.BackendCodex, "my-openai-harness", ""} {
		err := DeveloperRestrictionsFor(provider)
		if err == nil || !errors.Is(err, ErrDeveloperRestrictionsUnavailable) {
			t.Fatalf("DeveloperRestrictionsFor(%q) = %v, want it refused as restrictions that cannot be applied", provider, err)
		}
		if provider != "" && !strings.Contains(err.Error(), string(provider)) {
			t.Fatalf("DeveloperRestrictionsFor(%q) = %v, want it to name the provider", provider, err)
		}
	}
}
