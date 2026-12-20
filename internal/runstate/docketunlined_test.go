package runstate

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// Escalations, runs that died before they took their item, stuck publications
// and merge disagreements are found from their run records with no line on the
// docket (docs/designs/stopped-runs-design.md, finding escalations, start
// failures and publications without their lines).

// classesOf is the kinds of entry listed for one run, in listing order.
func classesOf(listed []triage.Entry, runID string) []triage.Class {
	var classes []triage.Class
	for _, entry := range listed {
		if entry.RunID == runID {
			classes = append(classes, entry.Class)
		}
	}
	return classes
}

// An escalation raised by a developer or by a reviewer, and a run that died
// before it took its item, are each marked whatever was kept, named by the
// index, listed with no line, and listed as the kind they are. None of them is
// a stop RecordStoppedRun writes a stopped-run line for.
func TestAnEscalationOrAStartFailureIsMarkedWhateverWasKept(t *testing.T) {
	t.Parallel()
	escalated := func(adjust func(*State)) func(*testing.T, time.Time) *listedRun {
		return func(t *testing.T, at time.Time) *listedRun {
			run := newListedRun(t)
			ended := run.state
			ended.Status, ended.Phase, ended.StopClass = StatusSucceeded, PhaseComplete, StopEscalated
			ended.Blocker, ended.CheckFailure = "", nil
			ended.UpdatedAt, ended.CompletedAt = at, &at
			nothingMade(&ended)
			adjust(&ended)
			if err := run.runs.Save(ended); err != nil {
				t.Fatalf("Save() of the escalation error = %v", err)
			}
			run.state = reload(t, run.runs, run.state.RunID)
			return run
		}
	}
	byDeveloper := func(s *State) { s.LandingOutcome, s.LandingReason = LandingEscalate, escalationReason }
	for name, test := range map[string]struct {
		end  func(*testing.T, time.Time) *listedRun
		want []triage.Class
	}{
		"an escalation raised by a developer": {end: escalated(byDeveloper), want: []triage.Class{triage.ClassEscalation}},
		"an escalation raised by a reviewer": {end: escalated(func(s *State) {
			s.ReviewDecision, s.ReviewSummary = ReviewEscalate, escalationReason
		}), want: []triage.Class{triage.ClassEscalation}},
		"an escalation carrying a blocker": {end: escalated(func(s *State) {
			byDeveloper(s)
			s.Blocker = "Yoyodyne raised this item: " + escalationReason
		}), want: []triage.Class{triage.ClassStoppedRun, triage.ClassEscalation}},
		"a run that died before it took its item": {end: newUnstartedRun, want: []triage.Class{triage.ClassUnstartedRun}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
			run := test.end(t, at)
			stop, stopped := run.state.LatestStop()
			if !stopped || !stop.Listed || stop.Kept {
				t.Fatalf("stops = %+v, want one marked stop that kept nothing", run.state.Stops)
			}
			if !run.state.StopGoesOnTheList(false) || run.state.StopListedAsStoppedRun(false) || run.state.StopListedAsStoppedRun(true) {
				t.Fatal("the stop must be on the list and never a stopped-run line's, whatever was kept")
			}
			if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); !entry.ListedStops {
				t.Fatalf("index entry = %+v, want it named for a listed stop", entry)
			}
			listed := run.list(t, at.Add(time.Hour))
			if got := classesOf(listed, run.state.RunID); len(listed) != len(test.want) || !slices.Equal(sortedClasses(got), sortedClasses(test.want)) {
				t.Fatalf("listed = %+v, want the kinds %v", listed, test.want)
			}
			for _, entry := range listed {
				if err := entry.Validate(); err != nil || entry.Stop == nil || !entry.Stop.StoppedAt.Equal(at) {
					t.Fatalf("entry %+v (valid: %v), want a valid entry for the stop at %s", entry, err, at)
				}
			}
		})
	}
}

func sortedClasses(classes []triage.Class) []triage.Class {
	sorted := slices.Clone(classes)
	slices.Sort(sorted)
	return sorted
}

// recordedOnly leaves the publication unfinished on the record's own account
// with no stop: the run succeeded and recorded that the forge dropped its merge.
func recordedOnly(state *State) {
	state.Status = StatusSucceeded
	state.PublishFailure = publishedFailure
}

// A publication waiting on the forge, with no line, is named by the index from
// the moment its run ends, and listed once it has waited the configured age and
// not before, dated when its run ended.
func TestAStuckPublicationWithNoLineIsListedOnceItsAgePasses(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	run := newPublishedRun(t, ended, waiting)
	if len(run.state.Stops) != 0 {
		t.Fatalf("stops = %+v, want none: a publication waiting on the forge is no stop", run.state.Stops)
	}
	if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); !entry.Publication || entry.ListedStops {
		t.Fatalf("index entry = %+v, want it named for its publication alone", entry)
	}
	docket := run.docket.WithStuckMergeAge(publishedAge)
	early, err := docket.WithClock(func() time.Time { return ended.Add(publishedAge - time.Minute) }).List()
	if err != nil || len(early) != 0 {
		t.Fatalf("List() before the age passed = %+v, %v; want nothing", early, err)
	}
	listed, err := docket.WithClock(func() time.Time { return ended.Add(publishedAge) }).List()
	if err != nil || len(listed) != 1 {
		t.Fatalf("List() once the age passed = %+v, %v; want the publication", listed, err)
	}
	if entry := listed[0]; entry.Class != triage.ClassPublication || entry.Key != triage.PublicationKey(run.state.RunID, publishedNumber) ||
		!entry.RecordedAt.Equal(ended) || entry.Validate() != nil {
		t.Fatalf("entry = %+v, want the publication keyed to its request and dated when the run ended", entry)
	}
}

// A publication the record already says is stuck, and a merge whose record and
// target branch disagree, are each listed with no line, at once, dated as the
// docket's build dates them.
func TestARecordedStuckPublicationAndADisagreementAreListedWithNoLine(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	found := ended.Add(3 * time.Hour)
	for name, test := range map[string]struct {
		adjust func(*State)
		key    func(string) string
		at     time.Time
	}{
		"a recorded stuck publication": {adjust: recordedOnly, key: func(run string) string { return triage.PublicationKey(run, publishedNumber) }, at: ended},
		"a merge disagreement":         {adjust: disagreeing(found), key: func(run string) string { return triage.DisagreementKey(run, publishedNumber) }, at: found},
	} {
		run := newPublishedRun(t, ended, test.adjust)
		if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); !entry.Publication || entry.ListedStops {
			t.Fatalf("%s: index entry = %+v, want it named for its publication alone", name, entry)
		}
		listed, err := run.docket.WithClock(func() time.Time { return found.Add(time.Minute) }).List()
		if err != nil || len(listed) != 1 {
			t.Fatalf("%s: List() = %+v, %v; want the publication", name, listed, err)
		}
		if entry := listed[0]; entry.Class != triage.ClassPublication || entry.Key != test.key(run.state.RunID) ||
			!entry.RecordedAt.Equal(test.at) || entry.Validate() != nil {
			t.Fatalf("%s: entry = %+v, want the publication keyed %s and dated %s", name, entry, test.key(run.state.RunID), test.at)
		}
	}
}

// A publication whose merge is confirmed leaves the index field and the list.
func TestAConfirmedMergeLeavesTheFieldAndTheList(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	run := newPublishedRun(t, ended, waiting)
	docket := run.docket.WithStuckMergeAge(publishedAge).WithClock(func() time.Time { return ended.Add(2 * publishedAge) })
	if listed, err := docket.List(); err != nil || len(listed) != 1 {
		t.Fatalf("List() before the merge = %+v, %v; want the publication", listed, err)
	}
	merged := run.state
	merged.PullRequest.MergeQueued, merged.PullRequest.Merged, merged.PullRequest.State = false, true, "MERGED"
	merged.PullRequest.MergeCommit = strings.Repeat("c", 40)
	if err := run.runs.Save(merged); err != nil {
		t.Fatalf("Save() of the merge error = %v", err)
	}
	if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); entry.Publication {
		t.Fatalf("index entry = %+v, want the field cleared once the merge is confirmed", entry)
	}
	if listed, err := docket.List(); err != nil || len(listed) != 0 {
		t.Fatalf("List() after the merge = %+v, %v; want nothing", listed, err)
	}
	named, cleared := runIndexEntry{Publication: true}, runIndexEntry{}
	if !named.covers(cleared) || cleared.covers(named) || !cleared.widened(named).Publication {
		t.Fatal("the field is kept as InFlight is: wider during a write, so an entry naming it covers one that does not")
	}
}

// An index in the format before the field is rebuilt with the field set, and
// the run's publication is listed.
func TestAnIndexFromBeforeThePublicationFieldIsRebuiltWithIt(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	run := newPublishedRun(t, ended, recordedOnly)
	old, err := json.Marshal(map[string]any{
		"version": runIndexVersion - 1,
		"runs":    map[string]any{run.state.RunID: map[string]any{"item": run.state.WorkItemID, "status": string(run.state.Status)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(run.runs.runIndexPath(), old, 0o600); err != nil {
		t.Fatal(err)
	}
	listed, err := run.docket.WithClock(func() time.Time { return ended.Add(time.Hour) }).List()
	if err != nil || len(listed) != 1 || listed[0].Class != triage.ClassPublication {
		t.Fatalf("List() = %+v, %v; want the publication", listed, err)
	}
	if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); !entry.Publication {
		t.Fatalf("the rebuilt index entry = %+v, want it named for its publication", entry)
	}
}

// A run found by a line, by its marked stop and by its publication is read once
// and listed once: one stopped run and one publication.
func TestARunFoundAllThreeWaysIsListedOnce(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	for _, lined := range []bool{false, true} {
		run := newPublishedRun(t, ended, stuck)
		if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); !entry.Publication || !entry.ListedStops {
			t.Fatalf("lined %t: index entry = %+v, want it named both ways", lined, entry)
		}
		if lined {
			run.name(t, ended.Add(time.Minute))
		}
		listed, err := run.docket.WithClock(func() time.Time { return ended.Add(time.Hour) }).List()
		if err != nil {
			t.Fatalf("lined %t: List() error = %v", lined, err)
		}
		if got := sortedClasses(classesOf(listed, run.state.RunID)); len(listed) != 2 ||
			!slices.Equal(got, sortedClasses([]triage.Class{triage.ClassStoppedRun, triage.ClassPublication})) {
			t.Fatalf("lined %t: listed = %+v, want one stopped run and one publication", lined, listed)
		}
	}
}

// A run the index names for its publication alone whose record will not read
// is listed as unreadable rather than dropped, while the index holds it and
// after a rebuild.
func TestAnUnreadableRunNamedForItsPublicationIsListedUnreadable(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	for _, rebuilt := range []bool{false, true} {
		run := newPublishedRun(t, ended, recordedOnly)
		path, err := run.runs.statePath(run.state.RunID)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var record map[string]any
		if err := json.Unmarshal(encoded, &record); err != nil {
			t.Fatal(err)
		}
		record["product_id"] = ""
		if encoded, err = json.Marshal(record); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, encoded, 0o600); err != nil {
			t.Fatal(err)
		}
		if rebuilt {
			if err := run.runs.RebuildRunIndex(); err != nil {
				t.Fatalf("RebuildRunIndex() error = %v", err)
			}
		}
		listed, err := run.docket.WithClock(func() time.Time { return ended.Add(time.Hour) }).List()
		if err != nil || len(listed) != 1 {
			t.Fatalf("rebuilt %t: List() = %+v, %v; want one entry", rebuilt, listed, err)
		}
		if entry := listed[0]; !strings.Contains(entry.RunUnreadable, run.state.RunID) || !strings.Contains(entry.StopUnrecorded, "publication") ||
			entry.WorkItemID != run.state.WorkItemID || entry.Validate() != nil {
			t.Fatalf("rebuilt %t: entry = %+v (valid: %v), want one saying the record and its publication could not be read", rebuilt, entry, entry.Validate())
		}
	}
}
