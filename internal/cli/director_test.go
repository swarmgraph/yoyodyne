package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/launchd"
	"github.com/mason-bryant/yoyodyne/internal/redeploy"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/slack"
)

// withDirectorReader puts a reader with the given runner in place of the real
// one for the length of a test.
func withDirectorReader(t *testing.T, run director.Run) {
	t.Helper()
	previous := newDirectorReader
	newDirectorReader = func() (director.Reader, error) {
		return director.Reader{Self: "/bin/yoyo", Run: run}, nil
	}
	t.Cleanup(func() { newDirectorReader = previous })
}

func TestDirectorStatusShowsEachFactoryInWordsAndInJSON(t *testing.T) {
	home := t.TempDir()
	withDirectorReader(t, func(_ context.Context, name string, args []string, _ string, _ time.Duration) ([]byte, error) {
		if args[0] == "project" {
			return []byte(`{"home":` + strconvQuote(home) + `,"projects":[{"id":"calc","configuration":"/repos/calc/config.yaml"}]}`), nil
		}
		return []byte(`{"standing":{"services":{"supervisor_running":false}},"standing_brief":"Running: nothing\nWorking: nothing\nNot startable: nothing\nNeeds a human: nothing\n"}`), nil
	})
	stdout, stderr, code := runCLI(t, "director", "status")
	if code != 0 {
		t.Fatalf("director status = %d, stderr %q", code, stderr)
	}
	for _, want := range []string{director.WatchNotRunning, "calc: Stopped\n", "  because no supervisor is running for it\n", "  Needs a human: nothing\n"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("director status lacks %q:\n%s", want, stdout)
		}
	}
	stdout, stderr, code = runCLI(t, "director", "status", "--json")
	if code != 0 {
		t.Fatalf("director status --json = %d, stderr %q", code, stderr)
	}
	var report director.Report
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("decode: %v (%q)", err, stdout)
	}
	if len(report.Factories) != 1 || report.Factories[0].State != director.Stopped || !strings.Contains(string(report.Factories[0].Status), `"supervisor_running":false`) {
		t.Fatalf("director status --json = %+v, want calc Stopped with its whole status", report)
	}
}

func TestDirectorStatusFailsWhereTheProjectsCannotBeListed(t *testing.T) {
	withDirectorReader(t, func(context.Context, string, []string, string, time.Duration) ([]byte, error) {
		return []byte(`{"error":"the machine home could not be resolved"}`), nil
	})
	_, stderr, code := runCLI(t, "director", "status")
	if code != 1 || !strings.Contains(stderr, "the machine home could not be resolved") {
		t.Fatalf("director status = %d, %q; want the listing's failure", code, stderr)
	}
}

// withDirectorWatchFakes keeps a test away from this machine's launchd and
// from starting real processes, and makes the watch read every few
// milliseconds.
func withDirectorWatchFakes(t *testing.T) *recordedLaunches {
	t.Helper()
	launches := &recordedLaunches{}
	previousAgent, previousLauncher, previousInterval, previousRunning := directorAgent, directorLauncher, directorInterval, directorRunning
	previousTeller, previousWait := directorTeller, directorStartWait
	// No desktop notification and no webhook: nothing is told anywhere.
	directorTeller = func() director.Teller { return director.Teller{} }
	directorStartWait = 50 * time.Millisecond
	directorAgent = func() *launchd.Agent { return nil }
	directorLauncher = launches
	directorInterval = 5 * time.Millisecond
	directorRunning = func() (*redeploy.Binary, error) { return nil, redeploy.ErrUnsupported }
	t.Cleanup(func() {
		directorAgent, directorLauncher, directorInterval, directorRunning = previousAgent, previousLauncher, previousInterval, previousRunning
		directorTeller, directorStartWait = previousTeller, previousWait
	})
	return launches
}

type recordedLaunches struct{ launched []slack.Launch }

func (r *recordedLaunches) Launch(spec slack.Launch) (int, error) {
	r.launched = append(r.launched, spec)
	return 4242, nil
}

func listingOnly(home string) director.Run {
	return func(_ context.Context, _ string, args []string, _ string, _ time.Duration) ([]byte, error) {
		if args[0] == "project" {
			return []byte(`{"home":` + strconvQuote(home) + `,"projects":[{"id":"calc","configuration":"/repos/calc/config.yaml"}]}`), nil
		}
		return []byte(`{"standing":{"services":{"supervisor_running":false}}}`), nil
	}
}

func TestASecondDirectorWatchIsRefusedNamingTheProcessHoldingIt(t *testing.T) {
	home := t.TempDir()
	launches := withDirectorWatchFakes(t)
	withDirectorReader(t, listingOnly(home))
	lease, held, err := runstate.TryLeasePathNamingHolder(filepath.Join(home, director.DirectoryName, director.LeaseFile), "test watch")
	if err != nil || !held {
		t.Fatalf("take the watch's lease: %v, %v", held, err)
	}
	defer lease.Release()
	pid := "pid " + strconv.Itoa(os.Getpid())
	for _, args := range [][]string{{"director", "start"}, {"director", "start", "--foreground"}} {
		stdout, stderr, code := runCLI(t, args...)
		if code != 0 || !strings.Contains(stdout, "director start refused") || !strings.Contains(stdout, pid) {
			t.Fatalf("%v = %d, %q, %q; want a refusal naming %s", args, code, stdout, stderr, pid)
		}
	}
	if len(launches.launched) != 0 {
		t.Fatalf("a refused start launched %+v", launches.launched)
	}
	stdout, _, _ := runCLI(t, "director", "status")
	if !strings.Contains(stdout, "The director's watch is running as "+pid) {
		t.Fatalf("director status does not say the watch is running:\n%s", stdout)
	}
}

func TestDirectorStartLaunchesTheWatchDetachedWhereThereIsNoLaunchAgent(t *testing.T) {
	home := t.TempDir()
	launches := withDirectorWatchFakes(t)
	withDirectorReader(t, listingOnly(home))
	stdout, stderr, code := runCLI(t, "director", "start")
	if code != 0 || !strings.Contains(stdout, "started the director's watch") {
		t.Fatalf("director start = %d, %q, %q", code, stdout, stderr)
	}
	if len(launches.launched) != 1 || strings.Join(launches.launched[0].Args, " ") != "director start --foreground" || launches.launched[0].LogRoot != home {
		t.Fatalf("director start launched %+v", launches.launched)
	}
}

func TestTheDirectorWatchReadsUntilAskedToStopAndLetsItsLeaseGo(t *testing.T) {
	home := t.TempDir()
	withDirectorWatchFakes(t)
	// The watch is asked to stop when its third reading begins, so two
	// readings have been written whatever the machine's speed. The outer
	// deadline is there only so a watch that hangs cannot run forever.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	listing := listingOnly(home)
	var statusReads atomic.Int32
	asked := make(chan struct{})
	reader := director.Reader{Self: "/bin/yoyo", Run: func(ctx context.Context, name string, args []string, dir string, limit time.Duration) ([]byte, error) {
		if args[0] == "status" && statusReads.Add(1) == 3 {
			close(asked)
			cancel()
		}
		return listing(ctx, name, args, dir, limit)
	}}
	var stdout, stderr strings.Builder
	if code := runDirectorWatch(ctx, reader, home, &stdout, &stderr); code != 0 {
		t.Fatalf("the watch exited %d: %s", code, stderr.String())
	}
	select {
	case <-asked:
	default:
		t.Fatalf("the watch stopped before its third reading began: %s", stderr.String())
	}
	alerts, err := director.LoadAlerts(home)
	if err != nil {
		t.Fatal(err)
	}
	if entry := alerts.Factories["calc"]; entry.Seen != director.Stopped || entry.SeenReadings < 2 {
		t.Fatalf("alerts.json holds %+v, want calc read stopped more than once", entry)
	}
	if pid, err := directorWatchHolder(home); err != nil || pid != 0 {
		t.Fatalf("after the watch stopped its lease is held by %d (%v)", pid, err)
	}
}
