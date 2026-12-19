package runstate

import (
	"context"
	"errors"
	"testing"
	"time"
)

func startDecided() TriageDecision {
	return TriageDecision{
		Reason:       "the pull of ready work is failing and this item is its fix",
		DecidedBy:    "development manager",
		Conversation: "chat-0123456789abcdef0123456789abcdef",
		Turn:         7,
	}
}

// A start decision is kept on the item's record under its own key, claimed
// once, given back where its run never began, and claimed again.
func TestAStartDecisionIsClaimedOnceAndGivenBackWhereItsRunNeverBegan(t *testing.T) {
	t.Parallel()

	store := newTriageStore(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC)
	counters, err := store.RecordStartDecision(ctx, "yoyodyne-a", startDecided(), at, 2)
	if err != nil {
		t.Fatal(err)
	}
	if counters.Start == nil || counters.Start.RunID != "start:yoyodyne-a" || len(counters.Decisions) != 0 {
		t.Fatalf("counters = %+v, want the start kept under its own key and apart from the decisions about runs", counters)
	}
	decidedAt := counters.Start.DecidedAt
	if _, err := store.ClaimStart(ctx, "yoyodyne-a", decidedAt, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ClaimStart(ctx, "yoyodyne-a", decidedAt, at.Add(time.Minute)); !errors.Is(err, ErrStartNotStanding) {
		t.Fatalf("second ClaimStart() = %v, want it refused", err)
	}
	if err := store.ReleaseStart(ctx, "yoyodyne-a", decidedAt, at.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	standing, err := store.StandingStarts()
	if err != nil || len(standing) != 1 || standing[0].WorkItemID != "yoyodyne-a" {
		t.Fatalf("StandingStarts() = %+v, %v; want the given-back decision standing again", standing, err)
	}
	if _, err := store.ClaimStart(ctx, "yoyodyne-a", decidedAt, at.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordStartRun(ctx, "yoyodyne-a", decidedAt, "run-0123456789abcdef0123456789abcdef", at.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	read, err := store.Counters("yoyodyne-a")
	if err != nil || read.Start.Settled == nil || read.Start.Settled.RunID != "run-0123456789abcdef0123456789abcdef" {
		t.Fatalf("Counters() = %+v, %v; want the run named on the settled decision", read.Start, err)
	}
	// Once its run is named, a release takes nothing back.
	if err := store.ReleaseStart(ctx, "yoyodyne-a", decidedAt, at.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if standing, _ := store.StandingStarts(); len(standing) != 0 {
		t.Fatalf("StandingStarts() = %+v, want none once its run is on record", standing)
	}
}

// A start decision is not recorded among the decisions about runs.
func TestAStartDecisionIsNotRecordedAsADecisionAboutARun(t *testing.T) {
	t.Parallel()

	decision := startDecided()
	decision.Decision = TriageDecisionStart
	decision.RunID = StartDecisionKey("yoyodyne-a")
	if _, err := newTriageStore(t).RecordDecision(context.Background(), "yoyodyne-a", decision, time.Now()); err == nil {
		t.Fatal("RecordDecision() of a start = nil, want it refused")
	}
}
