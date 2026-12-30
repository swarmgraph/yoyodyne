//go:build darwin || linux

package supervise

// The children a process has from before it moved onto a new build.
//
// A part that re-executes itself (internal/redeploy) keeps its process number,
// and with it every child it had. The code that was waiting on those children
// is gone with the old build, so one that ends afterwards stays in the process
// table, named after its program and counted against the user's limit on
// processes, until the part itself ends. The supervisor's own are mostly
// Claude Code sessions: the document check after a landing and the daily
// document pass run inside it, and a move does not wait for either.
//
// So each `yoyo` process, as the first thing it does, lists the children it
// already has. It has started none itself yet, so every one of them is from
// before, whichever build that was and whether or not it recorded anything.
// Those, and only those, are collected as they exit. A child is asked about by
// its own number and never as "any child", because this process's own commands
// are waited on by whoever started them, and a wait for any child would take
// their exit results. Nothing here signals a process: one still going is left
// to go on.

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// inheritedInterval is how often the inherited children still running are asked
// whether they have exited.
const inheritedInterval = 2 * time.Second

// inheritedChild is one child from before the move. Its start time is what
// tells it from a later process given the same number.
type inheritedChild struct {
	pid     int
	started time.Time
}

// CollectInherited collects the children this process already has as they exit:
// those that have exited before it returns, and the rest beside the caller's
// work until none is left. It must be called before this process starts any
// child of its own.
func CollectInherited() error {
	return collectInherited(inheritedInterval)
}

func collectInherited(every time.Duration) error {
	children, err := childrenOf(os.Getpid())
	if err != nil {
		return fmt.Errorf("list the processes this one had started before it moved onto this build: %w", err)
	}
	var left []inheritedChild
	for _, child := range children {
		look, err := lookProcess(child.pid)
		if err != nil || !look.Exists || look.StartedAt.IsZero() {
			// Without its start time it could not be told from a later process
			// with its number, so it is left for the next move to look at.
			continue
		}
		left = append(left, inheritedChild{pid: child.pid, started: look.StartedAt})
	}
	if left = collectEnded(left); len(left) == 0 {
		return nil
	}
	go func() {
		for len(left) > 0 {
			time.Sleep(every)
			left = collectEnded(left)
		}
	}()
	return nil
}

// collectEnded collects each child that has exited and returns those still to
// be collected. One whose number now belongs to no process, or to another one,
// was collected elsewhere, as the supervisor does with a part it stops, and is
// dropped without being waited on.
func collectEnded(children []inheritedChild) []inheritedChild {
	var left []inheritedChild
	for _, child := range children {
		look, err := lookProcess(child.pid)
		switch {
		case err != nil:
			left = append(left, child)
		case !isInherited(child, look):
		case !look.Exited:
			left = append(left, child)
		default:
			var status syscall.WaitStatus
			got, err := syscall.Wait4(child.pid, &status, syscall.WNOHANG, nil)
			// Not handed over yet, or interrupted: asked again next time.
			if (err == nil && got != child.pid) || errors.Is(err, syscall.EINTR) {
				left = append(left, child)
			}
		}
	}
	return left
}

func isInherited(child inheritedChild, look runstate.ProcessLook) bool {
	return look.Exists && look.StartedAt.Equal(child.started)
}
