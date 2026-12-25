package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The long sample is the busy sample with every list the dashboard's main page
// draws as rows made as long as a real one gets, so a list that never shortens,
// a title that runs off the page or a column too narrow to read shows in a
// browser (docs/designs/dashboard-design.md, "Browser tests", what the tests
// run against). It is built here when the server starts rather than saved, by
// repeating the busy sample's entries with new identifiers, and it is the same
// on every start.
//
// Each repeat is restamped: every identifier in it gets a suffix of its own,
// everywhere it is said in the entry; every time in it moves back, so the
// sample spans several days; and some repeats get a 240-character title or an
// unbroken 80-character path, so every list carries both.

const (
	// longEntries is the fewest entries any list in the long sample holds.
	longEntries = 50
	// longQueueEntries is how many entries the merge queue shows waiting to
	// land. It is built from three times as many, a third of them handed back,
	// which the read model counts as having left the queue with the ones that
	// landed (readmodel.QueueEntryStanding.Finished); the queue shows the
	// first longQueueEntries of the rest, then the few that most recently left.
	longQueueEntries = 60
	longQueueBuilt   = longQueueEntries * 3
	// longQueueLeftShown is how many of the entries that left the queue it
	// shows, as the read model bounds them.
	longQueueLeftShown = 3
	// longTitle is how long a lengthened title is, in characters.
	longTitle = 240
	// longUnbroken is the fewest characters in a lengthened entry's run with
	// no space in it.
	longUnbroken = 80
	// longStep is how far back each repeat's times move, so fifty repeats
	// reach back about three days.
	longStep = 95 * time.Minute
)

// longList is one list the main page draws as rows, by the reading that
// carries it and its path there: keys joined by dots, where "[]" after a key
// steps into every entry of that list, so "blocked_groups[].entries" is the
// entries of every group.
type longList struct {
	reading string
	path    string
	least   int
}

// longLists are the lists the long sample makes long. The test beside this
// file holds every one of them to its length, and holds every list of the
// standing the page's script reads to being here or in longExempt, so a list
// the page starts drawing cannot quietly stay short.
var longLists = []longList{
	{"standing", "running", longEntries},
	{"standing", "paused_runs", longEntries},
	{"standing", "working", longEntries},
	{"standing", "not_startable", longEntries},
	{"standing", "not_startable_groups[].items", longEntries},
	{"standing", "needs_human", longEntries},
	{"standing", "admitted_items", longEntries},
	{"standing", "startable_items", longEntries},
	{"standing", "operator_decisions", longEntries},
	{"standing", "problems", longEntries},
	{"standing", "blocked_groups[].entries", longEntries},
	{"standing", "report_groups[].entries", longEntries},
	{"standing", "program_managers", longEntries},
	{"standing", "merge_queues[].entries", longQueueEntries},
	{"standing", "mcp_calls.tools", longEntries},
	{"standing", "intake_queries.queries", longEntries},
	{"standing", "raised_items.items", longEntries},
	{"throughput", "windows[].landed_items", longEntries},
}

// longExempt are the lists of the standing the page's script reads that the
// long sample leaves as the busy sample has them, each with why it is never
// long.
var longExempt = map[string]string{
	"developer_slots":             "one entry per configured developer slot, which is a handful on any machine, and the page lists only the idle ones",
	"documents_waiting_for_slot":  "said as one clause of the held-back figure's sentence, not drawn as rows",
	"documents_held":              "said as one clause of the held-back figure's sentence, not drawn as rows",
	"batch_pull_request_says":     "one sentence for each target branch, and a project has one or two",
	"team_branch_update_says":     "one sentence for each target branch, and a project has one or two",
	"waiting_for_team_merge_says": "one sentence for each target branch, and a project has one or two",
	"role_availability":           "one entry for each management role and program manager instance the project configures, a handful, and only the unavailable ones are drawn",
}

// The fixtures the long sample is built from: the busy sample, and the lists
// the busy sample does not carry taken from the samples that do.
const (
	longBase       = "standing-busy"
	longThroughput = "throughput-busy"
	longSpend      = "spend-busy"
)

var longBorrowed = []struct{ fixture, key string }{
	{"standing-decisions", "operator_decisions"},
	{"standing-queues", "merge_queues"},
	{"standing-mcp-calls", "mcp_calls"},
	{"standing-intake-queries", "intake_queries"},
	{"standing-unhandled-reports", "reports"},
	{"standing-unhandled-reports", "reports_says"},
	{"standing-unhandled-reports", "owner_interventions"},
	{"standing-unhandled-reports", "raised_items"},
}

// longEpics is the fixture the long sample's mode and open epics are taken
// from whole: epic mode with three open epics, one of them with a history as
// long as a real one gets.
const longEpics = "epics-cards"

// longSample is the long sample's three readings as JSON, and the original of
// every identifier a repeat was given, so a card opened on a repeat answers
// with the entry it repeats.
type longSample struct {
	standing   map[string]any
	throughput map[string]any
	spend      map[string]any
	aliases    map[string]string
}

func buildLong(dir string) (longSample, error) {
	sample := longSample{aliases: map[string]string{}}
	var err error
	if sample.standing, err = loadMap(dir, longBase); err != nil {
		return sample, err
	}
	for _, borrowed := range longBorrowed {
		from, err := loadMap(dir, borrowed.fixture)
		if err != nil {
			return sample, err
		}
		value, ok := from[borrowed.key]
		if !ok {
			return sample, fmt.Errorf("%s.json carries no %s for the long sample to borrow", borrowed.fixture, borrowed.key)
		}
		sample.standing[borrowed.key] = value
	}
	if sample.standing["epics"], err = loadMap(dir, longEpics); err != nil {
		return sample, err
	}
	// The runs waiting for GitHub's checks are the busy sample's runs, paused,
	// each with the words the read model gives such a wait; the runs left
	// running are all being worked on, so Running now and Waiting each draw
	// a long list of their own.
	if running, ok := sample.standing["running"].([]any); ok {
		paused := make([]any, 0, len(running))
		for _, run := range running {
			delete(run.(map[string]any), "waiting")
			copied := deepCopy(run).(map[string]any)
			copied["waiting_for_ci"] = true
			copied["waiting"] = "waiting on GitHub's checks (test) on commit 0123456789ab; since 2026-09-19 04:05 PDT"
			paused = append(paused, copied)
		}
		sample.standing["paused_runs"] = paused
	}
	if sample.throughput, err = loadMap(dir, longThroughput); err != nil {
		return sample, err
	}
	if sample.spend, err = loadMap(dir, longSpend); err != nil {
		return sample, err
	}
	readings := map[string]map[string]any{"standing": sample.standing, "throughput": sample.throughput}
	for _, list := range longLists {
		listsAt(readings[list.reading], list.path, func(parent map[string]any, key string) {
			entries, _ := parent[key].([]any)
			least := list.least
			if list.path == "merge_queues[].entries" {
				least = longQueueBuilt
			}
			parent[key] = sample.lengthen(entries, least)
		})
	}
	sample.recount()
	return sample, nil
}

// recount says the figures beside the lists as the lists now are, so a figure
// and the rows under it agree.
func (s longSample) recount() {
	s.standing["admitted"] = len(listOf(s.standing["admitted_items"]))
	s.standing["startable"] = len(listOf(s.standing["startable_items"]))
	listsAt(s.standing, "not_startable_groups[].items", func(group map[string]any, key string) {
		group["count"] = len(listOf(group[key]))
	})
	listsAt(s.standing, "blocked_groups[].entries", func(group map[string]any, key string) {
		group["count"] = len(listOf(group[key]))
	})
	listsAt(s.throughput, "windows[].landed_items", func(window map[string]any, key string) {
		window["landed"] = len(listOf(window[key]))
	})
	// A third of the merge queue is handed back. As the read model shows a
	// queue, those have left it with the ones that landed: the queue lists the
	// entries waiting to land, then the few that most recently left, and
	// counts both.
	listsAt(s.standing, "merge_queues[].entries", func(queue map[string]any, key string) {
		var waiting, left []any
		for i, entry := range listOf(queue[key]) {
			entry, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			entry["place"], entry["order"] = i+1, i+1
			if i%3 == 2 {
				entry["state"] = "handed-back"
				entry["label"] = "handed back"
				entry["why"] = "handed back to its run for repair: its candidate failed the checks; the next move is the developer's: repair the change and submit it again"
				delete(entry, "step")
				delete(entry, "step_since")
				delete(entry, "in_order")
			}
			if longLeftTheQueue[fmt.Sprint(entry["state"])] {
				left = append(left, entry)
				continue
			}
			waiting = append(waiting, entry)
		}
		waiting = waiting[:min(len(waiting), longQueueEntries)]
		queue["open"], queue["finished"] = len(waiting), len(left)
		queue["counts_says"] = fmt.Sprintf("%d waiting to land; %d left the queue", len(waiting), len(left))
		queue[key] = append(waiting, left[:min(len(left), longQueueLeftShown)]...)
	})
}

// longLeftTheQueue is the states of an entry the read model counts as having
// left its queue.
var longLeftTheQueue = map[string]bool{"landed": true, "released": true, "set-aside": true, "handed-back": true}

// lengthen repeats entries, each repeat restamped, until there are at least
// least of them. A list with no entry to repeat stays empty, and the test
// names it.
func (s longSample) lengthen(entries []any, least int) []any {
	if len(entries) == 0 {
		return entries
	}
	out := append([]any(nil), entries...)
	for repeat := 1; len(out) < least; repeat++ {
		out = append(out, s.restamp(entries[(repeat-1)%len(entries)], repeat))
	}
	return out
}

// restamp is one repeat of an entry: its identifiers suffixed wherever the
// entry says them, its times moved back, and its text lengthened where the
// repeat's number says so.
func (s longSample) restamp(entry any, repeat int) any {
	copied := deepCopy(entry)
	forgetDerivedSentences(copied)
	renames := map[string]string{}
	walkStrings(copied, func(key, value string) (string, bool) {
		if isIdentifierKey(key) && len(value) >= 6 {
			renamed := value + "." + strconv.Itoa(100+repeat)
			renames[value] = renamed
			s.aliases[renamed] = value
		}
		return value, false
	})
	replacer := identifierReplacer(renames)
	shift := -time.Duration(repeat) * longStep
	walkStrings(copied, func(key, value string) (string, bool) {
		value = replacer.Replace(value)
		if at, err := time.Parse(time.RFC3339, value); err == nil {
			return at.Add(shift).UTC().Format(time.RFC3339), true
		}
		return value, true
	})
	// The ownership registry's answer is held to the registry, so its words
	// are left as the registry says them.
	walkStringsExcept(copied, "ownership", func(key, value string) (string, bool) {
		if isTextKey(key) {
			switch repeat % 4 {
			case 1:
				return lengthenTitle(value), true
			case 3:
				return value + " " + unbroken(repeat), true
			}
		}
		return value, true
	})
	// The entry's own name, where it is named rather than identified, is
	// renamed where it stands and nowhere else, because the same words are
	// also a role or a kind elsewhere in the entry.
	if fields, ok := copied.(map[string]any); ok {
		for _, key := range []string{"agent", "tool", "query"} {
			if value, ok := fields[key].(string); ok {
				renamed := value + "-" + strconv.Itoa(repeat)
				if repeat%4 == 3 {
					renamed += "-" + unbroken(repeat)
				}
				s.aliases[renamed] = value
				fields[key] = renamed
			}
		}
	}
	return copied
}

// forgetDerivedSentences drops the sentences an attention entry derives from
// its fields, wherever one is held in value: the read model refuses an entry
// whose sentence disagrees with fields a repeat has changed, and says them
// again from the fields when it answers.
func forgetDerivedSentences(value any) {
	switch node := value.(type) {
	case map[string]any:
		if _, what := node["what"]; what {
			if _, whose := node["whose"]; whose {
				delete(node, "what")
				delete(node, "whose")
				delete(node, "label")
			}
		}
		for _, v := range node {
			forgetDerivedSentences(v)
		}
	case []any:
		for _, v := range node {
			forgetDerivedSentences(v)
		}
	}
}

// isIdentifierKey is a key whose value names a thing the page may open or
// tell apart from another, which a repeat renames everywhere it says it. The
// product is the one thing so keyed that every repeat shares, and its name is
// inside every work item's.
func isIdentifierKey(key string) bool {
	return key == "id" || (strings.HasSuffix(key, "_id") && key != "product_id")
}

// isTextKey is a key whose value is prose a person reads in a row.
func isTextKey(key string) bool {
	switch key {
	case "title", "says", "does", "why", "detail", "text", "unresolved", "question", "causes":
		return true
	}
	return false
}

func identifierReplacer(renames map[string]string) *strings.Replacer {
	olds := make([]string, 0, len(renames))
	for old := range renames {
		olds = append(olds, old)
	}
	// The longest first, so an identifier that begins with another is renamed
	// whole rather than in part.
	sort.Slice(olds, func(i, j int) bool {
		if len(olds[i]) != len(olds[j]) {
			return len(olds[i]) > len(olds[j])
		}
		return olds[i] < olds[j]
	})
	pairs := make([]string, 0, 2*len(olds))
	for _, old := range olds {
		pairs = append(pairs, old, renames[old])
	}
	return strings.NewReplacer(pairs...)
}

// lengthenTitle makes value exactly longTitle characters, in words.
func lengthenTitle(value string) string {
	const more = " and then the same thing said again at the length the longest real titles reach, so a row has to wrap or shorten it"
	text := []rune(value)
	for len(text) < longTitle {
		text = append(text, []rune(more)...)
	}
	return string(text[:longTitle])
}

// unbroken is a path with no space in it, at least longUnbroken characters,
// as a row shows an identifier or a file it names.
func unbroken(repeat int) string {
	return fmt.Sprintf("internal/dashboard/fixtureserver/long-sample/an-unbroken-path-with-no-space-anywhere-in-it/repeat-%03d.go", repeat)
}

// walkStrings calls visit with every string in value and the key it is held
// under, or the key of the list it is in, and keeps what visit returns where
// it says to.
func walkStrings(value any, visit func(key, value string) (string, bool)) {
	walkStringsExcept(value, "", visit)
}

// walkStringsExcept is walkStrings leaving out whatever is held under the key
// except.
func walkStringsExcept(value any, except string, visit func(key, value string) (string, bool)) {
	var walk func(key string, value any) any
	walk = func(key string, value any) any {
		switch node := value.(type) {
		case map[string]any:
			for k, v := range node {
				if except != "" && k == except {
					continue
				}
				node[k] = walk(k, v)
			}
		case []any:
			for i, v := range node {
				node[i] = walk(key, v)
			}
		case string:
			if changed, keep := visit(key, node); keep {
				return changed
			}
		}
		return value
	}
	walk("", value)
}

// listsAt calls at with every map and key the path reaches.
func listsAt(root map[string]any, path string, at func(parent map[string]any, key string)) {
	steps := strings.Split(path, ".")
	var reach func(node map[string]any, steps []string)
	reach = func(node map[string]any, steps []string) {
		step := steps[0]
		if len(steps) == 1 {
			at(node, step)
			return
		}
		key, every := strings.CutSuffix(step, "[]")
		if !every {
			if next, ok := node[key].(map[string]any); ok {
				reach(next, steps[1:])
			}
			return
		}
		for _, entry := range listOf(node[key]) {
			if next, ok := entry.(map[string]any); ok {
				reach(next, steps[1:])
			}
		}
	}
	reach(root, steps)
}

func listOf(value any) []any {
	list, _ := value.([]any)
	return list
}

func loadMap(dir, name string) (map[string]any, error) {
	body, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return nil, err
	}
	var into map[string]any
	if err := json.Unmarshal(body, &into); err != nil {
		return nil, fmt.Errorf("%s.json: %w", name, err)
	}
	return into, nil
}

func deepCopy(value any) any {
	body, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	var copied any
	if err := json.Unmarshal(body, &copied); err != nil {
		panic(err)
	}
	return copied
}

// decode reads one of the long sample's readings into the read model's own
// type. The fixtures it is built from are held to that type's shape by the
// dashboard's page test.
func decode(reading map[string]any, into any) error {
	body, err := json.Marshal(reading)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, into)
}
