//go:build !(darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd)

package runstate

import (
	"errors"
	"time"
)

// OwnCPUTime is not read on this platform, so no part records its processor
// time here.
func OwnCPUTime() (time.Duration, error) {
	return 0, errors.New("this platform does not say how much processor time a process has used")
}
