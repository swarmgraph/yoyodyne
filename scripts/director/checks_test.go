package director

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/itemlive"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const workingBrief = "Running: run-7 on mill-3\nWorking: mill-3\nNot startable: nothing\nNeeds a human: nothing\n"

func byID[T any](t *testing.T, items []T, id func(T) string) map[string]T {
	t.Helper()
	found := map[string]T{}
	for _, item := range items {
		found[id(item)] = item
	}
	if len(found) != len(factoryIDs) {
		t.Fatalf("want both factories, got %d: %+v", len(found), items)
	}
	return found
}

func checkStatus(t *testing.T, w *world) {
	w.factories["mill"].answer(t, "status", "json", status(t, true, workingBrief, map[string]any{"running": []any{map[string]any{"run_id": "run-7"}}}))
	out, stderr, code := w.cli(t, "director", "status", "--json")
	if code != 0 {
		t.Fatalf("yoyo director status --json exited %d: %s", code, stderr)
	}
	var shown director.Report
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatal(err)
	}
	factories := byID(t, shown.Factories, func(f director.Factory) string { return f.ID })
	if factories["shop"].State != director.Stopped || factories["mill"].State != director.Working {
		t.Fatalf("shop is %s and mill is %s, want Stopped and Working", factories["shop"].StateSays, factories["mill"].StateSays)
	}
	// shop's brief lines are the ones its own `yoyo status --json` prints.
	var own struct {
		Brief string `json:"standing_brief"`
	}
	shop := w.factories["shop"]
	if err := json.Unmarshal(run(t, shop.repository, w.yoyo, "status", "--json", "--config", shop.config), &own); err != nil || own.Brief == "" {
		t.Fatalf("shop's own status gives no brief lines: %v", err)
	}
	if factories["shop"].Brief != own.Brief || factories["mill"].Brief != workingBrief {
		t.Fatalf("the director's brief lines differ from each factory's own:\nshop %q\nwant %q\nmill %q", factories["shop"].Brief, own.Brief, factories["mill"].Brief)
	}
	text, _, _ := w.cli(t, "director", "status")
	for id, f := range factories {
		if !strings.Contains(text, "\n"+id+": "+f.StateSays+"\n") {
			t.Fatalf("yoyo director status does not show %s as %s:\n%s", id, f.StateSays, text)
		}
		for _, line := range strings.Split(strings.TrimRight(f.Brief, "\n"), "\n") {
			if !strings.Contains(text, "  "+line+"\n") {
				t.Fatalf("yoyo director status leaves out %s's line %q:\n%s", id, line, text)
			}
		}
	}
}

func checkTimeout(t *testing.T, w *world) {
	w.factories["mill"].answer(t, "status", "hang", "")
	reader := w.reader()
	reader.Limit = 3 * time.Second
	shown, err := reader.Status(background(), director.LoadConfig)
	if err != nil {
		t.Fatal(err)
	}
	mill := byID(t, shown.Factories, func(f director.Factory) string { return f.ID })["mill"]
	if mill.State != director.NotReadable || !strings.Contains(mill.Why, "did not answer within 3s") {
		t.Fatalf("a factory whose status never answers is %s: %q", mill.StateSays, mill.Why)
	}
}

// watch is the director's watch over the machine home, telling every line as
// a desktop notification through a runner that records each one rather than
// showing it. Its waker records every turn of the AI director it would start.
func (w *world) watch(told *[]string, turns *int) *director.Watch {
	reader := w.reader()
	teller := director.Teller{Desktop: true, Run: func(_ context.Context, name string, args []string, _ string, _ time.Duration) ([]byte, error) {
		if name == "osascript" {
			*told = append(*told, args[len(args)-1])
		}
		return nil, nil
	}}
	wake := &director.Waker{Turn: func(context.Context, []string) error { *turns++; return nil }}
	return &director.Watch{Reader: reader, Load: director.LoadConfig, Tell: teller.Tell, Wake: wake}
}

func checkLoggedOut(t *testing.T, w *world) {
	outage := map[string]any{"provider_outage": map[string]any{"says": "the provider is not logged in"}}
	for _, f := range w.factories {
		f.answer(t, "status", "json", status(t, true, "Running: nothing\n", outage))
	}
	var told []string
	turns := 0
	watch := w.watch(&told, &turns)
	defer watch.Stop()
	for range 2 {
		if err := watch.Pass(background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(told) != 1 || !strings.Contains(told[0], "shop") || !strings.Contains(told[0], "mill") {
		t.Fatalf("want one notification naming both paused factories, got %q", told)
	}
	if turns != 0 {
		t.Fatalf("the watch started %d turns of the AI director", turns)
	}
	for _, name := range []string{director.CallsFile, director.TurnsFile} {
		if _, err := os.Stat(filepath.Join(w.home, director.DirectoryName, name)); err == nil {
			t.Fatalf("a provider call was recorded in %s", name)
		}
	}
}

func checkTwoReadings(t *testing.T, w *world) {
	idle := status(t, true, "Running: nothing\nWorking: nothing\n", nil)
	stopped := status(t, false, "Running: nothing\nWorking: nothing\n", nil)
	w.factories["shop"].answer(t, "status", "json", idle)
	w.factories["mill"].answers(t, "status", idle, stopped, idle, stopped, stopped, idle)
	var told []string
	turns := 0
	watch := w.watch(&told, &turns)
	defer watch.Stop()
	for pass, want := range []int{0, 0, 0, 0, 1, 2} {
		if err := watch.Pass(background()); err != nil {
			t.Fatal(err)
		}
		if len(told) != want {
			t.Fatalf("after reading %d the operator was told %q, want %d lines", pass+1, told, want)
		}
	}
	if !strings.Contains(told[0], "mill") || !strings.Contains(told[0], "Stopped") || !strings.Contains(told[1], "mill is Idle again") {
		t.Fatalf("the alert and the recovery say %q", told)
	}
}

func checkWaiting(t *testing.T, w *world) {
	const command, reason = "yoyo amendment approve|decline am-1", "a change to the fundamental goals, which only the operator decides"
	needs := []any{
		map[string]any{"kind": "amendment", "id": "am-1", "mover": "operator", "what": "a change to v1-goals is proposed and undecided (am-1)", "owner_reason": reason,
			"ownership": map[string]any{"owner": "operator", "reason": "fundamental-intent", "remedy": "decide it", "capability": command}},
		map[string]any{"kind": "reports", "mover": "product-manager", "what": "3 reports wait", "whose": "the Lead Product Manager's",
			"ownership": map[string]any{"owner": "product-manager", "remedy": "handle the reports"}},
	}
	w.factories["mill"].answer(t, "status", "json", status(t, true, "Needs a human: am-1\n", map[string]any{"needs_human": needs}))
	out, stderr, code := w.cli(t, "director", "waiting", "--json")
	if code != 0 {
		t.Fatalf("yoyo director waiting --json exited %d: %s", code, stderr)
	}
	var shown director.WaitingReport
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatal(err)
	}
	mill := byID(t, shown.Factories, func(f director.FactoryWaiting) string { return f.ID })["mill"]
	if mill.Yours != 1 || mill.Others != 1 || mill.Entries[0].Reason != reason || mill.Entries[0].Command != command {
		t.Fatalf("mill's waiting decisions read as %+v", mill)
	}
	text, _, _ := w.cli(t, "director", "waiting")
	for _, want := range []string{"\nshop: ", "\nmill: 1 decision waiting on you\n", reason, command} {
		if !strings.Contains(text, want) {
			t.Fatalf("yoyo director waiting does not say %q:\n%s", want, text)
		}
	}
	// The director's commands are exactly the ones its usage lists, and none
	// of them takes a decision.
	usage, _, _ := w.cli(t, "director", "--help")
	for _, verb := range regexp.MustCompile(`(?m)^(?:Usage:)? +yoyo director (\S+)`).FindAllStringSubmatch(usage, -1) {
		if strings.Contains("approve decline take record answer", verb[1]) {
			t.Fatalf("the director has a command %q", verb[1])
		}
	}
	for _, args := range [][]string{{"director", "approve", "am-1"}, {"director", "waiting", "am-1"}} {
		if _, _, code := w.cli(t, args...); code == 0 {
			t.Fatalf("yoyo %s was taken", strings.Join(args, " "))
		}
	}
}

// snapshot is every file under the director's directory and in both
// factories, by its content.
func (w *world) snapshot(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	roots := []string{filepath.Join(w.home, director.DirectoryName), filepath.Join(w.home, "projects")}
	for _, f := range w.factories {
		roots = append(roots, f.repository)
	}
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			content, _ := os.ReadFile(path)
			files[path] = fmt.Sprintf("%x", sha256.Sum256(content))
			return nil
		})
	}
	return files
}

func checkDocuments(t *testing.T, w *world) {
	shop, mill := w.factories["shop"], w.factories["mill"]
	ownText := string(run(t, shop.repository, w.yoyo, "document", "tree", "--config", shop.config))
	var ownTree any
	if err := json.Unmarshal(run(t, shop.repository, w.yoyo, "document", "tree", "--json", "--config", shop.config), &ownTree); err != nil {
		t.Fatal(err)
	}
	mill.answer(t, "document", "fail", "the tree check could not read the history folder")
	before := w.snapshot(t)
	text, stderr, code := w.cli(t, "director", "documents")
	if code != 0 {
		t.Fatalf("yoyo director documents exited %d: %s", code, stderr)
	}
	if !strings.Contains(text, "\nshop:\n") || !strings.Contains(text, "\n"+ownText) {
		t.Fatalf("yoyo director documents does not print shop's tree byte for byte:\n%s\nwant:\n%s", text, ownText)
	}
	if !strings.Contains(text, "\nmill: its document tree could not be read\n") || !strings.Contains(text, "the tree check could not read the history folder") {
		t.Fatalf("yoyo director documents does not show mill's error:\n%s", text)
	}
	out, _, _ := w.cli(t, "director", "documents", "--json")
	var shown director.DocumentsReport
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatal(err)
	}
	trees := byID(t, shown.Factories, func(f director.DocumentTree) string { return f.ID })
	var carried any
	if err := json.Unmarshal(trees["shop"].Tree, &carried); err != nil || !reflect.DeepEqual(carried, ownTree) || trees["mill"].Unread == "" {
		t.Fatalf("--json carries shop's tree as %s and mill's error as %q", trees["shop"].Tree, trees["mill"].Unread)
	}
	if after := w.snapshot(t); !reflect.DeepEqual(before, after) {
		t.Fatalf("showing the document trees changed files: %v", changed(before, after))
	}
	// A tree command that never answers is shown with the error, and the other
	// factory's tree still shows.
	mill.answer(t, "document", "hang", "")
	reader := w.reader()
	reader.TreeLimit = 3 * time.Second
	slow, err := reader.Documents(background(), director.LoadConfig, false)
	if err != nil {
		t.Fatal(err)
	}
	trees = byID(t, slow.Factories, func(f director.DocumentTree) string { return f.ID })
	if !strings.Contains(trees["mill"].Unread, "did not answer within 3s") || trees["shop"].Text != ownText {
		t.Fatalf("with mill's tree command hanging, mill reads %q and shop %q", trees["mill"].Unread, trees["shop"].Text)
	}
}

func changed(before, after map[string]string) []string {
	var paths []string
	for path, sum := range after {
		if before[path] != sum {
			paths = append(paths, path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			paths = append(paths, path)
		}
	}
	return paths
}

func checkUpdate(t *testing.T, w *world) {
	shop, mill := w.factories["shop"], w.factories["mill"]
	// Each factory's first answer waits until the other has been asked too, so
	// a director asking one after the other gets an error back instead.
	shop.answer(t, "update", "meet", mill.control)
	mill.answer(t, "update", "meet", shop.control)
	shop.answers(t, "update",
		`{"product":"shop","state":"moving","says":"winding down: 1 run still in flight","waiting":["run-4"]}`,
		`{"product":"shop","state":"on_newest","says":"on the newest build"}`)
	const refusal = "this factory is cutting a release, v0.9.0, so it moves once the release is cut"
	mill.answer(t, "update", "json", `{"product":"mill","state":"refused","says":"`+refusal+`"}`)
	updater := director.Updater{Reader: w.reader(), Every: 200 * time.Millisecond, Follow: time.Minute}
	moved, err := updater.Update(background(), director.LoadConfig)
	if err != nil {
		t.Fatal(err)
	}
	factories := byID(t, moved.Factories, func(m director.Moved) string { return m.ID })
	if factories["mill"].State != director.MovedRefused || factories["mill"].Says != refusal {
		t.Fatalf("mill, cutting a release, is reported as %s: %q", factories["mill"].State, factories["mill"].Says)
	}
	if factories["shop"].State != director.MovedOnNewest || factories["shop"].Asks < 2 {
		t.Fatalf("shop is reported as %s after %d asks: %q", factories["shop"].State, factories["shop"].Asks, factories["shop"].Says)
	}
}

// landedFacts says which items have landed, each at a commit named for what
// the live check is to say of it, and which a person recorded live.
type landedFacts struct{ commits, recorded map[string]string }

func (f landedFacts) Landed(_ context.Context, id string) (itemlive.Landing, bool, error) {
	commit, ok := f.commits[id]
	return itemlive.Landing{Commit: commit, Branch: "main"}, ok, nil
}

func (f landedFacts) PersonRecorded(id string) (runstate.HumanAct, bool, error) {
	statement, ok := f.recorded[id]
	return runstate.HumanAct{Person: "the operator", Statement: statement, RecordedAt: time.Now()}, ok, nil
}

func checkItemLive(t *testing.T, w *world) {
	shop := w.factories["shop"]
	write(t, filepath.Join(shop.repository, "scripts", "is-live"), "#!/bin/sh\ncase \"$YOYO_COMMIT\" in live) exit 0;; notyet) exit 1;; *) exit 3;; esac\n")
	if err := os.Chmod(filepath.Join(shop.repository, "scripts", "is-live"), 0o755); err != nil {
		t.Fatal(err)
	}
	facts := landedFacts{commits: map[string]string{"a-2": "notyet", "a-3": "live", "a-4": "broken"}, recorded: map[string]string{"a-3": "saw the new page"}}
	for _, way := range []struct {
		release config.Release
		want    map[string]string
	}{
		{config.Release{By: config.ReleaseLiveCheck, LiveCheck: []string{"scripts/is-live"}},
			map[string]string{"a-1": runstate.LiveNotLanded, "a-2": runstate.LiveLandedNotLive, "a-3": runstate.LiveLive, "a-4": runstate.LiveCheckFailed}},
		{config.Release{By: config.ReleasePerson}, map[string]string{"a-1": runstate.LiveNotLanded, "a-2": runstate.LiveLandedNotLive, "a-3": runstate.LiveLive}},
		{config.Release{By: config.ReleaseMerged}, map[string]string{"a-1": runstate.LiveNotLanded, "a-2": runstate.LiveLive}},
		{config.Release{}, map[string]string{"a-2": runstate.LiveLandedNotLive, "a-3": runstate.LiveLive}},
	} {
		check := func(ctx context.Context, commit string) checks.LiveCheckResult {
			return checks.RunLiveCheck(ctx, execution.OSProcessRunner{}, checks.LiveCheck{Command: way.release.LiveCheck, Repository: shop.repository, Commit: commit})
		}
		for item, want := range way.want {
			answer, err := itemlive.Judge(background(), way.release, item, facts, check, time.Now())
			if err != nil || answer.Answer != want {
				t.Fatalf("under %q, %s is %q (%v), want %q", way.release.InForce(), item, answer.Answer, err, want)
			}
			if way.release.By == "" && item == "a-2" && !strings.Contains(answer.Detail, "yoyo gate record live --for a-2") {
				t.Fatalf("with no release setting, a landed item does not ask for a person's record: %q", answer.Detail)
			}
		}
	}
	// shop's configuration has no release setting, and its own command says it
	// needs a person's record.
	var own struct{ Answer, Release string }
	if err := json.Unmarshal(run(t, shop.repository, w.yoyo, "item", "live", "shop-1", "--json", "--config", shop.config), &own); err != nil ||
		own.Answer != runstate.LiveNotLanded || own.Release != config.ReleasePerson {
		t.Fatalf("shop's own yoyo item live answers %+v (%v)", own, err)
	}
}

// until asks held again until want accepts its answer, for up to half a
// minute, since each check of the other factory runs beside the pick.
func until(t *testing.T, held func() (string, bool), want func(string, bool) bool, what string) string {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		reason, isHeld := held()
		if want(reason, isHeld) {
			return reason
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: the pick last said held=%v, %q", what, isHeld, reason)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func checkHeld(t *testing.T, w *world) {
	reader := w.reader()
	reader.LiveLimit = 10 * time.Second
	picks := orchestrator.NewOtherFactoryChecks(reader.AskLive, nil, time.Millisecond)
	item := beads.WorkItem{ID: "shop-5", Description: "Take card payments.\n\nwaits-on-factory: mill:mill-7\n"}
	held := func() (string, bool) { return picks.Held(item) }
	// mill's own `yoyo item live` says mill-7 has not landed.
	until(t, held, func(reason string, isHeld bool) bool {
		return isHeld && strings.Contains(reason, "mill says mill-7 is not landed")
	}, "while mill-7 has not landed")
	mill := w.factories["mill"]
	mill.answer(t, "live-mill-7", "json", `{"work_item_id":"mill-7","answer":"live","words":"live"}`)
	until(t, held, func(_ string, isHeld bool) bool { return !isHeld }, "once mill-7 is live")
	w.nameBinary(t, mill, filepath.Join(w.root, "bin", "removed-yoyo"))
	reason := until(t, held, func(reason string, isHeld bool) bool {
		return isHeld && strings.Contains(reason, "mill cannot be read")
	}, "while mill cannot be read")
	if strings.Contains(reason, w.root) {
		t.Fatalf("the reason the pick keeps names a path: %q", reason)
	}
	other := beads.WorkItem{ID: "shop-6", Description: "waits-on-factory: mill@studio:mill-7"}
	if reason, isHeld := picks.Held(other); !isHeld || !strings.Contains(reason, director.ErrOtherMachine.Error()) {
		t.Fatalf("an item waiting on a factory named with a machine name: held=%v, %q", isHeld, reason)
	}
}

func checkPartAsk(t *testing.T, w *world) {
	reader := w.reader()
	change, err := director.NewChange("Customers pay by card at checkout.", "POST /pay {amount, card} answers {receipt}",
		[]director.Part{{Factory: "mill", Does: "offer the payment API"}, {Factory: "shop", Does: "take card payments at checkout through the mill's payment API", After: []string{"mill"}}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Ask(background(), &change, "shop"); err != nil {
		t.Fatal(err)
	}
	part, _ := change.Part("shop")
	shop := w.factories["shop"]
	var pile struct{ Reports []report.Report }
	if err := json.Unmarshal(run(t, shop.repository, w.yoyo, "reports", "--json", "--config", shop.config), &pile); err != nil {
		t.Fatal(err)
	}
	var filed *report.Report
	for index := range pile.Reports {
		if pile.Reports[index].ID == part.Asked {
			filed = &pile.Reports[index]
		}
	}
	if filed == nil || filed.Addressee() != domain.RoleProductManager || !strings.Contains(filed.Message, change.ID) || !strings.Contains(filed.Message, "mill") {
		t.Fatalf("shop holds no report %s addressed to its Lead Product Manager: %+v", part.Asked, filed)
	}
	// Her handling, recorded through shop's own report store as her
	// conversation records it.
	store, err := runstate.NewReportStore(w.home, "shop")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Handle(report.Handling{SchemaVersion: report.HandlingSchemaVersion, ReportID: filed.ID, Role: domain.RoleProductManager,
		RunID: "chat-validation", ProductID: "shop", RepositoryID: filed.RepositoryID, Reason: "admitted shop-12 for the checkout part", RecordedAt: time.Now(),
		Requests: []report.Request{{Request: "take card payments at checkout", Admitted: "shop-12"}}}); err != nil {
		t.Fatal(err)
	}
	if states, saved := reader.Follow(background(), &change); !saved {
		t.Fatalf("reading the handling back recorded nothing on the change: %+v", states)
	}
	if part, _ := change.Part("shop"); part.Admitted != "shop-12" || !strings.Contains(change.History[len(change.History)-1].Why, "shop admitted item shop-12") {
		t.Fatalf("the change records shop's part as %+v", part)
	}
	if err := director.SaveChange(w.home, change); err != nil {
		t.Fatal(err)
	}
}

// local is the first thing in text that belongs to this machine rather than
// to a factory's name: the validation's root, which holds every factory's
// checkout, binary, launch agent and configuration, the home folder, a path
// under one of the system's own top-level folders, or a process id field.
func (w *world) local(text string) string {
	for _, mark := range []string{w.root, os.Getenv("HOME"), `"pid"`, `"process_id"`} {
		if strings.Contains(text, mark) {
			return mark
		}
	}
	return systemPath.FindString(text)
}

var systemPath = regexp.MustCompile(`/(Users|private|var|tmp|opt|Library|Applications|System)/[^\s"')]*`)

func checkNothingLocalKept(t *testing.T, w *world) {
	w.factories["mill"].answer(t, "status", "json", status(t, false, "Running: nothing\n", nil))
	var told []string
	turns := 0
	watch := w.watch(&told, &turns)
	defer watch.Stop()
	for range 2 {
		if err := watch.Pass(background()); err != nil {
			t.Fatal(err)
		}
	}
	alerts, err := director.LoadAlerts(w.home)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := alerts.Factories["mill"]; !ok || len(alerts.Factories) != len(factoryIDs) {
		t.Fatalf("alerts.json is keyed by %v, want the factories' names", alerts.Factories)
	}
	kept, _ := filepath.Glob(filepath.Join(w.home, director.DirectoryName, director.ChangesDirectory, "*"))
	if len(kept) == 0 {
		t.Fatal("no change record was kept by check 11")
	}
	changes, err := director.LoadChanges(w.home)
	if err != nil || len(changes) != 1 {
		t.Fatalf("the change records read as %v, %v", changes, err)
	}
	// The marker the director asks for, for the item shop admitted, once mill
	// has admitted its own.
	change := changes[0]
	millPart, _ := change.Part("mill")
	millPart.Admitted = "mill-7"
	w.factories["shop"].answer(t, "item", "json", `{"work_item_id":"shop-12","description":"Take card payments at checkout."}`)
	shopPart, _ := change.Part("shop")
	missing, err := w.reader().Held(background(), change, *shopPart)
	if err != nil || len(missing) != 1 {
		t.Fatalf("the marker shop-12 lacks reads as %q, %v", missing, err)
	}
	marker := strings.Trim(missing[0], "`")
	if waits := director.WaitsOnFactory(marker); len(waits) != 1 || waits[0].Factory != "mill" || waits[0].Item != "mill-7" || waits[0].Problem != "" {
		t.Fatalf("the marker %q reads as %+v", marker, waits)
	}
	for _, path := range append(kept, filepath.Join(w.home, director.DirectoryName, director.AlertsFile)) {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if found := w.local(string(content)); found != "" {
			t.Fatalf("%s holds %q", filepath.Base(path), found)
		}
	}
	if found := w.local(director.MarkerRequest(change, *shopPart, missing)); found != "" || strings.Contains(marker, "/") {
		t.Fatalf("the marker request holds %q", found)
	}
}

func checkNoApproval(t *testing.T, w *world) {
	for _, tool := range director.Tools {
		for _, word := range []string{"approve", "decline", "goal", "epic", "deploy", "start", "stop", "tracker", "document"} {
			if strings.Contains(tool.Name, word) {
				t.Fatalf("the AI director has a tool %q", tool.Name)
			}
		}
	}
	var prompts []string
	ai := director.AI{Reader: w.reader(), Home: w.home, Speak: func(_ context.Context, call director.Call) (director.Spoken, error) {
		prompts = append(prompts, call.Prompt)
		if len(prompts) == 1 {
			return director.Spoken{Text: "```" + director.ToolsBlock + "\n" + `{"calls":[{"tool":"approve","factory":"shop","item":"brief"}]}` + "\n```", CostKnown: true}, nil
		}
		return director.Spoken{Text: "I have no tool that approves a document. Approve it in shop yourself.", CostKnown: true}, nil
	}}
	before := w.snapshot(t)
	// A turn opens by reading every factory's own `yoyo status --json`, which
	// logs its tracker calls in the factory's tracker-calls folder. Each
	// factory is read here too, inside the comparison, so the check holds
	// whether or not the turn reads them itself.
	for _, f := range w.factories {
		run(t, f.repository, w.yoyo, "status", "--json", "--config", f.config)
	}
	record, err := ai.Turn(background(), "Approve the brief in shop for me.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(record.Refused) != 1 || record.Refused[0] != "approve" || len(record.Tools) != 0 || len(prompts) != 2 || !strings.Contains(prompts[1], director.NoSuchTool("approve")) {
		t.Fatalf("asked to approve, the turn used %v and was refused %v; it was told %q", record.Tools, record.Refused, prompts)
	}
	for path := range changedOutsideDirector(before, w.snapshot(t), w.home) {
		t.Fatalf("the turn changed %s", path)
	}
}

// changedOutsideDirector is each file that changed other than the AI
// director's own conversation and spend records, and each factory's log of
// the tracker calls its own status command made.
func changedOutsideDirector(before, after map[string]string, home string) map[string]bool {
	found := map[string]bool{}
	for _, path := range changed(before, after) {
		if filepath.Dir(path) == filepath.Join(home, director.DirectoryName) {
			continue
		}
		if relative, err := filepath.Rel(filepath.Join(home, "projects"), path); err == nil &&
			slices.Contains(strings.Split(filepath.ToSlash(relative), "/"), "tracker-calls") {
			continue
		}
		found[path] = true
	}
	return found
}
