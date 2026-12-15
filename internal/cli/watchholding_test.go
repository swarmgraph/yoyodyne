package cli

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The stall check in `yoyo reconcile`, the one a watching session takes of
// itself, and the availability a missed recurring pass is diagnosed against
// each ask who holds the product's watch, as `yoyo status` does, so a session
// that died without recording its stop is not named as one still watching
// (readmodel.SessionsAsTheyStand).

const (
	// deadSession is the session stalledProject records, here also winding
	// down for a move onto a new build long past its limit.
	deadSession = "watch-0123456789abcdef0123456789abcdef"
	liveSession = "watch-fedcba9876543210fedcba9876543210"
)

// watchHoldingCase is one shape of the watch log and its lock.
type watchHoldingCase struct {
	name string
	// live records a second session, whose only line is older than the dead
	// session's: a session watching with nothing new to say writes nothing.
	live bool
	// holder is the session holding the watch, or empty for none.
	holder string
	// want is said, and refused is not.
	want, refused []string
}

var watchHoldingCases = []watchHoldingCase{
	{name: "a stale session beside a live one", live: true, holder: liveSession,
		want:    []string{"the session choosing work last recorded watching at", "said nothing since"},
		refused: []string{"winding down", "never recorded stopping"}},
	{name: "a stale session alone",
		want:    []string{"no watch session is running; the last one, " + deadSession, "never recorded stopping"},
		refused: []string{"winding down", "said nothing since"}},
	{name: "a session really past its limit", live: true, holder: deadSession,
		want: []string{"is still winding down"}},
}

// staleWatchProject is stalledProject with the dead session winding down past
// its limit, and the case's live session and holder.
func staleWatchProject(t *testing.T, test watchHoldingCase) string {
	t.Helper()
	configPath := stalledProject(t, 2)
	watch, err := runstate.NewWatchStore(os.Getenv("YOYODYNE_STATE_HOME"), "yoyodyne")
	if err != nil {
		t.Fatalf("NewWatchStore() error = %v", err)
	}
	since := time.Now().UTC().Add(-90 * time.Minute)
	transitions := []runstate.WatchTransition{{SessionID: deadSession, State: runstate.WatchWatching, At: since,
		Reason:   "a build was deployed over the one this session was started from",
		Draining: &runstate.WatchDrain{Since: since, BoundSeconds: 900, Until: since.Add(15 * time.Minute)}}}
	if test.live {
		transitions = append(transitions, runstate.WatchTransition{SessionID: liveSession, State: runstate.WatchWatching,
			At: time.Now().UTC().Add(-3 * time.Hour), Reason: "watching the backlog until stopped"})
	}
	for _, transition := range transitions {
		transition.SchemaVersion, transition.ProductID = runstate.WatchSchemaVersion, "yoyodyne"
		if err := watch.Record(transition); err != nil {
			t.Fatalf("Record() error = %v", err)
		}
	}
	if test.holder != "" {
		lease, held, err := watch.Lease(test.holder)
		if err != nil || !held {
			t.Fatalf("Lease() = %t, %v, want the watch taken", held, err)
		}
		t.Cleanup(func() { lease.Release() })
	}
	return configPath
}

func checkSaid(t *testing.T, test watchHoldingCase, said string) {
	t.Helper()
	if !strings.Contains(said, "nothing has started on this product") {
		t.Fatalf("%s: no stall said:\n%s", test.name, said)
	}
	for _, want := range test.want {
		if !strings.Contains(said, want) {
			t.Fatalf("%s: %q not said:\n%s", test.name, want, said)
		}
	}
	for _, refused := range test.refused {
		if strings.Contains(said, refused) {
			t.Fatalf("%s: %q said:\n%s", test.name, refused, said)
		}
	}
}

func TestTheReconcileStallCheckReadsTheWatchAsItStands(t *testing.T) {
	for _, test := range watchHoldingCases {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
			configPath := staleWatchProject(t, test)
			stdout, stderr, code := runCLI(t, "reconcile", "--config", configPath)
			if code != 0 {
				t.Fatalf("reconcile code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
			}
			checkSaid(t, test, stdout)
		})
	}
}

func TestTheSchedulersStallCheckReadsTheWatchAsItStands(t *testing.T) {
	for _, test := range watchHoldingCases {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
			configPath := staleWatchProject(t, test)
			said := &bytes.Buffer{}
			check, err := openStallWatch(configPath, readmodel.DefaultStallThreshold, said)
			if err != nil {
				t.Fatalf("openStallWatch() error = %v", err)
			}
			check(context.Background(), time.Time{})
			checkSaid(t, test, said.String())
		})
	}
}

// The availability a missed recurring pass is diagnosed against does not
// count the unfinished passes of a session whose process is gone as passes
// that may have held the missed one; those of the session holding the watch
// still are.
func TestTheMissedPassDiagnosisReadsTheWatchAsItStands(t *testing.T) {
	for _, test := range []struct {
		name   string
		live   bool
		holder string
		named  bool
	}{
		{"a stale session beside a live one", true, liveSession, false},
		{"a stale session alone", false, "", false},
		{"a session really holding the watch", true, deadSession, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
			configPath := stalledProject(t, 0)
			parts, err := buildComponents(configPath)
			if err != nil {
				t.Fatalf("buildComponents() error = %v", err)
			}
			now := time.Now().UTC()
			started := now.Add(-time.Hour)
			if test.live {
				if err := parts.watch.Record(runstate.WatchTransition{SchemaVersion: runstate.WatchSchemaVersion, ProductID: "yoyodyne",
					SessionID: liveSession, State: runstate.WatchWatching, At: now.Add(-3 * time.Hour), Reason: "watching the backlog until stopped"}); err != nil {
					t.Fatalf("Record() error = %v", err)
				}
			}
			// Enough unfinished passes of the dead session to fill every place a
			// session runs passes in.
			for _, task := range []string{"one-pass", "two-pass", "three-pass", "four-pass"} {
				if err := parts.watch.Record(runstate.WatchTransition{SchemaVersion: runstate.WatchSchemaVersion, ProductID: "yoyodyne",
					SessionID: deadSession, State: runstate.WatchWatching, At: started, Reason: "taking the recurring pass of " + task,
					RecurringPass: &runstate.WatchPass{Task: task, At: started}}); err != nil {
					t.Fatalf("Record() error = %v", err)
				}
			}
			if test.holder != "" {
				lease, held, err := parts.watch.Lease(test.holder)
				if err != nil || !held {
					t.Fatalf("Lease() = %t, %v, want the watch taken", held, err)
				}
				t.Cleanup(func() { lease.Release() })
			}
			cause := machineAvailability(parts)(started.Add(10*time.Minute), now, "owed-pass")
			if named := strings.Contains(cause.Problem, "ending is unrecorded"); named != test.named {
				t.Fatalf("cause = %+v, want the dead session's passes named as perhaps holding the pass: %t", cause, test.named)
			}
		})
	}
}
