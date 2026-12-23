package director

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// operatorAmendment is a needs_human entry the operator owns, marshalled by
// the factory's own read model, so the field names the director reads are the
// ones a factory writes.
func operatorAmendment(t *testing.T, id string) string {
	t.Helper()
	entry := readmodel.Attention{
		Kind:  readmodel.AttentionAmendment,
		ID:    id,
		Mover: ownership.MoverOperator,
		Ownership: ownership.Answer{
			Owner:      ownership.MoverOperator,
			Reason:     ownership.OperatorFundamentalIntent,
			Remedy:     "approve or decline the proposed change",
			Capability: "yoyo amendment approve|decline " + id,
		},
		Amendment: &amendment.Proposal{ID: id, Artifact: "v1-goals"},
	}
	out, err := json.Marshal(entry)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(out)
}

// handEntry is a role's decision the operator has to type, and roleEntry one
// that is a role's alone, written as a factory's answer carries them.
const (
	handEntry = `{"kind":"owed_step","id":"run-1","mover":"development-manager","ownership":{"owner":"development-manager","remedy":"have the operator carry out her decision","capability":"the command the hand names","hand":{"who":"operator","need":"merge","missing":"a merge command","types":"yoyo merge run-1"}},"what":"run-1 waits to be merged","whose":"the development manager's","hand_says":"the development manager decided to merge run-1; type yoyo merge run-1"}`
	roleEntry = `{"kind":"reports","mover":"product-manager","ownership":{"owner":"product-manager","remedy":"handle the reports","capability":"report handling"},"what":"3 reports wait","whose":"the Lead Product Manager's"}`
)

func statusWith(entries ...string) string {
	return `{"standing":{"services":{"supervisor_running":true},"needs_human":[` + strings.Join(entries, ",") + `]},"standing_brief":"Needs a human: something\n"}`
}

func TestWaitingOfReadsEachEntryWithItsReasonAndCommand(t *testing.T) {
	waiting, problem, err := WaitingOf([]byte(statusWith(operatorAmendment(t, "am-1"), handEntry, roleEntry)))
	if err != nil || problem != "" {
		t.Fatalf("WaitingOf = %v, %q", err, problem)
	}
	if len(waiting) != 3 {
		t.Fatalf("WaitingOf read %d entries, want 3: %+v", len(waiting), waiting)
	}
	yours := waiting[0]
	if !yours.Yours || yours.ReasonID != string(ownership.OperatorFundamentalIntent) || yours.Reason != ownership.OperatorFundamentalIntent.Says() {
		t.Fatalf("the operator's entry = %+v, want his closed-list reason in the factory's words", yours)
	}
	if yours.Command != "yoyo amendment approve|decline am-1" || !strings.Contains(yours.What, "v1-goals") {
		t.Fatalf("the operator's entry = %+v, want the factory's command and sentence", yours)
	}
	hand := waiting[1]
	if !hand.Yours || hand.Reason != "" || hand.Command != "yoyo merge run-1" || !strings.Contains(hand.Whose, "decided to merge") {
		t.Fatalf("the hand entry = %+v, want the operator's to type, with what the factory says to type", hand)
	}
	role := waiting[2]
	if role.Yours || role.Reason != "" || role.Whose != "the Lead Product Manager's" {
		t.Fatalf("the role's entry = %+v, want not the operator's, with whose move it is", role)
	}
	if got := Yours(waiting); got != 2 {
		t.Fatalf("Yours = %d, want 2", got)
	}
	if _, _, err := WaitingOf([]byte(`{"error":"no"}`)); err == nil {
		t.Fatal("an answer with no standing was read as nothing waiting")
	}
}

func TestDirectorWaitingGroupsEveryFactorysListAndTakesNoDecision(t *testing.T) {
	statuses := map[string]string{
		"/repos/api":  statusWith(operatorAmendment(t, "am-1"), roleEntry),
		"/repos/calc": statusWith(),
		"/repos/web":  "",
	}
	reader := Reader{
		Self: "/bin/yoyo",
		Now:  func() time.Time { return start },
		Run: func(_ context.Context, _ string, args []string, dir string, _ time.Duration) ([]byte, error) {
			if args[0] == "project" {
				return []byte(`{"home":"/home","projects":[{"id":"api","configuration":"/repos/api/config.yaml"},{"id":"calc","configuration":"/repos/calc/config.yaml"},{"id":"web","configuration":"/repos/web/config.yaml"}]}`), nil
			}
			if args[0] != "status" {
				t.Fatalf("the director ran %q in a factory; it may only read its status", args)
			}
			if statuses[dir] == "" {
				return nil, context.DeadlineExceeded
			}
			return []byte(statuses[dir]), nil
		},
	}
	report, err := reader.Waiting(context.Background(), func(string) (Config, error) { return Config{}, nil })
	if err != nil {
		t.Fatalf("Waiting: %v", err)
	}
	if len(report.Factories) != 3 || report.Factories[0].Yours != 1 || report.Factories[0].Others != 1 || len(report.Factories[0].Entries) != 2 || report.Factories[2].Unread == "" {
		t.Fatalf("Waiting = %+v, want api with one of two entries yours, calc empty, web unreadable", report)
	}
	rendered := report.Render(pacific, false)
	for _, want := range []string{
		"\napi: 1 decision waiting on you\n",
		"  type its commands in /repos/api\n",
		"  1 other entry is not yours; yoyo director waiting --all lists them\n",
		"  - [amendment am-1] a change to v1-goals is proposed and undecided (am-1)\n",
		"    yours, because: " + ownership.OperatorFundamentalIntent.Says() + "\n",
		"    command: yoyo amendment approve|decline am-1\n",
		"\ncalc: nothing waiting\n",
		"\nweb: its list could not be read\n",
		"  error: its status command failed",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("the waiting list lacks %q:\n%s", want, rendered)
		}
	}
	// api's block comes before calc's, and calc's before web's.
	if strings.Index(rendered, "\napi:") > strings.Index(rendered, "\ncalc:") || strings.Index(rendered, "\ncalc:") > strings.Index(rendered, "\nweb:") {
		t.Fatalf("the factories are out of order:\n%s", rendered)
	}
}

// waitingFactory is one factory's list, read from the status answer given.
func waitingFactory(t *testing.T, id, status string) FactoryWaiting {
	t.Helper()
	return Factory{ID: id, Directory: "/repos/" + id, State: Working, ReadAt: start, Status: json.RawMessage(status)}.Waiting()
}

func TestDirectorWaitingListsOnlyTheOperatorsEntriesAndCountsTheRest(t *testing.T) {
	onlyOthers := waitingFactory(t, "calc", statusWith(roleEntry, roleEntry, roleEntry))
	both := waitingFactory(t, "api", statusWith(roleEntry, operatorAmendment(t, "am-1"), handEntry))
	if onlyOthers.Yours != 0 || onlyOthers.Others != 3 || both.Yours != 2 || both.Others != 1 {
		t.Fatalf("counts = calc %d/%d, api %d/%d; want calc 0 yours and 3 others, api 2 and 1", onlyOthers.Yours, onlyOthers.Others, both.Yours, both.Others)
	}
	report := WaitingReport{Factories: []FactoryWaiting{onlyOthers, both}}

	rendered := report.Render(pacific, false)
	for _, want := range []string{
		"\ncalc: 0 decisions waiting on you\n",
		"  3 other entries are not yours; yoyo director waiting --all lists them\n",
		"\napi: 2 decisions waiting on you\n",
		"  1 other entry is not yours; yoyo director waiting --all lists them\n",
		"  - [amendment am-1] ",
		"    command: yoyo amendment approve|decline am-1\n",
		"  - [owed_step run-1] run-1 waits to be merged\n",
		"    command: yoyo merge run-1\n",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("the waiting list lacks %q:\n%s", want, rendered)
		}
	}
	for _, unwanted := range []string{"not yours:", "3 reports wait", "type its commands in /repos/calc"} {
		if strings.Contains(rendered, unwanted) {
			t.Fatalf("the waiting list without --all shows %q, an entry that is not the operator's:\n%s", unwanted, rendered)
		}
	}

	all := report.Render(pacific, true)
	for _, want := range []string{
		"\ncalc: 0 decisions waiting on you\n",
		"  type its commands in /repos/calc\n",
		"  3 other entries are not yours, listed after yours\n",
		"  - [reports] 3 reports wait\n    not yours: the Lead Product Manager's\n",
		"  1 other entry is not yours, listed after yours\n",
	} {
		if !strings.Contains(all, want) {
			t.Fatalf("the waiting list with --all lacks %q:\n%s", want, all)
		}
	}
	if strings.Count(all, "  - [reports]") != 4 {
		t.Fatalf("the waiting list with --all shows %d of the four role entries:\n%s", strings.Count(all, "  - [reports]"), all)
	}
	// In api's block the operator's entries come first, then the role's.
	block := all[strings.Index(all, "\napi:"):]
	if strings.Index(block, "[reports]") < strings.Index(block, "[owed_step run-1]") {
		t.Fatalf("api's entry that is not the operator's is listed before his:\n%s", block)
	}
}

func TestTheWatchCountsOnlyTheOperatorsDecisions(t *testing.T) {
	_, messages := Alerts{}.Plan(waitingReading(start, statusWith(roleEntry, roleEntry)), start, pacific)
	if len(messages) != 0 {
		t.Fatalf("a list of only a role's entries told %q", lines(messages))
	}
	_, messages = Alerts{}.Plan(waitingReading(start, statusWith(roleEntry, operatorAmendment(t, "am-1"), roleEntry)), start, pacific)
	if got := lines(messages); len(got) != 1 || got[0] != "api: 1 decision is waiting on you. More: yoyo director waiting" {
		t.Fatalf("a list with one of the operator's entries among a role's told %q", got)
	}
}

func waitingReading(at time.Time, status string) []Factory {
	return []Factory{{ID: "api", State: Working, ReadAt: at, Status: json.RawMessage(status)}}
}

func TestTheWatchTellsOnceWhenAFactorysListGrows(t *testing.T) {
	alerts := Alerts{}
	step := func(minute int, factories []Factory) []Message {
		var messages []Message
		at := start.Add(time.Duration(minute) * time.Minute)
		alerts, messages = alerts.Plan(factories, at, pacific)
		return messages
	}
	one := statusWith(operatorAmendment(t, "am-1"), roleEntry)
	three := statusWith(operatorAmendment(t, "am-1"), operatorAmendment(t, "am-2"), handEntry)

	got := lines(step(0, waitingReading(start, one)))
	if want := "api: 1 decision is waiting on you. More: yoyo director waiting"; len(got) != 1 || got[0] != want {
		t.Fatalf("a first list told %q, want exactly %q", got, want)
	}
	if got := step(1, waitingReading(start, one)); len(got) != 0 {
		t.Fatalf("the same list told again: %q", lines(got))
	}
	// A reading that cannot read the list is no count: it neither tells nor
	// lets the next good reading tell the same list again.
	if got := step(2, []Factory{{ID: "api", State: NotReadable, ReadAt: start}}); len(got) != 0 {
		t.Fatalf("a factory not readable told %q", lines(got))
	}
	if got := step(3, waitingReading(start, one)); len(got) != 0 {
		t.Fatalf("the same list after a failed read told again: %q", lines(got))
	}
	messages := step(4, waitingReading(start, three))
	if want := "api: 3 decisions are waiting on you, up from 1. More: yoyo director waiting"; len(messages) != 1 || messages[0].Line != want {
		t.Fatalf("a grown list told %q, want exactly %q", lines(messages), want)
	}
	// Not told anywhere: the count is put back, so the next reading tells it.
	before := Alerts{Factories: map[string]Entry{"api": {Waiting: 1}}}
	alerts.Untold(before, messages[0])
	if got := lines(step(5, waitingReading(start, three))); len(got) != 1 || !strings.Contains(got[0], "up from 1") {
		t.Fatalf("an untold growth was not told again: %q", got)
	}
	// Shrinking tells nothing, and growing back from there is told as growth.
	if got := step(6, waitingReading(start, one)); len(got) != 0 {
		t.Fatalf("a shrinking list told %q", lines(got))
	}
	if got := lines(step(7, waitingReading(start, three))); len(got) != 1 || !strings.Contains(got[0], "up from 1") {
		t.Fatalf("growing back told %q", got)
	}
	if alerts.Factories["api"].Waiting != 3 {
		t.Fatalf("alerts.json keeps %d for api, want 3", alerts.Factories["api"].Waiting)
	}
}

func TestAListGrowingIsToldBesideAStopAndSurvivesARestart(t *testing.T) {
	home := t.TempDir()
	two := statusWith(operatorAmendment(t, "am-1"), operatorAmendment(t, "am-2"))
	stopped := func(at time.Time) []Factory {
		return []Factory{{ID: "api", State: Stopped, ReadAt: at, Status: json.RawMessage(two)}}
	}
	alerts, first := Alerts{}.Plan(stopped(start), start, pacific)
	if got := lines(first); len(got) != 1 || !strings.HasPrefix(got[0], "api: 2 decisions") {
		t.Fatalf("the first reading told %q, want only the list", got)
	}
	if err := SaveAlerts(home, alerts); err != nil {
		t.Fatalf("SaveAlerts: %v", err)
	}
	loaded, err := LoadAlerts(home)
	if err != nil {
		t.Fatalf("LoadAlerts: %v", err)
	}
	_, second := loaded.Plan(stopped(start.Add(time.Minute)), start.Add(time.Minute), pacific)
	if got := lines(second); len(got) != 1 || !strings.HasPrefix(got[0], "api is Stopped since") {
		t.Fatalf("after a restart the second reading told %q, want the stop and not the list again", got)
	}
}
