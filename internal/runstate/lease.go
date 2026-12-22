package runstate

// The lease, taken on something that is not a run.
//
// Runs, promotions, and the account rotation each take their lease through the
// store that owns them, because what may hold one is decided there. Other
// harness state has the same need and no such store: the Slack sink owns one
// thread map per product, and
// two sinks against it would open two threads per work item and post everything
// twice. That is the same problem an unheld run is, so it is solved the same
// way rather than with a second mechanism — an advisory file lock the operating
// system drops when its holder exits, so a killed process leaves nothing for
// anybody to clear.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// TryLeasePath takes the exclusive lease on one path without waiting, reporting
// whether it got it. A lease that is already held belongs to a live process, so
// the caller is told so rather than queued behind it: what these leases guard is
// ownership of something singular, and waiting for it would mean two owners
// taking turns rather than one owner.
//
// The label names what is owned, so a failure to take or release the lease says
// which. The file outlives the lease for the reason a run's does: removing it
// while another process holds it would let a third take a lock on a file nobody
// else can see.
func TryLeasePath(path, label string) (*Lease, bool, error) {
	if !filepath.IsAbs(path) {
		return nil, false, errors.New("a lease path must be absolute")
	}
	if strings.TrimSpace(label) == "" {
		return nil, false, errors.New("a lease label is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, false, fmt.Errorf("create the %s lease directory: %w", label, err)
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, false, fmt.Errorf("open the %s lease: %w", label, err)
	}
	held, err := tryLockStateFile(file)
	if err != nil {
		file.Close()
		return nil, false, fmt.Errorf("lock the %s lease: %w", label, err)
	}
	if !held {
		file.Close()
		return nil, false, nil
	}
	return &Lease{label: label, file: file}, true, nil
}

// TryLeasePathNamingHolder takes the lease as TryLeasePath does, and writes this
// process's id and the time it took the lease into the lease file once it holds
// it, so a second process refused the lease can say which process holds it and
// since when (LeaseHolderPID). The lease
// file is a lock file, the one kind of file that is written in place: it is
// rewritten only while its lock is held, by the one process holding it.
func TryLeasePathNamingHolder(path, label string) (*Lease, bool, error) {
	lease, held, err := TryLeasePath(path, label)
	if err != nil || !held {
		return lease, held, err
	}
	stamp := []byte(strconv.Itoa(os.Getpid()) + " " + time.Now().UTC().Format(time.RFC3339) + "\n")
	if err := lease.file.Truncate(0); err == nil {
		_, err = lease.file.WriteAt(stamp, 0)
		if err == nil {
			return lease, true, nil
		}
	}
	if err := lease.Release(); err != nil {
		return nil, false, err
	}
	return nil, false, fmt.Errorf("write this process's id into the %s lease", label)
}

// LeaseHolderPID is the process id a lease taken by TryLeasePathNamingHolder
// names, and when that process took it, and zero where the file names none. It
// says who wrote the file last; whether that process still holds the lease is
// TryLeasePath's answer.
func LeaseHolderPID(path string) (int, time.Time, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, time.Time{}, nil
	}
	if err != nil {
		return 0, time.Time{}, err
	}
	fields := strings.Fields(string(content))
	if len(fields) == 0 {
		return 0, time.Time{}, nil
	}
	pid, err := strconv.Atoi(fields[0])
	if err != nil {
		return 0, time.Time{}, nil
	}
	var started time.Time
	if len(fields) > 1 {
		started, _ = time.Parse(time.RFC3339, fields[1])
	}
	return pid, started, nil
}
