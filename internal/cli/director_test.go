package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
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

func TestDirectorWaitingListsEachFactorysDecisionsAndOffersNoWayToTakeOne(t *testing.T) {
	home := t.TempDir()
	withDirectorReader(t, func(_ context.Context, _ string, args []string, _ string, _ time.Duration) ([]byte, error) {
		if args[0] == "project" {
			return []byte(`{"home":` + strconvQuote(home) + `,"projects":[{"id":"calc","configuration":"/repos/calc/config.yaml"}]}`), nil
		}
		return []byte(`{"standing":{"services":{"supervisor_running":true},"needs_human":[{"kind":"amendment","id":"am-1","mover":"operator","ownership":{"owner":"operator","reason":"fundamental-intent","remedy":"decide it","capability":"yoyo amendment approve|decline am-1"},"what":"a change to v1-goals is proposed and undecided (am-1)","owner_reason":"a change to the fundamental goals, which only the operator decides"},{"kind":"reports","mover":"product-manager","ownership":{"owner":"product-manager","remedy":"handle the reports"},"what":"3 reports wait","whose":"the Lead Product Manager's"}]}}`), nil
	})
	stdout, stderr, code := runCLI(t, "director", "waiting")
	if code != 0 {
		t.Fatalf("director waiting = %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "3 reports wait") {
		t.Fatalf("director waiting lists an entry that is not the operator's:\n%s", stdout)
	}
	for _, want := range []string{"calc: 1 decision waiting on you\n", "  1 other entry is not yours; yoyo director waiting --all lists them\n", "  type its commands in /repos/calc\n", "    yours, because: a change to the fundamental goals, which only the operator decides\n", "    command: yoyo amendment approve|decline am-1\n"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("director waiting lacks %q:\n%s", want, stdout)
		}
	}
	stdout, stderr, code = runCLI(t, "director", "waiting", "--json")
	if code != 0 {
		t.Fatalf("director waiting --json = %d, stderr %q", code, stderr)
	}
	var report director.WaitingReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("decode: %v (%q)", err, stdout)
	}
	if len(report.Factories) != 1 || report.Factories[0].Yours != 1 || report.Factories[0].Entries[0].ReasonID != "fundamental-intent" {
		t.Fatalf("director waiting --json = %+v, want calc with its one decision", report)
	}
	if entries := report.Factories[0].Entries; report.Factories[0].Others != 1 || len(entries) != 2 || entries[1].Yours || entries[1].Whose != "the Lead Product Manager's" {
		t.Fatalf("director waiting --json = %+v, want the role's entry carried too, marked as not the operator's", report)
	}
	stdout, stderr, code = runCLI(t, "director", "waiting", "--all")
	if code != 0 {
		t.Fatalf("director waiting --all = %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "  - [reports] 3 reports wait\n    not yours: the Lead Product Manager's\n") {
		t.Fatalf("director waiting --all lacks the role's entry:\n%s", stdout)
	}
	// The director lists decisions; it has no command that takes one.
	for _, verb := range []string{"approve", "decline", "decide", "resolve", "take"} {
		if _, _, code := runCLI(t, "director", verb); code != 2 {
			t.Fatalf("director %s = %d, want it refused as no director command", verb, code)
		}
	}
}

func TestDirectorDocumentsShowsEachFactorysTreeInWordsAndInJSON(t *testing.T) {
	home := t.TempDir()
	withDirectorReader(t, func(_ context.Context, _ string, args []string, _ string, _ time.Duration) ([]byte, error) {
		if args[0] == "project" {
			return []byte(`{"home":` + strconvQuote(home) + `,"projects":[{"id":"calc","configuration":"/repos/calc/config.yaml","binding":{"repository":"/repos/calc"}},{"id":"notes","configuration":"/repos/notes/config.yaml","binding":{"repository":"/repos/notes"}}]}`), nil
		}
		if args[0] != "document" || args[1] != "tree" {
			t.Fatalf("director documents ran %v, want only each factory's document tree", args)
		}
		if args[len(args)-1] == "/repos/notes/config.yaml" {
			return nil, errors.New("it exited with status 1: no overview")
		}
		if args[2] == "--json" {
			return []byte(`{"tree":[{"id":"overview"}],"report":{}}`), nil
		}
		return []byte("overview (overview): level 0, 1.0 KB of 16.0 KB, current\n"), nil
	})
	stdout, stderr, code := runCLI(t, "director", "documents")
	if code != 0 {
		t.Fatalf("director documents = %d, stderr %q", code, stderr)
	}
	for _, want := range []string{"\ncalc:\n", "\noverview (overview): level 0, 1.0 KB of 16.0 KB, current\n", "\nnotes: its document tree could not be read\n", "  error: its document tree command failed: it exited with status 1: no overview\n"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("director documents lacks %q:\n%s", want, stdout)
		}
	}
	stdout, stderr, code = runCLI(t, "director", "documents", "--json")
	if code != 0 {
		t.Fatalf("director documents --json = %d, stderr %q", code, stderr)
	}
	var report director.DocumentsReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("decode: %v (%q)", err, stdout)
	}
	if len(report.Factories) != 2 || string(report.Factories[0].Tree) != `{"tree":[{"id":"overview"}],"report":{}}` || report.Factories[1].Unread == "" {
		t.Fatalf("director documents --json = %+v, want calc's whole tree and notes's reason", report)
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
	previousTeller, previousWait, previousLeaseWait := directorTeller, directorStartWait, directorLeaseWait
	// Long enough to outlast a check holding the lease for a moment, short
	// enough that a refused second watch is refused quickly.
	directorLeaseWait = time.Second
	// No desktop notification and no webhook: nothing is told anywhere.
	directorTeller = func() director.Teller { return director.Teller{} }
	directorStartWait = 50 * time.Millisecond
	directorAgent = func() *launchd.Agent { return nil }
	previousDashboardAgent := oneDashboardAgent
	oneDashboardAgent = func() *launchd.Agent { return nil }
	t.Cleanup(func() { oneDashboardAgent = previousDashboardAgent })
	directorLauncher = launches
	directorInterval = 5 * time.Millisecond
	previousEvery, previousAgain := directorReadEvery, directorReadAgain
	directorReadEvery, directorReadAgain = 5*time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() { directorReadEvery, directorReadAgain = previousEvery, previousAgain })
	directorRunning = func() (*redeploy.Binary, error) { return nil, redeploy.ErrUnsupported }
	t.Cleanup(func() {
		directorAgent, directorLauncher, directorInterval, directorRunning = previousAgent, previousLauncher, previousInterval, previousRunning
		directorTeller, directorStartWait, directorLeaseWait = previousTeller, previousWait, previousLeaseWait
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
	if !strings.Contains(stdout, "The director's watch is running as "+pid+", started ") {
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
	if pid, _, err := directorWatchHolder(home); err != nil || pid != 0 {
		t.Fatalf("after the watch stopped its lease is held by %d (%v)", pid, err)
	}
}

// A check that the watch is running takes its lease for an instant. A watch
// starting at that instant waits it out and runs, rather than taking the check
// for a second watch and exiting, which would leave it down: its launch agent
// restarts it only after a failed exit.
func TestAWatchStartingWhileACheckHoldsItsLeaseStillRuns(t *testing.T) {
	home := t.TempDir()
	withDirectorWatchFakes(t)
	check, held, err := runstate.TryLeasePath(filepath.Join(home, director.DirectoryName, director.LeaseFile), "a quick check")
	if err != nil || !held {
		t.Fatalf("take the watch's lease as a check would: %v, %v", held, err)
	}
	// The check lets the lease go only once the watch has been refused at
	// least once, and the watch waits up to a minute, so the result never
	// depends on how fast the machine is.
	directorLeaseWait = time.Minute
	released := make(chan struct{})
	var release sync.Once
	directorLeaseRefused = func() {
		release.Do(func() {
			check.Release()
			close(released)
		})
	}
	t.Cleanup(func() { directorLeaseRefused = nil })
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	listing := listingOnly(home)
	read := make(chan struct{})
	var once sync.Once
	reader := director.Reader{Self: "/bin/yoyo", Run: func(ctx context.Context, name string, args []string, dir string, limit time.Duration) ([]byte, error) {
		if args[0] == "status" {
			once.Do(func() { close(read); cancel() })
		}
		return listing(ctx, name, args, dir, limit)
	}}
	var stdout, stderr strings.Builder
	code := runDirectorWatch(ctx, reader, home, &stdout, &stderr)
	select {
	case <-released:
	default:
		t.Fatal("the watch was never refused while the check held its lease, so this test proved nothing")
	}
	if code != 0 || strings.Contains(stdout.String(), "refused") {
		t.Fatalf("the watch exited %d: %q, %q; want it to wait out the check and run", code, stdout.String(), stderr.String())
	}
	select {
	case <-read:
	default:
		t.Fatalf("the watch never read a factory: %q", stderr.String())
	}
}

func TestADirectorCommandSaysWhichFactoriesAreStillBeingRead(t *testing.T) {
	var stderr strings.Builder
	still := stillBeingRead(&stderr, "status", director.ReadLimit)
	still([]director.Slow{{ID: "calc", Since: time.Now().Add(-90 * time.Second)}})
	said := stderr.String()
	for _, want := range []string{"Still being read: calc (for 1m30s).", "may take 5m0s before it is shown as not readable", "the others are read meanwhile"} {
		if !strings.Contains(said, want) {
			t.Fatalf("said %q, want %q in it", said, want)
		}
	}
}

// `yoyo director chat` puts the operator's message to the AI director, prints
// what it said, and what the turn spent is then shown by `yoyo director
// status`, per turn and in total.
func TestDirectorChatTakesATurnAndStatusShowsWhatItSpent(t *testing.T) {
	home := t.TempDir()
	withDirectorReader(t, func(_ context.Context, _ string, args []string, _ string, _ time.Duration) ([]byte, error) {
		if args[0] == "project" {
			return []byte(`{"home":` + strconvQuote(home) + `,"projects":[]}`), nil
		}
		return nil, errors.New("no factory is read in this test")
	})
	previous := newDirectorSpeak
	var asked []director.Call
	newDirectorSpeak = func(string) director.Speak {
		return func(_ context.Context, call director.Call) (director.Spoken, error) {
			asked = append(asked, call)
			return director.Spoken{Text: "No change that spans products is open.", CostUSD: 1.5, CostKnown: true}, nil
		}
	}
	t.Cleanup(func() { newDirectorSpeak = previous })
	stdout, stderr, code := runCLI(t, "director", "chat", "--message", "What is open?")
	if code != 0 {
		t.Fatalf("director chat = %d, stderr %q", code, stderr)
	}
	if len(asked) != 1 || asked[0].Model != director.DefaultModel || !strings.Contains(asked[0].Prompt, "The operator says now: What is open?") {
		t.Fatalf("asked %+v; want one call on the default model carrying the message", asked)
	}
	if !strings.Contains(stdout, "No change that spans products is open.\n") || !strings.Contains(stdout, "1 provider call on claude-opus-5-5, costing $1.50") {
		t.Fatalf("director chat printed %q", stdout)
	}
	stdout, stderr, code = runCLI(t, "director", "status")
	if code != 0 || !strings.Contains(stdout, "The AI director has taken 1 turn, costing $1.50 in all") || !strings.Contains(stdout, "woken by message, claude-opus-5-5: 1 provider call, $1.50") {
		t.Fatalf("director status = %d, %q, stderr %q", code, stdout, stderr)
	}
}

// `yoyo director chat` under the operator's pause makes no provider call and
// says why, and records the refused turn.
func TestDirectorChatMakesNoCallWhileTheOperatorsPauseStands(t *testing.T) {
	home := t.TempDir()
	withDirectorReader(t, func(_ context.Context, _ string, args []string, _ string, _ time.Duration) ([]byte, error) {
		if args[0] == "project" {
			return []byte(`{"home":` + strconvQuote(home) + `,"projects":[]}`), nil
		}
		return nil, errors.New("no factory is read in this test")
	})
	store, err := runstate.NewOperatorHoldStore(home)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Hold(time.Now()); err != nil {
		t.Fatal(err)
	}
	previous := newDirectorSpeak
	calls := 0
	newDirectorSpeak = func(string) director.Speak {
		return func(context.Context, director.Call) (director.Spoken, error) {
			calls++
			return director.Spoken{}, nil
		}
	}
	t.Cleanup(func() { newDirectorSpeak = previous })
	_, stderr, code := runCLI(t, "director", "chat", "--message", "What is open?")
	if code == 0 || calls != 0 || !strings.Contains(stderr, "yoyo resume") {
		t.Fatalf("director chat = %d with %d calls, stderr %q; want it refused, naming yoyo resume", code, calls, stderr)
	}
	spent, err := director.LoadSpend(home)
	if err != nil || spent.TotalTurns != 1 || !strings.Contains(spent.Turns[0].Problem, "paused") {
		t.Fatalf("spend = %+v, %v; want the refused turn recorded", spent, err)
	}
}
