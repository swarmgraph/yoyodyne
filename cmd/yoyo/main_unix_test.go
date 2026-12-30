//go:build darwin || linux

package main

import (
	"bufio"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// asYoyoVariable makes this test binary, started again by the test below, the
// yoyo executable itself.
const asYoyoVariable = "YOYODYNE_MAIN_TEST_AS_YOYO"

func TestMain(m *testing.M) {
	if os.Getenv(asYoyoVariable) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// Every yoyo command clears the children it had before it became this build,
// so every part that moves onto a new build does. The shell here starts a child
// and becomes yoyo in place, as a part moving onto a new build does, and
// `goals guard` stays running for as long as its input is open.
func TestYoyoClearsAChildItHadBeforeItBecameThisBuild(t *testing.T) {
	t.Parallel()

	command := exec.Command("/bin/sh", "-c", `/bin/sleep 1 >/dev/null & echo $!; exec "$0" goals guard`, os.Args[0])
	command.Env = append(os.Environ(), asYoyoVariable+"=1")
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = input.Close(); _ = command.Wait() })
	line, err := bufio.NewReader(output).ReadString('\n')
	if err != nil {
		t.Fatalf("read the child's number: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		look, err := runstate.LookProcess(pid)
		if err == nil && !look.Exists {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("pid %d still has an entry in the process table: %+v, %v", pid, look, err)
		}
	}
	if look, err := runstate.LookProcess(command.Process.Pid); err != nil || !look.Running() {
		t.Fatalf("yoyo is no longer running, so its ending is what cleared the child: %+v, %v", look, err)
	}
}
