//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package runstate

import (
	"syscall"
	"time"
)

// OwnCPUTime is the processor time this process has used since it started,
// user and system time together. It counts every thread of the process and
// none of its children, so a check or a provider the part starts is not
// charged to it.
func OwnCPUTime() (time.Duration, error) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0, err
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano()), nil
}
