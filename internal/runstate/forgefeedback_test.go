package runstate

import (
	"testing"
	"time"
)

// A piece of feedback counts as handled only once its own identifier is
// recorded: one recorded later than another piece never hides it, whether it is
// older, in the same second, or newer (yoyodyne-r5gkq).
func TestFeedbackIsHandledByItsIdentifierAlone(t *testing.T) {
	at := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	newer := ForgeFeedbackItem{ID: FeedbackID("comment", 2), Kind: FeedbackComment, Author: "grace", At: at.Add(time.Second)}
	older := ForgeFeedbackItem{ID: FeedbackID("review", 1), Kind: FeedbackChangesRequested, Author: "ada", At: at}
	same := ForgeFeedbackItem{ID: FeedbackID("line-comment", 3), Kind: FeedbackLineComment, Author: "linus", At: at.Add(time.Second)}
	var record *PullRequestFeedback
	if record.Handled(older) || record.IsCarried(older) {
		t.Fatal("feedback nothing read was handled")
	}
	record = &PullRequestFeedback{}
	record.Act([]ForgeFeedbackItem{newer})
	if !record.Handled(newer) || record.Handled(older) || record.Handled(same) {
		t.Fatalf("record %#v, want only the newer comment handled", record)
	}
	record.Act([]ForgeFeedbackItem{older, same, older})
	if !record.Handled(older) || !record.Handled(same) || len(record.Acted) != 3 {
		t.Fatalf("record %#v, want each piece handled once", record)
	}
	if err := record.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
}

// A record an earlier build wrote with a time mark counts as handled only the
// identifiers it kept at that mark: a change request older than the mark that
// the earlier build never saw is not hidden by it (yoyodyne-r5gkq). The first
// write adopts those identifiers and drops the mark.
func TestATimeMarkAnEarlierBuildWroteHidesNothingAndIsDroppedOnTheNextWrite(t *testing.T) {
	at := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	marked := ForgeFeedbackItem{ID: FeedbackID("comment", 1), Kind: FeedbackComment, Author: "ada", At: at}
	unseen := ForgeFeedbackItem{ID: FeedbackID("review", 3), Kind: FeedbackChangesRequested, Author: "grace", At: at.Add(-time.Minute), Body: "rename it"}
	earlier := func() *PullRequestFeedback {
		return &PullRequestFeedback{Through: &at, ThroughIDs: []string{marked.ID}}
	}
	if record := earlier(); !record.Handled(marked) || record.Handled(unseen) {
		t.Fatalf("record %#v, want the marked piece handled and the older change request not", record)
	}

	state := State{RunID: "run-x", Status: StatusSucceeded, StopClass: StopIntegrationPolicy, WorktreePath: "/w", Branch: "b",
		PullRequest: &PullRequest{Number: 7, State: "OPEN", Feedback: earlier()}}
	round := ForgeFeedback{PullRequest: 7, FoundAt: at, Items: []ForgeFeedbackItem{unseen}}
	live, err := state.PutBackForFeedback(round, []ForgeFeedbackItem{unseen}, nil, 3, at.Add(time.Hour))
	if err != nil {
		t.Fatalf("PutBackForFeedback() error = %v", err)
	}
	if written := live.PullRequest.Feedback; written.Through != nil || written.ThroughIDs != nil || !written.Handled(marked) || !written.Handled(unseen) {
		t.Fatalf("written record %#v, want the mark dropped and both pieces named as acted on", written)
	}
}

// A request for changes a round had no room for is carried, survives the head
// moving, and leaves the carried list once acted on. Carrying what is not a
// request for changes, or the same piece as both read and carried, is refused,
// and so is a record past its bound.
func TestARequestForChangesIsCarriedUntilARoundActsOnIt(t *testing.T) {
	at := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	asks := ForgeFeedbackItem{ID: FeedbackID("review", 1), Kind: FeedbackChangesRequested, Author: "ada", At: at}
	says := ForgeFeedbackItem{ID: FeedbackID("comment", 2), Kind: FeedbackComment, Author: "ada", At: at}
	record := &PullRequestFeedback{}
	record.Carry([]ForgeFeedbackItem{asks})
	record.forget(at.Add(time.Hour))
	if !record.IsCarried(asks) || record.Handled(asks) {
		t.Fatalf("record %#v, want the request carried and not handled", record)
	}
	record.Act([]ForgeFeedbackItem{asks})
	if record.IsCarried(asks) || !record.Handled(asks) || record.Carried != nil {
		t.Fatalf("record %#v, want the request handled and carried no more", record)
	}
	if err := checkCarried(nil, []ForgeFeedbackItem{says}); err == nil {
		t.Fatal("an ordinary comment was carried to a later round")
	}
	if err := checkCarried([]ForgeFeedbackItem{asks}, []ForgeFeedbackItem{asks}); err == nil {
		t.Fatal("a request was both acted on and carried")
	}
	full := &PullRequestFeedback{}
	for number := range MaxFeedbackSeen + 1 {
		full.Acted = append(full.Acted, FeedbackSeen{ID: FeedbackID("comment", int64(number)), At: at})
	}
	if err := full.Validate(); err == nil {
		t.Fatal("a record past its bound was accepted")
	}
}

// A read alone refuses feedback that asks for a repair, and a repair round is
// refused on a run whose budget is spent, so neither can answer a request for
// changes by recording it as acted on.
func TestFeedbackAskingForARepairIsNeverReadPast(t *testing.T) {
	at := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	state := State{RunID: "run-x", Status: StatusSucceeded, StopClass: StopIntegrationPolicy, WorktreePath: "/w", Branch: "b",
		PullRequest: &PullRequest{Number: 7, State: "OPEN"}, RepairAttempts: 2}
	asks := ForgeFeedbackItem{ID: FeedbackID("review", 1), Kind: FeedbackChangesRequested, Author: "ada", At: at, Body: "rename it"}
	if _, err := (FeedbackRead{Number: 7, Read: []ForgeFeedbackItem{asks}, At: at}).apply(&state); err == nil {
		t.Fatal("a read recorded a requested change as acted on")
	}
	round := ForgeFeedback{PullRequest: 7, FoundAt: at, Items: []ForgeFeedbackItem{asks}}
	if _, err := state.PutBackForFeedback(round, []ForgeFeedbackItem{asks}, nil, 2, at); err == nil {
		t.Fatal("a round started on a run whose repair budget is spent")
	}
	live, err := state.PutBackForFeedback(round, []ForgeFeedbackItem{asks}, nil, 3, at)
	if err != nil || live.Status != StatusRunning || live.RepairAttempts != 3 || !live.ForgeFeedback.DispatchPending || !live.PullRequest.Feedback.Handled(asks) {
		t.Fatalf("PutBackForFeedback() = %s attempts %d, %v; want the run live with one more attempt and the feedback read", live.Status, live.RepairAttempts, err)
	}
	if state.PullRequest.Feedback != nil || state.Status != StatusSucceeded {
		t.Fatal("PutBackForFeedback changed the record it was given")
	}
}

// The list of what the harness wrote on a request keeps each forge identifier
// once, refuses what is not one, keeps the newest within its bound, and never
// changes a copy of the record taken before a write.
func TestARequestsListOfHarnessWritesKeepsEachIdentifierOnce(t *testing.T) {
	t.Parallel()

	var published PullRequest
	before := published
	published.RecordWrite(FeedbackID("comment", 7))
	published.RecordWrite(FeedbackID("comment", 7))
	published.RecordWrite("not an identifier")
	if !published.WroteIt("comment-7") || published.WroteIt("review-7") || len(published.Wrote.IDs) != 1 || before.Wrote != nil {
		t.Fatalf("Wrote = %+v (copy before: %+v), want comment-7 alone and the copy untouched", published.Wrote, before.Wrote)
	}
	kept := published
	published.RecordWrite(FeedbackID("review", 8))
	if len(kept.Wrote.IDs) != 1 || !published.WroteIt("review-8") {
		t.Fatalf("a write changed a copy of the record taken before it: %+v", kept.Wrote)
	}
	for number := int64(100); number < 100+MaxForgeWrites+5; number++ {
		published.RecordWrite(FeedbackID("comment", number))
	}
	if len(published.Wrote.IDs) != MaxForgeWrites || published.WroteIt("comment-7") || !published.WroteIt(FeedbackID("comment", 100+MaxForgeWrites+4)) {
		t.Fatalf("Wrote holds %d, want the newest %d", len(published.Wrote.IDs), MaxForgeWrites)
	}
	if err := published.validateWrote(); err != nil {
		t.Fatalf("validateWrote() = %v", err)
	}
	published.Wrote.IDs = append(published.Wrote.IDs[1:], "pull-7")
	if err := published.validateWrote(); err == nil {
		t.Fatal("validateWrote() accepted an identifier that is not a forge comment or review")
	}
}
