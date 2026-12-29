package beads

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// The harness's own bd calls take turns at the store, in the order they asked,
// except that a reading for a person's turn goes ahead of readings that only
// refresh a page (turnkind.go).
//
// bd lets one process into its embedded store at a time, and a bd that finds
// the store taken does not wait in line: it sleeps and tries again, sleeping
// longer each time. When the holder finishes, whichever bd happens to try next
// gets in, usually one that has only just arrived, while the one that has
// waited longest is the one sleeping longest. So under steady use the oldest
// caller keeps losing, however quick each call is, and runs to its limit. On a
// copy of the live store, where every call took under two seconds alone, six
// callers making single-item reads together waited up to 48 seconds, and three
// reads started behind one listing got in 0.5, 1.1 and 3.1 seconds after it
// ended (docs/history/diagnoses/yoyodyne-ifd-428-126-4-24-slow-listings.md). On the
// live factory, with two to four calls waiting at any moment, that was the
// two-minute timeouts.
//
// So every bd call the harness makes on the live store waits here for the calls
// that asked before it, and starts bd only when none of them is still waiting
// or running. Then at most one of the harness's bd processes is ever waiting on
// bd's own lock, and only against processes the harness does not start, such
// as a person's own bd.
//
// The line is a directory of tickets inside the store's own directory, beside
// the write locks, so every harness process reaching one store shares it. A
// ticket is a file named for when it was taken, held under an advisory lock for
// as long as its call waits and runs, and removed when the call ends. The
// operating system drops the lock when its holder dies, so a ticket left behind
// by a process that died is one nobody holds, and the next caller to find it
// removes it rather than waiting on it.
//
// A build from before the kinds waits for every ticket named before its own,
// whatever its kind, and marks its own tickets with none. So a call that goes
// ahead of a page's reading passes only tickets that say they are a page's, and
// waits for every other one named before its own: an earlier build's call is
// then either finished before it starts or still waiting, for the page's
// ticket it was passed with or for its own. Two calls of this build are kept
// apart, now that a ticket's name alone no longer orders them, by the running
// lock, which each holds from when it is let through until its call ends.
//
// The rebuild of the store, which holds the store lock exclusive, makes its
// calls without a ticket (storelock.go): no other harness call can be in the
// line while it holds that lock. A client running bd in server mode makes its
// calls without one too, because a server does not admit one process at a time.

// turnDirectory is where the tickets are, relative to the store.
const turnDirectory = writeLockDirectory + "/turns"

// turnSuffix ends every ticket's name, so nothing else in the directory is read
// as one.
const turnSuffix = ".turn"

// turnPoll is how often a waiting call looks whether its turn has come.
const turnPoll = 10 * time.Millisecond

// turnTakingGrace is how long a ticket may stand unheld before it is taken to
// be one its process left behind: the moment between a ticket being made and
// its lock being taken is far shorter.
const turnTakingGrace = 2 * time.Second

// turnSequence tells apart two tickets one process takes in the same
// nanosecond.
var turnSequence atomic.Uint64

// turnRunningLock is the lock, beside the tickets' directory, that a call holds
// while it runs.
const turnRunningLock = writeLockDirectory + "/turns-running.lock"

// turnBusy is a call that waited out its bound behind the harness's other
// calls, and so was never made. Like a call bd's own bound stopped, it reads as
// ErrUnanswered.
type turnBusy struct{ error }

func (b turnBusy) Unwrap() error        { return b.error }
func (b turnBusy) Is(target error) bool { return target == ErrUnanswered }

// takesTurns reports whether this client's calls wait in the line: every
// client on the live store, except the rebuild's, one running bd in server mode,
// and one made to skip it (UnorderedCalls).
func (c Client) takesTurns() bool {
	return c.Dir != "" && !c.storeLocked && !c.serverMode && !c.UnorderedCalls && turnsSupported
}

// takeTurn waits until this call's turn at the client's store has come, for at
// most one call's bound, and returns what ends the turn. A call's turn comes
// when no bd call the harness asked to make before it is still waiting or
// running, apart from the page readings a person's reading goes ahead of. Where
// no store is found, or the call is the rebuild's or runs against a server, it
// returns at once with nothing to end.
func (c Client) takeTurn(ctx context.Context, kind turnKind) (func(), error) {
	if !c.takesTurns() {
		return func() {}, nil
	}
	store := storeDirectory(c.Dir, c.beadsDirVariable())
	if store == "" {
		return func() {}, nil
	}
	root, err := repowrite.NewRoot(store)
	if err != nil {
		return nil, fmt.Errorf("take a turn at the tracker's store: %w", err)
	}
	waiting, cancel := context.WithTimeout(ctx, c.timeout())
	defer cancel()
	over := passedOverOf(ctx)
	// A reading of a picture whose time is used up keeps its place from the
	// start, so no person's reading goes ahead of it at all.
	keepsPlace := kind == turnPage && over.usedUp()
	name, ticket, err := takeTicket(waiting, root, kind, keepsPlace)
	if err != nil {
		return nil, fmt.Errorf("take a turn at the tracker's store: %w", err)
	}
	leave := func() {
		_, _ = root.RemoveFile(turnDirectory + "/" + name)
		_ = unlockWriteFile(ticket)
		_ = ticket.Close()
	}
	line := turnLine{root: root, directory: filepath.Join(store, turnDirectory), mine: name, ticket: ticket, over: over, keepsPlace: keepsPlace}
	defer func() {
		if line.passed {
			line.over.end()
		}
	}()
	for {
		running, ahead, err := line.come()
		if err != nil {
			leave()
			return nil, fmt.Errorf("take a turn at the tracker's store: %w", err)
		}
		if running != nil {
			return func() {
				leave()
				_ = unlockWriteFile(running)
				_ = running.Close()
			}, nil
		}
		select {
		case <-waiting.Done():
			leave()
			if errors.Is(waiting.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
				held := c.whoHeld("the turn ahead of it", filepath.Join(store, ahead))
				return nil, turnBusy{fmt.Errorf("the harness's tracker calls ahead of this one did not finish within %s, so this call was not made (%s): %w", c.timeout(), held, waiting.Err())}
			}
			return nil, waiting.Err()
		case <-time.After(turnPoll):
		}
	}
}

// turnTakingLock is the lock, beside the tickets' directory, that one ticket
// is named, made and held under at a time.
const turnTakingLock = writeLockDirectory + "/turns-taking.lock"

// takeTicket names, makes and holds one ticket, under the lock every ticket is
// taken under, and returns its name and the held file.
//
// The lock is what keeps the line in the order the tickets appear in. A ticket
// is named for the moment it was taken, and a call that was paused between
// reading the clock and making its file would otherwise make a ticket named
// earlier than one already made, held and let through: the earlier-named call
// finds nothing ahead of it, because the other is named after it, and the two
// run at once. Taking the clock, making the file and holding it under one lock
// means a ticket that exists is never named after one made later. A ticket that
// keeps its place from the start says so before the lock is let go, so no
// ticket taken after it is ever seen beside it without that.
func takeTicket(ctx context.Context, root repowrite.Root, kind turnKind, keepsPlace bool) (string, *os.File, error) {
	taking, err := root.OpenAppend(turnTakingLock, 0o600, 0o700)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = taking.Close() }()
	if err := lockWriteFile(ctx, taking); err != nil {
		return "", nil, err
	}
	defer func() { _ = unlockWriteFile(taking) }()
	name := turnName(time.Now(), os.Getpid(), turnSequence.Add(1), kind)
	ticket, err := root.OpenAppend(turnDirectory+"/"+name, 0o600, 0o700)
	if err != nil {
		return "", nil, err
	}
	// A process looking whether this ticket is held takes it shared for a
	// moment, so taking it here may have to wait that moment out.
	err = lockWriteFile(ctx, ticket)
	if err == nil && keepsPlace {
		err = sayKeepsPlace(ticket)
	}
	if err != nil {
		_, _ = root.RemoveFile(turnDirectory + "/" + name)
		_ = ticket.Close()
		return "", nil, err
	}
	return name, ticket, nil
}

// sayKeepsPlace writes on a page reading's ticket that it is passed over no
// more, which every person's reading looks for before it goes ahead.
func sayKeepsPlace(ticket *os.File) error {
	_, err := ticket.WriteString("keeps its place\n")
	return err
}

// turnName is the name of a ticket taken at taken by process pid: the time
// first, padded so that names sort in the order the tickets were taken, and its
// kind last.
func turnName(taken time.Time, pid int, sequence uint64, kind turnKind) string {
	return fmt.Sprintf("%020d-%010d-%020d%s%s", taken.UnixNano(), pid, sequence, kind.mark(), turnSuffix)
}

// turnTaken is when the ticket named name was taken, and false for a name that
// is not a ticket's.
func turnTaken(name string) (time.Time, bool) {
	stamp, _, found := strings.Cut(strings.TrimSuffix(name, turnSuffix), "-")
	if !found || !strings.HasSuffix(name, turnSuffix) {
		return time.Time{}, false
	}
	nanos, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(0, nanos), true
}

// turnLine is one waiting call's view of the line.
type turnLine struct {
	root      repowrite.Root
	directory string
	// mine is the call's own ticket's name, and ticket the held file.
	mine   string
	ticket *os.File
	// over is how long it, and the readings of its picture, have been. passed is
	// that a person's reading has been seen going ahead of it, from when its time
	// is counted there, and keepsPlace that it has been passed over for as long
	// as it may be and is passed no more.
	over       *passedOver
	passed     bool
	keepsPlace bool
}

// come returns the running lock, held, where this call's turn has come.
// Otherwise it returns, relative to the store, the file of what it waits for.
// The lock's file is open only in the call that has it or is trying for it, so
// asking what holds it open names the call that is running.
func (l *turnLine) come() (*os.File, string, error) {
	if ahead, err := l.waitsFor(); ahead != "" || err != nil {
		return nil, ahead, err
	}
	running, err := l.root.OpenAppend(turnRunningLock, 0o600, 0o700)
	if err != nil {
		return nil, "", err
	}
	locked, err := tryLockWriteFile(running)
	if err != nil || !locked {
		_ = running.Close()
		return nil, turnRunningLock, err
	}
	// The line is looked at again under the lock, because a page's reading may
	// have taken to keeping its place since.
	ahead, err := l.waitsFor()
	if ahead != "" || err != nil {
		_ = unlockWriteFile(running)
		_ = running.Close()
		return nil, ahead, err
	}
	return running, "", nil
}

// waitsFor is what this call has to wait for as the line now stands, relative
// to the store, and "" for nothing. A page's reading that has been passed over
// for pageReadingPassedFor, or whose picture has, says on its ticket that it
// keeps its place.
func (l *turnLine) waitsFor() (string, error) {
	ahead, passing := l.look(time.Now())
	if passing != "" && !l.keepsPlace {
		if !l.passed {
			l.passed = true
			l.over.begin()
		}
		if l.over.usedUp() {
			if err := sayKeepsPlace(l.ticket); err != nil {
				return "", err
			}
			l.keepsPlace = true
		}
	}
	switch {
	case ahead != "":
		return turnDirectory + "/" + ahead, nil
	case passing != "" && !l.keepsPlace:
		return turnDirectory + "/" + passing, nil
	}
	return "", nil
}

// look is the first live ticket this call may not go ahead of, and, for a
// page's reading, the person's reading behind it that is going ahead of it: one
// with no live ticket before it but page readings it may pass. A directory that
// cannot be read at all, which holds this call's own ticket, lets the call go,
// as every call went before there was a line.
func (l *turnLine) look(now time.Time) (ahead, passing string) {
	entries, err := os.ReadDir(l.directory)
	if err != nil {
		return "", ""
	}
	kind := kindOfTurn(l.mine)
	before, behind := entries, []os.DirEntry(nil)
	for at, entry := range entries {
		if entry.Name() >= l.mine {
			before, behind = entries[:at], entries[at:]
			break
		}
	}
	personBehind := false
	if kind == turnPage {
		for _, entry := range behind {
			personBehind = personBehind || kindOfTurn(entry.Name()) == turnPerson
		}
	}
	for _, entry := range before {
		name := entry.Name()
		if kind == turnPerson && l.mayBePassed(name) || !l.live(name, now) {
			continue
		}
		if ahead == "" {
			ahead = name
		}
		if !personBehind || !l.mayBePassed(name) {
			return ahead, ""
		}
	}
	if !personBehind {
		return ahead, ""
	}
	for _, entry := range behind {
		name := entry.Name()
		if name == l.mine || l.mayBePassed(name) || !l.live(name, now) {
			continue
		}
		if kindOfTurn(name) == turnPerson {
			return ahead, name
		}
		return ahead, ""
	}
	return ahead, ""
}

// mayBePassed reports a page reading's ticket that a person's reading may go
// ahead of: one that does not yet say it keeps its place.
func (l *turnLine) mayBePassed(name string) bool {
	if kindOfTurn(name) != turnPage {
		return false
	}
	info, err := os.Lstat(filepath.Join(l.directory, name))
	return err != nil && errors.Is(err, os.ErrNotExist) || err == nil && info.Size() == 0
}

// live reports a ticket a call still holds. A ticket nobody holds that is older
// than turnTakingGrace is one whose process died; it is removed on the way
// past. A ticket that cannot be looked at is taken to be held, so a call never
// jumps the line on a doubt about one ticket.
func (l *turnLine) live(name string, now time.Time) bool {
	taken, ok := turnTaken(name)
	if !ok {
		return false
	}
	held, err := turnHeld(filepath.Join(l.directory, name))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return false
	case err != nil || held:
		return true
	case now.Sub(taken) < turnTakingGrace:
		return true
	}
	_, _ = l.root.RemoveFile(turnDirectory + "/" + name)
	return false
}
