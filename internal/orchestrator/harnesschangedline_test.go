package orchestrator

import (
	"errors"
	"fmt"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A provider invocation that failed on a stream line the harness's own masking
// had changed stopped because of the harness, so the run's stop is recorded as
// the harness's, wrapped however the backend and the reviewer wrapped it; any
// other failure of the invocation stays the provider's.
func TestAStopOnALineTheHarnessChangedIsTheHarnesss(t *testing.T) {
	t.Parallel()

	decode := errors.New("decode stream event: invalid character 'x'")
	changed := fmt.Errorf("reviewer backend failed: %w", fmt.Errorf("parse Claude Code stream: %w",
		errors.Join(backend.HarnessChangedLineError{Line: 7, Err: decode})))
	for _, test := range []struct {
		name string
		err  error
		want runstate.StopClass
	}{
		{name: "a line the harness changed", err: changed, want: runstate.StopHarness},
		{name: "a line the provider wrote", err: fmt.Errorf("parse Claude Code stream: %w", decode), want: runstate.StopProvider},
	} {
		class := providerFailureStop(test.err)
		if class != test.want {
			t.Errorf("%s: providerFailureStop() = %q, want %q", test.name, class, test.want)
		}
		run := &activeRun{}
		if got := run.classifyStop(stoppedBy(class, fmt.Errorf("developer backend failed: %w", test.err)), runstate.StatusFailed); got != test.want {
			t.Errorf("%s: classifyStop() = %q, want %q", test.name, got, test.want)
		}
	}
}
