package shutdown

import (
	"context"
	"errors"
	"os"
	"syscall"
	"testing"
	"time"
)

// What happens as soon as a goroutine is scheduled is waited for here and never
// bounded: two seconds was the bound, and it is the kind a loaded machine under
// the race detector reaches with the goroutine still to be scheduled. The grace
// is the test's own where the claim is about which of the grace and the work
// came first: a twenty-millisecond timer asked not to have fired before the
// test's next line is a question a loaded machine answers wrongly.

// A stop signal cancels the work and puts the operating system's disposition
// back in the same moment.
//
// The second half is the one that was missing. A process holding SIGTERM away
// from its default disposition swallows every signal after the first, so an
// operator watching a wedged session ignore them has nothing left below SIGKILL
// -- which is what an hour of silence on 2026-09-05 cost, and what this makes
// impossible whatever the process is stuck in.
func TestAStopSignalCancelsTheWorkAndGivesTheSignalBack(t *testing.T) {
	t.Parallel()

	signals := make(chan os.Signal, 1)
	restored := make(chan struct{})
	ctx, stop := answering(context.Background(), signals, measured(time.Hour),
		func() { close(restored) },
		func() { t.Error("the process exited itself while it still had its grace") })
	defer stop()

	signals <- syscall.SIGTERM
	<-ctx.Done()
	// Given back, or a second signal would be swallowed exactly as the first
	// was.
	<-restored
}

// A process that does not stop within its grace exits where it stands.
//
// This is the whole of what the deadline is for: the work has been asked to
// stop, whatever it is doing is not observing the request, and the process
// ending itself is what turns an unkillable session into one restart.
func TestAProcessThatDoesNotStopWithinItsGraceExits(t *testing.T) {
	t.Parallel()

	signals := make(chan os.Signal, 1)
	exited := make(chan struct{})
	_, stop := answering(context.Background(), signals, measured(time.Millisecond),
		func() {},
		func() { close(exited) })
	defer stop()

	signals <- syscall.SIGTERM
	<-exited
}

// A process that stops on the cancellation is not exited by the grace measured
// against it. Nothing about the ordinary stop changes: the work returns, the
// command reports what it did, and the exit code is the command's rather than
// this.
func TestAProcessThatStopsIsNotExitedBehindIt(t *testing.T) {
	t.Parallel()

	signals := make(chan os.Signal, 1)
	// A grace only this test can end, and word of it being disarmed: the grace
	// cannot run out behind the work however late the work returns, so what is
	// asserted is that returning disarms it rather than that it returned in time.
	expired := make(chan time.Time)
	disarmed := make(chan struct{})
	ctx, stop := answering(context.Background(), signals,
		func() (<-chan time.Time, func()) { return expired, func() { close(disarmed) } },
		func() {},
		func() { t.Error("a process that stopped when it was asked to was exited by the grace behind it") })

	signals <- syscall.SIGTERM
	<-ctx.Done()
	// The work returning, which is the whole of what a stopping process is
	// expected to do.
	stop()

	// Disarmed is the grace given up on the way out, which only the work
	// returning does; the grace running out would have exited instead.
	<-disarmed
	select {
	case expired <- time.Now():
		t.Fatal("the grace was still being waited on after the work returned")
	default:
	}
}

// Calling the returned function more than once is what a command that both
// returns and defers it does, and it is not a reason to panic on a process that
// has already done its work.
func TestStoppingTwiceIsNotAFailure(t *testing.T) {
	t.Parallel()

	_, stop := answering(context.Background(), make(chan os.Signal, 1), measured(time.Hour), func() {}, func() {})
	stop()
	stop()
}

// The cancellation a stop signal makes carries the stop as its cause, naming
// the signal, so a run cancelled by it is recorded as stopped for a restart
// rather than as cancelled; and it still reads as context.Canceled to every
// check written before it carried one.
func TestAStopSignalCancelsWithAStopForARestart(t *testing.T) {
	t.Parallel()

	signals := make(chan os.Signal, 1)
	ctx, stop := answering(context.Background(), signals, measured(time.Hour), func() {}, func() {})
	defer stop()

	signals <- syscall.SIGTERM
	<-ctx.Done()
	asked, ok := Asked(ctx)
	if !ok {
		t.Fatalf("the cause is %v, want a stop for a restart", context.Cause(ctx))
	}
	if asked.Signal != syscall.SIGTERM.String() || asked.At.IsZero() {
		t.Fatalf("the stop is %+v, want it to name the signal and when it came", asked)
	}
	if !errors.Is(context.Cause(ctx), context.Canceled) {
		t.Fatal("the stop does not read as context.Canceled")
	}
}

// Work that returns by itself is not stopped for a restart: its context ends
// with no stop behind it.
func TestReturningIsNotAStopForARestart(t *testing.T) {
	t.Parallel()

	ctx, stop := answering(context.Background(), make(chan os.Signal, 1), measured(time.Hour), func() {}, func() {})
	stop()
	<-ctx.Done()
	if asked, ok := Asked(ctx); ok {
		t.Fatalf("the work returned on its own and reads as stopped by %+v", asked)
	}
}
