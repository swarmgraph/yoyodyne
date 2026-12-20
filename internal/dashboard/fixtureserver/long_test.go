package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// longReadings is the long sample as the server answers it, each reading
// turned back into JSON, so the test reads what the page is given rather than
// what was built.
func longReadings(t *testing.T) (map[string]map[string]any, fixtureReader) {
	t.Helper()
	model, err := reader(filepath.Join("..", "testdata", "fixtures"), scenarios["long"])
	if err != nil {
		t.Fatalf("the long sample: %v", err)
	}
	r := model.(fixtureReader)
	readings := map[string]map[string]any{}
	for name, value := range map[string]any{"standing": r.standing, "throughput": r.throughput, "spend": r.spend} {
		body, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var reading map[string]any
		if err := json.Unmarshal(body, &reading); err != nil {
			t.Fatal(err)
		}
		readings[name] = reading
	}
	return readings, r
}

// Every list the long sample makes long holds at least its number of entries,
// in every list its path reaches that is not empty, and in all of them
// together. A list with nothing in the samples it is built from fails here by
// name.
func TestEveryListInTheLongSampleIsAsLongAsARealOne(t *testing.T) {
	readings, _ := longReadings(t)
	for _, list := range longLists {
		total, reached := 0, 0
		listsAt(readings[list.reading], list.path, func(parent map[string]any, key string) {
			entries := listOf(parent[key])
			reached++
			total += len(entries)
			if len(entries) > 0 && len(entries) < list.least {
				t.Errorf("%s %s: one list holds %d entries, want at least %d", list.reading, list.path, len(entries), list.least)
			}
		})
		if reached == 0 || total < list.least {
			t.Errorf("%s %s holds %d entries in %d lists, want at least %d", list.reading, list.path, total, reached, list.least)
		}
	}
}

// Every list of the standing the page's script reads is made long or says why
// it is not, so a list the page starts drawing cannot stay short unnoticed;
// and everything named here is a list the standing carries.
func TestEveryListThePageReadsIsInTheLongSampleOrSaysWhyNot(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("..", "assets", "dashboard.js"))
	if err != nil {
		t.Fatal(err)
	}
	slices := map[string]bool{}
	standing := reflect.TypeOf(readmodel.Standing{})
	for i := 0; i < standing.NumField(); i++ {
		field := standing.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		slices[name] = field.Type.Kind() == reflect.Slice
	}
	long := map[string]bool{}
	for _, list := range longLists {
		if list.reading == "standing" {
			first, _, _ := strings.Cut(list.path, ".")
			long[strings.TrimSuffix(first, "[]")] = true
		}
	}
	for name := range long {
		if _, ok := slices[name]; !ok {
			t.Errorf("the long sample lengthens %q, which the standing does not carry", name)
		}
	}
	for name := range longExempt {
		if !slices[name] {
			t.Errorf("longExempt names %q, which is not a list the standing carries", name)
		}
		if long[name] {
			t.Errorf("%q is both lengthened and exempt", name)
		}
	}
	read := regexp.MustCompile(`standing\.([a-z_]+)`).FindAllStringSubmatch(string(script), -1)
	if len(read) == 0 {
		t.Fatal("found no standing.<field> in dashboard.js; this test no longer reads what the page reads")
	}
	for _, match := range read {
		name := match[1]
		if slices[name] && !long[name] && longExempt[name] == "" {
			t.Errorf("the page reads the list standing.%s, and the long sample neither makes it long (longLists) nor says why not (longExempt)", name)
		}
	}
}

// Every list the long sample makes long has a title of the longest length and
// an unbroken run of characters; its times fall on more than one day; and a
// third of its merge queue is handed back.
func TestTheLongSampleCarriesWhatMakesAPageHardToLayOut(t *testing.T) {
	readings, _ := longReadings(t)
	noSpace := regexp.MustCompile(`\S{80,}`)
	for _, list := range longLists {
		// The list of reports not yet handled names each report only by the
		// identity of its entry in the problems list, and the page draws that
		// problem's row, whose words the problems list carries long; the list
		// itself holds no words to lengthen, so it is held only to its length.
		if list.path == "report_groups[].entries" {
			continue
		}
		var unbrokenFound, titleFound bool
		listsAt(readings[list.reading], list.path, func(parent map[string]any, key string) {
			walkStrings(parent[key], func(key, value string) (string, bool) {
				if noSpace.MatchString(value) {
					unbrokenFound = true
				}
				if isTextKey(key) && utf8.RuneCountInString(value) == longTitle {
					titleFound = true
				}
				return value, false
			})
		})
		if !unbrokenFound {
			t.Errorf("%s %s has no run of %d characters with no space", list.reading, list.path, longUnbroken)
		}
		// A list whose rows carry no prose (the conversations working, the MCP
		// tools, the intake queries) is held only to the unbroken run, which
		// its names carry.
		if !titleFound && list.path != "working" && list.path != "mcp_calls.tools" && list.path != "intake_queries.queries" {
			t.Errorf("%s %s has no title of %d characters", list.reading, list.path, longTitle)
		}
	}

	days := map[string]bool{}
	walkStrings(readings["standing"], func(_, value string) (string, bool) {
		if at, err := time.Parse(time.RFC3339, value); err == nil {
			days[at.UTC().Format(time.DateOnly)] = true
		}
		return value, false
	})
	if len(days) < 2 {
		t.Errorf("the long standing's times fall on %d day(s), want at least 2", len(days))
	}

	// The queue lists what waits to land, then the few that most recently
	// left it, handed back among them, as the read model shows a queue.
	for _, queue := range listOf(readings["standing"]["merge_queues"]) {
		queue := queue.(map[string]any)
		entries := listOf(queue["entries"])
		waiting, handedBack := 0, 0
		for index, entry := range entries {
			state := fmt.Sprint(entry.(map[string]any)["state"])
			if !(readmodel.QueueEntryStanding{State: readmodel.QueueEntryState(state)}).Finished() {
				if waiting != index {
					t.Errorf("entry %d of the merge queue waits to land after one that left the queue", index+1)
				}
				waiting++
			}
			if state == "handed-back" {
				handedBack++
			}
		}
		if handedBack == 0 || len(entries)-waiting > longQueueLeftShown || queue["open"] != float64(waiting) || queue["finished"].(float64) < float64(waiting)/2 {
			t.Errorf("the merge queue shows %d waiting and %d that left, %d handed back, counted %v waiting and %v left; want the waiting ones, then at most %d that left with one handed back, and a third of all handed back",
				waiting, len(entries)-waiting, handedBack, queue["open"], queue["finished"], longQueueLeftShown)
		}
	}

	standing := readings["standing"]
	operator := 0
	for _, entry := range listOf(standing["needs_human"]) {
		if entry.(map[string]any)["mover"] == "operator" {
			operator++
		}
	}
	reports, _ := standing["reports"].(map[string]any)
	if operator < 3 || len(listOf(standing["not_startable"])) == 0 || reports == nil || reports["unhandled"] == float64(0) {
		t.Errorf("the long sample has %d entries waiting on the owner, %d held, reports %v; want several of each", operator, len(listOf(standing["not_startable"])), reports)
	}
}

// Every repeat's identifier is new, and a card or report opened on a repeat
// answers as the entry it repeats, under the repeat's own name.
func TestALongSampleRepeatOpensAsTheEntryItRepeats(t *testing.T) {
	readings, r := longReadings(t)
	seen := map[string]bool{}
	for _, entry := range listOf(readings["standing"]["running"]) {
		id := entry.(map[string]any)["run_id"].(string)
		if seen[id] {
			t.Fatalf("the run %s is in the long sample twice", id)
		}
		seen[id] = true
	}
	var repeatItem, repeatAgent string
	for alias, original := range r.aliases {
		if strings.HasPrefix(original, "yoyodyne-ifd.") && repeatItem == "" {
			if _, err := os.Stat(filepath.Join("..", "testdata", "fixtures", "item-"+original+".json")); err == nil {
				repeatItem = alias
			}
		}
		if original == "docs-pgm" {
			repeatAgent = alias
		}
	}
	if repeatItem == "" || repeatAgent == "" {
		t.Fatalf("the long sample repeated no item with a card (%q) or no program manager (%q)", repeatItem, repeatAgent)
	}
	item, err := r.WorkItem(context.Background(), repeatItem)
	if err != nil || item.ID != repeatItem {
		t.Fatalf("the card on %s = %+v, %v", repeatItem, item.ID, err)
	}
	report, err := r.ProgramManagerReport(context.Background(), repeatAgent)
	if err != nil || report.Instance.Agent != repeatAgent {
		t.Fatalf("the report on %s = %+v, %v", repeatAgent, report.Instance.Agent, err)
	}
}

// The long sample is the same on every start.
func TestTheLongSampleIsTheSameOnEveryStart(t *testing.T) {
	first, _ := longReadings(t)
	second, _ := longReadings(t)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("two starts built two different long samples")
	}
}
