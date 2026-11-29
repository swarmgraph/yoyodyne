package checks

import (
	"bytes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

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
	worktree, scratch, services := t.TempDir(), t.TempDir(), t.TempDir()
	profile, err := DeveloperRestrictions{Worktree: worktree, Scratch: scratch, Unreadable: []string{services}}.Profile()
	if err != nil {
		t.Fatalf("Profile() error = %v", err)
	}
	for _, folder := range []string{worktree, scratch, services} {
		resolved, _ := filepath.EvalSymlinks(folder)
		if !strings.Contains(profile, strconv.Quote(resolved)) {
			t.Fatalf("profile never names %s:\n%s", resolved, profile)
		}
	}
	for _, want := range []string{"(deny network*)", `(allow network-outbound (remote ip "localhost:*"))`, "(deny file-write*)", "(deny file-read* (subpath"} {
		if !strings.Contains(profile, want) {
			t.Fatalf("profile never says %s:\n%s", want, profile)
		}
	}
}
