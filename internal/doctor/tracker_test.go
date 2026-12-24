package doctor

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
)

// serveTracker gives the world's project a tracker store whose server the
// supervisor runs: a database directory, a record saying the server is running,
// and a port that takes connections. It returns the port.
func serveTracker(t *testing.T, w *world) int {
	t.Helper()
	store := filepath.Join(w.project, ".beads")
	if err := os.MkdirAll(filepath.Join(store, beads.EmbeddedDatabase, "calc"), 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	port := listener.Addr().(*net.TCPAddr).Port
	if err := beads.WriteServerRecord(store, beads.ServerRecord{State: beads.ServerRunning, PID: 4242, Port: port, Credentials: "/services/tracker-server-calc/credentials"}); err != nil {
		t.Fatal(err)
	}
	w.holders = holdersAre{{PID: 4242, Command: "dolt sql-server"}}
	return port
}

// A product whose tracker the supervisor serves answers bd only with the
// server's settings in bd's environment: bd 1.3.4 refuses them from the store's
// .env file, so a bare `bd stats` fails there while the scheduler works. Doctor
// asks as the harness's own client does, and calls the product able to run work.
func TestDoctorReachesATrackerTheSupervisorServesAsTheHarnessDoes(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	port := serveTracker(t, w)
	w.runner.reply("stats", failed("server and credential settings are not read from .beads/.env"))
	w.runner.replyInEnv("stats", "BEADS_DOLT_SERVER_PORT="+strconv.Itoa(port), succeeded("open: 3"))

	report := w.diagnose()

	finding, found := findingFor(report, "tracker")
	if !found || finding.Status != StatusOK {
		t.Fatalf("tracker = %#v, want it answering through the server:%s", finding, render(report))
	}
	if !report.Healthy() {
		t.Fatalf("doctor says the product cannot run work:%s", render(report))
	}
	var asked bool
	for _, command := range w.runner.invocations {
		if len(command.Args) == 0 || command.Args[0] != "stats" {
			continue
		}
		asked = true
		for _, want := range []string{"BEADS_DOLT_SERVER_MODE=1", "BEADS_DOLT_SERVER_USER=" + beads.ServerUser, "BEADS_CREDENTIALS_FILE=/services/tracker-server-calc/credentials"} {
			if !contains(command.Env, want) {
				t.Errorf("bd stats was run without %s in its environment", want)
			}
		}
	}
	if !asked {
		t.Fatal("doctor never asked bd stats")
	}
}

// A store that is there and does not answer is never offered `bd init`.
func TestDoctorNeverOffersBdInitWhereATrackerStoreExists(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	serveTracker(t, w)
	w.runner.reply("stats", failed("database is locked"))

	report := w.diagnose()

	finding, found := findingFor(report, "tracker")
	if !found || finding.Status != StatusProblem {
		t.Fatalf("tracker = %#v, want a problem:%s", finding, render(report))
	}
	if strings.Contains(finding.Remedy, "bd init") {
		t.Fatalf("remedy = %q, want anything but bd init over a store that is there", finding.Remedy)
	}
	if !strings.Contains(finding.Detail, "database is locked") || !strings.Contains(finding.Detail, "through its server") {
		t.Errorf("detail = %q, want bd's words and how the store is reached", finding.Detail)
	}
}

// A project with no store is offered `bd init`, as before.
func TestDoctorOffersBdInitWhereThereIsNoTrackerStore(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.runner.reply("stats", failed("no beads database here"))

	finding, found := findingFor(w.diagnose(), "tracker")
	if !found || finding.Status != StatusProblem || !strings.HasPrefix(finding.Remedy, "bd init") {
		t.Fatalf("tracker = %#v, want bd init offered", finding)
	}
}
