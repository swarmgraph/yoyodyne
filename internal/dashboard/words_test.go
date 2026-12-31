package dashboard

// Labels in ordinary words (docs/designs/dashboard-design.md, under "Rules
// for the page"): no
// value the read model stores as a code reaches the main page as a word. The
// page takes the words for each from one table in assets/page-words.js, and
// testdata/page-words.test.js holds that table to the lists below under Node,
// with the page's one way of saying a moment and a duration.

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// storedValueLists is every list of stored values the main page shows, by the
// name page-words.js files its words under, each as the read model holds it.
func storedValueLists() map[string][]string {
	lists := map[string][]string{}
	for _, phase := range runstate.Phases() {
		lists["phase"] = append(lists["phase"], string(phase))
	}
	for _, kind := range readmodel.ProblemKinds() {
		lists["problem"] = append(lists["problem"], string(kind))
	}
	for _, state := range readmodel.EpicStates() {
		lists["epic"] = append(lists["epic"], string(state))
	}
	for _, status := range []readmodel.ProgramManagerStatus{readmodel.ProgramManagerBlocked, readmodel.ProgramManagerStale, readmodel.ProgramManagerWorking} {
		lists["manager"] = append(lists["manager"], string(status))
	}
	lists["step"] = readmodel.PassageSteps()
	return lists
}

func TestThePagesWordsCoverTheReadModelsValues(t *testing.T) {
	node := renderer(t)
	// A label's words, and those beside a passage, are the read model's own, so
	// the page holds only their colours.
	values, err := json.Marshal(map[string]any{"stored": storedValueLists(), "labels": doccoverage.LabelStates(), "passages": readmodel.PassageWordStates()})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "values.json")
	if err := os.WriteFile(file, values, 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(context.Background(), node, filepath.Join("testdata", "page-words.test.js"), file)
	command.Env = append(os.Environ(), "TZ=UTC")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("page-words.test.js: %v\n%s", err, output)
	}
}

// The page script writes no moment or duration of its own: the four ways it
// had are gone, and every one goes through page-words.js.
func TestThePageHasOneWayToSayAMomentAndADuration(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	_, script := w.get("/assets/dashboard.js", nil)
	for _, gone := range []string{"function clock(", "function dayAndClock(", "function localMoment(", "function age(", "getSeconds()", "(most)"} {
		if strings.Contains(script, gone) {
			t.Errorf("the page script still carries %q", gone)
		}
	}
	for _, expected := range []string{"pageWords.moment(", "pageWords.duration("} {
		if !strings.Contains(script, expected) {
			t.Errorf("the page script does not say a moment or a duration through %q", expected)
		}
	}
}
