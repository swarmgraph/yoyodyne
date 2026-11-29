package execution

import (
	"net"
	"os"
	"slices"
	"testing"
)

// On Linux a process's listening ports are read from /proc, not by running
// lsof: with no lsof anywhere on PATH, the port this test listens on is still
// found.
func TestLinuxListeningReadsProcWithoutLsof(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	pid := os.Getpid()
	got := (systemProcessTable{}).listening(pid)
	if !slices.Contains(got, listener.Addr().String()) {
		t.Fatalf("listening(%d) = %q, want it to hold %s", pid, got, listener.Addr())
	}
}
