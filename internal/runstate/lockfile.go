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
const StateLockWait = 30 * time.Second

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
