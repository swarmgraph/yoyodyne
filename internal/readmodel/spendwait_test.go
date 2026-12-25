package readmodel

import (
	"strings"
	"testing"
	"time"
)

// A run waiting for the shared remote to take its review round is said on the
// waiting line rather than the running one, in plain words, with since when and
// how many tries.
func TestARunWaitingForTheSharedRemoteSaysSo(t *testing.T) {
	t.Parallel()
	remote := "the shared remote has not taken this run's review round: waiting since 2026-11-19 10:00:00 PST, 4 tries so far, asking again every minute"
	standing := Standing{Running: []RunningRun{{
		RunID: "run-a", WorkItemID: "yoyodyne-ifd.1", Elapsed: time.Hour,
		WaitingForRemote: remote, RemoteWaited: 4 * time.Minute, RemoteTries: 4,
		Waiting: "waiting on the shared remote: " + remote,
	}}}
	if strings.Contains(standing.renderRunning(), "yoyodyne-ifd.1") {
		t.Errorf("the run waiting for the remote is on the running line:\n%s", standing.renderRunning())
	}
	rendered := standing.renderPaused()
	for _, want := range []string{"Waiting, not being worked on (1 run):\n", "  yoyodyne-ifd.1 — waiting on the shared remote", "4 tries so far", "waiting since 2026-11-19 10:00:00 PST"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("the waiting line reads:\n%s\nwant it to say %q", rendered, want)
		}
	}
	plain := Standing{Running: []RunningRun{{RunID: "run-b", WorkItemID: "yoyodyne-ifd.2"}}}
	if strings.Contains(plain.Render(), "shared remote") || plain.renderPaused() != "" {
		t.Errorf("a run that waits on nothing is said to wait")
	}
}
