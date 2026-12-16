package dashboard

// One time format (docs/designs/dashboard-design.md, under "Rules for the
// page"): every moment
// the read model writes into a sentence is in the reader's local zone with the
// zone named. These tests hold every saved sample to it, in both places the
// read model's sentences reach a person: the words each sample carries, which
// the page prints as they are, and `yoyo status`'s rendering of each standing
// and summary.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// clockTime is a time of day, "14:05" or "14:05:09", with what follows it: an
// AM or PM, then the zone, written as letters or as an offset. A time of day
// in a sentence is a moment, so it has to carry a zone, and the zone has to be
// the reader's rather than UTC.
var clockTime = regexp.MustCompile(`\d{1,2}:\d{2}(?::\d{2}(?:\.\d+)?)?(\s?[AaPp]\.?[Mm]\.?)?(Z|\s?(?:[A-Z]{2,5}|[+-]\d{2}:?\d{2})\b)?`)

// momentFaults names every moment in text that is written in UTC or without
// its zone.
func momentFaults(text string) []string {
	var faults []string
	for _, match := range clockTime.FindAllStringSubmatchIndex(text, -1) {
		said := text[match[0]:match[1]]
		zone := ""
		if match[4] >= 0 {
			zone = strings.TrimSpace(text[match[4]:match[5]])
		}
		switch zone {
		case "":
			faults = append(faults, "without its zone: "+said+" in "+excerpt(text, match[0], match[1]))
		case "Z", "UTC", "GMT", "+00:00", "+0000":
			faults = append(faults, "in UTC: "+said+" in "+excerpt(text, match[0], match[1]))
		}
	}
	return faults
}

// excerpt is the words around text[start:end], quoted, cut only between
// characters.
func excerpt(text string, start, end int) string {
	from, to := max(0, start-40), min(len(text), end+20)
	for from > 0 && !utf8.RuneStart(text[from]) {
		from--
	}
	for to < len(text) && !utf8.RuneStart(text[to]) {
		to++
	}
	return strconv.Quote(text[from:to])
}

// sampleNames is every saved sample of one kind, by its file name without
// the extension.
func sampleNames(t *testing.T, prefix string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join("testdata", "fixtures"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".json")
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") && strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatalf("no saved sample is named %s*", prefix)
	}
	return names
}

// The words every saved sample carries say each moment in the reader's zone
// with the zone named. The tests run in the samples' zone, Pacific time
// (zone_test.go), so a moment written in UTC cannot pass for the reader's own. A field that holds a time as data, which the page
// formats itself, is not words and is left to the page; so is an identifier,
// one token with no space in it, such as a record's key that carries the
// moment it was made ("amendments:task@2026-12-03T18:00:00Z").
func TestNoSampleSaysAMomentInUTCOrWithoutItsZone(t *testing.T) {
	for _, name := range sampleNames(t, "") {
		var reading any
		if err := json.Unmarshal(fixture(t, name), &reading); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var faults []string
		walkWords(reading, "", func(path, words string) {
			if _, err := time.Parse(time.RFC3339Nano, words); err == nil {
				return
			}
			if !strings.ContainsFunc(strings.TrimSpace(words), unicode.IsSpace) {
				return
			}
			for _, fault := range momentFaults(words) {
				faults = append(faults, path+": "+fault)
			}
		})
		for _, fault := range faults {
			t.Errorf("sample %s says a moment %s", name, fault)
		}
	}
}

// `yoyo status` prints each saved standing and summary with every moment in
// the reader's zone with the zone named, as the page does.
func TestYoyoStatusSaysNoMomentInUTCOrWithoutItsZone(t *testing.T) {
	for _, name := range sampleNames(t, "standing-") {
		var standing readmodel.Standing
		if err := json.Unmarshal(fixture(t, name), &standing); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, fault := range momentFaults(renderStatus(standing)) {
			t.Errorf("yoyo status on sample %s says a moment %s", name, fault)
		}
	}
	for _, name := range sampleNames(t, "summary-") {
		var summary readmodel.OwnerSummary
		if err := json.Unmarshal(fixture(t, name), &summary); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, fault := range momentFaults(summary.Render(true)) {
			t.Errorf("yoyo status on sample %s says a moment %s", name, fault)
		}
	}
}

// renderStatus is the standing as `yoyo status` prints it under its summary
// (printStanding in internal/cli/status.go).
func renderStatus(standing readmodel.Standing) string {
	return standing.RenderBanner() + standing.RenderLines() + standing.RenderBlocked(true) + standing.RenderReports() +
		standing.RenderEpics() + standing.RenderLandingHolds() + standing.RenderUsageWindows() + standing.RenderOwnerInterventions() +
		standing.RenderProgramManagers() + standing.RenderConversationPasses() + standing.RenderMergeQueues() + standing.RenderMCPCalls() +
		standing.RenderIntakeQueries() + standing.RenderMainChecks() + standing.RenderServices() + standing.RenderTrackerReach()
}

// walkWords calls said with every string in a decoded JSON value and the path
// to it.
func walkWords(value any, path string, said func(path, words string)) {
	switch value := value.(type) {
	case string:
		said(path, value)
	case []any:
		for _, item := range value {
			walkWords(item, path+"[]", said)
		}
	case map[string]any:
		for key, item := range value {
			walkWords(item, path+"."+key, said)
		}
	}
}

// The check itself tells a moment in the reader's zone from one in UTC or
// with no zone, so a sample passing it means something.
func TestMomentFaultsTellAZonedMomentFromOneWithout(t *testing.T) {
	for _, text := range []string{
		"since 2026-12-03 14:05 PST",
		"at 14:05 PST, 3 minutes ago",
		"Dec 2, 2:05 PM PST",
		"last read 09:15 -08:00",
		"a wait of 1h05m",
		"ratio 3 to 4",
	} {
		if faults := momentFaults(text); len(faults) != 0 {
			t.Errorf("momentFaults(%q) = %q, want none", text, faults)
		}
	}
	for _, text := range []string{
		"since 2026-12-03 22:05 UTC",
		"since 2026-12-03T22:05:00Z",
		"at 14:05:09",
		"recorded at 22:05 GMT",
		"from 14:05 until later",
	} {
		if faults := momentFaults(text); len(faults) != 1 {
			t.Errorf("momentFaults(%q) = %q, want one", text, faults)
		}
	}
}

// The provider outage sentence the saved summaries carry is the one the run
// records write (runstate.ProviderOutage.Says), so a sample cannot keep a
// moment the code no longer writes, or say one the code does not.
func TestTheSummariesSayTheProviderOutageAsTheRunRecordsWriteIt(t *testing.T) {
	outage := runstate.ProviderOutage{Cause: domain.ProviderUnauthenticated, Since: time.Date(2026, 10, 26, 1, 0, 0, 0, time.UTC)}
	said := outage.Says()
	for _, name := range []string{"summary-busy", "summary-decisions", "summary-stopped", "summary-week"} {
		if !strings.Contains(string(fixture(t, name)), said) {
			t.Errorf("sample %s does not carry the provider outage as the run records write it: %q", name, said)
		}
	}
}

// The sweep of the read model's sentences (yoyodyne-0cef) has one saved sample,
// standing-moments, carrying a sentence from each swept file whose sentence
// reaches `yoyo status` or the page, so the two tests above read each of them.
// Each sentence is checked against what its record says now: an attention
// entry's words are held to its record when the sample is read back, the
// dispatch wait is said by its own Says, and the held item's reason is held to
// the hold code by readmodel's TestTheMomentsSampleSaysARefusedCarryOutAsTheHoldsWriteIt.
// A sentence that went back to UTC therefore fails here or there, not silently.
// The swept silence.go sentence, the scheduler's last word, is not in the
// standing: it is recorded on a stall, and `yoyo status` prints it under the
// stall, so its sample is stalls-moments (TestYoyoStatusSaysEachStallInTheReadersZone).
// The swept claims.go sentence goes only to the record of a released claim,
// which neither status nor the page shows; readmodel's
// TestSentencesSayTheirMomentsInTheLocalZone holds it.
func TestTheMomentsSampleCarriesASentenceFromEverySweptFile(t *testing.T) {
	var standing readmodel.Standing
	strict(t, "standing-moments", fixture(t, "standing-moments"), &standing)
	said := renderStatus(standing)

	found := map[string]string{}
	for _, entry := range append(append([]readmodel.Attention{}, standing.NeedsHuman...), standing.FactoryProblems...) {
		switch {
		case entry.Kind == readmodel.AttentionFailingTask && entry.FailingTask != nil && !entry.FailingTask.ProductPass:
			found["failingtasks.go"] = entry.What()
		case entry.Kind == readmodel.AttentionOperatorAction && strings.HasPrefix(entry.ID, readmodel.AmendmentBatchKeyPrefix):
			found["amendments.go"] = entry.What()
		case entry.Kind == readmodel.AttentionLaneHumanBlock:
			found["laneopening.go"] = entry.What()
		case entry.Kind == readmodel.AttentionUntracedPass:
			found["untracedpasses.go"] = entry.What()
		case entry.Kind == readmodel.AttentionTrackerUnanswered:
			found["trackerlisting.go"] = entry.What()
		case entry.Kind == readmodel.AttentionStall && entry.Stall != nil && entry.Stall.Reason == readmodel.ReasonDivergedTarget:
			found["divergedtarget.go"] = entry.What()
		}
	}
	if len(standing.Dispatching) > 0 {
		found["dispatchwait.go"] = standing.Dispatching[0].Says()
	}
	for _, refused := range standing.NotStartable {
		if strings.Contains(refused.Reason, "the harness tried to carry out the") {
			found["holds.go"] = refused.Reason
		}
	}
	for _, file := range []string{"amendments.go", "dispatchwait.go", "divergedtarget.go", "failingtasks.go", "holds.go", "laneopening.go", "trackerlisting.go", "untracedpasses.go"} {
		sentence, ok := found[file]
		if !ok {
			t.Errorf("standing-moments carries no sentence from %s", file)
			continue
		}
		if faults := momentFaults(sentence); len(faults) != 0 || !strings.Contains(sentence, " PST") {
			t.Errorf("the sentence from %s does not say its moment in Pacific time with the zone named: %q", file, sentence)
		}
		// The factory problems are printed apart from these lines, so the
		// failing task is held by the words test alone.
		if file != "failingtasks.go" && !strings.Contains(said, sentence) {
			t.Errorf("yoyo status on standing-moments does not print the sentence from %s: %q", file, sentence)
		}
	}
}

// stallSample is one stall of the saved sample stalls-moments, beside the watch
// sessions whose last word the stall records.
type stallSample struct {
	Stall    runstate.StallEvent        `json:"stall"`
	Sessions []runstate.WatchTransition `json:"sessions"`
}

// `yoyo status` prints each recorded stall (readmodel.RenderStalls) with its
// moments, and the scheduler's last word under it, in the reader's zone with the
// zone named. Each last word the sample carries is held to what
// readmodel.LastWord writes now from the sessions beside it, so a last word that
// went back to UTC fails here rather than keeping its old wording in the sample.
func TestYoyoStatusSaysEachStallInTheReadersZone(t *testing.T) {
	var samples []stallSample
	strict(t, "stalls-moments", fixture(t, "stalls-moments"), &samples)
	var open, closed bool
	events := make([]runstate.StallEvent, 0, len(samples))
	for _, sample := range samples {
		if want := readmodel.LastWord(sample.Sessions); sample.Stall.Chooser != want {
			t.Errorf("stall %s carries the last word %q, and LastWord writes %q from its sessions", sample.Stall.EventID, sample.Stall.Chooser, want)
		}
		open = open || sample.Stall.Open()
		closed = closed || !sample.Stall.Open()
		events = append(events, sample.Stall)
	}
	if !open || !closed {
		t.Fatal("stalls-moments carries no standing stall or no cleared one, so one of the two lines status prints goes unread")
	}
	said := readmodel.RenderStalls(events, len(events))
	for _, sample := range samples {
		if !strings.Contains(said, sample.Stall.Chooser) {
			t.Errorf("status does not print the last word of stall %s:\n%s", sample.Stall.EventID, said)
		}
	}
	if !strings.Contains(said, " PST") {
		t.Errorf("status says no moment of the sample's stalls in Pacific time:\n%s", said)
	}
	for _, fault := range momentFaults(said) {
		t.Errorf("yoyo status on sample stalls-moments says a moment %s", fault)
	}
}
