package director

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var pacific = time.FixedZone("PST", -8*60*60)

var start = time.Date(2026, 12, 21, 14, 0, 0, 0, time.UTC)

func reading(at time.Time, states map[string]State) []Factory {
	var factories []Factory
	for _, id := range []string{"api", "calc", "web"} {
		state, ok := states[id]
		if !ok {
			continue
		}
		factory := Factory{ID: id, State: state, ReadAt: at}
		if state == Paused {
			factory.Why = WhyProviderAway
		}
		factories = append(factories, factory)
	}
	return factories
}

func lines(messages []Message) []string {
	var out []string
	for _, message := range messages {
		out = append(out, message.Line)
	}
	return out
}

func TestAFactoryIsToldAfterTwoReadingsInARowAndOnceMoreWhenItRecovers(t *testing.T) {
	alerts := Alerts{}
	step := func(minute int, state State) []string {
		var messages []Message
		alerts, messages = alerts.Plan(reading(start.Add(time.Duration(minute)*time.Minute), map[string]State{"calc": state}), start.Add(time.Duration(minute)*time.Minute), pacific)
		return lines(messages)
	}
	if got := step(0, Working); len(got) != 0 {
		t.Fatalf("a first healthy reading told %q", got)
	}
	// One reading stopped, as a move onto a new build is, then back: nothing.
	if got := step(1, Stopped); len(got) != 0 {
		t.Fatalf("one stopped reading told %q", got)
	}
	if got := step(2, Working); len(got) != 0 {
		t.Fatalf("coming back from one stopped reading told %q", got)
	}
	if got := step(3, Stopped); len(got) != 0 {
		t.Fatalf("one stopped reading told %q", got)
	}
	got := step(4, Stopped)
	want := "calc is Stopped since 2026-12-21 06:03 PST. More: yoyo director status"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("two stopped readings told %q, want exactly %q", got, want)
	}
	if got := step(5, Stopped); len(got) != 0 {
		t.Fatalf("a third stopped reading told again: %q", got)
	}
	got = step(6, Idle)
	want = "calc is Idle again since 2026-12-21 06:06 PST, after being Stopped. More: yoyo director status"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("recovery told %q, want exactly %q", got, want)
	}
	if got := step(7, Working); len(got) != 0 {
		t.Fatalf("moving from Idle to Working told %q", got)
	}
	// Moving from one state worth telling into another is told as the new one.
	step(8, Stopped)
	step(9, Stopped)
	step(10, NotReadable)
	if got := step(11, NotReadable); len(got) != 1 || !strings.HasPrefix(got[0], "calc is Not readable since") {
		t.Fatalf("a factory going from Stopped to Not readable told %q", got)
	}
}

func TestAReminderIsRepeatedEveryFourHoursAtMost(t *testing.T) {
	alerts := Alerts{}
	at := func(after time.Duration) []string {
		var messages []Message
		now := start.Add(after)
		alerts, messages = alerts.Plan(reading(now, map[string]State{"calc": Stuck}), now, pacific)
		return lines(messages)
	}
	at(0)
	if got := at(time.Minute); len(got) != 1 {
		t.Fatalf("two stuck readings told %q", got)
	}
	if got := at(4*time.Hour - time.Second); len(got) != 0 {
		t.Fatalf("a reading under four hours after told %q", got)
	}
	got := at(4*time.Hour + time.Minute)
	want := "calc is still Stuck since 2026-12-21 06:00 PST. More: yoyo director status"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("four hours on told %q, want exactly %q", got, want)
	}
	if got := at(5 * time.Hour); len(got) != 0 {
		t.Fatalf("an hour after the reminder told %q", got)
	}
	if got := at(8*time.Hour + time.Minute); len(got) != 1 || !strings.Contains(got[0], "still Stuck") {
		t.Fatalf("eight hours on told %q, want a second reminder", got)
	}
}

func TestALapsedLoginIsOneMessageNamingEveryFactory(t *testing.T) {
	alerts := Alerts{}
	// api pauses a minute before the others, so its second reading is the
	// first reading of calc and web: they are still named in the same message.
	alerts, _ = alerts.Plan(reading(start, map[string]State{"api": Paused, "calc": Working, "web": Idle}), start, pacific)
	now := start.Add(time.Minute)
	alerts, messages := alerts.Plan(reading(now, map[string]State{"api": Paused, "calc": Paused, "web": Paused}), now, pacific)
	want := "api, calc, web are Paused since 2026-12-21 06:00 PST: the provider is not logged in or cannot be reached. More: yoyo director status"
	if got := lines(messages); len(got) != 1 || got[0] != want {
		t.Fatalf("a lapsed login told %q, want exactly %q", got, want)
	}
	if ids := messages[0].Factories; len(ids) != 3 {
		t.Fatalf("the message tells about %v, want all three", ids)
	}
	now = now.Add(time.Minute)
	if _, messages := alerts.Plan(reading(now, map[string]State{"api": Paused, "calc": Paused, "web": Paused}), now, pacific); len(messages) != 0 {
		t.Fatalf("the next reading told again: %q", lines(messages))
	}
	now = now.Add(4 * time.Hour)
	if _, messages := alerts.Plan(reading(now, map[string]State{"api": Paused, "calc": Paused, "web": Paused}), now, pacific); len(messages) != 1 || !strings.HasPrefix(messages[0].Line, "api, calc, web are still Paused") {
		t.Fatalf("the reminder told %q, want one message naming all three", lines(messages))
	}
}

// fakeFactories answers `yoyo project list` and each factory's status from a
// table a test can change between readings.
type fakeFactories struct {
	mu     sync.Mutex
	home   string
	states map[string]string
}

func (f *fakeFactories) set(id, standing string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states[id] = standing
}

func (f *fakeFactories) run(_ context.Context, _ string, args []string, dir string, _ time.Duration) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if args[0] == "project" {
		return []byte(`{"home":` + strconv.Quote(f.home) + `,"projects":[{"id":"calc","configuration":"/repos/calc/yoyodyne.yaml"}]}`), nil
	}
	return []byte(answer(f.states[filepath.Base(dir)])), nil
}

type tellings struct {
	mu    sync.Mutex
	lines []string
	fail  bool
}

func (t *tellings) tell(_ context.Context, _ Config, line string) (bool, []string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.fail {
		return false, []string{"nowhere to tell"}
	}
	t.lines = append(t.lines, line)
	return true, nil
}

func (t *tellings) take() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	taken := t.lines
	t.lines = nil
	return taken
}

func TestARestartedWatchNeitherRepeatsNorMissesAnAlert(t *testing.T) {
	factories := &fakeFactories{home: t.TempDir(), states: map[string]string{}}
	told := &tellings{}
	clock := start
	newWatch := func() Watch {
		return Watch{
			Reader: Reader{Self: "/bin/yoyo", Run: factories.run, Now: func() time.Time { return clock }},
			Load:   LoadConfig,
			Tell:   told.tell,
			Zone:   pacific,
		}
	}
	pass := func(watch Watch) []string {
		t.Helper()
		if err := watch.Pass(context.Background()); err != nil {
			t.Fatalf("Pass: %v", err)
		}
		clock = clock.Add(time.Minute)
		return told.take()
	}
	stopped := `{"services":{"supervisor_running":false}}`
	working := `{` + supervised + `,"running":[{}]}`
	factories.set("calc", stopped)
	watch := newWatch()
	pass(watch)
	if got := pass(watch); len(got) != 1 || !strings.HasPrefix(got[0], "calc is Stopped") {
		t.Fatalf("two stopped readings told %q", got)
	}
	if _, err := os.Stat(filepath.Join(factories.home, DirectoryName, AlertsFile)); err != nil {
		t.Fatalf("alerts.json was not written: %v", err)
	}
	// Restarted while calc stays stopped: nothing is told again.
	watch = newWatch()
	if got := pass(watch); len(got) != 0 {
		t.Fatalf("a restarted watch repeated %q", got)
	}
	// Down while calc came back: the restarted watch tells the recovery.
	factories.set("calc", working)
	watch = newWatch()
	if got := pass(watch); len(got) != 1 || !strings.HasPrefix(got[0], "calc is Working again") {
		t.Fatalf("a restarted watch told %q, want the recovery it was down for", got)
	}
	// A message it could not tell anywhere is told on the next reading.
	factories.set("calc", stopped)
	pass(watch)
	told.fail = true
	pass(watch)
	told.fail = false
	if got := pass(watch); len(got) != 1 || !strings.HasPrefix(got[0], "calc is Stopped") {
		t.Fatalf("after a failed telling the next reading told %q", got)
	}
}

func TestTheWebhookIsPostedAndNeverShown(t *testing.T) {
	var got string
	var status = http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 1024)
		n, _ := r.Body.Read(buf)
		got = string(buf[:n])
		w.WriteHeader(status)
	}))
	defer server.Close()
	secret := server.URL + "/services/T000/B000/secret-part"
	teller := Teller{Client: server.Client()}
	told, problems := teller.Tell(context.Background(), Config{SlackWebhook: secret}, "calc is Stopped")
	if !told || len(problems) != 0 || got != `{"text":"calc is Stopped"}` {
		t.Fatalf("Tell = %v, %q; posted %q", told, problems, got)
	}
	status = http.StatusInternalServerError
	for _, webhook := range []string{secret, "http://127.0.0.1:1/secret-part", "::secret-part"} {
		told, problems = teller.Tell(context.Background(), Config{SlackWebhook: webhook}, "calc is Stopped")
		if told || len(problems) != 1 {
			t.Fatalf("Tell to %q = %v, %q; want one problem", webhook, told, problems)
		}
		if strings.Contains(problems[0], "secret-part") || strings.Contains(problems[0], "127.0.0.1") {
			t.Fatalf("the problem shows the webhook: %q", problems[0])
		}
	}
}
