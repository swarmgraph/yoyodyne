package runstate

import (
	"context"
	"errors"
	"os"
	"time"
)

// StateLockWait bounds the wait for the lock on a small record of this
// product's state. What it waits on is a few small writes, but each is flushed
// to disk, and while many test packages or runs write at once one such write
// has been measured holding a lock for nearly five seconds. A holder that dies
// lets go of the lock with it, so the wait is long only behind a holder that is
// alive and still writing.
//
// It bounds only a wait whose running out costs nothing: the caller is asked
// again at its next poll and loses nothing meanwhile, and waiting longer would
// hold up a poll loop or a start that everything else waits behind. A wait whose
// running out would lose a write, or make the harness do again something it has
// already done, takes lockWithoutLimit instead.
const StateLockWait = 30 * time.Second

// lockWithoutLimit takes an exclusive lock on a small record, waiting for
// whoever holds it until ctx ends and for no time limit of its own. A busy
// machine then delays the write rather than failing it. What holds such a lock
// writes one small record and lets go, and a holder that dies lets go with it,
// because the kernel drops a dead process's locks, so the wait ends once the
// machine gets round to it. A caller with a context of its own passes it, so
// that stopping the caller still ends the wait.
func lockWithoutLimit(ctx context.Context, file *os.File) error {
	if ctx == nil {
		ctx = context.Background()
	}
	return lockStateFile(ctx, file)
}

// LockFile takes an exclusive lock on an open file, waiting for whoever holds it
// until the context ends, for a record of this product's state kept outside this
// package. The function returned drops the lock and closes the file. A lock that
// could not be taken leaves the file closed.
func LockFile(ctx context.Context, file *os.File) (func() error, error) {
	if err := lockStateFile(ctx, file); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return func() error { return releaseStateFile(file) }, nil
}
