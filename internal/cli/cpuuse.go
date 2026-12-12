package cli

// A long-running part of the product reading its own processor time.
//
// The scheduler, the dashboard and the Slack connection each take a reading
// once a minute for as long as they run, so `yoyo status` can say each one's
// share of one core over the last ten minutes (runstate/cpuuse.go,
// readmodel/cpuuse.go). One reading is a system call and a file of a few
// hundred bytes written once a minute, which is a negligible part of a core.

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// recordCPUUse starts this process's readings of its own processor time,
// which end with ctx or with the process. It never stops the part: a part that
// cannot record says so once and runs as every part did before this existed.
func recordCPUUse(ctx context.Context, resolved config.Resolved, service string, stderr io.Writer) {
	stateRoot, err := productStateRoot(resolved)
	if err == nil {
		var store *runstate.CPUUseStore
		if store, err = runstate.NewCPUUseStore(stateRoot, resolved.Config.Product.ID); err == nil {
			recorder := &runstate.CPURecorder{Store: store, Service: service, PID: os.Getpid()}
			go recorder.Run(ctx, func(err error) {
				fmt.Fprintf(stderr, "the %s could not record its processor time, so `yoyo status` will not say how much of a core it uses: %v\n", service, err)
			})
			return
		}
	}
	fmt.Fprintf(stderr, "the %s could not record its processor time, so `yoyo status` will not say how much of a core it uses: %v\n", service, err)
}
