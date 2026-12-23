package runstate

import (
	"testing"
	"time"
)

// The reading for a caller holding the item's triage record and no run store
// answers as the item's record alone answered before decisions were kept on
// run records: a run nothing is decided about carries the item's outstanding
// grant and nothing decided, and a decision naming no run is still returned for
// the item, as the record keeps it.
func TestTheReadingWithoutAStoreAnswersAsTheItemRecordDid(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	counters := TriageCounters{
		RepairGrants: 1, CommittedRounds: 2,
		Decisions: []TriageDecision{
			{Decision: TriageDecisionRepair, RunID: "", DecidedAt: at},
			{Decision: TriageDecisionRerun, RunID: "run-decided", DecidedAt: at.Add(time.Minute)},
		},
	}
	undecided := State{RunID: "run-undecided", WorkItemID: "item"}
	standing, found := StandingAboutRunIn(undecided, counters, at)
	if found || standing.Rule != counters.StandingOf(undecided) {
		t.Fatalf("StandingAboutRunIn() = %#v, %t, want nothing found and the item record's figures %#v", standing.Rule, found, counters.StandingOf(undecided))
	}
	decided := State{RunID: "run-decided", WorkItemID: "item"}
	if standing, found := StandingAboutRunIn(decided, counters, at); !found || standing.Rule != counters.StandingOf(decided) || standing.TriageDecision() != counters.Decisions[1] {
		t.Fatalf("StandingAboutRunIn() = %#v, %t, want the item record's re-run whole", standing, found)
	}
	all := StandingAboutItemIn("item", nil, counters, at)
	if len(all) != 2 || all[0].TriageDecision() != counters.Decisions[0] || all[1].RunID() != "run-decided" {
		t.Fatalf("StandingAboutItemIn() = %#v, want the decision naming no run and the re-run, oldest first", all)
	}
	if latest, found := LatestStanding(all); !found || latest.TriageDecision() != counters.Decisions[1] {
		t.Fatalf("LatestStanding() = %#v, %t, want the re-run", latest, found)
	}
}
