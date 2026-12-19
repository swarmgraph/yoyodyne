package runstate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func goalReviewStore(t *testing.T) *GoalReviewStore {
	t.Helper()
	store, err := NewGoalReviewStore(t.TempDir(), "example")
	if err != nil {
		t.Fatalf("NewGoalReviewStore() error = %v", err)
	}
	return store
}

// Each review is recorded so the next can read it: a completed one records the
// goals it went through with their fingerprints and its start, and a second
// daily review for a day that has one is refused.
func TestGoalReviewsAreRecordedForTheNextReview(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := goalReviewStore(t)
	started := time.Date(2026, 11, 23, 17, 0, 0, 0, time.UTC)
	review := GoalReview{
		Trigger: GoalReviewDaily, Day: "2026-11-23", StartedAt: started,
		GoneThrough: []GoalReviewEntry{{Goal: "a", Fingerprint: "fa"}},
		Unchanged:   []GoalReviewEntry{{Goal: "b", Fingerprint: "fb", Since: started.Add(-24 * time.Hour)}},
		Raised:      []string{"yoyodyne-3"},
	}
	if _, err := store.Begin(ctx, review, []string{"a", "b"}); err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	if _, err := store.Begin(ctx, review, []string{"a", "b"}); !errors.Is(err, ErrGoalReviewRecorded) {
		t.Fatalf("second Begin() error = %v, want ErrGoalReviewRecorded", err)
	}
	if _, err := store.Finish(ctx, started, true, "", started.Add(time.Minute)); err != nil {
		t.Fatalf("Finish() error = %v", err)
	}

	record, found, err := store.Load()
	if err != nil || !found {
		t.Fatalf("Load() = %v, %v", found, err)
	}
	if got := record.Goals["a"]; got.Fingerprint != "fa" || !got.ReviewedAt.Equal(started) {
		t.Errorf("goal a = %+v, want its fingerprint as gone through at the review's start", got)
	}
	if _, kept := record.Goals["b"]; kept {
		t.Error("an unchanged goal was recorded as gone through again")
	}
	daily, found := record.Daily("2026-11-23")
	if !found || daily.Outcome != GoalReviewCompleted || len(daily.Raised) != 1 || len(daily.Unchanged) != 1 {
		t.Errorf("Daily() = %+v, %v, want the completed review with what it read", daily, found)
	}
}

// A review with nothing to go through is recorded finished with no pass; one
// whose pass did not complete leaves the goals as they were, and a goal no
// longer read leaves the record.
func TestGoalReviewsThatNeedNoPassOrDidNotComplete(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := goalReviewStore(t)
	first := time.Date(2026, 11, 22, 17, 0, 0, 0, time.UTC)
	if _, err := store.Begin(ctx, GoalReview{Trigger: GoalReviewDaily, Day: "2026-11-22", StartedAt: first,
		GoneThrough: []GoalReviewEntry{{Goal: "a", Fingerprint: "fa"}, {Goal: "gone", Fingerprint: "fg"}}}, []string{"a", "gone"}); err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	if _, err := store.Finish(ctx, first, true, "", first); err != nil {
		t.Fatalf("Finish() error = %v", err)
	}

	second := first.Add(24 * time.Hour)
	record, err := store.Begin(ctx, GoalReview{Trigger: GoalReviewDaily, Day: "2026-11-23", StartedAt: second,
		Unchanged: []GoalReviewEntry{{Goal: "a", Fingerprint: "fa", Since: first}}}, []string{"a"})
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	if last, _ := record.Last(); last.Outcome != GoalReviewNothingChanged || last.FinishedAt.IsZero() {
		t.Errorf("last = %+v, want a finished review in which nothing changed", last)
	}
	if _, kept := record.Goals["gone"]; kept {
		t.Error("a goal no longer read is still recorded")
	}

	third := second.Add(24 * time.Hour)
	if _, err := store.Begin(ctx, GoalReview{Trigger: GoalReviewDaily, Day: "2026-11-24", StartedAt: third,
		GoneThrough: []GoalReviewEntry{{Goal: "a", Fingerprint: "fa2"}}}, []string{"a"}); err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	record, err = store.Finish(ctx, third, false, "the pass did not complete", third)
	if err != nil {
		t.Fatalf("Finish() error = %v", err)
	}
	if got := record.Goals["a"]; got.Fingerprint != "fa" || !got.ReviewedAt.Equal(first) {
		t.Errorf("goal a = %+v, want the last completed review's fingerprint kept", got)
	}
	if last, _ := record.Last(); last.Outcome != GoalReviewNotCompleted || last.Problem == "" {
		t.Errorf("last = %+v, want it recorded as not completed, with why", last)
	}
}

// A review with an architect's pass waits on her: what her pass came to and her
// entries are recorded on it, the Lead Product Manager's pass is started once,
// and a completed review records her entry for each goal with the goal's
// fingerprint taking it in. A review still waiting when the next one starts is
// recorded as never reaching its second pass.
func TestAReviewWaitsOnTheArchitectAndKeepsHerEntries(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := goalReviewStore(t)
	started := time.Date(2026, 11, 23, 17, 0, 0, 0, time.UTC)
	review := GoalReview{
		Trigger: GoalReviewDaily, Day: "2026-11-23", StartedAt: started,
		GoneThrough: []GoalReviewEntry{{Goal: "a", Fingerprint: "basis-a", Basis: "basis-a"}, {Goal: "b", Fingerprint: "basis-b", Basis: "basis-b"}},
		Architect:   &GoalReviewArchitect{Task: "architect-sweep", StartedAt: started},
	}
	if _, err := store.Begin(ctx, review, []string{"a", "b"}); err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	record, _, _ := store.Load()
	waiting, _ := record.Last()
	if waiting.Outcome != GoalReviewWaitingOnArchitect || !waiting.Architect.Running() || waiting.Finished() {
		t.Fatalf("review = %+v, want it waiting on the architect's running pass", waiting)
	}
	if waiting.LeadDue(started.Add(59*time.Minute)) || !waiting.LeadDue(started.Add(time.Hour)) {
		t.Error("the Lead Product Manager's pass is due before the hour, or not at it")
	}

	entries := []GoalArchitectEntry{{Goal: "a", Entry: "design-wrong-or-missing: the design is missing"}}
	if _, err := store.ArchitectDone(ctx, started, true, "", entries, started.Add(10*time.Minute)); err != nil {
		t.Fatalf("ArchitectDone() error = %v", err)
	}
	record, _, _ = store.Load()
	if done, _ := record.Last(); !done.LeadDue(started.Add(11 * time.Minute)) {
		t.Fatalf("review = %+v, want the Lead Product Manager's pass due once the architect's ended", done)
	}
	if _, err := store.Lead(ctx, started, []string{"b"}, started.Add(11*time.Minute)); err != nil {
		t.Fatalf("Lead() error = %v", err)
	}
	if _, err := store.Lead(ctx, started, []string{"b"}, started.Add(12*time.Minute)); !errors.Is(err, ErrGoalReviewLeadStarted) {
		t.Fatalf("second Lead() error = %v, want ErrGoalReviewLeadStarted", err)
	}
	if _, err := store.Finish(ctx, started, true, "", started.Add(20*time.Minute)); err != nil {
		t.Fatalf("Finish() error = %v", err)
	}
	record, _, _ = store.Load()
	if got := record.Goals["a"]; got.ArchitectEntry != entries[0].Entry || got.Fingerprint == "basis-a" {
		t.Errorf("goal a = %+v, want her entry kept and taken into its fingerprint", got)
	}
	if got := record.Goals["b"]; got.ArchitectEntry != "" || got.Fingerprint != "basis-b" {
		t.Errorf("goal b = %+v, want no entry and its basis as its fingerprint", got)
	}

	// The next day's review starts while one is left waiting on the architect.
	next := started.Add(24 * time.Hour)
	left := review
	left.Day, left.StartedAt = "2026-11-24", next
	left.Architect = &GoalReviewArchitect{Task: "architect-sweep", StartedAt: next}
	if _, err := store.Begin(ctx, left, []string{"a", "b"}); err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	following := left
	following.Day, following.StartedAt = "2026-11-25", next.Add(24*time.Hour)
	following.Architect = nil
	if _, err := store.Begin(ctx, following, []string{"a", "b"}); err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	record, _, _ = store.Load()
	if ended, _ := record.Daily("2026-11-24"); ended.Outcome != GoalReviewNotCompleted || ended.Problem == "" {
		t.Errorf("review left waiting = %+v, want it recorded as not completed, with why", ended)
	}
}

// The record read at every pull stays small however much each review said:
// only the newest finished reviews keep their report, goals, and entries, and
// a review not yet finished keeps everything.
func TestOlderGoalReviewsAreKeptWithoutWhatTheySaid(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := goalReviewStore(t)
	report := strings.Repeat("a long report line about a goal and its work\n", 500)
	var goals []GoalReviewEntry
	var names []string
	for index := range 40 {
		name := fmt.Sprintf("goal-%02d", index)
		names = append(names, name)
		goals = append(goals, GoalReviewEntry{Goal: name, Fingerprint: strings.Repeat("f", 64), Basis: strings.Repeat("b", 64)})
	}
	var entries []GoalArchitectEntry
	for _, name := range names {
		entries = append(entries, GoalArchitectEntry{Goal: name, Entry: strings.Repeat("e", 1000)})
	}
	start := time.Date(2026, 10, 1, 17, 0, 0, 0, time.UTC)
	for day := range MaxGoalReviewsKept + 5 {
		at := start.Add(time.Duration(day) * 24 * time.Hour)
		review := GoalReview{
			Trigger: GoalReviewDaily, Day: at.Format("2006-01-02"), StartedAt: at, Report: report, GoneThrough: goals,
			Architect: &GoalReviewArchitect{Task: "architect-sweep", StartedAt: at},
		}
		if _, err := store.Begin(ctx, review, names); err != nil {
			t.Fatalf("Begin() error = %v", err)
		}
		if _, err := store.ArchitectDone(ctx, at, true, "", entries, at.Add(time.Minute)); err != nil {
			t.Fatalf("ArchitectDone() error = %v", err)
		}
		if _, err := store.Lead(ctx, at, nil, at.Add(2*time.Minute)); err != nil {
			t.Fatalf("Lead() error = %v", err)
		}
		// The last review is left unfinished.
		if day < MaxGoalReviewsKept+4 {
			if _, err := store.Finish(ctx, at, true, "", at.Add(3*time.Minute)); err != nil {
				t.Fatalf("Finish() error = %v", err)
			}
		}
	}
	stored, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatalf("read the record: %v", err)
	}
	// Four reviews in full — the unfinished one and the newest three finished —
	// each well under 80 KiB, and the rest a few hundred bytes each.
	if limit := 4*80<<10 + MaxGoalReviewsKept*512 + 64<<10; len(stored) > limit {
		t.Fatalf("the record is %d bytes, want at most %d", len(stored), limit)
	}
	record, _, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	full := 0
	for _, review := range record.Reviews {
		if review.Trimmed {
			if review.Report != "" || review.GoneThrough != nil || len(review.Architect.Entries) != 0 {
				t.Errorf("trimmed review %s still says what it read", review.Day)
			}
			continue
		}
		full++
	}
	if last, _ := record.Last(); last.Trimmed || last.Report == "" {
		t.Errorf("the unfinished review was trimmed: %+v", last.Outcome)
	}
	if full != MaxGoalReviewsInFull+1 {
		t.Errorf("%d reviews kept in full, want the %d newest finished and the unfinished one", full, MaxGoalReviewsInFull)
	}
}

// A review idle developers started is recorded once for its stretch of
// idleness: a second for the same stretch is refused, whether the first
// started a pass or found nothing changed, and one that found nothing changed
// says it started no pass and why. A new stretch is a new review.
func TestAnIdleReviewIsRecordedOnceForItsStretch(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := goalReviewStore(t)
	since := time.Date(2026, 11, 23, 17, 0, 0, 0, time.UTC)
	unchanged := GoalReview{
		Trigger: GoalReviewIdle, IdleSince: since, Reason: "Developer slots have had nothing to start since 09:00.", StartedAt: since.Add(30 * time.Minute),
		Unchanged: []GoalReviewEntry{{Goal: "a", Fingerprint: "fa", Since: since.Add(-time.Hour)}},
	}
	if _, err := store.Begin(ctx, unchanged, []string{"a"}); err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	again := unchanged
	again.StartedAt = since.Add(time.Hour)
	if _, err := store.Begin(ctx, again, []string{"a"}); !errors.Is(err, ErrGoalReviewRecorded) {
		t.Fatalf("second Begin() for the same stretch error = %v, want ErrGoalReviewRecorded", err)
	}
	record, _, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	review, found := record.Idle(since)
	if !found || review.Outcome != GoalReviewNothingChanged || !strings.Contains(review.Reason, "nothing to start since 09:00") || !strings.Contains(review.Reason, GoalReviewNothingChangedReason) {
		t.Fatalf("Idle() = %+v, %v, want the review recorded as starting no pass, saying why", review, found)
	}
	if !record.FinishedSince(unchanged.StartedAt) || record.FinishedSince(unchanged.StartedAt.Add(time.Second)) {
		t.Error("FinishedSince() does not count the review that found nothing changed from when it finished")
	}

	next := GoalReview{Trigger: GoalReviewIdle, IdleSince: since.Add(2 * time.Hour), StartedAt: since.Add(150 * time.Minute), GoneThrough: []GoalReviewEntry{{Goal: "a", Fingerprint: "fa2"}}}
	if _, err := store.Begin(ctx, next, []string{"a"}); err != nil {
		t.Fatalf("Begin() for a new stretch error = %v", err)
	}
	if _, err := store.Begin(ctx, GoalReview{Trigger: GoalReviewIdle, StartedAt: since.Add(3 * time.Hour), GoneThrough: next.GoneThrough}, []string{"a"}); err == nil {
		t.Fatal("Begin() of an idle review that does not say when the stretch began error = nil")
	}
}

// The warning for a stretch of idleness is recorded as the stretch it was
// filed for, so it is filed once for a stretch and again for the next.
func TestTheIdleWarningIsRecordedOncePerStretch(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := goalReviewStore(t)
	since := time.Date(2026, 11, 23, 17, 0, 0, 0, time.UTC)
	for index, want := range []bool{true, false} {
		first, err := store.IdleWarned(ctx, since, since.Add(time.Duration(90+index)*time.Minute))
		if err != nil || first != want {
			t.Fatalf("IdleWarned() call %d = %v, %v, want %v", index, first, err, want)
		}
	}
	if first, err := store.IdleWarned(ctx, since.Add(3*time.Hour), since.Add(5*time.Hour)); err != nil || !first {
		t.Fatalf("IdleWarned() for the next stretch = %v, %v, want true", first, err)
	}
}
