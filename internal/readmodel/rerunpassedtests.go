package readmodel

// Tests that failed and then passed when the check ran them once more.
//
// A check whose failure is confined to tests the change does not touch runs
// those tests once more, and if they pass the check counts as passed and
// nothing stops (docs/history/designs/recoverable-and-terminal-failures.md,
// "Nothing is hidden"). Each run records that on itself only
// (runstate.UntouchedRerun), so the same test doing it on run after run is
// seen nowhere. This reads every rerun that passed from the runs' own records
// and counts, for each test, how often it has done so and when it last did.
//
// A test it has happened to three times within seven days is an entry on the
// attention line, and so in the problems section, the development manager's,
// until seven days pass without it happening again. The seven days are counted
// in spells: a sighting more than seven days after the one before starts a new
// spell, and only the spell still going counts, so a test that recurs once
// after a quiet week is not shown on the strength of an older spell.
//
// The design also ends the entry when a fix for the test lands. Nothing yet
// records a fix as being for a named test, so that end is not built: the entry
// ends only on the seven quiet days.
//
// None of this touches the hold on new work: a rerun that passed stopped no
// run, so the hold, which counts stopped runs, never sees one.

import (
	"fmt"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	// RerunPassedTestTimes is how many times a test has to fail and then pass
	// on its rerun within RerunPassedTestWindow before the attention line says
	// so.
	RerunPassedTestTimes = 3
	// RerunPassedTestWindow is both the span those times must fall within and
	// how long the test has to go without doing it again for the entry to end.
	RerunPassedTestWindow = 7 * 24 * time.Hour
)

// RerunPassedTest is one test that failed and then passed on its rerun, as the
// runs' kept records hold it.
type RerunPassedTest struct {
	Name string `json:"name"`
	File string `json:"file"`
	// Times is how many times, across every run record kept, it failed and then
	// passed on its rerun; LastAt is when the latest of those reruns ended, and
	// LastRunID the run it was on.
	Times     int       `json:"times"`
	LastAt    time.Time `json:"last_at"`
	LastRunID string    `json:"last_run_id"`
	// Spell is how many of those times fall in the spell still going, which
	// began at SpellSince: each one within seven days of the one before, and the
	// latest within seven days of the reading. Both are zero where no spell is
	// going.
	Spell      int        `json:"spell"`
	SpellSince *time.Time `json:"spell_since,omitempty"`
	// Recurring is whether the spell still going holds RerunPassedTestTimes
	// times within RerunPassedTestWindow, which is what puts the test on the
	// attention line.
	Recurring bool `json:"recurring"`
}

// spellStart is when the spell still going began, or the zero time.
func (r RerunPassedTest) spellStart() time.Time {
	if r.SpellSince == nil {
		return time.Time{}
	}
	return *r.SpellSince
}

// Says is the entry as a sentence: the test, its file, how many times, since
// when, and the last time, in the operator's local time with the zone named.
func (r RerunPassedTest) Says() string {
	return fmt.Sprintf("the test %s in %s failed and then passed only when run again %d times since %s, the last at %s",
		r.Name, r.File, r.Spell, localMoment(r.spellStart()), localMoment(r.LastAt))
}

// RerunPassedTestsOf counts, from the runs' records, every test that failed and
// then passed on its rerun, as of now. Each test is known by its name and its
// file together, and each passed rerun naming it is one time, at the moment the
// rerun ended. The result is in file and then name order.
func RerunPassedTestsOf(states []runstate.State, now time.Time) []RerunPassedTest {
	type key struct{ name, file string }
	type sighting struct {
		at    time.Time
		runID string
	}
	seen := map[key][]sighting{}
	for _, state := range states {
		for _, rerun := range state.UntouchedReruns {
			if rerun.Outcome != runstate.UntouchedRerunPassed || rerun.EndedAt == nil {
				continue
			}
			for _, test := range rerun.Tests {
				k := key{name: test.Name, file: test.File}
				seen[k] = append(seen[k], sighting{at: *rerun.EndedAt, runID: state.RunID})
			}
		}
	}
	tests := make([]RerunPassedTest, 0, len(seen))
	for k, sightings := range seen {
		sort.SliceStable(sightings, func(i, j int) bool { return sightings[i].at.Before(sightings[j].at) })
		last := sightings[len(sightings)-1]
		test := RerunPassedTest{Name: k.name, File: k.file, Times: len(sightings), LastAt: last.at, LastRunID: last.runID}
		if now.Sub(last.at) < RerunPassedTestWindow {
			start := len(sightings) - 1
			for start > 0 && sightings[start].at.Sub(sightings[start-1].at) < RerunPassedTestWindow {
				start--
			}
			spell := sightings[start:]
			since := spell[0].at
			test.Spell, test.SpellSince = len(spell), &since
			for index := 0; index+RerunPassedTestTimes-1 < len(spell); index++ {
				if spell[index+RerunPassedTestTimes-1].at.Sub(spell[index].at) < RerunPassedTestWindow {
					test.Recurring = true
					break
				}
			}
		}
		tests = append(tests, test)
	}
	sort.Slice(tests, func(i, j int) bool {
		if tests[i].File != tests[j].File {
			return tests[i].File < tests[j].File
		}
		return tests[i].Name < tests[j].Name
	})
	return tests
}

// rerunPassedTestAttention is a test that keeps passing only on its rerun, as
// the attention line carries it; the ownership registry makes it the
// development manager's (ownership.KindRerunPassedTest).
func rerunPassedTestAttention(test RerunPassedTest) Attention {
	return resolved(Attention{Kind: AttentionRerunPassedTest, ID: test.Name + " (" + test.File + ")", RerunPassedTest: &test})
}
