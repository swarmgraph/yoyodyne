package director

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/report"
)

// partMachine stands in for two factories, shop and garden, answering the
// project listing, `yoyo part ask`, `yoyo reports`, `yoyo item show` and
// `yoyo item live`. A turn reads every factory's status at once, so run holds
// mu while it records and answers a call.
type partMachine struct {
	mu          sync.Mutex
	listing     string
	handlings   map[string]string // by factory directory, the handlings JSON array
	description string
	asked       []string
	filed       int
}

func (m *partMachine) run(_ context.Context, name string, args []string, dir string, _ time.Duration) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = append(m.asked, filepath.Base(dir)+": "+strings.Join(args, " "))
	switch {
	case args[0] == "project":
		return []byte(m.listing), nil
	case args[0] == "part":
		m.filed++
		return []byte(`{"report_id":"report-` + strings.Repeat("0", 31) + string(rune('0'+m.filed)) + `"}`), nil
	case args[0] == "reports":
		handlings := m.handlings[filepath.Base(dir)]
		if handlings == "" {
			handlings = "[]"
		}
		return []byte(`{"reports":[],"handlings":` + handlings + `}`), nil
	case args[0] == "item" && args[1] == "show":
		out, _ := json.Marshal(map[string]string{"work_item_id": args[2], "description": m.description})
		return out, nil
	case args[0] == "item" && args[1] == "live":
		return []byte(`{"work_item_id":"` + args[2] + `","answer":"not_landed","words":"not landed"}`), nil
	}
	return nil, nil
}

func twoPartChange(t *testing.T, now time.Time) Change {
	t.Helper()
	change, err := NewChange("Let a shopper pay for seeds by card.", "POST /pay {amount, card} answers {paid}",
		[]Part{{Factory: "garden", Does: "Answer POST /pay."}, {Factory: "shop", Does: "Call POST /pay at checkout.", After: []string{"garden"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	return change
}

func TestAChangeRecordIsWrittenAndReadBack(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	change := twoPartChange(t, now)
	change.Parts[0].Asked = "report-" + strings.Repeat("a", 32)
	change.Record(now.Add(time.Minute), "asked garden for its part")
	if err := SaveChange(home, change); err != nil {
		t.Fatal(err)
	}
	read, err := LoadChanges(home)
	if err != nil || len(read) != 1 {
		t.Fatalf("LoadChanges = %+v, %v", read, err)
	}
	got := read[0]
	if got.ID != change.ID || got.Purpose != change.Purpose || got.Interface != change.Interface || len(got.Parts) != 2 ||
		got.Parts[1].After[0] != "garden" || got.Parts[0].Asked != change.Parts[0].Asked || len(got.History) != 2 || !got.Open() {
		t.Fatalf("read back %+v, want %+v", got, change)
	}
	if none, err := LoadChanges(t.TempDir()); err != nil || len(none) != 0 {
		t.Fatalf("a home with no changes read %+v, %v", none, err)
	}
}

func TestAChangeRecordRefusesWhatBreaksItsRules(t *testing.T) {
	now := time.Now()
	for name, test := range map[string]struct {
		purpose, agreed string
		parts           []Part
		says            string
	}{
		"another machine":     {"p", "", []Part{{Factory: "shop@studio", Does: "x"}}, "another machine"},
		"interface too large": {"p", strings.Repeat("i", MaxInterfaceBytes+1), []Part{{Factory: "shop", Does: "x"}}, "over its limit of 8192"},
		"two parts in one":    {"p", "", []Part{{Factory: "shop", Does: "x"}, {Factory: "shop", Does: "y"}}, "one part per product"},
		"after no part":       {"p", "", []Part{{Factory: "shop", Does: "x", After: []string{"garden"}}}, "not another part"},
		"a circle":            {"p", "", []Part{{Factory: "shop", Does: "x", After: []string{"garden"}}, {Factory: "garden", Does: "y", After: []string{"shop"}}}, "circle"},
	} {
		if _, err := NewChange(test.purpose, test.agreed, test.parts, now); err == nil || !strings.Contains(err.Error(), test.says) {
			t.Errorf("%s: NewChange = %v; want a refusal saying %q", name, err, test.says)
		}
	}
}

// A request carries the purpose, the part, the interface and the parts that
// come first, each factory named in the name form.
func TestARequestCarriesWhatTheFactoryNeedsInTheNameForm(t *testing.T) {
	change := twoPartChange(t, time.Now())
	change.Parts[0].Admitted = "garden-7"
	request, err := Request(change, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"From the director", change.ID, "this factory, shop,", change.Purpose, "Call POST /pay at checkout.", change.Interface, "garden's part, item garden-7 there", "waits-on-factory: <factory>:<item>"} {
		if !strings.Contains(request, want) {
			t.Errorf("request lacks %q:\n%s", want, request)
		}
	}
}

// A request over the report store's limit is refused at the director, and
// nothing is run in the factory.
func TestARequestTooLargeIsRefusedAtTheDirector(t *testing.T) {
	if MaxRequestBytes != report.MaxMessageBytes {
		t.Fatalf("MaxRequestBytes is %d, the report store's limit is %d", MaxRequestBytes, report.MaxMessageBytes)
	}
	change := twoPartChange(t, time.Now())
	change.Interface = strings.Repeat("field: text\n", 400)
	machine := &partMachine{listing: boundListing(t.TempDir(), "", "shop", "garden")}
	reader := Reader{Self: "yoyo", Run: machine.run}
	err := reader.Ask(context.Background(), &change, "garden")
	if err == nil || !strings.Contains(err.Error(), "over the 4096 a report may carry") {
		t.Fatalf("Ask = %v; want the request refused for its size", err)
	}
	if len(machine.asked) != 0 || change.Parts[0].Asked != "" {
		t.Fatalf("ran %v and recorded %q for a request refused at the director", machine.asked, change.Parts[0].Asked)
	}
}

// Asking files the request through the factory's own `yoyo part ask`, and the
// handling is read back both ways: an admitted item, and a reason for
// declining. The record kept holds no path or process id of any factory.
func TestAHandlingIsReadBackBothWaysAndTheRecordKeepsNothingLocal(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	change := twoPartChange(t, now)
	machine := &partMachine{listing: boundListing(home, "", "shop", "garden"), handlings: map[string]string{}}
	reader := Reader{Self: "/opt/yoyo/bin/yoyo", Run: machine.run, Now: func() time.Time { return now }}
	for _, factory := range []string{"garden", "shop"} {
		if err := reader.Ask(context.Background(), &change, factory); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.HasPrefix(machine.asked[1], "garden: part ask --change "+change.ID+" --message From the director") ||
		!strings.HasSuffix(machine.asked[1], "--json --config /repos/garden/config.yaml") {
		t.Fatalf("asked %q; want the factory's own part ask", machine.asked[1])
	}

	states, changed := reader.Follow(context.Background(), &change)
	if changed || !strings.Contains(states[0].State, "has not handled report") {
		t.Fatalf("before any handling: changed %v, states %+v", changed, states)
	}

	machine.handlings["garden"] = `[{"report_id":"` + change.Parts[0].Asked + `","reason":"admitted","requests":[{"request":"the part","admitted":"garden-7"}],"recorded_at":"2026-12-23T10:00:00Z"}]`
	machine.handlings["shop"] = `[{"report_id":"` + change.Parts[1].Asked + `","reason":"no","requests":[{"request":"the part","declined":"our goals do not admit card payments"}],"recorded_at":"2026-12-23T10:00:00Z"}]`
	states, changed = reader.Follow(context.Background(), &change)
	if !changed || change.Parts[0].Admitted != "garden-7" || change.Parts[1].Declined != "our goals do not admit card payments" {
		t.Fatalf("after handling: changed %v, parts %+v", changed, change.Parts)
	}
	if states[0].Item != "garden-7" || !strings.Contains(states[0].State, "garden says garden-7 is not landed") || states[1].State != "declined: our goals do not admit card payments" {
		t.Fatalf("states %+v", states)
	}
	if last := change.History[len(change.History)-1].Why; !strings.Contains(last, "shop declined its part") {
		t.Fatalf("history does not say why it changed: %+v", change.History)
	}

	if err := SaveChange(home, change); err != nil {
		t.Fatal(err)
	}
	kept, err := os.ReadFile(filepath.Join(home, DirectoryName, ChangesDirectory, change.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, local := range []string{"/repos", "/opt/yoyo", "config.yaml", home, "pid", "LaunchAgents", "binary"} {
		if strings.Contains(string(kept), local) {
			t.Errorf("the change record holds %q:\n%s", local, kept)
		}
	}
}

// Once the parts an admitted item comes after have items, the director reads
// it; where the marker is missing it files one more report, once.
func TestAMissingMarkerIsAskedForOnce(t *testing.T) {
	now := time.Now()
	change := twoPartChange(t, now)
	change.Parts[0].Admitted = "garden-7"
	change.Parts[1].Admitted = "shop-3"
	machine := &partMachine{listing: boundListing(t.TempDir(), "", "shop", "garden"), description: "Call the payment service."}
	reader := Reader{Self: "yoyo", Run: machine.run}

	if _, changed := reader.Follow(context.Background(), &change); !changed || change.Parts[1].MarkerReport == "" || machine.filed != 1 {
		t.Fatalf("changed %v, part %+v, filed %d; want one further report", changed, change.Parts[1], machine.filed)
	}
	if asked := strings.Join(machine.asked, "\n"); !strings.Contains(asked, "shop: item show shop-3 --json") || !strings.Contains(asked, "`waits-on-factory: garden:garden-7`") {
		t.Fatalf("asked:\n%s", asked)
	}
	if _, changed := reader.Follow(context.Background(), &change); changed || machine.filed != 1 {
		t.Fatalf("a second follow filed %d reports, changed %v; want none more", machine.filed, changed)
	}

	held := twoPartChange(t, now)
	held.Parts[0].Admitted, held.Parts[1].Admitted = "garden-7", "shop-3"
	machine.description = "Call it.\nwaits-on-factory: garden:garden-7\n"
	if _, changed := reader.Follow(context.Background(), &held); !changed || !held.Parts[1].MarkerFound || held.Parts[1].MarkerReport != "" || machine.filed != 1 {
		t.Fatalf("a held item: changed %v, part %+v, filed %d", changed, held.Parts[1], machine.filed)
	}
}
