//go:build darwin || linux

package supervise

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/redeploy"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// movingPartVariable makes this test binary, started again by a test, a part
// of the product that starts sessions and then moves onto a new build. Its
// value says which build it is on.
const movingPartVariable = "YOYODYNE_SUPERVISE_TEST_MOVING_PART"

// movingPartFolder is where the sessions of that part find the files that end
// them, one named after each session's number.
const movingPartFolder = "YOYODYNE_SUPERVISE_TEST_MOVING_FOLDER"

// movingPartSessions is how many sessions the part has going when it moves.
const movingPartSessions = 6

// movingPartCommands is how many commands the part runs after it has moved.
const movingPartCommands = 150

// sessionScript stands in for an AI session: it goes on until its file exists,
// or a minute has passed whatever became of the test. It writes nothing, so
// losing the pipe it writes to does not end it.
const sessionScript = `n=0; while [ ! -e "$1" ] && [ $n -lt 600 ]; do n=$((n+1)); sleep 0.1; done`

// movingPart is that part. On the old build it starts its sessions the way the
// harness starts every session, and re-executes itself while they are going.
// On the new one it does what main does first, and then runs commands of its
// own, saying which of them had an exit result other than their own.
func movingPart(stage string) int {
	time.AfterFunc(time.Minute, func() { os.Exit(3) })
	ctx := context.Background()
	if stage == "old" {
		started := make(chan int)
		for number := range movingPartSessions {
			go func() {
				_, _ = execution.OSProcessRunner{}.Run(ctx, execution.Command{
					Name: "/bin/sh", Args: []string{"-c", sessionScript, "session", filepath.Join(os.Getenv(movingPartFolder), strconv.Itoa(number))},
					Started: func(process execution.StartedProcess) {
						fmt.Printf("session %d %d\n", number, process.PID)
						started <- number
					},
				}, nil)
			}()
		}
		for range movingPartSessions {
			<-started
		}
		_ = os.Setenv(movingPartVariable, "new")
		self, err := redeploy.Running()
		if err == nil {
			err = self.Take(self.Args())
		}
		fmt.Println("failed", err)
		return 2
	}
	if err := collectInherited(time.Millisecond); err != nil {
		fmt.Println("failed", err)
		return 2
	}
	fmt.Println("moved", os.Getpid())
	wrong := 0
	for number := range movingPartCommands {
		want := number % 100
		result, err := execution.OSProcessRunner{}.Run(ctx, execution.Command{Name: "/bin/sh", Args: []string{"-c", "exit " + strconv.Itoa(want)}}, nil)
		if err != nil || result.ExitCode != want {
			wrong++
			fmt.Printf("wrong command %d exited %d, want %d: %v\n", number, result.ExitCode, want, err)
		}
	}
	fmt.Println("commands", wrong)
	// Stays, as a part does, until the test closes its input.
	_, _ = os.Stdin.Read(make([]byte, 1))
	return 0
}

// movedPart is a part that has moved onto a new build with its sessions going.
type movedPart struct {
	folder   string
	sessions map[int]int
	lines    *bufio.Scanner
}

// end lets one session end.
func (p movedPart) end(t *testing.T, number int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(p.folder, strconv.Itoa(number)), nil, 0o600); err != nil {
		t.Fatalf("let session %d end: %v", number, err)
	}
}

// until reads what the part says up to the line that opens with word, and
// returns the rest of it with the lines before.
func (p movedPart) until(t *testing.T, word string) (string, []string) {
	t.Helper()
	var before []string
	for p.lines.Scan() {
		if said, found := strings.CutPrefix(p.lines.Text(), word+" "); found {
			return said, before
		}
		before = append(before, p.lines.Text())
	}
	t.Fatalf("the part ended without saying %q: %q", word, before)
	return "", nil
}

func startMovedPart(t *testing.T) movedPart {
	t.Helper()
	part := movedPart{folder: t.TempDir(), sessions: map[int]int{}}
	command := exec.Command(os.Args[0], "-test.run=^$")
	command.Env = append(os.Environ(), movingPartVariable+"=old", movingPartFolder+"="+part.folder)
	command.Stderr = os.Stderr
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatalf("start the part: %v", err)
	}
	t.Cleanup(func() {
		for number := range movingPartSessions {
			_ = os.WriteFile(filepath.Join(part.folder, strconv.Itoa(number)), nil, 0o600)
		}
		_ = input.Close()
		_ = command.Wait()
	})
	part.lines = bufio.NewScanner(output)
	moved, before := part.until(t, "moved")
	if moved != strconv.Itoa(command.Process.Pid) {
		t.Fatalf("the part is process %s after its move, want it still %d", moved, command.Process.Pid)
	}
	for _, line := range before {
		var number, pid int
		if _, err := fmt.Sscanf(line, "session %d %d", &number, &pid); err == nil {
			part.sessions[number] = pid
		}
	}
	if len(part.sessions) != movingPartSessions {
		t.Fatalf("the part started %v, want %d sessions: %q", part.sessions, movingPartSessions, before)
	}
	for number, pid := range part.sessions {
		if look, err := runstate.LookProcess(pid); err != nil || !look.Running() {
			t.Fatalf("session %d, pid %d, is not going after the move: %+v, %v", number, pid, look, err)
		}
	}
	return part
}

// waitForNoEntry waits for a process to have left the process table.
func waitForNoEntry(t *testing.T, pid int) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		look, err := runstate.LookProcess(pid)
		if err == nil && !look.Exists {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("pid %d still has an entry in the process table: %+v, %v", pid, look, err)
		}
	}
}

// A session a part had going when it moved onto a new build leaves no entry in
// the process table once it ends, while one that has not ended is left running.
func TestASessionThatEndsAfterItsPartMovedLeavesNoEntryAndOneStillGoingIsLeftRunning(t *testing.T) {
	t.Parallel()

	part := startMovedPart(t)
	part.end(t, 0)
	waitForNoEntry(t, part.sessions[0])
	for number := 1; number < movingPartSessions; number++ {
		if look, err := runstate.LookProcess(part.sessions[number]); err != nil || !look.Running() {
			t.Fatalf("session %d, which had not ended, is no longer running: %+v, %v", number, look, err)
		}
	}
	for number := 1; number < movingPartSessions; number++ {
		part.end(t, number)
		waitForNoEntry(t, part.sessions[number])
	}
}

// Every command a part runs after its move has its own exit result, while the
// sessions from before the move end and are cleared beside it.
func TestACommandStartedAfterTheMoveKeepsItsOwnExitResult(t *testing.T) {
	t.Parallel()

	part := startMovedPart(t)
	for number := range movingPartSessions {
		part.end(t, number)
	}
	wrong, said := part.until(t, "commands")
	if wrong != "0" {
		t.Fatalf("%s of %d commands lost their own exit result: %q", wrong, movingPartCommands, said)
	}
	for _, pid := range part.sessions {
		waitForNoEntry(t, pid)
	}
}

// A process given the number of an inherited child after that one was collected
// elsewhere is not collected in its place: whoever started it reads its result.
func TestAProcessWithAnInheritedChildsNumberIsLeftToWhoeverStartedIt(t *testing.T) {
	t.Parallel()

	command := exec.Command("/bin/sh", "-c", "exit 7")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	pid := command.Process.Pid
	var look runstate.ProcessLook
	for end := time.Now().Add(10 * time.Second); !look.Exited; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("pid %d did not exit: %+v", pid, look)
		}
		look, _ = runstate.LookProcess(pid)
	}
	if left := collectEnded([]inheritedChild{{pid: pid, started: look.StartedAt.Add(-time.Hour)}}); len(left) != 0 {
		t.Fatalf("collectEnded() left %+v, want the child that is gone dropped", left)
	}
	var exit *exec.ExitError
	if err := command.Wait(); !errors.As(err, &exit) || exit.ExitCode() != 7 {
		t.Fatalf("Wait() = %v, want the command's own exit status 7", err)
	}
}
